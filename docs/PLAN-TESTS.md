# Plan de pruebas del emulador de iOS (Go → WASM)

> **Resumen.** Este plano describe, en conceptos y sin código, cómo verificar de
> forma coherente los paquetes `core`, `cpu`, `loader` y `platform` del
> emulador, con paridad entre `go test` nativo, `wasip1` y el navegador.
> Cubre la pirámide de tests, los vectores dorados del subconjunto A32/Thumb
> del primer hito, su formato y convención de nombres, los criterios de paridad
> entre los tres destinos, qué se mide (y qué no se mide todavía), la aceptación
> de V1 (demo propia corriendo con registros y memoria visibles) y el protocolo
> de reporte de fallos con evidencia reproducible. Respeta D1–D6 (confirmadas):
> D5 fija el intérprete para V1/V3 con recompilación solo si hay benchmark, y D6
> fija un solo hilo cooperativo con `SharedArrayBuffer`/workers diferidos. Es un
> plano de pruebas: sin código ni lectura de código externo.

**Estado:** plano de pruebas, fases 2 y 3. El paquete `core` ya existe en el
árbol de trabajo (archivos de estado, registros, memoria y diagnóstico); `cpu`,
`loader` y `platform` son paquetes previstos. Por eso los comandos de la
sección 7 son los literalmente planeados para cuando existan, y la verificación
de este entregable es documental (`wc -l`, `head -n 12`).

---

## 0. Alcance, paquetes y decisiones vinculantes

Este plano reparte la verificación por cuatro paquetes. El mapa es de
responsabilidad, no de nombres de función:

| Paquete | Responsabilidad que se prueba | Frontera que no debe cruzar |
| --- | --- | --- |
| `core` | Máquina de estados del motor, banco de registros, memoria de invitado, diagnóstico y contratos compartidos | No decodifica instrucciones ni parsea Mach-O |
| `cpu` | Decodificación y ejecución A32/Thumb, banderas, instantánea determinista para el debugger | No gestiona hilos ni frameworks (D6: un solo hilo cooperativo) |
| `loader` | Cabecera y comandos de carga Mach-O de 32 bits, mapa de segmentos, punto de entrada, símbolos resueltos o huecos | No ejecuta código de la imagen |
| `platform` | Adaptador de host: `PuenteWASM`, puertos de gráficos/entrada/audio/archivos y shell. Hoy representado por `cmd/sonda` y `web` | No contiene lógica de emulación; es el único sitio con `syscall/js` |

Decisiones que fijan el plano:

- **D1 (CONFIRMADA):** ARMv7 de 32 bits, A32 + Thumb. Toda expectativa de
  registro, dirección y opcode es de 32 bits. AArch64 no tiene vectores aquí.
- **D2 (CONFIRMADA):** navegador `js/wasm` es el objetivo primario; `wasip1`
  es el arnés de CI y tests. La paridad entre ambos es obligatoria, no opcional.
- **D3 (CONFIRMADA):** las fixtures y la demo son propias. No se usan IPA de
  terceros, ni binarios cifrados, ni dependencias externas en los vectores.
- **D4 (CONFIRMADA):** launcher y debugger son parte del criterio de «hecho»;
  por tanto se prueban como superficie observable, no solo como estado interno.
- **D5 (CONFIRMADA):** intérprete para V1 y V3; recompilación a WASM solo si un
  benchmark la justifica. Los tests se escriben contra el `ContratoCPU`, nunca
  contra un backend concreto, para que un futuro backend pueda ejecutarlos sin
  reescribir las expectativas.
- **D6 (CONFIRMADA):** un solo hilo cooperativo; `SharedArrayBuffer` y workers
  diferidos. No se afirma paralelismo; los tests de concurrencia quedan
  explícitamente fuera de V1.

Regla de oro: **el núcleo (`core`, `cpu`, `loader`) no importa `syscall/js`**.
Esa es la condición que hace posible la paridad de la sección 3. Si aparece una
dependencia del navegador en esos paquetes, el fallo se clasifica como del
cambio, no como divergencia de adaptador.

---

## 1. Pirámide de tests

Cuatro niveles, de menor a mayor coste. Un nivel superior solo se ejecuta
cuando el inferior está verde; un fallo en el nivel bajo no se «arregla»
relajando el nivel alto.

| Nivel | Nombre | Paquetes | Qué verifies | Cuándo corre |
| --- | --- | --- | --- | --- |
| L0 | Unitarios de decodificación | `cpu` | Opcode → familia/rutina y condición; sin ejecutar efectos sobre memoria | Cada cambio en tablas o decodificador |
| L1 | Unitarios de ejecución | `cpu`, `core` | Estado inicial → estado final: registros, banderas, PC, memoria, eventos | Cada cambio en semántica de instrucción o memoria |
| L2 | Unitarios de carga | `loader` | Cabecera y comandos → segmentos, permisos, entry point, símbolos | Cada cambio en el cargador o en fixtures |
| L3 | Integración demo → render | `core`, `cpu`, `loader`, `platform` | Demo propia cargada y ejecutada hasta un frame reconocible con launcher y debugger | Cada cambio que toque contratos entre paquetes; smoke en cada cambio de CI |

Los niveles L0–L2 se ejecutan en los tres destinos (nativo, `wasip1`,
navegador) siempre que el coste lo permita; L3 se ejecuta completo en `wasip1`
y como smoke en navegador headless. La pirámide es de **expectativas**, no de
cantidad: un opcode cubierto por un vector dorado pesa más que diez aserciones
deestructura  sin semántica.

---

## 2. Vectores dorados del primer hito (A32/Thumb)

### 2.1 Subconjunto cubierto

Según el alcance del primer hito, entran en la batería dorada:

- Movimiento y aritmética lógica y aritmética sencillas, **con sus banderas**.
- Saltos incondicionales y condicionales, y comparaciones.
- Carga y almacenamiento de palabras y bytes, con direccionamiento inmediato
  y por registro.
- Las formas Thumb de 16 bits correspondientes a esas familias.
- Al menos una interceptación por dirección hacia el host (llamada HLE de
  prueba), para verificar el puente sin frameworks reales.

Quedan **fuera** de la batería dorada del primer hito, y por tanto no se
cuentan como fallo si no existen: Thumb-2 de 32 bits, CP15, excepciones y modos
privilegiados, registros bancados, NEON/SIMD del invitado e instrucciones de
sistema. AArch64 está diferido por D1.

### 2.2 Formato de un vector

Cada vector es un registro autocontenido. Se describe por campos, sin sintaxis
de implementación:

| Campo | Contenido | Por qué se exige |
| --- | --- | --- |
| `id` | Identificador único estable (ver §2.3) | Permite citar el fallo sin pegar el vector |
| `destino` | `A32` o `Thumb16` | Fija la longitud y la tabla de decodificación |
| `codificacion` | Valor del opcode y su byte/halfword seguro, con endianness declarado | Detecta errores de lectura de endianness |
| `registros_in` | Valores iniciales de R0–R15 y del registro de estado (N/Z/C/V y modo) | Hace reproducible el estado de partida |
| `memoria_in` | Pares dirección → bytes de las regiones que el caso toca | Aísla el caso de esfuerzos de memoria previos |
| `presupuesto` | Número máximo de pasos de ejecución | Evita bucles infinitos y hace comparable la traza |
| `salida_esperada` | Registros finales, banderas, PC, bytes escritos y eventos/traps | Es la aserción dorada |
| `traza_esperada` | Secuencia acotada de familias ejecutadas, o su huella | Diagnostica dónde divergió, no solo que divergió |
| `origen` | De dónde sale la expectativa: cálculo a mano, documentación arquitectural o demo propia | Evita circularidad (comparar contra el propio emulador) |
| `semilla` | Semilla de reloj/aleatorio cuando el caso la use | Condición de determinismo en `wasip1` y navegador |

Dos reglas de formato:

1. La expectativa **nunca se genera ejecutando el emulador**. Se calcula a mano
   o se deriva de la documentación de la arquitectura; si se regenera desde el
   código, el vector deja de ser dorado.
2. Si el caso produce frame o traza larga, se guarda una **huella** (resumen
   corto del contenido) junto al volcado legible. La huella es lo que se compara
   entre destinos; el volcado es lo que se lee al diagnosticar.

### 2.3 Convención de nombres

Formato: `<destino>-<familia>-<forma>-<caso>`

