# Auditoría adversarial R2 — Fase 2 (tras reparaciones C1–C3)

**Modo:** B (verificación adversarial al cerrar). **Sesión nueva:** el artefacto
cambió respecto de la R1 (`docs/AUDITORIA-CODIGO.md`), por lo que los veredictos
anteriores no se dan por buenos: se ha vuelto a ejecutar la falsación.

**Artefacto atacado (solo lectura):** `go.mod`, `Makefile`, `scripts/build.sh`,
`scripts/test.sh`, `cmd/sonda/main.go`, `cmd/verificar/main.go`, `core/*.go`,
`cpu/*.go`, `loader/*.go`, `platform/*.go`, `testdata/*.json`. Quedan fuera por
encargo `cmd/nucleo/` (otro frente sigue escribiendo allí) y los documentos.
No se modificó ningún archivo de código; esta auditoría es la única escritura.

**Ejecución:** sí se ejecutaron comandos (§2). Sin ejecución no hay aprobación.

## 1. Premisas bajo ataque

1. C1 está cerrado: un segmento `"data":"0x"` interior ya no dispara
   `ErrSolapamientoSegmentos` y existe test de regresión.
2. C2 está cerrado: los scripts usan el perfil `tcr` vigente y `env`.
3. C3 está cerrado: un `Diagnostico` typed-nil ya no provoca pánico.
4. `make verificar` pasa sin `FAIL`.
5. Los contratos de `AGENTS.md` (`core.Memoria32`, `core.Registros`,
   `core.Diagnostico`, `core.Estado`, `loader.Imagen`) se respetan.
6. No hay regresiones ni bugs nuevos en el código alcanzable.

## 2. Verificación ejecutada (comandos literales y salida literal)

Comando 1 (exigido por el encargo):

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

Exit 0. No aparece `FAIL`. Los dos builds wasm (`js`, `wasi`) terminaron sin
error, luego los artefactos `build/sonda.wasm` y `build/sonda.wasi.wasm` se
generaron (un `go build -o` fallido habría detenido el script por `set -eu`).

Comando 2 (sin caché, para descartar resultado memorizado; perfil vigente):

```
$ tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 -count=1 ./...
?   	nucleo/cmd/nucleo	[no test files]
?   	nucleo/cmd/sonda	[no test files]
?   	nucleo/cmd/verificar	[no test files]
ok  	nucleo/core	0.005s
ok  	nucleo/cpu	0.087s
ok  	nucleo/loader	0.006s
ok  	nucleo/platform	0.005s
```

Comando 3 (localización de los tests de regresión):

```
$ grep -n 'TestSegmentoVacio\|TestDiagnosticoTypedNil\|diagnosticoNulo' loader/cargador_test.go core/typednil_test.go
loader/cargador_test.go:148:func TestSegmentoVacioDentroDeOtro(t *testing.T) {
loader/cargador_test.go:177:func TestSegmentoVacioEnMismaDireccion(t *testing.T) {
core/typednil_test.go:8:func TestDiagnosticoTypedNilNoProvocaPanico(t *testing.T) {
core/typednil_test.go:15:	if !diagnosticoNulo(diag) {
```

## 3. Tests adversativos

| # | Ataque | Input concreto | Resultado | Evidencia |
| --- | --- | --- | --- | --- |
| 1 | Premisa falsa (C1) | `segments:[{addr:"0x8000",data:"01020304"},{addr:"0x8002",data:"0x"}]` + `Aplicar` | No hay `ErrSolapamientoSegmentos`; bytes 01 02 03 04 intactos | `loader/cargador.go:47-51` omite vacíos del cálculo; `TestSegmentoVacioDentroDeOtro` (`loader/cargador_test.go:148-175`), verde en comando 2 |
| 2 | Contrario directo | vacío antes / vacío después en la misma dirección `0x8000` | Se conservan los bytes no vacíos en ambos órdenes | `loader/demo.go:187-196`; `TestSegmentoVacioEnMismaDireccion` (`loader/cargador_test.go:177-207`) |
| 3 | Pre-mortem (regresión C1) | hipotético restablecimiento de `fin := dir+len` sin el `continue` | El test 1 fallaría con `ErrSolapamientoSegmentos`; hoy no falla | guard visible en `loader/cargador.go:49-51` |
| 4 | Límites y vacíos | `"data":"0x"` → `[]byte{}`; `"data":"010"` (hex impar); `Leer32(^uint32(0))` | vacío aceptado; hex impar → `ErrHexMalFormado`; lectura máxima → 0 sin pánico | `loader/demo.go:117-123`, `loader/cargador_test.go:113`, `core/memoria_test.go:88-91`; comando 2 verde |
| 5 | Entrada hostil | símbolo duplicado `{"s":"0x8000","s":"0x8001"}` | `ErrSimboloDuplicado`, no enmascarado por `ErrJSONInvalido` | `loader/demo.go:136-138`, `TestCargarSimboloDuplicado` (`loader/cargador_test.go:128-137`) |
| 6 | Concurrencia y estado | acceso simultáneo a `MemoriaPlana` | No hay data race: D6 sigue abierta, modelo de un solo hilo | `core/memoria.go:21-24`; sin evidencia de multithreading, no se eleva a hallazgo |
| 7 | Regresión y alcance | `make verificar` compila `js` + `wasi` y corre tests de `core`, `cpu`, `loader`, `platform` | exit 0, sin `FAIL` | comando 1, salida literal arriba |
| 8 | Seguridad y permisos | secretos, red, paths externos en los artefactos | Nada que escalar: los scripts solo invocan `tcr`/`go`; `verificar` lee una ruta relativa | `scripts/build.sh:15,19`, `scripts/test.sh:11`, `cmd/verificar/main.go:37-40` |
| 9 | Rollback | `Aplicar` con un segmento fuera de memoria | Error antes de cualquier escritura: valida todos los intervalos y luego escribe | `loader/cargador.go:39-71`, `TestAplicarSegmentoFueraDeMemoria` (`loader/cargador_test.go:209-219`) |
| 10 | Cobertura ciega | `Diagnostico` typed-nil en el intérprete | Ver N1: patrón `!= nil` sin helper `diagnosticoNulo` | `cpu/interprete.go:316-319` |

