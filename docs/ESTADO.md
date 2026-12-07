# Estado ejecutivo del proyecto — Emular/IOS

> Fotografía del estado a 2026-11-27 tras la auditoría R2 de la Fase 0, la
> auditoría R2 de código, el cierre de la Fase 3 y `make verificar-todo`. Deriva de
> [`DECISIONES.md`](DECISIONES.md), de los informes de auditoría y del estado
> observable del directorio. No toma decisiones nuevas: el usuario confirmó D5
> y D6, por lo que el resumen es **6 CONFIRMADA / 0 ABIERTA**.

## 1. Estado de las fases

| Fase | Nombre | Estado | Base verificable |
| --- | --- | --- | --- |
| Fase 0 | Entorno y toolchain | **CERRADA** | Auditoría R2 [`AUDITORIA-FASE0-R2.md`](AUDITORIA-FASE0-R2.md): veredicto `APROBAR`, 0 hallazgos `CONFIRMADO` nuevos; C1–C7 e I6 verificados como reparados/descartados (`:117-121`). Go 1.27.4 y targets `js/wasm` + `wasip1/wasm` confirmados. |
| Fase 1 | Diseño visible | Servida; sin cierre formal declarado | Launcher + debugger (D4) en `web/`; servidor 8765 vivo y verificado por HTTP (`200 27417`). |
| Fase 2 | Construcción correcta | **CERRADA sin condición** | `make verificar` pasa sin `FAIL`: dos builds WASM y paquetes `core`, `cpu`, `loader`, `platform` en `ok` (salida literal en §3). [`AUDITORIA-CODIGO-R2.md`](AUDITORIA-CODIGO-R2.md) (120 líneas) dio veredicto `APROBAR` con 0 hallazgos `CONFIRMADO` nuevos: no queda ninguna condición pendiente. |
| Fase 3 | Funcionalidad | **CERRADA con evidencia** | Motor ARMv7 real en `maquina/` y `cmd/engine` (`window.NucleoMotor`), 12 demos e IPA propio ejecutado con dyld real (2 dependencias resueltas), Thumb-2 ampliado (B\<cond\>.W, TBB, MOV registro, LDRSB registro, ADD.W/SUB.W, PUSH.W/POP.W, LDRD/STRD, TST/CMN/MVN), AArch64 integrado y ampliado (26 vectores dorados), enlace perezoso dyld, hilos cooperativos y Web Workers con SharedArrayBuffer (COOP/COEP), PUSH/POP Thumb16, recompilación A32→WASM ampliada con benchmark D5 y UI real. Verificación CDP en cinco fases. Informes en [`FASE3-FUNCIONAL.md`](FASE3-FUNCIONAL.md) y [`LIMITES-D1-D6.md`](LIMITES-D1-D6.md). |

Regla de paso (ver [`VISION.md`](VISION.md)): D1–D6 están `CONFIRMADA`
(**6 CONFIRMADA / 0 ABIERTA**). Fase 3 puede avanzar con intérprete (D5) y un
solo hilo cooperativo (D6) sin esperar decisiones pendientes; la recompilación
a WASM y los hilos quedan como fases posteriores que exigen evidencia.

## 2. Auditorías

- [`AUDITORIA-FASE0.md`](AUDITORIA-FASE0.md) (168 líneas): ronda 1; hallazgos
  C1–C7, aplicados posteriormente por los dueños.
- [`AUDITORIA-FASE0-R2.md`](AUDITORIA-FASE0-R2.md) (126 líneas): ronda 2,
  adversarial, sobre las reparaciones. **Veredicto `APROBAR`**: 0 hallazgos
  `CONFIRMADO` nuevos, C1–C7 e I6 verificados como reparados/descartados.
  Quedan preguntas `INCIERTO` informativas (I1 en `FRAMEWORKS.md:139`), que no
  bloquean el cierre. **Fase 0: CERRADA.**
- [`AUDITORIA-CODIGO.md`](AUDITORIA-CODIGO.md) (126 líneas): ronda 1 de la
  auditoría de código; sus hallazgos constan en ese documento.
- [`AUDITORIA-CODIGO-R2.md`](AUDITORIA-CODIGO-R2.md) (120 líneas): ronda 2,
  adversarial, de la auditoría de código. **Veredicto `APROBAR`**: 3 hallazgos
  `CONFIRMADO` de la R1 `DESCARTADO` en R2, 0 hallazgos `CONFIRMADO` nuevos y
  2 `INCIERTO` informativos (N1, N2) que no bloquean. **Fase 2: CERRADA** sin
  condición.

## 3. Verificación de la Fase 2 — `make verificar`