- `destino`: `a32` o `thumb16`.
- `familia`: `data`, `branch`, `cmp`, `ldst`, `hle` (interceptación).
- `forma`: `imm`, `reg`, `cond`, `byte`, `word`, según corresponda.
- `caso`: número de tres dígitos, más un sufijo opcional de bandera
  (`-n`, `-z`, `-c`, `-v`) cuando el caso existe para esa bandera.

Ejemplos conceptuales: `a32-data-mov-imm-001`, `a32-data-add-reg-004-c`,
`a32-branch-cond-002-z`, `thumb16-ldst-word-003`, `hle-trap-001`.

Ubicación conceptual: los vectores viven bajo un árbol de datos de prueba
por paquete (`testdata/golden/<paquete>/<destino>/`), separados de los tests
que los consumen. El nombre del archivo coincide con el `id` del vector. Un
cambio en un vector existente debe explicarse en el informe: cambiar una
expectativa dorada es una decisión, no un ajuste silencioso.

---

## 3. Criterios de paridad entre los tres destinos

| Destino | Comando base | Qué produce | Qué se compara |
| --- | --- | --- | --- |
| Nativo | `tcr go test ./...` | Estado funcional y trazas | Registros, banderas, memoria, huella de traza |
| `wasip1` | `tcr env GOOS=wasip1 GOARCH=wasm go test ./...` | Igual que el nativo, con reloj y aleatorio fijados | Mismo conjunto de aserciones; frame por volcado/huella, nunca canvas |
| Navegador `js/wasm` | `make build-js` + smoke en Chromium headless | Arranque, glue, canvas, eventos, frame | Misma huella de frame y mismo estado expuesto por el debugger |

Reglas de paridad:

1. **Cero divergencia funcional.** Un mismo vector debe dar el mismo estado
   final en los tres destinos. No hay tolerancia en registros, banderas ni
   contenidos de memoria.
2. **Las diferencias permitidas son solo de ejecución**, no de resultado:
   milisegundos por frame, tiempo de compilación del módulo, tamaño transferido
   y pausas de recolección de basura. Se documentan, no se igualan.
3. **Reloj y aleatorio controlados.** En `wasip1` se fijan mediante semilla; en
   navegador el reloj del invitado lo suministra el arnés, no `performance.now`
   real. Si un test depende del tiempo wall-clock, no es reproducible y no se
   acepta como prueba de paridad.
4. **Diagnóstico de divergencias.** Si nativo y `wasip1` coinciden pero el
   navegador no, la causa probable es el adaptador (`platform`) o una
   dependencia de temporización; no se culpa al núcleo sin evidencia. Si
   divergen nativo y `wasip1`, la causa está en el núcleo o en una semilla no
   fijada.
5. **Matriz de CI:** compilar ambos targets en cada cambio, ejecutar la suite
   `wasip1` completa y un smoke de navegador. Los artefactos compilados se
   cachean por hash de fuentes para que la comparación sea estable.
6. **El adaptador WASI no emula canvas.** Verifica el frame por volcado y
   aserción. El navegador verifica el mismo volcado convertido a píxeles. Si
   las dos representaciones difieren, se reporta con el `id` del vector.

---

## 4. Qué se mide y qué NO se mide aún

### Se mide

- Corrección funcional del subconjunto A32/Thumb: registros, banderas, PC,
  memoria y eventos de cada vector dorado.
- Reproducibilidad: mismo vector → misma huella en nativo, `wasip1` y
  navegador.
- Carga: segmentos mapeados, permisos respetados, punto de entrada alcanzado,
  símbolos clasificados como resueltos, débiles o hueco intencionado.
- Cobertura HLE: qué símbolos están implementados y cuáles dispararon
  `LlamadaNoImplementada`, para que un hueco nunca sea un fallo silencioso.
- Integración: primer frame reconocible de la demo propia y coherencia entre
  el estado que muestra el debugger y el estado real del núcleo.
- Métricas de ejecución en navegador: tiempo hasta primer frame, ms por frame,
  pausas de GC, tamaño transferido y coste de compilación del módulo.

### NO se mide todavía

- Rendimiento de JIT frente a intérprete: D5 confirma intérprete para V1/V3 y
  difiere la recompilación a WASM hasta que un benchmark la justifique; medirlo
  ahora sería medir una implementación inexistente.
- AArch64 / A64, MMU completa con tablas y TLB, NEON/SIMD del invitado,
  coprocesador CP15, modos privilegiados y registros bancados.
- Concurrencia real, `SharedArrayBuffer`, `Atomics.wait` ni paralelismo de
  hilos: D6 confirma un solo hilo cooperativo y difiere SAB/workers; D2 no
  incluye hilos.
- IPA reales, cifrado/FairPlay, firma, code signing ni dependencias dinámicas
  externas: diferidos por D3.
- Composición fiel de UIKit, GPU emulada a nivel de comandos, ni latencia
  garantizada de audio. El supuesto declarado es framebuffer plano y audio por
  lotes.

---

## 5. Criterios de aceptación para V1

V1 se declara aceptado solo cuando **todas** las condiciones siguientes se
cumplen y sus comandos y salidas quedan pegados en el informe de cierre:

1. Los paquetes `core`, `cpu`, `loader` y `platform` compilan y sus tests
   unitarios pasan en nativo: `tcr go test ./...`.
2. La suite pasa bajo `wasip1`: `tcr env GOOS=wasip1 GOARCH=wasm go test ./...`.
3. Los artefactos se producen: `make build-js` y `make build-wasi` terminan sin
   error y dejan el módulo en `build/`.
4. La página abre en navegador headless, el launcher muestra la demo propia y
   al seleccionarla el diagnóstico reporta `ENTRY alcanzado`.
5. Aparece un frame reconocible en canvas y su huella coincide con el volcado
   dorado obtenido en `wasip1`.
6. El debugger expone **registros y memoria visibles**, con valores iguales a
   la instantánea determinista del `ContratoCPU` para el mismo vector.
7. El panel de diagnóstico lista los símbolos HLE implementados y los huecos
   `LlamadaNoImplementada`; no hay fallos silenciosos.
8. No se ha copiado código externo ni se ha usado un IPA de terceros.
9. D5 y D6 están CONFIRMADA: el informe afirma el intérprete como estrategia de
   V1/V3 y un solo hilo cooperativo, sin afirmar concurrencia ni recompilación.

Si falta el punto 6, V1 **no** está terminado aunque el frame correcto aparezca:
«registros/memoria visibles» es requisito de D4, no adorno del debugger.

---

## 6. Cómo reportar un fallo con evidencia reproducible

Todo informe de fallo incluye, en este orden:

1. **Comando literal y directorio de ejecución**, con el prefijo `tcr`
   cuando corresponda, y el código de salida.
2. **Salida literal relevante**: archivo, línea y aserción. Se pega el fragmento
   que falla, no el log completo; para logs largos se da la ruta y un extracto.
3. **Identificador del vector dorado** (`id` de §2.3) y semilla usada.
4. **Destino** (nativo / `wasip1` / navegador), versión de Go, motor del
   navegador y runtime WASI empleados.
5. **Estado obtenido frente a esperado**, en forma de diferencia de registros,
   banderas, memoria o huella de traza/frame.
6. **Clasificación**: fallo del cambio (el test nuevo o el tocado rompe) o
   fallo preexistente (falla igual sin el cambio). Para decidirlo se razona con
   `git diff` / `git log`; no se usa `git stash`, que puede ocultar trabajo
   ajeno. Si hace falta aislar el estado base, se pide al orquestador un
   worktree.
7. **Siguiente vía concreta**, aunque el diagnóstico sea insuficiente: qué
   vector o qué adaptador se aísla a continuación. No se cierra un fallo con
   «no verificable» sin decir qué falta para verificarlo.

Regla de higiene: no se pegan secretos ni rutas absolutas de fuera del proyecto
en el informe; no se sustituye la salida real por una descripción de lo que
«debería» haber ocurrido.

---

## 7. Tabla de casos concretos

Los comandos son los previstos literalmente cuando cada paquete exista; hoy
`cpu`, `loader` y `platform` aún no están en el árbol, por lo que esos comandos
no se han ejecutado en esta sesión (ver §9).

