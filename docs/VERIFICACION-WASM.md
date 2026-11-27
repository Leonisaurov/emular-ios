# Verificación de artefactos WASM sin runtime JS (V1)

> Resumen: en este entorno (Rocky Linux 9.9, Go 1.27.4 vía dnf) los binarios
> `js/wasm` y `wasip1/wasm` se pueden **compilar y validar estáticamente**, pero
> **no se pueden ejecutar** todavía: no hay Node/Deno/Bun para `js/wasm` ni
> wasmtime/Wasmer/WasmEdge/Wazero para `wasip1`. `wasm_exec.js` sí está en el
> GOROOT de Fedora, en `/usr/lib/golang/lib/wasm/`. El servidor Python del
> puerto 8765 ya sirve `web/` y responde 200.

## 1. Alcance

Este documento describe **cómo ejecutar y verificar sin instalar nada**, y deja
marcadas las acciones que requieren un runtime externo. No modifica código ni
instala paquetes. La comprobación de targets `go tool dist list` (`js/wasm`,
`wasip1/wasm`) se da por confirmed por el contexto del encargo; no se
reejecutó en esta sesión.

Convención usada en todo el documento:

- **[EJECUTADO]** = comando lanzado en esta sesión, con salida literal.
- **[PROPUESTO]** = comando listo para ejecutar; **no ejecutado** aquí.
- **[BLOQUEADO]** = requiere instalar un binario ausente.

## 2. Estado del entorno — evidencia ejecutada

### 2.1 Toolchain

Comando literal [EJECUTADO]:

```
go env GOROOT GOVERSION GOOS GOARCH
```

Salida literal:

```
/usr/lib/golang
go1.27.4 (Red Hat 1.27.4-1.el9_9)
linux
amd64
```

### 2.2 Dónde está `wasm_exec.js` en Go 1.27.4

En la instalación de Fedora/RHEL el paquete `golang` coloca los ficheros de
soporte WASM en `$GOROOT/lib/wasm/`, **no** en `$GOROOT/misc/wasm/` (la ruta
clásica de los tarballs oficiales de Go).

Comando literal [EJECUTADO]:

```
find /usr/lib/golang -name '*wasm_exec*' -o -name 'wasm_exec.js'
```

Salida literal:

```
/usr/lib/golang/lib/wasm/go_js_wasm_exec
/usr/lib/golang/lib/wasm/go_wasip1_wasm_exec
/usr/lib/golang/lib/wasm/wasm_exec.js
/usr/lib/golang/lib/wasm/wasm_exec_node.js
```

Comando literal [EJECUTADO] (comprueba que la ruta antigua no existe):

```
find /usr/lib/golang/misc/wasm . -maxdepth 2 \( -name 'wasm_exec.js' -o -name '*.wasm' -o -name 'wasm_exec_node.js' \) -printf '%p\t%s bytes\n'
```

Salida literal (parte relevante; el `find` termina con código 1 por la ruta
inexistente, pero localiza los artefactos del proyecto):

```
find: '/usr/lib/golang/misc/wasm': No such file or directory
./build/sonda.wasm	2502892 bytes
./build/sonda.wasi.wasm	2476099 bytes
```

Notas operativas para `js/wasm`:

- `wasm_exec.js` debe copiarse al mismo directorio servido que el `.wasm`
  (por ejemplo `web/`) y debe venir de **la misma versión de Go** que compiló
  el módulo; mezclar versiones suele romper `go.importObject`.
- Go 1.27.4 define el global `Go` en ese fichero; el navegador necesita cargar
  `wasm_exec.js` antes de instanciar el módulo con `WebAssembly` y ejecutar la
  instancia mediante la API estándar (`WebAssembly.instantiateStreaming` o
  `WebAssembly.instantiate`). No hace falta ningún runtime JS externo en el
  navegador: el motor WASM ya viene en Chrome/Firefox.
- `instantiateStreaming` exige que el servidor envíe
  `Content-Type: application/wasm`. Si el servidor Python no lo hace, la vía
  sin instalar nada es descargar con `fetch` y usar
  `WebAssembly.instantiate` sobre el `ArrayBuffer`.
- `/usr/lib/golang/lib/wasm/go_js_wasm_exec` y `wasm_exec_node.js` son para
  `go run` de `js/wasm` **bajo Node**; con `node` ausente no son utilizables.

### 2.3 Artefactos y servidor

