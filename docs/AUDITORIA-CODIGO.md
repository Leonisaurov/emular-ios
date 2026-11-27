# Auditoría de código — Go (core / loader / scripts)

**Modo:** B (verificación adversarial). **Artefacto atacado:** código Go ya escrito,
no documentos. No se modificó ningún archivo auditado; este informe es la única
escritura (`docs/AUDITORIA-CODIGO.md`).

**CAMBIO DE REGLAS DURANTE LA AUDITORÍA:** `AGENTS.md` fue actualizado a media
ejecución. El perfil operativo de `tcr` pasó de
`tcr -r 64M -c 2 -m 512M -s 1G` a
`tcr -r 16M -c 2 -H 256M -m 512M -s 2G` (`AGENTS.md:134`), con `-p 1` para
suites (`AGENTS.md:137`) y obligación de anteponer `env` a las variables de
entorno (`AGENTS.md:140`). No lo silencié: conservo la salida del comando
original exigido por el encargo **y** añado la reverificación con el perfil
vigente. El hallazgo C2 se reformula con el perfil nuevo; es más fuerte, no más
débil, porque los scripts usan `GOOS=... GOARCH=... go build` sin `env`.

## 1. Alcance

Auditados: `go.mod`, `Makefile`, `scripts/build.sh`, `scripts/test.sh`,
`cmd/sonda/main.go`, `core/*.go` (8 archivos), `loader/*.go` (3 archivos),
`testdata/demo_minima.json`.

NO auditados por encargo: `cpu/`, `platform/` (sus dueños siguen trabajando) y
cualquier documento distinto de este informe.

Enfoque: cada sospecha se trató como afirmación falsable. Se buscó evidencia de
que *no* se cumpliera (guard existente, ruta inalcanzable, test que ya lo cubre)
antes de marcarla `CONFIRMADO`. Las sospechas no ejecutables se degradaron a
`INCIERTO`. No se inventó ningún hallazgo para justificar el paso.

## 2. Verificación ejecutada (comandos literales y salida literal)

Comando 1 (exigido literalmente por el encargo, con el perfil entonces vigente):

```
$ tcr -r 64M -c 2 -m 512M -s 1G go test ./core/... ./loader/...
ok  	nucleo/core	(cached)
ok  	nucleo/loader	(cached)
```

Comando 2 (sin caché, para descartar resultado memorizado):

```
$ tcr -r 64M -c 2 -m 512M -s 1G go test -count=1 ./core/... ./loader/...
ok  	nucleo/core	0.002s
ok  	nucleo/loader	0.003s
```

Comando 3 (análisis estático):

```
$ tcr -r 64M -c 2 -m 512M -s 1G go vet ./core/... ./loader/...
(sin salida; exit 0)
```

Comando 4 (reverificación con el perfil vigente tras el cambio de `AGENTS.md`):

```
$ tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 -count=1 ./core/... ./loader/...
ok  	nucleo/core	0.002s
ok  	nucleo/loader	0.003s
```

Comando 5 (localización de las reglas que incumplen los scripts):

```
$ grep -n 'tcr\|764 MiB\|137' AGENTS.md
125:- `tcr` disponible en `/home/rocky/.local/bin/tcr` (verificado 2026-11-27 con
126:  `tcr echo tcr-disponible`). **Prefijar con `tcr` toda operación pesada**:
...
133:  exit 137. No se modifica `vm.swappiness` (decisión del usuario 2026-11-27).
134:  **Perfil operativo:** `tcr -r 16M -c 2 -H 256M -m 512M -s 2G <cmd>` para
137:  evita el aborto por RAM libre baja. Para suites, añadir `go test -p 1` para
140:- `tcr` necesita un ejecutable como primer argumento: las variables de entorno
```

## 3. Hallazgos CONFIRMADO