| ID | Nivel / paquete | Entrada | Salida esperada | Comando de verificación |
| --- | --- | --- | --- | --- |
| C-01 | L0 / `cpu` | Opcode A32 `MOV` inmediato con registro destino | Familia `data`, forma `imm`, banderas sin cambio | `tcr go test ./cpu -run TestDecodeA32MovImm` |
| C-02 | L0 / `cpu` | Halfword Thumb16 de `ADD` registro | Selección de tabla plana Thumb de 16 bits | `tcr go test ./cpu -run TestDecodeThumb16AddReg` |
| C-03 | L0 / `cpu` | Opcode con campo de condición no satisfecho | Decodificación válida, ejecución omitida | `tcr go test ./cpu -run TestDecodeConditionFailed` |
| C-04 | L1 / `cpu` | Vector `a32-data-add-reg-004-c` | Registro destino y bit C finales según dorado | `tcr go test ./cpu -run TestGoldenA32AddCarry` |
| C-05 | L1 / `cpu` | Vector `a32-branch-cond-002-z` con Z=1 | PC redirigido; con Z=0, PC secuencial | `tcr go test ./cpu -run TestGoldenA32BranchCond` |
| C-06 | L1 / `cpu`, `core` | Vector `thumb16-ldst-word-003` sobre región escribible | Palabra escrita, dirección alineada, sin trap | `tcr go test ./cpu ./core -run TestGoldenThumbLoadStore` |
| C-07 | L1 / `cpu` | Vector `hle-trap-001`: salto a dirección interceptada | Evento hacia el host, sin ejecutar bytes de la imagen | `tcr go test ./cpu -run TestHostTrap` |
| C-08 | L1 / `core` | Instantánea de registros tras la misma secuencia, dos veces | Dos instantáneas byte-idénticas | `tcr go test ./core -run TestRegisterSnapshotDeterministic` |
| C-09 | L1 / `core` | Escritura fuera de región y lectura de región sin permiso | Error validado, sin acceso a memoria del host | `tcr go test ./core -run TestMemoryBounds` |
| C-10 | L1 / `core` | Secuencia `APAGADO → ARRANQUE → CARGA → EJECUCION → PAUSA` | Transiciones legales; el resto rechazado | `tcr go test ./core -run TestCycleStates` |
| C-11 | L2 / `loader` | Fixture Mach-O 32-bit propio con dos segmentos y entry declarado | Segmentos mapeados con permisos y entry correcto | `tcr go test ./loader -run TestLoadMachO32Fixture` |
| C-12 | L2 / `loader` | Símbolo referenciado con proveedor registrado | Dirección resuelta y traza de resolución | `tcr go test ./loader -run TestResolveSymbol` |
| C-13 | L2 / `loader` | Símbolo sin proveedor, declarado hueco intencionado | `LlamadaNoImplementada` con nombre, no fallo silencioso | `tcr go test ./loader -run TestMissingSymbolReported` |
| C-14 | L2 / `loader` | Recurso de demo con ruta fuera del bundle | Negativa con error comprensible, sin filtrar ruta del host | `tcr go test ./loader -run TestResourceOutsideBundle` |
| C-15 | L3 / todos | Misma demo en nativo y `wasip1`, reloj fijado | Misma huella de traza y de frame | `tcr env GOOS=wasip1 GOARCH=wasm go test ./... -run TestDemoGolden` |
| C-16 | L3 / `platform` | Página servida con MIME `application/wasm`, demo seleccionada | `ENTRY alcanzado`, frame en canvas y debugger con registros/memoria | `make build-js` y smoke en Chromium headless |
| C-17 | L3 / todos | `make verificar` (compila ambos targets y corre la suite) | Salida sin error; artefactos en `build/` | `tcr make verificar` |

La tabla es la lista mínima de V1. Un caso que falle se cita por su ID en el
informe del §6; no se renombra ni se salta «porque ya hay otro que cubre lo
mismo».

---

## 8. Reglas de ejecución de este plano

- Prefijar con `tcr` todo comando de CPU sostenida (`go test`, `make
  verificar`, compilaciones). No envolver comandos triviales (`ls`, `cat`,
  `grep`, `wc`, `git status`).
- Un tool-call de shell equivale a un solo comando: el directorio se indica con
  el parámetro `workdir`, sin cadenas con `&&` ni `;`.
- No duplicar límites de CPU: donde ya haya un contenedor o cgroup con límite,
  no añadir otro `tcr`.
- Ejecutar primero el nivel más bajo que cubra el cambio; subir de nivel solo
  si el inferior está verde.
- Si un fallo resiste dos hipótesis descartadas o unas veinte herramientas, se
  consolidan comando literal, salida, hipótesis y archivos tocados y se elevan
  al dueño del cambio o a revisión; no se sigue cambiando variables «a ver si
  ahora».

---

## 9. Evidencia de este documento y límites

- Directorio inspeccionado: `/home/rocky/Develop/Emular/IOS`. Contiene
  `Makefile`, `README.md`, `go.mod`, `build/`, `cmd/`, `core/`, `docs/`,
  `scripts/` y `web/`. No es repositorio git y no hay worktrees.
- Documentos leídos para contextualizar el plano: `DECISIONES.md`,
  `ARQUITECTURA.md`, `CPU.md`, `VISION.md`, `GO-WASM.md`, `CARGA-HLE.md`,
  `INDICE.md`, `README.md` (índice), `Makefile`, `scripts/test.sh`,
  `scripts/build.sh` y `go.mod`. Solo documentación del propio proyecto.
- **No se ha leído código externo ni se ha clonado repositorio**, en
  cumplimiento de la restricción del encargo. Tampoco se han ejecutado los
  comandos de la §7: `cpu`, `loader` y `platform` no existen todavía y la
  batería dorada es un artefacto por crear. Este plano no afirma que esos tests
  pasen; afirma cómo deben ejecutarse para que su resultado sea comparable.
- La verificación real de este entregable es documental: `wc -l
  docs/PLAN-TESTS.md` debe dar al menos 100 y `head -n
  12 docs/PLAN-TESTS.md` debe mostrar el título y el resumen. Sus salidas
  literales se reportan en el mensaje de cierre.

---

## 10. Fuzzing acotado del loader (frente E1, 2026-12-21)

Fase 2, pero sobre código ya existente: `loader/` tiene lectores de Mach-O,
FAT, ZIP/IPA y plist que aceptan bytes arbitrarios. La frontera que se fuzza es
exactamente esa: `[]byte` de entrada, sin ejecutar código de la imagen, sin
escribir en disco y sin IPA de terceros (D3). No se amplía el alcance a `cpu`
ni a `platform`.

### 10.1 Targets en `loader/fuzz_test.go`

| Target | Entrada | Qué cubre |
| --- | --- | --- |
| `FuzzLeerMachO` | `[]byte` | Cabecera, magic LE/BE, `ncmds`/`sizeofcmds`, LC_SEGMENT y secciones, LC_SYMTAB/LC_DYSYMTAB, LC_MAIN/LC_UNIXTHREAD, opcodes de rebase/bind/ObjC; invariante: los segmentos aceptados caben en el fichero, `AImagen` y `CargarMachO` no panic |
| `FuzzFAT` | `[]byte` | `EsFAT`, `SeleccionarSliceMachO`, `ArquitecturasMachO`, `SliceElegido` y `MachOThin`; invariante: todo slice devuelto como válido pasa `EsMachO` |
| `FuzzLeerIPA` | `[]byte` | `zip.NewReader`, entradas con rutas `..`/absolutas/nombres largos, `LeerIPA`, `ArquitecturasIPA`, `InventarioIPA` y `AImagen` |
| `FuzzCargadorCargar` | `[]byte` | Despacho por magic de `Cargador.Cargar` (JSON de demo / Mach-O / IPA) seguido de `Aplicar` sobre memoria plana de 128 KiB |
| `FuzzParsearInfoPlist` | `[]byte` | plist XML y binario: trailer, tabla de offsets, referencias, arrays con longitud extendida, ciclos y abanicos circulares |
| `FuzzLeerRebases` | `[]byte, uint32, uint32` | Opcodes `leerRebases` con offset/tamaño arbitrarios, ULEB truncados y cuentas desproporcionadas |
| `FuzzLeerEnlaces` | `[]byte, uint32, uint32` | Opcodes `leerEnlaces`, tanto flujo normal como perezoso (`DONE` separador) |

Las semillas son vectores propios: `machoDePrueba`, `fatMixtoDePrueba`,
`demoValida`, `zipConEntradas`, `bplistValida` y sus mutaciones malformadas
(truncadas, longitudes disparatadas, offsets fuera de rango, nombres largos,
rutas con `..` y ciclos). Los vectores que reproducen defectos se conservan
como casos fijos en `loader/robustez_test.go`; no hay `loader/testdata/fuzz/`
porque ninguna ejecución encontró una entrada que hubiera que minimizar y
guardar. El corpus interestante vive en la caché de Go, fuera del repo.

### 10.2 Ejecución y resultado