Comando literal ejecutado:

```
make verificar
```

Salida literal:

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

Sin `FAIL`: los dos builds WASM se completan y los cuatro paquetes quedan en
`ok`; `cmd/nucleo`, `cmd/sonda` y `cmd/verificar` declaran `[no test files]`.
Nota de procedencia: esta salida se reprodujo en el directorio del proyecto; no
se encontró una copia literal del informe del frente `core` en los archivos
accesibles. Coincide con los hechos reportados por ese frente y añade la línea
de `cmd/nucleo`, creada después para la Fase 3.

## 4. Toolchain, perfil `tcr` y servidor

- Go **1.27.4**; targets confirmados con `go tool dist list`: `js/wasm` y
  `wasip1/wasm`.
- RAM total del entorno: **764 MiB**. Perfil operativo vigente para operaciones
  pesadas: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G <cmd>`.
- Las variables de entorno van precedidas de `env` dentro de `tcr`, por ejemplo:
  `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env GOOS=js GOARCH=wasm go build ...`.
- Los scripts invocados por `make verificar` ya aplican ese perfil en su
  interior, por lo que el objetivo `verificar` no se envuelve de nuevo en `tcr`.
- Servidor local vivo en el puerto fijo **8765**, arrancado con
  `python3 -m http.server 8765 --directory web`.
  Verificación ejecutada:
  `curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html`
  → salida literal: `200 27417`.

## 5. Entregables de la Fase 2

| # | Entregable | Estado observado |
| --- | --- | --- |
| 1 | Esqueleto Go (`go.mod`, `Makefile`, `scripts/`, `cmd/sonda/`) | Presente; artefactos en `build/` |
| 2 | `core` | `ok` |
| 3 | `cpu` | `ok` |
| 4 | `loader` | `ok` |
| 5 | `platform` | `ok` |
| — | Arnés `cmd/verificar/` | Presente, `[no test files]` |

## 6. Fase 3 cerrada

| Pieza | Ubicación | Estado |
| --- | --- | --- |
| Ejecutor end-to-end | `cmd/nucleo/` | Usa `maquina`; respeta `modo` y para en `SVC #0` |
| Motor real `js/wasm` | `cmd/engine/`, `web/sonda.wasm` | `window.NucleoMotor` con API documentada |
| Demos propias | `web/demos/*.json`, `testdata/bin/demo_dyld.bin` | 11 demos con expectativas en `maquina/maquina_test.go` |
| Carga Mach-O/IPA | `loader/macho.go`, `loader/ipa.go`, `loader/dyld.go` | ARM32 little-endian: segmentos, LC_MAIN, N_SECT y resolución N_UNDF → `Imagen`; tests sintéticos |
| Arranque y UI real | `web/arranque.js`, `web/demos.js` | Registros, banderas, memoria, desensamblado y eventos reales |
| Verificación | `scripts/cdp-check.mjs`, `scripts/engine-check.mjs` | `"ok": true`, cero errores de consola |
| Informe | [`FASE3-FUNCIONAL.md`](FASE3-FUNCIONAL.md) | Capacidades, API, evidencia literal y límites |

El modo de ejecución (D5: intérprete para V1 y V3) y el modelo de hilos (D6:
un solo hilo cooperativo) están `CONFIRMADA` y se han respetado sin excepción.

## 7. Siguiente paso concreto

1. Fase 3 queda **CERRADA**: `make verificar-todo` termina con código 0; el
   motor ejecuta 8 demos reales y el debugger refleja su estado (evidencia en
   [`FASE3-FUNCIONAL.md`](FASE3-FUNCIONAL.md) §4).
2. Trabajo posterior, sólo con evidencia que lo justifique: IPA reales (D3),
   AArch64 (D1), recompilación a WASM (D5) o hilos (D6), y paridad `wasip1`
   cuando exista un runtime WASI en el entorno.

El inventario documental completo está en [`INDICE.md`](INDICE.md).

## Actualización 2026-12-08

Estado de los frentes tras la sesión de correcciones ISA y optimización
(detalle con comandos y salidas literales en [`REGISTRO.md`](REGISTRO.md)).

### Funciona y está verificado
- **IPA iPad (`mm3freeipad.ipa`)**: ejecuta el nivel con física y render reales
  - bola rodando sobre el suelo (contacto consistente, `dist=-1.1795`),
  19/19 objetos y 19 texturas dibujados, buffer de profundidad activo.
- **Correcciones ISA** con pruebas: VMLS/VNMLS escalares (causa del contacto
  invertido), VDIV.F64, VSQRT.F64, campos de registro D/N/M en VFP, banco VFP
  de 64 registros (d0-d31), VMOV Rt,Dm[x] y varias familias NEON A32 con
  máscaras derivadas de capstone.