| ID | Sev | Ubicación | Hallazgo | Evidencia | Arreglo propuesto |
| --- | --- | --- | --- | --- | --- |
| C1 | MEDIA | `loader/cargador.go:42`, `loader/cargador.go:53-59`, `loader/demo.go:117-123`, `loader/demo.go:187-190` | **Falso solapamiento con segmentos de longitud cero.** `Aplicar` calcula `fin := uint64(dir)+uint64(len(datos))`; si `len(datos)==0` entonces `fin==dir`. La comprobación `anterior.fin > uint64(actual.dir)` marca como solape un segmento vacío situado *dentro* de otro segmento, aunque escriba cero bytes. Es alcanzable desde el parseador: `"data":"0x"` pasa `textoRequerido` (la cadena no está vacía) y `parsearBytesHex` devuelve `[]byte{}` sin error; `Cargar` no detecta solapes por rango, solo claves duplicadas, así que el JSON `segments:[{addr:"0x8000",data:"0102"},{addr:"0x8001",data:"0x"}]` se acepta y `Aplicar` lo rechaza falsamente. | Cita de código + `go test -count=1` (los tests actuales no cubren segmentos vacíos, ver §5). El guard de `cargador.go:56` usa `>` sobre `anterior.fin`, no `max(fin)` ni longitud positiva. | Ignorar u omitir del cálculo los intervalos con `dir==fin` antes de ordenar/validar, o exigir `len(datos)>0` explícitamente en `Cargar` con un error dedicado. |
| C2 | MEDIA | `scripts/build.sh:15`, `scripts/build.sh:19`, `scripts/test.sh:11`, `AGENTS.md:126`, `AGENTS.md:134`, `AGENTS.md:140` | **Scripts de build/test sin el perfil `tcr` obligatorio y sin `env`.** Ejecutan `go build` y `go test ./...` directamente. `AGENTS.md:126` exige prefijar con `tcr` toda operación pesada; `AGENTS.md:134` fija `tcr -r 16M -c 2 -H 256M -m 512M -s 2G` porque con 764 MiB el perfil por defecto termina en 137. Además `scripts/build.sh:15,19` anteponen `GOOS=... GOARCH=...` al comando, pero `AGENTS.md:140` exige `env` delante de las variables cuando se usa `tcr`. `go test ./...` abarca todos los paquetes sin techo de memoria; la desviación es factual aunque el OOM no se haya reproducido aquí. | `grep -Hn '' scripts/build.sh scripts/test.sh` + `grep -n 'tcr' AGENTS.md` (salidas arriba). | `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env GOOS=js GOARCH=wasm go build ...`, la variante `wasip1`, y `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./...`. |
| C3 | BAJA | `core/memoria.go:42`, `core/diagnostico.go:21-23` | **Interface con typed-nil provoca pánico.** `NuevaMemoriaPlana` documenta «El diagnóstico puede ser nil; en ese caso los eventos se descartan» (`core/memoria.go:26-27`), pero `m.diag == nil` solo es cierto para un interface sin valor. Si el llamador pasa `var d *RegistroEventos; NuevaMemoriaPlana(8, d)`, el interface es no-nil; un acceso fuera de rango invoca `d.Evento(...)` con receptor nil y `append` sobre `r.eventos` entra en pánico. | Cita de código: `core/memoria.go:42` (`if m.diag == nil`) y `core/diagnostico.go:22` (dereferencia sin guard). | Añadir un guard de typed-nil (p. ej. `if d, ok := m.diag.(*RegistroEventos); ok && d == nil { return }`) o normalizar en el constructor. |

## 4. Hallazgos INCIERTO (no entran en la cola de reparación)

| ID | Ubicación | Sospecha | Por qué no se confirma |
| --- | --- | --- | --- |
| I1 | `loader/demo.go:162`, `loader/demo.go:199-205` | `Cargar` no valida que `entry` ni los valores de `simbolos` caigan dentro de algún segmento o de la memoria. | Depende del contrato de validación previsto; D5/D6 siguen abiertas y no hay documento que exija este chequeo en esta fase. Sin evidencia de requisito, no es bug confirmado. |
| I2 | `loader/demo.go:187-190` vs `loader/cargador.go:53-59` | La validación de solapes por rango vive solo en `Aplicar`; `Cargar` solo rechaza direcciones exactamente duplicadas. | Puede ser diseño deliberado (separación formato/mapado declarada en `cargador.go:18-20`). No hay contrato que diga lo contrario. Relacionado con C1, pero su corrección es una decisión de diseño. |
| I3 | `core/memoria.go:16-24`, `core/diagnostico.go:16-18` | `MemoriaPlana` y `RegistroEventos` no son seguros para concurrencia. | La decisión D6 (hilos / `SharedArrayBuffer`) está ABIERTA; con un solo hilo cooperativo no hay data race. Solo sería hallazgo si se adopta multithreading. |

## 5. Ataques lanzados que NO produjeron hallazgo (falsación negativa)