Cada target se ejecuta con `-run=^$ -fuzz=<nombre> -fuzztime=10s` y el perfil
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M`. Ejemplo literal y salida:

```
$ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -run=^$ -fuzz=FuzzLeerMachO -fuzztime=10s ./loader
fuzz: elapsed: 0s, gathering baseline coverage: 0/6 completed
fuzz: elapsed: 0s, gathering baseline coverage: 6/6 completed, now fuzzing with 3 workers
fuzz: elapsed: 3s, execs: 293688 (97887/sec), new interesting: 26 (total: 32)
fuzz: elapsed: 6s, execs: 625693 (110648/sec), new interesting: 64 (total: 70)
fuzz: elapsed: 9s, execs: 1008281 (127526/sec), new interesting: 95 (total: 101)
fuzz: elapsed: 10s, execs: 1136187 (116203/sec), new interesting: 105 (total: 111)
PASS
ok  	nucleo/loader	10.105s
```

Los siete targets terminaron en `PASS`/`ok` con ~10 s cada uno. La suite
normal es `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1
./loader` → `ok nucleo/loader`. El gate incluye además `gofmt -l loader/`
(buen formato en lo tocado) y `go vet ./loader` sin avisos.

### 10.3 Defectos encontrados, arreglados con test

Antes de los arreglos, los tres primeros salieron literalmente así:

```
--- FAIL: TestRobustezBPlistTamanoDesproporcionado (0.00s)
panic: runtime error: makeslice: len out of range [recovered, repanicked]
nucleo/loader.parsearBPlist(...) /loader/ipa.go:157
```

```
--- FAIL: TestRobustezBPlistOffsetNegativo (0.00s)
panic: runtime error: index out of range [-72057594037927936] [recovered, repanicked]
nucleo/loader.parsearBPlist(...) /loader/ipa.go:222
```

```
runtime: goroutine stack exceeds 1000000000-byte limit
fatal error: stack overflow
nucleo/loader.parsearBPlist.func3(...) /loader/ipa.go:195
```

Y dos cuelgues, confirmados con `-timeout 3s` y vectores temporales ya
retirados:

```
panic: test timed out after 3s   (array de 255 refs circulares, ipa.go:210)
panic: test timed out after 3s   (100000 claves XML sin <string>, ipa.go:113)
```

| Hallazgo | Origen | Arreglo acotado |
| --- | --- | --- |
| `makeslice` de 2^62 entradas por desborde de `numObjetos*tamOff` | `loader/ipa.go:154` (antes) | Acotar `numObjetos` por división antes de multiplicar; la tabla queda limitada por el tamaño del fichero |
| Índice negativo en la tabla de offsets (`tamOff > 8`) | `loader/ipa.go:169,222` (antes) | Comprobar `offsets[ref] < 0` y `offsets[raiz] < 0`, además del límite superior |
| Agotamiento de pila por referencias circulares | `loader/ipa.go:167` (antes) | Tope de profundidad 32 y presupuesto de 8192 visitas |
| Cuelgue exponencial por array de 255 refs al mismo objeto | `loader/ipa.go:210` (antes) | El presupuesto de visitas acorta el trabajo total, no sólo la profundidad |
| Búsqueda cuadrática de `<string>` con muchas claves | `loader/ipa.go:113` (antes) | Máximo 4096 claves y ventana de 1024 bytes para el valor |
| Desborde de `pos+1` en longitud extendida de array | `loader/ipa.go:189` (antes) | Cambiar `pos < len(datos)` por `pos+1 < len(datos)` |

Todos son cambios pequeños y locales en `loader/ipa.go` (42 líneas añadidas,
12 quitadas) y cada uno tiene su test de regresión en
`loader/robustez_test.go`. La primera ejecución de `FuzzParsearInfoPlist`
mostró `execs: 141459 (0/sec)` durante ~6 s; tras acotar el trabajo XML el
mismo target terminó sin tramos a `0/sec`.

### 10.4 Seguridad: zip slip y límites

`LeerIPA` **no extrae a disco**: mantiene el contenido de cada entrada en
`IPAInfo.Contenidos`, indexado por el nombre del ZIP. No existe en `loader/`
ninguna llamada a `os.Create`/`WriteFile` con un nombre del archivo, así que
no hay camino de zip slip. `TestRobustezIPANoEscribeFueraDeSandbox` fija la
invariante: con entradas `../escapado.txt`, `/etc/escapado.txt` y
`Payload/Demo.app/../../fuera.txt`, se cambia el directorio de trabajo a un
`sandbox` dentro de `t.TempDir()` y se comprueba que no aparece ningún fichero
fuera de él. `leerEntrada` limita el tamaño declarado a 64 MiB y
`IPAInfo.Contenidos` descarta entradas mayores de 4 MiB.

**Propuesta pendiente (fuera del arreglo mínimo).** El límite de
`leerEntrada` se aplica sobre `UncompressedSize64` (el valor declarado por el
ZIP), no sobre los bytes realmente descomprimidos: `buf.ReadFrom` lee hasta
EOF. Una entrada que mienta ese campo podría forzar una expansión grande en
memoria (zip bomb). No se ha observado en el fuzzing acotado, no se ha
arreglado y se propone como tarea separada: contar bytes durante `ReadFrom`
con un `io.LimitReader`/`limitedWriter` y devolver `ErrIPANoValido` al
superar el límite. No se confunde con un defecto confirmado: es una
limitación de diseño del límite actual.

**Resuelto en E2 (2026-12-21), ver §10.5:** el tope real ya se aplica con
`io.LimitReader`; el párrafo anterior se conserva como registro histórico de
E1.

### 10.5 E2 — tope a los bytes reales descomprimidos

`leerEntrada` (`loader/ipa.go:285`) limita ahora los bytes **reales** con
`io.LimitReader(lector, limiteEntradaIPA+1)` y comprueba la longitud leída,
además del tamaño declarado. `limiteEntradaIPA = 16 << 20` (`loader/ipa.go:280`):
la entrada real más grande de las IPA de referencia mide 2.653.904 bytes,
así que 16 MiB dejan >6x de holgura y sustituyen al antiguo tope declarado de
64 MiB. Al superarse se devuelve `ErrIPANoValido`, sin pánico ni expansión.

Regresiones nuevas en `loader/robustez_test.go`: entrada de 4 KiB aceptada
(`:253`), entrada de 16 MiB+1 rechazada por la comprobación del tamaño
declarado (`:267`; `loader/ipa.go:286`, antes del `LimitReader`), ZIP que
declara 1 MiB y descomprime 16 MiB+1 rechazado por `archive/zip` (`:284`) y
`LeerIPA` con Mach-O rellenado rechazado sin pánico ni cuelgue (`:307`). La
rama `io.LimitReader`/`buf.Len()` es defensa en profundidad y **no está
ejercitada por los tests** con el Go 1.27 actual; se declara así, no como
probada. La IPA real `mm3freeipad.ipa` sigue dando 34 contenidos y 22 claves
Info, con `LeerIPA`, `AImagen` y `Cargador.Cargar` correctos. Detalle,
salidas literales y gate en `docs/agents/E.md` §«E2».

### 10.6 E3 — memoria en sesiones largas (tendencia, no benchmark)

Nuevo test nativo en `maquina/memoria_larga_test.go` (sin GPU, wasm ni red):
demo A32 propia `demo.nucleo.sesion-larga`, un run loop de cuatro instrucciones
que lee, incrementa y escribe una palabra en `0x100`. Se usa una demo propia
porque `web/demos/jit-bucle.json` converge en cientos de pasos y las de
`testdata/` son estáticas: ninguna permite ventanas de cientos de miles de
pasos. Cinco ventanas de 200.000 pasos (1.000.000), dos `runtime.GC()` y
`runtime.ReadMemStats` entre ventanas; se registran HeapAlloc, HeapObjects,
TotalAlloc, NumGC y las longitudes de `Diag`, `SVCs`, `Mensajes`, `heapMapa`,
`heapBloques`, `colaToques` y `pilaMarcos`. Tras cada ventana se inyectan
10.000 eventos por la ruta real de `core.RegistroEventos.Evento` para llenar la
caché circular; el run loop por sí solo no emite eventos.

**Criterio predeclarado** (`maquina/memoria_larga_test.go:26-40`): hay fuga
sólo si en las tres últimas ventanas HeapAlloc tras GC crece más de 128 KiB por
ventana y el incremento no baja respecto al anterior. Si se estabiliza o el
crecimiento es una caché acotada conocida, es crecimiento estable. `TotalAlloc`
es acumulado y no decide. El test se omite con `testing.Short()` y admite
`IOS_MEM_VENTANAS`/`IOS_MEM_PASOS`.

Resultado: 1182 → 1374 KiB en la primera ventana (la caché de diag se llena a
4096 eventos, `core/diagnostico.go:25`) y 1374–1375 KiB en las cuatro
siguientes, con 4650 objetos constantes. **Veredicto: crecimiento estable, sin
fuga demostrada.** `Diag` se recicla en 4096; `SVCs`, `Mensajes`, `heapMapa`,
`heapBloques`, `colaToques` y `pilaMarcos` quedan vacíos. Tabla, comando y
salida literal, límites del método y correcciones del test en
`docs/agents/E.md` §«E3».

**Aclaración y corrección obligatoria (Modo B, 2026-12-21).** Las cifras
absolutas de arriba son de una ejecución concreta y varían con el GC y el
estado del proceso: se han observado líneas base de 1175–1182 KiB, ventanas
1–5 de 1367–1375 KiB y HeapObjects finales de 4642–4655. Lo que no varía es la
tendencia: un único salto al llenarse la caché de diag (4096 eventos) y
después incrementos de 0–6 KiB, muy por debajo del margen de 128 KiB. Además,
el criterio se extrajo a `criterioFugaMemoria`
(`maquina/memoria_larga_test.go:82`) con resta firmada `int64`
(`incrementosMemoria`, `:70`), para que un descenso del heap no se lea como
un crecimiento gigante por desbordamiento; `TestCriterioFugaMemoria` (`:221`)
lo fija con series sintéticas, incluidos descensos de −100 y −400 KiB. El
guard exige ahora al menos 4 ventanas (`:124`), con lo que
`IOS_MEM_VENTANAS=1,2,3` dan `SKIP` explícito (el criterio pide 4 ventanas = 5 mediciones) y `=4` ejecuta sin pánico. Tabla
actual, salidas literales y gate en `docs/agents/E.md` §«E3», bloque
«Corrección obligatoria del crítico».

### 10.7 E4 — criterio de memoria en IPA real y en `heapBloques` con canario

Nuevo test en `maquina/memoria_ipa_canario_test.go`, con el mismo criterio
predeclarado que E3 (doble GC, resta `int64`, margen 128 KiB y al menos 4
ventanas) aplicado a los dos casos que E3 dejó fuera de alcance. `testing.Short()`
omite ambos; se controlan con `IOS_MEM_VENTANAS`, `IOS_MEM_PASOS` e
`IOS_CANARIO_BLOQUES`. `IOS_TIMER_EVENTS` y `IOS_HEAP_CANARIO` se leen al
inicializar el paquete (`maquina.go:141` y `dyld.go:126`), así que deben pasarse
con `env ... go test`.

- **IPA real**: sí se pudo cargar de forma nativa `web/ipa-ref/mm3freeipad.ipa`
  por el camino de `cmd/ipaejecutar/main.go:801-910`, sin wasm/GPU/red, con
  UIKit real (`EAGLView`) y 800.352 pasos en 93–134 ms. No hizo falta la demo
  de sustitución prevista. HeapAlloc tras GC se mantiene en 117.606–117.755 KiB
  en 5 ventanas × 200.000 pasos; los tres últimos incrementos son −142, +56 y
  +72 KiB. **Veredicto: crecimiento estable, sin fuga demostrada.** La IPA no
  está versionada (`.gitignore:16,20`): si falta, el test da `SKIP`.
- **`heapBloques` con canario**: el registro crece 12 → 240.012 → 480.012 →
  720.012 → 960.012 → 1.200.012 bytes (240.000 bytes por ventana). Con el
  margen convertido a 131.072 bytes, **el criterio marca FUGA/ACUMULACIÓN
  SOSTENIDA del registro**. Causa localizada: `append` en `malloc`/`calloc`
  (`dyld.go:3143,3176`) sin que `_free` borre entradas (`dyld.go:3180-3182`).
  No es fuga del heap simulado (`heapMapa` queda en 0); el heap de Go sube de
  10.335 a 12.024 KiB, compatible con el registro y la sobreasignación. No se
  aplicó arreglo porque acotar el registro cambiaría `CanariosRotos`/`BloqueDe`
  (`maquina.go:417-431`): se propone como tarea con test propio.
- **Corrección de unidad**: la primera medición en KiB truncados dio un falso
  negativo porque 240.000 bytes = 234,375 KiB alternaban 234/235 y el guard
  «no decreciente» lo descartaba. Se repitió en bytes exactos con margen
  131.072 bytes; `TestCriterioFugaConMargen` fija los tres casos. Tablas,
  comandos, salidas literales, hallazgo secundario y gate en
  `docs/agents/E.md` §«E4».

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  	nucleo/maquina	0.709s`; `gofmt -l` limpio en el archivo tocado.

