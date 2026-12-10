# Handoff A — CPU, ISA y recompilación

- Objetivo inicial (A1): arquitectura del recompilador dinámico general
  (descubrimiento de bloques básicos con flujo real, interworking ARM/Thumb,
  IT, fronteras HLE, fallback exacto) + prototipo pequeño con test diferencial
  contra el intérprete. Luego A2: perfil de bloques calientes y cobertura
  ponderada reproducible sobre el IPA real.
- Reserva: `recompilador/*`; `cpu/*`/`aarch64/*` solo lectura salvo contrato
  explícito con el orquestador. Worktree `IOS-wt/cpu-recompiler`, puerto 8767.
- Ya leído: `docs/RECOMPILACION-D5.md`, `docs/BENCH-D5.md`, `docs/CPU.md`,
  `docs/VECTORES-DORADOS.md`, `docs/ESTADO.md` §5/§9. Datos heredados a
  reverificar: cobertura 4 %, racha 0,04, híbrido 0/360 a 1,25M pasos/s.
- Restricciones: el intérprete es la referencia y la ruta por defecto; nada
  de comparar un bucle ya compilado contra máquinas recién creadas; sin casos
  especiales por aplicación.
- Done esperado: diseño + prototipo en su rama con
  `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu`
  en verde y salida literal pegada aquí; estado actualizado en este archivo.
- Entrega A1 (2026-12-10, worktree `/data/home/Develop/Emular/IOS-wt/cpu-recompiler`,
  rama `agent/cpu-recompiler`, base `b98eb64`; sin push):
  - Diseño breve con alternativas evaluadas y criterio medible:
    `recompilador/DISENO-A1.md` (commit `a772e42`). Decisión: IR única
    compartida A32/Thumb (alternativa B) frente a emisor WASM directo por
    frontend (la existente en `wasm.go` se conserva, no se activa por defecto).
  - Prototipo ejecutable: `recompilador/bloques.go` (commit `3ed770e`) —
    `DescubrirBloques` (líderes por flujo real: destino de B/BL/BLX
    inmediato/CBZ/CBNZ, caída tras rama condicional y tras SVC; clave con
    modo para interworking ARM/Thumb; secuencias IT fusionadas sin partir,
    error si una rama cae en mitad de un IT), `Traducir`→IR mínima
    (`InstrIR`) y `EjecutarIR` como ejecutor Go de referencia con parada
    precisa (`Frontera`: SVC no ejecutado con PC en el SVC, no-soportada con
    PC en la instrucción, sin-bloque tras salto indirecto). Subconjunto IR:
    MOV/ADD/SUB/CMP, B/BL/BLX inmediatos, BX LR; el resto cae a
    `FronteraNoSoportada` sin ejecución parcial.
  - Tests diferenciales contra el intérprete en
    `recompilador/bloques_test.go`: bucle A32 con BEQ hacia adelante y BNE
    hacia atrás comparando R0..R15+CPSR finales (r2=12, CPSR=Z|C), bloque
    Thumb con IT EQ tomado/no tomado, frontera SVC exacta (PC=4, `#5`),
    fallback LDR exacto (PC=4, destino intacto), descubrimiento
    interworking BLX Thumb→ARM (0x20DC8→0x709A8) y error por destino en
    mitad de IT.
  - Comandos literales y salidas literales:
    - Primera ejecución (expectativas del test a corregir: el líder 0x08
      parte el bloque inicial en dos, como debe ser):
      `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
      `--- FAIL: TestBloquesBucleA32Diferencial (0.00s)` /
      `bloques_test.go:59: bloque en 0: término=caida sucesores=[arm:0x8], esperado rama a 0x14 y caída a 0x10` /
      `--- FAIL: TestBloquesFronteraSVC (0.00s)` /
      `bloques_test.go:168: DescubrirBloques: instrucción A32 en 0x100 fuera de memoria (tamaño 0x100)` /
      `ok      nucleo/cpu 0.012s` (exit 1).
    - Tras corregir solo las expectativas del test:
      `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
      `ok      nucleo/recompilador 0.002s` / `ok      nucleo/cpu 0.012s` (exit 0).
    - `tcr -c 2 -m 1G -s 512M -r 256M go vet ./recompilador` → sin salida (exit 0).
  - Hecho: diseño + prototipo probado en verde en esta rama. Pendiente
    (explícito, no oculto): `EjecutarIR` es un ejecutor Go de la IR, **no**
    ejecuta el módulo WASM de `wasm.go` ni se enchufa al motor; el
    descubrimiento no acota instrucciones por bloque (solo bloques con
    `maxBloques`) y sigue caídas por padding hasta un terminador.
  - Siguiente acción concreta (A2): perfil de bloques calientes reproducible
    sobre el IPA real (contadores por `ClaveBloque` usando
    `DescubrirBloques`+`Resumen`), reverificar cobertura ponderada ~4 % /
    racha 0,04 / híbrido 0-360, y medir pasos/s IR vs intérprete en igualdad
    de condiciones antes de plantear el backend WASM sobre la IR.
