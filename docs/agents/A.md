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

- Correcciones a la crítica modo B (2026-12-10; commits `c4409cb` F1–F3 y
  `63e8009` F4; sin push, nada enchufado por defecto):
  - F1 (ALTA) SVC en mitad de IT: `2001 BF04 DF05 2007 4770` ya no ejecuta
    el `moveq` sin condición. Vía elegida y documentada en
    `recompilador/DISENO-A1.md` §3/§5: error duro de descubrimiento
    (`SVC en mitad de bloque IT en 0x%X... fallback íntegro al intérprete`),
    igual que una rama no-última en IT; un SVC como última instrucción IT
    sí es frontera. Test `TestBloquesSVCMitadDeIT`: aserta el error, que no
    hay bloques ejecutables y que la referencia del intérprete deja r0=1.
  - F2 (MEDIA) instrucciones por bloque: `recorrer` cuenta y devuelve error
    al exceder `maxInstrsPorBloque` (`DescubrirBloquesConLimites`;
    `DescubrirBloques` usa `MaxInstrsPorBloqueDefecto=4096`). Test
    `TestBloquesMaxInstrsPorBloque`: sled de 200 NOP A32 con límite 64 →
    error `maxInstrsPorBloque=64`; con 4096 descubre los 201.
  - F3 (MEDIA) diferenciales ejecutados: `TestBloquesBLXThumbARMadoDiferencial`
    ejecuta BLX Thumb→ARM por la IR con retorno BX LR a la caída Thumb,
    comparando estado completo incluido LR=0x20DCD y PC=0x20DCC;
    `TestBloquesCMPOverflowV`: CMP 0x80000000,#1 deja exactamente V|C en
    ambas rutas.
  - F4 (BAJA) número discriminante en `DISENO-A1.md` §2: 15 `case
    cpu.Operacion` en `wasm.go`, 11 grupos en el emisor (`wasm.go:406`–`:573`)
    y 9 re-emisiones `fuente(instr)`; frente a 9 casos en `traducir`. Se
    degrada explícitamente a «discrimina en coste de mantenimiento; el
    discriminante de rendimiento queda pendiente de A2».
  - Gate literal (tras F1–F4):
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.002s` / `ok      nucleo/cpu 0.012s`.
    `tcr -c 2 -m 1G -s 512M -r 256M go vet ./recompilador` → sin salida.
  - Pendiente sin cambio: A2 (perfil de bloques calientes y pasos/s) tal
    como está descrito arriba; el cargo anterior «no acota instrucciones
    por bloque» queda cerrado por F2.

- A2-PERFIL-COBERTURA (2026-12-10; commits `ec51ae8` (1)+(2) tests/API,
  `7981bb3` contrato en diseño, `8ad4b74` instrumento; sin push, prototipo
  inerte, nada enchufado):
  - (1) Diferencial SVC-última-IT EJECUTADO vs intérprete
    (`TestBloquesSVUltimaITDiferencial`): condición verdadera → frontera
    SVC exacta en PC=4 con el estado previo igual al intérprete tras
    MOVS+IT (salvo bits ITSTATE del CPSR, no materializados por la IR
    fusionada; documentado en `DISENO-A1.md` §3); falsa → ambos se saltan
    el SVC y terminan igual tras BX LR.
  - (2) Contrato del punto de conexión: `DescubrirParaEjecucion` falla si
    `maxBloques<=0` o `maxInstrsPorBloque<=0` (test
    `TestDescubrirParaEjecucionExigeCotas`); documentado en
    `DISENO-A1.md` §3. `DescubrirBloques*` sin cota queda solo para análisis.
  - Instrumento: `recompilador/perfil/main.go` (paquete `main` bajo la
    reserva `recompilador/*`; no toca contratos compartidos: reutiliza el
    patrón de sonda de `cmd/ipaejecutar` —PC+Thumb antes de cada
    `m.Paso()` con `AtenderFlujoEventos` al terminar— y la carga
    `loader.LeerIPA/CargarMachO` + `maquina.Nueva/Cargar/Reiniciar`).
    IPA solo leído de `/data/home/Develop/Emular/IOS/web/ipa-ref/mm3freeipad.ipa`
    (3,2 MB; nunca copiado al worktree ni a git).
  - Comando literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go run ./recompilador/perfil /data/home/Develop/Emular/IOS/web/ipa-ref/mm3freeipad.ipa 100000`
    Salida literal:
    `PERFIL_A2 pasosTraza=417 erroresInterp=0 eventosEntregados=5 pcsUnicas=319 entrada=arm:0x3FD8`
    `COBERTURA ponderada=4.32% visitasCubiertas=18 unicasCubiertas=18 rachaMediaCubierta=2.571 rachas=7 rachaMaxCubierta=6`
    `BLOQUES totales=124 compilables=27 instrucciones=536 soportadas=215 nosoportadas=321 servicios=0`
    `FALLBACKS visitas=399 unicas=301 erroresDescubrimiento=18 llamadasDescubrimientoExtra=25`
    `TIEMPO frioDescubrimiento=297.948µs frioPorBloque=2.402µs calienteInterpTraza=36.486563ms calienteEjecucionIR=310ns pasosIR=1 bloquesIR=1 fronteraIR=no-soportada`
  - Lectura frente a lo heredado (definiciones distintas, no comparables
    sin más): la traza reproducible **corta a 417 pasos** de arranque
    (presupuesto 100000 no alcanzado: tras 5 eventos la app espera entrada
    externa; inyectar toques por la API pública solo llegó a 550 pasos con
    error, así que el instrumento no inyecta). La ponderada 4,32 % es sobre
    esa ventana de 417 y con el criterio «bloque IR totalmente soportado»;
    la heredada 4,0 % era muestreo cada 1000 pasos sobre presupuesto 100M
    con el predicado del subconjunto WASM anterior, y su racha media 0,04
    medía la racha recompilable desde el PC muestreado (tope 16), mientras
    que la de A2 es visitasCubiertas/nºRachas (2,571). Conclusión honesta:
    **la racha 0,04 y el híbrido 0/360 a 1,25M pasos/s NO quedan
    reverificados** en condiciones equivalentes; queda reverificado que el
    instrumento corre sobre el IPA real y que, en arranque, la IR se para
    en el primer paso (primera instrucción no soportada) y solo el 4,32 %
    de visitas cae en bloques plenamente soportados.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.002s` / `ok      nucleo/cpu 0.010s`.
    `tcr -c 2 -m 1G -s 512M -r 256M go vet ./recompilador ./recompilador/perfil` → sin salida.
  - Siguiente acción concreta: abrir una ventana de traza de gameplay
    reproducible (entrega de entrada al motor —frente D— o ventana de
    muestreo sobre el arnés largo existente) y, solo si esa ponderada con
    bloques calientes lo justifica, ampliar la IR (LDR/STR y formas de
    memoria) antes de plantear el backend WASM sobre la IR. El backend
    WASM **no** está justificado por el perfil actual.
  - Salvedad registrada (corrección documental previa a integrar A2,
    crítica modo B 2ª ronda): `recompilador/DISENO-A1.md` §1 y §6 ya no
    dicen «a reverificar en A2»; queda escrito que los datos heredados
    (4 % ponderado / racha 0,04 / híbrido 0-de-360 a 1,25M pasos/s) quedan
    NO reverificados en condiciones equivalentes, y que el 4,32 % medido
    es sobre la ventana reproducible de 417 pasos de arranque, con
    predicado propio (bloque IR totalmente soportado) y universo acotado
    por los topes del instrumento (maxBloques=0 en descubrimiento
    principal, 64 llamadas extra). La condición 2 del crítico
    (diferencial NoSoportada mid-IT y cotas en la API pública) es previa
    a enchufar, no a esta integración; queda anotada para la fase de
    conexión.

- A3-VENTANA-LARGA (2026-12-10; commits `45646f5` patrón de eventos,
  `3663f77` DISENO; sin push, sin backend, nada enchufado):
  - Causa raíz del corte a 417 en A2 localizada en el propio arnés: tras
    `AtenderFlujoEventos()` hay que re-comprobar `Terminada()`
    (`cmd/ipaejecutar/main.go:2881`); si el evento sigue en curso,
    `Atender` limpia `terminada` aunque no entregue nada y la ventana
    sigue. El perfil cortaba en el primer falso. Corregido al patrón
    exacto, sin inyectar entrada ni estado de juego (solo eventos del
    propio motor). Ventana elegida: 10 000 000 de iteraciones del bucle
    (la habitual del arnés acotada por coste: traza caliente ≈0,31 s bajo
    `tcr`; descubrimiento frío ≈0,11 s).
  - Comando literal (x2, idéntico salvo TIEMPO):
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go run ./recompilador/perfil /data/home/Develop/Emular/IOS/web/ipa-ref/mm3freeipad.ipa 10000000`
    Salida literal corrida 1:
    `PERFIL_A2 pasosTraza=10000000 erroresInterp=0 eventosEntregados=7 pcsUnicas=8382 entrada=arm:0x3FD8 pasosMaquina=9999999 pcFinal=0x62A24 eventosBucle=4`
    `COBERTURA ponderada=4.57% visitasCubiertas=456796 unicasCubiertas=706 rachaMediaCubierta=2.370 rachas=192754 rachaMaxCubierta=12`
    `BLOQUES totales=1992 compilables=520 instrucciones=8447 soportadas=4128 nosoportadas=4319 servicios=0`
    `FALLBACKS visitas=9543204 unicas=7676 erroresDescubrimiento=2365 llamadasDescubrimientoExtra=2651`
    `TIEMPO frioDescubrimiento=119.190443ms frioPorBloque=59.834µs calienteInterpTraza=316.013832ms calienteEjecucionIR=801ns pasosIR=1 bloquesIR=1 fronteraIR=no-soportada`
    Corrida 2: mismos pasos/pcsUnicas/cobertura/bloques/fallbacks/pcFinal;
    solo varían los TIEMPO (frío 113.840964ms, traza 310.564154ms).
    Referencias intermedias de la misma ventana: 100000 pasos →
    ponderada 26.35 % (2108 únicas); 1000000 → 10.97 % (5259 únicas): la
    ponderada cae al crecer la ventana al entrar código más diverso.
  - Lectura honesta: con predicado propio (bloque IR totalmente soportado;
    SVC cuenta como frontera) la cobertura ponderada en 10M es **4,57 %**
    (456796/10000000 visitas; 706/8382 PCs únicas), racha media de visitas
    cubiertas 2,370 (definición A3: visitasCubiertas/nºRachas; no es la
    racha-desde-PC-muestreado heredada de 0,04), bloques 520/1992
    compilables, fallbacks 9543204 visitas (7676 únicas; 2365 errores de
    descubrimiento en llamadas extra con tope 64). Descubrimiento frío:
    ~0,11 s total, ~57–60 µs/bloque (con ~2651 llamadas extra). La
    ejecución IR caliente sigue parando en el primer paso
    (`pasosIR=1`, frontera no-soportada): la primera instrucción desde la
    entrada no tiene semántica IR. Por tanto **no se afirma velocidad ni
    equivalencia con el 4,0 %/0,04 heredados** (predicado, ventana y
    definición de racha distintos; sin entrega de entrada táctil, la
    ventana es la sesión de arranque+menú que el motor recorre solo).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.002s` / `ok      nucleo/cpu 0.011s`.
    `go vet ./recompilador ./recompilador/perfil` (con `tcr`) → sin salida.
  - Siguiente tarea concreta propuesta (sin enchufar): ampliar la IR a
    memoria (LDR/STR, el hueco dominante: 4319/8447 instrucciones
    descubiertas no soportadas) con diferenciales contra el intérprete,
    antes de cualquier backend WASM sobre la IR o medida de velocidad A/B.

- A4-IR-MEMORIA (2026-12-10; commits `34d100f` memoria+mid-IT+conexión,
  `598a597` lógicas/MVN; DISENO en el commit siguiente; sin push, sin
  enchufar):
  - IR ampliada: LDR/STR de un registro (palabra/byte/media, signo en
    LDRSB/LDRSH, offset inmediato ±, writeback tras acceso, post-indexado,
    offset por registro con el quirk Tamano==4 del intérprete, literal
    Thumb Rn=15 alineado) y AND/ORR/EOR/BIC/MVN con banderas lógicas.
    `EjecutarIR` recibe ahora la memoria; acceso fuera de rango o memoria
    nil = frontera precisa antes de la instrucción (documentado).
  - Diferenciales EJECUTADOS vs intérprete (estado completo + memoria):
    `TestBloquesMemoriaA32Diferencial`, `TestBloquesMemoriaThumbDiferencial`,
    `TestBloquesLogicasDiferencial`, `TestBloquesMemoriaFueraDeRangoYNil`.
  - Condición previa del crítico A2 (antes de enchufar):
    `TestBloquesReanudarMidIT` — frontera NoSoportada en mitad de un IT
    (MUL bajo ITE EQ): la IR para en su PC con el estado previo aplicado y
    la reanudación **desde la entrada del bloque** con el intérprete
    reproduce el estado final exacto de la referencia completa. Queda
    como contrato en DISENO §5: dentro de un IT nunca se reanuda en el PC
    de la frontera; con esa vía el caso no necesita maquinaria extra.
  - API (decisión explícita en DISENO §4 y GoDoc): `DescubrirBloques*` y
    `EjecutarIR` quedan como API de bajo nivel para análisis (límites
    ≤0 = sin límite, a propósito); el punto de conexión es
    `DescubrirParaEjecucion` + `EjecutarParaEjecucion` (cotas >0 y memoria
    obligatorias; test `TestEjecutarParaEjecucionExigeCotas`).
  - Re-perfil 10M (mismo comando determinista; dos corridas idénticas
    salvo TIEMPO) — literal corrida 1:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go run ./recompilador/perfil /data/home/Develop/Emular/IOS/web/ipa-ref/mm3freeipad.ipa 10000000`
    `COBERTURA ponderada=71.65% visitasCubiertas=7164615 unicasCubiertas=3143 rachaMediaCubierta=13.321 rachas=537863 rachaMaxCubierta=1572883`
    `BLOQUES totales=1992 compilables=1186 instrucciones=8447 soportadas=7318 nosoportadas=1129 servicios=0`
    `FALLBACKS visitas=2835385 unicas=5239 erroresDescubrimiento=2365 llamadasDescubrimientoExtra=2651`
    `TIEMPO frioDescubrimiento=92.061435ms frioPorBloque=46.215µs calienteInterpTraza=309.356933ms calienteEjecucionIR=5.058µs pasosIR=11 bloquesIR=4 fronteraIR=no-soportada`
    Antes (A3): ponderada 4,57 %, compilables 520/1992, no soportadas
    4319, pasosIR=1. Ahora: ponderada **71,65 %**, compilables **1186**,
    no soportadas **1129**, pasosIR efectivos **11 en 4 bloques** hasta la
    primera frontera (el hot path se para tras el BLX de arranque; el
    siguiente hueco dominante en caliente será PUSH/LDM/STM). Sin afirmar
    velocidad: no hay A/B equivalente todavía.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.002s` / `ok      nucleo/cpu 0.011s`.
    `go vet ./recompilador ./recompilador/perfil` (con `tcr`) → sin salida.
  - Siguiente tarea concreta: PUSH/POP/LDM/STM en la IR con diferenciales
    (prólogos y retorno del BLX de arranque), antes de backend WASM o A/B.

- A5-IR-PILA-Y-ENCHUFE (2026-12-10; commits `28c5bb2` código+tests,
  `150bf6a` DISENO; sin push, nada enchufado todavía):
  - IR de pila: LDM/STM/PUSH/POP en todos los modos con la semántica del
    intérprete (chequeo de rango previo de todo el bloque, writeback
    anticipado con base en lista —en STM se almacena la base ya
    actualizada—, PC en lista con interworking por bit 0). Diferenciales
    ejecutados con casos límite: lista completa (14 registros), lista
    vacía (rechazada por el decodificador compartido: la IR para antes y
    el intérprete errora), base en lista en ambos sentidos, PC en
    POP/LDM (A32→Thumb y Thumb→Thumb), PUSH/POP Thumb.
  - (a) Mid-IT con snapshot REAL (`TestBloquesReanudarMidIT` reescrito):
    snapshot registros+memoria en la entrada del bloque → IR sobre copias
    vivas para mid-IT → restaura snapshot → intérprete hasta el mismo
    estado final que la referencia. DISENO §5 corregido: garantiza
    equivalencia **con snapshot de entrada**; reanudar en el PC de la
    frontera rompería la ITSTATE (sin snapshot no hay reanudación mid-IT
    válida). El anterior test (intérprete dos veces desde cero) queda
    sustituido.
  - (b) Diferenciales de memoria que faltaban
    (`TestBloquesMemoriaCasosCritico`): Rn==Rd con writeback (rechazado
    por el decodificador compartido en ambas rutas; la IR para antes sin
    tocar r1), LDRSB/LDRSH con extensión de signo, literal Thumb Rn=15
    (PC alineado +8), offset por registro con desplazamiento LSL#2 y
    signo menos, STR post-indexado fuera de rango (Rn intacto y memoria
    intacta en la frontera, asertado).
  - (c) API sin cotas — decisión ejecutada: **toda** la API pública exige
    cotas positivas (`DescubrirBloques*` errora con ≤0; `EjecutarIR`
    devuelve frontera límite inmediata con `maxInstrs<=0` sin ejecutar
    nada). Firmas intactas; actualizados tests (4096) y perfil
    (descubrimiento principal con 1 000 000). Ya no existe vía pública
    «sin límite» que un enchufe pueda tomar por accidente; los wrappers
    `*ParaEjecucion` quedan como punto de conexión nominal reforzado.
  - Re-perfil 10M (mismo comando, x2 idéntico salvo TIEMPO):
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go run ./recompilador/perfil /data/home/Develop/Emular/IOS/web/ipa-ref/mm3freeipad.ipa 10000000`
    `COBERTURA ponderada=73.18% visitasCubiertas=7317702 unicasCubiertas=4122 rachaMediaCubierta=13.365 rachas=547546 rachaMaxCubierta=1572883`
    `BLOQUES totales=1992 compilables=1431 instrucciones=8447 soportadas=7712 nosoportadas=735 servicios=0`
    `FALLBACKS visitas=2682298 unicas=4260 erroresDescubrimiento=2365 llamadasDescubrimientoExtra=2651`
    `TIEMPO frioDescubrimiento=91.112646ms frioPorBloque=45.739µs calienteInterpTraza=309.33508ms calienteEjecucionIR=10.796µs pasosIR=27 bloquesIR=5 fronteraIR=no-soportada`
    Antes (A4): 71,65 %, 1186 compilables, 1129 no soportadas, pasosIR=11.
    Ahora: **73,18 %**, **1431** compilables, **735** no soportadas,
    pasosIR **27 en 5 bloques**. Sin afirmar velocidad (sin A/B).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.002s` / `ok      nucleo/cpu 0.010s`.
    `go vet ./recompilador ./recompilador/perfil` (con `tcr`) → sin salida.
  - Siguiente tarea concreta: desglosar las 735 no soportadas por `OpCPU`
    en el perfil y atacar la familia dominante (probable multiplicación/
    VFP/LDRD) con diferenciales, antes de backend WASM o A/B de velocidad.

- A6-FAMILIA-DOMINANTE (2026-12-10; commits `60f3e41` desglose+CBZ/CBNZ,
  `4eaa983` correcciones documentales; sin push, inerte):
  - Desglose añadido al instrumento (salida determinista
    `NOSOPORTADAS_POR_OP`, sin cambiar el predicado de compilable).
    Literal pre-CBZ (suma 735): `cbz(44)=155 vfp(49)=123 movw(36)=97
    ldr(7)=93 rsb(16)=66 cbnz(45)=56 blx(46)=46 tst(19)=45 extender(50)=18
    vfp-pila(48)=14 mul(21)=10 tbb(42)=4 adc(14)=2 mla(22)=2 tbh(43)=2
    ldrd(40)=1 coproc(47)=1`.
  - Familia dominante implementada: **CBZ/CBNZ** (211/735). IR con
    `Rt` y ops propias; el no-tomado cae explícito a la siguiente
    instrucción (bug cazado por el diferencial: sin eso el bloque elegía
    el destino). Diferencial `TestBloquesCbzCbnzDiferencial` (tomado/no
    tomado en ambas, estado completo). Sin efectos especiales que
    decidir: es una rama directa ya descubierta en A1.
  - Correcciones del crítico A5: (a) DISENO §4 acota la frase a
    `Descubrir*`/`Ejecutar*` y declara fuera de alcance
    `CompilarA32`/`CompilarThumb` (sin cota en `wasm.go`, limitación
    conocida no tocada); la afirmación anterior «toda la API pública»
    queda corregida. (b) Test/comentarios mid-IT reformulados como
    «replay desde snapshot de entrada» (no mecanismo de restore); DISENO
    §5 ya acotaba bien y no cambia de fondo. En esta entrada de handoff
    la frase A5 «toda la API pública exige cotas» debe leerse acotada a
    `Descubrir*`/`Ejecutar*`.
  - Re-perfil 10M (mismo comando, x2 idéntico salvo TIEMPO):
    `COBERTURA ponderada=73.81% visitasCubiertas=7380918 unicasCubiertas=4579 rachaMediaCubierta=13.746 rachas=536969 rachaMaxCubierta=1572885`
    `BLOQUES totales=1992 compilables=1633 instrucciones=8447 soportadas=7923 nosoportadas=524 servicios=0`
    `NOSOPORTADAS_POR_OP vfp(49)=123 movw(36)=97 ldr(7)=93 rsb(16)=66 blx(46)=46 tst(19)=45 extender(50)=18 vfp-pila(48)=14 mul(21)=10 tbb(42)=4 adc(14)=2 mla(22)=2 tbh(43)=2 ldrd(40)=1 coproc(47)=1`
    `TIEMPO ... pasosIR=27 bloquesIR=5 fronteraIR=no-soportada` (el hot
    path no pasa por CBZ/CBNZ: sin cambio). Antes (A5): 73,18 %, 1431
    compilables, 735 no soportadas. Sin afirmar velocidad.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.002s` / `ok      nucleo/cpu 0.010s`.
  - Siguiente tarea concreta: decisión de diseño para VFP (su banco vive
    en el objeto intérprete, fuera de Registros/memoria: decidir dónde
    reside ese estado en la IR) y MOVW/MOVT (trivial, 97 de MOVW); antes
    de backend WASM o A/B de velocidad.

- A7-MOVW-Y-PREENCHUFE (2026-12-10; commits `d8831a1` código+tests,
  `0e1dca2` DISENO VFP; sin push, inerte):
  - MOVW/MOVT en la IR con diferenciales ejecutados A32+Thumb
    (`TestBloquesMovwMovtDiferencial`): las banderas quedan como el
    preset en ambas rutas —se sigue al intérprete (casos MOVW/MOVT en
    `cpu/interprete.go` sin tocar banderas), no a ARM ARM de memoria—.
  - Pre-enchufe 1 (Rt≥16 en CBZ): guarda en `traducir` (→NoSoportada) y
    defensa gemela en el ejecutor; `TestBloquesCbzRtFueraDeBanco`
    construye la IR a mano con Rt=16 y aserta frontera sin panicar. Vía
    decodificador es inalcanzable (Rt 0-7 en CBZ Thumb).
  - Pre-enchufe 2 (CBZ/CBNZ bajo IT ejecutado):
    `TestBloquesCbzBajoITDiferencial` —CBZ bajo IT EQ y CBNZ bajo IT NE,
    tomados y no tomados contra el intérprete, estado completo—.
  - VFP (sin implementar): decisión en DISENO §7 —opciones A (snapshot
    del banco en la frontera IR, copia ~260 B por entrada/salida), B
    (ops FP propias por familias sobre ese banco) y C (fallback actual;
    coste medido: 137/8447 instrucciones)—, recomendación: C hasta medir
    visitas en bloques con VFP (métrica que falta); si superan el umbral
    que fije el integrador, A como mecanismo y B incremental
    (transferencias antes que aritmética).
  - Re-perfil 10M (mismo comando, x2 idéntico salvo TIEMPO): ponderada
    73,81 % (visitas 7381486), compilables **1695/1992**, no soportadas
    **427** (`NOSOPORTADAS_POR_OP vfp(49)=123 ldr(7)=93 rsb(16)=66
    blx(46)=46 tst(19)=45 extender(50)=18 vfp-pila(48)=14 mul(21)=10
    tbb(42)=4 adc(14)=2 mla(22)=2 tbh(43)=2 ldrd(40)=1 coproc(47)=1`),
    pasosIR 27 en 5 bloques (sin cambio). Antes (A6): 1633 compilables,
    524 no soportadas. Sin afirmar velocidad.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.005s` / `ok      nucleo/cpu 0.013s`.
  - Siguiente tarea concreta: medir visitas en bloques con VFP en el
    perfil (criterio de la decisión §7) y RSB/TST/ADC (113 entre las
    tres, misma familia de datos) con diferenciales; antes de backend
    WASM o A/B de velocidad.

- A8-CBZ-IT-Y-VFP-MEDIDA (2026-12-10; commits `30f7944` casos+métrica,
  `3387026` DISENO §7; sin push, inerte):
  - Casos discriminantes CBZ/CBNZ bajo IT añadidos a
    `TestBloquesCbzBajoITDiferencial`: CBZ con Rt=0 bajo IT NE con Z=1
    (condición falsa; sin IT saltaría) y CBNZ con Rt≠0 bajo IT EQ con
    Z=0 (condición falsa; sin IT saltaría), inmediatos de MOVS
    intercambiados respecto a A7. Discriminan el mutante que ignora la
    condición IT porque en los 4 casos A7 `condCumple` coincidía siempre
    con el test de cero (el mutante pasaba); aquí difieren y el mutante
    daría r2=9 donde el correcto da r2=7 (asertado contra el intérprete
    ejecutado, estado completo).
  - Métrica §7 en el perfil (predicado intacto), salida literal x2
    idéntica: `VISITAS_BLOQUES_VFP visitas=11791 pct=0.12% unicas=254
    bloquesConVFP=37`.
  - Decisión con número (DISENO §7): umbral **>5 % de visitas** en
    bloques con VFP para implementar A+B; medido **0,12 %** → **se
    mantiene C (fallback), sin implementar VFP**. Salvedad en DISENO:
    ventana arranque+menú sin entrada de gameplay; si la ventana de
    partida del frente D supera el 5 %, se reabre con la misma métrica.
  - Re-perfil 10M sin cambios de cobertura (73,81 %, compilables 1695,
    no soportadas 427, pasosIR 27); el desglose ya no encabeza VFP por
    visitas sino por instrucciones descubiertas (123).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.002s` / `ok      nucleo/cpu 0.012s`.
  - Siguiente tarea concreta: RSB/TST/ADC (misma familia de datos,
    113 entre las tres en el desglose A6) con diferenciales; antes de
    backend WASM o A/B de velocidad.

- A9-RSB-TST-ADC (2026-12-10; commits `9b8e720` código+tests,
  `803709e` DISENO; sin push, inerte, VFP sin implementar):
  - RSB/TST/ADC en la IR siguiendo a `ejecutarDatos` del intérprete:
    RSB resta invertida (b−a, banderas como resta b,a), ADC suma el
    carry de entrada leído antes de escribir y actualiza con
    `actualizarAdicionCarry` (C por suma total, V por signos), TST solo
    banderas sin escribir destino (lógicas con carry del shifter).
    Diferenciales ejecutados A32 (carry inicial, sin S, inmediato y
    registro, TST inmediato y con desplazamiento LSL, overflow V en el
    último ADCS) y Thumb (RSBS con cero interno del decodificador,
    ADCS con acarreo propagado): estado completo en verde.
  - Re-perfil 10M (mismo comando, x2 idéntico salvo TIEMPO):
    `COBERTURA ponderada=87.57% visitasCubiertas=8757377 unicasCubiertas=5152 rachaMediaCubierta=20.301 rachas=431367 rachaMaxCubierta=1572885`
    `BLOQUES totales=1992 compilables=1787 instrucciones=8447 soportadas=8133 nosoportadas=314 servicios=0`
    `NOSOPORTADAS_POR_OP vfp(49)=123 ldr(7)=93 blx(46)=46 extender(50)=18 vfp-pila(48)=14 mul(21)=10 tbb(42)=4 mla(22)=2 tbh(43)=2 ldrd(40)=1 coproc(47)=1`
    `VISITAS_BLOQUES_VFP visitas=11791 pct=0.12% unicas=254 bloquesConVFP=37`
    `TIEMPO ... pasosIR=27 bloquesIR=5 fronteraIR=no-soportada`
    Antes (A8): 73,81 %, 1695 compilables, 427 no soportadas. Ahora:
    **87,57 %**, **1787** compilables, **314** no soportadas (las 113 de
    RSB/TST/ADC fuera del desglose), pasosIR 27 (la cadena de arranque no
    pasa por ellas). VFP sigue en fallback C por métrica (0,12 % < 5 %,
    DISENO §7). Sin afirmar velocidad.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.002s` / `ok      nucleo/cpu 0.009s`.
  - Siguiente tarea concreta: LDR a PC (93 no soportadas, interworking
    por bit 0 como LDM-PC) y extender (18) con diferenciales; VFP solo si
    una ventana de gameplay del frente D supera el 5 % de visitas.
  - Condición del crítico A9 (solo tests; cero cambios en producción):
    tres casos nuevos en `bloques_test.go` —ADC sin S terminado
    inmediatamente con CPSR centinela 0xF0000000, TST terminado tras la
    instrucción con centinela 0xDEADBEEF en Rd, RSBS A32 aislado con
    préstamo (C) y overflow (V) sin ADCS posterior— y evidencia de
    mutantes en copia desechable (`~/Develop/.tmp/mut-a9`, borrada tras
    usarla): MUT2 (ADC siempre banderas) →
    `bloques_test.go:1544: ADC sin S: CPSR IR=0x00000000 intérprete=0xF0000000` FAIL;
    MUT3 (TST escribe Rd) →
    `bloques_test.go:1573: TST sin escritura: R[0] IR=0x00000000 intérprete=0xDEADBEEF` FAIL;
    mutante RSB sin banderas →
    `RSBS aislado prestamo: CPSR IR=0x00000000 intérprete=0x80000000` y
    `overflow: CPSR IR=0x00000000 intérprete=0x90000000` FAIL. En el
    worktree real el gate queda verde (ver abajo). Nota de codificación
    verificada con el desensamblador del proyecto: en ADC el carry de
    entrada se suma también sin S (r0=14, no 13) y en RSBS el minuendo
    es Rm/el inmediato (overflow con Rm=0x7FFFFFFF, Rn=0xFFFFFFFF).

- A10-LDRPC-EXTENDER (2026-12-10; commits `df9d9c1` código+tests,
  `0d07ff6` DISENO; sin push, inerte):
  - LDR palabra a PC en la IR (`OperacionLDR` con Rd=15 ya no se traduce
    a NoSoportada): interworking por bit 0 como LDM-PC (Thumb según el
    bit 0 cargado, PC almacenado con el bit limpio), solo para LDR
    palabra —LDRB/LDRH/LDRSB/LDRSH a PC siguen fuera porque el Paso del
    intérprete solo salta en `OperacionLDR`—. El descubrimiento ya lo
    trataba como terminador indirecto: verificado por test (bloque
    indirecto sin sucesores estáticos inventados; con condición A32 el
    sucesor es solo la caída). Diferenciales ejecutados A32 par/impar y
    Thumb par/impar contra el intérprete, estado completo + modo Thumb.
  - Familia extender (18): UXTB/SXTB/UXTH/SXTH y acumulativos
    (UXTAB/SXTAB/UXTAH/SXTAH) replicando el caso `OperacionExtender`
    del intérprete (rotación del decodificador, recorte y signo,
    suma de Rn solo en la forma acumulativa, sin banderas).
    Diferenciales A32 (cadena de los 5 vectores de
    `cpu/decodificador_test.go`, r1 final 0x0000FFA0) y Thumb
    (SXTH+UXTB), estado completo.
  - Re-perfil 10M (mismo comando, x2 idéntico salvo TIEMPO):
    `COBERTURA ponderada=91.27% visitasCubiertas=9127136 unicasCubiertas=5383 rachaMediaCubierta=21.569 rachas=423169 rachaMaxCubierta=1572885`
    `BLOQUES totales=1992 compilables=1895 instrucciones=8447 soportadas=8244 nosoportadas=203 servicios=0`
    `NOSOPORTADAS_POR_OP vfp(49)=123 blx(46)=46 vfp-pila(48)=14 mul(21)=10 tbb(42)=4 mla(22)=2 tbh(43)=2 ldrd(40)=1 coproc(47)=1`
    `TIEMPO ... pasosIR=27 bloquesIR=5 fronteraIR=sin-bloque`
    Antes (A9): 87,57 %, 1787 compilables, 314 no soportadas (ldr 93 y
    extender 18 fuera del desglose). La frontera caliente pasa de
    no-soportada a sin-bloque (mismos 27 pasos). VFP sigue C por métrica
    (0,12 %). Sin afirmar velocidad.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.003s` / `ok      nucleo/cpu 0.013s`.
  - Siguiente tarea concreta: BLX por registro (46; destino dinámico
    enlazando LR como BXLR+enlace) y MUL/MLA (12) con diferenciales;
    VFP solo si una ventana de gameplay supera el 5 % de visitas.
  - Condición del crítico A10 (tests; con UN fix de producción mínimo,
    ver abajo): (1) `TestBloquesLdrPcCondicionalFalso` —LDRNE pc con
    Z=1 cae a la continuación sin cambio de modo ni interworking
    espurio, PC/Thumb/CPSR iguales al intérprete—; (2)
    `TestBloquesLdrbPcFrontera` —carga a PC no-palabra: motivo
    NoSoportada, PC en la instrucción, carga no ejecutada (memoria y
    registros intactos salvo el MOV previo del bloque; contrato de
    frontera precisa/replay de DISENO §5)—; (3)
    `TestBloquesExtenderRotacionYR15` —UXTB ROR#8 y SXTH ROR#16
    ejecutados vs intérprete, Rd=15 (escribe PC y sigue secuencial en
    ambas rutas, sin guarda nueva: es lo que hace el intérprete) y Rm=15
    (lee el PC de la instrucción en ambas rutas)—.
    **Divergencia real destapada y corregida aquí:** el caso 2 falló al
    principio porque `esEscrituraPC` no incluía LDRB/LDRH/LDRSB/LDRSH y
    la IR ejecutaba la carga a PC en vez de parar; fix general en
    `bloques.go` (esas cargas con Rd=15 ahora son escritura-a-PC: se
    traducen a NoSoportada y cierran el bloque como indirectas). Tras el
    fix el gate queda verde y el re-perfil 10M de control es idéntico a
    A10 (91,27 %, 1895 compilables, 203 no soportadas).

- A11-BLXREG-MUL (2026-12-10; commits `7c188b9` código+tests,
  `f72d098` DISENO; sin push, inerte):
  - BLX por registro en la IR: enlaza LR (PC+Tamano, con bit 0 en Thumb
    como el Paso del intérprete), interworking por el bit 0 del destino
    leído con semántica PC+8/+4 si Rm=15, terminador indirecto sin
    sucesores inventados (verificado por test). Diferenciales ejecutados
    A32 par/impar, Thumb par (a ARM) y cadena Thumb completa
    BLX→MOVS→BX LR→caída (descubrimiento fusionado por tramos, como el
    perfil), estado completo + modo. Salvedad DISENO §6: la contabilidad
    interna del intérprete tras BLX (`PorBLX`/`PilaLR`/`LRPrevio`/
    `LRBase`) no se replica; el punto de conexión deberá sincronizarla o
    evitar BLX-reg seguido de SVC antes de enchufar.
  - MUL/MLA: semántica del intérprete (producto Rm×Rs, suma del
    acumulador leída antes de escribir Rd, banderas solo N/Z con S y
    C/V intactas). Diferenciales A32 (MUL/MULS/MLA, enlace Rd==Rm==Ra),
    Thumb MULS. El test de fallback antiguo ahora usa SBC (el MUL ya
    está soportado).
  - Re-perfil 10M (mismo comando, x2 idéntico salvo TIEMPO):
    `COBERTURA ponderada=91.68% visitasCubiertas=9168195 unicasCubiertas=5657 rachaMediaCubierta=21.858 rachas=419444 rachaMaxCubierta=1572885`
    `BLOQUES totales=1992 compilables=1948 instrucciones=8447 soportadas=8302 nosoportadas=145 servicios=0`
    `NOSOPORTADAS_POR_OP vfp(49)=123 vfp-pila(48)=14 tbb(42)=4 tbh(43)=2 ldrd(40)=1 coproc(47)=1`
    `TIEMPO ... pasosIR=27 bloquesIR=5 fronteraIR=sin-bloque`
    Antes (A10): 91,27 %, 1895 compilables, 203 no soportadas (blx 46 y
    mul/mla 12 fuera del desglose). VFP sigue C por métrica (0,12 %).
    Sin afirmar velocidad.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.003s` / `ok      nucleo/cpu 0.014s`.
  - Siguiente tarea concreta: TBB/TBH (6, tablas dinámicas mismo patrón
    indirecto) y colas LDRD/coproc (1+1); el grueso residual es la
    decisión VFP (§7), que solo se reabre con ventana de gameplay >5 %.

- A12-TBB-LDRD-COLAS (2026-12-10; commits `6d30560` código+tests,
  `36299c6` DISENO; sin push, inerte):
  - TBB/TBH en la IR (decodificador sí los emite: Thumb-2): semántica
    del Paso del intérprete (índice Rm directo, tabla en Rn o PC+4 si
    Rn=15, destino pcOp+2·entrada), terminador indirecto; además guard
    nueva: TBB/TBH no-últimos bajo IT ahora son error duro de
    descubrimiento como el resto de ramas (antes no estaban en la lista
    `esRama` de `recorrer`). Diferenciales: TBB [r0,r1] (vector de
    `cpu/ampliado5_test.go`), TBH [pc,r1], y TBB como última de IT
    tomado/no-tomado (TBB no estaba cubierto bajo IT por ningún test).
    Fuera de rango de tabla = frontera precisa (divergencia documentada
    frente al Leer8=0 del intérprete).
  - LDRD/STRD en la IR (vectores Thumb-2 de `cpu/ampliado4_test.go`):
    Rd primera palabra, Ra ([64] Rd+1 en el decodificador) segunda,
    rango de 8 bytes chequeado antes. Coproc: el decodificador sí lo
    emite (`0xF000EEB8`) y el intérprete solo emite diagnóstico sin
    efecto arquitectónico → IR no-op secuencial con diferencial de
    estado (divergencia solo en el evento, documentada en DISENO §6).
  - BLX Rm=15 (condición pre-enchufe del crítico A11): ejecutado en
    ambas rutas —A32 lee PC+8 (destino 8, LR=4) y Thumb (PC+4)&^1
    (destino 4, LR=3)—; el decodificador lo acepta (no UNPREDICTABLE en
    esta implementación), así que no hay guarda nueva: diferencial
    directo (`TestBloquesBlxPcDiferencial`).
  - Re-perfil 10M (mismo comando, x2 idéntico salvo TIEMPO):
    `COBERTURA ponderada=91.70% visitasCubiertas=9170131 unicasCubiertas=5664 rachaMediaCubierta=21.866 rachas=419388 rachaMaxCubierta=1572885`
    `BLOQUES totales=1992 compilables=1955 instrucciones=8447 soportadas=8310 nosoportadas=137 servicios=0`
    `NOSOPORTADAS_POR_OP vfp(49)=123 vfp-pila(48)=14`
    `VISITAS_BLOQUES_VFP visitas=11791 pct=0.12% unicas=254 bloquesConVFP=37`
    `TIEMPO ... pasosIR=27 bloquesIR=5 fronteraIR=sin-bloque`
    Antes (A11): 91,68 %, 1948 compilables, 145 no soportadas. **Todo lo
    no soportado restante es familia VFP** (decisión C por métrica,
    0,12 % < 5 %). Sin afirmar velocidad.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.006s` / `ok      nucleo/cpu 0.013s`.
  - Siguiente tarea concreta: ninguna familia ISA pendiente salvo VFP;
    el siguiente paso con sentido es el backend WASM sobre la IR solo si
    el integrador lo prioriza, o la ventana de gameplay del frente D para
    reabrir §7 con métrica >5 %.
  - Condición del crítico A12 (solo tests, sin tocar producción):
    (1) `TestBloquesTablaMitadDeIT` —TBB y TBH en mitad de un IT (no
    últimos): error duro de descubrimiento y ningún bloque ejecutable,
    como SVC-en-IT—; (2) `TestBloquesLdrdStrdSegundaFueraDeRango` —con la
    segunda palabra fuera de rango, frontera precisa sin tocar ni
    registros ni memoria en ambas rutas (en LDRD no cargan Rd/Ra; en
    STRD ni la primera palabra se escribe; el intérprete también falla
    el rango completo antes de tocar nada)—; (3)
    `TestBloquesTbhDesalineadoYFueraDeRango` —base impar 0x101: lectura
    desalineada coincidente con el intérprete (mismo Leer16 por bytes);
    tabla fuera de rango: la IR para antes (documentado en DISENO §6) y
    el intérprete lee 0 y salta a pcOp—; ambas conductas reales fijadas
    por test, sin criterio nuevo. Ningún caso destapó divergencia
    producción nueva: el gate queda verde sin tocar `bloques.go`.

- A14-EMISOR-WASM (2026-12-10; commits `b5a67c4` emisor+test Node,
  `064d6e0` DISENO §8; sin push, SIN enchufar al motor, sin afirmar
  velocidad de ejecución):
  - `EmitirWASM` en `recompilador/emisor.go`: ABI documentada en DISENO
    §8 (marco r0-r15+CPSR en memoria lineal exportada offset 0/64,
    `run` con dispatcher por id de bloque y una función por bloque;
    banderas N/Z/C/V como enteros 0/1 en globales). Subconjunto:
    MOV/MOVW/MOVT, ADD/SUB/CMP, lógicas AND/ORR/EOR/BIC/MVN, RSB/ADC/TST
    (carry del desplazador incluido; shifts por registro no), B, CBZ/CBNZ,
    BX LR como salida e IT/condición ARM envolviendo instrucciones.
    Fuera del subconjunto (memoria, pila, BL/BLX, SVC/fronteras, VFP,
    extender, tablas, coproc, escritura a PC): error explícito, nunca
    emisión silenciosa (test `TestEmitirFueraDeSubconjunto` con
    LDR/SVC/BL).
  - Verificación ejecutable en Node v22
    (`TestEmitirWASMNodeBloques`, salta con mensaje si falta node):
    bloque recto A32 (MOVW/MOVT/ADCS/RSBS/TST), bucle CBZ Thumb e IT
    tomado/no-tomado comparan r0-r14+CPSR contra `EjecutarIR` en verde.
    Bug cazado por la primera corrida: los índices de función asignaban
    `run` a `cargar` (el módulo no ejecutaba nada); corregido antes del
    verde.
  - Coste medido: emisión mediana **2,9 µs/módulo de 3 bloques** (n=201,
    `TestEmitirCosteMediana`), ≈1 µs/bloque, frente al descubrimiento
    frío del perfil de A12 (~47 µs/bloque): emitir ≈50× más barato que
    descubrir. No se afirma velocidad de ejecución: eso es A/B posterior
    en el motor con el punto de conexión.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.227s` / `ok      nucleo/cpu 0.091s`
    (incluye el harness Node; con `-v` se ve también la línea de coste).
  - Siguiente tarea concreta: ampliar el subconjunto emitido (memoria
    LDR/STR es el siguiente escalón natural sobre el ABI actual) solo si
    el integrador lo prioriza; la medida de velocidad de ejecución sigue
    siendo A/B posterior con el punto de conexión, no de este prototipo.

- A15-EMISOR-MEMORIA (2026-12-10; commits `aa57037` emisor+Node,
  `77bc8a8` DISENO §8; sin push, sin enchufar, sin afirmar velocidad):
  - Emisor ampliado a LDR/STR simples sobre la memoria lineal exportada:
    palabra/byte/media (con/sin signo), offset inmediato ±, por registro
    con desplazamiento inmediato y signo, literal Thumb, post-indexado
    y writeback —misma semántica de direccionamiento que
    `ejecutarMemoriaIR`—. El chequeo de rango va **en ejecución**: acceso
    fuera de rango para antes de tocar nada, deja estado=1 en la palabra
    68 del marco e id=-2 (frontera precisa, como `EjecutarIR`); BX LR
    sale con estado 0. Fuera del subconjunto siguen LDRD/STRD, pila,
    BL/BLX, SVC, VFP, extender, tablas y coproc (error de emisión).
  - Diferenciales Node vs `EjecutarIR` (estado completo + memoria):
    LDR con writeback, STR con la base en el registro destino, offset
    por registro LSL#2 y fuera de rango (estado=1, memoria intacta) en
    `TestEmitirWASMMemoria`. Bug cazado por la primera corrida: la
    palabra de estado en el offset 68 se emitía como byte sleb directo
    (68 = −60) y atrapaba fuera de rango en toda corrida; corregido con
    `sleb(68)` antes del verde.
  - Condiciones del crítico A14 cerradas ejecutando: (a)
    `TestEmitirWASMCMPOverflowV` —CMP 1−0x80000000 (V=1,C=0) + MOVS con
    shifter LSL#2: CPSR completo comparado, V conservada, C del
    shifter—; (b) `TestEmitirWASMBucleCBZMultiIteracion` —contador
    3→0 con CBZ por iteración y B hacia atrás: 3 vueltas reales del
    dispatcher, r0=3/r1=0 idénticos en ambas rutas—.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.898s` / `ok      nucleo/cpu 0.081s`.
  - Siguiente tarea concreta: solo si el integrador prioriza el emisor,
    LDRD/STRD y pila sobre el mismo ABI (ranges chequeados iguales); la
    velocidad de ejecución sigue siendo A/B posterior con el punto de
    conexión en el motor, no de este prototipo.
  - Condiciones del crítico A15 (solo tests + exportar el id en el marco
    en `guardar`): (1) los tres casos NO-OOR de memoria llevan ahora
    centinelas presetadas en 0x100/0x108 añadidas a las `addrs`
    comparadas, asertadas intactas en ambas rutas (toda dirección
    presetada en `datos` debe quedar intacta en WASM); (2) nuevo caso
    previo-aplicado+OOR: MOVS r0,#7 seguido de LDR fuera de rango deja
    r0=7 en ambas rutas y destino intacto, con el **id exportado en el
    marco (offset 72) asertado=-2** (y −1 en salida normal); DISENO §8
    actualizado en consecuencia —no se rebaja el claim, se hace
    verificable—; (3) `TestEmitirWASMShifterCarryEscribeC`: CMP con
    C=0,V=1 seguido de MOVS r0,r2,lsl#2 con bit30 de r2=1 → CPSR exacto
    C|V asertado (un mutante «MOVS no toca C» daría solo V y falla).
    Ningún caso destapó divergencia nueva en producción además del
    export del id, que era la decisión pedida.

- A16-EMISOR-PILA-LDRD (2026-12-10; commits `000aa3e` emisor+tests,
  `9ef12ff` DISENO §8; sin push, sin enchufar, sin afirmar velocidad):
  - Emisor ampliado a pila LDM/STM/PUSH/POP en todos los modos sobre el
    ABI vigente (semántica de `ejecutarBloqueIR`: direcciones por modo,
    Decrementar fuerza DB, rango completo chequeado antes de tocar
    nada, writeback anticipado con la base en lista —en STM se almacena
    la base ya actualizada; en LDM prevalece la carga— y posterior si la
    base no está en lista) y a LDRD/STRD con chequeo de rango de 8 bytes
    previo (frontera estado=1/id=-2 sin efectos parciales). PC en lista
    (LDM/POP) queda **fuera** del subconjunto emitido: error de emisión
    (test `TestEmitirFueraDeSubconjunto` con LDM-PC), nunca emisión
    incorrecta.
  - Diferenciales Node vs `EjecutarIR` (estado completo + memoria +
    centinelas): pila A32 completa (STMDB/LDMIA/STMIA/LDMDA), STM y LDM
    con base en lista, PUSH/POP Thumb, LDRD/STRD dentro de rango
    (vectores Thumb-2) y frontera de segunda palabra fuera de rango en
    ambas (ni registros ni primera palabra tocados, id=-2 asertado).
  - Re-perfil 10M (mismo comando, x2 idéntico salvo TIEMPO) sin cambios
    de cobertura IR (el perfil no usa el emisor): ponderada 91,70 %,
    compilables 1955/1992, no soportadas 137 (solo VFP: 123+14),
    pasosIR 27. VFP sigue C por métrica (0,12 % < 5 %).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.204s` / `ok      nucleo/cpu 0.090s`.
  - Siguiente tarea concreta: nada de ISA pendiente salvo VFP-decisión
    (§7, solo con ventana de gameplay >5 %); el emisor solo crece si el
    integrador lo prioriza (siguiente escalón natural: BL con retorno
    por dispatcher o PC-en-lista vía id de bloque dinámico).
  - Condición CONFIRMADA del crítico A16 (bug real, fix mínimo en
    `validarEmision`): Ra=15 en LDRD/STRD Thumb se emitía en silencio
    (`EmitirWASM err=<nil>` en la sonda del crítico:
    STRD r0,r15,[r1] y LDRD r14,r15) porque solo se rechazaba Rd>=15; el
    emisor lee el global 15 sin fijarlo por instrucción como hace
    `EjecutarIR` (`regs.R[15]=ins.PC`), así que STRD con Ra=15 no primero
    almacenaría otro valor que el intérprete. Ahora Ra>=15 en dobles
    palabra errora la emisión (mismo criterio que Rd), con casos
    STRD Ra=15 y LDRD Ra=15 en `TestEmitirFueraDeSubconjunto` asertando
    el error «Ra=PC». No se relaja la guarda: ningún caso legítimo con
    Ra=15 debía emitirse (con PC ya fijado en el marco solo acertaría en
    la primera instrucción y por casualidad de estado inicial).

- A17-SYNC-BLX (2026-12-10; commits `ba501d7` guarda+tests, `d0ab5d8`
  DISENO §6; sin push, sin enchufar; emisor sigue errorando BL/BLX):
  - Vía elegida: **(b) evitar por diseño**. `DescubrirParaEjecucion` y
    `EjecutarParaEjecucion` rechazan con error toda ventana (conjunto de
    bloques recibido/descubierto) que contenga a la vez BLX por registro
    y SVC, **antes de ejecutar nada en IR** (fallback íntegro al
    intérprete, cuya contabilidad `PorBLX`/`PilaLR`/`LRPrevio`/`LRBase`
    sí gobierna el SVC siguiente a un BLX). Justificación frente a (a):
    la IR para en toda frontera SVC de todos modos; replicar esa
    contabilidad solo serviría en el instante de la parada y el coste de
    hacerlo mal (LR del llamador corrompido en el SVC) supera al del
    rechazo de la ventana.
  - Test `TestConexionBlxSvcVentana`: ventana CBZ/SVC/BLX Thumb rechazada
    en ambos wrappers con registros intactos tras el intento; controles
    BLX-sin-SVC (cadena Thumb ejecuta por conexión, límite en la caída
    con r0=5) y SVC-sin-BLX (frontera SVC#5 normal) ejecutan por la vía
    de conexión.
  - DISENO §6 sin salvedad abierta: la salvedad BLX-reg queda sustituida
    por esta garantía ejecutada. `EjecutarIR` de bajo nivel sigue
    ejecutando BLX-reg sin SVC (diferenciales A11 intactos).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.506s` / `ok      nucleo/cpu 0.010s`.

- A18-EMISOR-BL (2026-12-10; commits `42343c0` emisor+tests,
  `c01c0bb` DISENO §8; sin push, sin enchufar, sin afirmar velocidad):
  - BL directo en el emisor con retorno por pila del dispatcher en
    globales (profundidad 64): BL enlaza LR como `EjecutarIR` (PC+Tam,
    |1 en Thumb con segunda mitad), apila el id de la caída y salta al
    destino; BX LR desapila (pila vacía = salida id=-1 como antes). El
    desborde de profundidad es frontera precisa (estado=1, id=-2) sin
    ejecutar la llamada. BL anidado funciona sin rediseño (pila).
  - Diferenciales Node vs `EjecutarIR` (estado completo, LR incluido):
    llamada A32 con continuación tras el retorno (salva/restaura LR en
    r4 como el código real), BL anidado en BL (2+10+100=112) y BL Thumb
    con LR impar restaurado. Destino de BL ausente del conjunto emitido
    = error claro («no descubierto») en vez de salto inventado.
    Bug cazado por la primera corrida: el `return` de éxito de la cadena
    de push saltaba el `setBloque` posterior (re-entrada y desborde); el
    éxito ahora cae al final de la cadena y solo el desborde retorna.
  - BLX-reg/BLX-imm siguen errorando la emisión (frontera intacta, test
    `TestEmitirFueraDeSubconjunto` con BLX-reg) y la ventana BLX+SVC de
    A17 sigue rechazada en la conexión (suite verde lo prueba).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.183s` / `ok      nucleo/cpu 0.013s`.
  - Siguiente tarea concreta: ninguna familia del subconjunto emitido
    pendiente salvo VFP-decisión (§7); el siguiente paso con sentido es
    el A/B de velocidad en el motor con el punto de conexión, o PC-en-
    lista vía id dinámico en el emisor si se prioriza.
  - Bug CONFIRMADO del crítico A18 corregido + tests: en `emisionTomada`
    LR se fijaba antes del chequeo de desborde de la pila del dispatcher,
    así que la 65ª llamada mutaba r14 pese a no ejecutarse. Ahora el
    chequeo SP<64 va primero (frontera estado=1/id=-2 con registros
    intactos); de paso se cazó que la constante 64 se emitía como byte
    crudo sleb −64 en ese chequeo (comparación siempre falsa) y se
    sustituyó por `constEmisor`. Tests nuevos:
    `TestEmitirWASMBlDesbordePila` (cadena de 65 BLs: estado=1, id=-2 en
    marco, LR intacto en 508 del 64º enlace, r0 centinela intacto),
    `TestEmitirWASMBlCalleeLeeLR` (callee hace `mov r0,lr` en A32 y
    Thumb: r0=8 y r0=7-impar asertados; un emisor que no fije LR o borre
    el bit 0 falla) y caso BLX-imm en `TestEmitirFueraDeSubconjunto`.
    Gate tras el fix: `ok nucleo/recompilador 1.864s` (suite completa en
    el commit).

- A19-EMISOR-BLXIMM (2026-12-10; commits `e537298` emisor+tests,
  `e3ee9e1` DISENO §8; sin push, sin enchufar, sin afirmar velocidad):
  - BLX inmediato en el emisor sobre la misma pila de retorno que BL:
    LR se fija tras el chequeo de desborde (SP<64, fix A18-condición
    sigue valiendo), bit 0 de LR solo si DestinoARM (Thumb→ARM), destino
    directo resuelto al id del dispatcher (ausente = error claro, nunca
    salto inventado). BLX por registro sigue errorando la emisión y la
    ventana BLX-reg+SVC de A17 sigue rechazada en la conexión.
  - Diferenciales Node vs `EjecutarIR` (estado completo incl. LR y
    modo): BLX-imm A32→Thumb (LR par, retorno a A32), BLX-imm Thumb→ARM
    DestinoARM (vector de `cpu/thumb_blx_test.go`, LR impar restaurado)
    y anidado BLX-imm→BL (la pila del dispatcher lo soporta sin
    rediseño: sub1 Thumb hace BL a sub2 y ambos retornan). El caso
    BLX-imm salió de `TestEmitirFueraDeSubconjunto` (ya se emite).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.692s` / `ok      nucleo/cpu 0.009s`.
  - Siguiente tarea concreta: ninguna familia del subconjunto emitido
    pendiente salvo VFP-decisión (§7); el siguiente paso con sentido es
    el A/B de velocidad en el motor con el punto de conexión, o PC-en-
    lista vía id dinámico en el emisor si se prioriza.

- A20-EMISOR-PC-LISTA (2026-12-10; commits `4d0c25b` emisor+tests; sin
  push, sin enchufar, sin afirmar velocidad):
  - PC en lista emitido vía **id dinámico**: tras el bucle de carga, el
    valor de PC (bit 0 = modo, resto enmascarado) se resuelve contra
    cada clave emitida (dir+Thumb) con una cadena if/else; sin
    coincidencia, frontera estado=1/id=-2 sin ejecutar a ciegas (nunca
    salto estático inventado). STM con PC en lista almacena el PC de la
    instrucción, como el intérprete. Para poder resolver destinos
    dinámicos, `EmitirWASM` emite ahora **todo el mapa recibido**
    (orden determinista por clave, entrada fijada en `run`) en vez de
    solo el alcance estático desde la entrada.
  - Diferenciales Node vs `EjecutarIR` (estado completo + centinelas):
    POP Thumb PC par→ARM e impar→Thumb (cambio de modo), LDMIA con PC a
    otro bloque emitido, y PC desconocido (estado=1/id=-2 asertados,
    carga y writeback previos aplicados en ambas rutas).
  - Huecos del crítico A19 cerrados ejecutando: callee Thumb→ARM que lee
    LR (`mov r0,lr` en la rutina ARM: r0=7 impar asertado en Node) y
    desborde vía BLX-imm (cadena anidada real de 65 BLX-imm
    A32→Thumb-stub→A32: la 65ª para con estado=1/id=-2, LR intacto en
    0x881 del 64º enlace y r0 centinela intacto). Bug cazado al fijarlo:
    la constante 64 del chequeo de desborde se emitía como byte sleb
    crudo (−64, comparación siempre falsa) —hace LR=516 en vez de 256 en
    la primera versión del test—; corregido con `constEmisor(64)` dentro
    del mismo arreglo (la guarda SP<64 sigue yendo antes de fijar LR).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.792s` / `ok      nucleo/cpu 0.013s`.
  - Siguiente tarea concreta: ninguna familia del emisor pendiente salvo
    VFP-decisión (§7); el siguiente paso con sentido es el A/B de
    velocidad en el motor con el punto de conexión.
  - Condición del crítico A20 (solo tests; producción intacta, sin
    divergencia destapada): `TestEmitirWASMStmPcEnLista` ejecuta STMIA
    r0!,{r1,pc} y STMDB sp!,{r0,pc} en Node asertando que el slot de PC
    vale ins.PC (0) en ambas rutas y que el resto de slots/centinelas
    quedan como en `EjecutarIR`; `TestEmitirDeterminista` emite dos
    veces el mismo mapa y una tercera con las claves insertadas en
    orden inverso, exigiendo `bytes.Equal` entre los tres módulos (la
    emisión ya era determinista por construcción: orden total por
    (Dir, Thumb) sobre las claves, sin ordenador que añadir).

- A21-CONEXION-AB (2026-12-10; commits `f124aed` instrumento,
  `2fdcb08` DISENO §8; sin push, sin enchufar, sin afirmar velocidad):
  - Instrumento extendido (predicado de cobertura intacto): la ruta
    caliente usa ahora `EjecutarParaEjecucion` (cotas + ventana
    BLX+SVC), y la salida añade `RUTA_INTERPRETE`, `RUTA_IR_CONEXION`,
    `FALLBACK_CONEXION` y `EQUIVALENCIA_EN_FRONTERA` (segunda máquina
    con el mismo setup solo para fijar el estado del intérprete en el
    paso de la frontera; su coste no entra en los tiempos calientes).
  - Tabla literal (corrida 1; la 2ª da métricas idénticas salvo
    TIEMPO): intérprete 10000000 pasos en 353.08348ms (28.3M pasos/s);
    conexión IR-Go (NO es el emisor WASM) 27 pasos en 5 bloques,
    tiempoCaliente=358.678µs, motivo=sin-bloque pc=0x132D58
    thumb=false; fallback declarado: restoVentana=9999973;
    descubrimiento en frío aparte: 102.34477ms total, ~51µs/bloque.
    Equivalencia en frontera (27 pasos): registros=true cpsr=true
    pc=true thumb=true memoriaCompleta=true.
  - Lectura honesta: la ventana comparable IR termina en el paso 27
    (destino dinámico no descubierto en el conjunto fusionado); no hay
    extrapolación ni ventaja de velocidad afirmada —con estos números el
    A/B no sostiene ninguna ventaja de la ruta IR-Go en esta ventana—.
    Extender la ventana exige descubrir los destinos dinámicos que hoy
    cortan en el paso 27.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.842s` / `ok      nucleo/cpu 0.012s`.
  - Condición del crítico A21 (vía a: segregar): el `tiempoCaliente`
    anterior incluía el escaneo `ventanaBlxSVCContiene` (~1992 bloques)
    dentro de `EjecutarParaEjecucion`. Ahora el perfil cronometra la
    guarda aparte vía el exportado `ComprobarVentanaBlxSVC`
    (`tiempoGuardia`) y el caliente puro solo ejecuta `EjecutarIR`
    (`tiempoCalientePuro`); el `pasosPorSegundo` de la ruta IR se deriva
    solo de este último. Re-perfil 10M tras el cambio (mismas cifras de
    cobertura/pasosIR=27/equivalencia): `tiempoGuardia=276.625µs`,
    `tiempoCalientePuro=33.951µs`, pasosPorSegundo=795264 sobre la
    ventana comparable de 27 pasos (sin extrapolar, como antes). La
    cifra anterior de 358µs mezclaba escaneo+ejecución y queda
    sustituida por esta segregación en DISENO §8.

- A22-VENTANA-DINAMICA (2026-12-11; commits `85554f1` instrumento,
  `0e91d2b` DISENO §8; sin push, sin enchufar, sin afirmar velocidad):
  - Instrumento (solo `recompilador/perfil`, predicado intacto): bucle de
    conexión que, al parar en sin-bloque, descubre el destino solo si fue
    observado en la traza (conteo >0, no añadido antes), sobre la memoria
    completa `memHot` (el stub vive fuera de los segmentos y no está en
    `memSnap`), fusiona, re-chequea la guarda `ComprobarVentanaBlxSVC`
    cronometrada aparte y acumulada en `tiempoGuardia`, y continúa solo
    si pasa. Cobertura publicada desde la foto previa a la extensión.
    `ejecutadosAntesFrontera` incluye un descuento GENÉRICO que solo
    aplica si la frontera fuera SVC/NoSoportada (instrucción contada por
    `EjecutarIR` pero no ejecutada); en A22 NO se disparó
    (`fr.Motivo=sin-bloque`, la SVC nunca contó y el 27 ya excluye la SVC
    por construcción pre-extensión) —no se descontó nada en esta corrida
    (precisión de la condición editorial del crítico A22)—.
  - Tabla literal (corrida con el campo ya renombrado en la condición
    editorial; las corridas A22 dan métricas idénticas salvo TIEMPO):
    `COBERTURA ponderada=91.70% visitasCubiertas=9170131` /
    `BLOQUES totales=1992 compilables=1955 ... nosoportadas=137` /
    intérprete 10000000 pasos en 330.854212ms;
    `TIEMPO ... pasosIR=27 bloquesIR=5 fronteraIR=sin-bloque`;
    `RUTA_IR_CONEXION ... RECHAZADA error="punto de conexión: ventana
    con BLX por registro y SVC: ..." pasosIR=27 tiempoGuardia=426.57µs`;
    `VENTANA_DINAMICA destinosAnadidos=1
    detalle=arm:0x132D58:visitas=36 bloquesDesdeDestino=2
    detalleBloques=arm:0x132D58(term=svc,svc=435,instrs=1)
    guardaPreBlxReg=true guardaPreSVC=false
    blxRegPrefijoEjecutado=0 ejecutadosAntesFrontera=27
    tiempoDescDinamico=10.416µs`;
    `FALLBACK_CONEXION pasosInterpretador=27 restoVentana=9999973`;
    `EQUIVALENCIA_EN_FRONTERA ventanaHastaPasos=27 registros=true
    cpsr=true pc=true thumb=true memoriaCompleta=true`.
  - Nueva frontera declarada (no hay extrapolación): paso 27 ejecutado,
    PC 0x132D58, motivo rechazo de la guarda extendida tras añadir el
    destino observado (1 destino, 36 visitas en traza, el destino es
    `svc 435` de una instrucción). Semántica del campo renombrado
    (condición editorial): `bloquesDesdeDestino=2` son los bloques del
    grafo descubierto desde el destino añadido (antes de fusionar;
    netamente nuevos tras fusionar: 2) —suma de `len(nuevos)` antes de
    que `fusionar` omita existentes; verificado con sonda temporal fuera
    del commit (`SONDA nuevos=2 netos=2`, claves `0x132D58` y
    `0x132D5C`, ninguna preexistente), contra el «1» sugerido en la
    condición, que la sonda descartó—. La guarda
    previa pasaba solo porque el mapa previo no tenía SVC; el BLX-reg
    preexistente del mapa no se ejecutó en el prefijo
    (`blxRegPrefijoEjecutado=0`), pero la guarda vigente (§6) es sobre
    la ventana completa y no se refinó por trayecto en una tarea
    solo-perfil. Además, aun superada la guarda, `EjecutarIR` pararía
    antes de ese SVC en el mismo PC con 27 ejecutadas.
  - Siguiente vía concreta (decisión del punto de conexión, fuera de
    esta tarea): guarda por trayecto ejecutado, segmento mixto que
    reanude en el intérprete en el SVC y reentre en IR tras el retorno,
    o sincronización `PorBLX` (rechazada en §6/A17).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.868s` / `ok      nucleo/cpu 0.012s`.
  - Condición editorial del crítico A22 (solo texto + renombre de campo
    de salida, sin cambio de comportamiento): descuento SVC precisado
    como genérico/hipotético no disparado en A22 (arriba y en DISENO §8);
    campo `bloquesDescubiertos` renombrado a `bloquesDesdeDestino` en
    salida, DISENO y este handoff a la vez, con la semántica verificada
    por sonda temporal (`nuevos=2 netos=2`; el «netamente nuevos tras
    fusionar: 1» sugerido quedó descartado por esa sonda). Re-perfil con
    el campo nuevo: `bloquesDesdeDestino=2 ... fronteraIR=sin-bloque`
    y mismas métricas salvo TIEMPO. Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.810s` / `ok      nucleo/cpu 0.011s`.

- A23-AB-EMISOR-WASM (2026-12-11; commits `a8b90d2` instrumento,
  `4fe461a` DISENO §8; sin push, sin enchufar, sin afirmar velocidad ni
  extrapolar a los 10M):
  - Instrumento (solo `recompilador/perfil`, predicado intacto): tras la
    equivalencia A21/A22 en la ventana de 27 pasos, intenta emitir con
    `EmitirWASM` el conjunto de bloques EJECUTADOS en esa ventana
    (reconstruido deterministamente desde `traza[:27]`), con mediana de
    201 intentos cronometrada aparte y diagnósticos de incompatibilidad
    espejo de `validarEmision`. La rama `RUTA_IR_CONEXION RECHAZADA`
    publica ahora también `tiempoCalientePuro`.
  - Tabla literal (corrida 1 de 2; la 2ª da métricas idénticas salvo
    TIEMPO):
    `A23_IR_GO ventanaPasos=27 bloquesIR=5
    tiempoCalientePuro=56.305µs tiempoGuardia=426.83µs
    tiempoFrioDescubrimiento=86.113794ms tiempoDescDinamico=10.666µs
    equivalenciaConInterprete=true`;
    `A23_WASM_EMITIDO bloquesRuta=5
    clavesRuta=[arm:0x3FD8,arm:0x3FF0,arm:0x3FFC,thumb:0x4004,arm:0x71038]
    intentosEmision=201 exitosEmision=0 tamModulo=0
    tiempoEmisionMediana=521ns
    errorEmision="emisor: bloque sucesor arm:0x4000 no descubierto"
    incompatiblesRuta=arm:0x3FFC(sucesorFueraRuta=arm:0x4000);
    thumb:0x4004(sucesorFueraRuta=thumb:0x4024);
    arm:0x71038(cargaPC@0x7103C,termino-indirecto-no-emitible)
    destinoAnadido=arm:0x132D58(term=svc,svc=435,instrs=1)
    instanciacionNode=no-aplica(sin-modulo)
    ejecucionNode=no-aplica(sin-modulo)
    equivalenciaWASM=no-verificable(sin-modulo)`;
    `A23_DECLARACION ventanaComparable=27pasos declarada;
    prohibidoExtrapolarA10M; sinVentajaAfirmada`.
    Cobertura intacta: ponderada 91,70 %, 1955/1992, 137 no soportadas.
  - Lectura honesta: la ruta WASM no produce módulo en esta ventana real
    (primer error: sucesor de caída `arm:0x4000` fuera de la ruta; en la
    propia ruta hay además `ldr pc` en `0x7103C` con terminador indirecto
    no emitible, y el destino añadido es término SVC). La mediana de
    521 ns es de intentos fallidos hasta el primer error de validación,
    no coste de emisión completa. La instanciación no domina aquí porque
    no existe módulo que instanciar; ejecución en Node y equivalencia
    WASM quedan no-aplica/no verificables sin inventar un módulo
    recortado (fuera del alcance solo-perfil: tocar el emisor exige otra
    autorización). El ABI de 1 página queda además como revisión previa
    documentada en DISENO §8, sin afirmar OOR concreto.
  - Siguiente vía concreta: tarea que autorice `emisor.go` (LDR-PC por
    id dinámico, SVC como frontera de estado ABI, política de cierre de
    sucesores, ABI de memoria) y re-medición A23 con instanciación en
    Node cronometrada aparte de la ejecución.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.951s` / `ok      nucleo/cpu 0.014s`.

- A24-EMISOR-FRONTERAS (2026-12-11; commits `8946067` emisor LDR-PC/SVC/
  multipágina + tests Node, `3042abd` fix BIC/MVN, `3cbb8ce` perfil con
  cierre y Node aparte, `cf65c3a` DISENO §8; sin push, sin enchufar, sin
  afirmar velocidad ni extrapolar a los 10M):
  - Emisor (`recompilador/emisor.go`): LDR palabra a PC por id dinámico
    (valor cargado manda, bit 0 = interworking, desconocido =
    estado=1/id=-2 sin ejecutar a ciegas, global PC enmascarado como la
    IR; no-palabra a PC y STR a PC siguen error, guardas Ra=PC de A16
    intactas); SVC como frontera de estado estado=1/id=-2 ANTES del SVC
    (condición falsa = caída, como la IR); `EmitirWASMConPaginas`
    multipágina optativa (`paginas` 1..65536, ≤0 error;
    `EmitirWASM` = caso 1 página, bytes idénticos). Política de
    sucesores cerrada y documentada en DISENO §8: el emisor exige todo
    sucesor dentro del mapa (si falta, error claro de ese bloque) y el
    llamador aporta el conjunto cerrado.
  - Bug real cazado por la re-medición y corregido con test
    cayendo/después (`TestEmitirWASMBicYMvn`): el antiguo `opI32Not`
    0x67 es `i32.clz`, no un NOT (WASM no lo tiene); BIC/MVN emitían
    `clz` —en la ventana real `bic sp,sp,#7` dejaba sp=0 y el push Thumb
    paraba fuera de rango con equivalencia falsa—; ahora `xor` con −1.
    (El `wasm.go` legado conserva su constante; el emisor nuevo ya no
    la usa.)
  - Perfil: conjunto emitido = cierre acotado de sucesores (cota 4096)
    desde los 5 bloques ejecutados + destino SVC añadido = 14 bloques,
    sin saltos inventados; emisión multipágina (1044 págs.), imagen
    guest inicial cargada fuera de los cronómetros de instanciación y
    ejecución en Node (cada uno con el suyo, medianas de 21 instancias
    en un proceso).
  - Tabla literal (corrida 1 de 2; la 2ª da métricas idénticas salvo
    TIEMPO):
    `A24_IR_GO ventanaPasos=27 bloquesIR=5 tiempoCalientePuro=54.061µs
    tiempoGuardia=395.413µs tiempoFrioDescubrimiento=86.864905ms
    tiempoDescDinamico=15.934µs equivalenciaConInterprete=true`;
    `A24_WASM_EMITIDO bloquesRuta=5 bloquesCierre=14
    paginas=1044 intentosEmision=201 exitosEmision=201 tamModulo=10608
    tiempoEmisionMediana=21.282µs tiempoInstanciacionMedianaNode=885.028µs
    tiempoEjecucionMedianaNode=7.792µs errorEmision="ninguno"
    incompatiblesCierre=ninguno instanciacionNode=medida(medianaNode)
    ejecucionNode=medida(medianaNode)`;
    `A24_EQUIVALENCIA_WASM_IR registros=true cpsr=true pcDir=true
    thumb=true memoriaFueraMarco=true estado=1 id=-2
    equivalenciaWasm=true notaMarco=bytes[0,76)_excluidos_por_solape_ABI`.
    Cobertura intacta: ponderada 91,70 %, 1955/1992, 137 no soportadas.
  - Lectura honesta: la instanciación (~0,9 ms por ventana, memoria
    guest de 1044 páginas + compilación) domina sobre emisión (~21 µs)
    y ejecución Node de los 27 pasos (~8 µs); con instanciación, la ruta
    WASM por ventana no sostiene ventaja frente al caliente IR-Go
    (~54 µs) y sin ella la ejecución de 27 pasos no es extrapolable a
    los 10M. Ventana comparable declarada: 27 pasos hasta la frontera
    SVC (estado=1/id=-2), equivalencia WASM↔IR verificada fuera del
    marco solapado [0,76).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.112s` / `ok      nucleo/cpu 0.014s`.
  - Condiciones del crítico A24 (CONFIRMADO, APROBAR CON CONDICIONES):
    (1) El defecto `opI32Not=0x67` (i32.clz) también estaba vivo en el
    emisor legado `wasm.go` usado por el producto vía
    `CompilarA32/Thumb`: corregido en general con `negarWasm` (xor −1)
    en BIC/MVN y retirada la constante; el arreglo A24 en `emisor.go`
    queda así cualificado en DISENO §8. Test
    `TestCompilarLegadoBicMvnNode`: compila vía `CompilarA32`, ejecuta
    en Node y compara contra el intérprete (`bic r0,r1,#0x10`=0xE0,
    `mvn`=~r1; con clz daría 0x10), fijando además las secuencias
    emitidas y la ausencia del patrón `clz,and`. Limitación declarada:
    el subconjunto legado es r0..r7, así que `bic sp,sp,#7` no es
    compilable ahí (rechazo fijado por test); el patrón equivalente se
    ejecuta en registros bajos. Ojo: `wasm.go` cambia el binario del
    engine — re-verificación engine/web (CDP) queda para el orquestador,
    no ejecutada aquí por instrucción expresa. (2) `equivalenciaWasm`
    en el perfil ahora exige además `estado==1 && id==-2` en la fórmula
    (verificado en corrida corta: sigue `true` con 1/−2).
    Gate de las condiciones:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.211s` / `ok      nucleo/cpu 0.009s`.

- A25-AB-WASM-REAL (2026-12-11; commits `e113c11` renombre de salida A25,
  `c7f210d` DISENO §8; sin push, sin enchufar, sin afirmar velocidad ni
  extrapolar a los 10M): re-medición misma-ventana con el método
  segregado de A21/A24 ya integrado (incl. fix legado wasm.go y fórmula
  con estado/id). Sin cambio de comportamiento del instrumento (solo
  prefijos de salida `A23_/A24_` → `A25_`).
  - Tabla literal (corrida 1 de 2; conteos y equivalencia idénticos en
    ambas, solo varían los TIEMPO con la carga de la VM):
    `A25_IR_GO ventanaPasos=27 bloquesIR=5 tiempoCalientePuro=61.633µs
    tiempoGuardia=336.155µs tiempoFrioDescubrimiento=284.490496ms
    tiempoDescDinamico=8.583µs equivalenciaConInterprete=true`;
    `A25_WASM_EMITIDO bloquesRuta=5 bloquesCierre=14 paginas=1044
    intentosEmision=201 exitosEmision=201 tamModulo=10608
    tiempoEmisionMediana=27.13µs tiempoInstanciacionMedianaNode=3.728534ms
    tiempoEjecucionMedianaNode=10.395µs errorEmision="ninguno"
    incompatiblesCierre=ninguno instanciacionNode=medida(medianaNode)
    ejecucionNode=medida(medianaNode)`;
    `A25_EQUIVALENCIA_WASM_IR registros=true cpsr=true pcDir=true
    thumb=true memoriaFueraMarco=true estado=1 id=-2
    equivalenciaWasm=true notaMarco=bytes[0,76)_excluidos_por_solape_ABI`;
    `A25_DECLARACION ventanaComparable=27pasos declarada;
    prohibidoExtrapolarA10M; sinVentajaAfirmada`.
    Cobertura intacta: ponderada 91,70 %, 1955/1992, 137 no soportadas.
  - Lectura: equivalencia verificada a los 27 pasos en la puerta del
    SVC; la conexión IR-Go queda rechazada por la guarda BLX+SVC
    (fallback intérprete; su ejecución en la ventana paró en sin-bloque
    a los 27 pasos en 5 bloques, con equivalencia frente al intérprete);
    lo emitido es el cierre de 14 bloques (superconjunto de la ruta
    ejecutada de 5). Instanciación acotada (condición del crítico A25):
    instanciación = solo `WebAssembly.instantiate` (3,73/2,70 ms en las
    dos corridas, frente a emisión ~27-29 µs y ejecución Node ~10 µs en
    27 pasos); la copia de la imagen guest (1044 págs.) va entre
    cronómetros, fuera de ambos cronómetros, y no está medida —el coste
    total por ventana es ≥ instanciación + copia de imagen no medida—.
    No se atribuyen los 3,7 ms a levantar la memoria multipágina (cuya
    copia no está cronometrada): la instanciación medida domina el
    coste por ventana medido, no un defecto del enfoque ni base para
    extrapolar a los 10M.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.103s` / `ok      nucleo/cpu 0.087s`.
  - Condición editorial del crítico A25 (solo texto en DISENO §8 y este
    handoff, sin tocar código): reescritas la frontera (equivalencia a los
    27 pasos en la puerta del SVC; IR-Go rechazada por la guarda BLX+SVC;
    emitido = cierre de 14, superconjunto de la ruta de 5) y la cota de
    instanciación (solo `WebAssembly.instantiate`; copia de imagen fuera
    de ambos cronómetros y no medida). Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.208s` / `ok      nucleo/cpu 0.010s`.

- A26-SEGMENTO-MIXTO (2026-12-11; commits `579616f` perfil, `7de30bf`
  DISENO §8; sin push, sin enchufar, guarda A17 intacta, sin tocar
  `bloques.go`, sin afirmar velocidad ni extrapolar a los 10M):
  - Instrumento (solo `recompilador/perfil`): segmento IR-Go sobre el
    conjunto de la ruta de 5 bloques (sin destino SVC añadido; guarda
    BLX+SVC sobre ese conjunto cronometrada aparte) hasta sin-bloque en
    el paso 27 (PC 0x132D58); traspaso llevando una máquina intérprete
    fresca (setup excluido, como en A21) a los mismos 27 pasos y
    verificando estado idéntico; continuación en intérprete hasta la
    ventana declarada de 1M pasos y comparación con máquina pura a 1M
    (mismo patrón de eventos que la traza en los tres recorridos; la
    equivalencia aquí es por comparación final completa a 1M —el
    localizador por lockstep del instrumento pone dos máquinas intérprete
    y nunca se disparó porque la igualdad fue total, así que no se afirma
    diagnóstico de primer paso divergente sobre la ruta mixta—).
  - Tabla literal (corrida 1 de 2; conteos y equivalencias idénticos en
    ambas, solo varían los TIEMPO con la carga):
    `A26_IR_RUTA5 guardaRutaOk=true tiempoGuardiaRuta=3.184µs pasosIR=27
    bloquesIR=5 motivo=sin-bloque pc=0x132D58 thumb=false
    tiempoCalientePuro=25.579µs conjunto=ruta5sinSVC`;
    `A26_TRASPASO pasos=27 tiempoDrive=16.395µs estadoIdentico=true
    registros=true cpsr=true pc=true thumb=true memoriaCompleta=true`;
    `A26_CONTINUACION ventanaExtendida=1000000 pasosMixto=1000000
    tiempoInterpDespues=283.213911ms tiempoInterpPuroReferencia=127.296636ms
    pasosPuro=1000000`;
    `A26_EQUIVALENCIA_FINAL_MIXTA registros=true cpsr=true pc=true
    thumb=true memoriaCompleta=true equivalenciaMixta=true
    pasoDivergente=-1`.
    Cobertura intacta: ponderada 91,70 %, 1955/1992, 137 no soportadas.
  - Lectura: traspaso exacto en la frontera de la ruta y ventana mixta
    de 1M idéntica a la pura al final (sin paso divergente); los tiempos
    por tramo se publican separados y bajo carga varían (la traza de
    10M de esta sesión tardó 1,20 s frente a ~0,32 s sin carga), así que
    no se afirma ventaja de ningún tramo ni se extrapola a los 10M. La
    conexión de producto y su guarda quedan intactas: esto mide el
    segmento en el instrumento, no una nueva política de conexión.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 6.512s` / `ok      nucleo/cpu 0.085s`.

- A27-MIXTO-WASM (2026-12-11; commits `4a155be` perfil, `3edf9ce`
  DISENO §8; sin push, sin enchufar, sin afirmar velocidad ni extrapolar
  a los 10M): el primer tramo del segmento mixto pasa a ser el módulo
  WASM emitido (cierre de 14, multipágina, SVC frontera de estado)
  ejecutado en Node sobre el estado inicial de la ventana, reutilizando
  la medición de emisión/instanciación/ejecución de esta misma corrida
  (última instancia = marco transferido; instanciación = solo
  `WebAssembly.instantiate`, copia de imagen fuera de ambos cronómetros
  y no medida). En la puerta SVC (estado=1/id=-2, 27 pasos) el traspaso
  lleva una máquina intérprete fresca por ejecución real con el patrón
  de eventos de la traza (setup excluido, como en A26, sin trasplantar
  campos) y verifica el estado completo contra el marco WASM; continúa
  en intérprete hasta 1M declarados y se compara con la pura a 1M.
  Sin lockstep diagnóstico inventado: si divergiera se declararía no
  localizado (el tramo WASM no es paso a paso desde este instrumento).
  - Tabla literal (corrida 1 de 2; conteos y equivalencias idénticos,
    solo varían los TIEMPO con la carga):
    `A27_WASM_TRAMO tiempoEmisionMediana=20.861µs
    tiempoInstanciacionMedianaNode=1.796245ms
    tiempoEjecucionMedianaNode=10.885µs estado=1 id=-2`;
    `A27_TRASPASO pasos=27 tiempoDrive=19.158µs estadoIdentico=true
    registros=true cpsr=true pc=true thumb=true memoriaFueraMarco=true`;
    `A27_CONTINUACION ventanaExtendida=1000000 pasosMixtoWasm=1000000
    tiempoInterpDespues=187.297265ms`;
    `A27_EQUIVALENCIA_FINAL_MIXTA_WASM registros=true cpsr=true pc=true
    thumb=true memoriaCompleta=true equivalenciaMixtaWasm=true
    pasoDivergente=-1 localizacion=sinDivergencia`.
    Cobertura intacta: ponderada 91,70 %, 1955/1992, 137 no soportadas.
  - Lectura: traspaso WASM→intérprete exacto en la puerta del SVC y
    ventana mixta-WASM de 1M idéntica a la pura al final; la
    instanciación medida domina el coste por ventana medido en esta
    escala (como en A24/A25), sin extrapolar a los 10M ni afirmar
    ventaja. La guarda de conexión y el predicado quedan intactos.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.708s` / `ok      nucleo/cpu 0.013s`.
  - Condición del crítico A27 (arreglo de una línea en el perfil):
    `eqFinalMixtaWasm` componía solo campos finales + hechos, sin exigir
    `eqTraspasoWasm`; si el marco WASM divergiera en la frontera, la
    línea final podría declarar equivalencia igualmente. Corregido a
    `eqFinalMixtaWasm = eqTraspasoWasm && <resto de campos y hechos>`.
    Re-corrida de 10M tras el arreglo: conteos y equivalencias idénticos
    a A27 salvo TIEMPO (`equivalenciaMixtaWasm=true` ahora gateando
    también el traspaso, estado=1/id=-2). Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 4.388s` / `ok      nucleo/cpu 0.097s`.

- A28-MIXTO-10M (2026-12-11; commits `a7c8fee` perfil, `42c183c`
  DISENO §8; sin push, sin enchufar, guarda A17 y fórmula gateada de
  A27 intactas, sin afirmar velocidad ni extrapolar más allá de la
  traza de 10M): la continuación mixta-WASM de A27 se extiende hasta el
  total de la traza con checkpoints de equivalencia COMPLETA cada 1M
  pasos frente a la pura avanzada por los mismos millones (mismo
  patrón de eventos en ambos recorridos). Localización por millón
  contra la pura, sin afirmar lockstep paso a paso sobre el tramo WASM
  (el instrumento no lo ejecuta).
  - Tabla por checkpoint (corrida 1 de 2; los 10 checkpoints dan
    `equivalencia=true` con registros/cpsr/pc/thumb/memoriaCompleta=true
    en ambas corridas; solo varían los TIEMPO):
    paso=1000000 (mixto 188,38 ms / puro 126,76 ms);
    2000000 (87,39 / 87,82 ms); 3000000 (33,77 / 90,43 ms);
    4000000 (87,29 / 78,94 ms); 5000000 (25,24 / 83,57 ms);
    6000000 (94,04 / 89,43 ms); 7000000 (24,45 / 87,56 ms);
    8000000 (82,73 / 26,17 ms); 9000000 (81,94 / 85,48 ms);
    10000000 (26,83 / 88,96 ms).
    `A28_MIXTO_10M checkpoints=10 todosTrue=true
    primerCheckpointDivergente=-1`.
    Primer tramo (de A27, misma corrida): emisión mediana 20,861 µs,
    instanciación solo-instantiate 1,796245 ms, ejecución Node
    10,885 µs, drive de traspaso a los 27 pasos con estado idéntico.
    Cobertura intacta: ponderada 91,70 %, 1955/1992, 137 no soportadas.
  - Lectura: ruta mixta-WASM equivalente a la pura en los diez
    checkpoints hasta los 10M; los tiempos por millón alternan entre
    tramos con la carga concurrente (sin ventaja atribuible a ningún
    tramo) y la instanciación sigue dominando el coste por ventana del
    primer tramo, como en A24/A25. Nada enchufado al motor.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.175s` / `ok      nucleo/cpu 0.011s`.
  - Condición del crítico A28 (menor, solo reporte): el bucle A28 mutaba
    los contadores compartidos `hechosPuro`/`hechosMixtoWasm` antes de
    imprimir A26/A27, que reportaban 10M en vez de su ventana de 1M.
    Snapshot de ambos contadores antes del bucle A28, servido a las
    impresiones A26/A27 (sin cambio de medición ni del predicado).
    Re-corrida de 10M tras el arreglo, salida literal:
    `A26_CONTINUACION ventanaExtendida=1000000 pasosMixto=1000000 …
    pasosPuro=1000000`;
    `A27_CONTINUACION ventanaExtendida=1000000 pasosMixtoWasm=1000000 …`;
    `A28_MIXTO_10M checkpoints=10 todosTrue=true
    primerCheckpointDivergente=-1 …`.
    Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.988s` / `ok      nucleo/cpu 0.082s`.

- A29-CHECKPOINTS-FINOS (2026-12-11; commits `c646db1` perfil,
  `36ba570` DISENO §8; sin push, sin enchufar, predicado intacto,
  snapshots A26/A27 intactos): checkpoints refinados a 100k (100
  comparaciones de estado completo: registros exactos + SHA-256 de la
  memoria completa por fase secuencial —la mixta graba snapshot+hash
  sin otra máquina en marcha y la pura fina contrasta después; dos
  fases secuenciales sin entrelazar máquinas—).
  Una sola corrida fina de 10M entregada como evidencia (las de A28 a
  grano de 1M quedan como control ya documentado); coste del orden de
  decenas de segundos bajo carga (traza 10M + dos recorridos a 10M +
  200 hashes de 68 MiB).
  - Tabla literal (corrida fina 1; la 2ª da el mismo primer divergente):
    `A29_CHECKPOINT paso=100000 registros=false cpsr=false pc=false
    thumb=true memoriaCompleta=false equivalencia=false …`;
    `A29_FINOS checkpoints=100 comparaciones=100 todosTrue=false
    primerCheckpointDivergente=100000 pasoExactoDivergente=100000
    intervalo=(99999,100000] localizacion=biseccionReCorridasAcotadas
    sondasBiseccion=17 …` (esta tabla queda sustituida en detalle por
    la re-corrida de la condición, abajo).
    Es decir, 0/100 checkpoints equivalen en esta corrida: desde el
    primero ambas máquinas quedan atascadas en la frontera de evento
    de ese entorno (tramos siguientes de ~2 ms sin avanzar hechos).
    En la misma corrida la línea A27 a 1M también sale
    `equivalenciaMixtaWasm=false`.
  - Lectura honesta: la bisección por re-corridas acotadas (auxiliar
    entre dos máquinas intérprete drive-historia/directa, solo con el
    traspaso verificado) aísla el paso 100000 en ambas corridas finas,
    pero es un localizador auxiliar —no un lockstep paso a paso de la
    ruta mixta, que el instrumento no ejecuta—. (Lectura corregida por
    la condición del crítico A29, abajo: cota inferida no medida y
    lectura causal según el control puro-vs-puro.)
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.134s` / `ok      nucleo/cpu 0.011s`.
  - Condiciones del crítico A29 (APROBAR CON CONDICIONES): (1) La cota
    de la bisección era inferida, no medida: `hi=100000` nunca se probó
    en `probarEn` (solo los `mid`) y aun así se imprimía
    `pasoExactoDivergente=100000`. Rotulado como **cota inferida**
    `(prevGoodObservado, 100000]` no medida en salida, DISENO §8 y aquí
    (`pasoExactoDivergente=-1`, `cotaMedidaExacta=false`). (2) Cada línea
    `A29_CHECKPOINT` imprime ahora `hechosMixto`/`hechosPura` y la `eq`
    de cada checkpoint exige **ambos** == paso (antes solo hechosPura en
    un término). (3) Control puro-vs-puro con el mismo protocolo
    segmentado-secuencial sin segmento WASM, ejecutado en la re-corrida:
    **equivale en los 100 checkpoints**, así que la divergencia de la
    mixta segmentada se declara real de la ruta en este instrumento
    (no atribuible a sensibilidad genérica entre puras); la causa
    mecánica dentro del historial drive+segmentación queda «incierto».
    Re-corrida de 10M tras los arreglos, salida literal:
    `A26_CONTINUACION … pasosPuro=1000000`;
    `A27_CONTINUACION … pasosMixtoWasm=1000000`;
    `A29_CHECKPOINT paso=100000 registros=false cpsr=false pc=false
    thumb=true memoriaCompleta=false equivalencia=false
    hechosMixto=100000 hechosPura=100000 …`;
    `A29_FINOS checkpoints=100 comparaciones=100 todosTrue=false
    primerCheckpointDivergente=100000 pasoExactoDivergente=-1
    cotaSuperiorInferida=100000 intervalo=(99999,100000]
    cotaMedidaExacta=false localizacion=cotaInferidaPorBiseccion_noMedidaEnExtremo
    sondasBiseccion=17 …`;
    `A29_CONTROL_PURO_PURO checkpoints=100 comparaciones=100
    todosTrue=true primerCheckpointDivergente=-1 …`.
    Gate de las condiciones:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.995s` / `ok      nucleo/cpu 0.010s`.

- A30-LOCKSTEP-DIVERGENCIA (2026-12-11; commits `0914a74` perfil,
  `75b7595` DISENO §8; sin push, sin enchufar, predicado y snapshots
  A26/A27 intactos): lockstep REAL instrucción a instrucción sobre el
  intervalo acotado `(99999,100000]`, con el mismo patrón de eventos por
  paso (setup excluido de tiempos; drive-historia frente a directa, sin re-ejecución WASM en el lockstep), comparando estado completo
  (registros/CPSR/PC/thumb/memoria) tras cada paso ejecutado.
  - Tabla literal (misma corrida de 10M de la condición A29, con el
    lockstep añadido en esa ejecución):
    `A30_LOCKSTEP intervalo=(99999,100000] eqEnPrevGood=true
    pasoExacto=-1 pcMixtaAntes=0x1F488 pcPuraAntes=0x1F488
    palabraMixta=0x23012300 palabraPura=0x23012300
    thumbMixtaAntes=true thumbPuraAntes=true registros=true cpsr=true
    pc=true thumb=true memoria=true primerByteDiff=-1
    localizacion=lockstepNoReproduce_segmentadoSi_cotaConAmbosExtremosProbadosEnSusProtocolos`.
  - Lectura: el lockstep entrelazado (máquinas avanzando alternas paso
    a paso) **no reproduce** la divergencia del protocolo
    segmentado-secuencial: en 99999 ambas máquinas son idénticas y tras
    el paso 100000 siguen idénticas en todo. La equivalencia WASM queda transitiva vía el traspaso de A27 verificado en la misma corrida;
    acotado a la continuación post-traspaso: el lockstep entrelazado no
    reproduce la divergencia segmentada; el paso exacto segmentado
    sigue siendo cota inferida de ancho 1. Queda la cota probada en
    ambos extremos en sus protocolos —bueno en 99999 (sondas
    secuenciales de bisección y lockstep), divergente en 100000
    (checkpoint segmentado de la corrida principal)— sin afirmar paso
    exacto de la divergencia segmentada más allá de ese intervalo de
    ancho 1. El control puro-vs-puro segmentado-secuencial (100/100)
    descarta que sea sensibilidad genérica entre puras. causa mecánica fina: incierto (historial/época de la instancia mixta no aislados del entrelazado).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 5.686s` / `ok      nucleo/cpu 0.096s`.
  - Condición editorial del crítico A30 (solo texto en DISENO §8 y este
    handoff, sin tocar código): retirada la atribución causal anterior
    a globales compartidos entre instancias como mecanismo (el control
    puro-vs-puro secuencial no diverge, así que lo que distingue a la
    mixta es su época/historial, no aislado del entrelazado, y los
    globales citados están tras flags off por defecto); causa mecánica
    fina: incierto (historial/época de la instancia mixta no aislados
    del entrelazado). Lockstep acotado: drive-historia frente a directa,
    sin re-ejecución WASM en el lockstep; la equivalencia WASM queda
    transitiva vía el traspaso de A27 verificado en la misma corrida;
    «no divergencia arquitectónica» queda acotada a la continuación
    post-traspaso (el lockstep entrelazado no reproduce la divergencia
    segmentada; el paso exacto segmentado sigue siendo cota inferida
    de ancho 1). Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.097s` / `ok      nucleo/cpu 0.009s`.

- A31-TRAYECTOS-BLX-SVC (2026-12-11; commits `36c6d4c` perfil,
  `e42215b` DISENO §8; sin push, sin enchufar, guarda A17 intacta,
  predicado intacto, snapshots A26/A27 intactos): clasificación por
  orden de primera aparición sobre la traza determinista de 10M (global
  y por segmentos entre SVC; la clase (d) «SVC inalcanzable» no es
  medible sin ejecutar una ruta hipotética —por construcción el SVC es
  el terminador alcanzado de su segmento, d=0 declarado—). La medición
  Node devuelve SHA-256 de la memoria fuera del marco en vez de volcarla
  a un fichero temporal (disco al 100 % en esta sesión; ENOSPC al
  escribirla en la primera corrida, corregido así sin cambiar la
  equivalencia comparada).
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO):
    `A31_PRIMERA_APARICION pasoPrimeraSVC=27 pasoPrimerBLXreg=944
    claseGlobal=b conteoSVC=36 conteoBLXreg=3516 pasosSinOpEnMapa=818063`;
    `A31_SEGMENTOS segmentos=37 claseA=4 claseB=33 claseC=0 claseD=0
    pasosA=9999386 pasosB=614 pasosC=0 pasosD=0 …`;
    `A31_GUARDA_LECTURA pctPasosTrayectoA=99.99% sobreTotalDeTraza …`.
    Conteos de segmentos/clases según el mapa de bloques (818063 pasos sin op en mapa no clasificados: ni BLX-reg ni SVC); un SVC no mapeado partiría el tramo final y pasosA solo podría crecer ≤614.
    En la misma corrida, snapshots intactos:
    `A26_CONTINUACION … pasosPuro=1000000`;
    `A27_CONTINUACION … pasosMixtoWasm=1000000`.
  - Lectura para una futura guarda por trayecto (no implementada, sin
    afirmar velocidad): la guarda de conjunto completo actual, aplicada
    a la traza entera como una ventana con ambos presentes, rechazaría
    el 100 %; una por segmentos rechazaría solo la clase A —9999386
    pasos, el 99,99 % según el mapa de bloques (818063 pasos sin op en mapa no clasificados: ni BLX-reg ni SVC)—, casi todo el tramo final abierto sin SVC tras
    los SVC de arranque (614 pasos en B): segmentar por SVC apenas
    rescata ejecución en esta traza si todo segmento con BLX-reg previo
    se rechaza. Cómo tratar un tramo abierto con BLX-reg y sin SVC
    posterior es diseño de conexión futuro, no medido aquí.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.713s` / `ok      nucleo/cpu 0.011s`.
  - Condición editorial menor del crítico A31 (solo texto, sin tocar
    clasificación ni números): los conteos de segmentos/clases quedan
    cualificados en DISENO §8 y aquí como según el mapa de bloques
    (818063 pasos sin op en mapa no clasificados: ni BLX-reg ni SVC;
    la salida ya imprime `pasosSinOpEnMapa=818063` en
    `A31_PRIMERA_APARICION`, referenciado en el texto —un SVC no mapeado
    partiría el tramo final y pasosA solo podría crecer ≤614—).
    Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.087s` / `ok      nucleo/cpu 0.015s`.

- A32-SINOP-DECODIFICADOS (2026-12-11; commits `b6e56e0` perfil,
  `60713cd` DISENO §8; sin push, sin enchufar, guarda A17 intacta,
  predicado intacto): los 818063 pasos sin op en el mapa se clasifican
  por decodificación real del opcode en la palabra de la imagen inicial
  en ese PC (Thumb/ARM según el modo del paso, cacheada por PC) dentro
  de la misma clasificación de segmentos de A31.
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO):
    `A31_PRIMERA_APARICION pasoPrimeraSVC=27 pasoPrimerBLXreg=944
    claseGlobal=b conteoSVC=145353 conteoBLXreg=3516
    pasosSinOpEnMapa=818063`;
    `A31_SEGMENTOS segmentos=145354 claseA=2358 claseB=142995 claseC=1
    claseD=0 pasosA=250552 pasosB=9361802 pasosC=387646 pasosD=0
    decodificados=818063 decSVC=145317 decBLXreg=0
    residualFueraImagen=0 residualInvalida=0 sumaClases=10000000
    totalTraza=10000000 …`;
    `A31_GUARDA_LECTURA pctPasosTrayectoA=2.51% sobreTotalDeTraza …`.
    En la misma corrida, snapshots intactos:
    `A26_CONTINUACION … pasosPuro=1000000`;
    `A27_CONTINUACION … pasosMixtoWasm=1000000`.
  - Lectura: entre los sin-op había **145317 ejecuciones SVC** de stubs
    no descubiertos como bloques (y 0 BLX-reg), todos decodificados
    válidos (residual 0): los 818063 pasos sin op quedan decodificados sobre la imagen inicial (residual 0); los pasos mapeados se clasifican según el mapa (traducción IR del mismo decodificador) (suma de clases = 10M verificable en la salida). El tramo final se
    reparte en consecuencia: segmentos 37 → 145354, claseA
    9999386 → 250552 pasos (99,99 % → 2,51 %); una hipotética guarda
    por segmentos rechazaría solo ese 2,51 % sobre esta traza, sin-op decodificados + mapeados según mapa (clase A: BLX-reg previo a
    un SVC ejecutado en el mismo segmento) frente al 100 % de la de
    conjunto completo —sin implementarla ni afirmar velocidad—.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.133s` / `ok      nucleo/cpu 0.013s`.
  - Condición editorial del crítico A32 (solo texto en DISENO §8 y este
    handoff, sin tocar código ni números): sustituida la sobreafirmación
    «cerrada para la totalidad» por el alcance real ejecutado —los
    818063 pasos sin op quedan decodificados sobre la imagen inicial
    (residual 0); los pasos mapeados se clasifican según el mapa
    (traducción IR del mismo decodificador)— y acotada la lectura de
    guarda (2,51 %) a «sobre esta traza, sin-op decodificados +
    mapeados según mapa». Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.091s` / `ok      nucleo/cpu 0.011s`.

- A33-BLX-DESTINOS (2026-12-11; commits `5a4c6ac` perfil,
  `e13dc63` DISENO §8; sin push, sin enchufar, guarda A17 intacta,
  predicado intacto, snapshots A26/A27 intactos): en cada paso BLX-reg de la
  traza de 10M se registra el destino efectivo como valor del registro
  Rm leído antes del salto en la propia máquina de la traza (Rm=15:
  PC+8/PC+4 como `leerRegistro`; prefiltro por patrón confirmado por
  el decoder —sin segunda instancia: una pasada fresca diverge de la
  traza en la primera frontera de evento, declarado en DISENO—).
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO):
    `A33_BLX_DESTINOS total=3516 distintos=17
    top10=[thumb:0x60DC0:2208,thumb:0x3D034:1156,thumb:0x60D7C:70,
    thumb:0xF6C4:34,thumb:0x5FA1C:15,thumb:0x5FA10:14,thumb:0x63670:7,
    thumb:0xF6B8:2,thumb:0x60DD4:2,thumb:0x1F978:1] sumaTop10=3509
    desajustes=0 pasoTruncado=-1 …`;
    `A33_BLX_DESTINOS_CLASEA total=3516 distintos=17
    top10=[ídem] sumaTop10=3509 …`.
    El total coincide con el conteo por mapa de A31 (3516; decodificados
    entre los sin-op: 0, como en A32). En la misma corrida:
    `A26_CONTINUACION … pasosPuro=1000000`;
    `A27_CONTINUACION … pasosMixtoWasm=1000000`.
  - Lectura para un futuro diseño de guarda por trayecto (sin
    implementarlo ni afirmar velocidad): los BLX-reg de clase A van
    mayoritariamente a **dos destinos repetidos** (2208+1156=3364,
    95,7 %; 17 distintos en total, top-10 = 99,8 %), no dispersos —
    una guarda futura podría tratar esos destinos de forma específica
    mucho más barata que sincronizar todo BLX-reg, pero es diseño no
    medido aquí. El destino es observable en ejecución (valor de Rm),
    no inferido del mapa estático.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.188s` / `ok      nucleo/cpu 0.013s`.
  - Condiciones del crítico A33 (CONFIRMADO): (1) La máscara ARM del
    prefiltro en la traza era el patrón BX (`0x012FFF10`): ningún
    BLX-reg ARM (0x012FFF3n) podía registrarse jamás —en esta traza no
    hay ninguno ejecutado—. Corregida a `0x012FFF30` (BLX-reg ARM) y
    re-corrida la salida: **cifras idénticas** (`total=3516
    distintos=17`, mismo top10 y sumaTop10=3509, desajustes=0). (2)
    Alcances declarados: `desajustes` cubre solo el sentido
    mapa→prefiltro; el prefiltro Thumb (`&0xFF87==0x4780`) rechaza los
    bits 2-0 ≠ 0 que el decoder sí acepta como BLX, fuera de este
    registro —sin efecto aquí porque todo BLX-reg ejecutado fue
    detectado por el mapa (3516/3516 con destino)—. Conteo inverso
    prefiltro→mapa implementado y citado: `inversosPrefiltro=0` en la
    re-corrida. (3) Justificación de clase A completada en DISENO §8
    con la cláusula del tramo final abierto (un segmento abierto CON
    BLX sube a clase A al vaciar su buffer en el tramo final, como hace
    el código); la conclusión no cambia. Re-corrida de 10M tras los
    arreglos, salida literal:
    `A33_BLX_DESTINOS total=3516 distintos=17
    top10=[thumb:0x60DC0:2208,thumb:0x3D034:1156,thumb:0x60D7C:70,
    thumb:0xF6C4:34,thumb:0x5FA1C:15,thumb:0x5FA10:14,thumb:0x63670:7,
    thumb:0xF6B8:2,thumb:0x60DD4:2,thumb:0x1F978:1] sumaTop10=3509
    desajustes=0 inversosPrefiltro=0 pasoTruncado=-1 …`.
    Gate de las condiciones:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.185s` / `ok      nucleo/cpu 0.012s`.

- A34-BLX-DEST-NATURALEZA (2026-12-11; commits `96733b8` perfil,
  `d0959da` DISENO §8; sin push, sin enchufar, guarda A17 intacta,
  predicado intacto, snapshots A26/A27 intactos): los 17 destinos de
  A33 se caracterizan en la misma pasada de la traza —decode sobre la
  imagen inicial en el destino (decodificación sobre la imagen inicial, no garantía de la op ejecutada en runtime), bloque contenedor en el mapa y
  distancia = índice_SVC − (índice_BLX+1) sobre la traza, con la llegada al destino verificada en el paso siguiente al BLX (traza[paso+1]==destino en 3516/3516, A35), contada hasta el SVC clasificado
  (mínima/mediana/máxima)—. Sin segunda instancia (una pasada fresca
  diverge de la traza en la primera frontera de evento, como en A33).
  - Tabla literal (idéntica en las dos corridas de 10M; líneas
    `A34_DESTINO` por destino, extracto dominante):
    `thumb:0x60DC0 ejecuciones=2208 op=push(38) bloque=inicioCompilable
    distMin=10 distMediana=10 distMax=10 nConDistancia=2208`;
    `thumb:0x3D034 ejecuciones=1156 op=push(38) bloque=inicioCompilable
    distMin=92 distMediana=53556 distMax=107972 nConDistancia=1156`;
    `thumb:0x60D7C ejecuciones=70 op=push(38) inicioCompilable
    distMediana=13`;
    `thumb:0x63670 ejecuciones=7 op=push(38) bloque=sinBloqueEnMapa
    distMediana=61`;
    `thumb:0x60DD4 ejecuciones=2 op=svc(24) inicioCompilable
    distMediana=18`.
    Los 17 destinos decodifican sobre la imagen (ninguno fuera de
    imagen ni inválido; sinPosterior=0 en todos). Tres destinos `ldr`: dos con ~108000 y uno a 10 pasos. En la misma corrida:
    `A26_CONTINUACION … pasosPuro=1000000`;
    `A27_CONTINUACION … pasosMixtoWasm=1000000`.
  - Lectura condicional (sin implementar guarda por destino ni afirmar
    velocidad): los dos dominantes son de naturaleza opuesta —
    `0x60DC0` es un stub corto (SVC siempre a exactamente 10 pasos;
    tratarlo sería barato en pasos de ventana, ~11 por ejecución) y
    `0x3D034` es código mapeado de recorrido largo (mediana 53556
    pasos hasta el SVC) que concentra la mayor parte de los pasos
    clase A; eximir solo al stub dejaría la ruta larga de `0x3D034`
    rechazada/sincronizada en la práctica. Es lectura, no diseño cerrado.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.099s` / `ok      nucleo/cpu 0.012s`.
  - Condición editorial del crítico A34 (solo texto en DISENO §8, este
    handoff y los comentarios A34 del perfil; sin cambiar números ni
    clasificación): corregida la frase «una excepción ldr» por el dato
    exacto —tres destinos `ldr`: dos con ~108000 y uno a 10 pasos— y
    precisada la definición de distancia como
    índice_SVC − (índice_BLX+1) sobre la traza, con la llegada al
    destino ASUMIDA en el paso siguiente al BLX (no se verifica
    traza[paso+1]==destino) —definición histórica de A34, sustituida por la verificación de llegada de A35—, contada hasta el SVC clasificado; la op
    del destino es decodificación sobre la imagen inicial, no garantía
    de la op ejecutada en runtime (compatible con la anomalía del
    destino `svc` 0x60DD4 a distancia 18/24). Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.170s` / `ok      nucleo/cpu 0.014s`.

- A35-BLX-LLEGADA (2026-12-11; commits `dec5152` perfil,
  `1a736a3` DISENO §8; sin push, sin enchufar, guarda A17 intacta,
  predicado intacto, snapshots A26/A27 intactos): verificación de la
  llegada en la propia traza de 10M —para cada BLX-reg registrado en
  A33 se compara `traza[paso+1]` (Dir+Thumb) con el destino
  {Dir,Thumb} registrado, global y por destino—.
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO):
    `A35_LLEGADA verificadas=3516 desajustes=0 primerDesajustePaso=-1 …`;
    por destino (extracto): `thumb:0x60DC0 verificadas=2208
    desajustes=0`, `thumb:0x3D034 verificadas=1156 desajustes=0`,
    `thumb:0x60DD4 verificadas=2 desajustes=0 ejecuciones=2`.
    En la misma corrida, snapshots intactos:
    `A26_CONTINUACION … pasosPuro=1000000`;
    `A27_CONTINUACION … pasosMixtoWasm=1000000`.
  - Lectura: **3516/3516 llegan** —la definición de distancia de A34
    queda reforzada (llegada verificada traza[paso+1], ya no asumida;
    actualizado en DISENO §8, la definición de A34 en este handoff y el
    comentario del código)—. Caso `0x60DD4` decidido con la traza: el
    paso siguiente a esos BLX **sí es el propio PC 0x60DD4** (2/2
    verificadas) y allí no se ejecuta un SVC clasificado en ese paso
    (la distancia al siguiente SVC clasificado es 18/24): la op `svc`
    decodificada sobre la imagen inicial en ese PC no es la op
    clasificada ejecutada en runtime (compatible con código escrito en
    runtime en ese destino, sin afirmar más allá de traza+imagen).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.171s` / `ok      nucleo/cpu 0.013s`.
  - Condición editorial del crítico A35 (solo texto en este handoff, sin
    tocar la definición vigente ni ningún número): la definición
    «ASUMIDA» de la sub-viñeta de la condición A34 queda etiquetada como
    definición histórica de A34, sustituida por la verificación de
    llegada de A35. Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.273s` / `ok      nucleo/cpu 0.014s`.

- A36-EQUIV-TRAYECTO (2026-12-11; commits `98feab5` perfil,
  `e2ae000` DISENO §8; sin push, sin enchufar, guarda A17 intacta,
  predicado intacto, snapshots A26/A27 intactos): equivalencia cortando
  por trayecto en vez de por millones — la continuación mixta-WASM se
  corta en las fronteras entre SVC clasificados (mapa A31 +
  decodificados A32) y en cada frontera se compara el estado completo
  (registros exactos + CPSR/PC/thumb + SHA-256 de la memoria completa)
  contra la ruta pura en el mismo paso, en fases secuenciales
  declaradas (la mixta graba snapshot+hash sin otra máquina en marcha
  y la pura contrasta después; sin entrelazar dos máquinas paso a
  paso). Subconjunto declarado por coste: primeras 200 fronteras +
  cada 5000ª (229 de las 145353 clasificadas; conteos literales sobre
  lo ejecutado, nunca extrapolados a «todas»).
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO):
    `A36_TRAYECTO seleccionadas=229 criterio=primeras200MasCada5000
    comparadas=229 identicas=229 primerDivergente=-1 …`;
    `A36_CONTROL_PURO_PURO seleccionadas=229 comparadas=229
    identicas=229 primerDivergente=-1 …`.
    En la misma corrida, snapshots intactos:
    `A26_CONTINUACION … pasosPuro=1000000`;
    `A27_CONTINUACION … pasosMixtoWasm=1000000`.
  - Lectura: en las 229 fronteras comparadas los estados reconviergen
    (mixta = pura en todo, igual que el control puro-vs-puro con el
    mismo corte), aunque a mitad de segmento el checkpoint de 100k
    divergiera en A29; las 145124 fronteras no comparadas no se dan por
    verificadas y ninguna guarda por trayecto se implementa aquí.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.156s` / `ok      nucleo/cpu 0.012s`.
  - Condiciones C1/C2 del crítico A36: (C1) la equivalencia por frontera
    de la ruta mixta ahora exige además `eqTraspasoWasm` (con el
    traspaso falso ninguna frontera mixta cuenta como idéntica) y la
    línea `A36_TRAYECTO` lo imprime. (C2) El paso 100000 **no** está
    entre las 229 seleccionadas (`paso100000EnSeleccion=no`, impreso en
    la salida junto a `primerPasoSel`/`ultimoPasoSel`): la
    reconvergencia declarada es sobre las fronteras muestreadas, no
    sobre ese paso concreto. Re-corrida de 10M tras los arreglos, salida
    literal:
    `A36_TRAYECTO seleccionadas=229 criterio=primeras200MasCada5000
    comparadas=229 identicas=229 primerDivergente=-1
    eqTraspasoWasm=true paso100000EnSeleccion=no primerPasoSel=28
    ultimoPasoSel=9060093 …`;
    `A36_CONTROL_PURO_PURO seleccionadas=229 comparadas=229
    identicas=229 primerDivergente=-1 …`.
    Gate de las condiciones:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.134s` / `ok      nucleo/cpu 0.010s`.

- A37-TIEMPOS-TRAYECTO (2026-12-11; commits `517ffc5` perfil,
  `96ee940` DISENO §8; sin push, sin enchufar, guarda A17 intacta,
  predicado intacto, snapshots A26/A27 intactos): con el mismo
  protocolo secuencial de A36 (mixta graba sin otra máquina en marcha;
  pura contrasta después; mismo subconjunto de 229 fronteras) se
  cronometra solo `correrHastaMaquina` por tramo —el cronómetro lee el
  reloj entre segmentos y no toca la máquina medida; snapshots, hashes
  y comparaciones quedan fuera de los tiempos—. La equivalencia sigue
  intacta en la misma corrida (`identicas=229` con `eqTraspasoWasm=true`
  gateando, snapshots de 1M sin tocar).
  - Tabla literal de tiempos (totales hasta el último paso seleccionado
    9060093, mismo conteo de pasos en ambas rutas):
    corrida 1: mixta **897,98 ms**, pura **1018,06 ms**;
    control A **752,89 ms**, control B **1247,81 ms**.
    corrida 2: mixta **698,44 ms**, pura **1050,96 ms**;
    control A **943,83 ms**, control B **973,82 ms**.
    (Líneas `A36_TRAYECTO … tiempoMixtaFronteras=… tiempoPuraFronteras=…`
    y `A36_CONTROL_PURO_PURO … tiempoControlA=… tiempoControlB=…` de
    cada corrida, en los ficheros de salida del perfil.)
  - Lectura D5 honesta: la diferencia mixta−pura (−120,08 ms y
    −352,52 ms) no sostiene ventaja: en la corrida 2 la dispersión
    control A−B es solo 29,99 ms y la inter-corrida de la pura 32,90 ms,
    así que con esos comparadores |mixta−pura| de la corrida 2 no es
    menor (en la corrida 1 sí lo era frente a 495 ms de control y
    200 ms inter-corrida de la mixta). **Sin ventaja medida** apoyado en
    lo que sí sostiene: n=2 corridas, orden de ejecución fijo
    (mixta→pura→controles, nunca contrabalanceado) y trabajo
    cronometrado idéntico en ambas rutas hasta el mismo paso 9060093;
    la dispersión entre corridas y montajes domina cualquier
    diferencia. Los controles A/B comparten subconjunto, corte y
    protocolo pero con orden fijo, así que su dispersión acota la
    variabilidad total del montaje (ruido + fase/orden), no aísla ruido
    puro del instrumento. Sin extrapolar a otras trazas. Estos tiempos son solo la
    continuación en intérprete por tramos; emisión/instanciación/
    ejecución del tramo WASM inicial van aparte (líneas A25/A27:
    instanciación solo-instantiate ~1–4 ms, ejecución Node ~10 µs) y
    dominan el coste por ventana del primer tramo, como en A24/A25.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.386s` / `ok      nucleo/cpu 0.010s`.
  - Condición editorial menor del crítico A37 (solo texto en DISENO §8 y
    este handoff, sin re-correr ni cambiar cifras): corregido el
    enmarcado selectivo de la justificación D5 —ahora cita también la
    dispersión control A−B de 29,99 ms y la inter-corrida de la pura de
    32,90 ms de la corrida 2 (con esos comparadores, |mixta−pura| de la
    corrida 2 no es menor)— y apoya «sin ventaja medida» en n=2
    corridas, orden de ejecución fijo (mixta→pura→controles, nunca
    contrabalanceado), trabajo cronometrado idéntico en ambas rutas
    hasta el mismo paso 9060093 y en que la dispersión entre corridas y
    montajes domina cualquier diferencia; los controles A/B acotan la
    variabilidad total del montaje (ruido + fase/orden), no aíslan ruido
    puro del instrumento. Rango de instanciación ajustado a ~1–4 ms.
    Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.072s` / `ok      nucleo/cpu 0.011s`.

- A38-COSTE-EMISION-VENTANA (2026-12-11; commits `f49bcf2` perfil,
  `ed4a7aa` DISENO §8; sin push, sin enchufar, guarda A17 intacta,
  predicado intacto, snapshots A26/A27 intactos): sobre las mismas 229
  fronteras seleccionadas de A36 se mide por ventana (tramo entre
  frontera anterior y la siguiente; la primera desde el inicio) los
  bloques compilables nuevos que la ruta mixta necesita por primera vez
  (caché de bloques ejecutados; reutilizados = ya en caché) y se
  cronometran emisión (módulo acumulativo caché∪nuevos∪cierre de
  sucesores, multipágina) e instanciación en Node por separado (reloj
  solo entre fases; sin nuevos no hay emisión ni instanciación). La
  equivalencia de A36 sigue intacta en la misma corrida (229/229 con
  `eqTraspasoWasm=true` gateando; los módulos por ventana no se
  ejecutan para la ruta medida).
  - Tabla literal (idéntica en conteos en las dos corridas de 10M salvo
    TIEMPO):
    `A38_VENTANAS ventanas=229 bloquesNuevosTotales=1321
    ventanasCon0Nuevos=58 ventanasErrorEmision=134
    tiempoEmisionTotal=12.616307ms tiempoInstanciacionTotal=76.158858ms
    medianaEmisionVentana=34.632µs medianaInstanciacionVentana=1.450535ms …`
    (corrida 2: emisión 13,01 ms, instanciación 64,66 ms, medianas
    33,07 µs / 1,389 ms; mismos conteos 1321 / 58 / 134).
    En la misma corrida, snapshots intactos:
    `A26_CONTINUACION … pasosPuro=1000000`;
    `A27_CONTINUACION … pasosMixtoWasm=1000000`.
  - Lectura D5 acotada (sin afirmar ventaja de ninguna ruta): en este
    modelo acumulativo, emisión+instanciación suman 88,8 / 77,7 ms
    frente a 296,5 / 303,5 ms de ejecución por tramos de la mixta en la
    misma corrida (**26–30 % en las dos corridas del autor; 21–30 %
    sumando las dos re-corridas del crítico (20,9 % y 26,0 %)** —orden de
    un cuarto—): es el coste fijo por ventana medido en
    esta traza, que se suma a la continuación medida en A37 —cuya
    lectura «sin ventaja medida» se hereda tal cual (diferencias menores
    que la dispersión entre corridas/montajes no se venden como
    ventaja)—. Las 134 ventanas con error de emisión son el modelo
    acumulativo rompiéndose al incorporar su primer bloque no emisible
    del cierre (a partir de ahí toda emisión acumulativa falla en
    validación e instanciación solo se midió en las previas con éxito),
    declarado en la salida, no ocultado.
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.046s` / `ok      nucleo/cpu 0.014s`.
  - Condiciones del crítico A38 (etiquetado, sin cambiar la medición):
    (1) Poblaciones de las medianas declaradas en DISENO §8 y aquí: la
    mediana de emisión es sobre las 171 intentadas (dominada por los 134
    fallos rápidos de validación) y la de instanciación solo sobre las
    37 exitosas tempranas (sesgo de selección: son las primeras, antes
    de que el modelo acumulativo se rompa); la salida renombra los
    campos a `medianaEmisionVentanaIntentada` /
    `medianaInstanciacionVentanaExitosas` e imprime `intentadas=171
    exitosas=37`. (2) Rango reformulado a «26–30 % en las dos corridas
    del autor; 21–30 % sumando las dos re-corridas del crítico (20,9 %
    y 26,0 %)» (arriba y en DISENO), sin mezclar denominadores de A37.
    (3) Contadores separados: `errorEmision=134` y
    `errorInstanciacion=0` (suman las 134 de error; antes el de
    instanciación se contabilizaba como errEmision). Re-corrida de 10M
    tras el renombre, línea literal:
    `A38_VENTANAS ventanas=229 bloquesNuevosTotales=1321
    ventanasCon0Nuevos=58 intentadas=171 exitosas=37 errorEmision=134
    errorInstanciacion=0 tiempoEmisionTotal=12.57726ms
    tiempoInstanciacionTotal=64.427817ms
    medianaEmisionVentanaIntentada=32.449µs
    medianaInstanciacionVentanaExitosas=1.303566ms …`.
    Gate de las condiciones:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.054s` / `ok      nucleo/cpu 0.012s`.

- A39-PRIMER-NOEMISIBLE (2026-12-11; commits `6746309` perfil,
  `e6c1cc1` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): identificación del
  primer bloque no emisible del modelo acumulativo de A38 y censo total
  por oráculo del propio emisor sobre el universo del mapa
  post-extensión (sin cambiar la medición: el censo corre tras las fases
  de ruta, sin tocar máquinas).
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO):
    `A39_PRIMER_ERROR pasoLimite=449 bloqueCulpable=thumb:0x6889C
    entradaPor=cierreSucesores ofensorPc=428200 opOfensor=extender
    regla=operacionFueraDelSubconjunto
    errorEmisor="emisor: operación extender (OpCPU 50) fuera del
    subconjunto en thumb:0x6889C"`;
    `A39_CENSO compilables=1957 emisibles=1854 noEmisibles=103
    fueraDePredicado=37 pasosEnNoEmisibles=1663693
    blxEnNoEmisibles=3516 svcEnNoEmisibles=0
    grupos=[45x blx-reg; 24x desplazamiento por registro;
    15x extender; 7x mul; 5x registro fuera del banco;
    4x tabla(42); 2x tabla(43); 1x mla] …`.
    En la misma corrida, snapshots intactos:
    `A26_CONTINUACION … pasosPuro=1000000`;
    `A27_CONTINUACION … pasosMixtoWasm=1000000`;
    equivalencia A36 intacta: `identicas=229` con
    `eqTraspasoWasm=true` gateando.
  - Lectura acotada: el primer fallo entra **por el cierre de
    sucesores** (no es un bloque necesario de esa ventana ni estaba en
    la caché previa), con una instrucción `extender` en su propio PC —
    regla «operación fuera del subconjunto» de `validarEmision`, citada
    del error literal del emisor, no de una impresión—. El bloqueo no
    es una única clase de opcode: 103 bloques compilables no emisibles
    dispersos en 8 grupos de causa (dominan el propio blx-reg, 45, y el
    desplazamiento por registro, 24), que concentran 1663693 pasos
    ejecutados (16,6 %) incluidos los 3516 BLX-reg (cada uno vive en un bloque que el emisor rechaza) y ningún SVC. Nada
    se afirma sobre que «arreglando X» la ruta acumulativa sea viable
    (eso exige medición posterior y decisión D5, fuera de esta tarea).
    El instrumento sí separa «compilable» (predicado, intacto) de
    «emisible» (oráculo singleton del emisor: solo el fallo por sucesor
    ausente cuenta como emisible en conjunto cerrado). Alcance (condición
    del crítico A39): los 1854 pasan validarEmision en singleton; serían
    emisibles en conjunto cerrado solo si su cierre evita los 103 no
    emisibles (no medido: el censo no computa cierres).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.086s` / `ok      nucleo/cpu 0.012s`.
  - Condición editorial del crítico A39 (solo texto en DISENO §8 y este
    handoff, sin re-correr el perfil ni cambiar números): los 1854 del
    censo pasan validarEmision en singleton; serían emisibles en
    conjunto cerrado solo si su cierre evita los 103 no emisibles (no
    medido: el censo no computa cierres) —eliminada la afirmación
    anterior en vigente—. Suavizada también la atribución por bloque:
    cada BLX-reg ejecutado vive en un bloque que el emisor rechaza (un
    bloque con una violación anterior agruparía en otra causa y no está
    probado por bloque que el BLX sea su motivo de rechazo). Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.146s` / `ok      nucleo/cpu 0.009s`.

- A40-CIERRES-LIMPIOS (2026-12-11; commits `793f528` perfil,
  `eb43909` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): cierre transitivo de
  sucesores de cada uno de los 1854 bloques singleton-emisibles de A39,
  con la noción de A38 declarada en la salida (BFS que **incluye el
  propio bloque**, expandiendo `Sucesores` solo a miembros del mapa).
  Sin cambiar la medición de ruta: el cómputo corre tras las fases, sin
  tocar máquinas.
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO):
    `A40_CIERRES singletonEmisibles=1854 limpios=1079 contaminados=775
    suma=1854 pasosLimpios=1092330 pasosContaminados=6414123
    pasosSingletonEmisibles=7506453 limpiosSinFueraDePredicado=1024
    pasosLimpiosSinFueraDePredicado=1090486
    cierresConFueraDePredicado=220 cierresConReencuentro=1215
    cierresConSucesorFueraDelMapa=0 sucesoresFueraDelMapaDistintos=0 …`.
    En la misma corrida: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38 intactos
    (1321/58/171/37/errorEmision=134/errorInstanciacion=0) y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Terminación y fuera del mapa (criterio declarado): el BFS con
    visitados sobre el mapa finito termina siempre —ningún cierre no
    termina bajo este cómputo—; los ciclos se absorben en visitados y
    «reencuentro» (1215 cierres con alguna arista a un nodo ya visitado)
    no afirma detección de ciclos/SCC. Sin sucesores fuera del mapa en
    estos cierres (0 cierres, 0 claves distintas).
  - Lectura acotada (sin afirmar viabilidad de la ruta): 1079/1854
    bloques (58,2 %) limpios frente a los 103, pero solo 1092330 pasos
    (10,9 % de los 10M; 14,6 % de los pasos en singleton-emisibles)
    frente a 6414123 contaminados (64,1 %; 85,5 %). En conjunto cerrado
    bajo el modelo de A38 y este criterio —sin los 103 y sin ningún
    bloque fuera del predicado en el cierre— quedan 1024 bloques
    (55,2 % de los 1854; 1090486 pasos, 10,9 %): fracción del mapa como
    mucho en ese entorno, no viabilidad (sin emisión intentada de esos
    conjuntos; convertir seguridad en ventaja exige medición posterior
    y decisión D5, fuera de esta tarea).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.036s` / `ok      nucleo/cpu 0.014s`.

- A41-CONTAMINADOS-TOP (2026-12-11; commits `3d1f7b7` perfil,
  `319a08a` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): ranking por pasos
  ejecutados de los 775 contaminados de A40 y, en paralelo, de los 103
  no-emisibles de A39 (desempate por clave). La causa de cada
  contaminado se atribuye desde el propio BFS de A40: ningún
  contaminado es a su vez uno de los 103 (son singleton-emisibles por
  construcción), y su «cierre pisa…» lista exactamente los grupos del
  oráculo de los nodos no-emisibles alcanzados en su cierre.
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO;
    grupos abreviados solo en este resumen, la salida trae el texto
    literal del emisor):
    `A41_TOP_CONTAMINADOS n=775 sumaTop10=5592756 resto=821367
    totalPasosContaminados=6414123 top=[thumb:0x64228:1179648
    cierrePisa[mul+mla]; thumb:0x62A18:1082595 cierrePisa[desplazamiento
    por registro]; thumb:0x62174:960960 cierrePisa[registro fuera del
    banco]; thumb:0x641EC:596905 cierrePisa[mul+mla];
    thumb:0x6423C:393219 cierrePisa[mul+mla];
    thumb:0x64202:374106 cierrePisa[mul+mla];
    thumb:0x641FA:358143 cierrePisa[mul+mla];
    thumb:0x6278C:216532 cierrePisa[desplazamiento];
    thumb:0x627B4:216532 cierrePisa[desplazamiento];
    thumb:0x627D0:214116 cierrePisa[desplazamiento]] …`;
    `A41_TOP_NOEMISIBLES n=103 sumaTop10=1631195 resto=32498
    totalPasosNoEmisibles=1663693 top=[thumb:0x627BA:877352
    desplazamiento; thumb:0x62792:540290 desplazamiento;
    thumb:0x60B4C:45930 desplazamiento; thumb:0x60B1E:41337 extender;
    thumb:0x60BB6:36744 extender; thumb:0x5FA94:26088 blx-reg;
    thumb:0x60B8A:22965 desplazamiento; thumb:0x62884:18030
    desplazamiento; thumb:0x12FA6:11560 blx-reg;
    thumb:0x6283E:10899 desplazamiento] …`.
    En la misma corrida: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38/A39/A40 intactos
    (1321/58/171/37/134+0; 103 en 8 grupos; 1079+775=1854 con
    1092330/6414123 pasos) y snapshots `pasosPuro=1000000` /
    `pasosMixtoWasm=1000000`.
  - Lectura acotada (sin afirmar viabilidad): concentración, no
    dispersión, en esta traza — el top-10 contaminado es el 87,2 % de
    sus pasos (top-3: 50,3 %) y el top-10 no-emisible el 98,0 % de los
    suyos (top-2, ambos desplazamiento por registro: 85,2 %) —;
    enunciada solo como concentración medida (nada de que «arreglando
    X» la ruta acumulativa sea viable: medición posterior y decisión
    D5, fuera de esta tarea).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.099s` / `ok      nucleo/cpu 0.009s`.

- A42-SENSIBILIDAD-FAMILIAS (2026-12-11; commits `b4db8c9` perfil,
  `7460bdc` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): por cada grupo de A39,
  exclusión de solo ese grupo del conjunto de los 103 sobre los mismos
  cierres de A40. Corrección de premisa con evidencia: ningún bloque se
  libera con dos familias en exclusión simple (liberarse por G exige
  grupos alcanzados={G}), así que las filas son disjuntas **sin doble
  conteo** y la unión no es 775 sino 523 (252 multigrupo no los libera
  ninguna exclusión simple).
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO;
    orden por pasos liberados):
    `A42_FAMILIAS filas=[desplazamiento por registro|liberados=53|
    pasos=1796419; registro fuera del banco|liberados=36|pasos=988006;
    blx-reg|liberados=352|pasos=40281; tabla(43)|liberados=34|
    pasos=23324; mla|liberados=3|pasos=1287; extender|liberados=35|
    pasos=793; tabla(42)|liberados=9|pasos=380;
    mul|liberados=1|pasos=4] …` (la salida trae el texto literal del
    emisor por grupo);
    `A42_UNION liberadosPorAlgunaFamilia=523 pasosLiberados=2850494
    multigrupoNoLiberadosPorNinguna=252 pasosMultigrupo=3563629
    totalContaminados=775`;
    `A42_COMBINADO excluyeGrupos=3 liberados=80 pasosLiberados=5017759
    restantes=695 pasosRestantes=1396364`.
    En la misma corrida: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38/A40/A41 intactos y
    snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): por
    pasos, una exclusión simple concentraría el desbloqueo medido en
    desplazamiento por registro (1796419 = 28,0 % de los contaminados;
    por bloques manda blx-reg, 352, con solo 40281 pasos); el combinado
    elegido por A41 (desplazamiento + el clúster mul+mla, tres
    grupos-texto a la vez) liberaría 5017759 pasos (78,2 %) dejando 695
    contaminados con 1396364 pasos. Nada de que implementar una familia
    haga viable la ruta acumulativa (medición posterior y decisión D5,
    fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 4.521s` / `ok      nucleo/cpu 0.010s`.

- A43-CULPABLES-TOP (2026-12-11; commits `40be9e2` perfil,
  `a30c188` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): para el top-3
  contaminado de A41, conjunto de no-emisibles alcanzado por el BFS de
  A40 desde ESE bloque (PC, grupo de A39 y pasos propios). Solo
  conjunto alcanzado: el instrumento no reconstruye ni infiere cadenas
  de sucesores entre el bloque y cada culpable, y así se declara en la
  salida.
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO;
    grupos abreviados solo en este resumen, la salida trae el texto
    literal del emisor):
    `A43_CULPABLES bloque=thumb:0x64228 pasosBloque=1179648
    nCulpables=2 sumaPasosCulpables=1805 culpables=[
    thumb:0x63ECC:1792 mla; thumb:0x63EA0:13 mul]`;
    `… bloque=thumb:0x62A18 pasosBloque=1082595 nCulpables=10
    sumaPasosCulpables=1464268 culpables=[thumb:0x627BA:877352
    desplazamiento; thumb:0x62792:540290 desplazamiento;
    thumb:0x62884:18030 desplazamiento; thumb:0x6283E:10899
    desplazamiento; thumb:0x629F0:8418 desplazamiento;
    thumb:0x62814:6570 desplazamiento; thumb:0x627E6:2520
    desplazamiento; thumb:0x62A7E:126 desplazamiento;
    thumb:0x629D8:54 desplazamiento; thumb:0x62864:9 desplazamiento]`;
    `… bloque=thumb:0x62174 pasosBloque=960960 nCulpables=1
    sumaPasosCulpables=28 culpables=[thumb:0x623F2:28 registro fuera
    del banco]`.
    Pesos: 1805 = 0,15 % de los pasos de `0x64228` y 0,11 % de los
    1663693 de los 103; 1464268 = 135 % de los de `0x62A18` y 88,0 % de
    los 1663693; 28 = 0,0029 % de los de `0x62174`. Aclaración de ese
    135 % (condición H-135): el numerador son los pasos propios de los
    bloques culpables en la traza y el denominador los pasos propios
    del bloque `0x62A18` —conjuntos disjuntos de bloques—; un culpable
    puede ejecutarse por otras vías mucho más que el bloque que lo
    alcanza estáticamente en su cierre, luego >100 % es posible sin
    doble conteo; la cifra sin doble conteo para comparar totales es
    el 88,0 % sobre 1663693.
    En la misma corrida: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42 intactos y
    snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): muy
    pocos PC concretos (2, 10 y 1) concentran la contaminación de los
    más calientes, con dos perfiles opuestos —culpables casi no
    ejecutados (`0x64228`, `0x62174`) frente a culpables que son el
    trabajo dominante (`0x62A18`)—; nada de que «arreglando X» la ruta
    acumulativa sea viable (medición posterior y decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 4.398s` / `ok      nucleo/cpu 0.089s`.
  - Condición editorial H-135 del crítico A43 (solo texto en DISENO §8
    y este handoff, sin cambiar código ni números): junto al 135 % de
    `0x62A18` se aclara que el numerador son los pasos propios de los
    bloques culpables y el denominador los pasos propios de `0x62A18`
    —conjuntos disjuntos de bloques; un culpable puede ejecutarse por
    otras vías mucho más que el bloque que lo alcanza estáticamente en
    su cierre, luego >100 % es posible sin doble conteo; la cifra sin
    doble conteo para comparar totales es el 88,0 % sobre 1663693—.
    Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 4.388s` / `ok      nucleo/cpu 0.083s`.

- A44-CULPABLES-FANIN (2026-12-11; commits `f517ad8` perfil,
  `e0a92ba` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): fan-in de los dos
  culpables concretos elegidos por criterio declarado —los dos
  no-emisibles con más pasos propios (top-2 de A41): `thumb:0x627BA`
  (877352) y `thumb:0x62792` (540290), ambos desplazamiento por
  registro— sobre los 775 contaminados de A40 (BFS recomputado por
  bloque), y sensibilidad excluyéndolos del conjunto de los 103.
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO):
    `A44_FANIN alcanzaA=41 pasosAlcanzanA=1796219 alcanzaB=41
    pasosAlcanzanB=1796219 alcanzaAmbos=41 pasosAlcanzanAmbos=1796219
    totalContaminados=775 totalPasosContaminados=6414123`;
    `A44_SENSIBILIDAD soloA=0 pasosSoloA=0 soloB=0 pasosSoloB=0
    ambos=0 pasosAmbos=0 restantesAmbos=775 pasosRestantesAmbos=6414123`.
    En la misma corrida: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42 intactos y
    snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad):
    los mismos 41 bloques (5,3 % de los contaminados) alcanzan a ambos
    culpables y concentran 1796219 pasos (28,0 % de los contaminados),
    pero excluir uno solo, el otro o los dos a la vez libera **0**
    bloques: cada bloque que los alcanza alcanza también a otros
    culpables del clúster (ninguno se libera en ambas filas simples,
    como en A42). Nada de que «arreglando X» la ruta acumulativa sea
    viable (medición posterior y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 4.985s` / `ok      nucleo/cpu 0.012s`.

- A45-SENSIBILIDAD-CONJUNTOS (2026-12-11; commits `4fa37d1` perfil,
  `e18e737` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): sensibilidad por
  conjuntos concretos de A43 sobre los 775 contaminados, método A42 por
  bloque (liberado iff todos los no-emisibles de su cierre pertenecen al
  conjunto excluido; sin resta de filas).
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO):
    `A45_CONJUNTO origen=thumb:0x62A18 excluye=10 liberados=53
    pasosLiberados=1796419 restantes=722 pasosRestantes=4617704
    relevantes=54 culpablesFueraDistintos=2 gruposFuera=[
    desplazamiento por registro + tabla(43)]`;
    `… origen=thumb:0x64228 excluye=2 liberados=26
    pasosLiberados=3221336 restantes=749 pasosRestantes=3192787
    relevantes=28 culpablesFueraDistintos=3 gruposFuera=[
    extender + mul]`;
    `… origen=thumb:0x62174 excluye=1 liberados=12
    pasosLiberados=987802 restantes=763 pasosRestantes=5426321
    relevantes=14 culpablesFueraDistintos=3 gruposFuera=[
    registro fuera del banco]` (la salida trae los textos literales).
    En la misma corrida: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44 intactos y
    snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): ningún
    conjunto libera 0 (los relevantes no liberados son 1, 2 y 2, y
    alcanzan además los culpables fuera contados arriba); por pasos
    concentra el desbloqueo medido el par mul+mla de `0x64228`
    (3221336 = 50,2 % de los contaminados con 26 bloques), seguido del
    conjunto de 10 de `0x62A18` (1796419 = 28,0 %, 53 bloques) y del
    único de `0x62174` (987802 = 15,4 %, 12 bloques). Nada de que
    «arreglando X» la ruta acumulativa sea viable (medición posterior
    y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 10.023s` / `ok      nucleo/cpu 0.014s`.

- A46-SENSIBILIDAD-UNIONTOPS (2026-12-11; commits `f424488` perfil,
  `7a2e9b0` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): unión de los tres
  conjuntos concretos de A45 (13 bloques: los 10 de `0x62A18` +
  `{0x63ECC, 0x63EA0}` + `{0x623F2}`), recalculada por subconjunto
  sobre los mismos cierres (no suma de filas).
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO):
    `A46_UNION excluyeUnion=13 liberados=91 pasosLiberados=6005557
    restantes=684 pasosRestantes=408566
    sumaFilasSeparadasBloques=91 sumaFilasSeparadasPasos=6005557
    liberadosPorAlgunoSeparado=91 pasosPorAlgunoSeparado=6005557
    liberadosPorMasDeUnoSeparado=0 pasosPorMasDeUno=0
    soloPorUnionCruzados=0 pasosSoloPorUnion=0`.
    En la misma corrida: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45 intactos
    y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): el
    recálculo conjunto (91 bloques, 6005557 pasos = 93,6 % de los
    contaminados) coincide exactamente con la suma de filas separadas
    de A45 — solape medido cero: ningún bloque liberado por más de un
    conjunto ni liberado solo por la unión cruzando conjuntos, luego
    los tres conjuntos desbloquean poblaciones disjuntas en esta traza;
    quedan 684 bloques con 408566 pasos (6,4 %). Nada de que
    «arreglando esos 13» la ruta acumulativa sea viable (medición
    posterior y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 12.694s` / `ok      nucleo/cpu 0.188s`.

- A47-RESTANTES-UNION (2026-12-11; commits `e24177a` perfil,
  `3503ef6` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): caracterización de los
  684 restantes de A46 por grupos residuales alcanzados (un restante que
  pisa dos grupos cuenta en ambas filas, también en pasos: la suma de
  filas no es 684; multigrupo residual declarado) y top de restantes.
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO;
    grupos abreviados solo en este resumen, la salida trae el texto
    literal):
    `A47_GRUPOS_RESTANTES restantes=684 multigrupoResidual=229
    filas=[extender|bloques=179|pasos=335380;
    desplazamiento|bloques=54|pasos=332612;
    blx-reg|bloques=483|pasos=50502; tabla(43)|bloques=79|pasos=24224;
    tabla(42)|bloques=26|pasos=8833; mul|bloques=99|pasos=1869;
    registro|bloques=28|pasos=226]`;
    `A47_TOP_RESTANTES sumaTop10=295788 resto=112778
    totalPasosRestantes=408566 top=[thumb:0x60B68:115797
    desplazamiento+extender; thumb:0x60A56:36744
    desplazamiento+extender; thumb:0x60BDE:31815
    desplazamiento+extender; thumb:0x60B9A:27414
    desplazamiento+extender; thumb:0x60B14:22725
    desplazamiento+extender; thumb:0x60BA6:22725
    desplazamiento+extender; thumb:0x60A74:10344
    desplazamiento+extender; thumb:0x60A50:10248
    desplazamiento+extender; thumb:0x12FBC:9248 blx-reg;
    thumb:0x60BCA:8728 desplazamiento+extender]`.
    En la misma corrida: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): la
    cola restante está dominada por pasos por el binomio
    desplazamiento+extender en muy pocos bloques (top-10 = 72,4 % de
    los 408566; `0x60B68` solo = 28,3 %), mientras por bloques es una
    cola larga blx-reg (483 bloques, 50502 pasos en su fila). Nada de
    que «arreglando X» la ruta acumulativa sea viable (medición
    posterior y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 11.994s` / `ok      nucleo/cpu 0.092s`.

- A48-CULPABLES-RESIDUALTOP (2026-12-12; commits `6901f30` perfil,
  `8bbd9af` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): culpables residuales
  concretos del bloque más caliente de la cola de A47, derivados del BFS
  real de A40/A47 recomputado para ese bloque (solo conjunto alcanzado,
  sin cadena de sucesores inferida, declarado en la salida).
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO;
    grupos abreviados solo en este resumen, la salida trae el texto
    literal del emisor):
    `A48_CULPABLES_RESTANTE bloque=thumb:0x60B68 pasosBloque=115797
    nAlcanzados=8 alcanzadosEnUnionExcluida=0 nResidues=8
    sumaPasosResidues=150451 culpables=[thumb:0x60B4C:45930
    desplazamiento; thumb:0x60B1E:41337 extender;
    thumb:0x60BB6:36744 extender; thumb:0x60B8A:22965 desplazamiento;
    thumb:0x60C00:1946 desplazamiento; thumb:0x60C44:1529
    desplazamiento; thumb:0x60C9C:0 extender; thumb:0x60CAC:0
    desplazamiento]`.
    Pesos recalculados: 150451 = 129,9 % de los 115797 del bloque
    (conjuntos disjuntos de bloques; >100 % sin doble conteo —un
    culpable puede ejecutarse por otras vías mucho más que el bloque
    que lo alcanza en su cierre—; sentido H-135 también en DISENO);
    36,8 % de los 408566 de la cola y 9,0 % de los 1663693 de los 103.
    Los tres primeros culpables suman 124011 (82,4 % de 150451).
    En la misma corrida: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/A47
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): solo
    8 PC concretos —ninguno entre los 13 excluidos en A46— concentran
    la contaminación residual del bloque más caliente de la cola, con
    tres dominantes. Nada de que «arreglando X» la ruta acumulativa sea
    viable (medición posterior y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.084s` / `ok      nucleo/cpu 0.009s`.
  - Condición editorial del crítico A48 (solo prosa derivada en DISENO
    §8 y este handoff; código, suma total 150451 y demás números
    intactos, sin re-correr el perfil): los tres primeros culpables
    suman **124011 (82,4 % de 150451)**, no las cifras erróneas
    anteriores —verificado con
    `python3 -c "print(45930+41337+36744, (45930+41337+36744)/150451*100)"`
    → `124011 82.42617197625806`—. Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.118s` / `ok      nucleo/cpu 0.012s`.

- A49-SENSIBILIDAD-RESIDUAL8 (2026-12-12; commits `a3977d5` perfil,
  `6bf1989` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): excluyendo los 13 de
  A46 más los 8 residuales de A48 (21 en total, disjuntos) y recalculando
  por subconjunto sobre los mismos cierres (no resta de filas).
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO):
    `A49_UNION21 excluye=21 liberadosEntreRestantes=32
    pasosLiberadosEntreRestantes=255980 restantesTras21=652
    pasosRestantesTras21=152586 liberadosTotales=123
    pasosTotales=6261537 solapeCon13=91 pasosSolape=6005557`.
    En la misma corrida: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/A47/
    A48 intactos y snapshots `pasosPuro=1000000` /
    `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): el
    incremental de los 8 sobre la cola de A46 es 32 bloques y 255980
    pasos (62,7 % de los 408566; totales 123 bloques/6261537 pasos =
    97,6 % de los contaminados), y el solape con los 13 es completo por
    monotonía (los 91 ya liberados, 6005557 pasos, no son desbloqueo
    nuevo). Nada de que «arreglando X» la ruta acumulativa sea viable
    (medición posterior y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.030s` / `ok      nucleo/cpu 0.014s`.

- A50-RESTOS21 (2026-12-12; commits `77dc733` perfil,
  `5a65fb7` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): caracterización de los
  652 restantes tras la unión 21 de A49 por familia residual alcanzada
  (doble conteo declarado: un restante que pisa dos grupos cuenta en
  ambas filas, también en pasos; multigrupo residual declarado) y top.
  - Tabla literal (idéntica en las dos corridas de 10M salvo TIEMPO;
    grupos abreviados solo en este resumen, la salida trae el texto
    literal):
    `A50_GRUPOS_RESTANTES restantes=652 multigrupoResidual=176
    filas=[desplazamiento|bloques=22|pasos=76632;
    blx-reg|bloques=483|pasos=50502; tabla(43)|bloques=79|pasos=24224;
    tabla(42)|bloques=26|pasos=8833; extender|bloques=126|pasos=2918;
    mul|bloques=99|pasos=1869; registro|bloques=28|pasos=226]`;
    `A50_TOP_RESTANTES sumaTop10=98018 resto=54568
    totalPasosRestantes=152586 top=[thumb:0x60A56:36744 desplazamiento;
    thumb:0x60A74:10344 desplazamiento; thumb:0x60A50:10248
    desplazamiento; thumb:0x12FBC:9248 blx-reg; thumb:0x61EAA:6824
    tabla(43); thumb:0x60A2C:6240 desplazamiento; thumb:0x60A70:5124
    desplazamiento; thumb:0x61E7E:5112 tabla(43); thumb:0x5FAB0:4348
    blx-reg; thumb:0x61058:3786 tabla(43)]`.
    En la misma corrida: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/A47/
    A48/A49 intactos y snapshots `pasosPuro=1000000` /
    `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): tras
    los 21, la cola queda dominada por pasos por un desplazamiento
    residual de pocos bloques (fila 76632; top-10 = 64,2 % de los
    152586, con `0x60A56` = 24,1 %) y por bloques por la cola larga
    blx-reg (483, 50502); extender se desploma en su fila (335380 en
    A47 → 2918) al quedar sus culpables calientes entre los 8 excluidos.
    Nada de que «arreglando X» la ruta acumulativa sea viable (medición
    posterior y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.995s` / `ok      nucleo/cpu 0.010s`.

- A51-SENSIBILIDAD-COLA (2026-12-12; commits `c6a1775` perfil,
  `573eeee` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): sensibilidad del
  conjunto residual exacto de desplazamiento por registro tras los 21
  (9 bloques: 24 del censo de A39 menos 15 ya excluidos en la unión 21),
  recalculada por subconjunto sobre los 652 restantes de A50 (conjunto
  excluido total 30; sin restar filas de A50).
  - Tabla literal (idéntica en las dos corridas sanas de 10M salvo
    TIEMPO):
    `A51_SENSIBILIDAD excluyeTotal=30 desplazamientoResidual=9
    liberadosEntreRestantes=21 pasosLiberados=76482 restantes=631
    pasosRestantes=76104 tocanDesplazamientoResidual=22
    liberadosDeLosQueTocan=21
    noLiberadosQueTocanYPisanOtraFamilia=1 pasosNoLiberadosQueTocan=150
    filaPasosDesplazamientoA50=76632`.
    En la misma corrida (ambas re-corridas tras un primer par abortado
    por ENOSPC transitorio en el tramo WASM, ajeno al cambio):
    equivalencia A36 intacta (`identicas=229` con `eqTraspasoWasm=true`
    gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50 intactos
    y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): el
    desbloqueo medido de esa familia residual es 76482 pasos (50,1 %
    de la cola de 152586) en 21 bloques, y el solape con otras familias
    residuales es mínimo (1 bloque de 150 pasos no liberado: de ahí que
    el recálculo 76482 difiera de la fila A50 76632 en exactamente 150);
    quedan 631 bloques con 76104 pasos. Nada de que «arreglando X» la
    ruta acumulativa sea viable (medición posterior y decisión D5,
    fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.293s` / `ok      nucleo/cpu 0.013s`.

- A52-SENSIBILIDAD-BLXREG (2026-12-12; commits `2d09cc4` perfil,
  `c3b913d` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): sensibilidad del
  conjunto residual exacto blx-reg tras los 30 (45 bloques del censo de
  A39, ninguno entre los 30; derivado del censo sin hardcode),
  recalculada por subconjunto sobre los 631 restantes de A51 (excluidos
  totales 75; sin restar filas de A50).
  - Tabla literal (idéntica en las dos corridas sanas de 10M salvo
    TIEMPO; solo cuentan pares con `eqTraspasoWasm=true`, verificado en
    ambas):
    `A52_SENSIBILIDAD excluyeTotal=75 blxRegResidual=45
    liberadosEntreRestantes=352 pasosLiberados=40281 restantes=279
    pasosRestantes=35823 tocanBlxRegResidual=483
    liberadosDeLosQueTocan=352
    noLiberadosQueTocanYPisanOtraFamilia=131
    pasosNoLiberadosQueTocan=10221 filaPasosBlxRegA50=50502
    bloqueSolapeA51=thumb:0x61B36 pasosBloqueSolapeA51=150
    liberadoEnA52=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51 intactos y snapshots `pasosPuro=1000000` /
    `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): por
    bloques esta familia libera la mayoría de la cola (352 de 631),
    pero por pasos es la mitad (40281 = 52,9 % de 76104), con solape
    amplio (131 bloques/10221 pasos además pisan otra familia; la
    descomposición 40281+10221=50502 reproduce la fila de A50); el
    bloque-solape de A51 (`0x61B36`, 150 pasos) sigue sin liberarse.
    Nada de que «arreglando X» la ruta acumulativa sea viable (medición
    posterior y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.056s` / `ok      nucleo/cpu 0.010s`.

- A53-RESTOS75 (2026-12-12; commits `3f4703b` perfil,
  `9300689` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): caracterización de los
  279 restantes tras los 75 de A52 por familia residual alcanzada (doble
  conteo declarado como en A47/A50; cada restante clasificado por todos
  los grupos residuales que pisa) y top de restantes.
  - Tabla literal (idéntica en las dos corridas sanas de 10M salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; grupos abreviados solo en este resumen, la salida trae el
    texto literal):
    `A53_GRUPOS_RESTANTES restantes=279 multigrupoResidual=79
    filas=[tabla(43)|bloques=79|pasos=24224;
    tabla(42)|bloques=26|pasos=8833; extender|bloques=126|pasos=2918;
    mul|bloques=99|pasos=1869; registro|bloques=28|pasos=226]`;
    `A53_TOP_RESTANTES sumaTop10=28254 resto=7569
    totalPasosRestantes=35823 top=[thumb:0x61EAA:6824 tabla(43);
    thumb:0x61E7E:5112 tabla(43); thumb:0x61058:3786 tabla(43);
    thumb:0x6118A:3600 tabla(43); thumb:0x68E80:2292 tabla(42);
    thumb:0x68E68:2127 tabla(42); thumb:0x61C2A:1706 tabla(43);
    thumb:0x68E5E:1617 tabla(42); thumb:0x68E7E:695 tabla(42);
    thumb:0x61E60:495 tabla(43)]`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52 intactos y snapshots `pasosPuro=1000000` /
    `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): tras
    los 75 quedan cinco filas residuales (desplazamiento, blx-reg y mla
    ya no aparecen: todos sus bloques están entre los 75) y la cola está
    dominada por pasos por la familia tabla en muy pocos bloques
    (top-10 = 78,9 % de los 35823, entero tabla; `0x61EAA` = 19,1 %),
    mientras por bloques es extender/mul de poco paso. Nada de que
    «arreglando X» la ruta acumulativa sea viable (medición posterior
    y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.955s` / `ok      nucleo/cpu 0.010s`.

- A54-SENSIBILIDAD-TABLA (2026-12-12; commits `5fffd50` perfil,
  `8b502b8` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): sensibilidad del
  conjunto residual exacto de ambas tablas tras los 75 (6 bloques: 2 de
  tabla(43) + 4 de tabla(42) del censo de A39, ninguno entre los 75;
  derivado del censo sin hardcode), recalculada por subconjunto sobre
  los 279 restantes de A53 (excluidos totales 81; sin restar filas).
  - Tabla literal (idéntica en las dos corridas sanas de 10M salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas):
    `A54_SENSIBILIDAD excluyeTotal=81 tablaResidual=6
    liberadosEntreRestantes=61 pasosLiberados=32307 restantes=218
    pasosRestantes=3516 tocanTablaResidual=104
    liberadosDeLosQueTocan=61
    noLiberadosQueTocanYPisanOtraFamilia=43
    pasosNoLiberadosQueTocan=588`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): el
    desbloqueo medido de esas dos familias residuales es 32307 pasos
    (90,2 % de la cola de 35823) en 61 bloques, con solape en 43 bloques
    de 588 pasos que además pisan otra familia residual; quedan 218
    bloques con 3516 pasos. Nada de que «arreglando X» la ruta
    acumulativa sea viable (medición posterior y decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.887s` / `ok      nucleo/cpu 0.010s`.

- A55-RESTOS81 (2026-12-12; commits `3e86339` perfil,
  `b563ff0` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): caracterización de los
  218 restantes tras los 81 de A54 por familia residual alcanzada (doble
  conteo declarado como en A47/A50/A53; cada restante clasificado por
  todos los grupos que pisa, sin casos especiales por familia) y top.
  - Tabla literal (idéntica en las dos corridas sanas de 10M salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; grupos abreviados solo en este resumen, la salida trae el
    texto literal):
    `A55_GRUPOS_RESTANTES restantes=218 multigrupoResidual=35
    filas=[extender|bloques=126|pasos=2918;
    mul|bloques=99|pasos=1869; registro|bloques=28|pasos=226]`;
    `A55_TOP_RESTANTES sumaTop10=1542 resto=1974
    totalPasosRestantes=3516 top=[thumb:0x60406:375 extender+mul;
    thumb:0x60490:240 extender+mul; thumb:0x603AC:165 extender+mul;
    thumb:0x60456:150 extender+mul; thumb:0x6A0DA:122 extender;
    thumb:0x60380:120 extender+mul; thumb:0x62120:98 registro;
    thumb:0x644C6:98 extender; thumb:0x6035C:90 extender+mul;
    thumb:0x644B0:84 extender]`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): tras
    los 81 quedan solo tres familias residuales y la cola es pequeña y
    dispersa —ningún bloque domina (el mayor, `0x60406` = 10,7 % de los
    3516; top-10 = 43,9 %) y el solapamiento residual es el binomio
    extender+mul en el top (seis de diez)—. Nada de que «arreglando X»
    la ruta acumulativa sea viable (medición posterior y decisión D5,
    fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.917s` / `ok      nucleo/cpu 0.009s`.

- A56-SENSIBILIDAD-EXTMUL (2026-12-12; commits `3376a41` perfil,
  `53f7ac2` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): sensibilidad conjunta
  del conjunto residual exacto extender+mul tras los 81 (18 bloques del
  censo menos los ya excluidos entre los 81; derivado sin hardcode),
  recalculada por subconjunto sobre los 218 restantes de A55 (excluidos
  totales 99; sin restar filas).
  - Tabla literal (idéntica en las dos corridas sanas de 10M salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas):
    `A56_SENSIBILIDAD excluyeTotal=99 extMulResidual=18
    liberadosEntreRestantes=190 pasosLiberados=3290 restantes=28
    pasosRestantes=226 tocanExtMulResidual=190
    liberadosDeLosQueTocan=190
    noLiberadosQueTocanYPisanOtraFamilia=0 pasosNoLiberadosQueTocan=0`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): el
    desbloqueo medido de extender+mul residuales es 3290 pasos (93,6 %
    de la cola de 3516) en 190 bloques, con solape cero con la tercera
    familia (ningún bloque que toca extender/mul pisa además registro en
    esta cola); quedan 28 bloques con 226 pasos, exactamente los de la
    fila registro de A55. Nada de que «arreglando X» la ruta acumulativa
    sea viable (medición posterior y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.986s` / `ok      nucleo/cpu 0.012s`.

- A57-SENSIBILIDAD-REGISTRO (2026-12-12; commits `404cb29` perfil,
  `5d8fa6b` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): sensibilidad del
  conjunto residual exacto registro fuera del banco tras los 99 (4
  bloques del censo menos el ya excluido entre los 99; derivado sin
  hardcode), recalculada por subconjunto sobre los 28 restantes de A56
  (excluidos totales 103 = censo completo; sin restar filas).
  - Tabla literal (idéntica en las dos corridas sanas de 10M salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas):
    `A57_SENSIBILIDAD excluyeTotal=103 registroResidual=4
    liberadosEntreRestantes=28 pasosLiberados=226 restantes=0
    pasosRestantes=0 noLiberados=0 pasosNoLiberados=0 gruposFuera=[]
    liberadosTotales775=775 pasosTotales775=6414123`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): los
    28 restantes se liberan todos (226 pasos, 100 % de esa cola) y no
    queda ningún restante inexplicable por las familias censadas
    (noLiberados=0); el total acumulado computado sobre los 775 es
    775/6414123 —con el conjunto completo de 103 es por construcción:
    todo cierre contaminado solo alcanza no-emisibles del censo—. La
    cadena medida cierra la cola (registro aporta el último 226 pasos =
    0,0035 % de los contaminados). Nada de que «arreglando X» la ruta
    acumulativa sea viable (medición posterior y decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.968s` / `ok      nucleo/cpu 0.010s`.

- A58-ACUMULADO-CADENA (2026-12-12; commits `73c885a` perfil,
  `98b5161` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): consolidación y
  verificación de la cadena de sensibilidades en una sola corrida sana
  (cada etapa contra su conjunto, por subconjunto sobre los 775; mismos
  conjuntos derivados en A46/A49/A51/A52/A54/A56/A57, sin listas nuevas).
  - Tabla literal (idéntica en las dos corridas sanas de 10M salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas):
    `A58_CADENA etapas=[13:91/6005557:+91/6005557;
    21:123/6261537:+32/255980; 30:144/6338019:+21/76482;
    75:496/6378300:+352/40281; 81:557/6410607:+61/32307;
    99:747/6413897:+190/3290; 103:775/6414123:+28/226]
    conjuntosMonotonos=true acumuladosMonotonos=true cierre775=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad): la
    cadena queda verificada de una vez —conjuntos monótonos por
    construcción y por comprobación explícita, acumulados monótonos,
    incrementos como diferencias de los acumulados computados aquí (la
    suma cierra en 775/6414123) y cada intermedio coincide con el medido
    en su etapa histórica—; el cierre 775/6414123 es por construcción al
    excluir el censo completo de 103, no evidencia de viabilidad, y el
    grueso de los pasos ya viene desbloqueado en los 13 iniciales (93,6 %
    de los contaminados). Nada de que «arreglando X» la ruta acumulativa
    sea viable (medición posterior y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.992s` / `ok      nucleo/cpu 0.012s`.

- A59-CENSO-POR-BLOQUE (2026-12-12; commits `d3f2c83` perfil,
  `1672bd2` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): inventario por bloque
  de los 103 no-emisibles (PC/clave, grupo de la taxonomía vigente del
  censo sin renombrar, pasos propios `pasosPorBloque40`), ordenado por
  pasos propios descendente (desempate Dir ascendente, Thumb false<true).
  El volcado completo (103 líneas `A59_BLOQUE`) va en la salida del
  perfil de esta corrida sana; aquí se resume por cabeza y cola.
  - Tabla literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; diff
    entre las listas de ambas corridas vacío):
    `A59_CENSO n=103 sumaPasosPropios=1663693
    pasosNoEmisiblesA39=1663693 sumaCoincide=true
    conteosPorGrupoCoinciden=true duplicados=0 grupos=[
    desplazamiento=24; blx-reg=45; extender=15; mla=1; mul=7;
    tabla(42)=4; tabla(43)=2; registro=5]`
    (textos literales de grupo en la salida). Cabeza:
    `thumb:0x627BA:877352 desplazamiento;
    thumb:0x62792:540290 desplazamiento; thumb:0x60B4C:45930
    desplazamiento; thumb:0x60B1E:41337 extender;
    thumb:0x60BB6:36744 extender; thumb:0x5FA94:26088 blx-reg;
    thumb:0x60B8A:22965 desplazamiento; thumb:0x62884:18030
    desplazamiento; thumb:0x12FA6:11560 blx-reg;
    thumb:0x6283E:10899 desplazamiento …`.
    Cola: **34 bloques con 0 pasos propios** (los últimos 12 en orden:
    `0x62702 registro, 0x627E8 desplazamiento, 0x62874 desplazamiento,
    0x688CC/0x688DC/0x6896E/0x68998/0x689AC/0x68F14/0x69EE8 blx-reg,
    0x6A0B2/0x6A0BA extender`, todos `:0:`).
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad):
    inventario de medición reconciliado —suma por grupos = total
    declarado, un grupo por bloque por construcción, duplicados 0— en el
    que dos bloques de desplazamiento concentran el 85,2 % de los pasos
    propios y 34 bloques no se ejecutan nunca en esta traza. Nada de
    viabilidad al «arreglar» bloque alguno (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.232s` / `ok      nucleo/cpu 0.012s`.

- A60-DESGLOSE-PASOS-GRUPO (2026-12-12; commits `82a6d03` perfil,
  `149ffb1` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): desglose de pasos
  propios por grupo agregando el mismo inventario emitido en A59
  (mismas claves, taxonomía y magnitud `pasosPorBloque40`; sin
  hardcodear PCs/pasos).
  - Tabla literal por grupo (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; las 103 líneas A59 idénticas entre corridas, diff vacío):
    `A60_DESGLOSE grupos=[desplazamiento|bloques=24|pasos=1541496;
    extender|bloques=15|pasos=79147; blx-reg|bloques=45|pasos=39118;
    tabla(43)|bloques=2|pasos=1887; mla|bloques=1|pasos=1792;
    mul|bloques=7|pasos=149; registro|bloques=5|pasos=56;
    tabla(42)|bloques=4|pasos=48] sumaGrupos=1663693
    sumaInventario=1663693 coincide=true`
    (textos literales de grupo en la salida).
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59 intactos y
    snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita que fijó el crítico de A59: la reconciliación fuerte es la
    agregación sobre las líneas emitidas (conteos por grupo + suma
    total); `duplicados=0`/`sumaCoincide` internos no se citan como
    guardas independientes. El desglose por grupo de pasos es la
    evidencia nueva de esta tarea; A59 no lo contenía. Por pasos propios
    domina desplazamiento (92,7 % del total) pese a ser solo 24 de 103
    bloques. Nada de viabilidad al «arreglar» familia alguna (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.214s` / `ok      nucleo/cpu 0.010s`.

- A61-CONCENTRACION-103 (2026-12-12; commits `8075fc7` perfil,
  `06107fb` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): cobertura acumulada
  top-n sobre el mismo inventario ordenado de A59 (mismo orden/desempate
  y magnitud), denominador computado en esta pasada desde el inventario.
  - Tabla literal top-n (idéntica en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y el desglose A60 idénticos entre corridas):
    `A61_CURVA puntos=[1:877352/52.74%; 2:1417642/85.21%;
    3:1463572/87.97%; 5:1541653/92.66%; 10:1631195/98.05%;
    20:1660369/99.80%; 50:1663547/99.99%; 103:1663693/100.00%]
    denominador=1663693 cierre103=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60 intactos y
    snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59/A60: la reconciliación fuerte es la agregación
    sobre las líneas emitidas del inventario; los flags internos
    (duplicados/sumaCoincide) no son guardas independientes. El punto
    n=103 cierra en el total declarado (1663693, 103 bloques) y n=2
    coincide con la cabeza de A59 (1417642, 85,2 %); la curva es
    extremadamente concentrada (2 bloques = 85,2 % de los pasos propios;
    10 = 98,1 %). Nada de viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.955s` / `ok      nucleo/cpu 0.010s`.

- A62-CONCENTRACION-GRUPO (2026-12-12; commits `8e25ce1` perfil,
  `fbf2e0f` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): concentración
  intra-grupo (top-1 y top-2 acumulado sobre el total del grupo computado
  en esta pasada) desde el mismo inventario ordenado de A59. Disco: se
  liberó con `go clean -cache` al arrancar (quedaban 37 MiB libres); el
  par sano de corridas no registró ENOSPC.
  - Tabla literal intra-grupo (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; las 103 líneas A59, el desglose A60 y la curva A61 idénticos):
    desplazamiento (24, total 1541496): top1 `0x627BA` 877352/56,92 %,
    top2Acum 1417642/91,97 %;
    extender (15, 79147): top1 `0x60B1E` 41337/52,23 %, top2 78081/98,65 %;
    blx-reg (45, 39118): top1 `0x5FA94` 26088/66,69 %, top2 37648/96,24 %;
    tabla(43) (2, 1887): top1 `0x61062` 1867/98,94 %, top2 1887/100 %;
    mla (1, 1792): único `0x63ECC` top1=top2 al 100 % (declarado, sin
    segundo inventado);
    mul (7, 149): top1 `0x5FA1C` 75/50,34 %, top2 102/68,46 %;
    registro (5, 56): top1 `0x62142` 28/50,00 %, top2 56/100 %;
    tabla(42) (4, 48): top1 `0x61714` 27/56,25 %, top2 41/85,42 %.
    Totales por grupo reconciliados contra A60 en la misma corrida
    (`totalesCoincidenA60=true`; suma global 1663693, conteos
    24/15/45/2/1/7/5/4) y la cabeza desplazamiento coincide con A59/A61
    (`0x627BA`+`0x62792` = 1417642 sobre 1541496 intra-grupo).
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61 intactos y
    snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A61: la reconciliación fuerte es la agregación
    sobre las líneas emitidas del inventario; los flags internos no son
    guardas independientes. Dentro de cada grupo los pasos propios
    también están muy concentrados (top-2 ≥ 91 % en los tres grupos
    grandes). Nada de viabilidad al «arreglar» familia alguna (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.916s` / `ok      nucleo/cpu 0.010s`.

- A63-COLA-GRUPO (2026-12-12; commits `f8dfaf2` perfil,
  `4c9543e` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): cola tras el top-2 por
  grupo sobre el mismo inventario ordenado de A59 (cola = total − top2,
  pasos y % intra-grupo; bloques en cola = max(0, n−2)). Disco al ~100 %:
  dos intentos abortaron por ENOSPC literal en el tramo WASM
  (`write …/imagen.bin: no space left on device`, `eqTraspasoWasm=false`,
  no usados como evidencia); se liberó solo con `go clean -cache` y el
  par sano final no registró ENOSPC.
  - Tabla literal de colas (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; las 103 líneas A59, el desglose A60, la curva A61 y la tabla
    A62 idénticos):
    desplazamiento: total 1541496, top1 `0x627BA` 877352, top2Acum 1417642,
    **cola 123854 (8,03 %) en 22 bloques**;
    blx-reg (39118): cola **1470 (3,76 %) en 43**;
    extender (79147): cola **1066 (1,35 %) en 13**;
    mul (149): cola **47 (31,54 %) en 5**;
    tabla(42) (48): cola **7 (14,58 %) en 2**;
    tabla(43) (1887): cola **0 en 0 bloques** (top2 = total, 2 bloques);
    mla (1792): cola **0 en 0** (bloque único);
    registro (56): cola **0 pasos en 3 bloques** (top2 = total).
    Suma de colas: **126444 pasos**; totales por grupo reconciliados
    contra A60 y top-1/top-2 contra A62 en la misma pasada (en particular
    desplazamiento 877352/1417642).
    `A63_COLAS … sumaColas=126444 sumaGruposA60=1663693 coincide=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62 intactos
    y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A62: la reconciliación fuerte es la agregación
    sobre las líneas emitidas del inventario; los flags internos no son
    guardas independientes. Tras el top-2 quedan colas pequeñas en todos
    los grupos (la mayor, desplazamiento, es el 8,0 % intra-grupo). Nada
    de que «arreglando X» la ruta acumulativa sea viable (medición
    posterior y decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.907s` / `ok      nucleo/cpu 0.010s`.

- A64-MODO-DESAGREGADO (2026-12-12; commits `1e093ad` perfil,
  `ea6f92d` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): desagregado por modo
  usando el campo `Thumb` de la misma `ClaveBloque` del inventario de A59
  (bool: dos categorías exhaustivas, sin tercer modo posible).
  - Tabla literal por modo (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; las 103 líneas A59, el desglose A60, la curva A61, la tabla
    A62 y las colas A63 idénticos):
    `A64_MODO modos=[thumb|bloques=103|pasos=1663693|pct=100.00%;
    arm|bloques=0|pasos=0|pct=0.00%] sumaBloques=103
    sumaPasos=1663693 totalBloques=103 totalPasos=1663693 coincide=true`.
    Cruce modo×grupo: los 8 grupos enteros en Thumb, con los totales de
    A60 (`coincideA60=true`): desplazamiento 1541496, extender 79147,
    blx-reg 39118, tabla(43) 1887, mla 1792, mul 149, registro 56,
    tabla(42) 48.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    Disco: dos intentos abortaron por ENOSPC literal en `…/imagen.bin`
    (`no space left on device`, `eqTraspasoWasm=false`, no usados como
    evidencia); se liberó solo con `go clean -cache` y la segunda
    corrida sana se obtuvo ejecutando el binario ya compilado tras
    volver a liberar la caché (sin escrituras de compilación durante la
    medición; binario temporal propio retirado con `rm -f`).
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A63: la reconciliación fuerte es la agregación
    sobre las líneas emitidas del inventario; los flags internos no son
    guardas independientes. En esta traza ningún bloque no-emisible es
    ARM (103 Thumb, 0 ARM). Nada de viabilidad al «arreglar» modo alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.939s` / `ok      nucleo/cpu 0.010s`.

- A65-CEROS-34 (2026-12-12; commits `95a41f5` perfil,
  `5484b2b` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): conteo cero/>0 por
  grupo sobre el mismo inventario de A59 (predicado exacto
  `pasosPropios==0`; partición exhaustiva por bloque).
  - Tabla literal por grupo (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; las 103 líneas A59 y el desagregado A64 idénticos):
    desplazamiento ceros=5 positivos=19 pasosPositivos=1541496;
    extender ceros=4 positivos=11 pasosPositivos=79147;
    blx-reg ceros=21 positivos=24 pasosPositivos=39118;
    tabla(43) ceros=0 positivos=2 pasosPositivos=1887;
    mla ceros=0 positivos=1 pasosPositivos=1792;
    mul ceros=1 positivos=6 pasosPositivos=149;
    registro ceros=3 positivos=2 pasosPositivos=56;
    tabla(42) ceros=0 positivos=4 pasosPositivos=48.
    `A65_CEROS … cerosTotal=34 positivosTotal=69
    sumaPasosPositivos=1663693 coincide=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64
    intactos y snapshots `pasosPuro=1000000` /
    `pasosMixtoWasm=1000000`.
    Disco: quedaban 14–39 MiB libres; intentos con ENOSPC literal en
    `…/imagen.bin` (`eqTraspasoWasm=false`, no usados como evidencia);
    se liberó solo con `go clean -cache` y las corridas sanas se
    ejecutaron con el binario ya compilado tras volver a liberar la
    caché (sin escrituras de compilación durante la medición; binario
    temporal propio retirado con `rm -f`).
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A64: lo fuerte es la agregación sobre las líneas
    emitidas del inventario; los flags internos no son guardas
    independientes; los ceros aportan 0 por construcción (sin presentarlo
    como reconciliación independiente) y ceros+positivos = 103 = conteos
    por grupo de A60. Hay bloques no-emisibles nunca ejecutados (0 pasos
    propios) en los grupos mostrados —alcanzados como no-emisibles pero
    no ejecutados en esta traza es todo lo que el dato dice; no se afirma
    por qué tienen 0—. Nada de viabilidad al «arreglar» familia alguna
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.969s` / `ok      nucleo/cpu 0.010s`.

- A66-CEROS-LISTA (2026-12-12; commits `dca220d` perfil,
  `fcad6aa` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista literal de las
  34 claves con `pasosPropios==0` agrupadas por familia, en el orden del
  inventario de A59 (pasos desc; entre ceros Dir asc, Thumb false<true).
  - Lista literal por grupo (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; diff de las líneas `A66_CEROS_LISTA` entre corridas vacío):
    desplazamiento (5): `0x60AD0, 0x60C06, 0x60CAC, 0x627E8, 0x62874`;
    extender (4): `0x604E8, 0x60C9C, 0x6A0B2, 0x6A0BA`;
    blx-reg (21): `0x53246, 0x53D0C, 0x5FAC0, 0x5FDA0, 0x5FDCE, 0x5FE1C,
    0x5FE44, 0x6007E, 0x60500, 0x6065E, 0x6067E, 0x607BA, 0x60ED4, 0x60F28,
    0x688CC, 0x688DC, 0x6896E, 0x68998, 0x689AC, 0x68F14, 0x69EE8`;
    mul (1): `0x5FA48`;
    registro (3): `0x2BC40, 0x623F8, 0x62702`;
    tabla(43), tabla(42), mla: ninguna (0).
    `A66_TOTAL_CEROS distintas=34 total=34 coincideA65=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    Disco: varios intentos abortaron por ENOSPC literal en `…/imagen.bin`
    (`no space left on device`, `eqTraspasoWasm=false`, no usados como
    evidencia; disco entre 4 KiB y ~150 MiB libres según el momento); se
    liberó solo con `go clean -cache` y las corridas sanas se ejecutaron
    con el binario ya compilado tras volver a liberar la caché (sin
    escrituras de compilación durante la medición; binario temporal
    propio retirado con `rm -f`).
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A65: lo fuerte es la agregación sobre las líneas
    emitidas del inventario (las propias líneas `A59_BLOQUE` con pasos=0
    de esta corrida son exactamente estas 34); los flags internos no son
    guardas independientes. Lista de bloques alcanzados como
    no-emisibles pero no ejecutados en esta traza; no se afirma por qué
    tienen 0 pasos ni viabilidad al «arreglar» bloque alguno (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.949s` / `ok      nucleo/cpu 0.010s`.

- A67-RANGOS-POSITIVOS (2026-12-12; commits `4b7f9c6` perfil,
  `e357d37` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): distribución por
  magnitud de los 69 bloques con pasos propios >0 del mismo inventario
  de A59 (rangos [1], [2-10], [11-100], [101-1000], [>1000]; partición
  exhaustiva por construcción del predicado de rango).
  - Tabla literal por rangos (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; las 103 líneas A59 y la lista A66 idénticas):
    `[1]: 1 bloque, 1 paso; [2-10]: 14, 95; [11-100]: 23, 818;
    [101-1000]: 13, 3586; [>1000]: 18, 1659193`.
    `A67_RANGOS … sumaBloques=69 sumaPasos=1663693 positivosA65=69
    pasosPositivosA65=1663693 coincide=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A66: lo fuerte es la agregación sobre las líneas
    emitidas del inventario; los flags internos no son guardas
    independientes, y la igualdad con 1663693 se dice sin venderla como
    reconciliación independiente (los 34 ceros aportan 0 por
    construcción). 18 bloques >1000 concentran el 99,7 % de los pasos
    propios y 38 de los 69 tienen ≤100 pasos (suman 914). Nada más allá
    del conteo/suma medidos; nada de viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.974s` / `ok      nucleo/cpu 0.010s`.

- A68-RANGOS-GRUPO (2026-12-12; commits `2e8af8a` perfil,
  `0a2435f` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): matriz rango×grupo
  sobre el mismo inventario de A59 (conteos por celda como evidencia
  primaria; pasos por celda como evidencia adicional separada, sin
  mezclar magnitudes).
  - Matriz literal de conteos `[1],[2-10],[11-100],[101-1000],[>1000]`
    (idéntica en las dos corridas sanas salvo TIEMPO; solo pares con
    `eqTraspasoWasm=true` cuentan, verificado en ambas; las 103 líneas
    A59, la lista A66 y los rangos A67 idénticos):
    desplazamiento 0/1/2/4/12 (19); extender 0/2/3/4/2 (11);
    blx-reg 0/8/9/5/2 (24); tabla(43) 0/0/1/0/1 (2); mla 0/0/0/0/1 (1);
    mul 0/2/4/0/0 (6); registro 0/0/2/0/0 (2); tabla(42) 1/1/2/0/0 (4).
    Márgenes por rango 1/14/23/13/18 (= A67) y por grupo = positivos de
    A65 (19/11/24/2/1/6/2/4; suma 69), reconciliados en la misma pasada.
    Pasos por celda (adicional separada): desplazamiento
    0/9/124/1558/1539805; extender 0/16/119/931/78081;
    blx-reg 0/49/324/1097/37648; tabla(43) 0/0/20/0/1867;
    mla 0/0/0/0/1792; mul 0/15/134/0/0; registro 0/0/56/0/0;
    tabla(42) 1/6/41/0/0 (suma 1663693).
    `A68_MATRIZ_CONTEOS … coincideRangosA67=true
    coincideGruposA65=true bordes100_101_1000_1001=0`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/A45/A46/
    A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A67: lo fuerte es la agregación sobre las líneas
    emitidas del inventario; los flags internos no son guardas
    independientes. El hueco de A67 persiste igual en el cruce: ningún
    positivo cae exactamente en 100, 101, 1000 ni 1001 pasos
    (bordes=0; predicados exactos en código). Nada de viabilidad al
    «arreglar» familia o rango alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.166s` / `ok      nucleo/cpu 0.010s`.
  - Condiciones del crítico A68: (1) Inicialización de las filas de la
    matriz para todo `grupos60` antes del bucle de conteo en el perfil
    (sin esto, un grupo todo-ceros en una traza futura dejaría su fila nil
    y el indexado posterior paniquea; en esta traza los 8 grupos tienen
    positivos). Ningún conteo/paso cambia: re-corridas sanas ×2 con la
    matriz idéntica a la entrega (`diff` de las líneas `A68_MATRIZ_*`
    vacío; `coincideRangosA67=true coincideGruposA65=true`, 40 celdas de
    conteos y los pasos por celda declarados iguales). (2) Enumeración
    documental corregida en DISENO y este handoff (24 ocurrencias en cada
    uno): `A38/A40/A41/A42/A43/A44…` con las etapas A42 y A43 incluidas y
    sin saltar ninguna de A38–A67 en esa lista.
    Gate de las condiciones:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.986s` / `ok      nucleo/cpu 0.011s`.

- A69-FANIN-CEROS (2026-12-12; commits `647d3ee` perfil,
  `c0a86f8` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): fan-in de cada bloque
  con 0 pasos propios (selección por el mismo predicado sobre el
  inventario de A59, sin hardcodear claves) sobre los 775 contaminados
  de A40 usando los cierres BFS ya computados (`conjuntosAlcanzados45`).
  - Tabla literal por bloque (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; diff de las líneas `A69_FANIN` entre corridas vacío;
    clave: fanIn/pasosFanIn):
    desplazamiento:
    `0x60AD0` 0/0, `0x60C06` 0/0, `0x60CAC` 53/332462, `0x627E8` 0/0,
    `0x62874` 0/0;
    extender: `0x604E8` 33/1485, `0x60C9C` 53/332462, `0x6A0B2` 0/0,
    `0x6A0BA` 0/0;
    blx-reg: `0x53246` 6/3, `0x53D0C` 13/28, `0x5FAC0` 1/4348,
    `0x5FDA0` 49/5339, `0x5FDCE` 50/5339, `0x5FE1C` 59/5709,
    `0x5FE44` 60/5709, `0x6007E` 0/0, `0x60500` 33/1485, `0x6065E` 0/0,
    `0x6067E` 0/0, `0x607BA` 25/67, `0x60ED4` 5/150, `0x60F28` 20/844,
    `0x688CC` 17/40, `0x688DC` 18/40, `0x6896E` 46/40, `0x68998` 46/40,
    `0x689AC` 46/40, `0x68F14` 18/8291, `0x69EE8` 2/14;
    mul: `0x5FA48` 33/1485;
    registro: `0x2BC40` 14/58, `0x623F8` 2/168, `0x62702` 14/168.
    `A69_FANIN_RESUMEN ceros=34 sumaFanIns=716 sumaPasosFanIns=705814`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68 intactos y snapshots `pasosPuro=1000000` /
    `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A68: lo fuerte es la agregación sobre las líneas
    emitidas (inventario A59 + cierres de esta corrida); los flags
    internos no son guardas independientes. Doble conteo declarado (un
    contaminado que alcanza dos bloques cero cuenta en ambos: las sumas
    716/705814 no son 775 ni 6414123); 9 bloques cero no los alcanza
    ningún contaminado (fanIn=0) y el mayor alcance es 60 contaminados.
    Nada sobre por qué tienen 0 pasos ni viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.925s` / `ok      nucleo/cpu 0.010s`.

- A70-UNION-CEROS (2026-12-12; commits `8dd9271` perfil,
  `1486b94` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): histograma por
  multiplicidad k de bloques cero alcanzados por contaminado, desde el
  lado del contaminado (mismos conjuntos BFS de A40/A45; predicado
  `pasosPropios==0`, sin hardcodear claves/conteos/pasos).
  - Tabla literal por cubeta (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; las 103 líneas A59 y la tabla fan-in A69 idénticas):
    `k=0: 465 contaminados / 6060456 pasos; k=1: 117 / 13803;
    k=2: 64 / 333000; k=3: 60 / 1485; k=4: 54 / 5339; k=5: 15 / 40`
    (sin cubetas >5 en esta traza).
    `A70_HISTOGRAMA … sumaMultiplicidades=716 sumaFanInsA69=716
    coincideFanIns=true totalContaminados=775 sumaPasos=6414123`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A69: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. Reconciliación cruzada entre las dos
    agregaciones de esta corrida (Σk·n(k)=716 = suma de fan-ins de A69;
    total 775 y pasos 6414123), no entre pasadas. La cubeta k=0 concentra
    465 contaminados y el 94,5 % de los pasos contaminados. Nada sobre
    por qué tienen 0 los bloques cero ni viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.040s` / `ok      nucleo/cpu 0.010s`.

- A71-FANIN-CURVA (2026-12-12; commits `a346282` perfil,
  `30db8e9` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): curva de concentración
  por pasosFanIn de los 34 bloques cero (orden pasosFanIn desc, desempate
  Dir asc/Thumb false<true; denominador computado en esta pasada desde la
  suma de los 34 fan-ins).
  - Tabla literal top-n (idéntica en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la tabla fan-in A69 idénticas):
    `A71_CURVA puntos=[1:332462/47.10%; 2:664924/94.21%;
    3:673215/95.38%; 5:684633/97.00%; 10:702629/99.55%;
    25:705814/100.00%; 34:705814/100.00%] denominador=705814
    sumaFanInsA69=705814 cierre=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A70: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida (inventario A59 + cierres de
    A40/A45); los flags internos no son guardas independientes; y el doble
    conteo de 705814 se declara (no es un subconjunto de pasos
    contaminados disjuntos: un contaminado que alcanza dos ceros suma sus
    pasos en ambos fan-ins). Los dos mayores (`0x60CAC` desplazamiento y
    `0x60C9C` extender, 332462 cada uno) encabezan la curva y los 9 con
    fanIn=0 quedan en la cola aportando 0 (n=25 ya cierra en el total).
    Nada sobre por qué tienen 0 los bloques cero ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.049s` / `ok      nucleo/cpu 0.009s`.

- A72-FANIN-POR-GRUPO (2026-12-12; commits `ef95ee5` perfil,
  `9e3688c` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): agregado por grupo de
  los fan-ins de A69 computados en esta misma pasada (sin pegar totales
  de pasadas anteriores como literales).
  - Tabla literal por grupo (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; las 103 líneas A59 y la tabla fan-in A69 idénticas):
    desplazamiento ceros=5 fanInCero=4 sumaFanIns=53
    sumaPasosFanIn=332462;
    extender ceros=4 fanInCero=2 sumaFanIns=86 sumaPasosFanIn=333947;
    blx-reg ceros=21 fanInCero=3 sumaFanIns=514 sumaPasosFanIn=37526;
    tabla(43) ceros=0 fanInCero=0 sumaFanIns=0 sumaPasosFanIn=0;
    mla ceros=0 fanInCero=0 sumaFanIns=0 sumaPasosFanIn=0;
    mul ceros=1 fanInCero=0 sumaFanIns=33 sumaPasosFanIn=1485;
    registro ceros=3 fanInCero=0 sumaFanIns=30 sumaPasosFanIn=394;
    tabla(42) ceros=0 fanInCero=0 sumaFanIns=0 sumaPasosFanIn=0.
    `A72_GRUPO_CEROS … sumaBloques=34 sumaFanIns=716
    sumaPasosFanIns=705814 coincideA69=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A71: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. Doble conteo declarado (un contaminado que
    alcanza dos ceros —también del mismo grupo— cuenta dos veces: las
    sumas por grupo no son contaminados ni pasos disjuntos, no son 775 ni
    6414123); los 9 ceros con fanIn=0 caen en desplazamiento (4),
    extender (2) y blx-reg (3), sin aportar a las sumas. Nada sobre por
    qué tienen 0 los bloques cero ni viabilidad al «arreglar» familia
    alguna (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.067s` / `ok      nucleo/cpu 0.010s`.

- A73-COOCURRENCIA-CEROS (2026-12-12; commits `f03e694` perfil,
  `28a8ec6` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): co-ocurrencia entre
  pares de bloques cero (las 34 claves de A66 sin hardcodear;
  contaminados compartidos y suma de sus pasos por par).
  - Top literal de pares (idéntico en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; orden contaminados compartidos desc, pasos desc, claves asc):
    (`0x5FE1C`+`0x5FE44`, blx-reg+blx-reg, 59/5709);
    (`0x60CAC` desplazamiento + `0x60C9C` extender, 53/332462);
    (`0x5FDCE`+`0x5FE1C`, 50/5339); (`0x5FDCE`+`0x5FE44`, 50/5339);
    (`0x5FDA0`+`0x5FDCE`, 49/5339); (`0x5FDA0`+`0x5FE1C`, 49/5339);
    (`0x5FDA0`+`0x5FE44`, 49/5339);
    (`0x6896E`+`0x68998`, 46/40); (`0x6896E`+`0x689AC`, 46/40);
    (`0x68998`+`0x689AC`, 46/40).
    `A73_PARES_RESUMEN paresConAlMenosUno=21 paresConCero=540
    posibles=561 sumaPares=718 sumaCkwHistA70=718 coincide=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A72: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. Reconciliación cruzada entre agregaciones de
    esta corrida: Σ sobre pares = 718 = Σ C(k,2)·n(k) del histograma de
    A70 (no 716, que es la suma de fan-ins de A69 presente e idéntica en
    la misma salida); solo 21 de 561 pares comparten algún contaminado.
    Nada sobre por qué tienen 0 los bloques cero ni viabilidad al
    «arreglar» par o bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.024s` / `ok      nucleo/cpu 0.010s`.

- A74-PARES-GRUPO (2026-12-12; commits `5e58707` perfil,
  `f7956d5` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): agregación de los
  pares de A73 por combinación de grupos sobre la misma traza sana
  (conteos como evidencia primaria; pasos por combinación como evidencia
  adicional separada).
  - Tabla literal por combinación (idéntica en las dos corridas sanas
    salvo TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan,
    verificado en ambas; las 103 líneas A59 y los 21 pares de A73
    idénticos): solo seis combinaciones tienen pares con ≥1 compartido
    (conUno/posibles/compartidos):
    desplazamiento+extender 1/20/53;
    extender+blx-reg 1/84/33;
    extender+mul 1/4/33;
    blx-reg+blx-reg 16/210/564;
    blx-reg+mul 1/21/33;
    registro+registro 1/3/2.
    Las demás 30 combinaciones: 0 con sus posibles declarados.
    `A74_COMBOS … sumaConUno=21 sumaPosibles=561 sumaCompartidos=718
    coincide=true`.
    Pasos compartidos por combinación (adicional separada):
    desplazamiento+extender 332462; extender+blx-reg 1485;
    extender+mul 1485; blx-reg+blx-reg 32804; blx-reg+mul 1485;
    registro+registro 168 (suma 369889).
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A73: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes; 718 (pares) y 716 (fan-ins) no se confunden.
    Reconciliación en esta pasada: pares con ≥1 = 21 (= A73 presente e
    idéntica), suma de compartidos = 718 = Σ C(k,2)·n(k) de A70 en la
    misma salida, posibles = 561. Casi toda la co-ocurrencia es
    intra-grupo blx-reg (16 de 21 pares); los cruces con ≥1 son 4
    (desplazamiento+extender: 1 par, 53 compartidos, 332462 pasos;
    extender+blx-reg, extender+mul y blx-reg+mul: 1 par y 33 compartidos
    cada uno) y los intra-grupo con ≥1 son 2 (blx-reg+blx-reg: 16 pares,
    564 compartidos; registro+registro: 1 par, 2 compartidos). Nada sobre
    por qué tienen 0 los bloques cero ni viabilidad al «arreglar» par o
    bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.876s` / `ok      nucleo/cpu 0.010s`.
  - Condición documental del crítico A74 (solo redacción en DISENO §8 y
    este handoff; ningún número de la tabla ni código tocado): la lectura
    de cruces queda enumerada exacta —cruces con ≥1 = 4
    (desplazamiento+extender: 1 par, 53 compartidos, 332462 pasos;
    extender+blx-reg / extender+mul / blx-reg+mul: 1 par y 33 compartidos
    cada uno) e intra-grupo con ≥1 = 2 (blx-reg+blx-reg: 16 pares, 564
    compartidos; registro+registro: 1 par, 2 compartidos)—. Gate de la
    condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.929s` / `ok      nucleo/cpu 0.010s`.

- A75-PATRONES-GRUPO (2026-12-12; commits `1586f71` perfil,
  `9e7e8d7` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): patrones de grupos de
  los bloques cero alcanzados por contaminado (conjunto de grupos exacto
  por contaminado con k≥1, desde los mismos cierres de A40/A45 de esta
  pasada; patrón vacío fuera de la tabla pero declarado).
  - Tabla literal de patrones (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; las 103 líneas A59 y la tabla fan-in A69 idénticas):
    `{blx-reg}: 196 contaminados / 19494 pasos`;
    `{desplazamiento, extender}: 53 / 332462`;
    `{extender, blx-reg, mul}: 33 / 1485`;
    `{registro}: 28 / 226`.
    `A75_PATRONES … sumaContaminadosPatrones=310
    sumaPasosPatrones=353667 k0Contaminados=465 k0Pasos=6060456
    coincide=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A74: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. Reconciliación en esta pasada: suma de
    patrones = 310 (= 775−465 de A70 en la misma salida) y 353667 pasos
    (= 6414123−6060456, verificado con las cifras de esta corrida). 196
    contaminados alcanzan solo blx-reg frente a 53 con el patrón
    desplazamiento+extender (332462 de los 353667 pasos de los patrones);
    ningún otro patrón aparece en esta traza (ausencia medida, no
    imposibilidad). Nada sobre por qué tienen 0 los bloques cero ni
    viabilidad al «arreglar» bloque o grupo alguno (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.954s` / `ok      nucleo/cpu 0.010s`.

- A76-PATRON-K (2026-12-12; commits `b0ed8cb` perfil,
  `1234829` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): matriz patrón×k sobre la
  misma traza sana (patrón de grupos de A75 × multiplicidad k de A70,
  ambos computados de los mismos cierres de esta pasada; solo celdas
  presentes, sin cubetas vacías inventadas).
  - Matriz literal (idéntica en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y los patrones A75 idénticos). Conteos/pasos por
    celda:
    `{blx-reg}` k=1: 91/13745, k=2: 9/370, k=3: 27/0, k=4: 54/5339,
    k=5: 15/40 (196/19494);
    `{desplazamiento, extender}` solo k=2: 53/332462;
    `{extender, blx-reg, mul}` solo k=3: 33/1485;
    `{registro}` k=1: 26/58, k=2: 2/168 (28/226).
    `A76_MATRIZ … sumaContaminados=310 sumaPasos=353667 coincide=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75 intactos y snapshots
    `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A75: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. Márgenes reconciliados en esta pasada: por
    patrón = totales de A75 presentes e idénticos (196/53/33/28 y sus
    pasos) y por k (solo k≥1) = histograma de A70 presente e idéntico
    (117/64/60/54/15 y sus pasos); Σ celdas = 310/353667. Las celdas
    ausentes son ausencias medidas en esta traza, no imposibilidades.
    Nada sobre por qué tienen 0 los bloques cero ni viabilidad al
    «arreglar» bloque o grupo alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.025s` / `ok      nucleo/cpu 0.010s`.

- A77-CONTAMINADOS-CERO-PASOS (2026-12-12; commits `a200b72` perfil,
  `d6ccc75` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): partición de los 775
  contaminados por pasos propios ==0 vs >0 (predicado exacto),
  desagregada por patrón×k de esta misma pasada; la evidencia es el
  conteo por celda y la suma de pasos de los >0 va separada.
  - Tabla literal por celda (idéntica en las dos corridas sanas salvo
    TIEMPO; solo pares con `eqTraspasoWasm=true` cuentan, verificado en
    ambas; las 103 líneas A59 y la matriz A76 idénticas):
    `{}` k=0: ceros=93 positivos=372 pasosPositivos=6060456;
    `{blx-reg}` k=1: 28/63/13745, k=2: 7/2/370, k=3: 27/0/0, k=4: 32/22/5339,
    k=5: 12/3/40;
    `{desplazamiento,extender}` k=2: 12/41/332462;
    `{extender,blx-reg,mul}` k=3: 17/16/1485;
    `{registro}` k=1: 14/12/58, k=2: 0/2/168.
    `A77_TABLA … cerosTotal=242 positivosTotal=533
    sumaPasosPositivos=6414123 coincide=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76 intactos y
    snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A76: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes (el flag de coincidencia de esta pasada sí
    comprueba márgenes por patrón y por k en conteo y pasos, y se cita
    solo como eso). Reconciliación en esta pasada: ceros+positivos =
    775; suma de pasos de los >0 = 6414123 (los de 0 aportan 0 por
    construcción, sin venderlo como reconciliación independiente);
    márgenes por patrón = A75 presente e idéntico y por k = A70 presente
    e idéntico en la misma salida; la matriz A76 para k≥1 sigue cerrando
    en 353667. Un contaminado con 0 pasos propios es un bloque
    contaminado nunca ejecutado en esta traza según el dato —no se afirma
    otra causa—; nada de viabilidad al «arreglar» bloque alguno (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.005s` / `ok      nucleo/cpu 0.010s`.

- A78-UNIQUE-ONE-STEP (2026-12-12; commits `b4c20f9` perfil,
  `aa5c75a` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): identidad del único
  bloque con exactamente 1 paso propio, seleccionado por el predicado
  exacto sobre el inventario de A59 (sin hardcodear clave/conteo/paso).
  - Ficha literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la lista A66 idénticas):
    `A78_UNO clave=thumb:0x642FC grupo=emisor: operación tabla (OpCPU 42) fuera del subconjunto en BLOQUE
    alcancePorCierre=1 sumaPasosAlcance=10 patronPropio={} kPropio=0`;
    `A78_RESUMEN unosStep=1 rango1A67Bloques=1 rango1A67Pasos=1
    coincide=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77 intactos y
    snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A77: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El fan-in de cero de A69 no le aplica (tiene
    1 paso, no 0): se emite su alcance-por-cierre (1 contaminado de 10
    pasos) rotulado como tal, y su patrón×k propios es {} con k=0. Nada
    sobre por qué tiene 1 paso ese bloque ni viabilidad al «arreglarlo»
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.925s` / `ok      nucleo/cpu 0.010s`.
  - Condición documental del crítico A78 (solo redacción en DISENO §8 y
    este handoff; ningún otro número ni código tocado): el campo grupo de
    la ficha es la cadena completa literal
    `emisor: operación tabla (OpCPU 42) fuera del subconjunto en BLOQUE`
    (no la abreviatura anterior), coincidente carácter a carácter con la
    salida `grupo=` del perfil. Se mantiene intacta la declaración de
    límite del contaminado alcanzador: inspección de código más
    agregación numérica sobre los conjuntos de A40/A45 de esta pasada,
    no recomputación externa desde líneas A45 que no se emiten.
    Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.839s` / `ok      nucleo/cpu 0.010s`.

- A79-DOS-PASOS (2026-12-12; commits `67eb1fa` perfil,
  `7829727` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 2 pasos propios (selección por el predicado exacto sobre el
  inventario de A59, sin hardcodear claves/conteos/pasos).
  - Ficha literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A79_DOS clave=thumb:0x6268
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=1 sumaPasosAlcance=18 patronPropio={} kPropio=0`;
    `A79_RESUMEN dosPasos=1 sumaPasosBloques=2 rango210A67Bloques=14
    rango210A67Pasos=95 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78 intactos
    y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A78: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==2 (1 bloque, 2 pasos) sale del
    interior del rango [2-10] de A67 presente en la misma salida (14/95),
    sin presentarlo como si A67 ya lo emitiera; la suma de los 103 sigue
    siendo 1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre
    rotulado como tal (no fan-in de cero de A69: tiene 2 pasos, no 0) y
    patrón×k propios {} con k=0 de su BFS. Límite declarado: la identidad
    del contaminador alcanzador (1 contaminado de 18 pasos propios cuyo
    cierre contiene `thumb:0x6268`) no es recomputable externamente desde
    las líneas emitidas (A45 no vuelca los conjuntos alcanzados) y se
    verifica por inspección de código (`main.go:4279-4290`, bucle sobre
    `contaminadosLista40`/`conjuntosAlcanzados45`) más reproducción
    numérica en la misma corrida sana. Nada sobre por qué tiene 2
    pasos ese bloque ni viabilidad al «arreglarlo» (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.921s` / `ok      nucleo/cpu 0.010s`.
  - Condición documental del crítico A79 (solo redacción en DISENO §8-A79
    y la lectura anterior de este handoff; ningún número ni código
    tocado): declarada explícitamente la identidad del contaminador
    alcanzador (1 de 18 pasos cuyo cierre contiene `thumb:0x6268`) como
    no recomputable externamente desde las líneas emitidas (A45 no vuelca
    los conjuntos) y verificada por inspección de código
    (`main.go:4279-4290`) más reproducción numérica en la misma corrida
    sana; la cita acotada queda intacta. Gate de la condición:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.337s` / `ok      nucleo/cpu 0.010s`.

- A80-TRES-PASOS (2026-12-12; commits `b1b217d` perfil,
  `9983655` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 3 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas):
    **ningún bloque tiene 3 pasos propios en esta traza** — sin líneas
    `A80_TRES` que emitir, sin forzar ningún bloque:
    `A80_RESUMEN tresPasos=0 sumaPasosBloques=0 dosPasosA79=1
    rango210A67Bloques=14 rango210A67Pasos=95 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A79: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==3 (0/0) sale del interior
    del rango [2-10] de A67 presente en la misma salida (14/95; con el
    único ==2 de A79 presente en la misma salida: 0+1 ≤ 14, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Se mantiene la
    declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 3 pasos ni viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.069s` / `ok      nucleo/cpu 0.018s`.

- A81-CUATRO-PASOS (2026-12-12; commits `8077c96` perfil,
  `13c15ef` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 4 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos ni el «2» sugerido).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A81_CUATRO clave=thumb:0x540C4
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=0 sumaPasosAlcance=0 patronPropio={} kPropio=0`;
    `A81_CUATRO clave=thumb:0x60622
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=1 sumaPasosAlcance=3 patronPropio={} kPropio=0`;
    `A81_RESUMEN cuatroPasos=2 sumaPasosBloques=8 dosPasosA79=1
    tresPasosA80=0 rango210A67Bloques=14 rango210A67Pasos=95
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A80: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==4 (2 bloques, 8 pasos) sale
    del interior del rango [2-10] de A67 presente en la misma salida
    (14/95; junto a ==2 de A79 y ==3 de A80 presentes en la misma salida:
    2+1+0 ≤ 14 y 8+2+0 ≤ 95, sin presentarlo como si A67 ya emitiera el
    subconjunto), y la suma de los 103 sigue 1663693 con los 34 ceros de
    A66 idénticos. Alcance-por-cierre rotulado como tal (no fan-in de
    cero: tienen 4 pasos, no 0) y patrón×k propios {} con k=0 de su BFS;
    se mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección + reproducción
    numérica). Nada sobre por qué tienen 4 pasos esos bloques ni
    viabilidad al «arreglarlos» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.011s` / `ok      nucleo/cpu 0.010s`.

- A82-CINCO-PASOS (2026-12-12; commits `9ef2b87` perfil,
  `08b2a27` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==5` sobre el inventario de A59 (sin hardcodear claves,
  conteos, pasos ni ningún cero sugerido).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas):
    **ningún bloque tiene 5 pasos propios en esta traza** — sin líneas
    `A82_CINCO` que emitir, sin forzar ningún bloque:
    `A82_RESUMEN cincoPasos=0 sumaPasosBloques=0 dosPasosA79=1
    tresPasosA80=0 cuatroPasosA81=2 rango210A67Bloques=14
    rango210A67Pasos=95 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A81: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==5 (0/0) sale del interior
    del rango [2-10] de A67 presente en la misma salida (14/95; junto a
    ==2/==3/==4 presentes en la misma salida: conteos 1+0+2+0 ≤ 14 y pasos
    2+0+8+0 ≤ 95, sin presentarlo como si A67 ya emitiera el subconjunto),
    y la suma de los 103 sigue 1663693 con los 34 ceros de A66 idénticos.
    Se mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección + reproducción
    numérica); aquí ni siquiera hay bloque que la requiera. Nada sobre por
    qué ningún bloque tiene 5 pasos ni viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.822s` / `ok      nucleo/cpu 0.009s`.

- A83-SEIS-PASOS (2026-12-12; commits `8077c96` perfil,
  `35265d0` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 6 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos ni ningún conteo sugerido).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A83_SEIS clave=thumb:0x12F8C
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=0 sumaPasosAlcance=0 patronPropio={} kPropio=0`;
    `A83_SEIS clave=thumb:0x606EC
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=24 sumaPasosAlcance=180 patronPropio={} kPropio=0`;
    `A83_SEIS clave=thumb:0x636E6
    grupo=emisor: operación tabla (OpCPU 42) fuera del subconjunto en BLOQUE
    alcancePorCierre=8 sumaPasosAlcance=370 patronPropio={} kPropio=0`;
    `A83_RESUMEN seisPasos=3 sumaPasosBloques=18 dosPasosA79=1
    tresPasosA80=0 cuatroPasosA81=2 cincoPasosA82=0
    rango210A67Bloques=14 rango210A67Pasos=95 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A82: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==6 (3 bloques, 18 pasos) sale
    del interior del rango [2-10] de A67 presente en la misma salida
    (14/95; junto a ==2/==3/==4/==5 presentes en la misma salida: conteos
    3+2+0+1+0=6 ≤ 14 y pasos 18+8+0+2+0=28 ≤ 95, sin presentarlo como si
    A67 ya emitiera el subconjunto), y la suma de los 103 sigue 1663693
    con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
    tal (no fan-in de cero: tienen 6 pasos, no 0) y patrón×k propios {}
    con k=0 en los tres; se mantiene la declaración de límite del
    alcanzador de A79 (no recomputable externamente desde líneas A45;
    inspección + reproducción numérica) para cada bloque emitido. Nada
    sobre por qué tienen 6 pasos esos bloques ni viabilidad al
    «arreglarlos» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.011s` / `ok      nucleo/cpu 0.010s`.

- A84-SIE7E-PASOS (2026-12-12; commits `84af9a2` perfil,
  `28fec7f` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 7 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos ni ningún conteo sugerido).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A84_SIETE clave=thumb:0x6060C
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=1 sumaPasosAlcance=6 patronPropio={} kPropio=0`;
    `A84_SIETE clave=thumb:0x63ADC
    grupo=emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE
    alcancePorCierre=1 sumaPasosAlcance=4 patronPropio={} kPropio=0`;
    `A84_SIETE clave=thumb:0x64172
    grupo=emisor: operación extender (OpCPU 50) fuera del subconjunto en BLOQUE
    alcancePorCierre=2 sumaPasosAlcance=12 patronPropio={} kPropio=0`;
    `A84_RESUMEN sietePasos=3 sumaPasosBloques=21 dosPasosA79=1
    tresPasosA80=0 cuatroPasosA81=2 cincoPasosA82=0 seisPasosA83=3
    rango210A67Bloques=14 rango210A67Pasos=95 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A83: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==7 (3 bloques, 21 pasos) sale
    del interior del rango [2-10] de A67 presente en la misma salida
    (14/95; junto a ==2/==3/==4/==5/==6 presentes en la misma salida:
    conteos 1+0+2+0+3+3=9 ≤ 14 y pasos 2+0+8+0+18+21=49 ≤ 95, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos.
    Alcance-por-cierre rotulado como tal (no fan-in de cero: tienen 7
    pasos, no 0) y patrón×k propios {} con k=0 en los tres; se mantiene la
    declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica)
    para cada bloque emitido. Nada sobre por qué tienen 7 pasos esos
    bloques ni viabilidad al «arreglarlos» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.910s` / `ok      nucleo/cpu 0.010s`.

- A85-OCHO-PASOS (2026-12-12; commits `6dc8b73` perfil,
  `d1b5516` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 8 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A85_OCHO clave=thumb:0x64182
    grupo=emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE
    alcancePorCierre=2 sumaPasosAlcance=12 patronPropio={} kPropio=0`;
    `A85_RESUMEN ochoPasos=1 sumaPasosBloques=8 dosPasosA79=1
    tresPasosA80=0 cuatroPasosA81=2 cincoPasosA82=0 seisPasosA83=3
    sietePasosA84=3 rango210A67Bloques=14 rango210A67Pasos=95
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A84: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==8 (1 bloque, 8 pasos) sale
    del interior del rango [2-10] de A67 presente en la misma salida
    (14/95; junto a ==2/==3/==4/==5/==6/==7 presentes en la misma salida,
    en orden ascendente: conteos 1+0+2+0+3+3+1=10 ≤ 14 y pasos
    2+0+8+0+18+21+8=57 ≤ 95, sin presentarlo como si A67 ya emitiera el
    subconjunto), y la suma de los 103 sigue 1663693 con los 34 ceros de
    A66 idénticos. Alcance-por-cierre rotulado como tal (no fan-in de
    cero: tiene 8 pasos, no 0) y patrón×k propios {} con k=0; se mantiene
    la declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica)
    para cada bloque emitido. Nada sobre por qué tiene 8 pasos ese bloque
    ni viabilidad al «arreglarlo» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.932s` / `ok      nucleo/cpu 0.010s`.

- A86-NUEVE-PASOS (2026-12-12; commits `9474900` perfil,
  `8fc8486` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 9 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A86_NUEVE clave=thumb:0x62864
    grupo=emisor: desplazamiento por registro en BLOQUE (fuera del subconjunto)
    alcancePorCierre=41 sumaPasosAlcance=1796219 patronPropio={} kPropio=0`;
    `A86_NUEVE clave=thumb:0x6889C
    grupo=emisor: operación extender (OpCPU 50) fuera del subconjunto en BLOQUE
    alcancePorCierre=13 sumaPasosAlcance=40
    patronPropio={emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE} kPropio=5`;
    `A86_RESUMEN nuevePasos=2 sumaPasosBloques=18 dosPasosA79=1
    tresPasosA80=0 cuatroPasosA81=2 cincoPasosA82=0 seisPasosA83=3
    sietePasosA84=3 ochoPasosA85=1 rango210A67Bloques=14
    rango210A67Pasos=95 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A85: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==9 (2 bloques, 18 pasos) sale
    del interior del rango [2-10] de A67 presente en la misma salida
    (14/95; junto a ==2/==3/==4/==5/==6/==7/==8 presentes en la misma
    salida, en orden ascendente: conteos 1+0+2+0+3+3+1+2=12 ≤ 14 y pasos
    2+0+8+0+18+21+8+18=75 ≤ 95, sin presentarlo como si A67 ya emitiera el
    subconjunto), y la suma de los 103 sigue 1663693 con los 34 ceros de
    A66 idénticos. Alcance-por-cierre rotulado como tal (no fan-in de
    cero: tienen 9 pasos, no 0) y patrón×k propios {} k=0 en `0x62864` y
    {blx-reg} k=5 en `0x6889C`; se mantiene la declaración de límite del
    alcanzador de A79 (no recomputable externamente desde líneas A45;
    inspección + reproducción numérica) para cada bloque emitido. Nada
    sobre por qué tienen 9 pasos esos bloques ni viabilidad al
    «arreglarlos» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.967s` / `ok      nucleo/cpu 0.010s`.

- A87-DIEZ-PASOS (2026-12-12; commits `76efdd9` perfil,
  `ef7c94b` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 10 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A87_DIEZ clave=thumb:0x605FA
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=11 sumaPasosAlcance=50 patronPropio={} kPropio=0`;
    `A87_DIEZ clave=thumb:0x60674
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=1 sumaPasosAlcance=2 patronPropio={} kPropio=0`;
    `A87_RESUMEN diezPasos=2 sumaPasosBloques=20 dosPasosA79=1
    tresPasosA80=0 cuatroPasosA81=2 cincoPasosA82=0 seisPasosA83=3
    sietePasosA84=3 ochoPasosA85=1 nuevePasosA86=2 sumaConteos210=14
    sumaPasos210=95 rango210A67Bloques=14 rango210A67Pasos=95
    particionCierra=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A86: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==10 (2 bloques, 20 pasos) sale
    del interior del rango [2-10] de A67 presente en la misma salida
    (14/95; junto a ==2/==3/==4/==5/==6/==7/==8/==9 presentes en la misma
    salida, en orden ascendente: conteos 1+0+2+0+3+3+1+2+2=14 y pasos
    2+0+8+0+18+21+8+18+20=95 —la suma ==2..==10 de esta pasada CIERRA
    exactamente el rango [2-10] de A67, sin presentarlo como si A67 ya
    emitiera los subconjuntos—), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como tal
    (no fan-in de cero: tienen 10 pasos, no 0) y patrón×k propios {} con
    k=0 en ambos; se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica) para cada bloque emitido. Nada sobre por qué
    tienen 10 pasos esos bloques ni viabilidad al «arreglarlos» (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.982s` / `ok      nucleo/cpu 0.010s`.

- A88-ONCE-PASOS (2026-12-12; commits `e4c44a5` perfil,
  `92f9051` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 11 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A88_ONCE clave=thumb:0x60654
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=15 sumaPasosAlcance=170 patronPropio={} kPropio=0`;
    `A88_RESUMEN oncePasos=1 sumaPasosBloques=11
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A87: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==11 (1 bloque, 11 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; sin presentarlo como si A67 ya emitiera el subconjunto), y la
    suma de los 103 sigue 1663693 con los 34 ceros de A66 idénticos.
    Alcance-por-cierre rotulado como tal (no fan-in de cero: tiene 11
    pasos, no 0) y patrón×k propios {} con k=0; se mantiene la declaración
    de límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica) para cada bloque
    emitido. Nada sobre por qué tiene 11 pasos ese bloque ni viabilidad al
    «arreglarlo» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.885s` / `ok      nucleo/cpu 0.010s`.

- A89-DOCE-PASOS (2026-12-12; commits `9a7d2a7` perfil,
  `2c6d0cf` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 12 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A89_DOCE clave=thumb:0x137BC
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=3 sumaPasosAlcance=24 patronPropio={} kPropio=0`;
    `A89_RESUMEN docePasos=1 sumaPasosBloques=12 oncePasosA88=1
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A88: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==12 (1 bloque, 12 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; junto a ==11 presente en la misma salida: conteos 1+1=2 ≤ 23 y
    pasos 12+11=23 ≤ 818, sin presentarlo como si A67 ya emitiera el
    subconjunto), y la suma de los 103 sigue 1663693 con los 34 ceros de
    A66 idénticos. Alcance-por-cierre rotulado como tal (no fan-in de
    cero: tiene 12 pasos, no 0) y patrón×k propios {} con k=0; se mantiene
    la declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica)
    para cada bloque emitido. Nada sobre por qué tiene 12 pasos ese bloque
    ni viabilidad al «arreglarlo» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.831s` / `ok      nucleo/cpu 0.009s`.

- A90-TRECE-PASOS (2026-12-12; commits `b2d789f` perfil,
  `7c53972` DISENO §8; sin push, sin enchufar, emisor y
  guarda intactos, predicado intacto, snapshots A26/A27 intactos): lista
  de bloques con exactamente 13 pasos propios sobre el inventario de A59
  (predicado exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A90_TRECE clave=thumb:0x63EA0
    grupo=emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE
    alcancePorCierre=25 sumaPasosAlcance=3220061 patronPropio={} kPropio=0`;
    `A90_RESUMEN trecePasos=1 sumaPasosBloques=13 oncePasosA88=1
    docePasosA89=1 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A89: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==13 (1 bloque, 13 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; junto a ==11/==12 presentes en la misma salida: conteos
    1+1+1=3 ≤ 23 y pasos 11+12+13=36 ≤ 818, sin presentarlo como si A67 ya
    emitiera el subconjunto), y la suma de los 103 sigue 1663693 con los
    34 ceros de A66 idénticos. Alcance-por-cierre rotulado como tal (no
    fan-in de cero: tiene 13 pasos, no 0) y patrón×k propios {} con k=0; se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección + reproducción
    numérica) para cada bloque emitido. Nada sobre por qué tiene 13 pasos
    ese bloque ni viabilidad al «arreglarlo» (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.928s` / `ok      nucleo/cpu 0.010s`.

- A91-CATORCE-PASOS (2026-12-12; commits `37c58b3` perfil,
  `ee201dc` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 14 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A91_CATORCE clave=thumb:0x68E9C
    grupo=emisor: operación tabla (OpCPU 42) fuera del subconjunto en BLOQUE
    alcancePorCierre=16 sumaPasosAlcance=8291 patronPropio={} kPropio=0`;
    `A91_RESUMEN catorcePasos=1 sumaPasosBloques=14 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A90: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==14 (1 bloque, 14 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; junto a ==11/==12/==13 presentes en la misma salida, en orden
    ascendente: conteos 1+1+1+1=4 ≤ 23 y pasos 11+12+13+14=50 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos.
    Alcance-por-cierre rotulado como tal (no fan-in de cero: tiene 14
    pasos, no 0) y patrón×k propios {} con k=0; se mantiene la declaración
    de límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica) para cada bloque
    emitido. Nada sobre por qué tiene 14 pasos ese bloque ni viabilidad al
    «arreglarlo» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.812s` / `ok      nucleo/cpu 0.011s`.

- A92-QUINCE-PASOS (2026-12-12; commits `28aa8f8` perfil,
  `0798055` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==15` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas):
    **ningún bloque tiene 15 pasos propios en esta traza** — sin líneas
    `A92_QUINCE` que emitir, sin forzar ningún bloque:
    `A92_RESUMEN quincePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A91: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==15 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14 presentes en la misma salida, en orden ascendente:
    conteos 1+1+1+1+0=4 ≤ 23 y pasos 11+12+13+14+0=50 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Se mantiene la
    declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 15 pasos ni viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.153s` / `ok      nucleo/cpu 0.009s`.

- A93-DIECISEIS-PASOS (2026-12-12; commits `c6ea2bf` perfil,
  `f787827` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 16 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A93_DIECISEIS clave=thumb:0x2D3E
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=95 sumaPasosAlcance=552 patronPropio={} kPropio=0`;
    `A93_RESUMEN dieciseisPasos=1 sumaPasosBloques=16 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A92: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==16 (1 bloque, 16 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; junto a ==11/==12/==13/==14/==15 presentes en la misma salida,
    en orden ascendente: conteos 1+1+1+1+0+1=5 ≤ 23 y pasos
    11+12+13+14+0+16=66 ≤ 818, sin presentarlo como si A67 ya emitiera el
    subconjunto), y la suma de los 103 sigue 1663693 con los 34 ceros de
    A66 idénticos. Alcance-por-cierre rotulado como tal (no fan-in de
    cero: tiene 16 pasos, no 0) y patrón×k propios {} con k=0; se mantiene
    la declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica)
    para cada bloque emitido. Nada sobre por qué tiene 16 pasos ese bloque
    ni viabilidad al «arreglarlo» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.873s` / `ok      nucleo/cpu 0.010s`.

- A94-DIECISIETE-PASOS (2026-12-12; commits `f5a96ba` perfil,
  `392f253` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==17` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas):
    **ningún bloque tiene 17 pasos propios en esta traza** — sin líneas
    `A94_DIECISIETE` que emitir, sin forzar ningún bloque:
    `A94_RESUMEN diecisietePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A93: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==17 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16 presentes en la misma salida, en orden
    ascendente: conteos 1+1+1+1+0+1+0=5 ≤ 23 y pasos
    11+12+13+14+0+16+0=66 ≤ 818, sin presentarlo como si A67 ya emitiera el
    subconjunto), y la suma de los 103 sigue 1663693 con los 34 ceros de
    A66 idénticos. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 17 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.921s` / `ok      nucleo/cpu 0.009s`.

- A95-OCHO-PASOS (2026-12-12; commits `8ea1f6d` perfil,
  `1c4ec71` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 18 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A95_OCHO clave=thumb:0x636B2
    grupo=emisor: operación extender (OpCPU 50) fuera del subconjunto en BLOQUE
    alcancePorCierre=0 sumaPasosAlcance=0 patronPropio={} kPropio=0`;
    `A95_OCHO clave=thumb:0x66968
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=1 sumaPasosAlcance=5 patronPropio={} kPropio=0`;
    `A95_RESUMEN dieciochoPasos=2 sumaPasosBloques=36 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A94: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==18 (2 bloques, 36 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; junto a ==11/==12/==13/==14/==15/==16/==17 presentes en la
    misma salida, en orden ascendente: conteos 1+1+1+1+0+1+0+2=7 ≤ 23 y
    pasos 11+12+13+14+0+16+0+36=102 ≤ 818, sin presentarlo como si A67 ya
    emitiera el subconjunto), y la suma de los 103 sigue 1663693 con los
    34 ceros de A66 idénticos. Alcance-por-cierre rotulado como tal (no
    fan-in de cero: tienen 18 pasos, no 0) y patrón×k propios {} con k=0
    en ambos; se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica) para cada bloque emitido. Nada sobre por qué
    tienen 18 pasos esos bloques ni viabilidad al «arreglarlos» (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.904s` / `ok      nucleo/cpu 0.010s`.

- A96-DIECINUEVE-PASOS (2026-12-12; commits `053611d` perfil,
  `c92aaae` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 19 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A96_DIECINUEVE clave=thumb:0x6413A
    grupo=emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE
    alcancePorCierre=2 sumaPasosAlcance=12 patronPropio={} kPropio=0`;
    `A96_RESUMEN diecinuevePasos=1 sumaPasosBloques=19 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A95: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==19 (1 bloque, 19 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; junto a ==11/==12/==13/==14/==15/==16/==17/==18 presentes en la
    misma salida, en orden ascendente: conteos 1+1+1+1+0+1+0+2+1=8 ≤ 23 y
    pasos 11+12+13+14+0+16+0+36+19=121 ≤ 818, sin presentarlo como si A67 ya
    emitiera el subconjunto), y la suma de los 103 sigue 1663693 con los
    34 ceros de A66 idénticos. Alcance-por-cierre rotulado como tal (no
    fan-in de cero: tiene 19 pasos, no 0) y patrón×k propios {} con k=0;
    se mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección + reproducción
    numérica) para cada bloque emitido. Nada sobre por qué tiene 19 pasos
    ese bloque ni viabilidad al «arreglarlo» (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.922s` / `ok      nucleo/cpu 0.009s`.

- A97-VEINTE-PASOS (2026-12-12; commits `325b65f` perfil,
  `f24854e` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 20 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas):
    `A97_VEINTE clave=thumb:0x676EA
    grupo=emisor: operación tabla (OpCPU 43) fuera del subconjunto en BLOQUE
    alcancePorCierre=43 sumaPasosAlcance=588 patronPropio={} kPropio=0`;
    `A97_RESUMEN veintePasos=1 sumaPasosBloques=20 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A96: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==20 (1 bloque, 20 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; junto a ==11/==12/==13/==14/==15/==16/==17/==18/==19 presentes
    en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1=9 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20=141 ≤ 818, sin presentarlo como si A67 ya
    emitiera el subconjunto), y la suma de los 103 sigue 1663693 con los
    34 ceros de A66 idénticos. Alcance-por-cierre rotulado como tal (no
    fan-in de cero: tiene 20 pasos, no 0) y patrón×k propios {} con k=0;
    se mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección + reproducción
    numérica) para cada bloque emitido. Nada sobre por qué tiene 20 pasos
    ese bloque ni viabilidad al «arreglarlo» (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.885s` / `ok      nucleo/cpu 0.009s`.

- A98-VEINTIUNO-PASOS (2026-12-12; commits `b34f4b7` perfil,
  `d21e86e` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==21` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas):
    **ningún bloque tiene 21 pasos propios en esta traza** — sin líneas
    `A98_VEINTIUNO` que emitir, sin forzar ningún bloque:
    `A98_RESUMEN veintiunoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A97: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==21 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20 presentes en la
    misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0=9 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0=141 ≤ 818, sin presentarlo como si A67 ya
    emitiera el subconjunto), y la suma de los 103 sigue 1663693 con los
    34 ceros de A66 idénticos. Se mantiene la declaración de límite del
    alcanzador de A79 (no recomputable externamente desde líneas A45;
    inspección + reproducción numérica); aquí ni siquiera hay bloque que
    la requiera. Nada sobre por qué ningún bloque tiene 21 pasos ni
    viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.023s` / `ok      nucleo/cpu 0.010s`.

- A99-VEINTIDOS-PASOS (2026-12-13; commits `549084e` perfil,
  `48aae7d` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==22` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas):
    **ningún bloque tiene 22 pasos propios en esta traza** — sin líneas
    `A99_VEINTIDOS` que emitir, sin forzar ningún bloque:
    `A99_RESUMEN veintidosPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A98: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==22 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21 presentes en la
    misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0=9 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0=141 ≤ 818, sin presentarlo como si A67 ya
    emitiera el subconjunto), y la suma de los 103 sigue 1663693 con los
    34 ceros de A66 idénticos. Se mantiene la declaración de límite del
    alcanzador de A79 (no recomputable externamente desde líneas A45;
    inspección + reproducción numérica); aquí ni siquiera hay bloque que
    la requiera. Nada sobre por qué ningún bloque tiene 22 pasos ni
    viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.888s` / `ok      nucleo/cpu 0.071s`.

- A100-VEINTITRES-PASOS (2026-12-13; commits `c50cd7e` perfil,
  `fae3cee` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==23` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —419 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 23 pasos propios en esta traza** — sin líneas
    `A100_VEINTITRES` que emitir, sin forzar ningún bloque:
    `A100_RESUMEN veintitresPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A99: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==23 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22 presentes en
    la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0=9 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0=141 ≤ 818, sin presentarlo como si
    A67 ya emitiera el subconjunto), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Se mantiene la declaración de límite del
    alcanzador de A79 (no recomputable externamente desde líneas A45;
    inspección + reproducción numérica); aquí ni siquiera hay bloque que
    la requiera. Nada sobre por qué ningún bloque tiene 23 pasos ni
    viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.790s` / `ok      nucleo/cpu 0.009s`.

- A101-VEINTICUATRO-PASOS (2026-12-13; commits `f4ed4e1` perfil,
  `5478f2d` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==24` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —420 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 24 pasos propios en esta traza** — sin líneas
    `A101_VEINTICUATRO` que emitir, sin forzar ningún bloque:
    `A101_RESUMEN veinticuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A100: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==24 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0=9 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0=141 ≤ 818, sin presentarlo como si
    A67 ya emitiera el subconjunto), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Se mantiene la declaración de límite del
    alcanzador de A79 (no recomputable externamente desde líneas A45;
    inspección + reproducción numérica); aquí ni siquiera hay bloque que
    la requiera. Nada sobre por qué ningún bloque tiene 24 pasos ni
    viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.882s` / `ok      nucleo/cpu 0.009s`.

- A102-VEINTICINCO-PASOS (2026-12-13; commits `f58ca04` perfil,
  `a645662` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==25` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —421 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 25 pasos propios en esta traza** — sin líneas
    `A102_VEINTICINCO` que emitir, sin forzar ningún bloque:
    `A102_RESUMEN veinticincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A101: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==25 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0=9 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0=141 ≤ 818, sin presentarlo como si
    A67 ya emitiera el subconjunto), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Observación de histograma recomputada en
    esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en 11..26 =
    1,1,1,1,0,1,0,2,1,1,0,0,0,0,0,1 — el histograma salta de 20 a 26 (21 a 25
    en cero; el único ==26 es `thumb:0x12F54`, grupo blx-reg según su línea
    A59), y [26-100] suma 14 bloques/677 pasos: 9+14=23 y 141+677=818, que
    cierra contra A67 de la misma salida. Es lectura en prosa de esta traza,
    sin constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 25 pasos ni viabilidad al «arreglar» bloque alguno (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.903s` / `ok      nucleo/cpu 0.009s`.

- A103-VEINTISEIS-PASOS (2026-12-13; commits `5ed6cff` perfil,
  `ab2248f` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 26 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas; método de conteo de líneas:
    solo líneas de stdout del instrumento —423 en cada corrida—, las 9
    líneas TEX1 van por stderr y quedan fuera del conteo):
    `A103_VEINTISEIS clave=thumb:0x12F54
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=1 sumaPasosAlcance=3 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene26PasosNo0_patronKDeSuBFSPropio`;
    `A103_RESUMEN veintiseisPasos=1 sumaPasosBloques=26 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A102: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==26 (1 bloque, 26 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1=10 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26=167 ≤ 818, sin presentarlo como
    si A67 ya emitiera el subconjunto), y la suma de los 103 sigue 1663693
    con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como tal
    (no fan-in de cero: tiene 26 pasos, no 0) y patrón×k propios {} con
    k=0; se mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección + reproducción
    numérica) para este bloque emitido. Nada sobre por qué ese bloque tiene
    26 pasos ni viabilidad al «arreglarlo» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.600s` / `ok      nucleo/cpu 0.009s`.

- A104-VEINTISIETE-PASOS (2026-12-13; commits `14ca859` perfil,
  `f0e9609` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 27 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas; método de conteo de líneas:
    solo líneas de stdout del instrumento —426 en cada corrida—, las 9
    líneas TEX1 van por stderr y quedan fuera del conteo):
    `A104_VEINTISIETE clave=thumb:0x1FB24
    grupo=emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE
    alcancePorCierre=63 sumaPasosAlcance=368 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene27PasosNo0_patronKDeSuBFSPropio`;
    `A104_VEINTISIETE clave=thumb:0x61714
    grupo=emisor: operación tabla (OpCPU 42) fuera del subconjunto en BLOQUE
    alcancePorCierre=1 sumaPasosAlcance=162 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene27PasosNo0_patronKDeSuBFSPropio`;
    `A104_RESUMEN veintisietePasos=2 sumaPasosBloques=54 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A103: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==27 (2 bloques, 54 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2=12 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54=221 ≤ 818, sin presentarlo
    como si A67 ya emitiera el subconjunto), y la suma de los 103 sigue
    1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado
    como tal (no fan-in de cero: tienen 27 pasos, no 0) y patrón×k propios
    {} con k=0 en ambos; se mantiene la declaración de límite del alcanzador
    de A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica) para estos bloques emitidos. Nada sobre por qué
    esos bloques tienen 27 pasos ni viabilidad al «arreglarlos» (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.806s` / `ok      nucleo/cpu 0.059s`.

- A105-VEINTIOCHO-PASOS (2026-12-13; commits `f9892d4` perfil,
  `edced17` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 28 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas; método de conteo de líneas:
    solo líneas de stdout del instrumento —430 en cada corrida—, las 9
    líneas TEX1 van por stderr y quedan fuera del conteo):
    `A105_VEINTIOCHO clave=thumb:0x60F32
    grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE
    alcancePorCierre=20 sumaPasosAlcance=844 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene28PasosNo0_patronKDeSuBFSPropio`;
    `A105_VEINTIOCHO clave=thumb:0x62142
    grupo=emisor: registro fuera del banco en BLOQUE
    alcancePorCierre=2 sumaPasosAlcance=168 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene28PasosNo0_patronKDeSuBFSPropio`;
    `A105_VEINTIOCHO clave=thumb:0x623F2
    grupo=emisor: registro fuera del banco en BLOQUE
    alcancePorCierre=14 sumaPasosAlcance=987970 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene28PasosNo0_patronKDeSuBFSPropio`;
    `A105_RESUMEN veintiochoPasos=3 sumaPasosBloques=84 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A104: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==28 (3 bloques, 84 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3=15 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84=305 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos.
    Alcance-por-cierre rotulado como tal (no fan-in de cero: tienen 28
    pasos, no 0): suma los pasos de los contaminados emisibles cuyo cierre
    BFS alcanza cada clave — los pasos propios del bloque emitido no suman
    en su alcance (conjuntos disjuntos emisibles/no-emisibles) y el alcance
    nunca se suma entre bloques ni se presenta como disjunto sin rotular;
    patrón×k propios {} con k=0 en los tres; se mantiene la declaración de
    límite del alcanzador de A79 (no recomputable externamente desde líneas
    A45; inspección + reproducción numérica) para estos bloques emitidos.
    Nada sobre por qué esos bloques tienen 28 pasos ni viabilidad al
    «arreglarlos» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.491s` / `ok      nucleo/cpu 0.009s`.

- A106-VEINTINUEVE-PASOS (2026-12-13; commits `550b065` perfil,
  `41a08d7` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==29` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —431 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 29 pasos propios en esta traza** — sin líneas
    `A106_VEINTINUEVE` que emitir, sin forzar ningún bloque:
    `A106_RESUMEN veintinuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A105: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==29 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0=15 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0=305 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 28..36 = 3,0,0,0,0,0,0,0,1 — el histograma salta
    de 28 a 36 (29 a 35 en cero; el siguiente valor tras 28 es 36, con 1
    bloque: `thumb:0x6A10E`, grupo extender según su línea A59), y [36-100]
    suma 8 bloques/513 pasos: 15+8=23 y 305+513=818, que cierra contra A67
    de la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Se mantiene la
    declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 29 pasos ni viabilidad al «arreglar» bloque alguno (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.668s` / `ok      nucleo/cpu 0.049s`.

- A107-TREINTA-PASOS (2026-12-13; commits `99b698b` perfil,
  `30db721` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==30` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —432 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 30 pasos propios en esta traza** — sin líneas
    `A107_TREINTA` que emitir, sin forzar ningún bloque:
    `A107_RESUMEN treintaPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A106: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==30 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0=15 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0=305 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 29..36 = 0,0,0,0,0,0,0,1 — el hueco 29..35 en
    cero continúa tras el 28 (el siguiente valor tras 30 también es 36, con
    1 bloque: `thumb:0x6A10E`, grupo extender según su línea A59), y
    [36-100] suma 8 bloques/513 pasos: 15+8=23 y 305+513=818, que cierra
    contra A67 de la misma salida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se mantiene
    la declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 30 pasos ni viabilidad al «arreglar» bloque alguno (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.494s` / `ok      nucleo/cpu 0.056s`.

- A108-TREINTAUN-PASOS (2026-12-13; commits `8496373` perfil,
  `0ac647f` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==31` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —433 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 31 pasos propios en esta traza** — sin líneas
    `A108_TREINTAUN` que emitir, sin forzar ningún bloque:
    `A108_RESUMEN treintaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A107: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==31 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0=15 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0=305 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 30..36 = 0,0,0,0,0,0,1 — el hueco 29..35 en
    cero continúa tras el 28 (el siguiente valor tras 31 también es 36, con
    1 bloque: `thumb:0x6A10E`, grupo extender según su línea A59), y
    [36-100] suma 8 bloques/513 pasos: 15+8=23 y 305+513=818, que cierra
    contra A67 de la misma salida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se mantiene
    la declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 31 pasos ni viabilidad al «arreglar» bloque alguno (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.978s` / `ok      nucleo/cpu 0.009s`.

- A109-TREINTADOS-PASOS (2026-12-13; commits `357c02f` perfil,
  `6a480f4` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==32` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —434 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 32 pasos propios en esta traza** — sin líneas
    `A109_TREINTADOS` que emitir, sin forzar ningún bloque:
    `A109_RESUMEN treintadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A108: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==32 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0=15 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0=305 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 31..36 = 0,0,0,0,0,1 — el hueco 29..35 en
    cero continúa tras el 28 (el siguiente valor tras 32 también es 36, con
    1 bloque: `thumb:0x6A10E`, grupo extender según su línea A59), y
    [36-100] suma 8 bloques/513 pasos: 15+8=23 y 305+513=818, que cierra
    contra A67 de la misma salida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se mantiene
    la declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 32 pasos ni viabilidad al «arreglar» bloque alguno (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.103s` / `ok      nucleo/cpu 0.009s`.

- A110-TREINTATRES-PASOS (2026-12-13; commits `0dd1b47` perfil,
  `88dedc5` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==33` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —435 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 33 pasos propios en esta traza** — sin líneas
    `A110_TREINTATRES` que emitir, sin forzar ningún bloque:
    `A110_RESUMEN treintatresPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A109: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==33 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0=15 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0=305 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 32..36 = 0,0,0,0,1 — el hueco 29..35 en
    cero continúa tras el 28 (el siguiente valor tras 33 también es 36, con
    1 bloque: `thumb:0x6A10E`, grupo extender según su línea A59), y
    [36-100] suma 8 bloques/513 pasos: 15+8=23 y 305+513=818, que cierra
    contra A67 de la misma salida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se mantiene
    la declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 33 pasos ni viabilidad al «arreglar» bloque alguno (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.491s` / `ok      nucleo/cpu 0.013s`.

- A111-TREINTACUATRO-PASOS (2026-12-13; commits `201e33e` perfil,
  `46647c4` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==34` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —436 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 34 pasos propios en esta traza** — sin líneas
    `A111_TREINTACUATRO` que emitir, sin forzar ningún bloque:
    `A111_RESUMEN treintacuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A110: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==34 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0=15 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0=305 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 33..36 = 0,0,0,1 — el hueco 29..35 en
    cero continúa tras el 28 (el siguiente valor tras 34 también es 36, con
    1 bloque: `thumb:0x6A10E`, grupo extender según su línea A59), y
    [36-100] suma 8 bloques/513 pasos: 15+8=23 y 305+513=818, que cierra
    contra A67 de la misma salida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se mantiene
    la declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 34 pasos ni viabilidad al «arreglar» bloque alguno (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.614s` / `ok      nucleo/cpu 0.085s`.

- A112-TREINTACINCO-PASOS (2026-12-13; commits `7ab6840` perfil,
  `cf10b00` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==35` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —437 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 35 pasos propios en esta traza** — sin líneas
    `A112_TREINTACINCO` que emitir, sin forzar ningún bloque:
    `A112_RESUMEN treintacincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A111: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==35 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0=15 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0=305 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 34..36 = 0,0,1 — el hueco 29..35 en
    cero continúa tras el 28 (el siguiente valor tras 35 también es 36, con
    1 bloque: `thumb:0x6A10E`, grupo extender según su línea A59), y
    [36-100] suma 8 bloques/513 pasos: 15+8=23 y 305+513=818, que cierra
    contra A67 de la misma salida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se mantiene
    la declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 35 pasos ni viabilidad al «arreglar» bloque alguno (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.483s` / `ok      nucleo/cpu 0.060s`.

- A113-TREINTASEIS-PASOS (2026-12-13; commits `5adf4c6` perfil,
  `ce076ab` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): lista de bloques con
  exactamente 36 pasos propios sobre el inventario de A59 (predicado
  exacto, sin hardcodear claves/conteos/pasos).
  - Lista literal (idéntica en las dos corridas sanas salvo TIEMPO; solo
    pares con `eqTraspasoWasm=true` cuentan, verificado en ambas; las
    103 líneas A59 y la ficha A78 idénticas; método de conteo de líneas:
    solo líneas de stdout del instrumento —439 en cada corrida—, las 9
    líneas TEX1 van por stderr y quedan fuera del conteo):
    `A113_TREINTASEIS clave=thumb:0x6A10E
    grupo=emisor: operación extender (OpCPU 50) fuera del subconjunto en BLOQUE
    alcancePorCierre=35 sumaPasosAlcance=793 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene36PasosNo0_patronKDeSuBFSPropio`;
    `A113_RESUMEN treintaseisPasos=1 sumaPasosBloques=36 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A112: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==36 (1 bloque, 36 pasos) sale
    del interior del rango [11-100] de A67 presente en la misma salida
    (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos.
    Alcance-por-cierre rotulado como tal (no fan-in de cero: tiene 36
    pasos, no 0) y patrón×k propios {} con k=0; se mantiene la declaración
    de límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica) para este bloque
    emitido. Nada sobre por qué ese bloque tiene 36 pasos ni viabilidad al
    «arreglarlo» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.928s` / `ok      nucleo/cpu 0.096s`.

- A114-TREINTASIETE-PASOS (2026-12-13; commits `aa812c2` perfil,
  `c0d7f1c` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==37` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —440 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 37 pasos propios en esta traza** — sin líneas
    `A114_TREINTASIETE` que emitir, sin forzar ningún bloque:
    `A114_RESUMEN treintasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A113: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==37 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 36..54 = 1 seguido de diecisiete ceros y un 1
    (37..53 en cero; el siguiente valor tras 37 es 54, con 1 bloque:
    `thumb:0x629D8`, grupo desplazamiento por registro según su línea A59),
    y [54-100] suma 7 bloques/477 pasos: 16+7=23 y 341+477=818, que cierra
    contra A67 de la misma salida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se mantiene
    la declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 37 pasos ni viabilidad al «arreglar» bloque alguno (decisión
    D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.801s` / `ok      nucleo/cpu 0.010s`.

- A115-TREINTAOCHO-PASOS (2026-12-13; commits `9b66be5` perfil,
  `6d428e5` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==38` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —441 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 38 pasos propios en esta traza** — sin líneas
    `A115_TREINTAOCHO` que emitir, sin forzar ningún bloque:
    `A115_RESUMEN treintaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A114: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==38 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 37..54 = diecisiete ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 38 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 38 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.450s` / `ok      nucleo/cpu 0.010s`.

- A116-TREINTINUEVE-PASOS (2026-12-13; commits `aca55bd` perfil,
  `d2b4432` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==39` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —442 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 39 pasos propios en esta traza** — sin líneas
    `A116_TREINTINUEVE` que emitir, sin forzar ningún bloque:
    `A116_RESUMEN treintinuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A115: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==39 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 38..54 = dieciséis ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 39 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 39 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.307s` / `ok      nucleo/cpu 0.010s`.

- A117-CUARENTA-PASOS (2026-12-13; commits `23dd588` perfil,
  `722866c` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==40` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —443 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 40 pasos propios en esta traza** — sin líneas
    `A117_CUARENTA` que emitir, sin forzar ningún bloque:
    `A117_RESUMEN cuarentaPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A116: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==40 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 39..54 = quince ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 40 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 40 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 4.007s` / `ok      nucleo/cpu 0.079s`.

- A118-CUARENTAUN-PASOS (2026-12-13; commits `0ace3e0` perfil,
  `79850b4` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==41` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —444 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 41 pasos propios en esta traza** — sin líneas
    `A118_CUARENTAUN` que emitir, sin forzar ningún bloque:
    `A118_RESUMEN cuarentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A117: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==41 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 40..54 = catorce ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 41 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 41 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.305s` / `ok      nucleo/cpu 0.009s`.

- A119-CUARENTADOS-PASOS (2026-12-13; commits `98472b2` perfil,
  `09effb0` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==42` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —445 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 42 pasos propios en esta traza** — sin líneas
    `A119_CUARENTADOS` que emitir, sin forzar ningún bloque:
    `A119_RESUMEN cuarentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A118: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==42 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 41..54 = trece ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 42 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 42 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.017s` / `ok      nucleo/cpu 0.009s`.

- A120-CUARENTAUN-PASOS (2026-12-13; commits `3599e5f` perfil,
  `8067f0c` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==43` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —446 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 43 pasos propios en esta traza** — sin líneas
    `A120_CUARENTAUN` que emitir, sin forzar ningún bloque:
    `A120_RESUMEN cuarentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A119: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==43 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 42..54 = doce ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 43 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 43 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.699s` / `ok      nucleo/cpu 0.079s`.

- A121-CUARENTAUNO-PASOS (2026-12-13; commits `c52b3ca` perfil,
  `074bac4` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==44` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —447 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 44 pasos propios en esta traza** — sin líneas
    `A121_CUARENTAUNO` que emitir, sin forzar ningún bloque:
    `A121_RESUMEN cuarentaunoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A120: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==44 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 43..54 = once ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 44 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 44 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.780s` / `ok      nucleo/cpu 0.072s`.

- A122-CUARENTADOS-PASOS (2026-12-13; commits `93f3dd1` perfil,
  `05471a9` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==45` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —448 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 45 pasos propios en esta traza** — sin líneas
    `A122_CUARENTADOS` que emitir, sin forzar ningún bloque:
    `A122_RESUMEN cuarentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A121: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==45 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 44..54 = diez ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 45 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 45 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.836s` / `ok      nucleo/cpu 0.010s`.

- A123-CUARENTAUN-PASOS (2026-12-13; commits `e334646` perfil,
  `54c7f88` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==46` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —449 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 46 pasos propios en esta traza** — sin líneas
    `A123_CUARENTAUN` que emitir, sin forzar ningún bloque:
    `A123_RESUMEN cuarentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A122: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==46 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 45..54 = nueve ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 46 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 46 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.305s` / `ok      nucleo/cpu 0.010s`.

- A124-CUARENTAUN-PASOS (2026-12-13; commits `03c5212` perfil,
  `9f3f479` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==47` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —450 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 47 pasos propios en esta traza** — sin líneas
    `A124_CUARENTAUN` que emitir, sin forzar ningún bloque:
    `A124_RESUMEN cuarentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A123: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==47 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 46..54 = ocho ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 47 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 47 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.740s` / `ok      nucleo/cpu 0.010s`.

- A125-CUARENTAUN-PASOS (2026-12-13; commits `8d3e06e` perfil,
  `dcf6718` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==48` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —451 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 48 pasos propios en esta traza** — sin líneas
    `A125_CUARENTAUN` que emitir, sin forzar ningún bloque:
    `A125_RESUMEN cuarentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A124: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==48 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 47..54 = siete ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 48 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 48 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.298s` / `ok      nucleo/cpu 0.009s`.

- A126-CUARENTAINUEVE-PASOS (2026-12-13; commits `e0aa303` perfil,
  `fd7229e` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==49` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —452 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 49 pasos propios en esta traza** — sin líneas
    `A126_CUARENTAINUEVE` que emitir, sin forzar ningún bloque:
    `A126_RESUMEN cuarentainuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A125: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==49 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 48..54 = seis ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 49 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 49 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.758s` / `ok      nucleo/cpu 0.009s`.

- A127-CINCUENTA-PASOS (2026-12-13; commits `790f3ad` perfil,
  `7b80093` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==50` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —453 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 50 pasos propios en esta traza** — sin líneas
    `A127_CINCUENTA` que emitir, sin forzar ningún bloque:
    `A127_RESUMEN cincuentaPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A126: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==50 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 49..54 = cinco ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 50 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 50 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.015s` / `ok      nucleo/cpu 0.009s`.

- A128-CINCUENTAUN-PASOS (2026-12-13; commits `c7204d4` perfil,
  `69bc232` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==51` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —454 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 51 pasos propios en esta traza** — sin líneas
    `A128_CINCUENTAUN` que emitir, sin forzar ningún bloque:
    `A128_RESUMEN cincuentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A127: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==51 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 50..54 = cuatro ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 51 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 51 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.809s` / `ok      nucleo/cpu 0.009s`.

- A129-CINCUENTADOS-PASOS (2026-12-13; commits `589ddeb` perfil,
  `1295d16` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==52` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —455 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 52 pasos propios en esta traza** — sin líneas
    `A129_CINCUENTADOS` que emitir, sin forzar ningún bloque:
    `A129_RESUMEN cincuentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A128: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==52 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 51..54 = tres ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 52 también
    es 54, con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 52 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.855s` / `ok      nucleo/cpu 0.010s`.

- A130-CINCUENTATRES-PASOS (2026-12-13; commits `d144c66` perfil,
  `7a370d4` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==53` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —456 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 53 pasos propios en esta traza** — sin líneas
    `A130_CINCUENTATRES` que emitir, sin forzar ningún bloque:
    `A130_RESUMEN cincuentatresPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A129: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==53 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 52..54 = dos ceros seguidos de un 1 —
    el hueco 37..53 en cero sigue al 36 (el siguiente valor tras 53 es 54,
    con 1 bloque: `thumb:0x629D8`, grupo desplazamiento por registro
    según su línea A59), y [54-100] suma 7 bloques/477 pasos: 16+7=23 y
    341+477=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de A79
    (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 53 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.977s` / `ok      nucleo/cpu 0.009s`.

- A131-CINCUENTACUATRO-PASOS (2026-12-13; commits `9882dee` perfil,
  `2517405` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==54` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —458 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **1 bloque tiene 54 pasos propios en esta traza**:
    `A131_CINCUENTACUATRO clave=thumb:0x629D8 grupo=emisor: desplazamiento
    por registro en BLOQUE (fuera del subconjunto) alcancePorCierre=41
    sumaPasosAlcance=1796219 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene54PasosNo0_patronKDeSuBFSPropio` y
    `A131_RESUMEN cincuentacuatroPasos=1 sumaPasosBloques=54 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A130: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==54 (1/54) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1=17 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54=395 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre
    rotulado como tal (no fan-in de cero: tiene 54 pasos, no 0) y patrón×k
    propios {} con k=0; se mantiene la declaración de límite del alcanzador
    de A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica) para este bloque emitido. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 53..60 = 0,1,0,0,0,0,0,1 — el hueco 37..53 en
    cero que sigue al 36 se cierra en 54 (ese único bloque es el emitido:
    `thumb:0x629D8`, grupo desplazamiento por registro según su línea A59),
    el siguiente valor tras 54 es 60, con 1 bloque (`thumb:0x60E9E`, grupo
    blx-reg según su línea A59), y [55-100] suma 6 bloques/423 pasos:
    17+6=23 y 395+423=818, que cierra contra A67 de la misma salida. Es
    lectura en prosa de esta traza, sin constante en código: el predicado
    sale solo del inventario. Nada sobre por qué ese bloque tiene 54 pasos
    ni viabilidad al «arreglarlo» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.626s` / `ok      nucleo/cpu 0.010s`.

- A132-CINCUENTACINCO-PASOS (2026-12-13; commits `30e3ea2` perfil,
  `d6b2121` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==55` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —459 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 55 pasos propios en esta traza** — sin líneas
    `A132_CINCUENTACINCO` que emitir, sin forzar ningún bloque:
    `A132_RESUMEN cincuentacincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A131: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==55 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0=17 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0=395 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 54..60 = 1,0,0,0,0,0,1 — el hueco 55..59 en
    cero sigue al 54 (el siguiente valor tras 55 es 60, con 1 bloque:
    `thumb:0x60E9E`, grupo blx-reg según su línea A59), y [56-100] suma
    6 bloques/423 pasos (el mismo conjunto que [60-100] por el hueco):
    17+6=23 y 395+423=818, que cierra contra A67 de la misma salida. Es
    lectura en prosa de esta traza, sin constante en código: el predicado
    sale solo del inventario. Se mantiene la declaración de límite del
    alcanzador de A79 (no recomputable externamente desde líneas A45;
    inspección + reproducción numérica); aquí ni siquiera hay bloque que
    la requiera. Nada sobre por qué ningún bloque tiene 55 pasos ni
    viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.204s` / `ok      nucleo/cpu 0.057s`.

- A133-CINCUENTASEIS-PASOS (2026-12-13; commits `fde1b34` perfil,
  `26f7cea` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==56` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —460 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 56 pasos propios en esta traza** — sin líneas
    `A133_CINCUENTASEIS` que emitir, sin forzar ningún bloque:
    `A133_RESUMEN cincuentaseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A132: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==56 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0=17 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0=395 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 55..60 = 0,0,0,0,0,1 — el hueco 55..59 en
    cero sigue al 54 (el siguiente valor tras 56 es 60, con 1 bloque:
    `thumb:0x60E9E`, grupo blx-reg según su línea A59), y [57-100] suma
    6 bloques/423 pasos (el mismo conjunto que [60-100] por el hueco):
    17+6=23 y 395+423=818, que cierra contra A67 de la misma salida. Es
    lectura en prosa de esta traza, sin constante en código: el predicado
    sale solo del inventario. Se mantiene la declaración de límite del
    alcanzador de A79 (no recomputable externamente desde líneas A45;
    inspección + reproducción numérica); aquí ni siquiera hay bloque que
    la requiera. Nada sobre por qué ningún bloque tiene 56 pasos ni
    viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.904s` / `ok      nucleo/cpu 0.076s`.

- A134-CINCUENTASIETE-PASOS (2026-12-13; commits `1212064` perfil,
  `4688274` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==57` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —461 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 57 pasos propios en esta traza** — sin líneas
    `A134_CINCUENTASIETE` que emitir, sin forzar ningún bloque:
    `A134_RESUMEN cincuentasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A133: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==57 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0=17 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0=395 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 56..60 = 0,0,0,0,1 — el hueco 55..59 en cero
    sigue al 54 (el siguiente valor tras 57 es 60, con 1 bloque:
    `thumb:0x60E9E`, grupo blx-reg según su línea A59), y [58-100] suma
    6 bloques/423 pasos (el mismo conjunto que [60-100] por el hueco):
    17+6=23 y 395+423=818, que cierra contra A67 de la misma salida. Es
    lectura en prosa de esta traza, sin constante en código: el predicado
    sale solo del inventario. Se mantiene la declaración de límite del
    alcanzador de A79 (no recomputable externamente desde líneas A45;
    inspección + reproducción numérica); aquí ni siquiera hay bloque que
    la requiera. Nada sobre por qué ningún bloque tiene 57 pasos ni
    viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 4.007s` / `ok      nucleo/cpu 0.010s`.

- A135-CINCUENTAOCHO-PASOS (2026-12-13; commits `8f3b3399` perfil,
  `ed7f78c4` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==58` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —462 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 58 pasos propios en esta traza** — sin líneas
    `A135_CINCUENTAOCHO` que emitir, sin forzar ningún bloque:
    `A135_RESUMEN cincuentaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A134: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==58 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0=17 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0=395 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 57..60 = 0,0,0,1 — el hueco 55..59 en cero
    sigue al 54 (el siguiente valor tras 58 es 60, con 1 bloque:
    `thumb:0x60E9E`, grupo blx-reg según su línea A59), y [59-100] suma
    6 bloques/423 pasos (el mismo conjunto que [60-100] por el hueco):
    17+6=23 y 395+423=818, que cierra contra A67 de la misma salida. Es
    lectura en prosa de esta traza, sin constante en código: el predicado
    sale solo del inventario. Se mantiene la declaración de límite del
    alcanzador de A79 (no recomputable externamente desde líneas A45;
    inspección + reproducción numérica); aquí ni siquiera hay bloque que
    la requiera. Nada sobre por qué ningún bloque tiene 58 pasos ni
    viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.226s` / `ok      nucleo/cpu 0.010s`.

- A136-CINCUENTANUEVE-PASOS (2026-12-13; commits `2e39669a` perfil,
  `040ace64` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==59` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —463 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 59 pasos propios en esta traza** — sin líneas
    `A136_CINCUENTANUEVE` que emitir, sin forzar ningún bloque:
    `A136_RESUMEN cincuentanuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A135: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==59 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0=17 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0=395 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 58..60 = 0,0,1 — el hueco 55..59 en cero que
    sigue al 54 queda cerrado por medición consecutiva en 59 (el siguiente
    valor tras 59 es 60, con 1 bloque: `thumb:0x60E9E`, grupo blx-reg según
    su línea A59; tras el 60, el siguiente es 63, con 1 bloque:
    `thumb:0x69ECA`, grupo blx-reg según su línea A59), y [60-100] suma
    6 bloques/423 pasos: 17+6=23 y 395+423=818, que cierra contra A67 de
    la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Se mantiene la
    declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 59 pasos ni viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.896s` / `ok      nucleo/cpu 0.009s`.

- A137-SESENTA-PASOS (2026-12-13; commits `7587d46b` perfil,
  `b471369e` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==60` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —465 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **1 bloque tiene 60 pasos propios en esta traza**:
    `A137_SESENTA clave=thumb:0x60E9E grupo=emisor: operación blx-reg
    (OpCPU 46) fuera del subconjunto en BLOQUE alcancePorCierre=35
    sumaPasosAlcance=1605 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene60PasosNo0_patronKDeSuBFSPropio` y
    `A137_RESUMEN sesentaPasos=1 sumaPasosBloques=60 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A136: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==60 (1/60) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1=18 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60=455 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre
    rotulado como tal (no fan-in de cero: tiene 60 pasos, no 0) y patrón×k
    propios {} con k=0; se mantiene la declaración de límite del alcanzador
    de A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica) para este bloque emitido. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 59..63 = 0,1,0,0,1 — el hueco 55..59 en cero
    que sigue al 54 queda cerrado por medición consecutiva en 59, y el 60
    es ese único bloque emitido (`thumb:0x60E9E`, grupo blx-reg según su
    línea A59); el siguiente valor tras 60 es 63, con 1 bloque
    (`thumb:0x69ECA`, grupo blx-reg según su línea A59), y [61-100] suma
    5 bloques/363 pasos: 18+5=23 y 455+363=818, que cierra contra A67 de
    la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Nada sobre por qué ese
    bloque tiene 60 pasos ni viabilidad al «arreglarlo» (decisión D5,
    fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.914s` / `ok      nucleo/cpu 0.059s`.

- A138-SESENTAUN-PASOS (2026-12-13; commits `ed51777e` perfil,
  `e35571f6` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==61` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —466 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 61 pasos propios en esta traza** — sin líneas
    `A138_SESENTAUN` que emitir, sin forzar ningún bloque:
    `A138_RESUMEN sesentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A137: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==61 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0=18 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0=455 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 60..63 = 1,0,0,1 — el hueco 61..62 en cero
    sigue al 60 (el siguiente valor tras 61 es 63, con 1 bloque:
    `thumb:0x69ECA`, grupo blx-reg según su línea A59; tras el 63, el
    siguiente es 65, con 1 bloque: `thumb:0x6A1C6`, grupo extender según
    su línea A59), y [62-100] suma 5 bloques/363 pasos (el mismo conjunto
    que [63-100] por el hueco): 18+5=23 y 455+363=818, que cierra contra
    A67 de la misma salida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección + reproducción
    numérica); aquí ni siquiera hay bloque que la requiera. Nada sobre por
    qué ningún bloque tiene 61 pasos ni viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.783s` / `ok      nucleo/cpu 0.010s`.

- A139-SESENTADOS-PASOS (2026-12-13; commits `e82fe6e1` perfil,
  `5efacd3f` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==62` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —467 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 62 pasos propios en esta traza** — sin líneas
    `A139_SESENTADOS` que emitir, sin forzar ningún bloque:
    `A139_RESUMEN sesentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A138: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==62 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0=18 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0=455 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 61..63 = 0,0,1 — el hueco 61..62 en cero que
    sigue al 60 queda cerrado por medición consecutiva en 62 (el siguiente
    valor tras 62 es 63, con 1 bloque: `thumb:0x69ECA`, grupo blx-reg según
    su línea A59; tras el 63, el siguiente es 65, con 1 bloque:
    `thumb:0x6A1C6`, grupo extender según su línea A59), y [63-100] suma
    5 bloques/363 pasos: 18+5=23 y 455+363=818, que cierra contra A67 de
    la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Se mantiene la
    declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 62 pasos ni viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.667s` / `ok      nucleo/cpu 0.009s`.

- A140-SESENTATRES-PASOS (2026-12-13; commits `0d1abee4` perfil,
  `affae46e` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==63` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —469 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **1 bloque tiene 63 pasos propios en esta traza**:
    `A140_SESENTATRES clave=thumb:0x69ECA grupo=emisor: operación blx-reg
    (OpCPU 46) fuera del subconjunto en BLOQUE alcancePorCierre=54
    sumaPasosAlcance=1662 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene63PasosNo0_patronKDeSuBFSPropio` y
    `A140_RESUMEN sesentatresPasos=1 sumaPasosBloques=63 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A139: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==63 (1/63) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1=19 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63=518 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre
    rotulado como tal (no fan-in de cero: tiene 63 pasos, no 0) y patrón×k
    propios {} con k=0; se mantiene la declaración de límite del alcanzador
    de A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica) para este bloque emitido. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 62..65 = 0,1,0,1 — el hueco 61..62 en cero que
    sigue al 60 queda cerrado por medición consecutiva en 62, y el 63 es
    ese único bloque emitido (`thumb:0x69ECA`, grupo blx-reg según su
    línea A59); el siguiente valor tras 63 es 65, con 1 bloque
    (`thumb:0x6A1C6`, grupo extender según su línea A59), y [64-100] suma
    4 bloques/300 pasos: 19+4=23 y 518+300=818, que cierra contra A67 de
    la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Nada sobre por qué ese
    bloque tiene 63 pasos ni viabilidad al «arreglarlo» (decisión D5,
    fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.721s` / `ok      nucleo/cpu 0.010s`.

- A141-SESENTACUATRO-PASOS (2026-12-13; commits `6d6057c8` perfil,
  `523db02b` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==64` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —470 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 64 pasos propios en esta traza** — sin líneas
    `A141_SESENTACUATRO` que emitir, sin forzar ningún bloque:
    `A141_RESUMEN sesentacuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A140: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==64 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0=19 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0=518 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 63..65 = 1,0,1 — el hueco 64 en cero sigue al
    63 (el siguiente valor tras 64 es 65, con 1 bloque: `thumb:0x6A1C6`,
    grupo extender según su línea A59; tras el 65, el siguiente es 70, con
    1 bloque: `thumb:0x616D0`, grupo desplazamiento por registro según su
    línea A59), y [65-100] suma 4 bloques/300 pasos: 19+4=23 y
    518+300=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 64 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.208s` / `ok      nucleo/cpu 0.009s`.

- A142-SESENTACINCO-PASOS (2026-12-13; commits `ddf88a5b` perfil,
  `9129cfdd` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==65` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —472 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **1 bloque tiene 65 pasos propios en esta traza**:
    `A142_SESENTACINCO clave=thumb:0x6A1C6 grupo=emisor: operación extender
    (OpCPU 50) fuera del subconjunto en BLOQUE alcancePorCierre=35
    sumaPasosAlcance=793 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene65PasosNo0_patronKDeSuBFSPropio` y
    `A142_RESUMEN sesentacincoPasos=1 sumaPasosBloques=65 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A141: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==65 (1/65) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1=20 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65=583 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre
    rotulado como tal (no fan-in de cero: tiene 65 pasos, no 0) y patrón×k
    propios {} con k=0; se mantiene la declaración de límite del alcanzador
    de A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica) para este bloque emitido. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 64..70 = 0,1,0,0,0,0,1 — el hueco 64 en cero
    sigue al 63, y el 65 es ese único bloque emitido (`thumb:0x6A1C6`,
    grupo extender según su línea A59); el siguiente valor tras 65 es 70,
    con 1 bloque (`thumb:0x616D0`, grupo desplazamiento por registro según
    su línea A59), y [66-100] suma 3 bloques/235 pasos: 20+3=23 y
    583+235=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Nada sobre por qué ese bloque tiene 65 pasos ni
    viabilidad al «arreglarlo» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.989s` / `ok      nucleo/cpu 0.009s`.

- A143-SESENTASEIS-PASOS (2026-12-13; commits `ed6c209c` perfil,
  `8af577cd` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==66` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —473 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 66 pasos propios en esta traza** — sin líneas
    `A143_SESENTASEIS` que emitir, sin forzar ningún bloque:
    `A143_RESUMEN sesentaseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A142: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==66 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0=20 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0=583 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 65..70 = 1,0,0,0,0,1 — el hueco 66..69 en cero
    sigue al 65 (el siguiente valor tras 66 es 70, con 1 bloque:
    `thumb:0x616D0`, grupo desplazamiento por registro según su línea A59;
    tras el 70, el siguiente es 75, con 1 bloque: `thumb:0x5FA1C`, grupo
    mul según su línea A59), y [67-100] suma 3 bloques/235 pasos (el mismo
    conjunto que [70-100] por el hueco): 20+3=23 y 583+235=818, que cierra
    contra A67 de la misma salida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección + reproducción
    numérica); aquí ni siquiera hay bloque que la requiera. Nada sobre por
    qué ningún bloque tiene 66 pasos ni viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.708s` / `ok      nucleo/cpu 0.009s`.

- A144-SESENTASIETE-PASOS (2026-12-13; commits `172da9c4` perfil,
  `67b83690` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==67` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —474 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 67 pasos propios en esta traza** — sin líneas
    `A144_SESENTASIETE` que emitir, sin forzar ningún bloque:
    `A144_RESUMEN sesentasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A143: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==67 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0=20 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0=583 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 66..70 = 0,0,0,0,1 — el hueco 66..69 en cero
    sigue al 65 (el siguiente valor tras 67 es 70, con 1 bloque:
    `thumb:0x616D0`, grupo desplazamiento por registro según su línea A59;
    tras el 70, el siguiente es 75, con 1 bloque: `thumb:0x5FA1C`, grupo
    mul según su línea A59), y [68-100] suma 3 bloques/235 pasos (el mismo
    conjunto que [70-100] por el hueco): 20+3=23 y 583+235=818, que cierra
    contra A67 de la misma salida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección + reproducción
    numérica); aquí ni siquiera hay bloque que la requiera. Nada sobre por
    qué ningún bloque tiene 67 pasos ni viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.375s` / `ok      nucleo/cpu 0.009s`.

- A145-SESENTAOCHO-PASOS (2026-12-13; commits `98714bac` perfil,
  `f4ed1524` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==68` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —475 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 68 pasos propios en esta traza** — sin líneas
    `A145_SESENTAOCHO` que emitir, sin forzar ningún bloque:
    `A145_RESUMEN sesentaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A144: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==68 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0=20 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0=583 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 67..70 = 0,0,0,1 — el hueco 66..69 en cero
    sigue al 65 (el siguiente valor tras 68 es 70, con 1 bloque:
    `thumb:0x616D0`, grupo desplazamiento por registro según su línea A59;
    tras el 70, el siguiente es 75, con 1 bloque: `thumb:0x5FA1C`, grupo
    mul según su línea A59), y [69-100] suma 3 bloques/235 pasos (el mismo
    conjunto que [70-100] por el hueco): 20+3=23 y 583+235=818, que cierra
    contra A67 de la misma salida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección + reproducción
    numérica); aquí ni siquiera hay bloque que la requiera. Nada sobre por
    qué ningún bloque tiene 68 pasos ni viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.393s` / `ok      nucleo/cpu 0.009s`.

- A146-SESENTANUEVE-PASOS (2026-12-13; commits `6e217040` perfil,
  `f5c56187` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==69` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —476 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 69 pasos propios en esta traza** — sin líneas
    `A146_SESENTANUEVE` que emitir, sin forzar ningún bloque:
    `A146_RESUMEN sesentanuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A145: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==69 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0=20 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0=583 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 68..70 = 0,0,1 — el hueco 66..69 en cero que
    sigue al 65 queda cerrado por medición consecutiva en 69 (el siguiente
    valor tras 69 es 70, con 1 bloque: `thumb:0x616D0`, grupo desplazamiento
    por registro según su línea A59; tras el 70, el siguiente es 75, con 1
    bloque: `thumb:0x5FA1C`, grupo mul según su línea A59), y [70-100] suma
    3 bloques/235 pasos: 20+3=23 y 583+235=818, que cierra contra A67 de
    la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Se mantiene la
    declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 69 pasos ni viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.436s` / `ok      nucleo/cpu 0.009s`.

- A147-SETENTA-PASOS (2026-12-13; commits `724e0487` perfil,
  `2a15289e` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==70` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —478 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **1 bloque tiene 70 pasos propios en esta traza**:
    `A147_SETENTA clave=thumb:0x616D0 grupo=emisor: desplazamiento por
    registro en BLOQUE (fuera del subconjunto) alcancePorCierre=0
    sumaPasosAlcance=0 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene70PasosNo0_patronKDeSuBFSPropio` y
    `A147_RESUMEN setentaPasos=1 sumaPasosBloques=70 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A146: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==70 (1/70) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1=21 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70=653 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre
    rotulado como tal (no fan-in de cero: tiene 70 pasos, no 0; el alcance
    medido por el camino genérico es 0) y patrón×k propios {} con k=0; se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección +
    reproducción numérica) para este bloque emitido. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 69..75 = 0,1,0,0,0,0,1 — el hueco 66..69 en
    cero que sigue al 65 queda cerrado por medición consecutiva en 69, y el
    70 es ese único bloque emitido (`thumb:0x616D0`, grupo desplazamiento
    por registro según su línea A59); el siguiente valor tras 70 es 75, con
    1 bloque (`thumb:0x5FA1C`, grupo mul según su línea A59), y [71-100]
    suma 2 bloques/165 pasos: 21+2=23 y 653+165=818, que cierra contra A67
    de la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Nada sobre por qué ese
    bloque tiene 70 pasos ni viabilidad al «arreglarlo» (decisión D5,
    fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.939s` / `ok      nucleo/cpu 0.010s`.

- A148-SETENTAUN-PASOS (2026-12-13; commits `795fd917` perfil,
  `8b0f8301` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==71` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —479 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 71 pasos propios en esta traza** — sin líneas
    `A148_SETENTAUN` que emitir, sin forzar ningún bloque:
    `A148_RESUMEN setentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A147: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==71 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0=21 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0=653 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 70..75 = 1,0,0,0,0,1 — el hueco 71..74 en cero
    sigue al 70 (el siguiente valor tras 71 es 75, con 1 bloque:
    `thumb:0x5FA1C`, grupo mul según su línea A59; tras el 75, el siguiente
    es 90, con 1 bloque: `thumb:0x600A2`, grupo blx-reg según su línea
    A59), y [72-100] suma 2 bloques/165 pasos (el mismo conjunto que
    [75-100] por el hueco): 21+2=23 y 653+165=818, que cierra contra A67
    de la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Se mantiene la
    declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 71 pasos ni viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.607s` / `ok      nucleo/cpu 0.016s`.

- A149-SETENTADOS-PASOS (2026-12-13; commits `d29a995c` perfil,
  `07d21bc3` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==72` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —480 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 72 pasos propios en esta traza** — sin líneas
    `A149_SETENTADOS` que emitir, sin forzar ningún bloque:
    `A149_RESUMEN setentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A148: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==72 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0=21 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0=653 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 71..75 = 0,0,0,0,1 — el hueco 71..74 en cero
    sigue al 70 (el siguiente valor tras 72 es 75, con 1 bloque:
    `thumb:0x5FA1C`, grupo mul según su línea A59; tras el 75, el siguiente
    es 90, con 1 bloque: `thumb:0x600A2`, grupo blx-reg según su línea
    A59), y [73-100] suma 2 bloques/165 pasos (el mismo conjunto que
    [75-100] por el hueco): 21+2=23 y 653+165=818, que cierra contra A67
    de la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Se mantiene la
    declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 72 pasos ni viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 2.500s` / `ok      nucleo/cpu 0.009s`.

- A150-SETENTATRES-PASOS (2026-12-13; commits `bf84fde9` perfil,
  `4206983d` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==73` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —481 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 73 pasos propios en esta traza** — sin líneas
    `A150_SETENTATRES` que emitir, sin forzar ningún bloque:
    `A150_RESUMEN setentatresPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A149: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==73 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0=21 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0=653 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 72..75 = 0,0,0,1 — el hueco 71..74 en cero
    sigue al 70 (el siguiente valor tras 73 es 75, con 1 bloque:
    `thumb:0x5FA1C`, grupo mul según su línea A59; tras el 75, el siguiente
    es 90, con 1 bloque: `thumb:0x600A2`, grupo blx-reg según su línea
    A59), y [74-100] suma 2 bloques/165 pasos (el mismo conjunto que
    [75-100] por el hueco): 21+2=23 y 653+165=818, que cierra contra A67
    de la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Se mantiene la
    declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 73 pasos ni viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 3.499s` / `ok      nucleo/cpu 0.075s`.

- A151-SETENTACUATRO-PASOS (2026-12-13; commits `66192450` perfil,
  `12154737` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==74` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —482 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 74 pasos propios en esta traza** — sin líneas
    `A151_SETENTACUATRO` que emitir, sin forzar ningún bloque:
    `A151_RESUMEN setentacuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A150: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==74 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0=21 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0=653 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 73..75 = 0,0,1 — el hueco 71..74 en cero que
    sigue al 70 queda cerrado por medición consecutiva en 74 (el siguiente
    valor tras 74 es 75, con 1 bloque: `thumb:0x5FA1C`, grupo mul según su
    línea A59; tras el 75, el siguiente es 90, con 1 bloque:
    `thumb:0x600A2`, grupo blx-reg según su línea A59), y [75-100] suma
    2 bloques/165 pasos: 21+2=23 y 653+165=818, que cierra contra A67 de
    la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Se mantiene la
    declaración de límite del alcanzador de A79 (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué ningún
    bloque tiene 74 pasos ni viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.784s` / `ok      nucleo/cpu 0.008s`.

- A152-SETENTACINCO-PASOS (2026-12-13; commits `6b2940ff` perfil,
  `09e18c2d` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==75` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —484 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **1 bloque tiene 75 pasos propios en esta traza**:
    `A152_SETENTACINCO clave=thumb:0x5FA1C grupo=emisor: operación mul
    (OpCPU 21) fuera del subconjunto en BLOQUE alcancePorCierre=0
    sumaPasosAlcance=0 patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene75PasosNo0_patronKDeSuBFSPropio` y
    `A152_RESUMEN setentacincoPasos=1 sumaPasosBloques=75 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A151: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==75 (1/75) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre
    rotulado como tal (no fan-in de cero: tiene 75 pasos, no 0; el alcance
    medido por el camino genérico es 0) y patrón×k propios {} con k=0; se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección +
    reproducción numérica) para este bloque emitido. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 74..90 = 0,1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 —
    el hueco 71..74 en cero que sigue al 70 queda cerrado por medición
    consecutiva en 74, y el 75 es ese único bloque emitido
    (`thumb:0x5FA1C`, grupo mul según su línea A59); el siguiente valor
    tras 75 es 90, con 1 bloque (`thumb:0x600A2`, grupo blx-reg según su
    línea A59), y [76-100] suma 1 bloque/90 pasos: 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Nada sobre por qué ese bloque tiene 75 pasos ni
    viabilidad al «arreglarlo» (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.933s` / `ok      nucleo/cpu 0.010s`.

- A153-SETENTASEIS-PASOS (2026-12-13; commits `159cf523` perfil,
  `e99b94ab` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==76` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —485 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 76 pasos propios en esta traza** — sin líneas
    `A153_SETENTASEIS` que emitir, sin forzar ningún bloque:
    `A153_RESUMEN setentaseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A152: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==76 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 75..90 = 1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — el
    hueco 76..89 en cero sigue al 75 (el siguiente valor tras 76 es 90, con
    1 bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [77-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 76 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.916s` / `ok      nucleo/cpu 0.009s`.

- A154-SETENTASIETE-PASOS (2026-12-13; commits `fd81a49c` perfil,
  `7502acfa` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==77` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —486 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 77 pasos propios en esta traza** — sin líneas
    `A154_SETENTASIETE` que emitir, sin forzar ningún bloque:
    `A154_RESUMEN setentasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A153: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==77 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 76..90 = 0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — el
    hueco 76..89 en cero sigue al 75 (el siguiente valor tras 77 es 90, con
    1 bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [78-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 77 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.054s` / `ok      nucleo/cpu 0.013s`.

- A155-SETENTAOCHO-PASOS (2026-12-13; commits `c5e49026` perfil,
  `a76ae3bd` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==78` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —487 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 78 pasos propios en esta traza** — sin líneas
    `A155_SETENTAOCHO` que emitir, sin forzar ningún bloque:
    `A155_RESUMEN setentaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A154: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==78 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 77..90 = 0,0,0,0,0,0,0,0,0,0,0,0,0,1 — el
    hueco 76..89 en cero sigue al 75 (el siguiente valor tras 78 es 90, con
    1 bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [79-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 78 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.068s` / `ok      nucleo/cpu 0.015s`.

- A156-SETENTANUEVE-PASOS (2026-12-13; commits `625aa529` perfil,
  `d6bac2e2` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==79` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —488 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 79 pasos propios en esta traza** — sin líneas
    `A156_SETENTANUEVE` que emitir, sin forzar ningún bloque:
    `A156_RESUMEN setentanuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A155: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==79 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 78..90 = 0,0,0,0,0,0,0,0,0,0,0,0,1 — el hueco
    76..89 en cero sigue al 75 (el siguiente valor tras 79 es 90, con 1
    bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [80-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 79 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.920s` / `ok      nucleo/cpu 0.009s`.

- A157-OCHENTA-PASOS (2026-12-13; commits `8eb2685f` perfil,
  `0e2d359e` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==80` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —489 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 80 pasos propios en esta traza** — sin líneas
    `A157_OCHENTA` que emitir, sin forzar ningún bloque:
    `A157_RESUMEN ochentaPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A156: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==80 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 79..90 = 0,0,0,0,0,0,0,0,0,0,0,1 — el hueco
    76..89 en cero sigue al 75 (el siguiente valor tras 80 es 90, con 1
    bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [81-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 80 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.907s` / `ok      nucleo/cpu 0.010s`.

- A158-OCHENTAUN-PASOS (2026-12-13; commits `0918f327` perfil,
  `96e41c32` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==81` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —490 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 81 pasos propios en esta traza** — sin líneas
    `A158_OCHENTAUN` que emitir, sin forzar ningún bloque:
    `A158_RESUMEN ochentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A157: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==81 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 80..90 = 0,0,0,0,0,0,0,0,0,0,1 — el hueco
    76..89 en cero sigue al 75 (el siguiente valor tras 81 es 90, con 1
    bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [82-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 81 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.965s` / `ok      nucleo/cpu 0.011s`.

- A159-OCHENTADOS-PASOS (2026-12-13; commits `ecac12e2` perfil,
  `b2c3195d` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==82` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —491 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 82 pasos propios en esta traza** — sin líneas
    `A159_OCHENTADOS` que emitir, sin forzar ningún bloque:
    `A159_RESUMEN ochentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A158: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==82 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 81..90 = 0,0,0,0,0,0,0,0,0,1 — el hueco
    76..89 en cero sigue al 75 (el siguiente valor tras 82 es 90, con 1
    bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [83-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 82 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.958s` / `ok      nucleo/cpu 0.010s`.

- A160-OCHENTATRES-PASOS (2026-12-13; commits `522a1e2c` perfil,
  `aae63f02` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==83` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —492 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 83 pasos propios en esta traza** — sin líneas
    `A160_OCHENTATRES` que emitir, sin forzar ningún bloque:
    `A160_RESUMEN ochentatresPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A159: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==83 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 82..90 = 0,0,0,0,0,0,0,0,1 — el hueco
    76..89 en cero sigue al 75 (el siguiente valor tras 83 es 90, con 1
    bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [84-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 83 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.965s` / `ok      nucleo/cpu 0.010s`.

- A161-OCHENTACUATRO-PASOS (2026-12-13; commits `57cba07f` perfil,
  `4c029cc6` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==84` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —493 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 84 pasos propios en esta traza** — sin líneas
    `A161_OCHENTACUATRO` que emitir, sin forzar ningún bloque:
    `A161_RESUMEN ochentacuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A160: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==84 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 83..90 = 0,0,0,0,0,0,0,1 — el hueco
    76..89 en cero sigue al 75 (el siguiente valor tras 84 es 90, con 1
    bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [85-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 84 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.968s` / `ok      nucleo/cpu 0.009s`.

- A162-OCHENTACINCO-PASOS (2026-12-13; commits `865fcf0f` perfil,
  `fc237e4a` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==85` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —494 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 85 pasos propios en esta traza** — sin líneas
    `A162_OCHENTACINCO` que emitir, sin forzar ningún bloque:
    `A162_RESUMEN ochentacincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A161: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==85 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 84..90 = 0,0,0,0,0,0,1 — el hueco
    76..89 en cero sigue al 75 (el siguiente valor tras 85 es 90, con 1
    bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [86-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 85 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.900s` / `ok      nucleo/cpu 0.009s`.

- A163-OCHENTASEIS-PASOS (2026-12-13; commits `8f2cc082` perfil,
  `a4b18df6` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==86` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —495 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 86 pasos propios en esta traza** — sin líneas
    `A163_OCHENTASEIS` que emitir, sin forzar ningún bloque:
    `A163_RESUMEN ochentaseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A162: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==86 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 85..90 = 0,0,0,0,0,1 — el hueco
    76..89 en cero sigue al 75 (el siguiente valor tras 86 es 90, con 1
    bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [87-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 86 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.902s` / `ok      nucleo/cpu 0.009s`.

- A164-OCHENTASIETE-PASOS (2026-12-13; commits `ab2b5333` perfil,
  `41f03c19` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==87` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —496 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 87 pasos propios en esta traza** — sin líneas
    `A164_OCHENTASIETE` que emitir, sin forzar ningún bloque:
    `A164_RESUMEN ochentasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A163: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==87 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 86..90 = 0,0,0,0,1 — el hueco
    76..89 en cero sigue al 75 (el siguiente valor tras 87 es 90, con 1
    bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [88-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 87 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.994s` / `ok      nucleo/cpu 0.011s`.

- A165-OCHENTAOCHO-PASOS (2026-12-13; commits `25ade43a` perfil,
  `dcd0cc62` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==88` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —497 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 88 pasos propios en esta traza** — sin líneas
    `A165_OCHENTAOCHO` que emitir, sin forzar ningún bloque:
    `A165_RESUMEN ochentaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A164: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==88 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 87..90 = 0,0,0,1 — el hueco
    76..89 en cero sigue al 75 (el siguiente valor tras 88 es 90, con 1
    bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [89-100] suma 1 bloque/90
    pasos (el mismo conjunto que [90-100] por el hueco): 22+1=23 y
    728+90=818, que cierra contra A67 de la misma salida. Es lectura en
    prosa de esta traza, sin constante en código: el predicado sale solo
    del inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 88 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.958s` / `ok      nucleo/cpu 0.010s`.

- A166-OCHENTANUEVE-PASOS (2026-12-13; commits `5c9b3934` perfil,
  `9900b226` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==89` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —498 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 89 pasos propios en esta traza** — sin líneas
    `A166_OCHENTANUEVE` que emitir, sin forzar ningún bloque:
    `A166_RESUMEN ochentanuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A165: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==89 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0=22 ≤ 23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0=728 ≤ 818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 88..90 = 0,0,1 — el hueco
    76..89 en cero sigue al 75 (el siguiente valor tras 89 es 90, con 1
    bloque: `thumb:0x600A2`, grupo blx-reg según su línea A59 — el último
    valor del rango [11-100] en esta traza), y [90-100] suma 1 bloque/90
    pasos: 22+1=23 y 728+90=818, que cierra contra A67 de la misma salida.
    Es lectura en prosa de esta traza, sin constante en código: el
    predicado sale solo del inventario. Se mantiene la declaración de
    límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica); aquí ni siquiera hay
    bloque que la requiera. Nada sobre por qué ningún bloque tiene 89
    pasos ni viabilidad al «arreglar» bloque alguno (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.918s` / `ok      nucleo/cpu 0.009s`.

- A167-NOVENTA-PASOS (2026-12-13; commits `c5e676ea` perfil,
  `ead73e1b` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==90` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —500 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **hay 1 bloque con 90 pasos propios en esta traza**:
    `A167_NOVENTA clave=thumb:0x600A2 grupo=emisor: operación blx-reg (OpCPU 46)
    fuera del subconjunto en BLOQUE alcancePorCierre=1 sumaPasosAlcance=45
    patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene90PasosNo0_patronKDeSuBFSPropio` y
    `A167_RESUMEN noventaPasos=1 sumaPasosBloques=90 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A166: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==90 (1/90) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90=818, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre
    rotulado como tal (no fan-in de cero: tiene 90 pasos, no 0; el alcance
    medido por el camino genérico es 1, con suma de pasos del alcance 45)
    y patrón×k propios {} con k=0; se mantiene la declaración de límite
    del alcanzador de A79 (no recomputable externamente desde líneas A45;
    inspección + reproducción numérica) para este bloque emitido.
    Observación de histograma recomputada en esta corrida desde sus 103
    líneas `A59_BLOQUE`: conteos en 89..100 = 0,1,0,0,0,0,0,0,0,0,0,0 — el
    hueco 76..89 en cero que sigue al 75 queda cerrado por medición
    consecutiva en 89, y el 90 es ese único bloque emitido aquí:
    `thumb:0x600A2`, grupo blx-reg según su línea A59 (el último valor del
    rango [11-100] en esta traza); el siguiente valor tras 90 es 108, con
    1 bloque: `thumb:0x5FD62`, grupo blx-reg según su línea A59 (fuera ya
    del rango [11-100]), y [91-100] suma 0 bloques/0 pasos: la cadena
    ==11..==90 suma 23 bloques y 818 pasos, que cierra exacta contra A67 de
    la misma salida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Nada sobre por qué solo
    este bloque tiene 90 pasos ni viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.956s` / `ok      nucleo/cpu 0.009s`.

- A168-NOVENTAYUN-PASOS (2026-12-13; commits `8d60cc6a` perfil,
  `37eb22d5` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==91` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —501 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 91 pasos propios en esta traza** — sin líneas
    `A168_NOVENTAYUN` que emitir, sin forzar ningún bloque:
    `A168_RESUMEN noventayunPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A167: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==91 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Observación de histograma recomputada en
    esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en 90..108 =
    1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia 91..100 en cero
    sigue al 90 único (el siguiente valor tras 91 — y tras 90 — es 108, con
    1 bloque: `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya
    del rango [11-100]), y [92-100] suma 0 bloques/0 pasos: la cadena
    ==11..==91 sigue sumando 23 bloques y 818 pasos, que cierra exacta
    contra A67 de la misma salida (el 90, último valor del rango en esta
    traza, sigue siendo todo el resto tras el 75). Es lectura en prosa de
    esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 91 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.888s` / `ok      nucleo/cpu 0.009s`.

- A169-NOVENTADOS-PASOS (2026-12-13; commits `5e51536e` perfil,
  `ff0b0292` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==92` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —502 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 92 pasos propios en esta traza** — sin líneas
    `A169_NOVENTADOS` que emitir, sin forzar ningún bloque:
    `A169_RESUMEN noventadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A168: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==92 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Observación de histograma recomputada en
    esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en 91..108 =
    0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia 91..100 en cero
    sigue al 90 único (el siguiente valor tras 92 — y tras 90 — es 108, con
    1 bloque: `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya
    del rango [11-100]), y [93-100] suma 0 bloques/0 pasos: la cadena
    ==11..==92 sigue sumando 23 bloques y 818 pasos, que cierra exacta
    contra A67 de la misma salida (el 90, último valor del rango en esta
    traza, sigue siendo todo el resto tras el 75). Es lectura en prosa de
    esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 92 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.030s` / `ok      nucleo/cpu 0.013s`.

- A170-NOVENTATRES-PASOS (2026-12-13; commits `8604ce24` perfil,
  `3217b2b1` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==93` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —503 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 93 pasos propios en esta traza** — sin líneas
    `A170_NOVENTATRES` que emitir, sin forzar ningún bloque:
    `A170_RESUMEN noventatresPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A169: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==93 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Observación de histograma recomputada en
    esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en 92..108 =
    0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia 91..100 en cero
    sigue al 90 único (el siguiente valor tras 93 — y tras 90 — es 108, con
    1 bloque: `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya
    del rango [11-100]), y [94-100] suma 0 bloques/0 pasos: la cadena
    ==11..==93 sigue sumando 23 bloques y 818 pasos, que cierra exacta
    contra A67 de la misma salida (el 90, último valor del rango en esta
    traza, sigue siendo todo el resto tras el 75). Es lectura en prosa de
    esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 93 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.030s` / `ok      nucleo/cpu 0.011s`.

- A171-NOVENTACUATRO-PASOS (2026-12-13; commits `e21b0434` perfil,
  `d298816c` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==94` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —504 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 94 pasos propios en esta traza** — sin líneas
    `A171_NOVENTACUATRO` que emitir, sin forzar ningún bloque:
    `A171_RESUMEN noventacuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A170: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==94 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Observación de histograma recomputada en
    esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en 93..108 =
    0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia 91..100 en cero
    sigue al 90 único (el siguiente valor tras 94 — y tras 90 — es 108, con
    1 bloque: `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya
    del rango [11-100]), y [95-100] suma 0 bloques/0 pasos: la cadena
    ==11..==94 sigue sumando 23 bloques y 818 pasos, que cierra exacta
    contra A67 de la misma salida (el 90, último valor del rango en esta
    traza, sigue siendo todo el resto tras el 75). Es lectura en prosa de
    esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 94 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.211s` / `ok      nucleo/cpu 0.011s`.

- A172-NOVENTACINCO-PASOS (2026-12-13; commits `932469a5` perfil,
  `b2997956` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==95` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —505 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 95 pasos propios en esta traza** — sin líneas
    `A172_NOVENTACINCO` que emitir, sin forzar ningún bloque:
    `A172_RESUMEN noventacincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A171: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==95 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Observación de histograma recomputada en
    esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en 94..108 =
    0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia 91..100 en cero
    sigue al 90 único (el siguiente valor tras 95 — y tras 90 — es 108, con
    1 bloque: `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya
    del rango [11-100]), y [96-100] suma 0 bloques/0 pasos: la cadena
    ==11..==95 sigue sumando 23 bloques y 818 pasos, que cierra exacta
    contra A67 de la misma salida (el 90, último valor del rango en esta
    traza, sigue siendo todo el resto tras el 75). Es lectura en prosa de
    esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 95 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.038s` / `ok      nucleo/cpu 0.010s`.

- A173-NOVENTISEIS-PASOS (2026-12-13; commits `d16bcb31` perfil,
  `360c2171` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==96` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —506 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 96 pasos propios en esta traza** — sin líneas
    `A173_NOVENTISEIS` que emitir, sin forzar ningún bloque:
    `A173_RESUMEN noventiseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A172: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==96 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Observación de histograma recomputada en
    esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en 95..108 =
    0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia 91..100 en cero
    sigue al 90 único (el siguiente valor tras 96 — y tras 90 — es 108, con
    1 bloque: `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya
    del rango [11-100]), y [97-100] suma 0 bloques/0 pasos: la cadena
    ==11..==96 sigue sumando 23 bloques y 818 pasos, que cierra exacta
    contra A67 de la misma salida (el 90, último valor del rango en esta
    traza, sigue siendo todo el resto tras el 75). Es lectura en prosa de
    esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 96 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.991s` / `ok      nucleo/cpu 0.011s`.

- A174-NOVENTASIETE-PASOS (2026-12-13; commits `d70c6860` perfil,
  `ea0b8573` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==97` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —507 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 97 pasos propios en esta traza** — sin líneas
    `A174_NOVENTASIETE` que emitir, sin forzar ningún bloque:
    `A174_RESUMEN noventasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A173: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==97 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Observación de histograma recomputada en
    esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en 96..108 =
    0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia 91..100 en cero
    sigue al 90 único (el siguiente valor tras 97 — y tras 90 — es 108, con
    1 bloque: `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya
    del rango [11-100]), y [98-100] suma 0 bloques/0 pasos: la cadena
    ==11..==97 sigue sumando 23 bloques y 818 pasos, que cierra exacta
    contra A67 de la misma salida (el 90, último valor del rango en esta
    traza, sigue siendo todo el resto tras el 75). Es lectura en prosa de
    esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 97 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.901s` / `ok      nucleo/cpu 0.009s`.

- A175-NOVENTAOCHO-PASOS (2026-12-13; commits `00f4700a` perfil,
  `966c1aec` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==98` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —508 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 98 pasos propios en esta traza** — sin líneas
    `A175_NOVENTAOCHO` que emitir, sin forzar ningún bloque:
    `A175_RESUMEN noventaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A174: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==98 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Observación de histograma recomputada en
    esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en 97..108 =
    0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia 91..100 en cero
    sigue al 90 único (el siguiente valor tras 98 — y tras 90 — es 108, con
    1 bloque: `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya
    del rango [11-100]), y [99-100] suma 0 bloques/0 pasos: la cadena
    ==11..==98 sigue sumando 23 bloques y 818 pasos, que cierra exacta
    contra A67 de la misma salida (el 90, último valor del rango en esta
    traza, sigue siendo todo el resto tras el 75). Es lectura en prosa de
    esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 98 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.969s` / `ok      nucleo/cpu 0.010s`.

- A176-NOVENTANUEVE-PASOS (2026-12-13; commits `a630c689` perfil,
  `8d23164a` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==99` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —509 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 99 pasos propios en esta traza** — sin líneas
    `A176_NOVENTANUEVE` que emitir, sin forzar ningún bloque:
    `A176_RESUMEN noventanuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A175: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==99 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Observación de histograma recomputada en
    esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en 98..108 =
    0,0,0,0,0,0,0,0,0,0,1 — la ausencia 91..100 en cero
    sigue al 90 único (el siguiente valor tras 99 — y tras 90 — es 108, con
    1 bloque: `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya
    del rango [11-100]), y [100-100] suma 0 bloques/0 pasos: la cadena
    ==11..==99 sigue sumando 23 bloques y 818 pasos, que cierra exacta
    contra A67 de la misma salida (el 90, último valor del rango en esta
    traza, sigue siendo todo el resto tras el 75). Es lectura en prosa de
    esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 99 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.034s` / `ok      nucleo/cpu 0.010s`.

- A177-CIEN-PASOS (2026-12-13; commits `029d0ef0` perfil,
  `aab98d50` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==100` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos).
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —510 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 100 pasos propios en esta traza** — sin líneas
    `A177_CIEN` que emitir, sin forzar ningún bloque:
    `A177_RESUMEN cienPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A176: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==100 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango), y la suma de los 103 sigue 1663693 con
    los 34 ceros de A66 idénticos. Observación de histograma recomputada en
    esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en 99..108 =
    0,0,0,0,0,0,0,0,0,1 — la ausencia 91..100 en cero
    sigue al 90 único (el siguiente valor tras 100 — y tras 90 — es 108, con
    1 bloque: `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya
    del rango [11-100]): la cadena ==11..==100, con sus 90 valores
    consecutivos medidos por predicado, sigue sumando 23 bloques y 818
    pasos, que cierra exacta contra A67 de la misma salida (hecho
    aritmético de la cadena; el 90, último valor presente del rango en esta
    traza, sigue siendo todo el resto tras el 75). Es lectura en prosa de
    esta traza, sin constante en código: el predicado sale solo del
    inventario. Se mantiene la declaración de límite del alcanzador de
    A79 (no recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 100 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.933s` / `ok      nucleo/cpu 0.009s`.

- A178-CIENTOUN-PASOS (2026-12-13; commits `82d06433` perfil,
  `fdecf3a0` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==101` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==101 queda fuera del rango [11-100] de A67;
  la reconciliación sigue siendo contra ese rango presente en la misma
  salida (91 términos), declarando que la cadena ya igualaba el rango
  en ==90.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —511 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 101 pasos propios en esta traza** — sin líneas
    `A178_CIENTOUN` que emitir, sin forzar ningún bloque:
    `A178_RESUMEN cientounPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A177: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==101 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango, y ==101 queda fuera de él), y la suma de
    los 103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 100..108 =
    0,0,0,0,0,0,0,0,1 — la ausencia 101..107 en cero sigue al 90 único
    (que sigue siendo el último valor presente del rango [11-100]); el
    siguiente valor presente tras 101 — y tras 90 — es 108, con 1 bloque:
    `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya del rango
    [11-100]: la cadena ==11..==101, con sus 91 valores consecutivos
    medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
    exacta contra A67 de la misma salida (hecho aritmético de la cadena; el
    90 sigue siendo todo el resto tras el 75 y ==101 no aporta al rango).
    Es lectura en prosa de esta traza, sin constante en código: el
    predicado sale solo del inventario. Se mantiene la declaración de
    límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica); aquí ni siquiera hay
    bloque que la requiera. Nada sobre por qué ningún bloque tiene 101
    pasos ni viabilidad al «arreglar» bloque alguno (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.932s` / `ok      nucleo/cpu 0.009s`.

- A179-CIENTODOS-PASOS (2026-12-13; commits `3f21345f` perfil,
  `02c94e14` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==102` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==102 queda fuera del rango [11-100] de
  A67; la reconciliación sigue siendo contra ese rango presente en la
  misma salida (92 términos), declarando que la cadena ya igualaba el
  rango en ==90.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —512 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 102 pasos propios en esta traza** — sin líneas
    `A179_CIENTODOS` que emitir, sin forzar ningún bloque:
    `A179_RESUMEN cientodosPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A178: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==102 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango, y ==102 queda fuera de él), y la suma de
    los 103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 101..108 =
    0,0,0,0,0,0,0,1 — la ausencia 101..107 en cero sigue al 90 único
    (que sigue siendo el último valor presente del rango [11-100]); el
    siguiente valor presente tras 102 — y tras 90 — es 108, con 1 bloque:
    `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya del rango
    [11-100]: la cadena ==11..==102, con sus 92 valores consecutivos
    medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
    exacta contra A67 de la misma salida (hecho aritmético de la cadena; el
    90 sigue siendo todo el resto tras el 75 y ==102 no aporta al rango).
    Es lectura en prosa de esta traza, sin constante en código: el
    predicado sale solo del inventario. Se mantiene la declaración de
    límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica); aquí ni siquiera hay
    bloque que la requiera. Nada sobre por qué ningún bloque tiene 102
    pasos ni viabilidad al «arreglar» bloque alguno (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.954s` / `ok      nucleo/cpu 0.009s`.

- A180-CIENTOTRES-PASOS (2026-12-13; commits `938e2a7b` perfil,
  `9831ac95` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==103` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==103 queda fuera del rango [11-100] de
  A67; la reconciliación sigue siendo contra ese rango presente en la
  misma salida (93 términos), declarando que la cadena ya igualaba el
  rango en ==90.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —513 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 103 pasos propios en esta traza** — sin líneas
    `A180_CIENTOTRES` que emitir, sin forzar ningún bloque:
    `A180_RESUMEN cientotresPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A179: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==103 (0/0) sale del interior
    del rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango, y ==103 queda fuera de él), y la suma de
    los 103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 102..108 =
    0,0,0,0,0,0,1 — la ausencia 101..107 en cero sigue al 90 único
    (que sigue siendo el último valor presente del rango [11-100]); el
    siguiente valor presente tras 103 — y tras 90 — es 108, con 1 bloque:
    `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya del rango
    [11-100]: la cadena ==11..==103, con sus 93 valores consecutivos
    medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
    exacta contra A67 de la misma salida (hecho aritmético de la cadena; el
    90 sigue siendo todo el resto tras el 75 y ==103 no aporta al rango).
    Es lectura en prosa de esta traza, sin constante en código: el
    predicado sale solo del inventario. Se mantiene la declaración de
    límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica); aquí ni siquiera hay
    bloque que la requiera. Nada sobre por qué ningún bloque tiene 103
    pasos ni viabilidad al «arreglar» bloque alguno (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.876s` / `ok      nucleo/cpu 0.009s`.

- A181-CIENTOCUATRO-PASOS (2026-12-13; commits `2b810778` perfil,
  `6f896197` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==104` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==104 queda fuera del rango [11-100] de
  A67; la reconciliación sigue siendo contra ese rango presente en la
  misma salida (94 términos), declarando que la cadena ya igualaba el
  rango en ==90.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —514 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 104 pasos propios en esta traza** — sin líneas
    `A181_CIENTOCUATRO` que emitir, sin forzar ningún bloque:
    `A181_RESUMEN cientocuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A180: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==104 (0/0) se reconcilia contra
    el rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango, y ==104 queda fuera de él), y la suma de
    los 103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 103..108 =
    0,0,0,0,0,1 — la ausencia 101..107 en cero sigue al 90 único
    (que sigue siendo el último valor presente del rango [11-100]); el
    siguiente valor presente tras 104 — y tras 90 — es 108, con 1 bloque:
    `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya del rango
    [11-100]: la cadena ==11..==104, con sus 94 valores consecutivos
    medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
    exacta contra A67 de la misma salida (hecho aritmético de la cadena; el
    90 sigue siendo todo el resto tras el 75 y ==104 no aporta al rango).
    Es lectura en prosa de esta traza, sin constante en código: el
    predicado sale solo del inventario. Se mantiene la declaración de
    límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica); aquí ni siquiera hay
    bloque que la requiera. Nada sobre por qué ningún bloque tiene 104
    pasos ni viabilidad al «arreglar» bloque alguno (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.366s` / `ok      nucleo/cpu 0.011s`.

- A182-CIENTOCINCO-PASOS (2026-12-13; commits `026a5d10` perfil,
  `f9d64124` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==105` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==105 queda fuera del rango [11-100] de
  A67; la reconciliación sigue siendo contra ese rango presente en la
  misma salida (95 términos), declarando que la cadena ya igualaba el
  rango en ==90.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —515 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 105 pasos propios en esta traza** — sin líneas
    `A182_CIENTOCINCO` que emitir, sin forzar ningún bloque:
    `A182_RESUMEN cientocincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A181: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==105 (0/0) se reconcilia contra
    el rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango, y ==105 queda fuera de él), y la suma de
    los 103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 104..108 =
    0,0,0,0,1 — la ausencia 101..107 en cero sigue al 90 único
    (que sigue siendo el último valor presente del rango [11-100]); el
    siguiente valor presente tras 105 — y tras 90 — es 108, con 1 bloque:
    `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya del rango
    [11-100]: la cadena ==11..==105, con sus 95 valores consecutivos
    medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
    exacta contra A67 de la misma salida (hecho aritmético de la cadena; el
    90 sigue siendo todo el resto tras el 75 y ==105 no aporta al rango).
    Es lectura en prosa de esta traza, sin constante en código: el
    predicado sale solo del inventario. Se mantiene la declaración de
    límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica); aquí ni siquiera hay
    bloque que la requiera. Nada sobre por qué ningún bloque tiene 105
    pasos ni viabilidad al «arreglar» bloque alguno (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.561s` / `ok      nucleo/cpu 0.009s`.

- A183-CIENTOSEIS-PASOS (2026-12-13; commits `f90b2a89` perfil,
  `4986d6dc` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==106` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==106 queda fuera del rango [11-100] de
  A67; la reconciliación sigue siendo contra ese rango presente en la
  misma salida (96 términos), declarando que la cadena ya igualaba el
  rango en ==90.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —516 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 106 pasos propios en esta traza** — sin líneas
    `A183_CIENTOSEIS` que emitir, sin forzar ningún bloque:
    `A183_RESUMEN cientoseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A182: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==106 (0/0) se reconcilia contra
    el rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango, y ==106 queda fuera de él), y la suma de
    los 103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 105..108 =
    0,0,0,1 — la ausencia 101..107 en cero sigue al 90 único
    (que sigue siendo el último valor presente del rango [11-100]); el
    siguiente valor presente tras 106 — y tras 90 — es 108, con 1 bloque:
    `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya del rango
    [11-100]: la cadena ==11..==106, con sus 96 valores consecutivos
    medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
    exacta contra A67 de la misma salida (hecho aritmético de la cadena; el
    90 sigue siendo todo el resto tras el 75 y ==106 no aporta al rango).
    Es lectura en prosa de esta traza, sin constante en código: el
    predicado sale solo del inventario. Se mantiene la declaración de
    límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica); aquí ni siquiera hay
    bloque que la requiera. Nada sobre por qué ningún bloque tiene 106
    pasos ni viabilidad al «arreglar» bloque alguno (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.132s` / `ok      nucleo/cpu 0.009s`.

- A184-CIENTOSIETE-PASOS (2026-12-13; commits `67464f1b` perfil,
  `a4aca769` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==107` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==107 queda fuera del rango [11-100] de
  A67; la reconciliación sigue siendo contra ese rango presente en la
  misma salida (97 términos), declarando que la cadena ya igualaba el
  rango en ==90.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —517 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 107 pasos propios en esta traza** — sin líneas
    `A184_CIENTOSIETE` que emitir, sin forzar ningún bloque:
    `A184_RESUMEN cientosietePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
  - Lectura acotada a esta traza/modelo (sin afirmar viabilidad), con la
    cita acotada de A59–A183: lo fuerte es la agregación sobre las
    líneas/cierres emitidos de esta corrida; los flags internos no son
    guardas independientes. El subconjunto ==107 (0/0) se reconcilia contra
    el rango [11-100] de A67 presente en la misma salida (23/818; junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=23 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=818, sin
    presentarlo como si A67 ya emitiera el subconjunto; la cadena
    ==11..==90 ya iguala el rango, y ==107 queda fuera de él), y la suma de
    los 103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 106..108 =
    0,0,1 — la ausencia 101..107 en cero sigue al 90 único
    (que sigue siendo el último valor presente del rango [11-100]); el
    siguiente valor presente tras 107 — y tras 90 — es 108, con 1 bloque:
    `thumb:0x5FD62`, grupo blx-reg según su línea A59, fuera ya del rango
    [11-100]: la cadena ==11..==107, con sus 97 valores consecutivos
    medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
    exacta contra A67 de la misma salida (hecho aritmético de la cadena; el
    90 sigue siendo todo el resto tras el 75 y ==107 no aporta al rango).
    Es lectura en prosa de esta traza, sin constante en código: el
    predicado sale solo del inventario. Se mantiene la declaración de
    límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica); aquí ni siquiera hay
    bloque que la requiera. Nada sobre por qué ningún bloque tiene 107
    pasos ni viabilidad al «arreglar» bloque alguno (decisión D5, fuera de
    alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.017s` / `ok      nucleo/cpu 0.010s`.

- A185-CIENTOCHO-PASOS (2026-12-13; commits `86597542` perfil,
  `2f70daf9` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==108` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==108 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —519 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **hay 1 bloque con 108 pasos propios en esta traza**:
    `A185_CIENTOCHO clave=thumb:0x5FD62 grupo=emisor: operación blx-reg (OpCPU 46)
    fuera del subconjunto en BLOQUE alcancePorCierre=42 sumaPasosAlcance=4989
    patronPropio={} kPropio=0
    nota=noEsFanInDeCeroA69_tiene108PasosNo0_patronKDeSuBFSPropio` y
    `A185_RESUMEN cientochoPasos=1 sumaPasosBloques=108 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==108 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==108 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aporta (1 bloque, 108 pasos), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre
    rotulado como tal (no fan-in de cero: tiene 108 pasos, no 0; el alcance
    medido por el camino genérico es 42, con suma de pasos del alcance
    4989) y patrón×k propios {} con k=0; se mantiene la declaración de
    límite del alcanzador de A79 (no recomputable externamente desde
    líneas A45; inspección + reproducción numérica) para este bloque
    emitido. Observación de histograma recomputada en esta corrida desde
    sus 103 líneas `A59_BLOQUE`: conteos en 107..120 =
    0,1,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia 101..107 en cero (y la de
    91..100) precede a este bloque único en 108: `thumb:0x5FD62`, grupo
    blx-reg según su línea A59 (fuera ya del rango [11-100], cuyo último
    valor presente sigue siendo el 90); el siguiente valor presente tras
    108 es 120, con 1 bloque: `thumb:0x6020A`, grupo blx-reg según su línea
    A59 de esta corrida. Es lectura en prosa de esta traza, sin constante en
    código: el predicado sale solo del inventario. Nada sobre por qué solo
    este bloque tiene 108 pasos ni viabilidad al «arreglar» bloque alguno
    (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.942s` / `ok      nucleo/cpu 0.014s`.

- A186-CIENTONUEVE-PASOS (2026-12-13; commits `cb9753e6` perfil,
  `580a8835` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==109` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==109 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —520 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 109 pasos propios en esta traza** — sin líneas
    `A186_CIENTONUEVE` que emitir, sin forzar ningún bloque:
    `A186_RESUMEN cientonuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==109 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==109 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aportó (1 bloque, 108 pasos), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 108..120 =
    1,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia 109..119 en cero (y la de
    101..107) sigue al 108 único (que sigue siendo el primer valor presente
    tras el 90, fuera ya del rango [11-100], cuyo último valor presente
    sigue siendo el 90); el siguiente valor presente tras 109 — y tras
    108 — es 120, con 1 bloque: `thumb:0x6020A`, grupo blx-reg según su
    línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 109 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.884s` / `ok      nucleo/cpu 0.010s`.

- A187-CIENTODIEZ-PASOS (2026-12-13; commits `e437a20d` perfil,
  `0f60779d` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==110` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==110 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —521 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 110 pasos propios en esta traza** — sin líneas
    `A187_CIENTODIEZ` que emitir, sin forzar ningún bloque:
    `A187_RESUMEN cientodiezPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    cientonuevePasosA186=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==110 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==110 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aportó (1 bloque, 108 pasos), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 109..120 =
    0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia 109..119 en cero (y la de
    101..107) sigue al 108 único (que sigue siendo el primer valor presente
    tras el 90, fuera ya del rango [11-100], cuyo último valor presente
    sigue siendo el 90); el siguiente valor presente tras 110 — y tras
    108 — es 120, con 1 bloque: `thumb:0x6020A`, grupo blx-reg según su
    línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 110 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.986s` / `ok      nucleo/cpu 0.010s`.

- A188-CIENTOONCE-PASOS (2026-12-13; commits `d70ca8ca` perfil,
  `4153b2c1` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==111` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==111 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —522 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 111 pasos propios en esta traza** — sin líneas
    `A188_CIENTOONCE` que emitir, sin forzar ningún bloque:
    `A188_RESUMEN cientooncePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    cientonuevePasosA186=0 cientodiezPasosA187=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==111 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==111 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aportó (1 bloque, 108 pasos), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 110..120 =
    0,0,0,0,0,0,0,0,0,0,1 — la ausencia 109..119 en cero (y la de
    101..107) sigue al 108 único (que sigue siendo el primer valor presente
    tras el 90, fuera ya del rango [11-100], cuyo último valor presente
    sigue siendo el 90); el siguiente valor presente tras 111 — y tras
    108 — es 120, con 1 bloque: `thumb:0x6020A`, grupo blx-reg según su
    línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 111 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.989s` / `ok      nucleo/cpu 0.013s`.

- A189-CIENTODOCE-PASOS (2026-12-13; commits `41832b22` perfil,
  `62df528a` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==112` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==112 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —523 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 112 pasos propios en esta traza** — sin líneas
    `A189_CIENTODOCE` que emitir, sin forzar ningún bloque:
    `A189_RESUMEN cientodocePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==112 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==112 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aportó (1 bloque, 108 pasos), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 111..120 =
    0,0,0,0,0,0,0,0,0,1 — la ausencia 109..119 en cero (y la de
    101..107) sigue al 108 único (que sigue siendo el primer valor presente
    tras el 90, fuera ya del rango [11-100], cuyo último valor presente
    sigue siendo el 90); el siguiente valor presente tras 112 — y tras
    108 — es 120, con 1 bloque: `thumb:0x6020A`, grupo blx-reg según su
    línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 112 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.919s` / `ok      nucleo/cpu 0.010s`.

- A190-CIENTOTRECE-PASOS (2026-12-13; commits `3b3b3cfd` perfil,
  `e548121f` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==113` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==113 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —524 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 113 pasos propios en esta traza** — sin líneas
    `A190_CIENTOTRECE` que emitir, sin forzar ningún bloque:
    `A190_RESUMEN cientotrecePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
    cientodocePasosA189=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==113 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==113 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aportó (1 bloque, 108 pasos), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 112..120 =
    0,0,0,0,0,0,0,0,1 — la ausencia 109..119 en cero (y la de
    101..107) sigue al 108 único (que sigue siendo el primer valor presente
    tras el 90, fuera ya del rango [11-100], cuyo último valor presente
    sigue siendo el 90); el siguiente valor presente tras 113 — y tras
    108 — es 120, con 1 bloque: `thumb:0x6020A`, grupo blx-reg según su
    línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 113 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.947s` / `ok      nucleo/cpu 0.010s`.

- A191-CIENTOCATORCE-PASOS (2026-12-13; commits `6aac959b` perfil,
  `2eff51ff` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==114` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==114 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —525 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 114 pasos propios en esta traza** — sin líneas
    `A191_CIENTOCATORCE` que emitir, sin forzar ningún bloque:
    `A191_RESUMEN cientocatorcePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
    cientodocePasosA189=0 cientotrecePasosA190=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==114 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==114 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aportó (1 bloque, 108 pasos), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 113..120 =
    0,0,0,0,0,0,0,1 — la ausencia 109..119 en cero (y la de
    101..107) sigue al 108 único (que sigue siendo el primer valor presente
    tras el 90, fuera ya del rango [11-100], cuyo último valor presente
    sigue siendo el 90); el siguiente valor presente tras 114 — y tras
    108 — es 120, con 1 bloque: `thumb:0x6020A`, grupo blx-reg según su
    línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 114 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.955s` / `ok      nucleo/cpu 0.009s`.

- A192-CIENTOQUINCE-PASOS (2026-12-13; commits `dadac75a` perfil,
  `44abd105` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==115` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==115 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —526 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 115 pasos propios en esta traza** — sin líneas
    `A192_CIENTOQUINCE` que emitir, sin forzar ningún bloque:
    `A192_RESUMEN cientoquincePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
    cientodocePasosA189=0 cientotrecePasosA190=0
    cientocatorcePasosA191=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==115 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==115 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aportó (1 bloque, 108 pasos), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 114..120 =
    0,0,0,0,0,0,1 — la ausencia 109..119 en cero (y la de
    101..107) sigue al 108 único (que sigue siendo el primer valor presente
    tras el 90, fuera ya del rango [11-100], cuyo último valor presente
    sigue siendo el 90); el siguiente valor presente tras 115 — y tras
    108 — es 120, con 1 bloque: `thumb:0x6020A`, grupo blx-reg según su
    línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 115 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.877s` / `ok      nucleo/cpu 0.010s`.

- A193-CIENTODIECISEIS-PASOS (2026-12-13; commits `d3ed0ebb` perfil,
  `f8bf37e4` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==116` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==116 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena. La cadena se cita hasta ==116 (el valor medido de esta tarea),
  sin heredar la etiqueta de la sección anterior.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO;
    solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
    las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
    líneas: solo líneas de stdout del instrumento —527 en cada corrida—,
    las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **ningún bloque tiene 116 pasos propios en esta traza** — sin líneas
    `A193_CIENTODIECISEIS` que emitir, sin forzar ningún bloque:
    `A193_RESUMEN cientodieciseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
    cientodocePasosA189=0 cientotrecePasosA190=0
    cientocatorcePasosA191=0 cientoquincePasosA192=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==116 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==116 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aportó (1 bloque, 108 pasos), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 115..120 =
    0,0,0,0,0,1 — la ausencia 109..119 en cero (y la de
    101..107) sigue al 108 único (que sigue siendo el primer valor presente
    tras el 90, fuera ya del rango [11-100], cuyo último valor presente
    sigue siendo el 90); el siguiente valor presente tras 116 — y tras
    108 — es 120, con 1 bloque: `thumb:0x6020A`, grupo blx-reg según su
    línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
    constante en código: el predicado sale solo del inventario. Se
    mantiene la declaración de límite del alcanzador de A79 (no
    recomputable externamente desde líneas A45; inspección +
    reproducción numérica); aquí ni siquiera hay bloque que la requiera.
    Nada sobre por qué ningún bloque tiene 116 pasos ni viabilidad al
    «arreglar» bloque alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.096s` / `ok      nucleo/cpu 0.011s`.
- A194-CIENTODIECISIETE-PASOS (2026-12-14; commits `72275fa1` perfil,
  `5b2e7f6c` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==117` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==117 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena. La cadena se cita hasta ==117 (el valor medido de esta tarea),
  sin heredar la etiqueta de la sección anterior.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO y
    la velocidad derivada de él; solo pares con `eqTraspasoWasm=true`
    cuentan, verificado en ambas; las 103 líneas A59 y la ficha A78
    idénticas; método de conteo de líneas: solo líneas de stdout del
    instrumento —528 en cada corrida—, las 9 líneas TEX1 van por stderr
    y quedan fuera del conteo):
    **ningún bloque tiene 117 pasos propios en esta traza** — sin líneas
    `A194_CIENTODIECISIETE` que emitir, sin forzar ningún bloque:
    `A194_RESUMEN cientodiecisietePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
    cientodocePasosA189=0 cientotrecePasosA190=0 cientocatorcePasosA191=0
    cientoquincePasosA192=0 cientodieciseisPasosA193=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192/A193
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==117 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==117 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aportó (1 bloque, 108 pasos), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117
    
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 116..120 =
    0,0,0,0,1 — la ausencia 109..119 en cero (y la de
    101..107) sigue al 108 único (que sigue siendo el primer valor presente
    tras el 90, fuera ya del rango [11-100], cuyo último valor presente
    sigue siendo el 90); el siguiente valor presente tras 117 — y tras
    108 — es 120, con 1 bloque: `thumb:0x6020A`, grupo blx-reg según su
    línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
    constante en código: los flags internos no son guardas independientes
    y el predicado sale solo del inventario. Se mantiene la declaración
    de límite del alcanzador de A79 por bloque emitido (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué
    ningún bloque tiene 117 pasos ni viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 0.824s` / `ok      nucleo/cpu 0.009s`.
- A195-CIENTODIECIOCHO-PASOS (2026-12-14; commits `7703e5ea` perfil,
  `931a2d24` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==118` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==118 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena. La cadena se cita hasta ==118 (el valor medido de esta tarea),
  sin heredar la etiqueta de la sección anterior.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO y
    la velocidad derivada de él; solo pares con `eqTraspasoWasm=true`
    cuentan, verificado en ambas; las 103 líneas A59 y la ficha A78
    idénticas; método de conteo de líneas: solo líneas de stdout del
    instrumento —529 en cada corrida—, las 9 líneas TEX1 van por stderr
    y quedan fuera del conteo):
    **ningún bloque tiene 118 pasos propios en esta traza** — sin líneas
    `A195_CIENTODIECIOCHO` que emitir, sin forzar ningún bloque:
    `A195_RESUMEN cientodieciochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
    veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
    veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
    veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
    treintadosPasosA109=0 treintatresPasosA110=0 treintacuatroPasosA111=0
    treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
    treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0
    cuarentaunPasosA118=0 cuarentadosPasosA119=0 cuarentaunPasosA120=0
    cuarentaunoPasosA121=0 cuarentadosPasosA122=0 cuarentaunPasosA123=0
    cuarentaunPasosA124=0 cuarentaunPasosA125=0 cuarentainuevePasosA126=0
    cincuentaPasosA127=0 cincuentaunPasosA128=0 cincuentadosPasosA129=0
    cincuentatresPasosA130=0 cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0 cincuentaochoPasosA135=0
    cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
    sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
    sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
    sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
    setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
    setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
    setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
    ochentaPasosA157=0 ochentaunPasosA158=0 ochentadosPasosA159=0
    ochentatresPasosA160=0 ochentacuatroPasosA161=0 ochentacincoPasosA162=0
    ochentaseisPasosA163=0 ochentasietePasosA164=0 ochentaochoPasosA165=0
    ochentanuevePasosA166=0 noventaPasosA167=1 noventayunPasosA168=0
    noventadosPasosA169=0 noventatresPasosA170=0 noventacuatroPasosA171=0
    noventacincoPasosA172=0 noventiseisPasosA173=0 noventasietePasosA174=0
    noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
    cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0
    cientocuatroPasosA181=0 cientocincoPasosA182=0 cientoseisPasosA183=0
    cientosietePasosA184=0 cientochoPasosA185=1 cientonuevePasosA186=0
    cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
    cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
    cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 rango11100A67Bloques=23
    rango11100A67Pasos=818 dentroDeRango=false`.
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192/A193/A194
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==118 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==118 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aportó (1 bloque, 108 pasos), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118
    
    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 117..120 =
    0,0,0,1 — la ausencia 109..119 en cero (y la de
    101..107) sigue al 108 único (que sigue siendo el primer valor presente
    tras el 90, fuera ya del rango [11-100], cuyo último valor presente
    sigue siendo el 90); el siguiente valor presente tras 117 — y tras
    108 — es 120, con 1 bloque: `thumb:0x6020A`, grupo blx-reg según su
    línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
    constante en código: los flags internos no son guardas independientes
    y el predicado sale solo del inventario. Se mantiene la declaración
    de límite del alcanzador de A79 por bloque emitido (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué
    ningún bloque tiene 118 pasos ni viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.010s` / `ok      nucleo/cpu 0.011s`.
- A196-CIENTODIECINUEVE-PASOS (2026-12-14; commits `c237dfe3` perfil,
  `41acbd81` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==119` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==119 queda fuera del rango [11-100] de
  A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
  cadena. La cadena se cita hasta ==119 (el valor medido de esta tarea),
  sin heredar la etiqueta de la sección anterior.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO y
    la velocidad derivada de él; solo pares con `eqTraspasoWasm=true`
    cuentan, verificado en ambas; las 103 líneas A59 y la ficha A78
    idénticas; método de conteo de líneas: solo líneas de stdout del
    instrumento —530 en cada corrida—, las 9 líneas TEX1 van por stderr
    y quedan fuera del conteo):
    **ningún bloque tiene 119 pasos propios en esta traza** — sin líneas
    `A196_CIENTODIECINUEVE` que emitir, sin forzar ningún bloque:
    `A196_RESUMEN cientodiecinuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
    cientodocePasosA189=0 cientotrecePasosA190=0 cientocatorcePasosA191=0
    cientoquincePasosA192=0 cientodieciseisPasosA193=0
    cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229`
    con `eqTraspasoWasm=true` gateando); conteos A38/A40/A41/A42/A43/A44/
    A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/
    A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192/A193/A194/A195
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==119 queda fuera del rango
    [11-100] de A67: (a) el subtotal [11-100] desde los campos
    ==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
    (la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
    corrida), y (b) el total medido de la cadena ==11..==119 en esta
    corrida es 24 bloques / 926 pasos — supera el rango de A67 en
    exactamente lo que ==108 aportó (1 bloque, 108 pasos, `thumb:0x5FD62`), y por eso la
    emisión calculada dice `dentroDeRango=false` sobre el total, tal como
    sale arriba, sin afirmar igualdad con el rango para ese total. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119

    presentes en la misma salida, en orden ascendente: conteos
    1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0=24 y pasos
    11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0=926, sin
    presentarlo como si A67 ya emitiera el subconjunto), y la suma de los
    103 sigue 1663693 con los 34 ceros de A66 idénticos. Observación de
    histograma recomputada en esta corrida desde sus 103 líneas
    `A59_BLOQUE`: conteos en 118..120 =
    0,0,1 — la ausencia 109..119 en cero (y la de
    101..107) sigue al 108 único (que sigue siendo el primer valor presente
    tras el 90, fuera ya del rango [11-100], cuyo último valor presente
    sigue siendo el 90); el siguiente valor presente tras 119 — y tras
    108 — es 120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE` según su
    línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
    constante en código: los flags internos no son guardas independientes
    y el predicado sale solo del inventario. Se mantiene la declaración
    de límite del alcanzador de A79 por bloque emitido (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica);
    aquí ni siquiera hay bloque que la requiera. Nada sobre por qué
    ningún bloque tiene 119 pasos ni viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok      nucleo/recompilador 1.029s` / `ok      nucleo/cpu 0.010s`.
- A197-CIENTOVEINTE-PASOS (2026-12-14; commits `504b7b5f` perfil,
  `64ebe688` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
  predicado intacto, snapshots A26/A27 intactos): predicado exacto
  `pasosPropios==120` sobre el inventario de A59 (sin hardcodear
  claves/conteos/pasos). Nota: ==120 queda fuera del rango [11-100] de A67;
  desglose abajo entre el subtotal [11-100] exacto y el total de la cadena.
  La cadena se cita hasta ==120 (el valor medido de esta tarea), sin heredar
  la etiqueta de la sección anterior.
  - Resultado literal (idéntico en las dos corridas sanas salvo TIEMPO y la
    velocidad derivada de él (0 diferencias tras normalizar ambos); solo pares
    con `eqTraspasoWasm=true` cuentan,
    verificado en ambas; las 103 líneas A59 y la ficha A78 idénticas; método
    de conteo de líneas: solo líneas de stdout del instrumento —532 en cada
    corrida, 529 + el resumen de A196 + el bloque emitido + el resumen de
    A197—, las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
    **un bloque tiene 120 pasos propios en esta traza** — con línea
    `A197_CIENTOVEINTE` que emitir, sin forzar ningún bloque:
    `A197_CIENTOVEINTE clave=thumb:0x6020A grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE alcancePorCierre=5 sumaPasosAlcance=345 patronPropio={} kPropio=0 nota=noEsFanInDeCeroA69_tiene120PasosNo0_patronKDeSuBFSPropio`
    grupo literal completo `emisor: operación blx-reg (OpCPU 46) fuera del
    subconjunto en BLOQUE`, alcance-por-cierre 5 (sumaPasosAlcance=345) y
    patrón×k `{}` con k=0 por el camino genérico por-bloque; resumen:
    `A197_RESUMEN cientoveintePasos=1 sumaPasosBloques=120 oncePasosA88=1 docePasosA89=1
    trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0 dieciseisPasosA93=1 diecisietePasosA94=0
    dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
    veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
    treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0
    cuarentaunPasosA118=0 cuarentadosPasosA119=0 cuarentaunPasosA120=0 cuarentaunoPasosA121=0
    cuarentadosPasosA122=0 cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
    cincuentacincoPasosA132=0 cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
    sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
    sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
    sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1 setentaunPasosA148=0
    setentadosPasosA149=0 setentatresPasosA150=0 setentacuatroPasosA151=0
    setentacincoPasosA152=1 setentaseisPasosA153=0 setentasietePasosA154=0
    setentaochoPasosA155=0 setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1 noventayunPasosA168=0
    noventadosPasosA169=0 noventatresPasosA170=0 noventacuatroPasosA171=0
    noventacincoPasosA172=0 noventiseisPasosA173=0 noventasietePasosA174=0
    noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0 cientounPasosA178=0
    cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1 cientonuevePasosA186=0
    cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0 cientotrecePasosA190=0
    cientocatorcePasosA191=0 cientoquincePasosA192=0 cientodieciseisPasosA193=0
    cientodiecisietePasosA194=0 cientodieciochoPasosA195=0 cientodiecinuevePasosA196=0
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`
    En la misma corrida sana: equivalencia A36 intacta (`identicas=229` con
    `eqTraspasoWasm=true` gateando); conteos A38/A39/A40/A41/A42/A43/A44/A45/
    A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/
    A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/
    A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/
    A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/
    A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/
    A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/
    A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/
    A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/
    A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/
    A184/A185/A186/A187/A188/A189/A190/A191/A192/A193/A194/A195/A196
    intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
    OJO con la reconciliación, porque ==120 queda fuera del rango [11-100] de
    A67: (a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
    salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
    rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
    medido de la cadena ==11..==120 en esta corrida es 25 bloques / 1046
    pasos — el rango se supera en lo que ==108 (1 bloque, 108 pasos,
    `thumb:0x5FD62`) y ==120 (1 bloque, 120 pasos, `thumb:0x6020A`) aportan
    fuera de él— y por eso la emisión calculada dice `dentroDeRango=false`
    sobre el total, tal como sale arriba, sin afirmar igualdad con el rango
    para ese total ni presentar A67 como emisor de subconjuntos. Junto a
    ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120

    presentes en la misma salida, en orden ascendente: conteos
        1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1=25 y pasos
        11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120=1046, con 110 términos
    cada suma. La suma de los 103 sigue 1663693 con los 34 ceros de A66
    idénticos. Observación de histograma recomputada en esta corrida desde sus
    103 líneas `A59_BLOQUE`: conteos en 119..121 = 0,1,0 — la ausencia 109..119
    en cero (y la de 101..107) sigue al 108 único (que sigue siendo el primer
    valor presente tras el 90, fuera ya del rango [11-100], cuyo último valor
    presente sigue siendo el 90); el valor 120 está presente con 1 bloque
    `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
    subconjunto en BLOQUE` según su línea A59 de esta corrida, y el siguiente
    valor tras 120, 121, está en cero. Es lectura en prosa de esta traza, sin
    constante en código: los flags internos no son guardas independientes y
    el predicado sale solo del inventario. Se mantiene la declaración de
    límite del alcanzador de A79 por bloque emitido (no recomputable
    externamente desde líneas A45; inspección + reproducción numérica); aquí
    el bloque emitido la requiere y se satisface por inspección. Nada sobre
    por qué ese bloque tiene 120 pasos ni viabilidad al «arreglar» bloque
    alguno (decisión D5, fuera de alcance).
  - Gate literal:
    `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
    `ok  	nucleo/recompilador	0.834s` / `ok  	nucleo/cpu	0.009s`.
  - `f2e18db7` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
    predicado intacto, snapshots A26/A27 intactos: predicado exacto
    `pasosPropios==121` sobre el inventario de A59 (sin hardcodear
    claves/conteos/pasos), **ausencia medida** (ningún bloque emitido). Nota:
    ==121 queda fuera del rango [11-100] de A67; desglose abajo entre el
    subtotal [11-100] exacto y el total de la cadena. La cadena se cita hasta
    ==121 (el valor medido de esta tarea), sin heredar la etiqueta de la
    sección anterior.
    - Resultado literal (idéntico en las dos corridas sanas en todo el contenido
      no temporal: 116 líneas difieren sin normalizar, todas por campos de
      tiempo —28 claves temporales normalizadas, incluidos los derivados
      `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas
      difieren tras normalizar todos los campos temporales; `A197_RESUMEN`,
      `A198_RESUMEN` y el stderr (9 líneas TEX1) idénticos en crudo; solo pares
      con `eqTraspasoWasm=true` cuentan, verificado en
      ambas; las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
      líneas: solo líneas de stdout del instrumento —533 en cada corrida, 529
      + el resumen de A196 + el bloque emitido por A197 + el resumen de A197 +
      el resumen de A198—, las 9 líneas TEX1 van por stderr y quedan fuera del
      conteo): **ningún bloque tiene 121 pasos propios en esta traza** — sin
      línea `A198_CIENTOVEINTIUNO` que emitir, sin forzar ningún bloque; por el
      camino genérico por-bloque, el resumen:
    `A198_RESUMEN cientoveintiunoPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2 diecinuevePasosA96=1
    veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0 veintitresPasosA100=0
    veinticuatroPasosA101=0 veinticincoPasosA102=0 veintiseisPasosA103=1
    veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
    treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
    cincuentacincoPasosA132=0 cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
    setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
    setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
    ochentaPasosA157=0 ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0
    ochentacuatroPasosA161=0 ochentacincoPasosA162=0 ochentaseisPasosA163=0
    ochentasietePasosA164=0 ochentaochoPasosA165=0 ochentanuevePasosA166=0
    noventaPasosA167=1 noventayunPasosA168=0 noventadosPasosA169=0
    noventatresPasosA170=0 noventacuatroPasosA171=0 noventacincoPasosA172=0
    noventiseisPasosA173=0 noventasietePasosA174=0 noventaochoPasosA175=0
    noventanuevePasosA176=0 cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
    cientodocePasosA189=0 cientotrecePasosA190=0 cientocatorcePasosA191=0
    cientoquincePasosA192=0 cientodieciseisPasosA193=0 cientodiecisietePasosA194=0
    cientodieciochoPasosA195=0 cientodiecinuevePasosA196=0 cientoveintePasosA197=1
    rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`
      En la misma corrida sana: equivalencia A36 intacta (`identicas=229` con
      `eqTraspasoWasm=true` gateando); conteos A38/A39/A40/A41/A42/A43/A44/A45/
      A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/
      A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/
      A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/
      A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/
      A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/
      A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/
      A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/
      A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/
      A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/
      A184/A185/A186/A187/A188/A189/A190/A191/A192/A193/A194/A195/A196/A197
      intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
      OJO con la reconciliación, porque ==121 queda fuera del rango [11-100] de
      A67: (a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
      salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
      rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
      medido de la cadena ==11..==121 en esta corrida es 25 bloques / 1046
      pasos — ==121 es ausencia y el rango se supera en lo que ==108 (1 bloque,
      108 pasos, `thumb:0x5FD62`) y ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) aportan fuera de él, con ==91..==100 en cero — y por eso
      la emisión calculada dice `dentroDeRango=false` sobre el total, tal como
      sale arriba, sin afirmar igualdad con el rango para ese total ni presentar
      A67 como emisor de subconjuntos. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121
      presentes en la misma salida, en orden ascendente: conteos
          1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0=25 y pasos
          11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0=1046, con 111 términos
      cada suma. La suma de los 103 sigue 1663693 con los 34 ceros de A66
      idénticos. Observación de histograma recomputada en esta corrida desde sus
      103 líneas `A59_BLOQUE`: conteos en 120..122 = 1,0,0 — la ausencia 109..119
      en cero (y la de 101..107) sigue al 108 único (que sigue siendo el primer
      valor presente tras el 90, fuera ya del rango [11-100], cuyo último valor
      presente sigue siendo el 90); el valor 120 está presente con 1 bloque
      `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
      subconjunto en BLOQUE` según su línea A59 de esta corrida; el valor 121 y
      los siguientes hasta 124 están en cero. Es lectura en prosa de esta traza,
      sin constante en código: los flags internos no son guardas independientes
      y el predicado sale solo del inventario. Se mantiene la declaración de
      límite del alcanzador de A79 por bloque emitido (no recomputable
      externamente desde líneas A45; inspección + reproducción numérica); aquí
      no se emite ningún bloque. Nada sobre por qué no hay bloques con 121 pasos
      ni viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
    - Gate literal:
      `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
      `ok  	nucleo/recompilador	1.072s` / `ok  	nucleo/cpu	0.015s`.
  - `d8b770cc` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
    predicado intacto, snapshots A26/A27 intactos: predicado exacto
    `pasosPropios==122` sobre el inventario de A59 (acumulador derivado del
    mapa `pasosPorBloque40[clave]`, sin hardcodear claves/conteos/pasos),
    **ausencia medida** (ningún bloque emitido). Nota: ==122 queda fuera del
    rango [11-100] de A67; desglose abajo entre el subtotal [11-100] exacto y
    el total de la cadena. La cadena se cita hasta ==122 (el valor medido de
    esta tarea), sin heredar la etiqueta de la sección anterior.
    - Resultado literal (idéntico en las dos corridas sanas en todo el contenido
      no temporal: 116 líneas difieren sin normalizar, todas por campos de
      tiempo —28 claves temporales normalizadas, incluidos los derivados
      `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas
      difieren tras normalizar todos los campos temporales; `A197_RESUMEN`,
      `A198_RESUMEN`, `A199_RESUMEN` y el stderr (9 líneas TEX1) idénticos en
      crudo; solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
      las 103 líneas A59 y la ficha A78 idénticas; método de conteo de líneas:
      solo líneas de stdout del instrumento —534 en cada corrida, 529 + el
      resumen de A196 + el bloque emitido por A197 + el resumen de A197 + el
      resumen de A198 + el resumen de A199—, las 9 líneas TEX1 van por stderr y
      quedan fuera del conteo): **ningún bloque con 122 pasos propios en esta traza**
      — sin línea `A199_CIENTOVEINTIDOS` que emitir, sin forzar ningún
      bloque; por el camino genérico por-bloque, el resumen:
    `A199_RESUMEN cientoveintidosPasos=0 sumaPasosBloques=0 oncePasosA88=1
    docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
    dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
    diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
    veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
    veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
    veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
    treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
    treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
    treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
    cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
    cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
    cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
    cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
    cincuentadosPasosA129=0 cincuentatresPasosA130=0
    cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
    cincuentaseisPasosA133=0 cincuentasietePasosA134=0
    cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
    sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
    sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
    sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
    setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
    setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
    setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
    setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
    ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
    ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
    ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
    noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
    noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
    noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
    cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
    cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
    cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
    cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
    cientodocePasosA189=0 cientotrecePasosA190=0 cientocatorcePasosA191=0
    cientoquincePasosA192=0 cientodieciseisPasosA193=0
    cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
    cientodiecinuevePasosA196=0 cientoveintePasosA197=1
    cientoveintiunoPasosA198=0 rango11100A67Bloques=23 rango11100A67Pasos=818
    dentroDeRango=false`
      En la misma corrida sana: equivalencia A36 intacta (`identicas=229` con
      `eqTraspasoWasm=true` gateando);
      conteos
      A38/A39/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192/A193/A194/A195/A196/A197/A198
      intactos y snapshots
      `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
      OJO con la reconciliación, porque ==122 queda fuera del rango [11-100] de
      A67: (a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
      salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
      rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
      medido de la cadena ==11..==122 en esta corrida es 25 bloques / 1046
      pasos — ==122 es ausencia y el rango se supera en lo que ==108 (1 bloque,
      108 pasos, `thumb:0x5FD62`) y ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) aportan fuera de él, con ==91..==100 en cero — y por eso
      la emisión calculada dice `dentroDeRango=false` sobre el total, tal como
      sale arriba, sin afirmar igualdad con el rango para ese total ni presentar
      A67 como emisor de subconjuntos. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122
      presentes en la misma salida, en orden ascendente: conteos
      1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0=25 y pasos
      11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0=1046, con 112 términos
      cada suma. La suma de los 103 sigue 1663693 con los 34 ceros de A66
      idénticos. Observación de histograma recomputada en esta corrida desde sus
      103 líneas `A59_BLOQUE`: conteos en 121..123 = 0,0,0 — la ausencia 109..119
      en cero (y la de 101..107) sigue al 108 único (que sigue siendo el primer
      valor presente tras el 90, fuera ya del rango [11-100], cuyo último valor
      presente sigue siendo el 90); el valor 120 está presente con 1 bloque
      `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
      subconjunto en BLOQUE` según su línea A59 de esta corrida; 121, 122 y 123
      están en cero. Es lectura en prosa de esta traza, sin constante en código:
      los flags internos no son guardas independientes y el predicado sale solo
      del inventario. Se mantiene la declaración de
      límite del alcanzador de A79 por bloque emitido (no recomputable
      externamente desde líneas A45; inspección + reproducción numérica); aquí
      no se emite ningún bloque. Nada sobre por qué no hay bloques con 122 pasos
      ni viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
    - Gate literal:
      `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
      `ok  	nucleo/recompilador	1.248s` / `ok  	nucleo/cpu	0.009s`.
   - `0e7f745f` + `09f45795` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
     predicado intacto, snapshots A26/A27 intactos: predicado exacto
     `pasosPropios==123` sobre el inventario de A59 (acumulador derivado del mapa
     `pasosPorBloque40[clave]`, sin hardcodear claves/conteos/pasos), **ausencia
     medida** (ningún bloque emitido). Nota: ==123 queda fuera del rango [11-100]
     de A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
     cadena. La cadena se cita hasta ==123 (el valor medido de esta tarea), sin
     heredar la etiqueta de la sección anterior.
     - Resultado literal (idéntico en las dos corridas sanas en todo el contenido
       no temporal: 116 líneas difieren sin normalizar, todas por campos de
       tiempo —28 claves temporales normalizadas, incluidos los derivados
       `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
       `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas
       difieren tras normalizar todos los campos temporales; `A197_RESUMEN`,
       `A198_RESUMEN`, `A199_RESUMEN`, `A200_RESUMEN` y el stderr (9 líneas TEX1)
       idénticos en crudo; solo pares con `eqTraspasoWasm=true` cuentan,
       verificado en ambas; las 103 líneas A59 y la ficha A78 idénticas; método
       de conteo de líneas: solo líneas de stdout del instrumento —535 en cada
       corrida, 529 + el resumen de A196 + el bloque emitido por A197 + el
       resumen de A197 + el resumen de A198 + el resumen de A199 + el resumen de
       A200—, las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
       **ningún bloque con 123 pasos propios en esta traza** — sin línea
       `A200_CIENTOVEINTITRES` que emitir, sin forzar ningún bloque; por el
       camino genérico por-bloque, el resumen:
     `A200_RESUMEN cientoveintitresPasos=0 sumaPasosBloques=0 oncePasosA88=1
     docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
     dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
     diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
     veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
     veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
     veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
     treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
     treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
     treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
     cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
     cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
     cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
     cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
     cincuentadosPasosA129=0 cincuentatresPasosA130=0
     cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
     cincuentaseisPasosA133=0 cincuentasietePasosA134=0
     cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
     sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
     sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
     sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
     setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
     setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
     setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
     setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
     ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
     ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
     ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
     noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
     noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
     noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
     cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
     cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
     cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
     cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
     cientodocePasosA189=0 cientotrecePasosA190=0 cientocatorcePasosA191=0
     cientoquincePasosA192=0 cientodieciseisPasosA193=0
     cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
     cientodiecinuevePasosA196=0 cientoveintePasosA197=1
     cientoveintiunoPasosA198=0 cientoveintidosPasosA199=0
     rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`
       En la misma corrida sana: equivalencia A36 intacta (`identicas=229` con
       `eqTraspasoWasm=true` gateando); conteos
       A38/A39/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192/A193/A194/A195/A196/A197/A198/A199/A200
       intactos y snapshots
       `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
       OJO con la reconciliación, porque ==123 queda fuera del rango [11-100]
       de A67: (a) el subtotal [11-100] desde los campos ==11..==100 de esta
       misma salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba
       el rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
       medido de la cadena ==11..==123 en esta corrida es 25 bloques / 1046
       pasos — ==123 es ausencia y el rango se supera en lo que ==108 (1 bloque,
       108 pasos, `thumb:0x5FD62`) y ==120 (1 bloque, 120 pasos,
       `thumb:0x6020A`) aportan fuera de él, con ==91..==100 en cero — y por eso
       la emisión calculada dice `dentroDeRango=false` sobre el total, tal como
       sale arriba, sin afirmar igualdad con el rango para ese total ni presentar
       A67 como emisor de subconjuntos. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123
       presentes en la misma salida, en orden ascendente: conteos
       **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0=25** y pasos
       **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0=1046**, con 113 términos cada suma. La suma de los 103 sigue
       1663693 con los 34 ceros de A66 idénticos. Observación de histograma
       recomputada en esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en
       123..126 = 0,0,0,1 — la ausencia 109..119 en cero (y la de 101..107)
       sigue al 108 único (que sigue siendo el primer valor presente tras el 90,
       fuera ya del rango [11-100], cuyo último valor presente sigue siendo el
       90); el valor 120 está presente con 1 bloque `thumb:0x6020A`, grupo
       `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
       según su línea A59 de esta corrida; 123 está en cero y 126 aparece con 1
       bloque `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en
       BLOQUE (fuera del subconjunto)`. Es lectura en prosa de esta traza, sin
       constante en código: los flags internos no son guardas independientes y el
       predicado sale solo del inventario. Se mantiene la declaración de límite
       del alcanzador de A79 por bloque emitido (no recomputable externamente
       desde líneas A45; inspección + reproducción numérica); aquí no se emite
       ningún bloque. Nada sobre por qué no hay bloques con 123 pasos ni
       viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
     - Gate literal:
       `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
       `ok  	nucleo/recompilador	2.005s` / `ok  	nucleo/cpu	0.009s`.
   - `3c019422` + `304381d2` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
     predicado intacto, snapshots A26/A27 intactos: predicado exacto
     `pasosPropios==124` sobre el inventario de A59 (acumulador derivado del mapa
     `pasosPorBloque40[clave]`, sin hardcodear claves/conteos/pasos), **ausencia
     medida** (ningún bloque emitido). Nota: ==124 queda fuera del rango [11-100]
     de A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
     cadena. La cadena se cita hasta ==124 (el valor medido de esta tarea), sin
     heredar la etiqueta de la sección anterior.
     - Resultado literal (idéntico en las dos corridas sanas en todo el contenido
       no temporal: 116 líneas difieren sin normalizar, todas por campos de
       tiempo —28 claves temporales normalizadas, incluidos los derivados
       `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
       `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas
       difieren tras normalizar; `A197_RESUMEN`, `A198_RESUMEN`, `A199_RESUMEN`,
       `A200_RESUMEN` y `A201_RESUMEN` idénticos en crudo, igual que el stderr
       (9 líneas TEX1); solo pares con `eqTraspasoWasm=true` cuentan, verificado
       en ambas; las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
       líneas: solo líneas de stdout del instrumento —536 en cada corrida, 529 +
       el resumen de A196 + el bloque emitido por A197 + el resumen de A197 + el
       resumen de A198 + el resumen de A199 + el resumen de A200 + el resumen de
       A201—, las 9 líneas TEX1 van por stderr y quedan fuera del conteo):
       **ningún bloque con 124 pasos propios en esta traza** — sin línea
       `A201_CIENTOCUATRO` que emitir, sin forzar ningún bloque; por el camino
       genérico por-bloque, el resumen:
     `A201_RESUMEN cientocuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
     docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
     dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
     diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
     veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
     veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
     veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
     treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
     treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
     treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
     cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
     cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
     cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
     cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
     cincuentadosPasosA129=0 cincuentatresPasosA130=0
     cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
     cincuentaseisPasosA133=0 cincuentasietePasosA134=0
     cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
     sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
     sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
     sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
     setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
     setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
     setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
     setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
     ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
     ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
     ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
     noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
     noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
     noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
     cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
     cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
     cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
     cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
     cientodocePasosA189=0 cientotrecePasosA190=0 cientocatorcePasosA191=0
     cientoquincePasosA192=0 cientodieciseisPasosA193=0
     cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
     cientodiecinuevePasosA196=0 cientoveintePasosA197=1
     cientoveintiunoPasosA198=0 cientoveintidosPasosA199=0
     cientoveintitresPasosA200=0 rango11100A67Bloques=23 rango11100A67Pasos=818
     dentroDeRango=false`
       En la misma corrida sana: equivalencia A36 intacta (`identicas=229` con
       `eqTraspasoWasm=true` gateando); conteos
       A38/A39/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192/A193/A194/A195/A196/A197/A198/A199/A200
       intactos y snapshots
       `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
       OJO con la reconciliación, porque ==124 queda fuera del rango [11-100]
       de A67: (a) el subtotal [11-100] desde los campos ==11..==100 de esta
       misma salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba
       el rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
       medido de la cadena ==11..==124 en esta corrida es 25 bloques / 1046
       pasos — ==124 es ausencia y el rango se supera en lo que ==108 (1 bloque,
       108 pasos, `thumb:0x5FD62`) y ==120 (1 bloque, 120 pasos,
       `thumb:0x6020A`) aportan fuera de él, con ==91..==100 en cero — y por eso
       la emisión calculada dice `dentroDeRango=false` sobre el total, tal como
       sale arriba, sin afirmar igualdad con el rango para ese total ni presentar
       A67 como emisor de subconjuntos. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124
       presentes en la misma salida, en orden ascendente: conteos
       **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0=25** y pasos
       **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0=1046**, con 114 términos cada suma, verificados término a término con la cadena ==11..==124 de esta salida. La suma de los 103 sigue
       1663693 con los 34 ceros de A66 idénticos. Observación de histograma
       recomputada en esta corrida desde sus 103 líneas `A59_BLOQUE`: conteos en
       121..125 = 0,0,0,0,0 — la ausencia 109..119 en cero (y la de 101..107)
       sigue al 108 único (que sigue siendo el primer valor presente tras el 90,
       fuera ya del rango [11-100], cuyo último valor presente sigue siendo el
       90); el valor 120 está presente con 1 bloque `thumb:0x6020A`, grupo
       `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
       según su línea A59 de esta corrida; 124 está en cero y 126 aparece con 1
       bloque `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en
       BLOQUE (fuera del subconjunto)`. Es lectura en prosa de esta traza, sin
       constante en código: los flags internos NO son guardas independientes y el
       predicado sale solo del inventario. Se mantiene la declaración de límite
       del alcanzador de A79 por bloque emitido (no recomputable externamente
       desde líneas A45; inspección + reproducción numérica); aquí no se emite
       ningún bloque. Nada sobre por qué no hay bloques con 124 pasos ni
       viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
     - Gate literal:
       `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
       `ok  	nucleo/recompilador	1.475s` / `ok  	nucleo/cpu	0.074s`.


    - `e9e02566` + `5b630e1a` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPropios==125` sobre el inventario de A59 (acumulador derivado del mapa
      `pasosPorBloque40[clave]`, sin hardcodear claves/conteos/pasos), **ausencia
      medida** (ningún bloque emitido). Nota: ==125 queda fuera del rango [11-100]
      de A67; desglose abajo entre el subtotal [11-100] exacto y el total de la
      cadena. La cadena se cita hasta ==125 (el valor medido de esta tarea), sin
      heredar la etiqueta de la sección anterior.
      - Resultado literal (idéntico en las dos corridas sanas en todo el contenido
        no temporal: 116 líneas difieren sin normalizar, todas por campos de
        tiempo —28 claves temporales normalizadas, incluidos los derivados
        `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
        `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas
        difieren tras normalizar; `A202_RESUMEN` idéntico en crudo, igual que el stderr
        (9 líneas TEX1); solo pares con `eqTraspasoWasm=true` cuentan, verificado
        en ambas; las 103 líneas A59 y la ficha A78 idénticas; método de conteo de
        líneas: solo líneas de stdout del instrumento —537 en cada corrida, 529 +
        el resumen de A196 + el bloque emitido por A197 + el resumen de A197 + el
        resumen de A198 + el resumen de A199 + el resumen de A200 + el resumen de
        A201 + el resumen de A202—, las 9 líneas TEX1 van por stderr y quedan fuera
        del conteo):
        **ningún bloque con 125 pasos propios en esta traza** — sin línea
        `A202_CIENTOVEINTICINCO` que emitir, sin forzar ningún bloque; por el camino
        genérico por-bloque, el resumen:
      `A202_RESUMEN cientoVeinticincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
      docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
      dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2 diecinuevePasosA96=1
      veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0 veintitresPasosA100=0
      veinticuatroPasosA101=0 veinticincoPasosA102=0 veintiseisPasosA103=1
      veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
      treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
      treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
      cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
      cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
      cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
      cincuentadosPasosA129=0 cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
      cincuentacincoPasosA132=0 cincuentaseisPasosA133=0 cincuentasietePasosA134=0
      cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
      sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
      sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
      setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
      setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
      setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
      ochentaPasosA157=0 ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0
      ochentacuatroPasosA161=0 ochentacincoPasosA162=0 ochentaseisPasosA163=0
      ochentasietePasosA164=0 ochentaochoPasosA165=0 ochentanuevePasosA166=0
      noventaPasosA167=1 noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
      noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
      cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0
      cientocuatroPasosA181=0 cientocincoPasosA182=0 cientoseisPasosA183=0
      cientosietePasosA184=0 cientochoPasosA185=1 cientonuevePasosA186=0
      cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
      cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
      cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1 cientoveintiunoPasosA198=0
      cientoveintidosPasosA199=0 cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

        En la misma corrida sana: equivalencia A36 intacta (`identicas=229` con
        `eqTraspasoWasm=true` gateando); conteos
        A38/A39/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192/A193/A194/A195/A196/A197/A198/A199/A200/A201/A202
        intactos y snapshots
        `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
        OJO con la reconciliación, porque ==125 queda fuera del rango [11-100]
        de A67: (a) el subtotal [11-100] desde los campos ==11..==100 de esta
        misma salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba
        el rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
        medido de la cadena ==11..==125 en esta corrida es 25 bloques / 1046
        pasos — ==125 es ausencia y el rango se supera en lo que ==108 (1 bloque,
        108 pasos, `thumb:0x5FD62`) y ==120 (1 bloque, 120 pasos,
        `thumb:0x6020A`) aportan fuera de él, con ==91..==100 en cero — y por eso
        la emisión calculada dice `dentroDeRango=false` sobre el total, tal como
        sale arriba, sin afirmar igualdad con el rango para ese total ni presentar
        A67 como emisor de subconjuntos. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125
        presentes en la misma salida, en orden ascendente: conteos
        **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0=25** y pasos
        **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0=1046**, con 115 términos cada suma,
        verificados término a término con la cadena ==11..==125 de esta salida. La
        suma de los 103 sigue siendo 1663693 con los 34 ceros de A66 idénticos.
        Observación de histograma recomputada en esta corrida desde sus 103
        líneas `A59_BLOQUE`: conteos en 122..126 = 0,0,0,0,1 — el 125 está en cero
        y el 126 aparece con 1 bloque `thumb:0x62A7E`, grupo `emisor:
        desplazamiento por registro en BLOQUE (fuera del subconjunto)` según su
        línea A59 de esta corrida; la ausencia 109..119 en cero (y la de 101..107)
        sigue al 108 único (que sigue siendo el primer valor presente tras el 90,
        fuera ya del rango [11-100], cuyo último valor presente sigue siendo el
        90); el valor 120 está presente con 1 bloque `thumb:0x6020A`, grupo
        `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
        según su línea A59 de esta corrida. Es lectura en prosa de esta traza, sin
        constante en código: los flags internos NO son guardas independientes y el
        predicado sale solo del inventario; los 115 términos son de la enumeración,
        no del resumen, que lleva 114 campos de cadena ==11..==124. Se mantiene la
        declaración de límite del alcanzador de A79 por bloque emitido (no
        recomputable externamente desde líneas A45; inspección + reproducción
        numérica); aquí no se emite ningún bloque. Nada sobre por qué no hay
        bloques con 125 pasos ni viabilidad al «arreglar» bloque alguno (decisión
        D5, fuera de alcance).
      - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
        `ok  	nucleo/recompilador	12.713s` / `ok  	nucleo/cpu	0.016s`.


    - `9c0a449d` + `b73e6e79` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPropios==126` sobre el inventario de A59 (acumulador derivado del mapa
      `pasosPorBloque40[clave]`, sin hardcodear claves/conteos/pasos), **un bloque
      emitido** en esta traza, sin forzar ninguno, con grupo literal completo,
      alcance-por-cierre y patrón×k propios del camino genérico por-bloque. Nota:
      ==126 queda fuera del rango [11-100] de A67; desglose abajo entre el
      subtotal [11-100] exacto y el total de la cadena. La cadena se cita hasta
      ==126 (el valor medido de esta tarea), sin heredar la etiqueta de la
      sección anterior.
      - Resultado literal (idéntico en las dos corridas sanas en todo el contenido
        no temporal: 116 líneas difieren sin normalizar, todas por campos de
        tiempo —28 claves temporales normalizadas, incluidos los derivados
        `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
        `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas
        difieren tras normalizar; `A203_RESUMEN` y la línea
        `A203_CIENTOVEINTISEIS` idénticas en crudo, igual que el stderr (9 líneas
        TEX1); solo pares con `eqTraspasoWasm=true` cuentan, verificado en ambas;
        las 103 líneas A59 y las fichas A59_CENSO y A66_TOTAL_CEROS idénticas;
        539 líneas de stdout y 9 de stderr en cada corrida; método de conteo de
        líneas: solo líneas de stdout del instrumento —537 de la sección anterior
        más el bloque emitido por A203 y el resumen de A203—):
        **un bloque con 126 pasos propios en esta traza** — sin forzar ningún
        bloque; por el camino genérico por-bloque:
      `A203_CIENTOVEINTISEIS clave=thumb:0x62A7E grupo=emisor: desplazamiento por registro en BLOQUE (fuera del subconjunto) alcancePorCierre=54 sumaPasosAlcance=1796569 patronPropio={} kPropio=0 nota=noEsFanInDeCeroA69_tiene126PasosNo0_patronKDeSuBFSPropio`
        grupo literal completo `emisor: desplazamiento por registro en BLOQUE
        (fuera del subconjunto)`, alcance-por-cierre 54 (`sumaPasosAlcance=1796569`)
        y patrón×k `{}` con `kPropio=0`; resumen:
      A203_RESUMEN cientoVeintiseisPasos=1 sumaPasosBloques=126 oncePasosA88=1
      docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
      dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
      diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
      veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
      veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
      treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
      treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
      cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
      cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
      cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
      cincuentadosPasosA129=0 cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
      cincuentacincoPasosA132=0 cincuentaseisPasosA133=0 cincuentasietePasosA134=0
      cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
      sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
      sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
      setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
      setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
      setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
      ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
      ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
      noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
      noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
      cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
      cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
      cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
      cientodocePasosA189=0 cientotrecePasosA190=0 cientocatorcePasosA191=0
      cientoquincePasosA192=0 cientodieciseisPasosA193=0
      cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1
      cientoveintiunoPasosA198=0 cientoveintidosPasosA199=0
      cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 rango11100A67Bloques=23 rango11100A67Pasos=818
      dentroDeRango=false
        En la misma corrida sana: equivalencia A36 intacta (`identicas=229` con
        `eqTraspasoWasm=true` gateando); conteos
        A38/A39/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192/A193/A194/A195/A196/A197/A198/A199/A200/A201/A202/A203
        intactos y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`.
        OJO con la reconciliación, porque ==126 queda fuera del rango [11-100]
        de A67: (a) el subtotal [11-100] desde los campos ==11..==100 de esta
        misma salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba
        el rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
        medido de la cadena ==11..==126 en esta corrida es 26 bloques / 1172
        pasos — 25 bloques / 1046 pasos más el bloque único de ==126 (1 bloque,
        126 pasos, `thumb:0x62A7E`) —; el rango se supera en lo que ==108 (1
        bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
        `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan
        fuera de él, con ==91..==100 y ==121..==125 en cero — y por eso la
        emisión calculada dice `dentroDeRango=false` sobre el total, tal como
        sale arriba, sin afirmar igualdad con el rango para ese total ni presentar
        A67 como emisor de subconjuntos. Junto a
      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126
        presentes en la misma salida, en orden ascendente: conteos
        **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1** y pasos
        **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126**, con 116 términos cada suma, verificados
        término a término con la cadena ==11..==126 de esta salida. La suma de
        los 103 sigue siendo 1663693 con los 34 ceros de A66 idénticos.
        Observación de histograma recomputada en esta corrida desde sus 103
        líneas `A59_BLOQUE`: conteos en la ventana
        ==121/==122/==123/==124/==125/==126 = 0/0/0/0/0/1 — un token por valor
        citado, sin heredar la ventana de la sección anterior —; el 121 está en
        cero, el 122 en cero, el 123 en cero, el 124 en cero, el 125 en cero y
        el 126 aparece con 1 bloque `thumb:0x62A7E`, grupo `emisor: desplazamiento
        por registro en BLOQUE (fuera del subconjunto)` según su línea A59 de
        esta corrida; la ausencia 109..119 en cero (y la de 101..107) sigue al
        108 único (que sigue siendo el primer valor presente tras el 90, fuera
        ya del rango [11-100], cuyo último valor presente sigue siendo el 90);
        el valor 120 está presente con 1 bloque `thumb:0x6020A`, grupo
        `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
        según su línea A59 de esta corrida. Es lectura en prosa de esta traza,
        sin constante en código: los flags internos NO son guardas independientes
        y el predicado sale solo del inventario; los 116 términos son de la
        enumeración, no del resumen, que lleva 115 campos de cadena ==11..==125.
        Se mantiene la declaración de límite del alcanzador de A79 por bloque
        emitido (no recomputable externamente desde líneas A45; inspección +
        reproducción numérica); aquí el bloque emitido la requiere y se satisface
        por inspección. Nada sobre por qué este bloque tiene 126 pasos ni
        viabilidad al «arreglar» bloque alguno (decisión D5, fuera de alcance).
      - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` →
        `ok  	nucleo/recompilador	7.817s` / `ok  	nucleo/cpu	0.187s`.

    - `a3f71e25` + `47bcaa70` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPorBloque40[clave] != 127` sobre el inventario de A59 (acumulador
      derivado del mapa `pasosPorBloque40[clave]`, sin hardcodear
      claves/conteos/pasos), **ningún bloque emitido** en esta traza, sin forzar
      ninguno, con el camino genérico por-bloque aplicado a cada clave del
      inventario. Nota: ==127 queda fuera del rango [11-100] de A67; desglose
      abajo entre el subtotal [11-100] exacto y el total de la cadena. La cadena
      se cita hasta ==127 (el valor medido de esta tarea), sin heredar la
      etiqueta de la sección anterior.
      Predicado exacto `pasosPorBloque40[clave] != 127` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A204_CIENTOVEINTISIETE` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoVeintisietePasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoVeintisietePasos` con el valor medido y 116 campos de la
      cadena ==11..==126; los 117 términos de la suma ==11..==127 son de la
      enumeración, no del resumen:

      `A204_RESUMEN cientoVeintisietePasos=0 sumaPasosBloques=0 oncePasosA88=1
      docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
      dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
      diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
      veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
      veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
      treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
      treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
      cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
      cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
      cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
      cincuentadosPasosA129=0 cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
      cincuentacincoPasosA132=0 cincuentaseisPasosA133=0 cincuentasietePasosA134=0
      cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
      sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
      sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
      setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
      setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
      setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
      ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
      ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
      noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
      noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
      cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
      cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
      cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
      cientodocePasosA189=0 cientotrecePasosA190=0 cientocatorcePasosA191=0
      cientoquincePasosA192=0 cientodieciseisPasosA193=0
      cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1
      cientoveintiunoPasosA198=0 cientoveintidosPasosA199=0
      cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 rango11100A67Bloques=23
      rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==127 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==127 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==126,
      sin que ==127 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125 y ==127 en cero — y por eso la emisión
      calculada dice `dentroDeRango=false` sobre el total, tal como sale arriba, sin
      afirmar igualdad con el rango para ese total ni presentar A67 como emisor de
      subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0**

      con 117 términos cada suma, verificados término a término con la cadena
      ==11..==127 de esta salida (los primeros 116 términos coinciden con la cadena
      ==11..==126 de A203 y el último, ==127, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125 y ==127 están
      en cero; ==108, ==120 y ==126 quedan fuera del rango [11-100]. La suma de los
      103 sigue siendo 1663693 con los 34 ceros de A66 idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==121/==122/==123/==124/==125/==126/==127 = 0/0/0/0/0/1/0 — un
      token por valor citado, sin heredar la ventana de A203 —; el 121 está en cero,
      el 122 en cero, el 123 en cero, el 124 en cero, el 125 en cero, el 126 aparece
      con 1 bloque, `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en
      BLOQUE (fuera del subconjunto)`, y el 127 está en cero, según las líneas A59 de
      esta corrida. El valor 120 está presente con 1 bloque, `thumb:0x6020A`, grupo
      `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su
      línea A59 de esta corrida; la ausencia 109..119 en cero (y la de 101..107) sigue
      al 108 único, primer valor presente tras el 90, fuera ya del rango [11-100],
      cuyo último valor presente sigue siendo el 90. Esta observación es solo lectura
      en prosa del histograma de esta traza: el predicado ==127 sale únicamente del
      inventario, sin constante en código. Cita acotada como en A59–A203: lo fuerte
      es la agregación sobre las líneas/cierres emitidos de esta corrida; los flags
      internos NO son guardas independientes; y se mantiene la declaración de límite
      del alcanzador de A79 por bloque emitido (la identidad de un contaminador
      alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
      verificación por inspección más reproducción numérica) — aquí no se emite
      ningún bloque, así que no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas sanas: 540 líneas
      de stdout y 9 de stderr en cada una; 116 líneas difieren en crudo, todas por
      campos de tiempo —28 claves temporales normalizadas, incluidos los derivados
      `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas difieren
      tras normalizar; `A204_RESUMEN` es idéntico en crudo en ambas, igual que las
      líneas `A203_RESUMEN` y `A203_CIENTOVEINTISEIS`, el stderr (9 líneas TEX1), las
      103 líneas `A59_BLOQUE`, `A59_CENSO` (n=103, sumaPasosPropios=1663693) y
      `A66_TOTAL_CEROS` (34). En la misma corrida: A36 `identicas=229` con
      `eqTraspasoWasm=true` gateando, y snapshots `pasosPuro=1000000` /
      `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta traza/modelo: no se
      afirma por qué no hay bloques con 127 pasos ni viabilidad al «arreglar» bloque
      alguno (decisión D5 fuera de alcance). Las equivalencias y conteos intactos en
      la misma corrida sana se detallan en `recompilador/DISENO-A1.md` §8.

      - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	2.372s` / `ok  	nucleo/cpu	0.010s`.

    - `393b2418` + `02d18795` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPorBloque40[clave] != 128` sobre el inventario de A59 (acumulador
      derivado del mapa `pasosPorBloque40[clave]`, sin hardcodear
      claves/conteos/pasos), **ningún bloque emitido** en esta traza, sin forzar
      ninguno, con el camino genérico por-bloque aplicado a cada clave del
      inventario. Nota: ==128 queda fuera del rango [11-100] de A67; desglose
      abajo entre el subtotal [11-100] exacto y el total de la cadena. La cadena
      se cita hasta ==128 (el valor medido de esta tarea), sin heredar la
      etiqueta de la sección anterior.
      Predicado exacto `pasosPorBloque40[clave] != 128` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A205_CIENTOVEINTIOCHO` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoVeintiochoPasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoVeintiochoPasos` con el valor medido y 117 campos de la
      cadena ==11..==127; los 118 términos de la suma ==11..==128 son de la
      enumeración, no del resumen:

      `A205_RESUMEN cientoVeintiochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
      docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
      dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
      diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
      veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
      veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
      treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
      treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
      cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
      cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
      cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
      cincuentadosPasosA129=0 cincuentatresPasosA130=0
      cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
      cincuentaseisPasosA133=0 cincuentasietePasosA134=0
      cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
      sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
      sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
      setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
      setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
      setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
      ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
      ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
      noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
      noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
      cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
      cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
      cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
      cientodocePasosA189=0 cientotrecePasosA190=0 cientocatorcePasosA191=0
      cientoquincePasosA192=0 cientodieciseisPasosA193=0
      cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1
      cientoveintiunoPasosA198=0 cientoveintidosPasosA199=0
      cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 cientoVeintisietePasos=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==128 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==128 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==127,
      sin que ==128 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127 y ==128 en cero — y por eso la emisión
      calculada dice `dentroDeRango=false` sobre el total, tal como sale arriba, sin
      afirmar igualdad con el rango para ese total ni presentar A67 como emisor de
      subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0**

      con 118 términos cada suma, verificados término a término con la cadena
      ==11..==128 de esta salida (los primeros 117 términos coinciden con la cadena
      ==11..==127 de A204 y el último, ==128, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127 y
      ==128 están en cero; ==108, ==120 y ==126 quedan fuera del rango [11-100]. La
      suma de los 103 sigue siendo 1663693 con los 34 ceros de A66 idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==121/==122/==123/==124/==125/==126/==127/==128 = 0/0/0/0/0/1/0/0 — un
      token por valor citado, sin heredar la ventana de A204 —; el 121 está en cero,
      el 122 en cero, el 123 en cero, el 124 en cero, el 125 en cero, el 126 aparece
      con 1 bloque, `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en
      BLOQUE (fuera del subconjunto)`, el 127 está en cero y el 128 está en cero,
      según las líneas A59 de esta corrida. El valor 120 está presente con 1 bloque,
      `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
      subconjunto en BLOQUE`, según su línea A59 de esta corrida; la ausencia 109..119
      en cero (y la de 101..107) sigue al 108 único, primer valor presente tras el 90,
      fuera ya del rango [11-100], cuyo último valor presente sigue siendo el 90. Esta
      observación es solo lectura en prosa del histograma de esta traza: el predicado
      ==128 sale únicamente del inventario, sin constante en código. Cita acotada
      como en A59–A204: lo fuerte es la agregación sobre las líneas/cierres emitidos
      de esta corrida; los flags internos NO son guardas independientes; y se mantiene
      la declaración de límite del alcanzador de A79 por bloque emitido (la identidad
      de un contaminador alcanzador no es recomputable externamente desde las líneas
      A45 no emitidas; verificación por inspección más reproducción numérica) — aquí
      no se emite ningún bloque, así que no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas sanas: 541 líneas
      de stdout y 9 de stderr en cada una; 116 líneas difieren en crudo, todas por
      campos de tiempo —28 claves temporales normalizadas, incluidos los derivados
      `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas difieren
      tras normalizar; `A205_RESUMEN` es idéntico en crudo en ambas, igual que las
      líneas `A203_RESUMEN`, `A203_CIENTOVEINTISEIS` y `A204_RESUMEN`, el stderr
      (9 líneas TEX1), las 103 líneas `A59_BLOQUE`, `A59_CENSO` (n=103,
      sumaPasosPropios=1663693) y `A66_TOTAL_CEROS` (34). En la misma corrida: A36
      `identicas=229` con `eqTraspasoWasm=true` gateando, y snapshots
      `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta
      traza/modelo: no se afirma por qué no hay bloques con 128 pasos ni viabilidad al
      «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y
      conteos intactos en la misma corrida sana se detallan en `recompilador/DISENO-A1.md` §8.

            - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	4.513s` / `ok  	nucleo/cpu	0.084s`.

    - `9bffeddd` + `5d19b220` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPorBloque40[clave] != 129` sobre el inventario de A59 (acumulador
      derivado del mapa `pasosPorBloque40[clave]`, sin hardcodear
      claves/conteos/pasos), **ningún bloque emitido** en esta traza, sin forzar
      ninguno, con el camino genérico por-bloque aplicado a cada clave del
      inventario. Nota: ==129 queda fuera del rango [11-100] de A67; desglose
      abajo entre el subtotal [11-100] exacto y el total de la cadena. La cadena
      se cita hasta ==129 (el valor medido de esta tarea), sin heredar la
      etiqueta de la sección anterior.

      Predicado exacto `pasosPorBloque40[clave] != 129` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A206_CIENTOVEINTINUEVE` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoVeintinuevePasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoVeintinuevePasos` con el valor medido y 117 campos de la
      cadena ==11..==127; los 119 términos de la suma ==11..==129 son de la
      enumeración, no del resumen:

      `A206_RESUMEN cientoVeintinuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
      docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
      dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
      diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
      veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
      veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
      treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1
      treintasietePasosA114=0 treintaochoPasosA115=0 treintinuevePasosA116=0
      cuarentaPasosA117=0 cuarentaunPasosA118=0 cuarentadosPasosA119=0
      cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
      cuarentainuevePasosA126=0 cincuentaPasosA127=0 cincuentaunPasosA128=0
      cincuentadosPasosA129=0 cincuentatresPasosA130=0
      cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0
      cincuentaseisPasosA133=0 cincuentasietePasosA134=0
      cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1
      sesentacuatroPasosA141=0 sesentacincoPasosA142=1 sesentaseisPasosA143=0
      sesentasietePasosA144=0 sesentaochoPasosA145=0 sesentanuevePasosA146=0
      setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1
      setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
      setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
      ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
      ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
      noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
      noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0
      cienPasosA177=0 cientounPasosA178=0 cientodosPasosA179=0
      cientotresPasosA180=0 cientocuatroPasosA181=0 cientocincoPasosA182=0
      cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0
      cientodocePasosA189=0 cientotrecePasosA190=0 cientocatorcePasosA191=0
      cientoquincePasosA192=0 cientodieciseisPasosA193=0
      cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1
      cientoveintiunoPasosA198=0 cientoveintidosPasosA199=0
      cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 cientoVeintisietePasos=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==129 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==129 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==128,
      sin que ==129 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127, ==128 y ==129 en cero — y por eso la
      emisión calculada dice `dentroDeRango=false` sobre el total, tal como sale
      arriba, sin afirmar igualdad con el rango para ese total ni presentar A67 como
      emisor de subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0**

      con 119 términos cada suma, verificados término a término con la cadena
      ==11..==129 de esta salida (los primeros 118 términos coinciden con la cadena
      ==11..==128 de A205 y el último, ==129, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
      ==128 y ==129 están en cero; ==108, ==120 y ==126 quedan fuera del rango
      [11-100]. La suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
      idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==121/==122/==123/==124/==125/==126/==127/==128/==129 =
      0/0/0/0/0/1/0/0/0 — un token por valor citado, sin heredar la ventana de A205 —;
      el 121 está en cero, el 122 en cero, el 123 en cero, el 124 en cero, el 125 en
      cero, el 126 aparece con 1 bloque, `thumb:0x62A7E`, grupo `emisor:
      desplazamiento por registro en BLOQUE (fuera del subconjunto)`, el 127 está en
      cero, el 128 está en cero y el 129 está en cero, según las líneas A59 de esta
      corrida. El valor 120 está presente con 1 bloque, `thumb:0x6020A`, grupo
      `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su
      línea A59 de esta corrida; la ausencia 109..119 en cero (y la de 101..107) sigue
      al 108 único, primer valor presente tras el 90, fuera ya del rango [11-100],
      cuyo último valor presente sigue siendo el 90. Esta observación es solo lectura
      en prosa del histograma de esta traza: el predicado ==129 sale únicamente del
      inventario, sin constante en código. Cita acotada como en A59–A205: lo fuerte
      es la agregación sobre las líneas/cierres emitidos de esta corrida; los flags
      internos NO son guardas independientes; y se mantiene la declaración de límite
      del alcanzador de A79 por bloque emitido (la identidad de un contaminador
      alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
      verificación por inspección más reproducción numérica) — aquí no se emite
      ningún bloque, así que no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas
      sanas: 542 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
      crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
      los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas difieren
      tras normalizar; `A206_RESUMEN` es idéntico en crudo en ambas, igual que las
      líneas `A203_RESUMEN`, `A203_CIENTOVEINTISEIS`, `A204_RESUMEN`, `A205_RESUMEN`,
      el stderr (9 líneas TEX1), las 103 líneas `A59_BLOQUE`, `A59_CENSO` (n=103,
      sumaPasosPropios=1663693) y `A66_TOTAL_CEROS` (34). En la misma corrida: A36
      `identicas=229` con `eqTraspasoWasm=true` gateando, y snapshots
      `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta
      traza/modelo: no se afirma por qué no hay bloques con 129 pasos ni viabilidad
      al «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y
      conteos intactos en la misma corrida sana se detallan en `recompilador/DISENO-A1.md` §8.

      Hashes citados y alcanzables desde esta corrida (sha256; verificables con
      `grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
      para el stderr): `A206_RESUMEN` → `73d1ce255ea4a6f5b20a4b7f6d246d2a2437eb6342afe3754e51d5a9fa4437ad`;
      `A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
      son idénticos en las dos corridas sanas.

            - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	5.699s` / `ok  	nucleo/cpu	0.013s`.

    - `a11c0d19` + `20de1286` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPorBloque40[clave] != 130` sobre el inventario de A59 (acumulador
      derivado del mapa `pasosPorBloque40[clave]`, sin hardcodear
      claves/conteos/pasos), **ningún bloque emitido** en esta traza, sin forzar
      ninguno, con el camino genérico por-bloque aplicado a cada clave del
      inventario. Nota: ==130 queda fuera del rango [11-100] de A67; desglose
      abajo entre el subtotal [11-100] exacto y el total de la cadena. La cadena
      se cita hasta ==130 (el valor medido de esta tarea), sin heredar la
      etiqueta de la sección anterior.

      Predicado exacto `pasosPorBloque40[clave] != 130` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A207_CIENTOTREINTA` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoTreintaPasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoTreintaPasos` con el valor medido y 117 campos de la
      cadena ==11..==127; ==128, ==129 y ==130 solo aparecen como términos de la
      enumeración dentro de `dentroDeRango`, no como campos del resumen. Los 120
      términos de la suma ==11..==130 son de la enumeración, no del resumen:

      `A207_RESUMEN cientoTreintaPasos=0 sumaPasosBloques=0 oncePasosA88=1
      docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
      dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
      diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
      veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
      veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0
      treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0
      treintaseisPasosA113=1 treintasietePasosA114=0
      treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0
      cuarentaunPasosA118=0 cuarentadosPasosA119=0 cuarentaunPasosA120=0
      cuarentaunoPasosA121=0 cuarentadosPasosA122=0 cuarentaunPasosA123=0
      cuarentaunPasosA124=0 cuarentaunPasosA125=0
      cuarentainuevePasosA126=0 cincuentaPasosA127=0
      cincuentaunPasosA128=0 cincuentadosPasosA129=0
      cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
      cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
      cincuentasietePasosA134=0 cincuentaochoPasosA135=0
      cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
      sesentadosPasosA139=0 sesentatresPasosA140=1
      sesentacuatroPasosA141=0 sesentacincoPasosA142=1
      sesentaseisPasosA143=0 sesentasietePasosA144=0
      sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
      setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
      setentacuatroPasosA151=0 setentacincoPasosA152=1
      setentaseisPasosA153=0 setentasietePasosA154=0
      setentaochoPasosA155=0 setentanuevePasosA156=0 ochentaPasosA157=0
      ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0
      ochentacuatroPasosA161=0 ochentacincoPasosA162=0
      ochentaseisPasosA163=0 ochentasietePasosA164=0
      ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
      noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
      noventacuatroPasosA171=0 noventacincoPasosA172=0
      noventiseisPasosA173=0 noventasietePasosA174=0
      noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
      cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0
      cientocuatroPasosA181=0 cientocincoPasosA182=0 cientoseisPasosA183=0
      cientosietePasosA184=0 cientochoPasosA185=1 cientonuevePasosA186=0
      cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
      cientotrecePasosA190=0 cientocatorcePasosA191=0
      cientoquincePasosA192=0 cientodieciseisPasosA193=0
      cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1
      cientoveintiunoPasosA198=0 cientoveintidosPasosA199=0
      cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1
      cientoVeintisietePasos=0 rango11100A67Bloques=23
      rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==130 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==130 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==129,
      sin que ==130 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127, ==128, ==129 y ==130 en cero — y
      por eso la emisión calculada dice `dentroDeRango=false` sobre el total, tal
      como sale arriba, sin afirmar igualdad con el rango para ese total ni presentar
      A67 como emisor de subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0**

      con 120 términos cada suma, verificados término a término con la cadena
      ==11..==130 de esta salida (los primeros 119 términos coinciden con la cadena
      ==11..==129 de A206 y el último, ==130, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
      ==128, ==129 y ==130 están en cero; ==108, ==120 y ==126 quedan fuera del
      rango [11-100]. La suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
      idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==122/==123/==124/==125/==126/==127/==128/==129/==130 =
      0/0/0/0/1/0/0/0/0 — un token por valor citado, sin heredar la ventana de A206 —;
      el 122 está en cero, el 123 en cero, el 124 en cero, el 125 en cero, el 126
      aparece con 1 bloque, `thumb:0x62A7E`, grupo `emisor: desplazamiento por
      registro en BLOQUE (fuera del subconjunto)`, el 127 está en cero, el 128 en
      cero, el 129 en cero y el 130 en cero, según las líneas A59 de esta corrida. El
      valor 120 está presente con 1 bloque, `thumb:0x6020A`, grupo `emisor: operación
      blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, y el 108 con 1 bloque,
      `thumb:0x5FD62`, del mismo grupo, según sus líneas A59 de esta corrida; la
      ausencia 109..119 en cero (y la de 101..107) sigue al 108 único, primer valor
      presente tras el 90, fuera ya del rango [11-100], cuyo último valor presente
      sigue siendo el 90. Esta observación es solo lectura en prosa del histograma de
      esta traza: el predicado ==130 sale únicamente del inventario, sin constante en
      código. Cita acotada como en A59–A206: lo fuerte es la agregación sobre las
      líneas/cierres emitidos de esta corrida; los flags internos NO son guardas
      independientes; y se mantiene la declaración de límite del alcanzador de A79
      por bloque emitido (la identidad de un contaminador alcanzador no es
      recomputable externamente desde las líneas A45 no emitidas; verificación por
      inspección más reproducción numérica) — aquí no se emite ningún bloque, así que
      no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas
      sanas: 543 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
      crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
      los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas difieren
      tras normalizar; `A207_RESUMEN` es idéntico en crudo en ambas, igual que las
      líneas `A206_RESUMEN`, `A205_RESUMEN`, `A204_RESUMEN`, `A203_RESUMEN`,
      `A203_CIENTOVEINTISEIS`, el stderr (9 líneas TEX1), las 103 líneas
      `A59_BLOQUE`, `A59_CENSO` (n=103, sumaPasosPropios=1663693) y `A66_TOTAL_CEROS`
      (34). En la misma corrida: A36 `identicas=229` con `eqTraspasoWasm=true`
      gateando, y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000`
      intactos. Lectura acotada a esta traza/modelo: no se afirma por qué no hay
      bloques con 130 pasos ni viabilidad al «arreglar» bloque alguno (decisión D5
      fuera de alcance). Las equivalencias y conteos intactos en la misma corrida
      sana se detallan en `recompilador/DISENO-A1.md` §8.

      Hashes citados y alcanzables desde esta corrida (sha256; verificables con
      `grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
      para el stderr): `A207_RESUMEN` → `748a1728d62a3b947cfeb72408d282e98b89d83c1bab693d775779eaeb4e542f`;
      `A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
      son idénticos en las dos corridas sanas.

            - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	3.492s` / `ok  	nucleo/cpu	0.076s`.

    - `3cecd56b` + `e9b25b17` (corrección de la etiqueta `cientocatorcePasosA191` en el resumen) + `f08278f1` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPorBloque40[clave] != 131` sobre el inventario de A59 (acumulador
      derivado del mapa `pasosPorBloque40[clave]`, sin hardcodear
      claves/conteos/pasos), **ningún bloque emitido** en esta traza, sin forzar
      ninguno, con el camino genérico por-bloque aplicado a cada clave del
      inventario. Nota: ==131 queda fuera del rango [11-100] de A67; desglose
      abajo entre el subtotal [11-100] exacto y el total de la cadena. La cadena
      se cita hasta ==131 (el valor medido de esta tarea), sin heredar la
      etiqueta de la sección anterior.


      Predicado exacto `pasosPorBloque40[clave] != 131` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A208_CIENTOTREINTAUN` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoTreintaunPasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoTreintaunPasos` con el valor medido del predicado y 117
      campos de la cadena ==11..==127; ==128, ==129, ==130 y ==131 solo aparecen como
      términos de la enumeración dentro de `dentroDeRango`, no como campos del resumen.
      Los 121 términos de la suma ==11..==131 son de la enumeración, no del resumen:

      `A208_RESUMEN cientoTreintaunPasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
      trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0 dieciseisPasosA93=1 diecisietePasosA94=0
      dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
      veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
      treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
      treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0 cuarentaunPasosA118=0
      cuarentadosPasosA119=0 cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0 cuarentainuevePasosA126=0
      cincuentaPasosA127=0 cincuentaunPasosA128=0 cincuentadosPasosA129=0 cincuentatresPasosA130=0
      cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
      cincuentasietePasosA134=0 cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
      sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0 sesentaochoPasosA145=0
      sesentanuevePasosA146=0 setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
      setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0 ochentaPasosA157=0
      ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0 ochentaochoPasosA165=0
      ochentanuevePasosA166=0 noventaPasosA167=1 noventayunPasosA168=0 noventadosPasosA169=0
      noventatresPasosA170=0 noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
      cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0
      cientocincoPasosA182=0 cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
      cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
      cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1 cientoveintiunoPasosA198=0
      cientoveintidosPasosA199=0 cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 cientoVeintisietePasos=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==131 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==131 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==130,
      sin que ==131 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127, ==128, ==129, ==130 y ==131 en
      cero — y por eso la emisión calculada dice `dentroDeRango=false` sobre el total,
      tal como sale arriba, sin afirmar igualdad con el rango para ese total ni
      presentar A67 como emisor de subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130/==131

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0+0**

      con 121 términos cada suma, verificados término a término con la cadena
      ==11..==131 de esta salida (los primeros 120 términos coinciden con la cadena
      ==11..==130 de A207 y el último, ==131, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
      ==128, ==129, ==130 y ==131 están en cero; ==108, ==120 y ==126 quedan fuera
      del rango [11-100]. La suma de los 103 sigue siendo 1663693 con los 34 ceros de
      A66 idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==123/==124/==125/==126/==127/==128/==129/==130/==131 =
      0/0/0/1/0/0/0/0/0 — un token por valor citado, sin heredar la ventana de A207 —;
      el 123 está en cero, el 124 en cero, el 125 en cero, el 126 aparece con 1 bloque,
      `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en BLOQUE (fuera del
      subconjunto)`, el 127 está en cero, el 128 en cero, el 129 en cero, el 130 en
      cero y el 131 en cero, según las líneas A59 de esta corrida. El valor 120 está
      presente con 1 bloque, `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU
      46) fuera del subconjunto en BLOQUE`, y el 108 con 1 bloque, `thumb:0x5FD62`,
      del mismo grupo, según sus líneas A59 de esta corrida; la ausencia 109..119 en
      cero (y la de 101..107) sigue al 108 único, primer valor presente tras el 90,
      fuera ya del rango [11-100], cuyo último valor presente sigue siendo el 90.
      Esta observación es solo lectura en prosa del histograma de esta traza: el
      predicado ==131 sale únicamente del inventario, sin constante en código. Cita
      acotada como en A59–A207: lo fuerte es la agregación sobre las líneas/cierres
      emitidos de esta corrida; los flags internos NO son guardas independientes; y
      se mantiene la declaración de límite del alcanzador de A79 por bloque emitido
      (la identidad de un contaminador alcanzador no es recomputable externamente
      desde las líneas A45 no emitidas; verificación por inspección más reproducción
      numérica) — aquí no se emite ningún bloque, así que no hay bloque emitido que
      la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas
      sanas: 544 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
      crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
      los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas difieren
      tras normalizar; `A208_RESUMEN` es idéntico en crudo en ambas, igual que las
      líneas `A207_RESUMEN`, `A206_RESUMEN`, `A205_RESUMEN`, `A204_RESUMEN`,
      `A203_RESUMEN`, `A203_CIENTOVEINTISEIS`, el stderr (9 líneas TEX1), las 103
      líneas `A59_BLOQUE`, `A59_CENSO` (n=103, sumaPasosPropios=1663693) y
      `A66_TOTAL_CEROS` (34). En la misma corrida: A36 `identicas=229` con
      `eqTraspasoWasm=true` gateando, y snapshots `pasosPuro=1000000` /
      `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta traza/modelo: no se
      afirma por qué no hay bloques con 131 pasos ni viabilidad al «arreglar» bloque
      alguno (decisión D5 fuera de alcance). Las equivalencias y conteos intactos en
      la misma corrida sana se detallan en `recompilador/DISENO-A1.md` §8.

      Hashes citados y alcanzables desde esta corrida (sha256; verificables con
      `grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
      para el stderr): `A208_RESUMEN` → `bba3004fa96fc2fb9935acdb028e669f487574714319f3d223a5d77bf3276139`;
      `A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
      son idénticos en las dos corridas sanas.

            - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	15.305s` / `ok  	nucleo/cpu	0.185s`.

    - `1be60028` perfil + `f53cb1ae` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPorBloque40[clave] != 132` sobre el inventario de A59 (acumulador
      derivado del mapa `pasosPorBloque40[clave]`, sin hardcodear
      claves/conteos/pasos), **ningún bloque emitido** en esta traza, sin forzar
      ninguno, con el camino genérico por-bloque aplicado a cada clave del
      inventario. Nota: ==132 queda fuera del rango [11-100] de A67; desglose
      abajo entre el subtotal [11-100] exacto y el total de la cadena. La cadena
      se cita hasta ==132 (el valor medido de esta tarea), sin heredar la
      etiqueta de la sección anterior.


      Predicado exacto `pasosPorBloque40[clave] != 132` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A209_CIENTOTREINTADOS` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoTreintadosPasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoTreintadosPasos` con el valor medido del predicado y 117
      campos de la cadena ==11..==127; ==128, ==129, ==130, ==131 y ==132 solo aparecen
      como términos de la enumeración dentro de `dentroDeRango`, no como campos del
      resumen. Los 122 términos de la suma ==11..==132 son de la enumeración, no del
      resumen:

      `A209_RESUMEN cientoTreintadosPasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
      trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0 dieciseisPasosA93=1 diecisietePasosA94=0
      dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
      veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
      treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
      treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0 cuarentaunPasosA118=0
      cuarentadosPasosA119=0 cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0 cuarentainuevePasosA126=0
      cincuentaPasosA127=0 cincuentaunPasosA128=0 cincuentadosPasosA129=0 cincuentatresPasosA130=0
      cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
      cincuentasietePasosA134=0 cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
      sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0 sesentaochoPasosA145=0
      sesentanuevePasosA146=0 setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
      setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0 ochentaPasosA157=0
      ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0 ochentaochoPasosA165=0
      ochentanuevePasosA166=0 noventaPasosA167=1 noventayunPasosA168=0 noventadosPasosA169=0
      noventatresPasosA170=0 noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
      cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0
      cientocincoPasosA182=0 cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
      cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
      cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1 cientoveintiunoPasosA198=0
      cientoveintidosPasosA199=0 cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 cientoVeintisietePasos=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==132 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==132 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==131,
      sin que ==132 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127, ==128, ==129, ==130, ==131 y ==132
      en cero — y por eso la emisión calculada dice `dentroDeRango=false` sobre el
      total, tal como sale arriba, sin afirmar igualdad con el rango para ese total ni
      presentar A67 como emisor de subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130/==131/==132

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0+0+0**

      con 122 términos cada suma, verificados término a término con la cadena
      ==11..==132 de esta salida (los primeros 121 términos coinciden con la cadena
      ==11..==131 de A208 y el último, ==132, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
      ==128, ==129, ==130, ==131 y ==132 están en cero; ==108, ==120 y ==126 quedan
      fuera del rango [11-100]. La suma de los 103 sigue siendo 1663693 con los 34
      ceros de A66 idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==124/==125/==126/==127/==128/==129/==130/==131/==132 =
      0/0/1/0/0/0/0/0/0 — un token por valor citado, sin heredar la ventana de A208 —;
      el 124 está en cero, el 125 en cero, el 126 aparece con 1 bloque,
      `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en BLOQUE (fuera del
      subconjunto)`, el 127 está en cero, el 128 en cero, el 129 en cero, el 130 en
      cero, el 131 en cero y el 132 en cero, según las líneas A59 de esta corrida. La
      ventana se deriva del resumen de esta corrida, no de la sección anterior:
      `A209_RESUMEN` declara `cientoVeinticincoPasos=0`, `cientoVeintiseisPasos=1`,
      `cientoVeintisietePasos=0` y `cientoTreintadosPasos=0`, y la enumeración
      `dentroDeRango` pone ==124, ==128, ==129, ==130 y ==131 en cero; comprobación
      explícita: el 1 cae en la tercera posición de la ventana (==126), vector
      0/0/1/0/0/0/0/0/0. El valor 120 está presente con 1 bloque, `thumb:0x6020A`,
      grupo `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, y
      el 108 con 1 bloque, `thumb:0x5FD62`, del mismo grupo, según sus líneas A59 de
      esta corrida; la ausencia 109..119 en cero (y la de 101..107) sigue al 108 único,
      primer valor presente tras el 90, fuera ya del rango [11-100], cuyo último valor
      presente sigue siendo el 90. Esta observación es solo lectura en prosa del
      histograma de esta traza: el predicado ==132 sale únicamente del inventario, sin
      constante en código. Cita acotada como en A59–A208: lo fuerte es la agregación
      sobre las líneas/cierres emitidos de esta corrida; los flags internos NO son
      guardas independientes; y se mantiene la declaración de límite del alcanzador de
      A79 por bloque emitido (la identidad de un contaminador alcanzador no es
      recomputable externamente desde las líneas A45 no emitidas; verificación por
      inspección más reproducción numérica) — aquí no se emite ningún bloque, así que
      no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas
      sanas: 545 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
      crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
      los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo`—, y 0 líneas difieren tras normalizar;
      `A209_RESUMEN` es idéntico en crudo en ambas, igual que las líneas
      `A208_RESUMEN`, `A207_RESUMEN`, `A206_RESUMEN`, `A205_RESUMEN`,
      `A204_RESUMEN`, `A203_RESUMEN`, `A203_CIENTOVEINTISEIS`, el stderr (9 líneas
      TEX1), las 103 líneas `A59_BLOQUE`, `A59_CENSO` (n=103,
      sumaPasosPropios=1663693) y `A66_TOTAL_CEROS` (34). En la misma corrida: A36
      `identicas=229` con `eqTraspasoWasm=true` gateando, y snapshots
      `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta
      traza/modelo: no se afirma por qué no hay bloques con 132 pasos ni viabilidad al
      «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y
      conteos intactos en la misma corrida sana se detallan en
      `recompilador/DISENO-A1.md` §8.

      Hashes citados y alcanzables desde esta corrida (sha256; verificables con
      `grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
      para el stderr): `A209_RESUMEN` → `f0d2ffee2c768cb61a13f643c1e405b00826044b0706424ee263066ea6f36853`;
      `A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
      son idénticos en las dos corridas sanas.

            - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	13.892s` / `ok  	nucleo/cpu	0.105s`.
    - `8b2ae9f4` perfil + `41e96902` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPorBloque40[clave] != 133` sobre el inventario de A59 (acumulador
      derivado del mapa `pasosPorBloque40[clave]`, sin hardcodear
      claves/conteos/pasos), **ningún bloque emitido** en esta traza, sin forzar
      ninguno, con el camino genérico por-bloque aplicado a cada clave del
      inventario. Nota: ==133 queda fuera del rango [11-100] de A67; desglose
      abajo entre el subtotal [11-100] exacto y el total de la cadena. La cadena
      se cita hasta ==133 (el valor medido de esta tarea), sin heredar la
      etiqueta de la sección anterior.


      Predicado exacto `pasosPorBloque40[clave] != 133` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A210_CIENTOTREINTATRES` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoTreintatresPasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoTreintatresPasos` con el valor medido del predicado y 117
      campos de la cadena ==11..==127; ==128, ==129, ==130, ==131, ==132 y ==133 solo aparecen
      como términos de la enumeración dentro de `dentroDeRango`, no como campos del
      resumen. Los 123 términos de la suma ==11..==133 son de la enumeración, no del
      resumen:

      `A210_RESUMEN cientoTreintatresPasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
      trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0 dieciseisPasosA93=1 diecisietePasosA94=0
      dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
      veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
      treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
      treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0 cuarentaunPasosA118=0
      cuarentadosPasosA119=0 cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0 cuarentainuevePasosA126=0
      cincuentaPasosA127=0 cincuentaunPasosA128=0 cincuentadosPasosA129=0 cincuentatresPasosA130=0
      cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
      cincuentasietePasosA134=0 cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
      sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0 sesentaochoPasosA145=0
      sesentanuevePasosA146=0 setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
      setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0 ochentaPasosA157=0
      ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0 ochentaochoPasosA165=0
      ochentanuevePasosA166=0 noventaPasosA167=1 noventayunPasosA168=0 noventadosPasosA169=0
      noventatresPasosA170=0 noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
      cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0
      cientocincoPasosA182=0 cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
      cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
      cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1 cientoveintiunoPasosA198=0
      cientoveintidosPasosA199=0 cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 cientoVeintisietePasos=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==133 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==133 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==132,
      sin que ==133 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127, ==128, ==129, ==130, ==131, ==132
      y ==133 en cero — y por eso la emisión calculada dice `dentroDeRango=false` sobre el
      total, tal como sale arriba, sin afirmar igualdad con el rango para ese total ni
      presentar A67 como emisor de subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130/==131/==132/==133

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0+0+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0+0+0+0**

      con 123 términos cada suma, verificados término a término con la cadena
      ==11..==133 de esta salida (los primeros 122 términos coinciden con la cadena
      ==11..==132 de A209 y el último, ==133, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
      ==128, ==129, ==130, ==131, ==132 y ==133 están en cero; ==108, ==120 y ==126 quedan
      fuera del rango [11-100]. La suma de los 103 sigue siendo 1663693 con los 34
      ceros de A66 idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==125/==126/==127/==128/==129/==130/==131/==132/==133 =
      0/1/0/0/0/0/0/0/0 — un token por valor citado, sin heredar la ventana de A209 —;
      el 125 está en cero, el 126 aparece con 1 bloque,
      `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en BLOQUE (fuera del
      subconjunto)`, el 127 está en cero, el 128 en cero, el 129 en cero, el 130 en
      cero, el 131 en cero, el 132 en cero y el 133 en cero, según las líneas A59 de
      esta corrida. La ventana se deriva del resumen de esta corrida, no de la sección
      anterior: `A210_RESUMEN` declara `cientoVeinticincoPasos=0`,
      `cientoVeintiseisPasos=1`, `cientoVeintisietePasos=0` y
      `cientoTreintatresPasos=0`, y la enumeración `dentroDeRango` pone ==125, ==128,
      ==129, ==130, ==131, ==132 y ==133 en cero; comprobación explícita: el 1 cae en
      la segunda posición de la ventana (==126), contra `cientoVeintiseisPasos=1`,
      vector 0/1/0/0/0/0/0/0/0. El valor 120 está presente con 1 bloque, `thumb:0x6020A`,
      grupo `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, y
      el 108 con 1 bloque, `thumb:0x5FD62`, del mismo grupo, según sus líneas A59 de
      esta corrida; la ausencia 109..119 en cero (y la de 101..107) sigue al 108 único,
      primer valor presente tras el 90, fuera ya del rango [11-100], cuyo último valor
      presente sigue siendo el 90. Esta observación es solo lectura en prosa del
      histograma de esta traza: el predicado ==133 sale únicamente del inventario, sin
      constante en código. Cita acotada como en A59–A209: lo fuerte es la agregación
      sobre las líneas/cierres emitidos de esta corrida; los flags internos NO son
      guardas independientes; y se mantiene la declaración de límite del alcanzador de
      A79 por bloque emitido (la identidad de un contaminador alcanzador no es
      recomputable externamente desde las líneas A45 no emitidas; verificación por
      inspección más reproducción numérica) — aquí no se emite ningún bloque, así que
      no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas
      sanas: 546 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
      crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
      los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo`—, y 0 líneas difieren tras normalizar;
      `A210_RESUMEN` es idéntico en crudo en ambas, igual que las líneas
      `A209_RESUMEN`, `A208_RESUMEN`, `A207_RESUMEN`, `A206_RESUMEN`, `A205_RESUMEN`,
      `A204_RESUMEN`, `A203_RESUMEN`, `A203_CIENTOVEINTISEIS`, el stderr (9 líneas
      TEX1), las 103 líneas `A59_BLOQUE`, `A59_CENSO` (n=103,
      sumaPasosPropios=1663693) y `A66_TOTAL_CEROS` (34). En la misma corrida: A36
      `identicas=229` con `eqTraspasoWasm=true` gateando, y snapshots
      `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta
      traza/modelo: no se afirma por qué no hay bloques con 133 pasos ni viabilidad al
      «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y
      conteos intactos en la misma corrida sana se detallan en `recompilador/DISENO-A1.md` §8.

      Hashes citados y alcanzables desde esta corrida (sha256; verificables con
      `grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
      para el stderr): `A210_RESUMEN` → `74946d5d7ba27b11d64d0dc268aa9a67ec9b3af1cc5ce1f9edfaebab803e692d`;
      `A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
      son idénticos en las dos corridas sanas.

            - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	7.401s` / `ok  	nucleo/cpu	0.103s`.

    - `356afd67` perfil + `28d71c17` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPorBloque40[clave] != 134` sobre el inventario de A59 (acumulador
      derivado del mapa `pasosPorBloque40[clave]`, sin hardcodear
      claves/conteos/pasos), **ningún bloque emitido** en esta traza, sin forzar
      ninguno, con el camino genérico por-bloque aplicado a cada clave del
      inventario. Nota: ==134 queda fuera del rango [11-100] de A67; desglose
      abajo entre el subtotal [11-100] exacto y el total de la cadena. La cadena
      se cita hasta ==134 (el valor medido de esta tarea), sin heredar la
      etiqueta de la sección anterior.


      Predicado exacto `pasosPorBloque40[clave] != 134` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A211_CIENTOTREINTACUATRO` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoTreintacuatroPasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoTreintacuatroPasos` con el valor medido del predicado y 117
      campos de la cadena ==11..==127; ==128, ==129, ==130, ==131, ==132, ==133 y
      ==134 solo aparecen como términos de la enumeración dentro de `dentroDeRango`,
      no como campos del resumen. Los 124 términos de la suma ==11..==134 son de la
      enumeración, no del resumen:

      `A211_RESUMEN cientoTreintacuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
      trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0 dieciseisPasosA93=1 diecisietePasosA94=0
      dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
      veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
      treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
      treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0 cuarentaunPasosA118=0
      cuarentadosPasosA119=0 cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0 cuarentainuevePasosA126=0
      cincuentaPasosA127=0 cincuentaunPasosA128=0 cincuentadosPasosA129=0 cincuentatresPasosA130=0
      cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
      cincuentasietePasosA134=0 cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
      sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0 sesentaochoPasosA145=0
      sesentanuevePasosA146=0 setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
      setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0 ochentaPasosA157=0
      ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0 ochentaochoPasosA165=0
      ochentanuevePasosA166=0 noventaPasosA167=1 noventayunPasosA168=0 noventadosPasosA169=0
      noventatresPasosA170=0 noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
      cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0
      cientocincoPasosA182=0 cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
      cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
      cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1 cientoveintiunoPasosA198=0
      cientoveintidosPasosA199=0 cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 cientoVeintisietePasos=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==134 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==134 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==133,
      sin que ==134 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127, ==128, ==129, ==130, ==131, ==132,
      ==133 y ==134 en cero — y por eso la emisión calculada dice `dentroDeRango=false`
      sobre el total, tal como sale arriba, sin afirmar igualdad con el rango para ese
      total ni presentar A67 como emisor de subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130/==131/==132/==133/==134

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0+0+0+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0+0+0+0+0**

      con 124 términos cada suma, verificados término a término con la cadena
      ==11..==134 de esta salida (los primeros 123 términos coinciden con la cadena
      ==11..==133 de A210 y el último, ==134, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
      ==128, ==129, ==130, ==131, ==132, ==133 y ==134 están en cero; ==108, ==120 y
      ==126 quedan fuera del rango [11-100]. La suma de los 103 sigue siendo 1663693
      con los 34 ceros de A66 idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==126/==127/==128/==129/==130/==131/==132/==133/==134 =
      1/0/0/0/0/0/0/0/0 — un token por valor citado, sin heredar la ventana de A210 —;
      el 126 aparece con 1 bloque, `thumb:0x62A7E`, grupo `emisor: desplazamiento por
      registro en BLOQUE (fuera del subconjunto)`, y el 127, el 128, el 129, el 130,
      el 131, el 132, el 133 y el 134 están en cero, según las líneas A59 de esta
      corrida. La ventana se deriva del resumen de esta corrida, no de la sección
      anterior: `A211_RESUMEN` declara `cientoVeintiseisPasos=1`,
      `cientoVeintisietePasos=0` y `cientoTreintacuatroPasos=0`, y la enumeración
      `dentroDeRango` pone ==127, ==128, ==129, ==130, ==131, ==132, ==133 y ==134
      en cero; comprobación explícita: el 1 cae en la primera posición de la ventana
      (==126), contra `cientoVeintiseisPasos=1`, vector 1/0/0/0/0/0/0/0/0. El valor
      120 está presente con 1 bloque, `thumb:0x6020A`, grupo `emisor: operación
      blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, y el 108 con 1 bloque,
      `thumb:0x5FD62`, del mismo grupo, según sus líneas A59 de esta corrida; la
      ausencia 109..119 en cero (y la de 101..107) sigue al 108 único, primer valor
      presente tras el 90, fuera ya del rango [11-100], cuyo último valor presente
      sigue siendo el 90. Esta observación es solo lectura en prosa del histograma de
      esta traza: el predicado ==134 sale únicamente del inventario, sin constante en
      código. Cita acotada como en A59–A210: lo fuerte es la agregación sobre las
      líneas/cierres emitidos de esta corrida; los flags internos NO son guardas
      independientes; y se mantiene la declaración de límite del alcanzador de A79
      por bloque emitido (la identidad de un contaminador alcanzador no es
      recomputable externamente desde las líneas A45 no emitidas; verificación por
      inspección más reproducción numérica) — aquí no se emite ningún bloque, así que
      no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas
      sanas: 547 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
      crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
      los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo`—, y 0 líneas difieren tras normalizar;
      `A211_RESUMEN` es idéntico en crudo en ambas, igual que las líneas
      `A210_RESUMEN`, `A209_RESUMEN`, `A208_RESUMEN`, `A207_RESUMEN`, `A206_RESUMEN`,
      `A205_RESUMEN`, `A204_RESUMEN`, `A203_RESUMEN`, `A203_CIENTOVEINTISEIS`, el
      stderr (9 líneas TEX1), las 103 líneas `A59_BLOQUE`, `A59_CENSO` (n=103,
      sumaPasosPropios=1663693) y `A66_TOTAL_CEROS` (34). En la misma corrida: A36
      `identicas=229` con `eqTraspasoWasm=true` gateando, y snapshots
      `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta
      traza/modelo: no se afirma por qué no hay bloques con 134 pasos ni viabilidad al
      «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y
      conteos intactos en la misma corrida sana se detallan en `recompilador/DISENO-A1.md` §8.

      Hashes citados y alcanzables desde esta corrida (sha256; verificables con
      `grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
      para el stderr): `A211_RESUMEN` → `4f3a82f0888b4179ba178639edcd6a589d5ff8525caef72f89281b837b92883b`;
      `A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
      son idénticos en las dos corridas sanas.

            - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	0.951s` / `ok  	nucleo/cpu	0.010s`.

    - `eb9d3145` perfil + `d9984eed` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPorBloque40[clave] != 135` sobre el inventario de A59 (acumulador
      derivado del mapa `pasosPorBloque40[clave]`, sin hardcodear
      claves/conteos/pasos), **ningún bloque emitido** en esta traza, sin forzar
      ninguno, con el camino genérico por-bloque aplicado a cada clave del
      inventario. Nota: ==135 queda fuera del rango [11-100] de A67; desglose
      abajo entre el subtotal [11-100] exacto y el total de la cadena. La cadena
      se cita hasta ==135 (el valor medido de esta tarea), sin heredar la
      etiqueta de la sección anterior.


      Predicado exacto `pasosPorBloque40[clave] != 135` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A212_CIENTOTREINTACINCO` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoTreintacincoPasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoTreintacincoPasos` con el valor medido del predicado y 117
      campos de la cadena ==11..==127; ==128, ==129, ==130, ==131, ==132, ==133, ==134
      y ==135 solo aparecen como términos de la enumeración dentro de `dentroDeRango`,
      no como campos del resumen. Los 125 términos de la suma ==11..==135 son de la
      enumeración, no del resumen:

      `A212_RESUMEN cientoTreintacincoPasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
      trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0 dieciseisPasosA93=1 diecisietePasosA94=0
      dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
      veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
      treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
      treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0 cuarentaunPasosA118=0
      cuarentadosPasosA119=0 cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0 cuarentainuevePasosA126=0
      cincuentaPasosA127=0 cincuentaunPasosA128=0 cincuentadosPasosA129=0 cincuentatresPasosA130=0
      cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
      cincuentasietePasosA134=0 cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
      sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0 sesentaochoPasosA145=0
      sesentanuevePasosA146=0 setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
      setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0 ochentaPasosA157=0
      ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0 ochentaochoPasosA165=0
      ochentanuevePasosA166=0 noventaPasosA167=1 noventayunPasosA168=0 noventadosPasosA169=0
      noventatresPasosA170=0 noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
      cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0
      cientocincoPasosA182=0 cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
      cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
      cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1 cientoveintiunoPasosA198=0
      cientoveintidosPasosA199=0 cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 cientoVeintisietePasos=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==135 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==135 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==134,
      sin que ==135 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127, ==128, ==129, ==130, ==131, ==132,
      ==133, ==134 y ==135 en cero — y por eso la emisión calculada dice
      `dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar igualdad
      con el rango para ese total ni presentar A67 como emisor de subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130/==131/==132/==133/==134/==135

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0+0+0+0+0+0**

      con 125 términos cada suma, verificados término a término con la cadena
      ==11..==135 de esta salida (los primeros 124 términos coinciden con la cadena
      ==11..==134 de A211 y el último, ==135, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
      ==128, ==129, ==130, ==131, ==132, ==133, ==134 y ==135 están en cero; ==108,
      ==120 y ==126 quedan fuera del rango [11-100]. La suma de los 103 sigue siendo 1663693
      con los 34 ceros de A66 idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==127/==128/==129/==130/==131/==132/==133/==134/==135 =
      0/0/0/0/0/0/0/0/0 — un token por valor citado, sin heredar la ventana de A211 —;
      el 127, el 128, el 129, el 130, el 131, el 132, el 133, el 134 y el 135 están en
      cero, según las líneas A59 de esta corrida. La ventana se deriva del resumen de
      esta corrida, no de la sección anterior: `A212_RESUMEN` declara
      `cientoVeintiseisPasos=1` y `cientoVeintisietePasos=0`, y la enumeración
      `dentroDeRango` pone ==128, ==129, ==130, ==131, ==132, ==133, ==134 y ==135
      en cero; comprobación explícita: el 1 cae en ==126, inmediatamente antes de la
      ventana, que arranca en ==127, contra `cientoVeintiseisPasos=1` y
      `cientoVeintisietePasos=0`, vector 0/0/0/0/0/0/0/0/0. El valor 126 aparece con
      1 bloque, `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en BLOQUE
      (fuera del subconjunto)`, según su línea A59 de esta corrida; el 120 está
      presente con 1 bloque, `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU
      46) fuera del subconjunto en BLOQUE`, y el 108 con 1 bloque, `thumb:0x5FD62`,
      del mismo grupo, según sus líneas A59 de esta corrida; la ausencia 109..119 en
      cero (y la de 101..107) sigue al 108 único, primer valor presente tras el 90,
      fuera ya del rango [11-100], cuyo último valor presente sigue siendo el 90. Esta
      observación es solo lectura en prosa del histograma de esta traza: el predicado
      ==135 sale únicamente del inventario, sin constante en código. Cita acotada como
      en A59–A211: lo fuerte es la agregación sobre las líneas/cierres emitidos de
      esta corrida; los flags internos NO son guardas independientes; y se mantiene
      la declaración de límite del alcanzador de A79 por bloque emitido (la identidad
      de un contaminador alcanzador no es recomputable externamente desde las líneas
      A45 no emitidas; verificación por inspección más reproducción numérica) — aquí
      no se emite ningún bloque, así que no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas
      sanas: 548 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
      crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
      los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo`—, y 0 líneas difieren tras normalizar;
      `A212_RESUMEN` es idéntico en crudo en ambas, igual que las líneas
      `A211_RESUMEN`, `A210_RESUMEN`, `A209_RESUMEN`, `A208_RESUMEN`, `A207_RESUMEN`,
      `A206_RESUMEN`, `A205_RESUMEN`, `A204_RESUMEN`, `A203_RESUMEN`,
      `A203_CIENTOVEINTISEIS`, el stderr (9 líneas TEX1), las 103 líneas
      `A59_BLOQUE`, `A59_CENSO` (n=103, sumaPasosPropios=1663693) y
      `A66_TOTAL_CEROS` (34). En la misma corrida: A36
      `identicas=229` con `eqTraspasoWasm=true` gateando, y snapshots
      `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta
      traza/modelo: no se afirma por qué no hay bloques con 135 pasos ni viabilidad al
      «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y
      conteos intactos en la misma corrida sana se detallan en `recompilador/DISENO-A1.md` §8.

      Hashes citados y alcanzables desde esta corrida (sha256; verificables con
      `grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
      para el stderr): `A212_RESUMEN` → `6a88214ddfe732560b0003afaa2b1162d106c5baf55337c52949b111ed5801b0`;
      `A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
      son idénticos en las dos corridas sanas.

            - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	0.977s` / `ok  	nucleo/cpu	0.010s`.

    - `fe070f30` perfil + `5663207f` DISENO §8; sin push, sin enchufar, emisor y guarda intactos,
      predicado intacto, snapshots A26/A27 intactos: predicado exacto
      `pasosPorBloque40[clave] != 136` sobre el inventario de A59 (acumulador
      derivado del mapa `pasosPorBloque40[clave]`, sin hardcodear
      claves/conteos/pasos), **ningún bloque emitido** en esta traza, sin forzar
      ninguno, con el camino genérico por-bloque aplicado a cada clave del
      inventario. Nota: ==136 queda fuera del rango [11-100] de A67; desglose
      abajo entre el subtotal [11-100] exacto y el total de la cadena. La cadena
      se cita hasta ==136 (el valor medido de esta tarea), sin heredar la
      etiqueta de la sección anterior.

      ### A213 — bloques con exactamente 136 pasos propios (2026-12-21)

      Predicado exacto `pasosPorBloque40[clave] != 136` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A213_CIENTOTREINTASEIS` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoTreintaseisPasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoTreintaseisPasos` con el valor medido del predicado y 117
      campos de la cadena ==11..==127; ==128, ==129, ==130, ==131, ==132, ==133, ==134,
      ==135 y ==136 solo aparecen como términos de la enumeración dentro de
      `dentroDeRango`, no como campos del resumen. Los 126 términos de la suma ==11..==136
      son de la enumeración, no del resumen:

      `A213_RESUMEN cientoTreintaseisPasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
      trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0 dieciseisPasosA93=1 diecisietePasosA94=0
      dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
      veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
      treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
      treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0 cuarentaunPasosA118=0
      cuarentadosPasosA119=0 cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0 cuarentainuevePasosA126=0
      cincuentaPasosA127=0 cincuentaunPasosA128=0 cincuentadosPasosA129=0 cincuentatresPasosA130=0
      cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
      cincuentasietePasosA134=0 cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
      sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0 sesentaochoPasosA145=0
      sesentanuevePasosA146=0 setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
      setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0 ochentaPasosA157=0
      ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0 ochentaochoPasosA165=0
      ochentanuevePasosA166=0 noventaPasosA167=1 noventayunPasosA168=0 noventadosPasosA169=0
      noventatresPasosA170=0 noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
      cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0
      cientocincoPasosA182=0 cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
      cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
      cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1 cientoveintiunoPasosA198=0
      cientoveintidosPasosA199=0 cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 cientoVeintisietePasos=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==136 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==136 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==135,
      sin que ==136 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127, ==128, ==129, ==130, ==131, ==132,
      ==133, ==134, ==135 y ==136 en cero — y por eso la emisión calculada dice
      `dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar igualdad
      con el rango para ese total ni presentar A67 como emisor de subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130/==131/==132/==133/==134/==135/==136

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0+0+0+0+0+0+0**

      con 126 términos cada suma, verificados término a término con la cadena
      ==11..==136 de esta salida (los primeros 125 términos coinciden con la cadena
      ==11..==135 de A212 y el último, ==136, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
      ==128, ==129, ==130, ==131, ==132, ==133, ==134, ==135 y ==136 están en cero;
      ==108, ==120 y ==126 quedan fuera del rango [11-100]. La suma de los 103 sigue siendo 1663693
      con los 34 ceros de A66 idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==128/==129/==130/==131/==132/==133/==134/==135/==136 =
      0/0/0/0/0/0/0/0/0 — un token por valor citado, sin heredar la ventana de A212 —;
      el 128, el 129, el 130, el 131, el 132, el 133, el 134, el 135 y el 136 están en
      cero, según las líneas A59 de esta corrida. La ventana se deriva del resumen de
      esta corrida, no de la sección anterior: `A213_RESUMEN` declara
      `cientoVeintiseisPasos=1` y `cientoVeintisietePasos=0`, y la enumeración
      `dentroDeRango` pone ==128, ==129, ==130, ==131, ==132, ==133, ==134, ==135 y
      ==136 en cero; comprobación explícita: el 1 cae en ==126, dos posiciones antes
      de la ventana, que arranca en ==128, con ==127 en cero en medio, contra
      `cientoVeintiseisPasos=1` y `cientoVeintisietePasos=0`, vector 0/0/0/0/0/0/0/0/0.
      El valor 126 aparece con
      1 bloque, `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en BLOQUE
      (fuera del subconjunto)`, según su línea A59 de esta corrida; el 120 está
      presente con 1 bloque, `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU
      46) fuera del subconjunto en BLOQUE`, y el 108 con 1 bloque, `thumb:0x5FD62`,
      del mismo grupo, según sus líneas A59 de esta corrida; la ausencia 109..119 en
      cero (y la de 101..107) sigue al 108 único, primer valor presente tras el 90,
      fuera ya del rango [11-100], cuyo último valor presente sigue siendo el 90. Esta
      observación es solo lectura en prosa del histograma de esta traza: el predicado
      ==136 sale únicamente del inventario, sin constante en código. Cita acotada como
      en A59–A212: lo fuerte es la agregación sobre las líneas/cierres emitidos de
      esta corrida; los flags internos NO son guardas independientes; y se mantiene
      la declaración de límite del alcanzador de A79 por bloque emitido (la identidad
      de un contaminador alcanzador no es recomputable externamente desde las líneas
      A45 no emitidas; verificación por inspección más reproducción numérica) — aquí
      no se emite ningún bloque, así que no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas
      sanas: 549 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
      crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
      los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo`—, y 0 líneas difieren tras normalizar;
      `A213_RESUMEN` es idéntico en crudo en ambas, igual que las líneas
      `A212_RESUMEN`, `A211_RESUMEN`, `A210_RESUMEN`, `A209_RESUMEN`, `A208_RESUMEN`,
      `A207_RESUMEN`, `A206_RESUMEN`, `A205_RESUMEN`, `A204_RESUMEN`, `A203_RESUMEN`,
      `A203_CIENTOVEINTISEIS`, el stderr (9 líneas TEX1), las 103 líneas
      `A59_BLOQUE`, `A59_CENSO` (n=103, sumaPasosPropios=1663693) y
      `A66_TOTAL_CEROS` (34). En la misma corrida: A36
      `identicas=229` con `eqTraspasoWasm=true` gateando, y snapshots
      `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta
      traza/modelo: no se afirma por qué no hay bloques con 136 pasos ni viabilidad al
      «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y
      conteos intactos en la misma corrida sana se detallan en `recompilador/DISENO-A1.md` §8.

      Hashes citados y alcanzables desde esta corrida (sha256; verificables con
      `grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
      para el stderr): `A213_RESUMEN` → `39fe3ebc6d65910d7aa297f6c8dd8c1249a310c77680f98dd476a8f6f2bc0430`;
      `A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
      son idénticos en las dos corridas sanas.

            - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	0.972s` / `ok  	nucleo/cpu	0.012s`.

      ### A214 — bloques con exactamente 137 pasos propios (2026-12-21)

      Predicado exacto `pasosPorBloque40[clave] != 137` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A214_CIENTOTREINTAISIETE` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoTreintasietePasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoTreintasietePasos` con el valor medido del predicado y 117
      campos de la cadena ==11..==127; ==128, ==129, ==130, ==131, ==132, ==133, ==134,
      ==135, ==136 y ==137 solo aparecen como términos de la enumeración dentro de
      `dentroDeRango`, no como campos del resumen. Los 127 términos de la suma ==11..==137
      son de la enumeración, no del resumen:

      `A214_RESUMEN cientoTreintasietePasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
      trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0 dieciseisPasosA93=1 diecisietePasosA94=0
      dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
      veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
      treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
      treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0 cuarentaunPasosA118=0
      cuarentadosPasosA119=0 cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0 cuarentainuevePasosA126=0
      cincuentaPasosA127=0 cincuentaunPasosA128=0 cincuentadosPasosA129=0 cincuentatresPasosA130=0
      cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
      cincuentasietePasosA134=0 cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
      sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0 sesentaochoPasosA145=0
      sesentanuevePasosA146=0 setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
      setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0 ochentaPasosA157=0
      ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0 ochentaochoPasosA165=0
      ochentanuevePasosA166=0 noventaPasosA167=1 noventayunPasosA168=0 noventadosPasosA169=0
      noventatresPasosA170=0 noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
      cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0
      cientocincoPasosA182=0 cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
      cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
      cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1 cientoveintiunoPasosA198=0
      cientoveintidosPasosA199=0 cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 cientoVeintisietePasos=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==137 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==137 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==136,
      sin que ==137 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127, ==128, ==129, ==130, ==131, ==132,
      ==133, ==134, ==135, ==136 y ==137 en cero — y por eso la emisión calculada dice
      `dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar igualdad
      con el rango para ese total ni presentar A67 como emisor de subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130/==131/==132/==133/==134/==135/==136/==137

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0+0+0+0+0+0+0+0**

      con 127 términos cada suma, verificados término a término con la cadena
      ==11..==137 de esta salida (los primeros 126 términos coinciden con la cadena
      ==11..==136 de A213 y el último, ==137, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
      ==128, ==129, ==130, ==131, ==132, ==133, ==134, ==135, ==136 y ==137 están en cero;
      ==108, ==120 y ==126 quedan fuera del rango [11-100]. La suma de los 103 sigue siendo 1663693
      con los 34 ceros de A66 idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==129/==130/==131/==132/==133/==134/==135/==136/==137 =
      0/0/0/0/0/0/0/0/0 — un token por valor citado, sin heredar la ventana de A213 —;
      el 129, el 130, el 131, el 132, el 133, el 134, el 135, el 136 y el 137 están en
      cero, según las líneas A59 de esta corrida. La ventana se deriva del resumen de
      esta corrida, no de la sección anterior: `A214_RESUMEN` declara
      `cientoVeintiseisPasos=1` y `cientoVeintisietePasos=0`, y la enumeración
      `dentroDeRango` pone ==129, ==130, ==131, ==132, ==133, ==134, ==135, ==136 y
      ==137 en cero; comprobación explícita: el 1 cae en ==126, tres posiciones antes
      de la ventana, que arranca en ==129, con ==127 y ==128 en cero en medio, contra
      `cientoVeintiseisPasos=1`, `cientoVeintisietePasos=0` y `cientoTreintasietePasos=0`, vector 0/0/0/0/0/0/0/0/0.
      El valor 126 aparece con
      1 bloque, `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en BLOQUE
      (fuera del subconjunto)`, según su línea A59 de esta corrida; el 120 está
      presente con 1 bloque, `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU
      46) fuera del subconjunto en BLOQUE`, y el 108 con 1 bloque, `thumb:0x5FD62`,
      del mismo grupo, según sus líneas A59 de esta corrida; la ausencia 109..119 en
      cero (y la de 101..107) sigue al 108 único, primer valor presente tras el 90,
      fuera ya del rango [11-100], cuyo último valor presente sigue siendo el 90. Esta
      observación es solo lectura en prosa del histograma de esta traza: el predicado
      ==137 sale únicamente del inventario, sin constante en código. Cita acotada como
      en A59–A213: lo fuerte es la agregación sobre las líneas/cierres emitidos de
      esta corrida; los flags internos NO son guardas independientes; y se mantiene
      la declaración de límite del alcanzador de A79 por bloque emitido (la identidad
      de un contaminador alcanzador no es recomputable externamente desde las líneas
      A45 no emitidas; verificación por inspección más reproducción numérica) — aquí
      no se emite ningún bloque, así que no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas
      sanas: 550 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
      crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
      los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo`—, y 0 líneas difieren tras normalizar;
      `A214_RESUMEN` es idéntico en crudo en ambas, igual que las líneas
      `A213_RESUMEN`,
      `A212_RESUMEN`, `A211_RESUMEN`, `A210_RESUMEN`, `A209_RESUMEN`, `A208_RESUMEN`,
      `A207_RESUMEN`, `A206_RESUMEN`, `A205_RESUMEN`, `A204_RESUMEN`, `A203_RESUMEN`,
      `A203_CIENTOVEINTISEIS`, el stderr (9 líneas TEX1), las 103 líneas
      `A59_BLOQUE`, `A59_CENSO` (n=103, sumaPasosPropios=1663693) y
      `A66_TOTAL_CEROS` (34). En la misma corrida: A36
      `identicas=229` con `eqTraspasoWasm=true` gateando, y snapshots
      `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta
      traza/modelo: no se afirma por qué no hay bloques con 137 pasos ni viabilidad al
      «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y
      conteos intactos en la misma corrida sana se detallan en `recompilador/DISENO-A1.md` §8.

      Hashes citados y alcanzables desde esta corrida (sha256; verificables con
      `grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
      para el stderr): `A214_RESUMEN` → `d4699225bf2ddeddc3b506a22460e642ad29640ff624c5552ab0d67de88cdf6c`;
      `A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
      son idénticos en las dos corridas sanas.

            - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	0.987s` / `ok  	nucleo/cpu	0.010s`.

      ### A215 — bloques con exactamente 138 pasos propios (2026-12-21)

      Predicado exacto `pasosPorBloque40[clave] != 138` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A215_CIENTOTREINTAOCHO` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoTreintaOchoPasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoTreintaOchoPasos` con el valor medido del predicado y 117
      campos de la cadena ==11..==127; ==128, ==129, ==130, ==131, ==132, ==133, ==134,
      ==135, ==136, ==137 y ==138 solo aparecen como términos de la enumeración dentro de
      `dentroDeRango`, no como campos del resumen. Los 128 términos de la suma ==11..==138
      son de la enumeración, no del resumen:

      `A215_RESUMEN cientoTreintaOchoPasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
      trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0 dieciseisPasosA93=1 diecisietePasosA94=0
      dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
      veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
      treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
      treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0 cuarentaunPasosA118=0
      cuarentadosPasosA119=0 cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0 cuarentainuevePasosA126=0
      cincuentaPasosA127=0 cincuentaunPasosA128=0 cincuentadosPasosA129=0 cincuentatresPasosA130=0
      cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
      cincuentasietePasosA134=0 cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
      sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0 sesentaochoPasosA145=0
      sesentanuevePasosA146=0 setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
      setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0 ochentaPasosA157=0
      ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0 ochentaochoPasosA165=0
      ochentanuevePasosA166=0 noventaPasosA167=1 noventayunPasosA168=0 noventadosPasosA169=0
      noventatresPasosA170=0 noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
      cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0
      cientocincoPasosA182=0 cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
      cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
      cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1 cientoveintiunoPasosA198=0
      cientoveintidosPasosA199=0 cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 cientoVeintisietePasos=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==138 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==138 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==137,
      sin que ==138 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127, ==128, ==129, ==130, ==131, ==132,
      ==133, ==134, ==135, ==136, ==137 y ==138 en cero — y por eso la emisión calculada dice
      `dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar igualdad
      con el rango para ese total ni presentar A67 como emisor de subconjuntos. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130/==131/==132/==133/==134/==135/==136/==137/==138

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0+0+0+0+0+0+0+0+0**

      con 128 términos cada suma, verificados término a término con la cadena
      ==11..==138 de esta salida (los primeros 127 términos coinciden con la cadena
      ==11..==137 de A214 y el último, ==138, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
      ==128, ==129, ==130, ==131, ==132, ==133, ==134, ==135, ==136, ==137 y ==138 están en cero;
      ==108, ==120 y ==126 quedan fuera del rango [11-100]. La suma de los 103 sigue siendo 1663693
      con los 34 ceros de A66 idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==130/==131/==132/==133/==134/==135/==136/==137/==138 =
      0/0/0/0/0/0/0/0/0 — un token por valor citado, sin heredar la ventana de A214 —;
      el 130, el 131, el 132, el 133, el 134, el 135, el 136, el 137 y el 138 están en
      cero, según las líneas A59 de esta corrida. La ventana se deriva del resumen de
      esta corrida, no de la sección anterior: `A215_RESUMEN` declara
      `cientoVeintiseisPasos=1` y `cientoVeintisietePasos=0`, y la enumeración
      `dentroDeRango` pone ==130, ==131, ==132, ==133, ==134, ==135, ==136, ==137 y
      ==138 en cero; comprobación explícita: el 1 cae en ==126, cuatro posiciones antes
      de la ventana, que arranca en ==130, con ==127, ==128 y ==129 en cero en medio, contra
      `cientoVeintiseisPasos=1`, `cientoVeintisietePasos=0` y `cientoTreintaOchoPasos=0`, vector 0/0/0/0/0/0/0/0/0.
      El valor 126 aparece con
      1 bloque, `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en BLOQUE
      (fuera del subconjunto)`, según su línea A59 de esta corrida; el 120 está
      presente con 1 bloque, `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU
      46) fuera del subconjunto en BLOQUE`, y el 108 con 1 bloque, `thumb:0x5FD62`,
      del mismo grupo, según sus líneas A59 de esta corrida; la ausencia 109..119 en
      cero (y la de 101..107) sigue al 108 único, primer valor presente tras el 90,
      fuera ya del rango [11-100], cuyo último valor presente sigue siendo el 90. Esta
      observación es solo lectura en prosa del histograma de esta traza: el predicado
      ==138 sale únicamente del inventario, sin constante en código. Cita acotada como
      en A59–A214: lo fuerte es la agregación sobre las líneas/cierres emitidos de
      esta corrida; los flags internos NO son guardas independientes; y se mantiene
      la declaración de límite del alcanzador de A79 por bloque emitido (la identidad
      de un contaminador alcanzador no es recomputable externamente desde las líneas
      A45 no emitidas; verificación por inspección más reproducción numérica) — aquí
      no se emite ningún bloque, así que no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas
      sanas: 551 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
      crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
      los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo`—, y 0 líneas difieren tras normalizar;
      `A215_RESUMEN` es idéntico en crudo en ambas, igual que las líneas
      `A214_RESUMEN`,
      `A213_RESUMEN`,
      `A212_RESUMEN`, `A211_RESUMEN`, `A210_RESUMEN`, `A209_RESUMEN`, `A208_RESUMEN`,
      `A207_RESUMEN`, `A206_RESUMEN`, `A205_RESUMEN`, `A204_RESUMEN`, `A203_RESUMEN`,
      `A203_CIENTOVEINTISEIS`, el stderr (9 líneas TEX1), las 103 líneas
      `A59_BLOQUE`, `A59_CENSO` (n=103, sumaPasosPropios=1663693) y
      `A66_TOTAL_CEROS` (34). En la misma corrida: A36
      `identicas=229` con `eqTraspasoWasm=true` gateando, y snapshots
      `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta
      traza/modelo: no se afirma por qué no hay bloques con 138 pasos ni viabilidad al
      «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y
      conteos intactos en la misma corrida sana se detallan en `recompilador/DISENO-A1.md` §8.

      Hashes citados y alcanzables desde esta corrida (sha256; verificables con
      `grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
      para el stderr): `A215_RESUMEN` → `860091e976fc2bfa59093a8ad700ae0dcbb4bd0d84888b8b012e3960b849ed81`;
      `A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
      son idénticos en las dos corridas sanas.

            - Gate literal:
        `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	1.180s` / `ok  	nucleo/cpu	0.017s`.


      ### A216 — bloques con exactamente 139 pasos propios (2026-12-21)

      Predicado exacto `pasosPorBloque40[clave] != 139` sobre `lista59` (acumulador
      derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
      por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
      contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
      su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
      `A216_CIENTOTREINTANUEVE` no aparece en ninguna de las dos corridas sanas y el
      resumen declara `cientoTreintaNuevePasos=0` y `sumaPasosBloques=0`.

      El resumen lleva `cientoTreintaNuevePasos` con el valor medido del predicado y 117
      campos de la cadena ==11..==127; ==128, ==129, ==130, ==131, ==132, ==133,
      ==134, ==135, ==136, ==137, ==138 y ==139 solo aparecen como términos de la
      enumeración dentro de `dentroDeRango`, no como campos del resumen. Los 129
      términos de la suma ==11..==139 son de la enumeración, no del resumen:

      `A216_RESUMEN cientoTreintaNuevePasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
      trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0 dieciseisPasosA93=1 diecisietePasosA94=0
      dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
      veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
      veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
      treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0 treintatresPasosA110=0
      treintacuatroPasosA111=0 treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
      treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0 cuarentaunPasosA118=0
      cuarentadosPasosA119=0 cuarentaunPasosA120=0 cuarentaunoPasosA121=0 cuarentadosPasosA122=0
      cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0 cuarentainuevePasosA126=0
      cincuentaPasosA127=0 cincuentaunPasosA128=0 cincuentadosPasosA129=0 cincuentatresPasosA130=0
      cincuentacuatroPasosA131=1 cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
      cincuentasietePasosA134=0 cincuentaochoPasosA135=0 cincuentanuevePasosA136=0 sesentaPasosA137=1
      sesentaunPasosA138=0 sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
      sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0 sesentaochoPasosA145=0
      sesentanuevePasosA146=0 setentaPasosA147=1 setentaunPasosA148=0 setentadosPasosA149=0
      setentatresPasosA150=0 setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
      setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0 ochentaPasosA157=0
      ochentaunPasosA158=0 ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
      ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0 ochentaochoPasosA165=0
      ochentanuevePasosA166=0 noventaPasosA167=1 noventayunPasosA168=0 noventadosPasosA169=0
      noventatresPasosA170=0 noventacuatroPasosA171=0 noventacincoPasosA172=0 noventiseisPasosA173=0
      noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
      cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0
      cientocincoPasosA182=0 cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
      cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
      cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
      cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
      cientodiecinuevePasosA196=0 cientoveintePasosA197=1 cientoveintiunoPasosA198=0
      cientoveintidosPasosA199=0 cientoveintitresPasosA200=0 cientoveinticuatroPasosA201=0
      cientoVeinticincoPasos=0 cientoVeintiseisPasos=1 cientoVeintisietePasos=0
      rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`

      El resumen declara `dentroDeRango=false` tal como sale. OJO con la
      reconciliación, porque ==139 queda fuera del rango [11-100] de A67: (a) el
      subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
      exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
      ==91..==100 en cero), y (b) el total medido de la cadena ==11..==139 en esta
      corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==138,
      sin que ==139 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
      que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
      `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
      de él, con ==91..==100, ==121..==125, ==127, ==128, ==129, ==130, ==131, ==132,
      ==133, ==134, ==135, ==136, ==137, ==138 y ==139 en cero — y por eso la emisión
      calculada dice `dentroDeRango=false` sobre el total, tal como sale arriba, sin
      afirmar igualdad con el rango para ese total ni presentar A67 como emisor de
      subconjuntos. Atribución del recuento: `cientoTreintaNuevePasos=0` y
      `sumaPasosBloques=0` son campos medidos por este A216 en `A216_RESUMEN`, no
      heredados de A215; los 117 campos ==11..==127 y el subtotal 23/818 son de este
      mismo `A216_RESUMEN`, y los doce términos ==128..==139 se recomputan de las 103
      líneas `A59_BLOQUE` de esta corrida. Junto a

      ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130/==131/==132/==133/==134/==135/==136/==137/==138/==139

      presentes en la misma salida, en orden ascendente: conteos

      **1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0**

      y pasos

      **11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0+0+0+0+0+0+0+0+0+0**

      con 129 términos cada suma, verificados término a término con la cadena
      ==11..==139 de esta salida (los primeros 128 términos coinciden con la cadena
      ==11..==138 de A215 y el último, ==139, es 0 en ambas sumas); no se presenta
      A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
      ==128, ==129, ==130, ==131, ==132, ==133, ==134, ==135, ==136, ==137, ==138 y
      ==139 están en cero; ==108, ==120 y ==126 quedan fuera del rango [11-100]. La
      suma de los 103 sigue siendo 1663693 con los 34 ceros de A66 idénticos.

      **Observación de histograma (lectura en prosa de esta traza, recomputada en
      esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
      la ventana ==131/==132/==133/==134/==135/==136/==137/==138/==139 =
      0/0/0/0/0/0/0/0/0 — un token por valor citado, sin heredar la ventana de A215 —;
      el 131, el 132, el 133, el 134, el 135, el 136, el 137, el 138 y el 139 están en
      cero, según las líneas A59 de esta corrida. La ventana se deriva del resumen de
      esta corrida, no de la sección anterior: `A216_RESUMEN` declara
      `cientoVeintiseisPasos=1` y `cientoVeintisietePasos=0`, y la enumeración
      `dentroDeRango` pone ==131, ==132, ==133, ==134, ==135, ==136, ==137, ==138 y
      ==139 en cero; comprobación explícita: el 1 cae en ==126, cinco posiciones antes
      de la ventana, que arranca en ==131, con ==127, ==128, ==129 y ==130 en cero en
      medio, contra `cientoVeintiseisPasos=1`, `cientoVeintisietePasos=0` y
      `cientoTreintaNuevePasos=0`, vector 0/0/0/0/0/0/0/0/0. El valor 126 aparece con
      1 bloque, `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en BLOQUE
      (fuera del subconjunto)`, según su línea A59 de esta corrida; el 120 está
      presente con 1 bloque, `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU
      46) fuera del subconjunto en BLOQUE`, y el 108 con 1 bloque, `thumb:0x5FD62`,
      del mismo grupo, según sus líneas A59 de esta corrida; la ausencia 109..119 en
      cero (y la de 101..107) sigue al 108 único, primer valor presente tras el 90,
      fuera ya del rango [11-100], cuyo último valor presente sigue siendo el 90. Esta
      observación es solo lectura en prosa del histograma de esta traza: el predicado
      ==139 sale únicamente del inventario, sin constante en código. Cita acotada como
      en A59–A215: lo fuerte es la agregación sobre las líneas/cierres emitidos de
      esta corrida; los flags internos NO son guardas independientes; y se mantiene
      la declaración de límite del alcanzador de A79 por bloque emitido (la identidad
      de un contaminador alcanzador no es recomputable externamente desde las líneas
      A45 no emitidas; verificación por inspección más reproducción numérica) — aquí
      no se emite ningún bloque, así que no hay bloque emitido que la requiera.

      Determinismo declarado en esta traza con recuentos medidos en dos corridas
      sanas: 552 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
      crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
      los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
      `tiempoMixtoTramo`/`tiempoPuroTramo`—, y 0 líneas difieren tras normalizar;
      `A216_RESUMEN` es idéntico en crudo en ambas, igual que las líneas
      `A215_RESUMEN`, `A214_RESUMEN`, `A213_RESUMEN`, `A212_RESUMEN`, `A211_RESUMEN`,
      `A210_RESUMEN`, `A209_RESUMEN`, `A208_RESUMEN`, `A207_RESUMEN`, `A206_RESUMEN`,
      `A205_RESUMEN`, `A204_RESUMEN`, `A203_RESUMEN`, `A203_CIENTOVEINTISEIS`, el
      stderr (9 líneas TEX1), las 103 líneas `A59_BLOQUE`, `A59_CENSO` (n=103,
      sumaPasosPropios=1663693) y `A66_TOTAL_CEROS` (34). En la misma corrida: A36
      `identicas=229` con `eqTraspasoWasm=true` gateando, y snapshots
      `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos. Lectura acotada a esta
      traza/modelo: no se afirma por qué no hay bloques con 139 pasos ni viabilidad al
      «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y
      conteos intactos en la misma corrida sana se detallan en `docs/agents/A.md`.

      Hashes citados y alcanzables desde esta corrida (convención explícita: sha256 de
      la línea tal cual la da `grep '<linea>' salida | sha256sum`, newline incluido, y
      `sha256sum salida.err` para el stderr): `A216_RESUMEN` → `f64085dd91f033618f28b7320e8ba750201ab8a50a60dff48364d27f4d7ede8b`;
      `A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
      son idénticos en las dos corridas sanas.

      Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	0.960s` / `ok  	nucleo/cpu	0.010s`.