### 10.8 E5 — solapamiento del canario de heap con la siguiente asignación

Nuevo `maquina/heap_canario_solape_test.go`, con dos tests que fuerzan
`heapCanario` con save/restore (se lee al init en `dyld.go:126`, como E3/E4) y
usan `Nueva(0x8000)` para garantizar el asignador bump (`heap.go:26-34`):

- `TestCanarioHeapMallocNoSolapaSiguienteBloque`: dos `malloc(8)` por
  `m.Llamar`; exige que el canario de A esté dentro de la reserva, que B no
  arranque sobre él y que escribir en B no rompa el canario de A.
- `TestCanarioHeapCallocCanarioDentroDelBloque`: un `calloc(8,1)`; exige
  canario 0xC5 dentro de la reserva, datos a cero y `CanariosRotos()` vacío.

**Rojo antes del arreglo** (`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test
-count=1 -p 1 -run '^TestCanarioHeap' -v ./maquina`): A `dir=0x2000 Longitud=32
canario=[0x2020,0x2030) finReserva=0x2020`, B `dir=0x2020`; «1 canarios rotos
tras escribir B»; en calloc los 16 bytes del canario valían `0x0` en vez de
`0xC5` y también quedaban fuera de la reserva. `FAIL ... 0.002s`, exit 1.

**Arreglo mínimo** (`maquina/dyld.go:3127-3153` y `:3168-3190`): `longitud` es
la región de datos (`alinearHeap(pedido)` / `alinearHeap(total)`), `reserva =
longitud+16` con canario, y el canario se escribe en
`dir+longitud .. dir+longitud+15`, dentro del bloque. `BloqueHeap.Longitud`
pasa a ser esa región de datos, coherente con `BloqueDe`/`comprobarCanarios`
(`maquina.go:421-440`). No cambia el tamaño reservado para peticiones
habituales (`malloc(8)`: 32 bytes antes y después), así que el test E4 de
4 MiB sigue sin agotarse. Sin el flag el camino es idéntico. `_realloc` no se
tocó: se revisó en `heap.go:124-171` y no mueve ni registra canarios; la copia
de 0xC5 al crecer es una limitación preexistente no agravada.

**Verde después** (`... env IOS_HEAP_CANARIO=1 go test -count=1 -p 1 -run
'^TestCanarioHeap' -v ./maquina`): A `dir=0x2000 Longitud=16
canario=[0x2010,0x2020) finReserva=0x2020`, B `dir=0x2020`; ambos `PASS`,
`ok nucleo/maquina 0.002s`.

Gate: `go build ./cmd/ipaejecutar ./cmd/engine` exit 0; `go test -count=1 -p 1
./maquina` → `ok 0.650s`; con `IOS_HEAP_CANARIO=1`, `-run 'Canario|Memoria'`
→ `ok 0.132s` (con `TestMemoriaIPARealTimerEventos` en SKIP por falta de
`IOS_TIMER_EVENTS`); `gofmt -l` sin salida y `go vet ./maquina` sin avisos.
Salidas literales completas en `docs/agents/E.md` §«E5».

### 10.9 E6 — registro de bloques canario acotado

**Semántica probada.** `heapBloques` contiene solo bloques vivos (datos +
canario). `free` retira la entrada incluso con asignador bump: `liberarHeap`
(`maquina/heap.go:142-151`) llama a `olvidarBloqueCanario` antes del `return`
de bump; el `realloc` bump retira el bloque abandonado en `heap.go:185` y el de
mapa lo retira vía `liberarHeap`. El borrado es O(1) amortizado por intercambio
con el último más índice `map[uint32]int` (`Dir→posición`, `maquina.go:311`,
`heap.go:110-137`). `CanariosRotos` sigue siendo evidencia histórica de hasta
8 copias y `comprobarCanarios` detecta canarios rotos de bloques vivos;
`BloqueDe` (`maquina.go:420`) devuelve `datos`/`canario` para vivos y `fuera`
para liberados, contrato que ya usa el volcado de `IOS_FAULT`.