Comando literal [EJECUTADO] (inspección de binarios, entorno y HTTP en una
sola llamada Python; `shutil.which` devuelve `None` cuando no hay ejecutable):

```
python3 -c "import shutil,pathlib,urllib.request; print('BINS',{b:shutil.which(b) for b in ['node','deno','bun','wasmtime','wasmer','wasm3','file','curl','python3']}); [print('WASM',p, pathlib.Path(p).stat().st_size, pathlib.Path(p).read_bytes()[:8].hex()) for p in ['build/sonda.wasm','build/sonda.wasi.wasm']]; print('HTTP',urllib.request.urlopen('http://127.0.0.1:8765/',timeout=3).status)"
```

Salida literal:

```
BINS {'node': None, 'deno': None, 'bun': None, 'wasmtime': None, 'wasmer': None, 'wasm3': None, 'file': '/usr/bin/file', 'curl': '/usr/bin/curl', 'python3': '/usr/bin/python3'}
WASM build/sonda.wasm 2502892 0061736d01000000
WASM build/sonda.wasi.wasm 2476099 0061736d01000000
HTTP 200
```

Servidor [EJECUTADO por otra sesión; verificado aquí con HTTP 200]:

```
python3 -m http.server 8765 --directory web
```

No se lanza un segundo servidor ni se cambia de puerto (regla del proyecto).

## 3. `js/wasm`: qué trae Go 1.27.4 y cómo se sirve

Go 1.27.4 aporta el soporte completo de compilación (`GOOS=js GOARCH=wasm`)
más estos ficheros de apoyo en `$GOROOT/lib/wasm/`:

| Fichero | Función | ¿Utilizable aquí? |
| --- | --- | --- |
| `wasm_exec.js` | puente Go ↔ WebAssembly para navegador | Sí, copiado a `web/` y servido por HTTP |
| `wasm_exec_node.js` | mismo puente adaptado a Node | No: `node` ausente |
| `go_js_wasm_exec` | wrapper de `go run` para `js/wasm` | No: ejecuta Node |

Secuencia [PROPUESTO], sin instalar nada:

1. Compilar: `GOOS=js GOARCH=wasm go build -o build/sonda.wasm ./cmd/sonda`
   (`tcr` no está en el PATH; mantener el build pequeño y no pasar `-j`).
2. Copiar el puente: `cp /usr/lib/golang/lib/wasm/wasm_exec.js web/wasm_exec.js`
   (no ejecutado en esta sesión: el encargo prohíbe tocar otros ficheros).
3. Dejar el `.wasm` accesible bajo `web/` (por ejemplo `web/sonda.wasm`) y
  守法 la misma versión de `wasm_exec.js` que la del Go que compiló.
4. Cargar en el navegador la página servida en `http://127.0.0.1:8765/`, con
   el `<script>` de `wasm_exec.js` antes de la instanciación del módulo.
5. Verificar por HTTP el JS y el binario (sección 5, pasos P4a/P4b) y, si se
   dispone de navegador con consola, comprobar que no hay error de
   `importObject` ni de MIME.

No hay en este entorno una herramienta de navegador automatizada; por tanto
**no se afirma** que el módulo haya sido ejecutado en un navegador. Lo que sí
se puede afirmar con evidencia es que el binario es WASM válido y que el
puente existe en el GOROOT.

## 4. `wasip1/wasm`: opciones sin instalar y coste de las externas

### 4.1 Referencia nativa (sin instalar)

Comando [PROPUESTO], referencia funcional del mismo código fuente:

```
go run ./cmd/sonda
```

Esto ejecuta `linux/amd64`, no `wasip1/wasm`; sirve como **referencia de
comportamiento** (salida esperada: la del propio programa `cmd/sonda`), no como
prueba del módulo WASI.

### 4.2 `go run` con `GOOS=wasip1 GOARCH=wasm`

Go 1.27.4 incluye el wrapper `/usr/lib/golang/lib/wasm/go_wasip1_wasm_exec`.
Su contenido (leído literalmente) muestra que **siempre delega en un runtime
externo**; líneas 6-17:

```
case "$GOWASIRUNTIME" in
	"wasmedge")      exec wasmedge ... ;;
	"wasmer")        exec wasmer run ... ;;
	"wazero")        exec wazero run ... ;;
	"wasmtime" | "") exec wasmtime run --dir=/ --env PWD="$PWD" --env PATH="$PATH" -W max-wasm-stack=8388608 ... ;;
esac
```