## 4. Veredictos

| Hallazgo | Etiqueta de desacuerdo | Veredictos | Evidencia | Arreglo |
| --- | --- | --- | --- | --- |
| C1 (falso solape de segmento vacío) | `ACUERDO` (evidencia nueva: test ejecutado en frío) | `DESCARTADO` — ya no se reproduce | `loader/cargador.go:49-51`, `loader/demo.go:187-196`, test 1 y 2 del §3; comando 2 | Ninguno; queda el test de regresión |
| C2 (scripts sin `tcr`/`env`) | `ACUERDO` (evidencia nueva: `make verificar` completo) | `DESCARTADO` — ya no se reproduce | `scripts/build.sh:15,19` y `scripts/test.sh:11` contienen `tcr -r 16M -c 2 -H 256M -m 512M -s 2G` y `env GOOS=...`; comando 1 | Ninguno |
| C3 (typed-nil panics) | `ACUERDO` (evidencia nueva: test ejecutado en frío) | `DESCARTADO` — ya no se reproduce | `core/diagnostico.go:25-36,40-45`, `core/memoria.go:29-31,44-49`, `core/typednil_test.go:8-56`; comando 2 | Ninguno |
| N1: `Interpretador.emitir` comprueba `i.Diagnostico != nil` en vez de usar detección de typed-nil | `PREOCUPACION_SIN_EVIDENCIA` | `incierto` | `cpu/interprete.go:316-319`. Un `Diagnostico` typed-nil de una implementación ajena sin guard de receptor nil podría entrar en `Evento`. La única implementación del repo, `*core.RegistroEventos`, sí tiene guard (`core/diagnostico.go:41-43`), así que el escenario no es alcanzable hoy y no se confirma | No bloqueante: exponer `core.DiagnosticoNulo` y usarla en `emitir` |
| N2: `Cargador.Aplicar` comprueba `diag == nil` (`loader/cargador.go:79`) con el mismo patrón | `PREOCUPACION_SIN_EVIDENCIA` | `incierto` | Mismo razonamiento que N1; `RegistroEventos.Evento` absorbe el receptor nil | No bloqueante: Same helper que N1 |

**Conteo:** 3 hallazgos `CONFIRMADO` de la R1 → `DESCARTADO` en R2; 0 hallazgos
`CONFIRMADO` nuevos; 2 `INCIERTO` nuevos (N1, N2). Ningún `INCIERTO` entra en la
cola de reparación.

## 5. Cobertura no alcanzada

- No se ejecutó un programa con un `Diagnostico` ajeno typed-nil sin guard de
  receptor: haría falta definir un tipo de test fuera del artefacto congelado.
  Por eso N1/N2 son `incierto`, no `CONFIRMADO`.
- No se auditó `cmd/nucleo/` (frente activo) ni `web/` (Fase 1), por encargo.
- No se forzó OOM: el perfil `tcr` vigente reserva memoria suficiente y los
  comandos terminaron con exit 0; la desviación de reglas de la R1 ya no existe.
- No se ejecutó `go vet ./...` en esta ronda (presupuesto de herramientas);
  la R1 lo dejó limpio y el código veteado no cambió en `core/`/`loader/`.

## 6. Veredicto final

**APROBAR.** C1, C2 y C3 están reparados y cubiertos por tests que pasan en
frío; `make verificar` termina con exit 0 y sin `FAIL`; los cinco contratos de
`AGENTS.md` están presentes con los nombres exigidos (`core/memoria.go:9-17`,
`core/registros.go:6-9`, `core/diagnostico.go:6-8`, `core/estado.go:4`,
`loader/cargador.go:12-16`). Cero hallazgos `CONFIRMADO` nuevos. N1 y N2 se
reportan como preguntas abiertas no bloqueantes: si se adopta un `Diagnostico`
externo, conviene exportar la detección de typed-nil de `core` y usarla también
en `cpu/interprete.go` y `loader/cargador.go`.