**Tests nuevos** (`maquina/heap_canario_registro_test.go`): (i) 5.000 ciclos
malloc/free con máximo 1 vivo e índice coherente; reutilización de dirección
en modo mapa; (ii) canario roto de bloque vivo detectado y copia histórica
conservada tras `free`; (iii) `BloqueDe` datos/canario/fuera; (iv) 20.000
ciclos en **8,18 ms** (408,8 ns/ciclo), descartando el coste cuadrático;
`realloc` en bump y en mapa deja registro e índice vacíos. Se ajustó la
comprobación de cordura de `memoria_ipa_canario_test.go:210-225`, que exigía
lo contrario, y se añadió el pico de vivos por ventana como métrica
informativa (`:282`), sin alterar la serie del criterio.

**Antes/después** (mismo comando que 10.7/10.8,
`IOS_HEAP_CANARIO=1 go test -count=1 -p 1 -run '^TestMemoriaHeapBloquesCanario$'
-v -timeout 300s ./maquina`): antes 12 → 1.200.012 bytes y 1 → 100.001 bloques
en 5 ventanas, veredicto `FUGA/ACUMULACIÓN SOSTENIDA`; después 0 bytes en cada
ventana, pico `[1 1 1 1 1]` (12 bytes), veredicto `crecimiento estable`. Duración
de la medición 36,30 ms antes y 41,41 ms después.

**Gate:** `go test -count=1 -p 1 ./maquina` → `ok 0.357s`; con canario
`-run 'Canario|Memoria'` → `ok 0.121s` (13 tests PASS, IPA real en SKIP);
`go build ./cmd/ipaejecutar ./cmd/engine` y `go vet ./maquina` exit 0;
`gofmt -l` sin salida en los cinco archivos tocados (`maquina.go` tenía deriva
preexistente de alineación en HEAD y se normalizó, sin cambios semánticos).
Salidas literales completas en `docs/agents/E.md` §«E6».

**Fuera de alcance:** el bloque nuevo de `realloc` sigue sin canario y un
`realloc` in situ puede pisar el canario del bloque registrado (limitaciones de
E5, no agravadas); `heapRotos` no se purga al liberar; no se midió la IPA real
con `IOS_TIMER_EVENTS=1` (no disponible aquí). El mapa de índice no reduce su
tabla de buckets al vaciarse, pero su tamaño depende de los vivos
simultáneos, no del total de asignaciones.

**Apéndice C1/C2 (crítico Modo B, 2026-12-21).** C1: la suite completa con
`IOS_HEAP_CANARIO=1` fallaba en `TestOperatorNewHLE` y `TestCallocHLE`
(`maquina_test.go:1045-1076`) porque suponían un avance de heap de `0x20`
incluso con canario, donde corresponde `0x30` (datos alineados + 16 B de
canario). El crítico verificó que el fallo ya estaba en `b731e121` (antes de
E4) y en `57a43252`: **preexistente, no introducido por E5/E6**. Se añadió
`avanceReservaHLE` (`maquina_test.go:1050`) y ambas expectativas pasaron a ser
condicionales; se conservan los 20 bytes a cero de calloc y se comprueban los
16 bytes `0xC5` finales cuando el canario está activo. C2:
`registrarBloqueCanario` (`heap.go:110-123`) retira ahora cualquier entrada
previa de la misma `Dir` mediante `olvidarBloqueCanario` antes de insertar
(swap por el último, O(1)); antes el índice se sobreescribía y dejaba una
entrada huérfana. `TestRegistroCanarioDirDuplicado`
(`heap_canario_registro_test.go:203`) cubre el duplicado simple y el duplicado
del medio con swap entre tres vivos. Gate: `go test -count=1 -p 1 ./maquina`
→ `ok 0.442s` sin variable y `ok 0.379s` con `IOS_HEAP_CANARIO=1` (suite
completa, sin `-run` parcial); build y `go vet` exit 0; `gofmt -l` sin salida.
Detalles y salidas literales en `docs/agents/E.md` §«E6», apéndice C1/C2.

### 10.10 E7 — canario completo en `realloc`

**Antes/después.** Con `IOS_HEAP_CANARIO=1`, los tests nuevos
(`maquina/heap_canario_realloc_test.go`) fallaban en rojo: `realloc(NULL,n)`
dejaba `bloques=[] índice=map[]`, el crecimiento dejaba
`BloqueDe(0x2020)={0 0 0}/fuera` y el encogido en mapa devolvía la misma
`Dir` con `Longitud=64` en vez de 16. Tras el arreglo, los seis tests pasan en
bump y en mapa: `ok nucleo/maquina 0.037s` con `-run 'Realloc' -v`. El test
`TestReallocSinCanarioCaminoNormal` (`:265`) se omite con canario y verifica
sin él la copia y el avance del heap
históricos (en bump la copia de 64 B se solapa con desplazamiento de 16 B; en
mapa se copian 16 B y `realloc(NULL,8)` reutiliza el hueco).

**Diseño.** `redimensionarHeap(dir, n, lr)` (`maquina/heap.go:173`) separa la
rama histórica (`:182-232`, sin ningún cambio) de `reallocConCanario`
(`:246-281`): reserva `alinearHeap(n)+16`, copia `min(datos_viejos,
datos_nuevos)` usando la longitud del registro, escribe `0xC5` al final,
retira el bloque viejo, libera el hueco del mapa con guard contra reutilizar
la misma `Dir` y registra el nuevo con `Longitud=datos` y el LR viejo (o el de
la llamada, pasado desde `dyld.go:3320`). Siempre reubica: así no hay que
mover el canario en sitio ni partir bloques de `heapMapa`; el índice sigue
siendo O(1). Un `dir` no registrado se trata como asignación nueva sin copia,
sin pánico. Si la reserva falla, se devuelve 0 y el bloque anterior queda
intacto y registrado.

**Límites.** Solo diagnóstico: con canario, crecer dentro del sitio consume
memoria nueva; la búsqueda libre de `heapMapa` sigue siendo lineal (como en
`free`); `heapRotos` no se purga; no se midió IPA real. Detalles, salidas
literales y gates en `docs/agents/E.md` §«E7».

### 10.11 E8 — fuzzing extendido del loader