- **Desbordamiento en `fueraDeRango`** (`core/memoria.go:37-39`): se intentó romper con `dir == len` y `dir == ^uint32(0)`. El cortocircuito `dir > len || ancho > len-dir` evita la resta negativa; `Leer32(^uint32(0))` está cubierto en `core/memoria_test.go:88-91` y pasa. **Descartado.**
- **Desbordamiento en `dir+2` / `dir+4`** (`core/memoria.go:63,72,90,99`): `fueraDeRango` garantiza `dir+ancho <= len`, luego la suma no puede exceder `uint32`. **Descartado.**
- **Pérdida de centinelas al envolver**: se revisaron `demo.go:52,55,62,66,69,73,78,88,91,109,120,129,139,156,159,188` y `cargador.go:33,36,44,57`. Todos usan `%w` para el centinela propio; el caso especial de `ErrSimboloDuplicado` se preserva en `demo.go:136-138` y `TestCargarSimboloDuplicado` (`cargador_test.go:128-137`) lo verifica. **Descartado.**
- **Solapes en intervalos anidados**: la comprobación solo entre adyacentes tras ordenar por `dir` es suficiente: si `Ij` solapa `Ik` (j<k) entonces `Ij.fin <= I(j+1).dir` implicaría `Ij.fin <= Ik.dir`, contradicción; luego algún par adyacente se marca. **Descartado salvo el caso de longitud cero (C1).**
- **Tests que comprueban lo equivocado**: `TestAccesosFueraDeRango` cuenta correctamente 11 eventos (6 lecturas + 5 escrituras); `TestAplicarSegmentoFueraDeMemoria` usa `0x9002` frente a un segmento que termina en `0x9003`; `TestAplicarBytesEnDireccionesCorrectas` comprueba direcciones y el byte vecino `0x8004`. `go vet` y los tests sin caché pasan con ambos perfiles. **No se encontró ningún test incorrecto.**
- **Contratos con `AGENTS.md`**: `core.Memoria32`, `core.Registros`, `core.Diagnostico`, `core.Estado` y `loader.Imagen` existen con los nombres exigidos; las aserciones de interfaz en `memoria_test.go:8` y `diagnostico_test.go:5` lo confirman. El formato JSON de `testdata/demo_minima.json` coincide con `id`, `bundle`, `version`, `entry`, `segments`, `simbolos`. **Descartado.**

## 6. Cobertura no alcanzada

- No se pudo ejecutar una prueba *nueva* que demostrara C1 sin escribir fuera de `docs/AUDITORIA-CODIGO.md`; el encargo prohíbe escribir en cualquier otro archivo. Por eso C1 se sostiene en cita `archivo:línea` y en la trazabilidad del parseador, no en un test ejecutado. El comando que lo probaría: un test que llame a `Cargar` con `segments:[{addr:"0x8000",data:"0102"},{addr:"0x8001",data:"0x"}]` y verifique que `Aplicar` no devuelve `ErrSolapamientoSegmentos`.
- No se ejecutaron `scripts/build.sh` ni `scripts/test.sh` completos: `go test ./...` incluye `cpu/` y `platform/`, explícitamente fuera de alcance. El OOM predicho en C2 no se reprodujo; se reporta como desviación de regla, no como fallo observado.
- La verificación con el perfil anterior a la actualización de `AGENTS.md` se conserva solo como evidencia histórica del encargo; la verificación válida es la del perfil nuevo (comando 4).
- No se auditó `cpu/`, `platform/` ni documentos, por encargo.

## 7. Veredicto final

**APROBAR CON CONDICIONES.** No hay errores que bloqueen la fase 2: los tests y `go vet` pasan en frío con el perfil vigente, los contratos coinciden y los centinelas se preservan. Quedan tres hallazgos `CONFIRMADO` (C1, C2, C3) y tres `INCIERTO`.

Condiciones verificables antes de cerrar:

1. Corregir C1 y añadir un test con un segmento `data:"0x"`; verificar con
   `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 -count=1 ./loader/...`
   → salida `ok nucleo/loader`.
2. Corregir C2 y ejecutar `./scripts/test.sh`, `./scripts/build.sh js` y
   `./scripts/build.sh wasi`, comprobando exit 0 y que `build/sonda.wasm` y
   `build/sonda.wasi.wasm` existen. Los comandos internos deben usar el perfil
   nuevo y `env` para `GOOS`/`GOARCH`.
3. Corregir C3 o documentar explícitamente que el constructor exige un
   `Diagnostico` no-typed-nil; verificar con un test que pase
   `(*RegistroEventos)(nil)` y provoque un acceso fuera de rango sin pánico.

**Conteo:** 3 hallazgos CONFIRMADO, 3 hallazgos INCIERTO.