Cita: `/usr/lib/golang/lib/wasm/go_wasip1_wasm_exec:6-17`.

Conclusión [BLOQUEADO]: sin `wasmtime`, `wasmer`, `wasmedge` ni `wazero` en el
PATH, `GOOS=wasip1 GOARCH=wasm go run ...` falla al buscar el ejecutable. **No
existe una vía en este entorno para ejecutar `wasip1/wasm` sin instalar nada**;
lo único verificable sin instalación es la validación estática de la sección 5.

Comando [PROPUESTO, fallback explícito para documentar el bloqueo]:

```
GOOS=wasip1 GOARCH=wasm go run ./cmd/sonda
```

Salida esperada mientras no haya runtime: error del wrapper al no encontrar
`wasmtime` (`command not found` / `exec: "wasmtime": executable file not found
in $PATH`). No se ha ejecutado: se predice del código del wrapper leído.

### 4.3 Coste de los runtimes externos

| Opción (`GOWASIRUNTIME`) | Coste de adopción | Efecto |
| --- | --- | --- |
| `wasmtime` (valor por defecto) | Descargar binario, verificar checksum, añadir al PATH | El wrapper ya funciona sin cambiar comandos |
| `wasmer` | Igual, más ajustar la sintaxis de `run` del wrapper | Cambia la línea de ejecución |
| `wasmedge` | Igual | Cambia la línea de ejecución |
| `wazero` | Igual, con caché en `${TMPDIR:-/tmp}/wazero` | Cambia la línea de ejecución |

Coste común: una descarga externa (no disponible aquí sin red), confianza en
el artefacto, espacio en disco, y exposición de directorios/variables vía
`--dir=/` y `--env`. No se han consultado versiones ni tamaños: ese dato
quedaría pendiente de una decisión de instalación, no de este documento.

## 5. Protocolo de verificación V1 (reproducible)

Sin instalar nada, en orden:

1. **P1 — inventario.** `find build -name '*.wasm' -printf '%p\t%s bytes\n'`
   Salida esperada: las dos rutas `build/sonda.wasm` y
   `build/sonda.wasi.wasm` con sus tamaños (ver 2.3).
2. **P2 — cabecera mágica y versión.** Leer los 8 primeros bytes; deben ser
   `0061736d01000000` (`\0asm` + versión 1). Ya ejecutado en 2.3.
3. **P3 — `file`.** Comando literal [EJECUTADO]:

   ```
   file build/sonda.wasm build/sonda.wasi.wasm
   ```

   Salida literal:

   ```
   build/sonda.wasm:      WebAssembly (wasm) binary module version 0x1 (MVP)
   build/sonda.wasi.wasm: WebAssembly (wasm) binary module version 0x1 (MVP)
   ```

4. **P4a — servidor vivo.** `curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html`
   Salida esperada: `200 <tamaño>`. El equivalente ejecutado aquí (raíz)
   devolvió `HTTP 200`.
5. **P4b — MIME del binario.** `curl -sI http://127.0.0.1:8765/sonda.wasm`
   (ruta una vez copiado a `web/`). Si `Content-Type` no es
   `application/wasm`, usar `WebAssembly.instantiate` en vez de
   `instantiateStreaming`.
6. **P5 — referencia nativa.** `go run ./cmd/sonda` y `go test ./...`
   [PROPUESTO]; valida el código fuente, no el módulo WASM.
7. **P6 — build de ambos targets.** `GOOS=js GOARCH=wasm go build -o build/sonda.wasm ./cmd/sonda`
   y `GOOS=wasip1 GOARCH=wasm go build -o build/sonda.wasi.wasm ./cmd/sonda`
   [PROPUESTO]. Tras cada build repetir P2 y P3.
8. **P7 — ejecución `js/wasm`.** Requiere navegador; durante V1 se sustituye
   por P4a/P4b + P2/P3 y se reporta explícitamente como **no ejecutado**.
9. **P8 — ejecución `wasip1`.** [BLOQUEADO] hasta instalar un runtime de la
   tabla 4.3; entonces `GOWASIRUNTIME=wasmtime GOOS=wasip1 GOARCH=wasm go run ./cmd/sonda`.

Criterio de cierre de V1: P1–P4a ejecutados con salida literal en el informe,
P2/P3 sin discrepancias, P5–P8 marcados como propuestos o bloqueados según
corresponda, y ninguna afirmación de ejecución WASM sin evidencia real.