Campaña de 30 s por target sobre los siete targets nativos de
`loader/fuzz_test.go`, ejecutados uno por uno con
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -run=^$ -fuzz=<Target> -fuzztime=30s ./loader`.
Disco vigilado antes de cada target (919→917 MB libres, 96 %): sin ENOSPC.

| Target | execs | Duración | Resultado |
| --- | ---: | ---: | --- |
| `FuzzLeerMachO` | 3.748.648 | 30.125 s | PASS |
| `FuzzFAT` | 3.549.109 | 30.115 s | PASS |
| `FuzzLeerIPA` | 2.333.792 | 31.021 s | PASS |
| `FuzzCargadorCargar` | 3.934.543 | 30.137 s | PASS |
| `FuzzParsearInfoPlist` | 1.501.356 | 31.325 s | PASS |
| `FuzzLeerRebases` | 3.537.530 | 30.092 s | PASS |
| `FuzzLeerEnlaces` | 2.734.535 | 30.093 s | PASS |

21.339.513 execs en total, **sin hallazgos**: ningún panic, timeout ni crasher,
y `loader/testdata/fuzz` no se creó. No se añadió código ni test de regresión.
`FuzzLeerIPA` y `FuzzParsearInfoPlist` mostraron tramos a `0/sec` por entradas
lentas, sin llegar al timeout. Gate: `go test -count=1 -p 1 ./loader ./maquina`
(`ok 0.086s` / `ok 0.824s`), `go vet ./loader` sin salida y
`gofmt -l loader/fuzz_test.go` sin salida (`gofmt -l loader` señala
`loader/cargador.go`, desviación preexistente no tocada). La IPA de referencia
sigue con 34 contenidos y 22 claves Info, `LeerIPA`, `AImagen` y
`Cargador.Cargar` OK, verificados con un `go run` temporal fuera del repo.
Límites: 30 s y 3 workers no son exhaustivos, semillas sin IPA privada (D3),
sólo paquete `loader` nativo y corpus interesante en caché de Go. Detalles y
salidas literales en `docs/agents/E.md` §«E8».

### 10.12 E9 — robustez de PNG y entradas `.sio2` en `maquina`

Dos pruebas de regresión nuevas en `maquina/imagen_robustez_test.go` y un
fuzz target acotado. Rojo antes del arreglo: un IHDR 5000×5000 sin IDAT
devolvía `png: invalid format: not enough pixel data` después de reservar el
mapa, y una entrada `.sio2` honesta de 16 MiB+1 hacía que `jpegDelNivel`
reservara **67.160.304 bytes** (`TotalAlloc`). Verde: el mismo IHDR se
rechaza en 94,592 µs con `PNG de 5000x5000 fuera de límites` (y 20000×20000
en 26,499 µs, sin intentar decodificar ~1,6 GiB), y la entrada sobre el tope
se omite en 26,63 µs con 5.992 bytes asignados. El PNG 2×2 y la entrada
`.sio2` normal conservan su salida byte a byte.

Límite: `limiteEntradaSIO2 = 16 << 20` (`jpeg_sio2.go:196`). Medido sobre
`web/ipa-ref/manic2free.ipa`, la imagen mayor dentro de `level0.sio2` es
`image/marble.jpg` con 58.672 bytes y los `.sio2` completos van de 22.678 a
252.188 bytes: 16 MiB da ~285× de holgura y coincide con el tope ya vigente
en `jpeg_sio2.go:72` y `loader/ipa.go:280` (E2). `archive/zip` rechaza por sí
mismo el ZIP que declara poco y expande más (`ErrFormat`); se documenta como
en E2 y se demuestra el corte propio con una entrada honesta por encima del
tope. `fuente_tga.go:46-54` pasa la comparación `w*h*4` a `uint64` para
evitar desborde en wasm32, sin cambiar decisiones para TGA válidas.

Fuzz: `FuzzDecodificarPNG` a 10 s, 475.741 execs, PASS, sin corpus
versionado. Gates: `go test -count=1 -p 1 ./maquina ./loader` (0,581 s /
0,060 s), `go build ./cmd/ipaejecutar ./cmd/engine`, `go vet ./maquina` y
`gofmt -l` sobre los cuatro ficheros tocados, todos limpios. Sin ENOSPC
(disco 911→736→781 MB libres, 96→97 %). Detalles, salidas literales y
límites en `docs/agents/E.md` §«E9».

### 10.13 E10 — tope a la lectura de índices del `.sio2`

El crítico de E9 localizó por grep un segundo `buf.ReadFrom(rc)` sin tope en
`indicesDeObjeto` (`maquina.go:1375`), fuera del alcance de aquel frente.
Antes: leía el miembro `object/<nombre>` entero en un `bytes.Buffer`, ignoraba
el error y hacía `strings.Split` sobre todo el contenido. Después
(`maquina.go:1371,1383,1386`): se rechaza por `f.UncompressedSize64` si el ZIP
declara más de `limiteEntradaSIO2`, se lee con
`io.LimitReader(rc, limiteEntradaSIO2+1)` y se omite la entrada si hay error
de inflate o si `buf.Len()` supera el tope. El parser de `i(...)` no cambia.

Tests nuevos en `maquina/sio2_robustez_test.go`: caso normal con líneas
`i(...)` y su caché (`:24`); entrada honesta de 16 MiB+1 omitida, con
`TotalAlloc` y tiempo medidos (`:39`); ZIP que declara 8 y expande 1 MiB,
rechazado por `ErrFormat` de `archive/zip` (`:69`); y el objeto real
`object/dfgdsgdfgg` de `level0.sio2` en `web/ipa-ref/mm3freeipad.ipa`, con sus
36 índices esperados (`:99`), leyendo sólo ese miembro de 242.797 bytes.
Rojo con el código original: 83.946.064 bytes reservados. Verde: omisión en
27,792 µs con 6.328 bytes asignados y los 36 índices reales intactos.

Límite: el mismo `limiteEntradaSIO2 = 16 << 20` de E9 y E2
(`jpeg_sio2.go:196`); ~65× sobre el `.sio2` real mayor (252.188 bytes).
Grep final sobre `maquina/` (sin tests): los dos únicos `ReadFrom` llevan
`io.LimitReader` (`maquina.go:1383`, `jpeg_sio2.go:231`) y el `buf.Bytes` de
`jpeg_sio2.go:236` actúa sobre buffer acotado; no queda ninguna lectura sin
tope. Como en E2 y E9, `archive/zip` rechaza por sí mismo el ZIP que declara
poco y expande más, así que el corte propio se demuestra con la entrada
honesta. Gates: `go test -count=1 -p 1 ./maquina ./loader` (0,524 s / 0,056
s), `go build ./cmd/ipaejecutar ./cmd/engine`, `go vet ./maquina` y `gofmt -l`
sobre los dos ficheros tocados, todos limpios. Disco 778M libres (97 %) al
inicio, sin ENOSPC. Detalles y salidas literales en `docs/agents/E.md`
§«E10».

### 10.14 E11 — guard para líneas `i()` vacías y error real en `zipQueMiente`

El crítico Modo B de E10 dio APROBAR y confirmó por código el hallazgo que el
propio E10 había reportado: con una línea `i()` o `i( )`,
`strings.Fields(contenido)` está vacío y `campos[1:]` paniquea. Arreglo mínimo
en `maquina/maquina.go:1395-1397`: `if len(campos) < 2 { continue }` antes del
bucle; el parseo de las líneas válidas queda idéntico.

Test de regresión en `maquina/sio2_robustez_test.go:116`: un `.sio2` con
`i()`, `i( )`, `i(\t)`, `i(solo)` y cinco líneas válidas devuelve
`[1 2 3 10 65535 7 8 9 11]`, sin pánico; el objeto real de
`mm3freeipad.ipa` sigue dando sus 36 índices (`:175`). Rojo ejecutado antes
del guard: `panic: runtime error: slice bounds out of range [1:0]` en
`maquina.go:1395`. Además, `zipQueMiente` (`:70-107`) ya no imprime
`ErrFormat` como texto fijo: reproduce la lectura del ZIP modificado, exige
error y registra el valor real (`zip: not a valid zip file`, `ErrFormat=true`).

Gates: `go test -count=1 -p 1 ./maquina ./loader` (0,486 s / 0,058 s),
`go build ./cmd/ipaejecutar ./cmd/engine`, `go vet ./maquina` y `gofmt -l`
sobre los dos ficheros tocados, todos limpios. Disco 734M libres (97 %) al
inicio, sin ENOSPC. Detalles y salidas literales en `docs/agents/E.md`
§«E11».

### 10.15 V52 — reproducibilidad byte a byte del build `js/wasm`

Dos compilaciones limpias de `./cmd/engine` con
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=js GOARCH=wasm go build -o … ./cmd/engine`
a `~/Develop/.tmp/v52-{a,b}/sonda.wasm` dieron el mismo `sha256sum`
`8372ec338fe7e1b523dd0b91ad2bc5ec16e734291f1e4c68cd7ade9b8e401618`
(tercer recheck idéntico). Con `-trimpath -buildvcs=false`, dos builds
dieron `eb11e2e22fcc4623edbf181e6b98c8ed929caff085aa4b0ed8774fca38271903`:
idénticos entre sí, distintos del normal. Aislados en limpio:
`-buildvcs=false` → `8bcc8b320cb8fb16a24b21f6581e6e09f6e29bca8ca7bb8436ec92a3dd8ce70b`;
`-trimpath` → `174749865e2a342005f5c8b34553014d37084637d9b40ced4e9a1e4b66804437`.

Con un fichero no rastreado temporal (`?? v52-sucio.tmp`, borrado con
`rm -f`), `-buildvcs=auto` cambió el hash a
`ad66701c018ba3dd1c490db3299feb2ffbaf9f57f3fd22dfe2a94653675de4b9`
(`vcs.modified=true`), mientras `-buildvcs=false` se mantuvo en `8bcc8b32…`,
igual que en limpio. `web/sonda.wasm` es
`eb607d339c9be3bb6dfa82962305f411e6bec3c2ee1cf5761ad9b6ad48b27ef8`: no
coincide con ningún build actual, así que está desactualizado y no se
sobrescribió (siguiente vía: `scripts/build.sh js` + gates CDP en 8766/9222
ya vivos). Decisión: `-trimpath -buildvcs=false` añadidos a la rama `js` de
`scripts/build.sh:18` (rama `wasi` no medida, sin tocar); sin cambio
funcional y el script rige el próximo build. Gates: `sh -n scripts/build.sh`
sin salida, `git status -sb` limpio, sin suite Go. Disco 664→552 M (97→98 %),
sin ENOSPC. Comandos literales y detalle en `docs/agents/V.md` §«V52».