- **Rendimiento**: ~37 % (caché de `os.Getenv` en la ruta caliente) + ~10 %
  (tamaño de memoria cacheado en el intérprete), medidos con A/B interleado.

### Bloqueado sin referencia externa
- **Nivel terminado**: `level_end_check` no se ejecuta en el nivel 0 porque
  `_currentlevel` es la cadena `"level0"` y la tabla del handler contiene
  `"level1".."level8"`; los niveles 1-8 no son alcanzables (botones del menú a
  0 y sin clave de nivel en NSUserDefaults). Requiere una referencia del
  juego o del dispositivo.
- **Referencia de imagen de la v1.3**: su framebuffer canónico documentado
  (`42038/0x929D18E4F0C0285`) no se reproduce tras las correcciones ISA y no
  hay imagen real con la que validar. Requiere una referencia visual externa.
- **Repunte de 27,5 M**: explicado como `pow(1.3, _frame_rate_multiplier)` con
  `SIO2window+0x30` sin inicializar (basura de pila recortada al máximo); sin
  confirmación en hardware.
- **NEON/VFP estático restante**: las familias que quedan en el binario
  (media precisión, VLDM/VSTM de varios registros, VMOV inmediato de NEON) no
  se ejecutan en este IPA (`IOS_DEBUG_COPROC` = 0 en 30 M pasos) y su
  codificación es ambigua o su modelado se revirtió por corromper la carga;
  documentadas en REGISTRO.md.

## Actualización 2026-12-10

Estado de los frentes tras las sesiones de ISA, entrada y reloj (detalle con
comandos y salidas literales en [`REGISTRO.md`](REGISTRO.md)).

### Funciona y está verificado
- **IPA iPad (`mm3freeipad.ipa`)**: ejecuta el nivel con física y render
  reales. Perfil de dispositivo automático desde `UIDeviceFamily` (iPad
  768×1024) o forzado con `IOS_PERFIL`; la v1.3 (familia 1) sigue en 320×480.
- **Cobertura ISA**: la auditoría NEON/VFP estática pasó de 648 formas al
  inicio de la sesión a 52, todas ellas codificaciones inválidas o ambiguas
  (`VLDM/VSTM/VMOV` con imm8 fuera del banco o bit 4 = 0). La auditoría sobre
  PCs realmente ejecutadas no encontró ninguna instrucción sin modelo.
- **Reloj**: el dt lo calcula el HLE `svcSwap`; la app lo compara en segundos
  (corregido, antes se guardaban milisegundos). Con `IOS_STEPS_PER_MS=42000`
  el dt es ~16,7 ms, la EMA converge y el factor 79 desaparece. Por defecto se
  mantiene la escala acelerada (1000) para no romper los gates.
- **Rendimiento**: reducciones medidas de CPU de usuario (−40 %, −11,5 %,
  −4 %) con traza y framebuffer idénticos.

### Investigado y no conectado
- **Inclinación → física**: la gravedad es constante `(0,0,-10)`
  (`sio2PhysicSetGravity` con un único llamador), el acelerómetro alimenta la
  calibración, el thumb-pad es vestigial (sus `x/y` no se leen) y el par del
  giroscopio o desvía la ruta o nunca se aplica. La bola se mueve sólo por
  pendientes.
- **Fin de nivel**: `level_handler` corre desde ~30 M pasos (antes `_paused`
  vale 1) y tiene un caso especial para level0. Las puertas están en
  (137,37) y (138,−80); la bola pasa por x=137 con y≈−3,7, así que la
  comprobación X se cumple pero la Y no.

### Referencias internas
- **Framebuffer de la v1.3**: el valor canónico antiguo
  (`0x929D18E4F0C0285`) procedía de otra época del emulador y no es
  reproducible. La referencia actual es propia y de regresión, no de
  fidelidad: 14000000 pasos → `88426 px, trama=0x71A1069E8A5691CB`,
  viewport 358×247 (ver REGISTRO).

### Herramientas añadidas
`cmd/vfpauditoria`, `cmd/isauditoria`, `cmd/vfpregla`, `scripts/isa_capstone.py`,
`IOS_DUMP_PCS`, `IOS_DUMP_STUB`, `IOS_DUMP_VLDM`, `IOS_SP_TRACE`,
`IOS_HOOK_DIR/LEN`, `IOS_BREAK_VF`, `IOS_BREAK_RANGE_CAP`, `IOS_PERFIL`,
`IOS_STEPS_PER_MS`.