### 10.16 V53 — reconstrucción del wasm servido y gates CDP en 8766/9222

Cierre de las tres condiciones de la crítica de V52. No se midió código Go
nuevo: se regeneró el artefacto con el script canónico y se verificó en el
navegador compartido.

| Paso | Comando literal | Salida literal (campos clave) |
| --- | --- | --- |
| Hash previo | `sha256sum web/sonda.wasm` | `eb607d339c9be3bb6dfa82962305f411e6bec3c2ee1cf5761ad9b6ad48b27ef8  web/sonda.wasm` (desactualizado) |
| Rebuild | `sh scripts/build.sh js` | sin salida; `TCR` por defecto del script, sin editarlo |
| Hash posterior | `sha256sum web/sonda.wasm` | `9217e0b1720f2158889b5dc1ee90bbefb729175538d7424545a9a70085c13be4  web/sonda.wasm` (recompilado tras acotar VCVTB/VCVTT a p10/p11; `2d64a161…` era el de e689fd5a y el artefacto fresco del gate) |
| Servidor UI | `curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8766/index.html` | `200 35879` |
| Navegador | `curl -s http://127.0.0.1:9222/json/version` | `Chrome/154.0.8037.57`, `webSocketDebuggerUrl` vivo |
| Gate UI (CDP) | `node scripts/cdp-check.mjs` | `"solape": false`, `"medidasValidas": true`, `"errores": []`, `"ok": true`, exit 0 |
| Gate motor (CDP) | `node scripts/cdp-web-check.mjs http://127.0.0.1:8766/` | `"version": "20451 px · trama 567405AB997D13CF"`, `"estado": {"pixeles": 20451, "trama": "567405AB997D13CF", "pasos": 13080362}`, `"ok": true` |
| Gate wasm fresco (W1) | `./scripts/wasm-fresco-check.sh` | dos compilaciones con el mismo sha256 y `cdp-web-check` `ok:true` con la trama canónica servida desde el artefacto fresco (restaura el commiteado al salir) |

Criterios: el hash solo se acepta si coincide con el de la compilación fresca
del código (hoy `9217e0b1…`; `scripts/wasm-fresco-check.sh` compila dos veces
y prueba el artefacto fresco, nunca el commiteado; si no, parar y
reportar, sin commitear un wasm inesperado); `cdp-check` exige `ok:true` /
`errores:[]` / `solape:false` / `medidasValidas:true` / exit 0; `cdp-web-check`
comprueba que la trama canónica no cambia tras sustituir el motor servido.
`build/sonda.wasm` queda fuera del git porque `build/` está en `.gitignore:2`.
Disco `df -h /data`: 642 M → 637 M libres al 97 %, sin ENOSPC (no hizo falta
`go clean -cache`). No se lanzaron ni se mataron servidores ni navegadores:
8766 y 9222 eran los preexistentes compartidos. Sin suite Go ni `gofmt`/`vet`
por no tocar código Go; detalle y salidas completas en `docs/agents/V.md`
§«V53».

### 10.17 V54 — reproducibilidad del build `wasip1/wasm`

Dos builds normales de `./cmd/sonda` con
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=wasip1 GOARCH=wasm go build -o ~/Develop/.tmp/v54-{a,b}/sonda.wasi.wasm ./cmd/sonda`
dieron el mismo `sha256sum`
`15450aa7ae880216b9db018280b73e43dd38bdb342cd30b28ca66f4db6d8cafe` (limpio,
7,2 MiB). Con `-trimpath -buildvcs=false`, dos builds (c, d) dieron
`e12ffc591cbc294247a1198d8d48036193d33cd762e5e8bbbd237f90f155132a`:
idénticos entre sí, distintos del normal. Con un fichero no rastreado temporal
(`?? v54-sucio.tmp`, borrado con `rm -f`), `-buildvcs=auto` cambió el hash a
`dffe4265db1c87fefb900e18b0ed4240ac736e46c1b8e89a63d4da8767ed405c`
(`vcs.modified=true`), mientras `-buildvcs=false` se mantuvo en
`8cad5626b375a31980ea02215b5f4dd7cf5ad7b0086c2803eda0af109def9ef4`
tanto en sucio como en limpio; en cambio, el build normal con
`-buildvcs=auto` es reproducible en limpio pero no resiste el VCS sucio.
Decisión: `-trimpath -buildvcs=false` añadidos a la rama `wasi` de
`scripts/build.sh:23` (una línea, igual que V52 en la rama `js`); el próximo
build debe dar `e12ffc59…`. No se tocó la rama `js` ni `web/sonda.wasm`; no se
ejecutó el binario WASI (no hay runtime) y no se usó CDP, por encargo. Gates:
`sh -n scripts/build.sh` sin salida, `git status -sb` limpio (sin ficheros
modificados; `## main...origin/main [ahead 2440]` antes de los commits).
Disco 571→451 M libres (98 %), sin ENOSPC, sin `go clean -cache`. Sin suite Go
ni `gofmt`/`vet`. Límites: las banderas no se aislaron una a una en V54; no se
probó variación por ruta absoluta por el disco al 98 %. Comandos literales,
hashes completos y detalle en `docs/agents/V.md` §«V54».

### 10.18 E12 — SOF JPEG con dimensiones enormes: rojo/verde

Mismo patrón que el §10.x de E9 en PNG, trasladado a
`maquina/jpeg_sio2.go`: `jpeg.Decode` reservaba el mapa completo antes de
comprobar `foto.Bounds()`. El test genera un JPEG mínimo con SOI + SOF0 + SOS
+ EOI y sin datos entrópicos: `jpeg.DecodeConfig` devuelve las dimensiones
declaradas, mientras `jpeg.Decode` reserva el mapa y luego falla.

| Fase | Comando literal | Salida literal (campos clave) |
| --- | --- | --- |
| Rojo | `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run TestRobustezJPEGDimensionesSOF -v ./maquina` | `jpeg_robustez_test.go:116: motivo=["hle: sio2ImageLoadJPEG nativo: invalid JPEG format: uninitialized Huffman table (tam=37, datos=0x4000)"], esperado «dimensiones no válidas»`; antes de reordenar aserciones: `el rechazo reservó 600021544 bytes (> 8 MiB)` para 20000x20000 y `37640760 bytes` para 5000x5000; `FAIL nucleo/maquina 0.023s` |
| Verde | `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run 'TestRobustezJPEGDimensionesSOF\|TestDimensionesJPEGValidas' -v ./maquina` | `SOF 20000x20000 rechazado en 13.461µs; heap asignado: 14440 bytes`; mismos 14440 bytes para 5000x5000; `PASS` en los cuatro subtests y en `TestDimensionesJPEGValidas`; `ok nucleo/maquina 0.013s` |

Límites: `> 0` y `<= 4096` por eje, aplicados por `dimensionesJPEGValidas`
(`maquina/jpeg_sio2.go:147`) a la cabecera y al mapa decodificado. Sin cambios
en el tope de entrada de 16 MiB ni en la arena. El camino válido (4x4) y el
fallback con `.sio2` en memoria siguen pasando y se comprueban en el mismo
test. No se cubre por separado un original del ZIP con SOF enorme: el
prefijo de 4096 bytes que exige `jpegDelNivel` haría que el búfer ya hubiera
sido rechazado. Sin CDP, sin `js/wasm`, sin procesos en segundo plano. Detalle
y gates completos en `docs/agents/E.md` §«E12».

Nota tras la crítica Modo B: `valido4x4` no leía los píxeles, así que el
bucle de copia RGB quedaba sin aserción de contenido. Se añade la lectura de
`m.Memoria.Rango(pixeles, 4*4*3)` con una semilla 4x4 de mitades roja/azul:
medido `(0,0)=(255,1,2)`, `(1,3)=(252,0,0)`, `(2,0)=(0,3,255)`,
`(3,3)=(1,4,255)`; aserción `(255,0,0)` y `(0,0,255)` con tolerancia `±16`
por canal (desviación máxima observada: 4). Sin cambio en el motor. Gate:
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -v -run 'TestRobustezJPEG|TestDimensionesJPEG' ./maquina` →
`ok nucleo/maquina 0.022s`; suite → `ok nucleo/maquina 0.443s`,
`ok nucleo/loader 0.053s`; `gofmt -l` limpio. Detalle en `docs/agents/E.md`
§«Nota tras la crítica Modo B».
