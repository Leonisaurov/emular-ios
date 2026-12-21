# A1 — Recompilador dinámico general: diseño del prototipo

> Estado: prototipo en Go (IR propia ejecutable en `bloques.go`), **no activo
> por defecto**. El intérprete (`cpu.Interpretador`) sigue siendo la
> referencia y la ruta por defecto (D5). Nada de este diseño se enchufa al
> motor sin benchmark que lo justifique (ver `docs/BENCH-D5.md`).

## 1. Problema heredado (estado tras A2)

Datos previos (`docs/RECOMPILACION-D5.md` §Límite): el traductor existente
(`wasm.go`) cubre ~4 % ponderado del IPA real, con racha media 0,04
instrucciones recompilables consecutivas, y admite como máximo un bucle hacia
atrás y una rama hacia adelante por rutina. No hay fragmentos calientes
contiguos que recompilar con ese modelo: hace falta descubrir **bloques
básicos** por el flujo de control real, no rutinas lineales.

Estado tras A2/A3 (`recompilador/perfil`): esos datos heredados (4 %
ponderado / racha 0,04 / híbrido 0-de-360 a 1,25M pasos/s) quedan **NO
reverificados en condiciones equivalentes estrictas** —predicado y ventana
distintos—. Con A3 el instrumento corre la ventana larga reproducible de
10 000 000 pasos del bucle del arnés (sin inyectar entrada: solo el patrón
de eventos `AtenderFlujoEventos` de `cmd/ipaejecutar`) y mide ponderada
4,57 % con predicado propio (bloque IR totalmente soportado) y universo
acotado por los topes del instrumento (maxBloques=0 en descubrimiento
principal, 64 en llamadas extra); dos corridas dan métricas idénticas. La
ventana de 417 pasos de A2 quedó como caso de arranque reproducible.

## 2. Alternativas evaluadas (criterio medible)

| Alternativa | Idea | Medida para decidir | Resultado en A1 |
|---|---|---|---|
| A. Directo A32/Thumb → WASM (existente) | Emisor WASM único sobre `cpu.Instruccion` (`compilar` en `wasm.go`) con frontends de decodificación A32/Thumb | Nº de grupos de operación en el emisor y re-emisiones de operando (ver párrafo siguiente); tests diferenciales por frontend | Funciona hoy en navegador, pero el descubrimiento es por rutina (1 bucle + 1 rama máx.) y añadir un segundo backend ejecutable (p. ej. ejecutor Go) exigiría reimplementar la semántica de esos grupos fuera de `wasm.go` |
| B. IR única + backend(s) | Decodificar a una IR pequeña compartida; un ejecutor/emisor por operación; el descubrimiento se hace una sola vez sobre la IR | Mismos tests diferenciales A32 y Thumb pasan por **un** camino; `Resumen` cuenta instrucciones soportadas/NoSoportadas/SVC por bloque; conteo de grupos en el párrafo siguiente | **Elegida para el prototipo**: `traducir`→IR + `EjecutarIR` en `bloques.go` (9 casos de operación en `traducir`); el backend WASM futuro consumiría la misma IR |
| C. Superinstrucciones sobre el intérprete | Fusionar pares frecuentes en el bucle interpretado | Pares (`IOS_PARES_OPS`) y pasos/s A/B | Fuera de A1: es optimización del intérprete, no recompilación; queda como vía si el perfil A2 muestra pares calientes cortos |

Número discriminante (verificable con grep sobre el estado A1, corrección
F4 de la crítica modo B): en `recompilador/wasm.go` hay 15 coincidencias de
`case cpu.Operacion`, de las que 11 grupos están en el switch del emisor
(`wasm.go:406` MOV, `:417` ADD/SUB, `:466` CMP, `:490` AND/ORR/EOR/BIC,
`:517` MVN, `:528` LDR, `:541` STR, `:553` BL, `:560` BX, `:565` B, `:573`
SVC), y **9 sitios de re-emisión** `fuente(instr)` (`wasm.go:410,427,444,452,
458,471,478,484,498`) solo para recalcular banderas. Un segundo backend
directo habría tenido que reimplementar esos 11 grupos; con IR el coste es
1 caso de traducción por operación en `traducir` (`bloques.go`) más 1
semántica compartida A32/Thumb en `EjecutarIR`. Esto discrimina en coste de
mantenimiento, no en velocidad: el discriminante de rendimiento (pasos/s
IR vs intérprete) queda **pendiente de A2** y no se afirma en este diseño.

Criterio de aceptación de B en este hito (medible, no opinable): el mismo
ejecutor IR reproduce el estado final (R0..R15 + CPSR, incluido PC) del
intérprete en (a) un bucle A32 con rama condicional hacia adelante y hacia
atrás, y (b) un bloque Thumb con IT. Si B no iguala al intérprete, no se
amplía el subconjunto; se corrige o se abandona.

## 3. Descubrimiento de bloques básicos (`DescubrirBloques`)

Clave de bloque: `{Dir, Thumb}` con `Dir` alineado (bit 0 a cero). El mismo
bytes en ARM y en Thumb son bloques distintos (interworking).

Líderes (inicio de bloque), por demanda desde un punto de entrada:

- el punto de entrada;
- el destino de toda rama directa (B/BL/BLX inmediato/CBZ/CBNZ), calculado
  como el intérprete: A32 `PC+8+desp`, Thumb `PC+4+desp`; BLX inmediato
  Thumb→ARM alinea el destino a palabra y produce clave A32
  (`DestinoARM`, ver `cpu/decodificador.go:1714`), BLX inmediato A32→Thumb
  clave Thumb;
- la instrucción siguiente a toda rama condicional y a todo SVC;
- la siguiente cuando el flujo cae en un líder ya conocido (el bloque
  anterior termina ahí sin terminador propio: `TerminoCaida`).

Un bloque termina en: rama directa o indirecta (B/BL/BX/BLX/CBZ/CBNZ/TBB/TBH),
SVC, instrucción que escribe PC (MOV/ADD a PC, LDR a PC, POP/LDM con PC en la
lista), instrucción inválida, o caída en el siguiente líder. Los destinos
indirectos **no** se inventan: el bloque queda con sucesor dinámico marcado y
la ejecución para en la frontera (§5).

Lista de miembros de cada bloque: se recorren en orden de descubrimiento
(anchura desde la entrada). Los `Sucesores` estáticos son claves ya
descubiertas; los dinámicos se resuelven al ejecutar. El recorrido acota
las instrucciones por bloque (`maxInstrsPorBloque`, corrección F2: sin cota,
un sled de NOPs/padding se recorrería entero en cada fase); al excederse,
error de descubrimiento.

**Contrato del punto de conexión (condición (2) de A2, exigible antes de
enchufar):** la única vía hacia un ejecutor real es
`DescubrirParaEjecucion(memoria, entrada, maxBloques, maxInstrsPorBloque)`,
que **falla si alguna cota es ≤ 0** — nunca descubre sin acotar el coste en
caliente. `DescubrirBloques`/`DescubrirBloquesConLimites` (que admiten «sin
límite») quedan para herramientas de análisis como el perfil A2, no para el
camino de ejecución.

### IT (Thumb)

Un bloque nunca se parte dentro de una secuencia IT: se fusiona la
instrucción IT con las `n` siguientes (máscara = nº de instrucciones) en el
mismo bloque, igual que `CompilarThumb` (`wasm.go:155`). A cada instrucción
fusionada se le asigna la condición de su posición IT y, salvo la última y
salvo CMP/CMN/TST/TEQ, se le suprime la actualización de banderas — espejo de
`cpu/interprete.go:240`. Una rama como última instrucción IT sí cierra el
bloque (es el patrón `ITT …; BLT destino` del intérprete) y el destino es
líder normal. Si una rama directa cae **en mitad** de una secuencia IT
fusionada, o una rama/SVC ocupan una posición IT que no es la última, el
descubrimiento devuelve error duro (corrección F1 de la crítica modo B): la
frontera perdería el ITSTATE —el intérprete lo lleva en sombra y lo escribe
en el CPSR al entrar/salir (`cpu/interprete.go:228`)— y la instrucción
siguiente se ejecutaría sin condición. La vía correcta es no recompilar esa
región: fallback íntegro al intérprete desde el inicio del bloque (§5). Un
SVC como **última** instrucción IT sí es frontera válida, porque la secuencia
se agota antes de la caída. Nota de fidelidad (diferencial A2): la IR
fusionada no materializa los bits ITSTATE del CPSR (condición estática por
instrucción); el intérprete sí los sincroniza en el CPSR
(`cpu/interprete.go:228`). Con SVC-última-IT no queda IT vivo tras la
frontera, así que la diferencia es solo de espejo, no de ejecución.

## 4. IR (`InstrIR`)

IR mínima por instrucción (`bloques.go`): `Op` (MOV/ADD/SUB/CMP, lógicas
AND/ORR/EOR/BIC/MVN, LDR/STR de un registro, LDM/STM/PUSH/POP, B/BL/BLX/BXLR,
SVC, NoSoportada), condición ARM, Rn/Rd/Rm, tipo e inmediato ya decodificados
por `cpu.Decodificador` (incluida rotación del inmediato A32 y desplazamiento
del multiplicador), `ActualizarFlags`, PC y Thumb de origen. Desde A4 la IR
conserva además ancho/signo/writeback/post-indexado/offset-por-registro
para LDR/STR (incl. LDRB/STRB/LDRH/STRH/LDRSB/LDRSH; LDR a PC sigue fuera:
salto dinámico) y la operación decodificada original (`OpCPU`) para
estadísticas del perfil. Desde A5 conserva también lista/modo/decremento
para LDM/STM/PUSH/POP (PC en lista = terminador indirecto que sí se ejecuta
y salta por el bit 0, como en el intérprete). Reutilizar `cpu.Instruccion` como IR cruda se
descartó: filtra campos ajenos (VFP, NEON) y acopla el backend a la
representación del intérprete; la IR propia es el contrato estable entre
descubrimiento y backend (hoy ejecutor Go de referencia, mañana emisor WASM).

El ejecutor de referencia aplica la semántica de las ops soportadas
(banderas N/Z/C/V con acarreo del desplazador, igual que
`cpu/interprete.go:905` y `:1024`; direccionamiento de memoria igual que
`cpu/interprete.go:694` ejecutarMemoria, incluido el literal Thumb y el
writeback tras el acceso) directamente sobre `*core.Registros` y la
`core.Memoria32` recibida. No toca `cpu.*`: el contrato
intérprete↔prototipo es solo estado y memoria.

API de bloques (decisión ejecutada en A5, alcance corregido en A6):
`Descubrir*`/`Ejecutar*` exigen cotas positivas —`DescubrirBloques*` falla
con `maxBloques<=0` o `maxInstrsPorBloque<=0`, y `EjecutarIR` devuelve
frontera límite inmediata con `maxInstrs<=0` sin ejecutar nada—. Dentro de
esta API no hay vía «sin límite» que un futuro enchufe pueda tomar por
accidente: el análisis pasa cotas grandes explícitas (perfil: 1 000 000 de
bloques en el descubrimiento principal).
`DescubrirParaEjecucion`/`EjecutarParaEjecucion` quedan como punto de
conexión nominal con la misma exigencia reforzada (memoria y bloques no
nil incluidos). **Fuera de este alcance**: `CompilarA32`/`CompilarThumb`
(`wasm.go`) no tienen cota de tamaño de programa —limitación conocida del
traductor histórico, no corregida aquí— y esta afirmación no los cubre.
Nada está enchufado por defecto.

## 5. Fronteras y fallback preciso

La ejecución por bloques devuelve un `Frontera` con el estado ya parado
**antes** de la instrucción frontera (PC exacto, registros y CPSR de las
instrucciones previas ya aplicados):

- `FronteraSVC`: SVC no ejecutado; el llamador lo atiende (HLE) y reanuda
  donde quedó — el marco `entrar/salir` de `wasm.go:647` es el análogo WASM
  ya existente para esta misma frontera. Solo es alcanzable para un SVC
  fuera de IT o como última instrucción IT; un SVC en mitad de un IT es
  error de descubrimiento (F1, §3), nunca una frontera silenciosa.
- `FronteraNoSoportada`: op fuera del subconjunto IR, acceso LDR/STR fuera
  de rango o sin memoria; PC en esa instrucción y estado intacto de esa
  instrucción (en fuera-de-rango esto diverge a propósito del intérprete,
  que avanza el PC en error). Fuera de una secuencia IT, reanudar con el
  intérprete en ese PC es correcto. **Dentro** de una secuencia IT no lo
  es: la ITSTATE del intérprete (en sombra) solo se reconstruye ejecutando
  la secuencia desde su inicio, y la IR fusionada no la materializa en el
  CPSR. Contrato con snapshot (diferencial ejecutado A5
  `TestBloquesReanudarMidIT`, con snapshot real de registros+memoria en la
  entrada del bloque): la IR trabaja sobre copias vivas y para mid-IT; al
  **restaurar el snapshot de entrada** y ejecutar con el intérprete se
  llega al mismo estado final que la referencia completa. Qué garantiza:
  equivalencia exacta del fallback mid-IT **con snapshot previo tomado en
  la entrada del bloque**. Qué no garantiza: reanudar en el PC de la
  frontera rompería la ITSTATE (el resto del IT se ejecutaría sin
  condición); sin snapshot no hay reanudación mid-IT válida.
- `FronteraIndirecta`: BX/BLX por registro o BX LR cuyo destino no es un
  bloque descubierto; PC ya fijado al destino y Thumb resuelto por el bit 0.
- `FronteraLimite`: presupuesto de bloques/instrucciones agotado.

Nunca se ejecuta parcialmente una instrucción frontera: o la instrucción IR
completa está soportada y se aplica, o se para antes con el PC en ella.
Esa es la propiedad que hace seguro intercalar prototipo e intérprete.

## 6. Subconjunto IR v3 y siguiente paso

Soportado en ejecución (A9): MOV, ADD, SUB, CMP, AND, ORR, EOR, BIC, MVN,
MOVW, MOVT, RSB, ADC, TST (inmediato, registro y registro desplazado, con
banderas salvo MOVW/MOVT que el intérprete no toca; ADC suma el carry de
entrada y TST nunca escribe destino, como el intérprete), B/BL directos,
BLX inmediato, BX LR, SVC como frontera, LDR/STR de un registro
(palabra/byte/media, con signo en cargas, offset inmediato ±, writeback,
post-indexado y offset por registro; LDR palabra a PC con interworking por
el bit 0 como LDM-PC, A10 —las cargas a PC no-palabra siguen fuera: el
intérprete solo salta en LDR palabra—), LDM/STM/PUSH/POP (todos los modos,
writeback con la base en la lista incluido el quirk anticipado del
intérprete, y PC en lista con interworking), CBZ/CBNZ (A6, familia
dominante del desglose: 211/735), la familia extender UXTB/SXTB/UXTH/SXTH
con acumulativos (A10), BLX por registro enlazando LR con interworking
(A11), MUL/MLA (A11), TBB/TBH por tabla (A12; fuera de rango = frontera
precisa, divergencia documentada frente al Leer8=0 del intérprete),
LDRD/STRD (A12) y coprocesador como no-op (A12: el intérprete solo emite
diagnóstico; la IR no emite el evento, divergencia solo observable ahí).
Todo lo demás (VFP/NEON…): `IROpNoSoportada` (descubierto, no ejecutado).

Garantía BLX-reg (A17, vía b ejecutada): la IR replica el estado
arquitectónico observable de BLX-reg (LR enlazado, PC y modo por el bit
0), pero **no** la contabilidad interna del intérprete tras un BLX
(`PorBLX`, `PilaLR`, `LRPrevio`, `LRBase` en `cpu/interprete.go`), que el
HLE usa para resolver el SVC siguiente a una entrada BLX. Por diseño, el
punto de conexión (`DescubrirParaEjecucion`/`EjecutarParaEjecucion`)
**rechaza toda ventana que contenga BLX por registro y SVC a la vez**
(error antes de ejecutar nada; fallback íntegro al intérprete, cuya
contabilidad sí gobierna ese SVC). Se eligió evitar frente a sincronizar
porque la IR para en toda frontera SVC de todos modos: replicar
`PorBLX`/`PilaLR` en el ejecutor solo serviría para el instante de la
parada, y el coste de hacerlo mal (LR del llamador corrompido en el SVC)
supera al del rechazo. `EjecutarIR` de bajo nivel sigue ejecutando
BLX-reg sin SVC (diferenciales A11); el emisor WASM sigue errorando
BL/BLX sin cambios.

Estado tras A6 (misma ventana determinista de 10M, predicado propio,
topes del instrumento como en §1; desglose `NOSOPORTADAS_POR_OP` en la
salida del perfil): ponderada 73,81 % (antes 73,18 % en A5), racha media
de visitas cubiertas 13,746, bloques compilables 1633/1992, no soportadas
524/8447 (vfp 123, movw 97, ldr 93, rsb 66, blx 46, tst 45…), y ejecución
IR caliente de **27 pasos en 5 bloques** —CBZ/CBNZ no está en la cadena
de arranque, así que el hot path no se mueve—. Sin afirmar velocidad ni
equivalencia con lo heredado (otro predicado/definición).

Estado tras A7 (MOVW/MOVT ya en la IR; misma ventana/predicado):
ponderada 73,81 % (visitas 7381486; +568 sobre A6), bloques compilables
1695/1992, no soportadas 427 (vfp 123 encabeza el desglose), pasosIR
caliente 27 en 5 bloques (sin cambio: MOVW no está en la cadena de
arranque). Sin afirmar velocidad.

Estado tras A10 (LDR-PC y extender en la IR; misma ventana/predicado):
ponderada 91,27 % (visitas 9127136), bloques compilables 1895/1992, no
soportadas 203 (vfp 123, blx 46, vfp-pila 14, mul 10, tbb 4…), pasosIR
caliente 27 en 5 bloques (la cadena de arranque ahora para por
sin-bloque, no por no-soportada). La decisión VFP sigue C con métrica
(§7: 0,12 % de visitas frente al umbral del 5 %, invariante en A10).

Estado tras A12 (TBB/TBH, LDRD/STRD y coproc-noop en la IR; misma
ventana/predicado): ponderada 91,70 % (visitas 9170131), bloques
compilables 1955/1992, no soportadas **137, todas de la familia VFP**
(vfp 123 + vfp-pila 14), pasosIR caliente 27 en 5 bloques (sin cambio;
BLX con Rm=15 verificado ejecutado en A32 y Thumb, sin rechazo del
decodificador). La decisión VFP sigue C con métrica (§7: 0,12 % de
visitas frente al umbral del 5 %, invariante en A12).

Siguiente acción concreta: con el desglose reducido a VFP, la única
familia pendiente es la decisión §7 (solo se reabre con ventana de
gameplay >5 %); el resto del trabajo es el backend WASM sobre la IR y la
medida A/B de velocidad frente al intérprete en igualdad de condiciones,
que este diseño aún no justifica por sí solo.

## 7. Decisión pendiente: banco VFP en la frontera IR (sin implementar)

El banco VFP (64 registros s/d como bits float32 y las banderas FPSCR)
vive en el objeto `cpu.Interpretador` (`VF`, `VFPS`:
`cpu/interprete.go:66,72`), **fuera** de `core.Registros` y de la memoria:
hoy `EjecutarIR` solo recibe registros+memoria, así que cualquier op VFP
sería incorrecta o incompleta en silencio. Opciones, con su coste
medible en esta ventana de 10M (vfp=123 y vfp-pila=14 instrucciones
descubiertas, 137/8447 = 1,6 % estático):

- **A. Estado VF en la frontera (snapshot).** El ejecutor recibe un
  `EstadoVF` (banco 256 B + banderas) que posee durante la corrida y
  devuelve al llamador en cada frontera; al volver al intérprete se copia
  a `Interpretador.VF`/`VFPS` (campos exportados). Coste medible: una
  copia de ~260 B por entrada/salida de ejecución IR (no por bloque: el
  banco persiste encadenado), frente a ~45-55 µs/bloque de descubrimiento
  frío medidos — despreciable en frío; en caliente hay que medirlo con el
  A/B que aún no existe. Riesgo: olvidar copiar en algún camino de
  frontera (cubrir con diferenciales de mezcla VFP/no-VFP).
- **B. Ops FP propias sobre el banco dentro del ejecutor.** Es la
  implementación natural de A por familias (VMOV/VLDR/VSTR primero,
  aritmética después): cada familia exige su diferencial ejecutado y la
  superficie del intérprete (`cpu/vfp.go`) es grande (redondeos, NaN,
  flags FPSCR). Coste: implementación+tests por familia, sin cota clara
  hoy porque **no se conocen las visitas ponderadas que caen en bloques
  con VFP** (el desglose cuenta instrucciones descubiertas, no visitas).
- **C. VFP siempre fallback (estado actual).** Coste medido hoy: 137
  instrucciones no compilables y todo bloque que las contiene queda
  fuera (clasificado no compilable). Coste cero de implementación y cero
  riesgo de divergencia FP.

**Recomendación (cerrada en A8 con métrica):** el perfil ya emite
`VISITAS_BLOQUES_VFP` (visitas en bloques con ≥1 instrucción
VFP/vfp-pila por `OpCPU`, predicado de compilable intacto). Umbral fijado
aquí: **>5 % de las visitas** de la ventana de 10M dispararía implementar
**A** (banco en el estado del ejecutor, copiado al intérprete en cada
frontera) y **B** incrementalmente (transferencias primero, aritmética
después, cada familia con su diferencial). Medido en A8 (x2 idéntico):
**11791 visitas = 0,12 %** (254 PCs únicas, 37 bloques) — muy por debajo
del umbral: **se mantiene C (fallback), sin implementar VFP**. Salvedad:
la ventana es arranque+menú sin entrada de gameplay; si una ventana de
partida (frente D) eleva esa cifra sobre el 5 %, la decisión se reabre
con la misma métrica.

## 8. Emisor IR→WASM del prototipo (A14, sin enchufar)

`recompilador/emisor.go` (`EmitirWASM`) traduce los bloques IR alcanzables
desde una entrada a un módulo WebAssembly. **No está enchufado al motor**
y no sustituye a `wasm.go`.

**ABI del módulo emitido:**

- Memoria lineal exportada (`memory`, 1 página). Marco en el offset 0:
  r0..r15 como 16 palabras little-endian en 0..63 y el CPSR en 64.
- `run()` sin parámetros: carga el marco a globales (r0-r15, N/Z/C/V como
  enteros 0/1, temporales e id de bloque), ejecuta un dispatcher por
  id de bloque sobre una función WASM por bloque básico, y guarda
  registros+CPSR de vuelta (conservando los bits bajos del CPSR del
  marco). El PC no es resultado: vive en el id de bloque; BX LR sale con
  id=-1. Las lecturas de r15 como operando se materializan como la
  constante PC+8 (A32) o PC+4 (Thumb) de la instrucción, igual que
  `leerRegistro` del intérprete.

**Subconjunto emitido:** MOV/MOVW/MOVT, ADD/SUB/CMP, AND/ORR/EOR/BIC/MVN,
RSB/ADC/TST (con el carry del desplazador cuando hay banderas; shifts
inmediatos sí, por registro no), B condicional/incondicional, CBZ/CBNZ,
BL directo y BLX inmediato (A19; A32→Thumb y Thumb→ARM con el bit 0 de
LR solo en DestinoARM) con pila de retorno en globales (profundidad 64; el
desborde es frontera estado=1 con id=-2 sin ejecutar la llamada) y BX LR
como retorno que desapila (o salida con id=-1 si la pila está vacía),
condiciones ARM/IT envolviendo instrucciones, LDR/STR
simples (palabra/byte/media, con signo en cargas, offset inmediato y por
registro con desplazamiento inmediato, post-indexado y writeback) y,
desde A16, pila LDM/STM/PUSH/POP en todos los modos (writeback según
`ejecutarBloqueIR`, incluida la base en lista) y dobles palabra
LDRD/STRD con chequeo de rango de 8 bytes previo. Un acceso fuera de
rango **para antes de ejecutarse**: deja 1 en la palabra de estado del
marco (offset 68) e id=-2 exportado en el marco (offset 72), con el resto
del estado ya aplicado —frontera precisa, como `EjecutarIR`—; BX LR sale
con estado 0 e id=-1 también exportado en +72.

**Frontera explícita (error, nunca emisión silenciosa incorrecta):**
BLX por registro y demás fronteras HLE salvo SVC (abajo), VFP/coproc,
extender, tablas TBB/TBH, cargas no-palabra a PC y cualquier terminador
indirecto distinto de BX LR, LDM/POP con PC o LDR palabra a PC. El test
`TestEmitirFueraDeSubconjunto` fija BLX-reg/LDRB-PC/STR-PC como errores;
BL (directo) se emite desde A18 y BLX inmediato desde A19 con retorno
por la pila del dispatcher (diferenciales Node: llamada simple con
continuación, BL anidado, BLX A32→Thumb, BLX Thumb→ARM y anidado BLX→BL;
destino ausente del conjunto emitido = error). PC en lista se emite desde
A20 vía id dinámico y LDR palabra a PC desde A24 por el mismo mecanismo:
el valor cargado se resuelve en ejecución contra cada clave emitida
(dir+modo, bit 0 = interworking); sin coincidencia, frontera
estado=1/id=-2 sin ejecutar a ciegas. SVC se emite desde A24 como
frontera de estado estado=1/id=-2 **antes** del SVC (con condición
falsa cae a la caída, como la IR), nunca ejecutado dentro del módulo.
Política de sucesores (A24, cerrada): el emisor exige todo sucesor
estático de cada bloque emitido dentro del mapa recibido —si falta, la
emisión de ese bloque falla claro («bloque sucesor … no descubierto»)— y
el llamador aporta el conjunto cerrado; `EmitirWASM` emite todo el mapa
recibido (orden determinista por clave), no solo el alcance estático
desde la entrada. Memoria lineal: 1 página por defecto o
`EmitirWASMConPaginas` multipágina (A24, `paginas` en 1..65536, ≤0
error); los chequeos de rango usan `memory.size` en ejecución.

**Verificación ejecutable (A14/A15):** `TestEmitirWASMNodeBloques`
instancia el módulo en Node (v22 en esta VM; sin node el test salta con
mensaje), ejecuta bloque recto A32, bucle CBZ Thumb y condicional IT
(tomado/no tomado), y compara r0-r14+CPSR contra `EjecutarIR` —en verde—.
A15 añade: memoria (`TestEmitirWASMMemoria`: writeback, STR con base en el
destino, offset por registro y fuera de rango con estado=1, comparando
también la memoria afectada), CMP desbordado con V=1 + MOVS con shifter
(conserva V, CPSR completo) y bucle CBZ de 3 iteraciones reales del
dispatcher (contador 3→0, condiciones (a) y (b) del crítico A14).
A16 añade pila y dobles (`TestEmitirWASMPilaYLdrd`: todos los modos,
base-en-lista en ambos sentidos, PUSH/POP Thumb y frontera de 8 bytes
sin efectos parciales, con centinelas intactas).

**Coste medido (sin afirmar velocidad de ejecución):** emisión mediana
2,9 µs por módulo de 3 bloques (n=201, test `TestEmitirCosteMediana`),
≈1 µs/bloque, frente al descubrimiento frío del perfil (~47 µs/bloque
en A12): emitir es ~50× más barato que descubrir. La velocidad de
ejecución del código emitido es A/B posterior en el motor, con el punto
de conexión, y no se afirma aquí.

**A/B en condiciones equivalentes (A21, instrumento `recompilador/perfil`,
ventana determinista de 10M pasos, mismo estado inicial):** ruta
intérprete 10M pasos en ~0,32-0,35 s (~28-31M pasos/s de la traza); ruta
conexión IR-Go (`EjecutarParaEjecucion`, no el emisor WASM) ejecuta **27
pasos en 5 bloques y para en frontera sin-bloque** (PC 0x132D58, stub dyld
no descubierto en el conjunto fusionado), con equivalencia exacta en esa
frontera (registros/CPSR/PC/modo/memoria completa iguales al intérprete
llevado al mismo paso). La ventana comparable termina ahí: el resto
(9 999 973 pasos) es fallback declarado, sin extrapolar velocidad de la
IR de 27 pasos ni mezclar descubrimiento/emisión con ejecución. Con
descubrimiento en frío aparte (~44-51 µs/bloque en las corridas A21), el
A/B no sostiene ninguna ventaja de velocidad de la ruta IR-Go en esta
ventana; extender la ventana comparable exige descubrir los destinos
dinámicos que hoy cortan en el paso 27. Corrección del crítico A21: el
tiempo caliente de la ruta de conexión se segrega en dos campos —
`tiempoGuardia` (el escaneo BLX+SVC sobre el conjunto completo, vía el
exportado `ComprobarVentanaBlxSVC`) y `tiempoCalientePuro` (solo
`EjecutarIR` tras pasar la guarda)—; medido en la ventana de 10M:
guardia 276,6 µs una vez por ventana frente a 33,9 µs de caliente puro
en 27 pasos. El `pasosPorSegundo` de la ruta IR se deriva solo del
caliente puro y sigue sin extrapolarse más allá de la frontera.

**Ventana dinámica (A22, solo instrumento `recompilador/perfil`):** al
parar en sin-bloque, si el destino (PC enmascarado + modo) fue observado
en la traza de 10M y no se añadió antes, se descubre desde ahí sobre la
memoria completa (el stub vive fuera de los segmentos del Mach-O, no en
la instantánea de código), se fusiona y se re-chequea la guarda
(cronometrada aparte en `tiempoGuardia` acumulado); ningún bloque se
inventa y el predicado de cobertura se publica desde la foto previa a la
extensión. Resultado determinista en dos corridas (solo varía TIEMPO):
`destinosAnadidos=1` (`arm:0x132D58:visitas=36`,
`bloquesDesdeDestino=2`, bloque destino `term=svc,svc=435,instrs=1`).
Semántica del campo (condición editorial del crítico A22, con el número
verificado por sonda fuera del commit): `bloquesDesdeDestino` son los
bloques del grafo descubierto desde el destino añadido (antes de
fusionar; netamente nuevos tras fusionar: 2) —suma de `len(nuevos)` por
descubrimiento, antes de que `fusionar` omita claves ya presentes; en
esta corrida ambas claves eran nuevas (`0x132D58` y su sucesor
`0x132D5C`), contra el «1» sugerido inicialmente, que la sonda descartó
(`SONDA nuevos=2 netos=2`). El nombre anterior `bloquesDescubiertos`
quedaba sustituido por este para no sugerir conteo neto tras fusionar.
La **nueva frontera declarada** es el rechazo de la guarda extendida en
la misma ventana ejecutada: paso 27 (`ejecutadosAntesFrontera=27`,
5 bloques), PC `0x132D58`. Antes de añadir la guarda pasaba
(`guardaPreBlxReg=true, guardaPreSVC=false`); con el bloque SVC añadido,
la ventana completa pasa a contener BLX-reg + SVC y §6 la rechaza antes
de ejecutar el destino. El instrumento diagnostica además
`blxRegPrefijoEjecutado=0`: el BLX-reg del mapa previo no se ejecutó en
el prefijo comparable; aun así la guarda vigente es sobre la ventana
completa, no por trayecto, y refinarla es decisión del punto de conexión
fuera del alcance solo-perfil de A22. Además el destino es en sí una
frontera SVC y `EjecutarIR` para antes de ella: superada la guarda,
pararía en el mismo PC con 27 ejecutadas. Precisión sobre el descuento
(condición editorial del crítico A22): el ajuste de
`ejecutadosAntesFrontera` es **genérico/hipotético** —solo restaría uno
si la frontera fuera SVC/NoSoportada (instrucción contada y no
ejecutada)— y **en A22 no se disparó**: `fr.Motivo=sin-bloque`, la SVC
nunca contó y el 27 ya excluye la SVC por construcción pre-extensión
(la ejecución paró antes de descubrirla). No se descontó nada en esta
corrida. Equivalencia
exacta en esta frontera (registros/CPSR/PC/modo/memoria completa, mismo
método A21) y cobertura intacta (91,70 %, 1955 compilables sobre 1992
previos, 137 no soportadas). Sin afirmar velocidad ni extrapolar: el
resto de la ventana sigue siendo fallback al intérprete declarado hasta
que el punto de conexión decida guarda por trayecto, segmento mixto con
reanude en el SVC o sincronización `PorBLX`.

**A/B emisor WASM en la misma ventana (A23, solo instrumento):** en los
27 pasos comparables, la ruta IR-Go publica `tiempoCalientePuro`
(56,3/46,7 µs en dos corridas; solo `EjecutarIR`, guarda aparte en
`tiempoGuardia` acumulado 426,8/384,5 µs inicial+re-chequeo, frío
86,1/83,7 ms y descubrimiento dinámico 10,7/8,7 µs aparte), con
equivalencia exacta frente al intérprete en esa frontera. La ruta WASM
**no llega a módulo en esta ventana real**: emitir los 5 bloques
ejecutados en la ruta (`0x3FD8, 0x3FF0, 0x3FFC, thumb:0x4004,
0x71038`) falla en validación —primer error por orden de emisión:
`emisor: bloque sucesor arm:0x4000 no descubierto`— en los 201 intentos
(`exitosEmision=0`, mediana 521/541 ns **de intentos fallidos hasta ese
error**, no coste de una emisión completa porque no hay módulo).
Instanciación en Node y ejecución en Node quedan por tanto
`no-aplica(sin-modulo)` —ni dominan ni existen en esta ventana— y la
equivalencia WASM es no verificable. Más allá del primer error, el
diagnóstico del instrumento (espejo parcial de `validarEmision`, no su
salida literal: `validarEmision` no está exportada y el espejo omite otros
rechazos como desplazamientos por registro o Ra=PC en dobles) lista en la
propia ruta: sucesor de caída `arm:0x4000` fuera de la ruta tras el BLX
de `0x3FFC`, sucesor `thumb:0x4024` fuera tras el BLX de `thumb:0x4004`,
y el bloque `arm:0x71038` con `cargaPC@0x7103C` (Rd=15,
`emisor.go:204`) y terminador indirecto no emitible (`emisor.go:245`);
el destino añadido `svc 435` es además término SVC fuera del subconjunto
(`emisor.go:248`). Sumar el cierre de sucesores no basta: arrastraría
bloques no ejecutados y seguiría chocando con carga-a-PC y SVC. Queda
también por revisar, si el subconjunto se ampliara, el ABI de memoria de
1 página (`emisor.go:147`) frente a las direcciones guest de la ventana;
no se afirma ningún OOR concreto sin ejecución. Declaración: ventana
comparable de 27 pasos, prohibido extrapolar a los 10M y sin ventaja
afirmada; siguiente vía concreta, una tarea que autorice `emisor.go`
(LDR-PC por id dinámico como en A20, SVC como frontera de estado del
ABI, política de cierre de sucesores y revisión del ABI de memoria) y
re-mediir entonces instanciación (cronómetro propio en Node) y ejecución
por separado.

**Desbloqueo del emisor y re-medición (A24):** ejecutada la vía anterior
sobre `emisor.go` (LDR-palabra-a-PC por id dinámico con desconocido =
estado=1/id=-2 y global PC enmascarado como la IR; no-palabra a PC y
STR a PC siguen error, guardas Ra=PC de A16 intactas; SVC como frontera
de estado antes de ejecutarse, con caída si la condición es falsa;
memoria multipágina optativa). La política de cierre queda en el
llamador: el perfil emite el cierre acotado de sucesores estáticos
desde los bloques ejecutados más los destinos dinámicos añadidos
(cota 4096, sin saltos inventados; sucesor ausente del mapa = error
claro del emisor). En la ventana real el cierre son 14 bloques (5 de
ruta + sucesores `0x4000/0x4024/...` + stub SVC y su caída), módulo de
10608 bytes sobre 1044 páginas (68,4 MiB guest). Re-medición en dos
corridas deterministas (solo varía TIEMPO): emisión mediana
21,3/29,1 µs (201/201 éxitos, n=201), **instanciación en Node mediana
885/971 µs —domina el coste por ventana, con su cronómetro propio
(solo `WebAssembly.instantiate`, sin carga de imagen/marco)—** y
ejecución en Node mediana 7,8/7,5 µs (solo `run()`); la ruta IR-Go en
la misma ventana: caliente puro 54,1/52,5 µs, guarda aparte
395,4/394,7 µs, frío 86,9/86,4 ms. Equivalencia WASM↔IR verificada en
la frontera SVC (registros/CPSR/PC-dir/thumb/memoria fuera del marco
[0,76) por solape del ABI, estado=1/id=-2): `true` en todo. Bug real
cazado por esta re-medición y corregido con test cayendo antes/después
(en `emisor.go`; el mismo defecto vivo del legado `wasm.go` se corrigió
en la condición posterior, abajo):
el antiguo `opI32Not=0x67` es `i32.clz` (WASM no tiene `i32.not`), así
que BIC/MVN emitían `clz` en vez de negar —`bic sp,sp,#7` dejaba sp=0 y
el push Thumb paraba fuera de rango—; ahora emiten `xor` con −1
(`TestEmitirWASMBicYMvn`). Declaración: ventana comparable de 27 pasos,
prohibido extrapolar a los 10M, sin ventaja afirmada (con instanciación
incluida, la ruta WASM por ventana es más cara que el caliente IR-Go;
sin ella, la ejecución Node de 27 pasos no es extrapolable). Nada
enchufado al motor.

**Condiciones del crítico A24 (confirmado):** (1) El mismo defecto
`opI32Not=0x67` estaba vivo en el emisor legado `wasm.go` (BIC/MVN),
que sí usa el producto vía `CompilarA32/Thumb` (`cmd/engine`): corregido
en general sustituyendo la supuesta NOT por `xor` con −1 (`negarWasm`,
sin cambiar la estructura pública) y retirada la constante. Test
`TestCompilarLegadoBicMvnNode`: compila vía `CompilarA32`, ejecuta en
Node (entrar/run/salir por el marco) y compara contra el intérprete
(`bic r0,r1,#0x10` = 0xE0, `mvn` = ~r1; sin el fix daría clz), además de
fijar las secuencias emitidas y la ausencia del patrón `clz,and`.
Limitación declarada: el subconjunto legado solo tiene globales
r0..r7, así que el caso literal `bic sp,sp,#7` no es compilable ahí
(se fija su rechazo «fuera del subconjunto»); el patrón discriminante
equivalente se ejecuta en registros bajos. Este cambio toca el binario
del engine; su re-verificación engine/web queda para el orquestador
(usa CDP, fuera de esta tarea). (2) En el perfil, `equivalenciaWasm`
pasa a exigir también `estado==1 && id==-2` (antes se imprimían sin
gatear el booleano); la corrida de verificación sigue dando `true` con
1/−2.

**Re-medición misma-ventana integrada (A25):** con A24 y sus condiciones
ya integrados, la misma tabla segregada se re-midió sobre la ventana
comparable de 27 pasos (salida `A25_*`, sin cambio de comportamiento del
instrumento): IR-Go caliente puro 61,6/49,5 µs (guarda aparte
336,2/335,6 µs; frío aparte 284,5/373,3 ms bajo carga de la VM en esta
sesión), WASM emitido 201/201 (cierre de 14 bloques, 1044 páginas,
10608 bytes; emisión mediana 27,1/29,1 µs), instanciación en Node
mediana 3,73/2,70 ms y ejecución Node 10,4/9,7 µs —los conteos y la
equivalencia son idénticos entre corridas y con A24; solo varían los
tiempos con la carga—. Equivalencia verificada a los 27 pasos en la
puerta del SVC; la conexión IR-Go queda rechazada por la guarda
BLX+SVC (fallback intérprete; su ejecución en la ventana paró en
sin-bloque a los 27 pasos en 5 bloques, con equivalencia frente al
intérprete); lo emitido es el cierre de 14 bloques (superconjunto de
la ruta ejecutada de 5). El estado WASM en esa puerta es
estado=1/id=-2 (ahora también gateando el booleano): `true` en
registros/CPSR/PC-dir/thumb/memoria fuera del marco. Instanciación
acotada (condición del crítico A25): instanciación = solo `WebAssembly.instantiate`;
la copia de la imagen guest (1044 págs.) va entre cronómetros, fuera de ambos cronómetros,
y no está medida —el coste total por ventana es ≥ instanciación +
copia de imagen no medida—. Declaración repetida: ventana comparable
de 27 pasos, prohibido extrapolar a los 10M, sin ventaja afirmada; la
instanciación medida domina el coste por ventana medido (no se
atribuye a levantar la memoria multipágina, cuya copia no está
cronometrada), no como defecto del enfoque, y cualquier A/B de
velocidad exigiría amortizarla sobre una ventana/estado persistente
que hoy no está enchufado.

**Segmento mixto (A26, solo instrumento de perfil; guarda A17 intacta,
sin tocar `bloques.go`):** la ruta IR-Go se ejecuta sobre el conjunto de
la ruta de 5 bloques (sin el destino SVC añadido, guarda BLX+SVC
cronometrada aparte sobre ese conjunto: pasa) hasta su frontera natural
sin-bloque a los 27 pasos, PC `0x132D58`. En ese punto se traspasa el
estado llevando una máquina intérprete fresca (mismo setup de cebado que
en A21, excluido de los cronómetros) a los mismos 27 pasos y verificando
estado idéntico (registros/CPSR/PC/thumb/memoria completa) —el traspaso
simula la entrega llevando la máquina al paso, no copiando campos a una
máquina sin evolucionar, para que su estado interno de eventos sea el
del paso 27—; después la misma máquina sigue en intérprete hasta la
ventana declarada de 1M pasos. Equivalencia de la ventana mixta frente
al intérprete puro al final de 1M: `true` en todo (paso divergente: −1,
ninguno) en dos corridas deterministas (solo varían los tiempos con la
carga). Costes por tramo de la corrida 1: IR ruta5 caliente puro
25,6 µs (guarda ruta5 aparte 3,2 µs), drive de traspaso de los 27 pasos
16,4 µs, intérprete después 283,2 ms para 999973 pasos frente a 127,3 ms
del puro de referencia a 1M en esa misma corrida bajo carga (los tiempos
absolutos varían con la carga concurrente de la VM; no se afirma ventaja
de ningún tramo). Declaración: ventana mixta declarada de 1M pasos
(menor si la traza es menor), prohibido extrapolar a los 10M; la guarda
de conexión de producto (A17, sobre la ventana completa) no se toca —
este segmento mide el traspaso en la frontera de la ruta, no una nueva
política de conexión— y nada queda enchufado al motor.

**Mixto con primer tramo WASM (A27, solo instrumento):** el primer tramo
del segmento mixto se sustituye por el módulo emitido (cierre de 14
bloques, multipágina, SVC como frontera de estado) ejecutado en Node
sobre el mismo estado inicial de la ventana, reutilizando la medición de
emisión/instanciación/ejecución de esta misma corrida de perfil
(última instancia: marco transferido). En su frontera SVC
(estado=1/id=-2, puerta a los 27 pasos), el traspaso lleva una máquina
intérprete fresca por ejecución real (drive con el patrón de eventos de
la traza, setup excluido, como el traspaso honesto de A26 —sin trasplantar
campos sin ejecutar—) al mismo paso y verifica estado idéntico frente al
marco WASM (registros/CPSR/PC/thumb/memoria fuera del marco ABI [0,76));
después continúa en intérprete hasta la ventana declarada de 1M pasos.
Equivalencia final mixta-WASM frente a la pura a 1M: `true` en todo en
dos corridas deterministas (paso divergente: −1, ninguno; de haber
divergido se declararía no localizado, porque el tramo WASM no es
ejecutable paso a paso desde este instrumento y no se afirma ningún
lockstep diagnóstico no ejecutado). Costes por tramo, corrida 1:
emisión mediana 20,9 µs, instanciación en Node solo-instantiate
1,80 ms (copia de imagen fuera de ambos cronómetros y no medida; coste
total por ventana ≥ instanciación + copia de imagen no medida),
ejecución Node 10,9 µs, drive de traspaso 19,2 µs e intérprete después
187,3 ms para 999973 pasos (los tiempos absolutos varían con la carga).
Declaración: ventana mixta-WASM declarada de 1M pasos, prohibido
extrapolar a los 10M, sin ventaja afirmada; la instanciación medida
domina el coste por ventana medido en esta escala, como en A24/A25, y
nada queda enchufado al motor.

**Mixto-WASM hasta la ventana completa (A28, solo instrumento):** la
continuación mixta-WASM de A27 se extiende hasta el total de la traza
(10M pasos en las corridas de esta tarea) con checkpoints de
equivalencia COMPLETA (registros/CPSR/PC/thumb/memoria) cada 1M pasos
frente a la ruta pura avanzada por los mismos millones con el mismo
patrón de eventos. Los 10 checkpoints equivalen (`true` en todo el
estado en los diez hitos) en dos corridas deterministas —solo varían los
tiempos por tramo con la carga—; primer checkpoint divergente: ninguno
(−1). La localización es por millón contra la pura, sin afirmar ningún
lockstep paso a paso sobre el tramo WASM (que el instrumento no
ejecuta). La fórmula gateada de A27 (`eqFinalMixtaWasm` exige también
`eqTraspasoWasm`, incluido en el checkpoint de 1M) y la guarda BLX+SVC
de A17 quedan intactas; el predicado de cobertura no cambia.
Declaración: la ventana medida es la traza completa de 10M de esta
corrida —nada se extrapola más allá de ella— y no se afirma ventaja
(algunos tramos por millón de la mixta y de la pura se alternan en
25-95 ms según la carga concurrente; la instanciación del primer tramo
domina como coste por ventana medido, como en A24/A25). Nada queda
enchufado al motor.

**Checkpoints finos de 100k (A29, solo instrumento):** la continuación
mixta-WASM y la pura se comparan en 100 checkpoints de 100k pasos
(estado completo: registros exactos y SHA-256 de la memoria completa,
CPSR/PC/thumb; 100 comparaciones declaradas) en dos fases secuenciales
—la mixta graba snapshot+hash por hito sin otra máquina en marcha y la
pura fina los contrasta después— (dos fases secuenciales, sin entrelazar
máquinas). Resultado de la corrida fina tras las condiciones del
crítico A29: `todosTrue=false` —el primer checkpoint, en 100000, ya
diverge (registros/CPSR/PC y memoria distintos, con
`hechosMixto=100000` y `hechosPura=100000` impresos y exigidos por la
`eq` de cada checkpoint)— y ningún checkpoint posterior equivale en
esta corrida. La bisección por re-corridas acotadas (drive-historia
frente a directa, solo ejecutada porque el traspaso verificó) no prueba
el extremo superior: el resultado se rotula como **cota inferida**
`(prevGoodObservado, 100000]` no medida (`pasoExactoDivergente=-1`,
`cotaMedidaExacta=false`; 17 sondas en los `mid`) —es un localizador
auxiliar entre dos máquinas intérprete, no un lockstep paso a paso de
la ruta mixta, y así se declara; nada de «paso exacto» sin probarlo—.
Control puro-vs-puro con el mismo protocolo segmentado-secuencial y
sin segmento WASM: **equivale en los 100 checkpoints**
(`todosTrue=true`). Lockstep real de A30 sobre `(99999,100000]`:
ambas máquinas (drive-historia frente a directa, sin re-ejecución WASM en el lockstep, re-derivadas hasta
99999 con estado idéntico allí) avanzan instrucción a instrucción con
el mismo patrón de eventos por paso y, tras el paso 100000
(PC `0x1F488`, palabra `0x23012300` en ambas), siguen idénticas en
registros/CPSR/PC/thumb/memoria —el lockstep entrelazado **no
reproduce** la divergencia del protocolo segmentado-secuencial—.
Queda así probada en ambos extremos en sus protocolos: bueno en 99999
(sondas secuenciales de la bisección y lockstep) y divergente en 100000
(checkpoint segmentado de la corrida principal); el paso exacto de la
divergencia *segmentada* no se afirma más allá de esa cota de ancho 1.
Lectura causal (A30): la equivalencia WASM queda transitiva vía el traspaso de A27 verificado en la misma corrida; acotado a la continuación post-traspaso: el lockstep entrelazado no reproduce la divergencia segmentada; el paso exacto segmentado sigue siendo cota inferida de ancho 1. Con el control puro-vs-puro en verde, tampoco es sensibilidad genérica entre puras secuenciales. causa mecánica fina: incierto (historial/época de la instancia mixta no aislados del entrelazado). Los snapshots
de contadores de A26/A27 quedan intactos
(`pasosPuro=1000000`, `pasosMixtoWasm=1000000` en la re-corrida) y el
predicado no cambia. Coste: una sola corrida fina de 10M tras los
arreglos (las de A28 a grano de 1M quedan como control ya documentado);
la corrida completa con 100 hashes de 68 MiB por fase tarda del orden
de decenas de segundos bajo carga.

**Trayectos BLX/SVC (A31, solo lectura de la traza; guarda A17 intacta):**
sobre la traza determinista de 10M (mismo instrumento y patrón de
eventos), la primera aparición es **SVC en el paso 27** (stub dyld) y el
primer BLX-reg en el **paso 944**: clase global **(b) SVC antes que
BLX-reg**; en total se ejecutan 36 SVC y 3516 BLX-reg (818063 pasos sin
operación en el mapa de bloques, declarados). Por segmentos entre SVC
(cada SVC cierra su segmento; tramo final abierto tras el último SVC) según el mapa de bloques (818063 pasos sin op en mapa no clasificados: ni BLX-reg ni SVC):
37 segmentos — **A=4** (BLX-reg antes que el SVC del segmento o sin SVC
en el tramo final), **B=33** (SVC sin BLX-reg previo en el segmento),
C=0, D=0. La clase (d) «ambos pero SVC inalcanzable» no es medible sin
ejecutar una ruta hipotética: por construcción el SVC es el terminador
alcanzado de su segmento, así que d=0 por definición de segmento y se
declara como tal, sin inventar alcanzabilidad contrafactual. Lectura
para una futura guarda por trayecto (no implementada, sin afirmar
velocidad): la guarda de conjunto completo actual, aplicada a la traza
entera como una sola ventana con ambos presentes, la rechazaría al
100 %; una hipotética por segmentos rechazaría solo los pasos de clase
A —**9999386 pasos, el 99,99 %** según el mapa de bloques (818063 pasos sin op en mapa no clasificados: ni BLX-reg ni SVC)—, casi todo el tramo final abierto sin
SVC tras los SVC de arranque (614 pasos en B): en esta traza los SVC se
concentran en el arranque y los BLX-reg son ubicuos después, así que
segmentar por SVC apenas rescata ejecución frente a la guarda completa
si todo segmento con BLX-reg previo se rechaza; cómo tratar un tramo
abierto con BLX-reg y sin SVC posterior (donde el peligro A17 solo
materializa si un SVC posterior se atiende tras el traspaso) es diseño
de conexión futuro, no medido aquí. Los snapshots de contadores de
A26/A27 quedan intactos (`pasosPuro=1000000`,
`pasosMixtoWasm=1000000`) y el predicado de cobertura no cambia.
Nota de instrumento: la medición Node devuelve SHA-256 de la memoria
fuera del marco `[76,tamano)` en vez de volcar la memoria completa a un
fichero temporal (disco al 100 % en esta sesión: ENOSPC al escribirla);
la equivalencia de memoria en A24/A27 se compara por ese hash.

**Sin-op decodificados (A32):** los 818063 pasos sin op en el mapa de
bloques se reclasifican por decodificación real del opcode en la palabra
de la imagen inicial en ese PC (Thumb/ARM según el modo del paso, misma
distinción BLX-reg/SVC que el mapa, cacheada por PC). Resultado
determinista en dos corridas: **los 818063 decodifican válidos**
(`decodificados=818063`, residual fuera de imagen 0 e inválidos 0:
ningún resto sin clasificar), de ellos **145317 son SVC** y **0 son
BLX-reg**. Es decir, entre los sin-op había 145317 ejecuciones SVC de
stubs no descubiertos como bloques (36 SVC sí estaban en el mapa). La
clasificación A31 se re-emite contándolos: la suma de pasos por clase es
exactamente 10000000 (`sumaClases=10000000 totalTraza=10000000`), la
primera aparición no cambia (SVC en 27, BLX-reg en 944; clase global
(b)) y los SVC decodificados parten el antiguo tramo final: segmentos
145354 (antes 37), **clase A=2358 segmentos / 250552 pasos (2,51 %)**
(antes 4 / 9999386), clase B=142995 / 9361802 pasos, clase C=1 (tramo
final de 387646 pasos sin SVC ni BLX-reg), D=0 como antes (no medible
sin ruta hipotética). Lectura de guarda actualizada: los 818063 pasos sin op quedan decodificados sobre la imagen inicial (residual 0); los pasos mapeados se clasifican según el mapa (traducción IR del mismo decodificador). Sobre esa base —sin-op decodificados + mapeados según mapa—, una hipotética guarda por segmentos rechazaría el
2,51 % de los pasos sobre esta traza (la clase A, donde un BLX-reg precede de verdad a
un SVC ejecutado en el mismo segmento) frente al 100 % de la de
conjunto completo sobre esta traza —sin implementar la guarda por
trayecto ni afirmar velocidad—. Los snapshots de A26/A27 y el
predicado quedan intactos.

**Destinos BLX-reg (A33, solo instrumento):** en cada paso BLX-reg de la
traza de 10M se registra el destino efectivo como valor del registro Rm
leído antes del salto en la propia máquina de la traza (Rm=15:
PC+8/PC+4 como `leerRegistro` del intérprete; prefiltro por patrón de
codificación confirmado por el decoder, sin segunda instancia —una
pasada fresca diverge de la traza en la primera frontera de evento—).
Alcances (condición del crítico A33): `desajustes` cubre solo el
sentido mapa→prefiltro (BLX-reg según mapa/A32 sin destino registrado)
y el conteo inverso prefiltro→mapa es 0 en esta traza; el prefiltro
Thumb exige bits 2-0 == 0, así que los BLX-reg Thumb con bits 2-0 ≠ 0
que el decoder acepta quedan fuera de este registro —sin efecto aquí
porque todo BLX-reg ejecutado fue detectado por el mapa (3516/3516 con
destino registrado, desajustes=0)—; la máscara ARM es la de BLX-reg
(0x012FFF30; la anterior 0x012FFF10 era el patrón BX y ningún ARM podía
registrarse: en esta traza no hay ningún BLX-reg ARM ejecutado, cifras
idénticas tras corregirla).
Total: **3516 ejecuciones BLX-reg** (las mismas que por mapa en A31;
decodificados entre los sin-op: 0, como en A32), **17 destinos
distintos**. El top concentra casi todo: `thumb:0x60DC0` (2208) y
`thumb:0x3D034` (1156) suman 3364 (95,7 %); el top-10 suma 3509 (99,8 %).
Restringido a los segmentos clase A de A32 los conteos son idénticos
(3516 ejecuciones, mismos 17 destinos y mismo top), porque todo
BLX-reg ejecutado cae por construcción en un segmento clase A (precede
al SVC que lo cierra, o cae en el tramo final abierto —un segmento
abierto CON BLX sube a clase A al vaciar su buffer al final, como hace
el código—. Lectura para un futuro diseño de guarda por
trayecto (sin implementarlo ni afirmar velocidad): los BLX-reg de clase
A van mayoritariamente a **dos destinos repetidos e identificables**
(95,7 %), no dispersos —una guarda por trayecto podría en principio
tratar esos destinos de forma específica (p. ej. sincronizar la
contabilidad solo para ellos) mucho más barata que sincronizar todo
BLX-reg, pero eso es diseño futuro no medido aquí; el destino es
observable en ejecución (valor de Rm), no inferido del mapa estático—.
Los snapshots de A26/A27 y el predicado quedan intactos; salida
determinista en dos corridas salvo TIEMPO.

**Naturaleza de los destinos (A34, solo instrumento):** los 17 destinos
se caracterizan en la misma pasada de la traza —decodificación sobre la
imagen inicial en el destino (`op` del decoder; decodificación sobre la imagen inicial, no garantía de la op ejecutada en runtime), bloque contenedor en
el mapa y distancia = índice_SVC − (índice_BLX+1) sobre la traza, con la llegada al destino verificada en el paso siguiente al BLX (traza[paso+1]==destino en 3516/3516, A35), contada hasta el SVC clasificado (mínima/mediana/máxima; mediana =
elemento central tras ordenar)—. Los dos dominantes son de naturaleza
opuesta: `thumb:0x60DC0` (2208 ejecuciones) decodifica `push` en un
bloque compilable y su siguiente SVC está **siempre a exactamente 10
pasos** (min=mediana=max=10: stub corto determinista), mientras
`thumb:0x3D034` (1156) también empieza en `push` compilable pero su SVC
siguiente está a distancia mediana **53556** (mín. 92, máx. 107972:
código mapeado de recorrido largo). El resto: mayoritariamente `push`
en bloques compilables con SVC a 5–61 pasos (tres destinos `ldr`: dos con ~108000 y uno a 10 pasos; y un destino `svc` a 18–24 pasos); tres destinos sin bloque en
el mapa (`sinBloqueEnMapa`, decodificados igualmente sobre la imagen:
`push` a distancia mediana 30–61) y **ningún destino no decodificable
ni fuera de imagen** (sinPosterior=0 en todos: todo destino observado
tiene un SVC posterior en la traza). Lectura condicional (sin
implementar guarda por destino ni afirmar velocidad): tratar solo el
destino `0x60DC0` en una futura guarda sería barato en pasos de
ventana (su segmento clase A costaría ~11 pasos por ejecución), pero el
segundo destino concentra la mayor parte de los pasos clase A con
recorridos largos (mediana 53,5 k hasta el SVC): una guarda por destino
que solo eximiera al stub barato seguiría rechazando o sincronizando
la ruta larga de `0x3D034` en la práctica. Los snapshots de A26/A27 y
el predicado quedan intactos; salida determinista en dos corridas
salvo TIEMPO.

**Llegada verificada (A35):** para cada uno de los 3516 BLX-reg
registrados se compara `traza[paso+1]` con el destino {Dir,Thumb}
registrado en A33: **3516/3516 verificadas, 0 desajustes**, en las dos
corridas (global y por destino, incluidos los dos dominantes y
`thumb:0x60DD4` con 2/2). La definición de distancia de A34 queda así
reforzada: la llegada ya no se asume —se verifica traza[paso+1]—
(actualizado arriba donde se define). Caso `0x60DD4` decidido con la
traza: el paso siguiente a esos BLX **sí es el propio PC 0x60DD4**
(llegada verificada 2/2; no es un desajuste ni otro destino), y allí no
se ejecuta un SVC clasificado en ese paso —la distancia al siguiente
SVC clasificado es 18/24—: la op `svc` decodificada sobre la imagen
inicial en ese PC no es la op clasificada ejecutada en runtime en ese
paso (compatible con código escrito en runtime en ese destino, sin
afirmar más allá de traza+imagen). Los snapshots de A26/A27 y el
predicado quedan intactos; salida determinista en dos corridas salvo
TIEMPO.

**Equivalencia por trayecto (A36, solo instrumento):** la continuación
mixta-WASM se corta en las fronteras entre SVC clasificados (mapa A31 +
decodificados A32) de la traza de 10M y en cada frontera se compara el
estado completo (registros exactos, CPSR/PC/thumb y SHA-256 de la
memoria completa) contra la ruta pura en el mismo paso, en fases
secuenciales declaradas —la mixta graba snapshot+hash por frontera sin
otra máquina en marcha y la pura contrasta después; sin entrelazar dos
máquinas paso a paso fingiendo un lockstep limpio (lección A29/A30)—.
Subconjunto declarado por coste: **primeras 200 fronteras + cada 5000ª**
(229 de las 145353 clasificadas; conteos literales sobre lo ejecutado,
nunca extrapolados a «todas»). Resultado determinista en dos corridas:
**229/229 fronteras idénticas** en la mixta (primer divergente: ninguno)
y **229/229 en el control puro-vs-puro** con el mismo corte por
trayecto. Es decir, en las fronteras SVC comparadas los estados
reconviergen aunque a mitad de segmento el checkpoint de 100k divergiera
en A29 (la divergencia segmentada no se afirma más allá de su cota de
A30); las 145124 fronteras no comparadas no se dan por verificadas.
Condiciones del crítico A36: la condición de equivalencia por frontera
de la ruta mixta exige además `eqTraspasoWasm` (con el traspaso falso,
ninguna frontera mixta cuenta como idéntica; impreso en la línea
`A36_TRAYECTO`); y el paso 100000 **no** está entre las 229
seleccionadas (`paso100000EnSeleccion=no`, primer paso seleccionado 28,
último 9060093), así que la reconvergencia declarada es sobre las
fronteras muestreadas, no sobre ese paso concreto. Los snapshots de
A26/A27 (`pasosPuro=1000000`,
`pasosMixtoWasm=1000000`) y el predicado quedan intactos; nada queda
enchufado al motor.

**Tiempos por ruta en las mismas fronteras (A37):** con el mismo
protocolo secuencial de A36 se cronometra solo `correrHastaMaquina` por
tramo (el cronómetro lee el reloj entre segmentos; snapshots, hashes y
comparaciones quedan fuera, y la medición no toca la máquina medida:
la equivalencia sigue 229/229 con `eqTraspasoWasm=true` en ambas
corridas y los snapshots de 1M intactos). Totales hasta la última
frontera seleccionada (paso 9060093, mismo número de pasos en ambas
rutas): mixta **897,98 / 698,44 ms** y pura **1018,06 / 1050,96 ms** en
las corridas 1/2; control puro-vs-puro (misma ruta repetida) A/B:
**752,89 / 1247,81 ms** en la corrida 1 y 943,83 / 973,82 ms en la 2.
La diferencia mixta−pura (−120,08 / −352,52 ms) no sostiene ventaja:
en la corrida 2 la dispersión control A−B es solo 29,99 ms y la
inter-corrida de la pura 32,90 ms, así que con esos comparadores
|mixta−pura| de la corrida 2 no es menor (en la corrida 1 sí lo era
frente a 495 ms de control y 200 ms inter-corrida de la mixta). Se
declara **sin ventaja medida** apoyado en lo que sí sostiene: n=2
corridas, orden de ejecución fijo (mixta→pura→controles, nunca
contrabalanceado) y trabajo cronometrado idéntico en ambas rutas hasta
el mismo paso 9060093; la dispersión entre corridas y montajes domina
cualquier diferencia. Los controles A/B comparten subconjunto, corte y
protocolo pero con orden fijo, así que su dispersión acota la
variabilidad total del montaje (ruido + fase/orden), no aísla ruido
puro del instrumento. Sin extrapolar a otras trazas. Los tiempos de este bloque son solo la continuación en
intérprete por tramos entre fronteras; la emisión/instanciación/
ejecución del tramo WASM inicial se cronometra aparte en las líneas
A25/A27 de la misma corrida (instanciación solo-instantiate ~1–4 ms,
ejecución Node ~10 µs en 27 pasos) y dominan el coste por ventana del
primer tramo, como en A24/A25.

**Coste fijo por ventana (A38, solo instrumento):** sobre las mismas
229 fronteras seleccionadas de A36 se mide, por ventana entre fronteras
consecutivas (la primera desde el inicio), cuántos bloques compilables
nuevos necesita la ruta mixta (primera vez que aparecen sus pasos
ejecutados en la ventana; reutilizados = ya en la caché de bloques
ejecutados, sin cambiar su semántica) y se cronometran por separado la
emisión del módulo acumulativo (caché ∪ nuevos ∪ cierre de sucesores
estáticos en el mapa, multipágina como en A24) y su instanciación en
Node (solo `WebAssembly.instantiate`, proceso por ventana; el reloj
solo lee entre fases). Sin bloques nuevos no hay emisión ni
instanciación (tiempo 0). Totales deterministas en dos corridas (salvo
TIEMPO): **1321 bloques nuevos** acumulados, **58 ventanas con 0
nuevos** y **134 ventanas con error de emisión** (el cierre acumulativo
incorpora un bloque no emisible y a partir de ahí toda emisión
acumulativa falla en validación). Poblaciones de las medianas
(condición del crítico A38, etiquetadas en la salida): de las 229
ventanas, 58 sin nuevos no emiten; de las **171 intentadas**, **37
exitosas** (emisión+instanciación) y **134 con error de emisión**
(`errorInstanciacion=0`: los contadores van separados y suman 171). La
mediana de emisión es sobre las 171 intentadas —dominada por los fallos
rápidos de validación— y la de instanciación **solo sobre las 37
exitosas tempranas** (sesgo de selección: son las primeras, antes de que
el modelo acumulativo se rompa). Tiempo total de emisión
12,6/13,0 ms y de instanciación 76,2/64,7 ms (mediana de emisión
intentada 34,6/33,1 µs; mediana de instanciación exitosa 1,45/1,39 ms).
Frente a la ejecución por tramos de la misma corrida (mixta 296,5/303,5 ms hasta el
paso 9060093), emisión+instanciación suman el **26–30 % en las dos
corridas del autor; 21–30 % sumando las dos re-corridas del crítico
(20,9 % y 26,0 %)** —orden de un cuarto— medido: es el
coste fijo por ventana de este modelo acumulativo en esta traza, no
una ventaja ni desventaja de ruta (la condición de A37 sin ventaja
medida sigue valiendo para la continuación; aquí solo se completa el
coste que quedaba fuera). La equivalencia de A36 sigue intacta en la
misma corrida (229/229 con `eqTraspasoWasm=true` gateando; los módulos
por ventana no se ejecutan para la ruta medida ni la alteran).

**Primer no emisible (A39, solo instrumento):** la primera ventana
donde la emisión acumulativa de A38 falla es la que cierra en el paso
**449**: el bloque culpable es `thumb:0x6889C`, que entra **por el
cierre de sucesores** (no es un bloque necesario de esa ventana ni
estaba en la caché previa), y su ofensor es una instrucción `extender`
(OpCPU 50) en su propio PC `0x6889C` —«operación fuera del
subconjunto» según `validarEmision` del propio emisor, citado literal
en la salida—. Censo por oráculo del emisor sobre el universo del mapa
post-extensión (1994 bloques: 1957 compilables según el predicado, 37
fuera de él, contados aparte): **103 bloques compilables no emisibles**
(1854 pasan validarEmision en singleton; serían emisibles en conjunto cerrado solo si su cierre evita los 103 no emisibles (no medido: el censo no computa cierres)), en 8 grupos de causa —
blx-reg 45, desplazamiento por registro 24, extender 15, mul 7,
registro fuera del banco 5, tabla 4+2, mla 1—. Esos 103 bloques
concentran **1663693 pasos ejecutados** de la traza (16,6 %), incluidos
los **3516 BLX-reg** (todo BLX-reg ejecutado vive en un bloque que el
emisor rechaza) y **0 SVC**. Lectura
acotada: el bloqueo **no es una única clase de opcode** —está disperso
en 8 reglas del emisor, con dos familias dominantes (el propio
blx-reg, 45 bloques, y el desplazamiento por registro, 24)—; nada se
afirma sobre que «arreglando X» la ruta acumulativa sea viable
(convertir seguridad en ventaja exige medición posterior y decisión
D5, fuera de esta tarea). El instrumento sí separa «compilable» (el
predicado de cobertura, intacto) de «emisible» (el oráculo
`EmitirWASMConPaginas` en singleton, contando como emisible solo el
fallo por sucesor ausente, que es de conjunto y no del bloque). Los
snapshots de A26/A27, la equivalencia de A36 (229/229) y el predicado
quedan intactos en la misma corrida; la medición no altera lo medido
(el censo corre después de las fases de ruta, sin tocar máquinas).

**Cierres limpios (A40, solo instrumento):** para los 1854 bloques que
pasan `validarEmision` en singleton (A39) se computa su cierre
transitivo de sucesores con la noción de A38 (BFS desde el bloque, que
**incluye el propio bloque**, expandiendo `Sucesores` solo a miembros
del mapa): **1079 limpios** (ninguno de los 103 no emisibles en el
cierre) y **775 contaminados** (al menos uno), suma 1854 verificable —
58,2 % limpios del subset singleton—. Por pasos ejecutados de la traza:
los limpios concentran **1092330** pasos (10,9 % de los 10M; 14,6 % de
los 7506453 pasos en bloques singleton-emisibles) y los contaminados
**6414123** (64,1 %; 85,5 % de los singleton-emisibles): la mayoría de
bloques es limpia, la inmensa mayoría del trabajo ejecutado no. Subset
más estricto, para no vender «limpio» como conjunto cerrado emisible:
**1024 cierres limpios sin ningún bloque fuera del predicado compilable**
(pasos 1090486, 10,9 %), es decir 55,2 % de los 1854; los otros 55 limpios
contienen algún bloque fuera del predicado en su cierre. Terminación y
fuera del mapa, declarados con criterio: el BFS con visitados sobre el
mapa finito termina siempre (ningún cierre no termina bajo este
cómputo; los ciclos se absorben en visitados y «reencuentro» cuenta los
cierres con alguna arista a un nodo ya visitado: **1215**, sin afirmar
detección de ciclos/SCC); **0** cierres encuentran un sucesor fuera del
mapa (0 claves sucesoras distintas fuera), así que bajo este modelo no
hay frontera de mapa sin declarar en estos cierres. Lectura acotada: en
conjunto cerrado bajo el modelo de A38 y este criterio (sin los 103 y
sin fuera-del-predicado), como mucho el entorno del 55 % de los bloques
singleton-emisibles y el 10,9 % de los pasos —no es una afirmación de
viabilidad de la ruta (sin emisión intentada de esos conjuntos ni
medición posterior; convertir seguridad en ventaja exige medición
posterior y decisión D5, fuera de esta tarea)—. La equivalencia de A36
(229/229 con `eqTraspasoWasm=true`), los conteos de A38
(1321/58/171/37/134+0) y A39, los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida.

**Concentración en los contaminados (A41, solo instrumento):** por
pasos ejecutados, los 775 contaminados de A40 están dominados por muy
pocos bloques: el top-10 suma **5592756** de los 6414123 pasos
contaminados (**87,2 %**; resto agregado 821367 en los otros 765), y
solo el top-3 —`thumb:0x64228` 1179648, `thumb:0x62A18` 1082595,
`thumb:0x62174` 960960— ya suma el 50,3 %. Ningún contaminado es a su
vez uno de los 103 (son singleton-emisibles por construcción): su
causa, atribuida desde el propio BFS de A40 sin inventar, es
«cierre pisa <grupos de los 103 alcanzados>» — en el top-10, cinco
bloques del entorno `0x64xxx` pisan mul+mla, cuatro pisan
desplazamiento por registro y uno (`0x62174`) registro fuera del
banco—. En paralelo, los 103 no-emisibles por pasos están aún más
concentrados: su top-10 suma **1631195** de 1663693 (**98,0 %**; resto
32498 en 93), con los dos primeros —`thumb:0x627BA` 877352 y
`thumb:0x62792` 540290, ambos desplazamiento por registro— sumando el
85,2 %; en ese top-10 hay seis de desplazamiento por registro, dos de
extender y dos de blx-reg. Lectura acotada: la contaminación por pasos
**no está dispersa en esta traza: está concentrada en pocos bloques**
calientes (y, entre los no-emisibles, en una familia dominante,
desplazamiento por registro), lo que se enuncia solo como
concentración medida — nada se afirma sobre que «arreglando X» la ruta
acumulativa sea viable (eso exige medición posterior y decisión D5,
fuera de esta tarea)—. La equivalencia de A36 (229/229 con
`eqTraspasoWasm=true`), los conteos de A38/A39/A40, los snapshots de
A26/A27 y el predicado quedan intactos en la misma corrida.

**Sensibilidad por familias (A42, solo instrumento):** por cada uno de
los 8 grupos de A39 se excluye solo ese grupo del conjunto de los 103 y
se reclasifica a los 775 contaminados sobre los mismos cierres de A40
(la exclusión no altera la alcanzabilidad del BFS, solo la
clasificación: un contaminado se libera al excluir G si y solo si todos
sus grupos alcanzados son G). Por pasos liberados dominan
**desplazamiento por registro (53 bloques, 1796419 pasos: 28,0 % de los
contaminados)** y **registro fuera del banco (36, 988006; 15,4 %)**;
por número de bloques domina **blx-reg (352 bloques de los 523
liberados por alguna exclusión simple, pero solo 40281 pasos)**. Las
filas son **disjuntas, sin doble conteo**: ningún bloque se libera con
dos familias en exclusión simple (liberarse por G y por H exigiría
gruposAlcanzados={G}={H}); la **unión es 523 bloques y 2850494 pasos
(44,4 %)**, no los 775: los otros **252 contaminados (3563629 pasos,
55,6 %)** alcanzan dos o más grupos y no los libera ninguna exclusión
simple. Efecto combinado (criterio de elección según A41:
desplazamiento domina el top no-emisible y mul+mla son los grupos del
clúster contaminado mayor; se excluyen a la vez los tres grupos-texto):
**80 bloques liberados, 5017759 pasos (78,2 % de los contaminados);
quedan 695 contaminados con 1396364 pasos (21,8 %)**. Lectura acotada a
esta traza y modelo: por pasos, el desbloqueo medido de una exclusión
simple se concentraría en desplazamiento por registro (y el combinado
elegido liberaría los mul+mla multigrupo) — sin afirmar que implementar
esa familia haga viable la ruta acumulativa (eso exige medición
posterior y decisión D5, fuera de alcance)—. La equivalencia de A36,
los conteos de A38/A40/A41, los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida.

**Culpables concretos del top-3 (A43, solo instrumento):** para los tres
contaminados con más pasos de A41, el conjunto de no-emisibles alcanzado
por el BFS de A40 desde ESE bloque (derivación del cierre real de cada
bloque, no de la lista global; solo conjunto alcanzado, sin cadena de
sucesores inferida —el instrumento no reconstruye caminos—):
`thumb:0x64228` (1179648 pasos) alcanza **2** culpables,
`thumb:0x63ECC` (mla, 1792 pasos) y `thumb:0x63EA0` (mul, 13): suman
**1805 pasos (0,15 % de los del bloque; 0,11 % de los 1663693 de los
103)** — culpables apenas ejecutados que contaminan al bloque más
caliente por su cierre—. `thumb:0x62A18` (1082595) alcanza **10**, todos
de desplazamiento por registro, encabezados por `thumb:0x627BA`
(877352) y `thumb:0x62792` (540290): suman **1464268 (135 % de los del
bloque; 88,0 % de los 1663693)**. Aclaración de ese 135 % (condición
H-135): el numerador son los pasos propios de los bloques culpables en
la traza y el denominador los pasos propios del bloque `0x62A18` —
conjuntos disjuntos de bloques—; un culpable puede ejecutarse por
otras vías mucho más que el bloque que lo alcanza estáticamente en su
cierre, luego >100 % es posible sin doble conteo; la cifra sin doble
conteo para comparar totales es el 88,0 % sobre 1663693.
`thumb:0x62174` (960960) alcanza
**1**, `thumb:0x623F2` (registro fuera del banco, 28 pasos): suma 28
(0,0029 % del bloque). Lectura acotada a esta traza/modelo: la
contaminación de los más calientes se concentra en muy pocos PC
concretos (1–10 por bloque), con dos perfiles opuestos —culpables casi
no ejecutados en dos casos, culpables que son el trabajo dominante en
el otro—; sin afirmar que «arreglando X» la ruta acumulativa sea viable
(medición posterior y decisión D5, fuera de alcance)—. La equivalencia
de A36, los conteos de A38/A40/A41/A42, los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida.

**Fan-in de los dos culpables top (A44, solo instrumento):** criterio
de elección declarado —los dos no-emisibles con más pasos propios
(top-2 del ranking de A41)—: `thumb:0x627BA` (877352) y `thumb:0x62792`
(540290), ambos de desplazamiento por registro. Sobre los 775
contaminados de A40, recomputando el BFS por bloque: **41 bloques
alcanzan a cada uno —los mismos 41 alcanzan a ambos—**, con
1796219 pasos (28,0 % de los 6414123 contaminados; 5,3 % de los 775
bloques). Sensibilidad por bloque concreto (excluir del conjunto de los
103): excluir solo `{0x627BA}` libera **0** contaminados (0 pasos);
solo `{0x62792}`, **0**; ambos a la vez, **0** — quedan los 775 con
6414123 pasos—. Ningún bloque se libera en ambas filas simples (como
en A42, liberarse por un conjunto exige conjunto alcanzado contenido
en él: los 41 que alcanzan a estos dos alcanzan también a otros
culpables, luego ninguna de las tres exclusiones los limpia). Lectura
acotada a esta traza/modelo: la culpa está concentrada en pocos PC en
fan-in (41 bloques, 28,0 % de los pasos contaminados cuelgan de estos
dos), pero esos dos PC concretos **no desbloquean nada por sí solos**
porque se co-alcanzan con el resto del clúster — sin afirmar que
«arreglando X» la ruta acumulativa sea viable (medición posterior y
decisión D5, fuera de alcance)—. La equivalencia de A36, los conteos
de A38/A40/A41/A42, los snapshots de A26/A27 y el predicado quedan
intactos en la misma corrida.

**Sensibilidad por conjuntos concretos (A45, solo instrumento):** con el
método de A42 por bloque (liberado iff todos los no-emisibles de su
cierre pertenecen al conjunto excluido; sin resta de filas), excluyendo
los conjuntos de culpables de A43: los **10 de `0x62A18`** liberan
**53 contaminados y 1796419 pasos (28,0 %)**; los **2 de `0x64228`**
(`0x63ECC` mla + `0x63EA0` mul) liberan **26 y 3221336 pasos (50,2 %)**;
el **1 de `0x62174`** (`0x623F2`) libera **12 y 987802 pasos (15,4 %)**.
Ningún conjunto libera 0: los bloques relevantes no liberados son 1, 2 y
2 respectivamente, y alcanzan además —fuera del conjunto excluido— 2
culpables distintos (grupos desplazamiento por registro y tabla(43)),
3 (extender y otros mul) y 3 (todos de registro fuera del banco),
contados sobre los bloques que sí tocan cada conjunto. Lectura acotada a
esta traza/modelo: por pasos, el conjunto concreto que concentraría el
desbloqueo medido es el par mul+mla de `0x64228` (50,2 % con 26 bloques),
aunque por bloques manda el conjunto de 10 de `0x62A18` (53) — sin
afirmar que «arreglando X» la ruta acumulativa sea viable (medición
posterior y decisión D5, fuera de alcance)—. La equivalencia de A36, los
conteos de A38/A40/A41/A42/A43/A44, los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida.

**Unión de los tres conjuntos (A46, solo instrumento):** excluyendo a la
vez los 13 bloques concretos (los 10 de `0x62A18` + `{0x63ECC, 0x63EA0}` +
`{0x623F2}`) y recalculando por subconjunto sobre los mismos cierres de
A45 —no sumando las filas separadas— se liberan **91 contaminados y
6005557 pasos (93,6 % de los 6414123)**; quedan **684 bloques con 408566
pasos (6,4 %)**. El recálculo conjunto **coincide exactamente con la suma
de las filas separadas de A45** (91 bloques; 6005557 pasos): el solape
medido es **cero** — ningún bloque liberado por más de un conjunto
separado (0) y ningún bloque liberado solo por la unión cruzando
conjuntos (0)—, así que en esta traza los tres conjuntos desbloquean
poblaciones disjuntas. Lectura acotada a esta traza/modelo: el
desbloqueo conjunto medido de esos 13 PC es el 93,6 % de los pasos
contaminados con solo 91 de 775 bloques — sin afirmar que «arreglando
esos 13» la ruta acumulativa sea viable (medición posterior y decisión
D5, fuera de alcance)—. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45, los snapshots de A26/A27 y el predicado quedan
intactos en la misma corrida.

**Cola restante tras la unión (A47, solo instrumento):** los 684
restantes de A46 se caracterizan por los grupos residuales que su cierre
aún pisa fuera de los 13 excluidos (un restante que pisa dos grupos
cuenta en ambas filas, también en pasos: la suma de filas no es el total
684; multigrupo residual: **229**). Por bloques manda blx-reg (**483**
restantes lo pisan, 50502 pasos en su fila); por pasos de fila mandan
**extender (179 bloques, 335380)** y **desplazamiento por registro (54,
332612)** —solapados entre sí: el top restante los pisa ambos—. Sin fila
mla (su único bloque está entre los 13 excluidos). El top-10 restante
por pasos suma **295788 de 408566 (72,4 %)** y lo encabeza
`thumb:0x60B68` (**115797 pasos**, grupos residuales desplazamiento +
extender — los mismos dos grupos en 9 de los 10 del top; el restante,
blx-reg—); el resto son 674 bloques con 112778 pasos. Lectura acotada a
esta traza/modelo: la cola restante está dominada, por pasos, por el
binomial desplazamiento+extender en muy pocos bloques calientes
(`0x60B68` y su entorno `0x60xxx`), mientras que por bloques es una cola
larga de blx-reg de poco paso — sin afirmar que «arreglando X» la ruta
acumulativa sea viable (medición posterior y decisión D5, fuera de
alcance)—. La equivalencia de A36, los conteos de A38/A40/A41/A42/A43/A44/A45/A46,
los snapshots de A26/A27 y el predicado quedan intactos en la misma
corrida.

**Culpables residuales del top de la cola (A48, solo instrumento):** para
`thumb:0x60B68` (115797 pasos, primer restante de A47 en esta corrida) se
recomputa su BFS de A40: alcanza **8** no-emisibles, **ninguno** entre los
13 excluidos en A46 (los 8 son residuales; solo conjunto alcanzado por
ese BFS, sin cadena de sucesores inferida): `0x60B4C` (desplazamiento por
registro, 45930), `0x60B1E` (extender, 41337), `0x60BB6` (extender,
36744), `0x60B8A` (desplazamiento, 22965), `0x60C00` (desplazamiento,
1946), `0x60C44` (desplazamiento, 1529), `0x60C9C` (extender, 0) y
`0x60CAC` (desplazamiento, 0). Suma: **150451 pasos propios = 129,9 % de
los 115797 del bloque; 36,8 % de los 408566 de la cola; 9,0 % de los
1663693 de los 103** (los tres primeros culpables suman 124011, el 82,4 %
de esa suma). Aclaración del 129,9 % (sentido H-135): el numerador son
los pasos propios de los bloques culpables en la traza y el denominador
los pasos propios del bloque `0x60B68` —conjuntos disjuntos de
bloques—; un culpable puede ejecutarse por otras vías mucho más que el
bloque que lo alcanza estáticamente en su cierre, luego >100 % es
posible sin doble conteo; las cifras sin doble conteo para comparar
totales son el 36,8 % sobre 408566 y el 9,0 % sobre 1663693. Lectura
acotada a esta traza/modelo: solo 8 PC concretos —con tres dominantes—
concentran la contaminación residual del bloque más caliente de la cola,
y ninguno estaba entre los 13 excluidos en A46; sin afirmar que
«arreglando X» la ruta acumulativa sea viable (medición posterior y
decisión D5, fuera de alcance)—. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47, los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida.

**Unión 13+8 (A49, solo instrumento):** excluyendo a la vez los 13 de A46
y los 8 residuales de A48 (**21** en total, disjuntos) y recalculando por
subconjunto sobre los mismos cierres —no restando filas—: entre los 684
restantes de A46 se liberan adicionalmente **32 bloques con 255980 pasos
(62,7 % de los 408566 de la cola)**; quedan **652 bloques con 152586
pasos**. Sobre los 775 contaminados, los liberados totales son **123
bloques y 6261537 pasos (97,6 % de los 6414123)**. Solape medido: los
**91** bloques ya liberados solo con los 13 (6005557 pasos) siguen
liberados al añadir los 8 —solape completo por monotonía del subconjunto,
no un desbloqueo nuevo—; el incremental de este conjunto de 8 sobre la
cola es exactamente esos 32 bloques/255980 pasos. Lectura acotada a esta
traza/modelo: esos 8 PC concretos aportarían, medido, el 62,7 % de los
pasos de la cola restante más allá de los 13 — sin afirmar que
«arreglando X» la ruta acumulativa sea viable (medición posterior y
decisión D5, fuera de alcance)—. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48, los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida.

**Cola tras la unión 21 (A50, solo instrumento):** los 652 restantes de
A49 (152586 pasos) por familia residual alcanzada fuera de los 21
excluidos —doble conteo declarado como en A47: un restante que pisa dos
grupos cuenta en ambas filas, también en pasos; multigrupo residual
**176**, luego la suma de filas no es 652 ni 152586—: por pasos de fila
manda **desplazamiento por registro (22 bloques, 76632)**; por bloques
manda **blx-reg (483, 50502)**; siguen tabla(43) (79, 24224), tabla(42)
(26, 8833), extender (126, 2918 —su fila se desploma desde los 335380 de
A47 porque sus culpables calientes estaban entre los 8 excluidos—), mul
(99, 1869) y registro fuera del banco (28, 226). El top-10 restante por
pasos suma **98018 de 152586 (64,2 %)** y lo encabeza `thumb:0x60A56`
(36744, desplazamiento residual único; en el top-10 hay cinco de
desplazamiento, tres de tabla(43) y dos de blx-reg); el resto son 642
bloques con 54568 pasos. Lectura acotada a esta traza/modelo: tras los
21, la cola queda dominada por pasos por un desplazamiento residual de
pocos bloques calientes y por bloques por la cola larga blx-reg — sin
afirmar que «arreglando X» la ruta acumulativa sea viable (medición
posterior y decisión D5, fuera de alcance)—. La equivalencia de A36, los
conteos de A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49, los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida.

**Sensibilidad desplazamiento residual (A51, solo instrumento):** el
conjunto residual exacto de esa familia tras los 21 son **9** bloques
no-emisibles (los 24 del censo de A39 menos los 15 ya excluidos en la
unión 21). Excluyéndolos además (30 en total) y recalculando por
subconjunto sobre los 652 restantes de A50 —sin restar filas, cada bloque
cuenta una vez— se liberan **21 bloques con 76482 pasos (50,1 % de los
152586 de la cola)**; quedan **631 con 76104 pasos**. Solape medido: de
los 22 restantes que tocan desplazamiento residual (la fila de A50), 21
se liberan y **1 no** (150 pasos), porque además pisa otra familia
residual; por eso el recálculo conjunto (76482) difiere de la fila de
A50 (76632) exactamente en esos 150 pasos. Lectura acotada a esta
traza/modelo: el desbloqueo medido de esa familia residual es la mitad
de los pasos de la cola, y su solape con otras familias residuales es
mínimo en esta traza (1 bloque) — sin afirmar que «arreglando X» la ruta
acumulativa sea viable (medición posterior y decisión D5, fuera de
alcance)—. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50, los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida.

**Sensibilidad blx-reg residual (A52, solo instrumento):** el conjunto
residual exacto tras los 30 son **45** bloques no-emisibles blx-reg (los
45 del censo de A39, ninguno entre los 30 excluidos; derivado del censo,
sin hardcode). Excluyéndolos además (75 en total) y recalculando por
subconjunto sobre los 631 restantes de A51 —sin restar filas, cada bloque
cuenta una vez— se liberan **352 bloques con 40281 pasos (52,9 % de los
76104 de esa cola)**; quedan **279 con 35823 pasos**. Solape medido: de
los 483 restantes que tocan blx-reg residual (la fila de A50: 50502
pasos), 352 se liberan y **131 no** (10221 pasos), porque además pisan
otra familia residual —la descomposición es exacta: 40281+10221=50502—;
el bloque-solape de A51 (`thumb:0x61B36`, 150 pasos) sigue sin liberarse
en A52. Lectura acotada a esta traza/modelo: por bloques esta familia
libera la mayoría de la cola (352 de 631), pero por pasos es la mitad
(52,9 %), con un solape amplio (131 bloques) — sin afirmar que
«arreglando X» la ruta acumulativa sea viable (medición posterior y
decisión D5, fuera de alcance)—. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51, los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Cola tras los 75 (A53, solo instrumento):** los 279 restantes de A52
(35823 pasos) por familia residual alcanzada fuera de los 75 excluidos —con
doble conteo declarado como en A47/A50: un restante que pisa dos grupos
cuenta en ambas filas, también en pasos; multigrupo residual **79**, luego
la suma de filas no es 279 ni 35823—: quedan cinco filas (desplazamiento,
blx-reg y mla ya no aparecen: todos sus bloques están entre los 75),
encabezadas por **tabla(43) (79 bloques, 24224 pasos de fila)** y
**tabla(42) (26, 8833)**, seguidas de extender (126, 2918), mul (99, 1869) y
registro fuera del banco (28, 226). El top-10 restante por pasos suma
**28254 de 35823 (78,9 %)** y está entero en la familia tabla (seis de
tabla(43) —encabezados por `thumb:0x61EAA`, 6824— y cuatro de tabla(42),
cada entrada con esa única familia residual); el resto son 269 bloques con
7569 pasos. Lectura acotada a esta traza/modelo: tras los 75, la cola queda
dominada por pasos por la familia tabla en muy pocos bloques calientes,
mientras por bloques es extender/mul de poco paso — sin afirmar que
«arreglando X» la ruta acumulativa sea viable (medición posterior y
decisión D5, fuera de alcance)—. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52, los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Sensibilidad tablas residuales (A54, solo instrumento):** el conjunto
residual exacto de ambas tablas tras los 75 son **6** bloques
no-emisibles (los 2 de tabla(43) y los 4 de tabla(42) del censo de A39,
ninguno entre los 75; derivado del censo, sin hardcode). Excluyéndolos
además (81 en total) y recalculando por subconjunto sobre los 279
restantes de A53 —sin restar filas, cada bloque cuenta una vez— se liberan
**61 bloques con 32307 pasos (90,2 % de los 35823 de la cola)**; quedan
**218 con 3516 pasos**. Solape medido: de los 104 restantes que tocan
tabla residual, 61 se liberan y **43 no** (588 pasos), porque además pisan
otra familia residual. Lectura acotada a esta traza/modelo: el
desbloqueo medido de esas dos familias tabla residuales es el 90,2 % de
los pasos de la cola tras los 75, con solape en 43 bloques de poco paso
— sin afirmar que «arreglando X» la ruta acumulativa sea viable
(medición posterior y decisión D5, fuera de alcance)—. La equivalencia de
A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53, los snapshots de
A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Cola tras los 81 (A55, solo instrumento):** los 218 restantes de A54
(3516 pasos) por familia residual alcanzada fuera de los 81 excluidos —con
doble conteo declarado como en A47/A50/A53: un restante que pisa dos grupos
cuenta en ambas filas, también en pasos; multigrupo residual **35**, luego
la suma de filas no es 218 ni 3516; cada restante clasificado por todos los
grupos que pisa, sin casos especiales—: quedan solo tres filas, **extender
(126 bloques, 2918 pasos de fila), mul (99, 1869) y registro fuera del banco
(28, 226)**. El top-10 restante por pasos suma **1542 de 3516 (43,9 %)** y lo
encabeza `thumb:0x60406` (375 pasos, extender+mul; seis de los diez pisan
ambas familias); el resto son 208 bloques con 1974 pasos. Lectura acotada a
esta traza/modelo: tras los 81 la cola es pequeña y dispersa —ningún bloque
domina (el mayor es el 10,7 % de sus pasos) y el solapamiento residual es el
binomio extender+mul en el top— sin afirmar que «arreglando X» la ruta
acumulativa sea viable (medición posterior y decisión D5, fuera de
alcance)—. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54, los snapshots de
A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Sensibilidad extender+mul residuales (A56, solo instrumento):** el
conjunto residual exacto de ambas familias tras los 81 son **18** bloques
no-emisibles (extender y mul del censo menos los ya excluidos entre los
81; derivado del censo, sin hardcode). Excluyéndolos además (99 en
total) y recalculando por subconjunto sobre los 218 restantes de A55
—sin restar filas, cada bloque cuenta una vez— se liberan **190 bloques
con 3290 pasos (93,6 % de los 3516 de la cola)**; quedan **28 con 226
pasos**, exactamente los de la fila registro de A55. Solape medido: **cero**
con la tercera familia —los 190 restantes que tocan extender/mul residual
se liberan todos; ninguno pisa además registro en esta cola—, luego el
recálculo conjunto no difiere de la lectura por filas en este caso.
Lectura acotada a esta traza/modelo: el desbloqueo medido de extender+mul
residuales es el 93,6 % de los pasos de la cola tras los 81, sin solape con
registro — sin afirmar que «arreglando X» la ruta acumulativa sea viable
(medición posterior y decisión D5, fuera de alcance)—. La equivalencia de
A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55, los snapshots
de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Sensibilidad registro residual (A57, solo instrumento):** el conjunto
residual exacto tras los 99 son **4** bloques no-emisibles de registro fuera
del banco (del censo de A39 menos el ya excluido entre los 99; derivado del
censo, sin hardcode). Excluyéndolos además (**103** en total: el censo
completo de no-emisibles) y recalculando por subconjunto sobre los 28
restantes de A56 —cada bloque una vez, sin restar filas— se liberan **los
28 con sus 226 pasos (100 % de esa cola); quedan 0**. No hay ningún
restante inexplicable por las familias censadas: **noLiberados=0** y ningún
grupo fuera del conjunto total. Reconciliación computada en esta pasada
sobre los 775 contaminados de A40 con el conjunto total de 103: liberados
acumulados **775 bloques y 6414123 pasos** (con el conjunto completo es por
construcción: todo cierre contaminado solo alcanza no-emisibles del censo).
Lectura acotada a esta traza/modelo: la cadena de sensibilidades medida
cierra la cola —registro residual aporta el último 226 pasos (0,0035 % de
los contaminados) tras extender+mul— sin afirmar que «arreglando X» la ruta
acumulativa sea viable (medición posterior y decisión D5, fuera de
alcance)—. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56, los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Cadena consolidada (A58, solo instrumento):** en una sola pasada sana se
recomputan los acumulados sobre los 775 por subconjunto contra cada
conjunto-etapa (13, 21, 30, 75, 81, 99, 103; mismos conjuntos derivados en
A46/A49/A51/A52/A54/A56/A57, sin listas nuevas), sin restar la etapa
anterior. Acumulados liberados/pasos (incremento entre etapas como
diferencia de estos acumulados computados aquí): **13** → 91/6005557
(+91/+6005557); **21** → 123/6261537 (+32/+255980); **30** → 144/6338019
(+21/+76482); **75** → 496/6378300 (+352/+40281); **81** → 557/6410607
(+61/+32307); **99** → 747/6413897 (+190/+3290); **103** → 775/6414123
(+28/+226). Verificado en la pasada: conjuntos monótonos (cada etapa ⊇ la
anterior, por construcción al copiar el conjunto previo en cada derivación
y confirmado por comprobación explícita), acumulados monótonos en bloques y
pasos, suma de incrementos = 775/6414123, y cada intermedio coincide con el
medido en su etapa histórica (91/6005557 en 13; 123/6261537 en 21; 144,
496, 557 y 747 en 30/75/81/99). El cierre 775/6414123 es **por construcción**
al excluir el censo completo de 103, no evidencia de viabilidad. Lectura
acotada a esta traza/modelo: la cadena queda verificada de una vez, con el
grueso de pasos desbloqueados ya en los 13 iniciales (93,6 %) — sin afirmar
que «arreglando X» la ruta acumulativa sea viable (medición posterior y
decisión D5, fuera de alcance)—. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57, los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Inventario por bloque (A59, solo instrumento):** el perfil emite ahora
los **103** no-emisibles uno por línea (`A59_BLOQUE clave:pasosPropios:grupo`,
pasos propios = la misma magnitud `pasosPorBloque40` de las etapas), ordenados
por pasos propios descendente con desempate Dir ascendente y Thumb
(false<true). Suma de pasos propios: **1663693** (= total de A39, coincidencia
verificada en la pasada). Reconciliación por grupos contra el censo agregado
de A39/A41 —misma taxonomía vigente, sin renombrar—: blx-reg 45, desplazamiento
por registro 24, extender 15, mul 7, registro fuera del banco 5, tabla(42) 4,
tabla(43) 2, mla 1; suma 103. Cada bloque tiene exactamente un grupo por
construcción (asignación única en el censo) y duplicados = **0** en esta
salida. La cabeza la dominan dos bloques de desplazamiento (`0x627BA` 877352 y
`0x62792` 540290: entre ambos el 85,2 % de los 1663693) y la cola son 34
bloques con 0 pasos propios. Lectura acotada: inventario de medición en esta
traza, sin afirmar viabilidad al «arreglar» bloque alguno (decisión D5 fuera
de alcance)—. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58, los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Desglose de pasos por grupo (A60, solo instrumento):** agregando el mismo
inventario emitido en A59 (mismas claves, misma taxonomía, misma magnitud
`pasosPorBloque40`), los pasos propios por grupo son: **desplazamiento por
registro 24 bloques / 1541496 pasos (92,7 % del total)**, extender 15 /
79147, blx-reg 45 / 39118, tabla(43) 2 / 1887, mla 1 / 1792, mul 7 / 149,
registro fuera del banco 5 / 56 y tabla(42) 4 / 48. Suma de grupos =
**1663693**, verificada en la misma corrida contra la suma del inventario.
Cita acotada del crítico de A59, que se adopta: la reconciliación fuerte es
la agregación sobre las líneas emitidas (conteos por grupo + suma total);
`duplicados=0`/`sumaCoincide` internos no se citan como guardas
independientes. Este desglose por grupo de pasos es la evidencia nueva de
esta tarea; A59 no lo contenía. Lectura acotada a esta traza/modelo: sin
afirmar viabilidad al «arreglar» familia alguna (decisión D5 fuera de
alcance)—. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59
(las 103 líneas A59 idénticas en ambas corridas sanas), los snapshots de
A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Curva de cobertura top-n (A61, solo instrumento):** sobre el mismo
inventario ordenado de A59, sumando prefijos (denominador computado en esta
pasada desde el inventario, 1663693): n=1 → 877352 (**52,74 %**); n=2 →
1417642 (**85,21 %**, coincide con la cabeza de A59); n=3 → 1463572
(87,97 %); n=5 → 1541653 (92,66 %); n=10 → 1631195 (98,05 %); n=20 →
1660369 (99,80 %); n=50 → 1663547 (99,99 %); n=103 → 1663693 (100 %,
cierre verificado). Cita acotada como en A59/A60: la reconciliación fuerte
es la agregación sobre las líneas emitidas del inventario; los flags
internos (duplicados/sumaCoincide) no son guardas independientes. Lectura
acotada a esta traza/modelo: la curva es extremadamente concentrada —2
bloques cubren el 85,2 % de los pasos propios de los 103 y 10 cubren el
98,1 %— sin afirmar viabilidad al «arreglar» bloque alguno (decisión D5
fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60
(las 103 líneas A59 y el desglose A60 idénticos en ambas corridas sanas),
los snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Concentración intra-grupo (A62, solo instrumento):** por grupo, sobre el
mismo inventario ordenado de A59 y con el total del grupo computado en esta
pasada (reconciliado contra el desglose de A60 de la misma corrida): en
desplazamiento, top-1 `0x627BA` (877352, 56,92 % intra-grupo) y top-2
acumulado 1417642 (91,97 %; coincide con la cabeza de A59/A61); en extender,
top-1 `0x60B1E` (41337, 52,23 %) y top-2 78081 (98,65 %); en blx-reg, top-1
`0x5FA94` (26088, 66,69 %) y top-2 37648 (96,24 %); en tabla(43), top-1
`0x61062` (1867, 98,94 %) y top-2 1887 (100 % con sus 2 bloques); en mla, el
único bloque `0x63ECC` es top-1 = top-2 al 100 % (declarado, sin inventar un
segundo); en mul, top-1 `0x5FA1C` (75, 50,34 %) y top-2 102 (68,46 %); en
registro fuera del banco, top-1 `0x62142` (28, 50,00 %) y top-2 56 (100 %); en
tabla(42), top-1 `0x61714` (27, 56,25 %) y top-2 41 (85,42 %). Cita acotada
como en A59–A61: la reconciliación fuerte es la agregación sobre las líneas
emitidas del inventario; los flags internos no son guardas independientes.
Lectura acotada a esta traza/modelo: dentro de cada grupo los pasos propios
también están muy concentrados (top-2 ≥ 91 % en los tres grupos grandes),
sin afirmar viabilidad al «arreglar» familia alguna (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61
(las 103 líneas A59, el desglose A60 y la curva A61 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Cola tras el top-2 por grupo (A63, solo instrumento):** sobre el mismo
inventario ordenado de A59, por grupo cola = total − top2Acumulado (pasos y
% intra-grupo), con nº de bloques en la cola = max(0, n−2): desplazamiento
**123854 pasos (8,03 %) en 22 bloques**; blx-reg 1470 (3,76 %) en 43;
extender 1066 (1,35 %) en 13; mul 47 (31,54 %) en 5; tabla(42) 7 (14,58 %)
en 2; y cola 0 por construcción en tabla(43) (2 bloques, top2=total), mla
(1 bloque, único) y registro (top2=total=56 con 3 bloques restantes de 0
pasos, declarados sin inventar bloques). Suma de colas: **126444 pasos**;
totales por grupo reconciliados contra A60 y top-1/top-2 contra A62 en la
misma pasada (en particular desplazamiento 877352/1417642). Cita acotada como
en A59–A62: la reconciliación fuerte es la agregación sobre las líneas
emitidas del inventario; los flags internos no son guardas independientes.
Lectura acotada a esta traza/modelo: tras el top-2 quedan colas pequeñas en
todos los grupos (la mayor, desplazamiento, es el 8,0 % intra-grupo) — sin
afirmar que «arreglando X» la ruta acumulativa sea viable (medición
posterior y decisión D5, fuera de alcance)—. La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62
(las 103 líneas A59, el desglose A60, la curva A61 y la tabla A62 idénticos
en ambas corridas sanas), los snapshots de A26/A27 y el predicado quedan
intactos en la misma corrida sana.

**Desagregado por modo (A64, solo instrumento):** usando el campo `Thumb` de
la misma `ClaveBloque` que porta el inventario de A59 (bool: dos categorías
exhaustivas, sin tercer modo posible por construcción), los 103
no-emisibles son **103 Thumb (1663693 pasos, 100 %) y 0 ARM (0 pasos)**.
El cruce modo×grupo confirma que cada grupo está entero en Thumb sin
contradecir A60 (totales por grupo idénticos: desplazamiento 1541496,
extender 79147, blx-reg 39118, tabla(43) 1887, mla 1792, mul 149, registro 56,
tabla(42) 48; suma 103 bloques / 1663693 pasos, reconciliada en la pasada).
Cita acotada como en A59–A63: la reconciliación fuerte es la agregación sobre
las líneas emitidas del inventario; los flags internos no son guardas
independientes. Disco: dos intentos abortaron por ENOSPC literal en
`…/imagen.bin` (`eqTraspasoWasm=false`, no usados como evidencia); se liberó
solo con `go clean -cache` y la segunda corrida sana se obtuvo ejecutando el
binario ya compilado tras volver a liberar la caché, sin escrituras de
compilación durante la medición. Lectura acotada a esta traza/modelo: en esta
traza ningún bloque no-emisible es ARM — sin afirmar viabilidad al «arreglar»
modo alguno (medición posterior y decisión D5, fuera de alcance)—. La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62 y las colas
A63 idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con cero pasos propios por grupo (A65, solo instrumento):** con el
predicado exacto `pasosPropios == 0` sobre el mismo inventario de A59 (y
partición cero/>0 exhaustiva por bloque), los **34** ceros se reparten:
blx-reg 21 de 45 (positivos 24), desplazamiento 5 de 24 (19), extender 4 de
15 (11), registro 3 de 5 (2), mul 1 de 7 (6), y **0** en tabla(43) (2
positivos), tabla(42) (4) y mla (1). Los 69 positivos suman los
**1663693** pasos (los ceros aportan 0 por construcción, sin presentarlo como
reconciliación independiente). Cita acotada como en A59–A64: lo fuerte es la
agregación sobre las líneas emitidas del inventario; los flags internos no
son guardas independientes. Disco: intentos previos abortaron por ENOSPC
literal en `…/imagen.bin` (`eqTraspasoWasm=false`, no usados); se liberó solo
con `go clean -cache` y las corridas sanas se ejecutaron con el binario ya
compilado tras volver a liberar la caché, sin escrituras de compilación
durante la medición. Lectura acotada a esta traza/modelo: hay bloques
no-emisibles nunca ejecutados (0 pasos propios) en los grupos mostrados —
alcanzados como no-emisibles pero no ejecutados en esta traza es todo lo que
el dato dice; sin afirmar por qué tienen 0 ni viabilidad al «arreglar»
familia alguna (decisión D5 fuera de alcance)—. La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63 y el modo A64 idénticos en ambas corridas sanas), los snapshots de
A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Lista de claves con cero pasos propios (A66, solo instrumento):** las 34
claves del predicado `pasosPropios==0`, agrupadas por familia en el orden del
inventario de A59 (pasos desc; entre ceros Dir ascendente, Thumb false<true),
idénticas en ambas corridas sanas:
desplazamiento por registro (5): `0x60AD0, 0x60C06, 0x60CAC, 0x627E8,
0x62874`; extender (4): `0x604E8, 0x60C9C, 0x6A0B2, 0x6A0BA`; blx-reg (21):
`0x53246, 0x53D0C, 0x5FAC0, 0x5FDA0, 0x5FDCE, 0x5FE1C, 0x5FE44, 0x6007E,
0x60500, 0x6065E, 0x6067E, 0x607BA, 0x60ED4, 0x60F28, 0x688CC, 0x688DC,
0x6896E, 0x68998, 0x689AC, 0x68F14, 0x69EE8`; mul (1): `0x5FA48`; registro
fuera del banco (3): `0x2BC40, 0x623F8, 0x62702`; tabla(43), tabla(42) y mla:
ninguna (0). Total **34 distintas** (cada clave, un grupo por construcción del
inventario), conteos por grupo coincidentes con A65 (21/5/4/3/1/0/0/0 según
taxonomía); las líneas `A59_BLOQUE` con pasos=0 de esta corrida son exactamente
estas 34. Cita acotada como en A59–A65: lo fuerte es la agregación sobre las
líneas emitidas del inventario; los flags internos no son guardas
independientes. Disco: varios intentos abortaron por ENOSPC literal en
`…/imagen.bin` (`eqTraspasoWasm=false`, no usados como evidencia); se liberó
solo con `go clean -cache` y las corridas sanas se ejecutaron con el binario
ya compilado tras volver a liberar la caché. Lectura acotada a esta
traza/modelo: lista de bloques alcanzados como no-emisibles pero no ejecutados
en esta traza; no se afirma por qué tienen 0 pasos ni viabilidad al «arreglar»
bloque alguno (decisión D5 fuera de alcance). La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64 y la partición A65 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Rangos de magnitud entre positivos (A67, solo instrumento):** sobre el
mismo inventario de A59, los 69 bloques con pasos propios >0 por rangos con
fronteras exactas —cada positivo cae en exactamente un rango, partición
exhaustiva por construcción del predicado de rango—: **[1]: 1 bloque, 1 paso;
[2-10]: 14, 95; [11-100]: 23, 818; [101-1000]: 13, 3586; [>1000]: 18,
1659193**. Suma de conteos = **69** y suma de pasos por rango = **1663693**
(el total de positivos de A65, que a su vez es el total de A59 porque los 34
ceros aportan 0 — dicho así, sin venderlo como reconciliación independiente:
la cita acotada de A59–A66 sigue valiendo, lo fuerte es la agregación sobre
las líneas emitidas del inventario y los flags internos no son guardas
independientes). Lectura acotada a esta traza/modelo: distribución de
medición —18 bloques >1000 concentran el 99,7 % de los pasos propios, y 38 de
los 69 positivos tienen ≤100 pasos que suman 914—, sin afirmar nada más allá
del conteo/suma medidos ni viabilidad al «arreglar» bloque alguno (decisión
D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65 y la lista A66 idénticos en ambas corridas
sanas), los snapshots de A26/A27 y el predicado quedan intactos en la misma
corrida sana.

**Matriz rango×grupo (A68, solo instrumento):** conteos de bloques por celda
(evidencia primaria; rangos [1], [2-10], [11-100], [101-1000], [>1000]):
desplazamiento 0/1/2/4/12 (19 positivos); extender 0/2/3/4/2 (11); blx-reg
0/8/9/5/2 (24); tabla(43) 0/0/1/0/1 (2); mla 0/0/0/0/1 (1); mul 0/2/4/0/0 (6);
registro 0/0/2/0/0 (2); tabla(42) 1/1/2/0/0 (4). Márgenes por rango =
1/14/23/13/18 (= A67) y por grupo = positivos de A65 (19/11/24/2/1/6/2/4;
suma 69), reconciliados en la misma pasada. Como evidencia adicional
separada (no mezclada con el conteo), los pasos por celda suman 1663693
(filas: desplazamiento 0/9/124/1558/1539805; extender 0/16/119/931/78081;
blx-reg 0/49/324/1097/37648; tabla(43) 0/0/20/0/1867; mla 0/0/0/0/1792; mul
0/15/134/0/0; registro 0/0/56/0/0; tabla(42) 1/6/41/0/0). Hueco de A67
asentado en el cruce: ningún positivo cae exactamente en 100, 101, 1000 ni
1001 pasos (bordes=0; predicados exactos en código). Cita acotada como en
A59–A67: lo fuerte es la agregación sobre las líneas emitidas del inventario;
los flags internos no son guardas independientes. Lectura acotada a esta
traza/modelo: distribución de medición, sin afirmar viabilidad al «arreglar»
familia o rango alguno (decisión D5 fuera de alcance). La equivalencia de
A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66 y los rangos A67 idénticos
en ambas corridas sanas), los snapshots de A26/A27 y el predicado quedan
intactos en la misma corrida sana.

**Fan-in de los bloques cero (A69, solo instrumento):** para cada una de las
34 claves con `pasosPropios==0` (selección por el mismo predicado sobre el
inventario de A59, sin hardcodear), nº de contaminados de los 775 cuyo cierre
BFS de A40/A45 (`conjuntosAlcanzados45`) la contiene y suma de los pasos
propios de esos contaminados (clave: fanIn/pasosFanIn). Desplazamiento:
`0x60AD0` 0/0, `0x60C06` 0/0, `0x60CAC` 53/332462, `0x627E8` 0/0, `0x62874`
0/0. Extender: `0x604E8` 33/1485, `0x60C9C` 53/332462, `0x6A0B2` 0/0,
`0x6A0BA` 0/0. Blx-reg: `0x53246` 6/3, `0x53D0C` 13/28, `0x5FAC0` 1/4348,
`0x5FDA0` 49/5339, `0x5FDCE` 50/5339, `0x5FE1C` 59/5709, `0x5FE44` 60/5709,
`0x6007E` 0/0, `0x60500` 33/1485, `0x6065E` 0/0, `0x6067E` 0/0, `0x607BA`
25/67, `0x60ED4` 5/150, `0x60F28` 20/844, `0x688CC` 17/40, `0x688DC` 18/40,
`0x6896E` 46/40, `0x68998` 46/40, `0x689AC` 46/40, `0x68F14` 18/8291,
`0x69EE8` 2/14. Mul: `0x5FA48` 33/1485. Registro: `0x2BC40` 14/58,
`0x623F8` 2/168, `0x62702` 14/168. Suma de fan-ins **716** y de pasos por
fan-in **705814**, con doble conteo declarado (un contaminado que alcanza
dos bloques cero cuenta en ambos: esas sumas no son 775 ni 6414123). Los 34
cubiertos son exactamente la lista de A66 —conteos por grupo 21/5/4/3/1/0/0/0
como en A65/A66— y cada fan-in está en [0,775] con pasos ≤6414123. Cita
acotada como en A59–A68: lo fuerte es la agregación sobre las líneas emitidas
(inventario A59 + cierres de esta corrida); los flags internos no son guardas
independientes. Lectura acotada a esta traza/modelo: fan-in de medición —
9 bloques cero no los alcanza ningún contaminado (fanIn=0) y el mayor
alcance es 60 contaminados— sin afirmar por qué tienen 0 pasos ni viabilidad
al «arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67 y la matriz
A68 idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Histograma por multiplicidad de ceros (A70, solo instrumento):** para cada
uno de los 775 contaminados, k = nº de bloques cero (predicado
`pasosPropios==0`) en su conjunto alcanzado de A40/A45. Cubetas
(contaminados/pasos): **k=0: 465 / 6060456**; k=1: 117 / 13803; k=2: 64 /
333000; k=3: 60 / 1485; k=4: 54 / 5339; k=5: 15 / 40 (sin cubetas >5 en esta
traza). Reconciliación cruzada en esta misma pasada: Σk·n(k) = **716** =
suma de fan-ins de A69; total de contaminados **775** y suma de pasos de las
cubetas **6414123**. La cubeta k=0 (ningún cero alcanzado) concentra 465
contaminados y el 94,5 % de los pasos contaminados. Cita acotada como en
A59–A69: lo fuerte es la agregación sobre las líneas/cierres emitidos de esta
corrida; los flags internos no son guardas independientes. Lectura acotada a
esta traza/modelo: distribución de medición desde el lado del contaminado,
sin afirmar por qué tienen 0 los bloques cero ni viabilidad al «arreglar»
bloque alguno (decisión D5 fuera de alcance). La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68 y el fan-in A69 idénticos en ambas corridas sanas), los snapshots de
A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Curva por pasosFanIn (A71, solo instrumento):** ordenando los 34 bloques
cero por pasosFanIn descendente (desempate Dir ascendente, Thumb
false<true) y sumando prefijos, con denominador computado en esta pasada
desde los fan-ins (**705814**, igual a la suma de A69 presente en la misma
salida): n=1 → 332462 (47,10 %); n=2 → 664924 (94,21 %); n=3 → 673215
(95,38 %); n=5 → 684633 (97,00 %); n=10 → 702629 (99,55 %); n=25 → 705814
(100 %); n=34 → 705814 (100 %). La cabeza coincide con A69: los dos mayores
son `0x60CAC` (desplazamiento) y `0x60C9C` (extender), 332462 pasosFanIn cada
uno; los 9 con fanIn=0 quedan en la cola aportando 0 (por eso n=25 ya cierra
en el total). Cita acotada como en A59–A70: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida (inventario A59 + cierres de
A40/A45); los flags internos no son guardas independientes; y el doble conteo
de 705814 se declara (no es un subconjunto de pasos contaminados disjuntos:
un contaminado que alcanza dos ceros suma sus pasos en ambos fan-ins).
Lectura acotada a esta traza/modelo: concentración de medición, sin afirmar
por qué tienen 0 los bloques cero ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69 y el histograma A70 idénticos en ambas corridas sanas),
los snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Agregado por grupo de los fan-ins cero (A72, solo instrumento):** sobre los
mismos fan-ins de A69 computados en esta pasada (sin pegar totales de
pasadas), por grupo —bloques cero / con fanIn=0 / suma de fan-ins / suma de
pasosFanIn—: desplazamiento **5 / 4 / 53 / 332462**; extender **4 / 2 / 86 /
333947**; blx-reg **21 / 3 / 514 / 37526**; tabla(43) 0/0/0/0; mla 0/0/0/0;
mul **1 / 0 / 33 / 1485**; registro **3 / 0 / 30 / 394**; tabla(42) 0/0/0/0.
Sumas sobre grupos: **34** bloques cero, **716** fan-ins y **705814**
pasosFanIn —idénticas a las de A69/A71 presentes en la misma salida—, con
doble conteo declarado (un contaminado que alcanza dos ceros —también del
mismo grupo— cuenta dos veces en la suma del grupo: las sumas por grupo no
son contaminados ni pasos disjuntos, no son 775 ni 6414123). Los 9 ceros con
fanIn=0 caen en desplazamiento (4), extender (2) y blx-reg (3), sin aportar a
las sumas. Cita acotada como en A59–A71: lo fuerte es la agregación sobre las
líneas/cierres emitidos de esta corrida; los flags internos no son guardas
independientes. Lectura acotada a esta traza/modelo: agregado de medición,
sin afirmar por qué tienen 0 los bloques cero ni viabilidad al «arreglar»
familia alguna (decisión D5 fuera de alcance). La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70 y la curva A71 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Co-ocurrencia entre pares de bloques cero (A73, solo instrumento):** para
cada par no ordenado de bloques cero distintos (de los 34 de A66, sin
hardcodear claves), contaminados cuyo cierre de A40/A45 contiene ambos y suma
de sus pasos propios. Solo **21 de los 561** pares posibles comparten ≥1
contaminado (540 con 0). Top-10 por contaminados compartidos (desempate
pasos compartidos desc, luego claves asc): (`0x5FE1C`+`0x5FE44`, ambos
blx-reg, 59/5709); (`0x60CAC` desplazamiento + `0x60C9C` extender, 53/332462);
(`0x5FDCE`+`0x5FE1C`, 50/5339); (`0x5FDCE`+`0x5FE44`, 50/5339);
(`0x5FDA0`+`0x5FDCE`, 49/5339); (`0x5FDA0`+`0x5FE1C`, 49/5339);
(`0x5FDA0`+`0x5FE44`, 49/5339); y tres pares blx-reg `0x689xx` con 46/40 cada
uno. Reconciliación en esta pasada: la suma sobre pares de contaminados
compartidos es **718**, coincidente con Σ C(k,2)·n(k) del histograma de A70
de la misma corrida (no es 716: esa es la suma de fan-ins de A69, también
presente e idéntica en la salida). Cita acotada como en A59–A72: lo fuerte es
la agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes. Lectura acotada a esta traza/modelo:
co-ocurrencia de medición —casi todo par de ceros nunca co-aparece en un
mismo cierre contaminado—, sin afirmar por qué tienen 0 los bloques cero ni
viabilidad al «arreglar» par o bloque alguno (decisión D5 fuera de alcance).
La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71 y el agregado A72
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida sana.

**Pares por combinación de grupos (A74, solo instrumento):** agregando los
pares de A73 de esta pasada por combinación de grupos (conteos como evidencia
primaria: pares con ≥1 compartido / posibles / suma de compartidos;
desplazamiento+extender **1/20/53**, extender+blx-reg **1/84/33**,
extender+mul **1/4/33**, blx-reg+blx-reg **16/210/564**, blx-reg+mul
**1/21/33**, registro+registro **1/3/2**; las demás 30 combinaciones 0 con
sus posibles declarados en la salida). Como evidencia adicional separada, los
pasos compartidos por combinación suman **369889** (desplazamiento+extender
332462; blx+blx 32804; los tres cruces con mul/blx/extender a 1485 cada uno;
registro+registro 168). Reconciliación en esta pasada: pares con ≥1 = **21**
(= A73 presente en la misma salida), suma de compartidos = **718** =
Σ C(k,2)·n(k) de A70 en la misma salida (no 716, la suma de fan-ins), y
posibles = **561**. Cita acotada como en A59–A73: lo fuerte es la agregación
sobre las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; 718 (pares) y 716 (fan-ins) no se confunden. Lectura
acotada a esta traza/modelo: casi toda la co-ocurrencia es intra-grupo
blx-reg (16 de 21 pares, 564 compartidos); los cruces con ≥1 son 4
(desplazamiento+extender: 1 par, 53 compartidos, 332462 pasos; extender+
blx-reg, extender+mul y blx-reg+mul: 1 par y 33 compartidos cada uno) y los
intra-grupo con ≥1 son 2 (blx-reg+blx-reg: 16 pares, 564 compartidos;
registro+registro: 1 par, 2 compartidos) — sin afirmar por
qué tienen 0 los bloques cero ni viabilidad al «arreglar» par o bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72 y los
21 pares de A73 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Patrones de grupos por contaminado (A75, solo instrumento):** para cada
contaminado con k≥1, el conjunto de grupos de sus bloques cero alcanzados
(un grupo una sola vez por contaminado) da solo **cuatro patrones** en esta
traza: **{blx-reg} 196 contaminados / 19494 pasos**; **{desplazamiento,
extender} 53 / 332462**; **{extender, blx-reg, mul} 33 / 1485**; **{registro}
28 / 226**. Suma de patrones: **310 contaminados / 353667 pasos** (= 775−465 y
6414123−6060456 de A70, verificados con las cifras de esta corrida, no pegados
de A70); el patrón vacío (k=0, **465 contaminados / 6060456 pasos**) queda
fuera de la tabla pero declarado. Cita acotada como en A59–A74: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes. Lectura acotada a esta traza/modelo:
196 contaminados alcanzan solo blx-reg frente a 53 con el patrón
desplazamiento+extender (que concentra 332462 de los 353667 pasos de los
patrones), sin afirmar por qué tienen 0 los bloques cero ni viabilidad al
«arreglar» bloque o grupo alguno (decisión D5 fuera de alcance); ningún otro
patrón aparece en esta traza —ausencia medida, no imposibilidad—. La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73 y las combinaciones A74 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Matriz patrón×k (A76, solo instrumento):** cruzando el patrón de grupos de
A75 con la multiplicidad k de A70 en la misma pasada (conteos por celda como
evidencia primaria y pasos por celda como evidencia adicional separada, sin
mezclar magnitudes): **{blx-reg}** k=1: 91/13745, k=2: 9/370, k=3: 27/0, k=4:
54/5339, k=5: 15/40 (196/19494); **{desplazamiento, extender}** solo k=2:
53/332462; **{extender, blx-reg, mul}** solo k=3: 33/1485; **{registro}** k=1:
26/58, k=2: 2/168 (28/226). Solo se emiten celdas presentes en esta traza (sin
cubetas vacías inventadas). Márgenes reconciliados en la misma pasada: por
patrón = totales de A75 (196/53/33/28 y sus pasos) y por k (solo k≥1) =
histograma de A70 (117/64/60/54/15); Σ celdas = **310 contaminados y 353667
pasos**. Cita acotada como en A59–A75: lo fuerte es la agregación sobre las
líneas/cierres emitidos de esta corrida; los flags internos no son guardas
independientes. Lectura acotada a esta traza/modelo: distribución de medición
patrón×k, sin afirmar por qué tienen 0 los bloques cero ni viabilidad al
«arreglar» bloque o grupo alguno (decisión D5 fuera de alcance); las celdas
ausentes son ausencias medidas en esta traza, no imposibilidades. La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74 y los patrones A75 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Contaminados con cero pasos propios (A77, solo instrumento):** partición de
los 775 contaminados por `pasosPropios==0` vs >0 (predicado exacto; la
evidencia es el conteo por celda, con la suma de pasos de los >0 como
magnitud separada), desagregada por patrón×k en esta misma pasada. Totales:
**242 con 0 pasos y 533 con >0** (suma 775); la suma de pasos de los >0 es
**6414123** (los de 0 aportan 0 por construcción, declarado sin venderlo como
reconciliación independiente). Por celda (ceros/positivos/pasosPositivos): `{}` k=0:
93/372/6060456; `{blx-reg}` k=1: 28/63/13745, k=2: 7/2/370, k=3: 27/0/0, k=4:
32/22/5339, k=5: 12/3/40; `{desplazamiento, extender}` k=2: 12/41/332462;
`{extender, blx-reg, mul}` k=3: 17/16/1485; `{registro}` k=1: 14/12/58, k=2:
0/2/168. Márgenes reconciliados contra A75 (por patrón) y A70 (por k, conteo y
pasos) presentes e idénticos en la misma salida, y la matriz A76 para k≥1
sigue cerrando en 353667. Cita acotada como en A59–A76: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes (el flag de coincidencia de esta
pasada sí comprueba márgenes por patrón y por k en conteo y pasos, y se cita
solo como eso). Lectura acotada a esta traza/modelo: 242 contaminados nunca
ejecutados según el dato (bloques contaminados con 0 pasos propios), sin
afirmar por qué tienen 0 ni viabilidad al «arreglar» bloque alguno (decisión
D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75 y la matriz A76
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida sana.

**El único bloque con 1 paso (A78, solo instrumento):** seleccionando por el
predicado exacto `pasosPropios==1` sobre el inventario de A59 (sin hardcodear
la clave), hay exactamente **1**: **`thumb:0x642FC`**, del grupo
`emisor: operación tabla (OpCPU 42) fuera del subconjunto en BLOQUE`. No
es un bloque cero, así que el fan-in de cero de A69 no le aplica; en su lugar
se emite su alcance-por-cierre: lo alcanza **1** contaminado de los 775, de
**10** pasos propios. Su patrón×k propios, recomputando su BFS con los mismos
criterios de A76/A77, es **{} con k=0** (no alcanza ningún bloque cero
no-emisible en su cierre). Reconciliación en esta pasada: el rango [1] de A67
presente en la misma salida coincide (1 bloque / 1 paso) y la suma de los 103
sigue siendo 1663693 con los 34 ceros de A66 idénticos. Cita acotada como en
A59–A77: lo fuerte es la agregación sobre las líneas/cierres emitidos de esta
corrida; los flags internos no son guardas independientes. Lectura acotada a
esta traza/modelo: identidad de medición, sin afirmar por qué tiene 1 paso ese
bloque ni viabilidad al «arreglarlo» (decisión D5 fuera de alcance). La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76 y la
partición A77 idénticos en ambas corridas sanas), los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 3 pasos (A80, solo instrumento):** seleccionando por
el predicado exacto `pasosPropios==3` sobre el inventario de A59 (sin
hardcodear claves, conteos ni pasos), **no hay ningún bloque** con 3 pasos
propios en esta traza: la salida literal es
`A80_RESUMEN tresPasos=0 sumaPasosBloques=0 dosPasosA79=1
rango210A67Bloques=14 rango210A67Pasos=95 dentroDeRango=true`, sin líneas
`A80_TRES` que emitir (no se fuerza ningún bloque). El subconjunto ==3
(0 bloques, 0 pasos) sale del interior del rango [2-10] de A67 presente en la
misma salida (14 bloques / 95 pasos; con el único ==2 de A79 presente en la
misma salida: 0+1 ≤ 14 y 0+2 ≤ 95, sin presentar A67 como si ya emitiera el
subconjunto), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de
A66 idénticos. Cita acotada como en A59–A79: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; aquí ni siquiera
hay bloque que la requiera). Lectura acotada a esta traza/modelo: ausencia
medida en esta traza, sin afirmar por qué ningún bloque tiene 3 pasos ni
viabilidad al «arreglar» bloque alguno (decisión D5 fuera de alcance). La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78 y la lista A79 idénticos en ambas corridas
sanas), los snapshots de A26/A27 y el predicado quedan intactos en la misma
corrida sana.

**Bloques con exactamente 2 pasos propios (A79, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==2` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **1**:
**`thumb:0x6268`**, del grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
(cadena completa literal, como en la ficha corregida de A78). No es un bloque
cero, así que el fan-in de cero de A69 no le aplica; en su lugar se emite su
alcance-por-cierre: lo alcanza **1** contaminado de los 775, de **18** pasos
propios. Límite declarado: la identidad de ese contaminador
alcanzador no es recomputable externamente desde las líneas emitidas (A45
no vuelca los conjuntos alcanzados) y se verifica por inspección de código
(`main.go:4279-4290`, bucle sobre `contaminadosLista40`/
`conjuntosAlcanzados45`) más reproducción numérica en la misma corrida sana.
Su patrón×k propios, recomputando su BFS con los mismos criterios de
A76/A77, es **{} con k=0**. Reconciliación en esta pasada: este subconjunto
==2 suma 2 pasos y su conteo (1) está dentro del rango [2-10] de A67 presente
en la misma salida (14 bloques / 95 pasos; sin presentarlo como si A67 ya lo
emitiera), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos. Cita acotada como en A59–A78: lo fuerte es la agregación sobre las
líneas/cierres emitidos de esta corrida; los flags internos no son guardas
independientes. Lectura acotada a esta traza/modelo: identidad de medición,
sin afirmar por qué tiene 2 pasos ese bloque ni viabilidad al «arreglarlo»
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77 y la ficha A78 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 4 pasos propios (A81, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==4` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos, ni el «2» sugerido por el
recomputo externo), hay exactamente **2**: `thumb:0x540C4` y
`thumb:0x60622`, ambos del grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): `0x540C4` lo alcanza 0 contaminados (0 pasos); `0x60622`, 1
contaminado de 3 pasos propios. Patrón×k propios de su BFS: **{} con k=0**
en ambos. Reconciliación en esta pasada: el subconjunto ==4 (2 bloques, 8
pasos) sale del interior del rango [2-10] de A67 presente en la misma salida
(14/95; junto a ==2 de A79 y ==3 de A80 presentes en la misma salida:
2+1+0 ≤ 14 y 8+2+0 ≤ 95, sin presentar A67 como si ya emitiera el
subconjunto), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de
A66 idénticos. Cita acotada como en A59–A80: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del alcanzador
de A79/A80 (la identidad de un contaminador alcanzador no es recomputable
externamente desde las líneas A45 no emitidas; verificación por inspección
de código más reproducción numérica). Lectura acotada a esta traza/modelo:
identidad de medición, sin afirmar por qué tienen 4 pasos esos bloques ni
viabilidad al «arreglarlos» (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79 y la ausencia A80 idénticos en
ambas corridas sanas), los snapshots de A26/A27 y el predicado quedan
intactos en la misma corrida sana.

**Bloques con exactamente 5 pasos (A82, solo instrumento):** seleccionando
por el predicado exacto `pasosPropios==5` sobre el inventario de A59 (sin
hardcodear claves, conteos ni pasos, ni ningún cero sugerido por recomputos
externos previos), **no hay ningún bloque** con 5 pasos propios en esta
traza: la salida literal es `A82_RESUMEN cincoPasos=0 sumaPasosBloques=0
dosPasosA79=1 tresPasosA80=0 cuatroPasosA81=2 rango210A67Bloques=14
rango210A67Pasos=95 dentroDeRango=true`, sin líneas `A82_CINCO` que emitir
(no se fuerza ningún bloque). El subconjunto ==5 (0 bloques, 0 pasos) sale
del interior del rango [2-10] de A67 presente en la misma salida (14/95;
junto a ==2/==3/==4 presentes en la misma salida: conteos 1+0+2+0=3 ≤ 14 y
pasos 2+0+8+0=10 ≤ 95, sin presentar A67 como si ya emitiera el subconjunto),
y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66 idénticos.
Cita acotada como en A59–A80: lo fuerte es la agregación sobre las
líneas/cierres emitidos de esta corrida; los flags internos no son guardas
independientes; y se mantiene la declaración de límite del alcanzador de
A79/A81 (la identidad de un contaminador alcanzador no es recomputable
externamente desde las líneas A45 no emitidas; verificación por inspección
más reproducción numérica) — aquí ni siquiera hay bloque que la requiera.
Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar por qué
ningún bloque tiene 5 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80 y la lista A81
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida sana.

**Bloques con exactamente 6 pasos propios (A83, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==6` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos, ni ningún conteo sugerido),
hay exactamente **3**: `thumb:0x12F8C` y `thumb:0x606EC`, del grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
(cadena completa literal), y `thumb:0x636E6`, del grupo
`emisor: operación tabla (OpCPU 42) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): `0x12F8C` lo alcanzan 0 contaminados (0 pasos); `0x606EC`, 24
contaminados (180 pasos propios); `0x636E6`, 8 contaminados (370 pasos).
Patrón×k propios de su BFS: **{} con k=0** en los tres. Reconciliación en
esta pasada: este subconjunto ==6 (3 bloques, 18 pasos) sale del interior del
rango [2-10] de A67 presente en la misma salida (14/95; junto a ==2/==3/==4/==5
presentes en la misma salida: conteos 3+2+0+1+0=6 ≤ 14 y pasos 18+8+0+2+0=28 ≤
95, sin presentar A67 como si ya emitiera el subconjunto), y la suma de los
103 sigue siendo 1663693 con los 34 ceros de A66 idénticos. Cita acotada como
en A59–A82: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se mantiene
la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas A45
no emitidas; verificación por inspección más reproducción numérica) para cada
bloque emitido. Lectura acotada a esta traza/modelo: identidad de medición,
sin afirmar por qué tienen 6 pasos esos bloques ni viabilidad al «arreglarlos»
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81 y
la ausencia A82 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 7 pasos propios (A84, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==7` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **3**:
`thumb:0x6060C` y `thumb:0x63ADC` —del grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE` el
primero y `emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE`
el segundo (cadenas completas literales)— y `thumb:0x64172`, del grupo
`emisor: operación extender (OpCPU 50) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): `0x6060C` lo alcanza 1 contaminado (6 pasos propios); `0x63ADC`, 1
contaminado (4 pasos); `0x64172`, 2 contaminados (12 pasos). Patrón×k propios
de su BFS: **{} con k=0** en los tres. Reconciliación en esta pasada: este
subconjunto ==7 (3 bloques, 21 pasos) sale del interior del rango [2-10] de
A67 presente en la misma salida (14/95; junto a ==2/==3/==4/==5/==6 presentes
en la misma salida: conteos 1+0+2+0+3+3=9 ≤ 14 y pasos 2+0+8+0+18+21=49 ≤ 95,
sin presentar A67 como si ya emitiera el subconjunto), y la suma de los 103
sigue siendo 1663693 con los 34 ceros de A66 idénticos. Cita acotada como en
A59–A83: lo fuerte es la agregación sobre las líneas/cierres emitidos de esta
corrida; los flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un contaminador
alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) para cada bloque
emitido. Lectura acotada a esta traza/modelo: identidad de medición, sin
afirmar por qué tienen 7 pasos esos bloques ni viabilidad al «arreglarlos»
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82 y la lista A83 idénticos en ambas corridas sanas), los snapshots
de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 8 pasos propios (A85, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==8` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **1**:
**`thumb:0x64182`** —nótese que el predicado es ==8 exacto, no el rango
[8] de A67, que no existe como tal—, del grupo
`emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE` (cadena
completa literal). Alcance-por-cierre (rotulado así, no fan-in de cero):
lo alcanzan **2** contaminados de los 775, de **12** pasos propios en total.
Patrón×k propios de su BFS: **{} con k=0**. Reconciliación en esta pasada: el
subconjunto ==8 (1 bloque, 8 pasos) sale del interior del rango [2-10] de A67
presente en la misma salida (14/95; junto a ==2/==3/==4/==5/==6/==7 presentes
en la misma salida, en orden ascendente: conteos **1+0+2+0+3+3+1=10 ≤ 14** y
pasos **2+0+8+0+18+21+8=57 ≤ 95**, sin presentar A67 como si ya emitiera el
subconjunto), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de
A66 idénticos. Cita acotada como en A59–A84: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del alcanzador
de A79 (la identidad de un contaminador alcanzador no es recomputable
externamente desde las líneas A45 no emitidas; verificación por inspección
más reproducción numérica) para cada bloque emitido. Lectura acotada a esta
traza/modelo: identidad de medición, sin afirmar por qué tiene 8 pasos ese
bloque ni viabilidad al «arreglarlo» (decisión D5 fuera de alcance). La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83 y la lista A84 idénticos en ambas corridas
sanas), los snapshots de A26/A27 y el predicado quedan intactos en la misma
corrida sana.

**Bloques con exactamente 9 pasos propios (A86, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==9` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **2**:
`thumb:0x62864`, del grupo
`emisor: desplazamiento por registro en BLOQUE (fuera del subconjunto)`
(cadena completa literal), y `thumb:0x6889C`, del grupo
`emisor: operación extender (OpCPU 50) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): a `0x62864` lo alcanzan **41** contaminados (1796219 pasos propios en
total); a `0x6889C`, **13** contaminados (40 pasos). Patrón×k propios de su
BFS: `0x62864` → **{} con k=0**; `0x6889C` →
**{`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`}
con k=5**. Reconciliación en esta pasada: este subconjunto ==9 (2 bloques, 18
pasos) sale del interior del rango [2-10] de A67 presente en la misma salida
(14/95; junto a ==2/==3/==4/==5/==6/==7/==8 presentes en la misma salida, en
orden ascendente: conteos **1+0+2+0+3+3+1+2=12 ≤ 14** y pasos
**2+0+8+0+18+21+8+18=75 ≤ 95**, sin presentar A67 como si ya emitiera el
subconjunto), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de
A66 idénticos. Cita acotada como en A59–A85: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del alcanzador
de A79 (la identidad de un contaminador alcanzador no es recomputable
externamente desde las líneas A45 no emitidas; verificación por inspección
más reproducción numérica) para cada bloque emitido. Lectura acotada a esta
traza/modelo: identidad de medición, sin afirmar por qué tienen 9 pasos esos
bloques ni viabilidad al «arreglarlos» (decisión D5 fuera de alcance). La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84 y la lista A85 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Bloques con exactamente 10 pasos propios (A87, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==10` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **2**:
`thumb:0x605FA` y `thumb:0x60674`, ambos del grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): a `0x605FA` lo alcanzan **11** contaminados (50 pasos propios en total);
a `0x60674`, **1** contaminado (2 pasos). Patrón×k propios de su BFS:
**{} con k=0** en ambos. Reconciliación y cierre de la partición en esta
pasada: este subconjunto ==10 (2 bloques, 20 pasos) sale del interior del
rango [2-10] de A67 presente en la misma salida (14/95; junto a
==2/==3/==4/==5/==6/==7/==8/==9 presentes en la misma salida, en orden
ascendente: conteos **1+0+2+0+3+3+1+2+2=14** y pasos
**2+0+8+0+18+21+8+18+20=95** —la suma ==2..==10 de esta pasada CIERRA
exactamente el rango [2-10] de A67, sin presentar A67 como si ya emitiera los
subconjuntos—), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de
A66 idénticos. Cita acotada como en A59–A86: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del alcanzador
de A79 (la identidad de un contaminador alcanzador no es recomputable
externamente desde las líneas A45 no emitidas; verificación por inspección
más reproducción numérica) para cada bloque emitido. Lectura acotada a esta
traza/modelo: identidad de medición y cierre aritmético de la partición, sin
afirmar por qué tienen 10 pasos esos bloques ni viabilidad al «arreglarlos»
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84 y la lista A85 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Bloques con exactamente 11 pasos propios (A88, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==11` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **1**:
**`thumb:0x60654`**, del grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): lo alcanzan **15** contaminados de los 775 (170 pasos propios en
total). Patrón×k propios de su BFS: **{} con k=0**. Reconciliación en esta
pasada: este subconjunto ==11 (1 bloque, 11 pasos) sale del interior del
rango [11-100] de A67 presente en la misma salida (23/818; sin presentar A67
como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Cita acotada como en A59–A87: lo
fuerte es la agregación sobre las líneas/cierres emitidos de esta corrida;
los flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un contaminador
alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) para cada bloque
emitido. Lectura acotada a esta traza/modelo: identidad de medición, sin
afirmar por qué tiene 11 pasos ese bloque ni viabilidad al «arreglarlo»
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86 y el
cierre A87 idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 12 pasos propios (A89, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==12` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **1**:
**`thumb:0x137BC`**, del grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): lo alcanzan **3** contaminados de los 775 (24 pasos propios en total).
Patrón×k propios de su BFS: **{} con k=0**. Reconciliación en esta pasada: el
subconjunto ==12 (1 bloque, 12 pasos) sale del interior del rango [11-100] de
A67 presente en la misma salida (23/818; junto a ==11 presente en la misma
salida: conteos 1+1=2 ≤ 23 y pasos 11+12=23 ≤ 818, sin presentar A67 como si
ya emitiera el subconjunto), y la suma de los 103 sigue siendo 1663693 con los
34 ceros de A66 idénticos. Cita acotada como en A59–A88: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) para cada bloque emitido. Lectura
acotada a esta traza/modelo: identidad de medición, sin afirmar por qué tiene
12 pasos ese bloque ni viabilidad al «arreglarlo» (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87 y la lista A88 idénticos en ambas corridas sanas), los snapshots
de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 13 pasos propios (A90, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==13` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **1**:
**`thumb:0x63EA0`**, del grupo
`emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): lo alcanzan **25** contaminados de los 775 (3220061 pasos propios en
total). Patrón×k propios de su BFS: **{} con k=0**. Reconciliación en esta
pasada: este subconjunto ==13 (1 bloque, 13 pasos) sale del interior del
rango [11-100] de A67 presente en la misma salida (23/818; junto a ==11 y ==12
presentes en la misma salida: conteos 1+1+1=3 ≤ 23 y pasos 11+12+13=36 ≤ 818,
sin presentar A67 como si ya emitiera el subconjunto), y la suma de los 103
sigue siendo 1663693 con los 34 ceros de A66 idénticos. Cita acotada como en
A59–A89: lo fuerte es la agregación sobre las líneas/cierres emitidos de esta
corrida; los flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un contaminador
alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) para cada bloque
emitido. Lectura acotada a esta traza/modelo: identidad de medición, sin
afirmar por qué tiene 13 pasos ese bloque ni viabilidad al «arreglarlo»
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88 y la lista A89 idénticos en ambas corridas sanas),
los snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 14 pasos propios (A91, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==14` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **1**:
**`thumb:0x68E9C`**, del grupo
`emisor: operación tabla (OpCPU 42) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): lo alcanzan **16** contaminados de los 775 (8291 pasos propios en
total). Patrón×k propios de su BFS: **{} con k=0**. Reconciliación en esta
pasada: este subconjunto ==14 (1 bloque, 14 pasos) sale del interior del
rango [11-100] de A67 presente en la misma salida (23/818; junto a ==11/==12/
==13 presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1=4 ≤ 23** y pasos **11+12+13+14=50 ≤ 818**, sin presentar A67 como si
ya emitiera el subconjunto), y la suma de los 103 sigue siendo 1663693 con los
34 ceros de A66 idénticos. Cita acotada como en A59–A90: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) para cada bloque emitido. Lectura
acotada a esta traza/modelo: identidad de medición, sin afirmar por qué tiene
14 pasos ese bloque ni viabilidad al «arreglarlo» (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89 y la lista A90 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Bloques con exactamente 15 pasos propios (A92, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==15` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 15 pasos propios en esta traza: la salida literal es
`A92_RESUMEN quincePasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A92_QUINCE` que emitir (no se fuerza ningún bloque). El subconjunto
==15 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a ==11/==12/==13/==14 presentes en
la misma salida, en orden ascendente: conteos **1+1+1+1+0=4 ≤ 23** y pasos
**11+12+13+14+0=50 ≤ 818**, sin presentar A67 como si ya emitiera el
subconjunto), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de
A66 idénticos. Cita acotada como en A59–A91: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del alcanzador
de A79 (la identidad de un contaminador alcanzador no es recomputable
externamente desde las líneas A45 no emitidas; verificación por inspección
más reproducción numérica) — aquí ni siquiera hay bloque que la requiera.
Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar por qué
ningún bloque tiene 15 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90 y la lista A91 idénticos
en ambas corridas sanas), los snapshots de A26/A27 y el predicado quedan
intactos en la misma corrida sana.

**Bloques con exactamente 16 pasos propios (A93, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==16` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **1**:
**`thumb:0x2D3E`**, del grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): lo alcanzan **95** contaminados de los 775 (552 pasos propios en
total). Patrón×k propios de su BFS: **{} con k=0**. Reconciliación en esta
pasada: este subconjunto ==16 (1 bloque, 16 pasos) sale del interior del
rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15 presentes en la misma salida, en orden ascendente:
conteos **1+1+1+1+0+1=5 ≤ 23** y pasos **11+12+13+14+0+16=66 ≤ 818**, sin
presentar A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue
siendo 1663693 con los 34 ceros de A66 idénticos. Cita acotada como en
A59–A92: lo fuerte es la agregación sobre las líneas/cierres emitidos de esta
corrida; los flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un contaminador
alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) para cada bloque
emitido. Lectura acotada a esta traza/modelo: identidad de medición, sin
afirmar por qué tiene 16 pasos ese bloque ni viabilidad al «arreglarlo»
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91 y la
ausencia A92 idénticos en ambas corridas sanas), los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 17 pasos propios (A94, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==17` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 17 pasos propios en esta traza: la salida literal es
`A94_RESUMEN diecisietePasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A94_DIECISIETE` que emitir (no se fuerza
ningún bloque). El subconjunto ==17 (0 bloques, 0 pasos) sale del interior del
rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16 presentes en la misma salida, en orden
ascendente: conteos **1+1+1+1+0+1+0=5 ≤ 23** y pasos
**11+12+13+14+0+16+0=66 ≤ 818**, sin presentar A67 como si ya emitiera el
subconjunto), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de
A66 idénticos. Cita acotada como en A59–A93: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del alcanzador
de A79 (la identidad de un contaminador alcanzador no es recomputable
externamente desde las líneas A45 no emitidas; verificación por inspección
más reproducción numérica) — aquí ni siquiera hay bloque que la requiera.
Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar por qué
ningún bloque tiene 17 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92 y la lista A93 idénticos en ambas corridas sanas), los snapshots
de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 18 pasos propios (A95, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==18` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **2**:
`thumb:0x636B2`, del grupo
`emisor: operación extender (OpCPU 50) fuera del subconjunto en BLOQUE`
(cadena completa literal), y `thumb:0x66968`, del grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): a `0x636B2` lo alcanzan **0** contaminados (0 pasos propios); a
`0x66968`, **1** contaminado (5 pasos). Patrón×k propios de su BFS: **{}
con k=0** en ambos. Reconciliación en esta pasada: este subconjunto ==18
(2 bloques, 36 pasos) sale del interior del rango [11-100] de A67 presente en
la misma salida (23/818; junto a ==11/==12/==13/==14/==15/==16/==17 presentes
en la misma salida, en orden ascendente: conteos **1+1+1+1+0+1+0+2=7 ≤ 23** y
pasos **11+12+13+14+0+16+0+36=102 ≤ 818**, sin presentar A67 como si ya
emitiera el subconjunto), y la suma de los 103 sigue siendo 1663693 con los
34 ceros de A66 idénticos. Cita acotada como en A59–A94: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) para cada bloque emitido. Lectura
acotada a esta traza/modelo: identidad de medición, sin afirmar por qué tienen
18 pasos esos bloques ni viabilidad al «arreglarlos» (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93 y la ausencia A94 idénticos en ambas corridas
sanas), los snapshots de A26/A27 y el predicado quedan intactos en la misma
corrida sana.

**Bloques con exactamente 19 pasos propios (A96, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==19` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **1**:
**`thumb:0x6413A`**, del grupo
`emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): lo alcanzan **2** contaminados de los 775 (12 pasos propios en
total). Patrón×k propios de su BFS: **{} con k=0**. Reconciliación en esta
pasada: este subconjunto ==19 (1 bloque, 19 pasos) sale del interior del
rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18 presentes en la misma salida, en
orden ascendente: conteos **1+1+1+1+0+1+0+2+1=8 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19=121 ≤ 818**, sin presentar A67 como si ya
emitiera el subconjunto), y la suma de los 103 sigue siendo 1663693 con los
34 ceros de A66 idénticos. Cita acotada como en A59–A95: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) para cada bloque emitido. Lectura
acotada a esta traza/modelo: identidad de medición, sin afirmar por qué tiene
19 pasos ese bloque ni viabilidad al «arreglarlo» (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94 y la lista A95 idénticos en
ambas corridas sanas), los snapshots de A26/A27 y el predicado quedan
intactos en la misma corrida sana.

**Bloques con exactamente 20 pasos propios (A97, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==20` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay exactamente **1**:
**`thumb:0x676EA`**, del grupo
`emisor: operación tabla (OpCPU 43) fuera del subconjunto en BLOQUE`
(cadena completa literal). Alcance-por-cierre (rotulado así, no fan-in de
cero): lo alcanzan **43** contaminados de los 775 (588 pasos propios en
total). Patrón×k propios de su BFS: **{} con k=0**. Reconciliación en esta
pasada: este subconjunto ==20 (1 bloque, 20 pasos) sale del interior del
rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19 presentes en la misma salida,
en orden ascendente: conteos **1+1+1+1+0+1+0+2+1+1=9 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20=141 ≤ 818**, sin presentar A67 como si ya
emitiera el subconjunto), y la suma de los 103 sigue siendo 1663693 con los
34 ceros de A66 idénticos. Cita acotada como en A59–A96: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) para cada bloque emitido. Lectura
acotada a esta traza/modelo: identidad de medición, sin afirmar por qué tiene
20 pasos ese bloque ni viabilidad al «arreglarlo» (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95 y la lista A96
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida sana.

**Bloques con exactamente 21 pasos propios (A98, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==21` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 21 pasos propios en esta traza: la salida literal es
`A98_RESUMEN veintiunoPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A98_VEINTIUNO`
que emitir (no se fuerza ningún bloque). El subconjunto ==21 (0 bloques,
0 pasos) sale del interior del rango [11-100] de A67 presente en la misma
salida (23/818; junto a ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0=9 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0=141 ≤ 818**, sin presentar A67 como si ya
emitiera el subconjunto), y la suma de los 103 sigue siendo 1663693 con los
34 ceros de A66 idénticos. Cita acotada como en A59–A97: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin
afirmar por qué ningún bloque tiene 21 pasos ni viabilidad al «arreglar»
bloque alguno (decisión D5 fuera de alcance). La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96 y
la lista A97 idénticos en ambas corridas sanas), los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 22 pasos propios (A99, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==22` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 22 pasos propios en esta traza: la salida literal es
`A99_RESUMEN veintidosPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A99_VEINTIDOS` que emitir (no se fuerza ningún bloque). El
subconjunto ==22 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21 presentes en la misma
salida, en orden ascendente: conteos **1+1+1+1+0+1+0+2+1+1+0+0=9 ≤ 23** y
pasos **11+12+13+14+0+16+0+36+19+20+0+0=141 ≤ 818**, sin presentar A67 como
si ya emitiera el subconjunto), y la suma de los 103 sigue siendo 1663693
con los 34 ceros de A66 idénticos. Cita acotada como en A59–A98: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la declaración
de límite del alcanzador de A79 (la identidad de un contaminador alcanzador
no es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 22 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia de
A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97 y la ausencia A98 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 23 pasos propios (A100, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==23` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 23 pasos propios en esta traza: la salida literal es
`A100_RESUMEN veintitresPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A100_VEINTITRES` que emitir (no se fuerza ningún bloque). El
subconjunto ==23 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22 presentes en la
misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0=9 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0=141 ≤ 818**, sin presentar A67 como si
ya emitiera el subconjunto), y la suma de los 103 sigue siendo 1663693 con
los 34 ceros de A66 idénticos. Cita acotada como en A59–A99: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 23 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia de
A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98 y la ausencia A99 idénticos en ambas corridas
sanas), los snapshots de A26/A27 y el predicado quedan intactos en la misma
corrida sana.

**Bloques con exactamente 24 pasos propios (A101, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==24` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 24 pasos propios en esta traza: la salida literal es
`A101_RESUMEN veinticuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A101_VEINTICUATRO` que emitir (no se
fuerza ningún bloque). El subconjunto ==24 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a ==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0=9 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0=141 ≤ 818**, sin presentar A67 como si
ya emitiera el subconjunto), y la suma de los 103 sigue siendo 1663693 con
los 34 ceros de A66 idénticos. Cita acotada como en A59–A100: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 24 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia de
A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99 y la ausencia A100 idénticos en
ambas corridas sanas), los snapshots de A26/A27 y el predicado quedan
intactos en la misma corrida sana.

**Bloques con exactamente 25 pasos propios (A102, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==25` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 25 pasos propios en esta traza: la salida literal es
`A102_RESUMEN veinticincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A102_VEINTICINCO`
que emitir (no se fuerza ningún bloque). El subconjunto ==25 (0 bloques, 0
pasos) sale del interior del rango [11-100] de A67 presente en la misma
salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0=9 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0=141 ≤ 818**, sin presentar A67 como
si ya emitiera el subconjunto), y la suma de los 103 sigue siendo 1663693
con los 34 ceros de A66 idénticos. **Observación de histograma (lectura de
esta traza, recomputada en esta corrida desde sus 103 líneas `A59_BLOQUE`):**
conteos por pasos propios en 11..26 = 1,1,1,1,0,1,0,2,1,1,0,0,0,0,0,1 — el
histograma **salta de 20 a 26** (21, 22, 23, 24 y 25 en cero; el único bloque
con 26 es `thumb:0x12F54`, grupo `emisor: operación blx-reg (OpCPU 46) fuera
del subconjunto en BLOQUE`, según su línea A59 de esta corrida), y el resto
del rango son **14 bloques con 677 pasos en [26-100]**: 9+14=23 bloques y
141+677=818 pasos, que cierra contra el rango [11-100] de A67 de la misma
salida. Esta observación es solo lectura en prosa del histograma de la
traza: el predicado ==25 sale únicamente del inventario, sin constante
alguna en código. Cita acotada como en A59–A101: lo fuerte es la agregación
sobre las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin
afirmar por qué ningún bloque tiene 25 pasos ni viabilidad al «arreglar»
bloque alguno (decisión D5 fuera de alcance). La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100 y la ausencia
A101 idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 26 pasos propios (A103, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==26` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **1 bloque** con 26
pasos propios en esta traza: la salida literal es
`A103_VEINTISEIS clave=thumb:0x12F54 grupo=emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE alcancePorCierre=1
sumaPasosAlcance=3 patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene26PasosNo0_patronKDeSuBFSPropio` y
`A103_RESUMEN veintiseisPasos=1 sumaPasosBloques=26 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`. El
subconjunto ==26 (1 bloque, 26 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1=10 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26=167 ≤ 818**, sin presentar A67
como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tiene 26 pasos, no 0) y patrón×k propios {} con k=0;
se mantiene la declaración de límite del alcanzador de A79 (la identidad de
un contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica)
para este bloque emitido. Lectura acotada a esta traza/modelo: sin afirmar
por qué ese bloque tiene 26 pasos ni viabilidad al «arreglarlo» (decisión D5
fuera de alcance). Cita acotada como en A59–A102: lo fuerte es la agregación
sobre las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102 y la lista A103 idénticos en ambas corridas sanas),
los snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 27 pasos propios (A104, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==27` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **2 bloques** con 27
pasos propios en esta traza: la salida literal es
`A104_VEINTISIETE clave=thumb:0x1FB24 grupo=emisor: operación mul (OpCPU 21)
fuera del subconjunto en BLOQUE alcancePorCierre=63 sumaPasosAlcance=368
patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene27PasosNo0_patronKDeSuBFSPropio`,
`A104_VEINTISIETE clave=thumb:0x61714 grupo=emisor: operación tabla
(OpCPU 42) fuera del subconjunto en BLOQUE alcancePorCierre=1
sumaPasosAlcance=162 patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene27PasosNo0_patronKDeSuBFSPropio` y
`A104_RESUMEN veintisietePasos=2 sumaPasosBloques=54 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`. El subconjunto ==27 (2 bloques, 54 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2=12 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54=221 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tienen 27 pasos, no 0) y patrón×k propios {} con k=0
en ambos; se mantiene la declaración de límite del alcanzador de A79 (la
identidad de un contaminador alcanzador no es recomputable externamente
desde las líneas A45 no emitidas; verificación por inspección más
reproducción numérica) para estos bloques emitidos. Lectura acotada a esta
traza/modelo: sin afirmar por qué esos bloques tienen 27 pasos ni viabilidad
al «arreglarlos» (decisión D5 fuera de alcance). Cita acotada como en
A59–A103: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes. La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103 y la lista A104 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Bloques con exactamente 28 pasos propios (A105, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==28` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **3 bloques** con 28
pasos propios en esta traza: la salida literal es
`A105_VEINTIOCHO clave=thumb:0x60F32 grupo=emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE alcancePorCierre=20
sumaPasosAlcance=844 patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene28PasosNo0_patronKDeSuBFSPropio`,
`A105_VEINTIOCHO clave=thumb:0x62142 grupo=emisor: registro fuera del banco
en BLOQUE alcancePorCierre=2 sumaPasosAlcance=168 patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene28PasosNo0_patronKDeSuBFSPropio`,
`A105_VEINTIOCHO clave=thumb:0x623F2 grupo=emisor: registro fuera del banco
en BLOQUE alcancePorCierre=14 sumaPasosAlcance=987970 patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene28PasosNo0_patronKDeSuBFSPropio` y
`A105_RESUMEN veintiochoPasos=3 sumaPasosBloques=84 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`. El subconjunto ==28 (3 bloques,
84 pasos) sale del interior del rango [11-100] de A67 presente en la misma
salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3=15 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84=305 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tienen 28 pasos, no 0): suma los pasos de los
contaminados emisibles cuyo cierre BFS alcanza cada clave — los pasos
propios del bloque emitido no suman en su alcance (conjuntos disjuntos
emisibles/no-emisibles) y el alcance nunca se suma entre bloques ni se
presenta como disjunto sin rotular; patrón×k propios {} con k=0 en los
tres; se mantiene la declaración de límite del alcanzador de A79 (la
identidad de un contaminador alcanzador no es recomputable externamente
desde las líneas A45 no emitidas; verificación por inspección más
reproducción numérica) para estos bloques emitidos. Lectura acotada a esta
traza/modelo: sin afirmar por qué esos bloques tienen 28 pasos ni viabilidad
al «arreglarlos» (decisión D5 fuera de alcance). Cita acotada como en
A59–A104: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes. La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104 y la lista A105
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida sana.

**Bloques con exactamente 29 pasos propios (A106, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==29` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 29 pasos propios en esta traza: la salida literal es
`A106_RESUMEN veintinuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A106_VEINTINUEVE` que emitir (no se fuerza ningún bloque). El
subconjunto ==29 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0=15 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0=305 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 28..36 = 3,0,0,0,0,0,0,0,1 —
el histograma **salta de 28 a 36** (29, 30, 31, 32, 33, 34 y 35 en cero; el
siguiente valor tras 28 es 36, con 1 bloque: `thumb:0x6A10E`, grupo
`emisor: operación extender (OpCPU 50) fuera del subconjunto en BLOQUE`,
según su línea A59 de esta corrida), y el resto del rango son **8 bloques
con 513 pasos en [36-100]**: 15+8=23 bloques y 305+513=818 pasos, que cierra
contra el rango [11-100] de A67 de la misma salida. Esta observación es solo
lectura en prosa del histograma de la traza: el predicado ==29 sale
únicamente del inventario, sin constante alguna en código. Cita acotada como
en A59–A105: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas A45
no emitidas; verificación por inspección más reproducción numérica) — aquí
ni siquiera hay bloque que la requiera. Lectura acotada a esta traza/modelo:
ausencia medida, sin afirmar por qué ningún bloque tiene 29 pasos ni
viabilidad al «arreglar» bloque alguno (decisión D5 fuera de alcance). La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105 y la
ausencia A106 idénticos en ambas corridas sanas), los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 30 pasos propios (A107, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==30` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 30 pasos propios en esta traza: la salida literal es
`A107_RESUMEN treintaPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A107_TREINTA` que emitir (no se fuerza
ningún bloque). El subconjunto ==30 (0 bloques, 0 pasos) sale del interior
del rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0=15 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0=305 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 29..36 = 0,0,0,0,0,0,0,1 — el
hueco **29..35 en cero** continúa tras el 28 (el siguiente valor tras 28, y
también tras 30, es 36, con 1 bloque: `thumb:0x6A10E`, grupo `emisor:
operación extender (OpCPU 50) fuera del subconjunto en BLOQUE`, según su
línea A59 de esta corrida), y el resto del rango son **8 bloques con 513
pasos en [36-100]**: 15+8=23 bloques y 305+513=818 pasos, que cierra contra
el rango [11-100] de A67 de la misma salida. Esta observación es solo
lectura en prosa del histograma de la traza: el predicado ==30 sale
únicamente del inventario, sin constante alguna en código. Cita acotada como
en A59–A106: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas A45
no emitidas; verificación por inspección más reproducción numérica) — aquí
ni siquiera hay bloque que la requiera. Lectura acotada a esta traza/modelo:
ausencia medida, sin afirmar por qué ningún bloque tiene 30 pasos ni
viabilidad al «arreglar» bloque alguno (decisión D5 fuera de alcance). La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106 y la ausencia A107 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 31 pasos propios (A108, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==31` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 31 pasos propios en esta traza: la salida literal es
`A108_RESUMEN treintaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A108_TREINTAUN` que
emitir (no se fuerza ningún bloque). El subconjunto ==31 (0 bloques, 0 pasos)
sale del interior del rango [11-100] de A67 presente en la misma salida
(23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0=15 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0=305 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 30..36 = 0,0,0,0,0,0,1 — el
hueco **29..35 en cero** continúa tras el 28 (el siguiente valor tras 31
también es 36, con 1 bloque: `thumb:0x6A10E`, grupo `emisor: operación
extender (OpCPU 50) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida), y el resto del rango son **8 bloques con 513 pasos en
[36-100]**: 15+8=23 bloques y 305+513=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en prosa
del histograma de la traza: el predicado ==31 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en A59–A107:
lo fuerte es la agregación sobre las líneas/cierres emitidos de esta corrida;
los flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un contaminador
alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 31 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia de
A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107 y la ausencia A108 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Bloques con exactamente 32 pasos propios (A109, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==32` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 32 pasos propios en esta traza: la salida literal es
`A109_RESUMEN treintadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A109_TREINTADOS` que emitir (no se fuerza ningún bloque). El
subconjunto ==32 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0=15 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0=305 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 31..36 = 0,0,0,0,0,1 — el
hueco **29..35 en cero** continúa tras el 28 (el siguiente valor tras 32
también es 36, con 1 bloque: `thumb:0x6A10E`, grupo `emisor: operación
extender (OpCPU 50) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida), y el resto del rango son **8 bloques con 513 pasos en
[36-100]**: 15+8=23 bloques y 305+513=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en prosa
del histograma de la traza: el predicado ==32 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en A59–A108:
lo fuerte es la agregación sobre las líneas/cierres emitidos de esta corrida;
los flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un contaminador
alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 32 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia de
A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108 y la ausencia A109
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida sana.

**Bloques con exactamente 33 pasos propios (A110, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==33` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 33 pasos propios en esta traza: la salida literal es
`A110_RESUMEN treintatresPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A110_TREINTATRES` que emitir (no se fuerza
ningún bloque). El subconjunto ==33 (0 bloques, 0 pasos) sale del interior
del rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0=15 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0=305 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 32..36 = 0,0,0,0,1 — el hueco
**29..35 en cero** continúa tras el 28 (el siguiente valor tras 33 también es
36, con 1 bloque: `thumb:0x6A10E`, grupo `emisor: operación extender (OpCPU
50) fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida), y
el resto del rango son **8 bloques con 513 pasos en [36-100]**: 15+8=23
bloques y 305+513=818 pasos, que cierra contra el rango [11-100] de A67 de la
misma salida. Esta observación es solo lectura en prosa del histograma de la
traza: el predicado ==33 sale únicamente del inventario, sin constante alguna
en código. Cita acotada como en A59–A109: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; verificación por
inspección más reproducción numérica) — aquí ni siquiera hay bloque que la
requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 33 pasos ni viabilidad al «arreglar» bloque
alguno (decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109 y la
ausencia A110 idénticos en ambas corridas sanas), los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 34 pasos propios (A111, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==34` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 34 pasos propios en esta traza: la salida literal es
`A111_RESUMEN treintacuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 treintatresPasosA110=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A111_TREINTACUATRO`
que emitir (no se fuerza ningún bloque). El subconjunto ==34 (0 bloques, 0
pasos) sale del interior del rango [11-100] de A67 presente en la misma
salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0=15 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0=305 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 33..36 = 0,0,0,1 — el hueco
**29..35 en cero** continúa tras el 28 (el siguiente valor tras 34 también es
36, con 1 bloque: `thumb:0x6A10E`, grupo `emisor: operación extender (OpCPU
50) fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida), y
el resto del rango son **8 bloques con 513 pasos en [36-100]**: 15+8=23
bloques y 305+513=818 pasos, que cierra contra el rango [11-100] de A67 de la
misma salida. Esta observación es solo lectura en prosa del histograma de la
traza: el predicado ==34 sale únicamente del inventario, sin constante alguna
en código. Cita acotada como en A59–A110: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; verificación por
inspección más reproducción numérica) — aquí ni siquiera hay bloque que la
requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 34 pasos ni viabilidad al «arreglar» bloque
alguno (decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110 y la ausencia A111 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 35 pasos propios (A112, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==35` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 35 pasos propios en esta traza: la salida literal es
`A112_RESUMEN treintacincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 treintatresPasosA110=0 treintacuatroPasosA111=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A112_TREINTACINCO` que emitir (no se fuerza ningún bloque). El
subconjunto ==35 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0=15 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0=305 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 34..36 = 0,0,1 — el hueco
**29..35 en cero** continúa tras el 28 (el siguiente valor tras 35 también es
36, con 1 bloque: `thumb:0x6A10E`, grupo `emisor: operación extender (OpCPU
50) fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida), y
el resto del rango son **8 bloques con 513 pasos en [36-100]**: 15+8=23
bloques y 305+513=818 pasos, que cierra contra el rango [11-100] de A67 de la
misma salida. Esta observación es solo lectura en prosa del histograma de la
traza: el predicado ==35 sale únicamente del inventario, sin constante alguna
en código. Cita acotada como en A59–A111: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; verificación por
inspección más reproducción numérica) — aquí ni siquiera hay bloque que la
requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 35 pasos ni viabilidad al «arreglar» bloque
alguno (decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111 y la ausencia A112 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Bloques con exactamente 36 pasos propios (A113, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==36` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **1 bloque** con 36
pasos propios en esta traza: la salida literal es
`A113_TREINTASEIS clave=thumb:0x6A10E grupo=emisor: operación extender
(OpCPU 50) fuera del subconjunto en BLOQUE alcancePorCierre=35
sumaPasosAlcance=793 patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene36PasosNo0_patronKDeSuBFSPropio` y
`A113_RESUMEN treintaseisPasos=1 sumaPasosBloques=36 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 treintatresPasosA110=0 treintacuatroPasosA111=0
treintacincoPasosA112=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`. El subconjunto ==36 (1 bloque, 36 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tiene 36 pasos, no 0) y patrón×k propios {} con k=0;
se mantiene la declaración de límite del alcanzador de A79 (la identidad de
un contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica)
para este bloque emitido. Lectura acotada a esta traza/modelo: sin afirmar
por qué ese bloque tiene 36 pasos ni viabilidad al «arreglarlo» (decisión D5
fuera de alcance). Cita acotada como en A59–A112: lo fuerte es la agregación
sobre las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes. La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112 y la lista A113 idénticos
en ambas corridas sanas), los snapshots de A26/A27 y el predicado quedan
intactos en la misma corrida sana.

**Bloques con exactamente 37 pasos propios (A114, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==37` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 37 pasos propios en esta traza: la salida literal es
`A114_RESUMEN treintasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 treintatresPasosA110=0 treintacuatroPasosA111=0
treintacincoPasosA112=0 treintaseisPasosA113=1 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A114_TREINTASIETE`
que emitir (no se fuerza ningún bloque). El subconjunto ==37 (0 bloques, 0
pasos) sale del interior del rango [11-100] de A67 presente en la misma
salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 36..54 = 1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1
— el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 37 es 54,
con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento por registro en
BLOQUE (fuera del subconjunto)`, según su línea A59 de esta corrida), y el
resto del rango son **7 bloques con 477 pasos en [54-100]**: 16+7=23 bloques
y 341+477=818 pasos, que cierra contra el rango [11-100] de A67 de la misma
salida. Esta observación es solo lectura en prosa del histograma de la
traza: el predicado ==37 sale únicamente del inventario, sin constante alguna
en código. Cita acotada como en A59–A113: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; verificación por
inspección más reproducción numérica) — aquí ni siquiera hay bloque que la
requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 37 pasos ni viabilidad al «arreglar» bloque
alguno (decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113 y la
ausencia A114 idénticos en ambas corridas sanas), los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 38 pasos propios (A115, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==38` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 38 pasos propios en esta traza: la salida literal es
`A115_RESUMEN treintaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 treintatresPasosA110=0 treintacuatroPasosA111=0
treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A115_TREINTAOCHO` que emitir (no se fuerza ningún bloque). El
subconjunto ==38 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 37..54 = diecisiete ceros
seguidos de un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente
valor tras 38 también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor:
desplazamiento por registro en BLOQUE (fuera del subconjunto)`, según su
línea A59 de esta corrida), y el resto del rango son **7 bloques con 477
pasos en [54-100]**: 16+7=23 bloques y 341+477=818 pasos, que cierra contra
el rango [11-100] de A67 de la misma salida. Esta observación es solo lectura
en prosa del histograma de la traza: el predicado ==38 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en A59–A114:
lo fuerte es la agregación sobre las líneas/cierres emitidos de esta corrida;
los flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un contaminador
alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 38 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia de
A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114 y la ausencia A115 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 39 pasos propios (A116, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==39` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 39 pasos propios en esta traza: la salida literal es
`A116_RESUMEN treintinuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 treintatresPasosA110=0 treintacuatroPasosA111=0
treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
treintaochoPasosA115=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A116_TREINTINUEVE` que emitir (no se fuerza
ningún bloque). El subconjunto ==39 (0 bloques, 0 pasos) sale del interior
del rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 38..54 = dieciséis ceros
seguidos de un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente
valor tras 39 también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor:
desplazamiento por registro en BLOQUE (fuera del subconjunto)`, según su
línea A59 de esta corrida), y el resto del rango son **7 bloques con 477
pasos en [54-100]**: 16+7=23 bloques y 341+477=818 pasos, que cierra contra
el rango [11-100] de A67 de la misma salida. Esta observación es solo lectura
en prosa del histograma de la traza: el predicado ==39 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en A59–A115:
lo fuerte es la agregación sobre las líneas/cierres emitidos de esta corrida;
los flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un contaminador
alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 39 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia de
A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115 y la ausencia A116 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Bloques con exactamente 40 pasos propios (A117, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==40` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 40 pasos propios en esta traza: la salida literal es
`A117_RESUMEN cuarentaPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 treintatresPasosA110=0 treintacuatroPasosA111=0
treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
treintaochoPasosA115=0 treintinuevePasosA116=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A117_CUARENTA` que
emitir (no se fuerza ningún bloque). El subconjunto ==40 (0 bloques, 0 pasos)
sale del interior del rango [11-100] de A67 presente en la misma salida
(23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 39..54 = quince ceros seguidos
de un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 40
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==40 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A116: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 40 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116 y la ausencia A117
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida sana.

**Bloques con exactamente 41 pasos propios (A118, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==41` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 41 pasos propios en esta traza: la salida literal es
`A118_RESUMEN cuarentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 treintatresPasosA110=0 treintacuatroPasosA111=0
treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A118_CUARENTAUN` que emitir (no se fuerza ningún bloque). El
subconjunto ==41 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 40..54 = catorce ceros seguidos
de un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 41
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==41 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A117: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 41 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117 y la
ausencia A118 idénticos en ambas corridas sanas), los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 42 pasos propios (A119, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==42` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 42 pasos propios en esta traza: la salida literal es
`A119_RESUMEN cuarentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 treintatresPasosA110=0 treintacuatroPasosA111=0
treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0
cuarentaunPasosA118=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A119_CUARENTADOS` que emitir (no se fuerza
ningún bloque). El subconjunto ==42 (0 bloques, 0 pasos) sale del interior
del rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 41..54 = trece ceros seguidos
de un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 42
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==42 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A118: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 42 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118 y la ausencia A119 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 43 pasos propios (A120, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==43` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 43 pasos propios en esta traza: la salida literal es
`A120_RESUMEN cuarentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
docePasosA89=1 trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0
dieciseisPasosA93=1 diecisietePasosA94=0 dieciochoPasosA95=2
diecinuevePasosA96=1 veintePasosA97=1 veintiunoPasosA98=0 veintidosPasosA99=0
veintitresPasosA100=0 veinticuatroPasosA101=0 veinticincoPasosA102=0
veintiseisPasosA103=1 veintisietePasosA104=2 veintiochoPasosA105=3
veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 treintatresPasosA110=0 treintacuatroPasosA111=0
treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0
cuarentaunPasosA118=0 cuarentadosPasosA119=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A120_CUARENTAUN` que
emitir (no se fuerza ningún bloque). El subconjunto ==43 (0 bloques, 0 pasos)
sale del interior del rango [11-100] de A67 presente en la misma salida
(23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 42..54 = doce ceros seguidos de
un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 43
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==43 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A119: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 43 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119 y la ausencia A120 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Bloques con exactamente 44 pasos propios (A121, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==44` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 44 pasos propios en esta traza: la salida literal es
`A121_RESUMEN cuarentaunoPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A121_CUARENTAUNO` que emitir (no se fuerza ningún bloque). El
subconjunto ==44 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 43..54 = once ceros seguidos de
un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 44
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==44 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A120: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 44 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120 y la ausencia A121
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida sana.

**Bloques con exactamente 45 pasos propios (A122, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==45` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 45 pasos propios en esta traza: la salida literal es
`A122_RESUMEN cuarentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cuarentaunoPasosA121=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A122_CUARENTADOS` que emitir (no se fuerza
ningún bloque). El subconjunto ==45 (0 bloques, 0 pasos) sale del interior
del rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 44..54 = diez ceros seguidos de
un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 45
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==45 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A121: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 45 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121 y la
ausencia A122 idénticos en ambas corridas sanas), los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 46 pasos propios (A123, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==46` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 46 pasos propios en esta traza: la salida literal es
`A123_RESUMEN cuarentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cuarentaunoPasosA121=0 cuarentadosPasosA122=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A123_CUARENTAUN` que
emitir (no se fuerza ningún bloque). El subconjunto ==46 (0 bloques, 0 pasos)
sale del interior del rango [11-100] de A67 presente en la misma salida
(23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 45..54 = nueve ceros seguidos de
un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 46
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==46 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A122: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 46 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122 y la ausencia A123 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 47 pasos propios (A124, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==47` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 47 pasos propios en esta traza: la salida literal es
`A124_RESUMEN cuarentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A124_CUARENTAUN` que emitir (no se fuerza ningún bloque). El
subconjunto ==47 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 46..54 = ocho ceros seguidos de
un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 47
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==47 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A123: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 47 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123 y la ausencia A124 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Bloques con exactamente 48 pasos propios (A125, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==48` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 48 pasos propios en esta traza: la salida literal es
`A125_RESUMEN cuarentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cuarentaunPasosA124=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A125_CUARENTAUN` que emitir (no se fuerza
ningún bloque). El subconjunto ==48 (0 bloques, 0 pasos) sale del interior
del rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 47..54 = siete ceros seguidos de
un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 48
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==48 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A124: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 48 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124 y la ausencia A125
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida sana.

**Bloques con exactamente 49 pasos propios (A126, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==49` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 49 pasos propios en esta traza: la salida literal es
`A126_RESUMEN cuarentainuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cuarentaunPasosA124=0 cuarentaunPasosA125=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A126_CUARENTAINUEVE`
que emitir (no se fuerza ningún bloque). El subconjunto ==49 (0 bloques, 0
pasos) sale del interior del rango [11-100] de A67 presente en la misma
salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 48..54 = seis ceros seguidos de
un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 49
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==49 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A125: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 49 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125 y la
ausencia A126 idénticos en ambas corridas sanas), los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 50 pasos propios (A127, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==50` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 50 pasos propios en esta traza: la salida literal es
`A127_RESUMEN cincuentaPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A127_CINCUENTA` que emitir (no se fuerza ningún bloque). El
subconjunto ==50 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 49..54 = cinco ceros seguidos de
un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 50
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==50 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A126: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 50 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126 y la ausencia A127 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 51 pasos propios (A128, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==51` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 51 pasos propios en esta traza: la salida literal es
`A128_RESUMEN cincuentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentaPasosA127=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A128_CINCUENTAUN` que emitir (no se fuerza
ningún bloque). El subconjunto ==51 (0 bloques, 0 pasos) sale del interior
del rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 50..54 = cuatro ceros seguidos de
un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 51
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==51 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A127: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 51 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127 y la ausencia A128 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos en
la misma corrida sana.

**Bloques con exactamente 52 pasos propios (A129, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==52` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 52 pasos propios en esta traza: la salida literal es
`A129_RESUMEN cincuentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentaPasosA127=0 cincuentaunPasosA128=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A129_CINCUENTADOS` que
emitir (no se fuerza ningún bloque). El subconjunto ==52 (0 bloques, 0 pasos)
sale del interior del rango [11-100] de A67 presente en la misma salida
(23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 51..54 = tres ceros seguidos de
un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 52
también es 54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento
por registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida), y el resto del rango son **7 bloques con 477 pasos en [54-100]**:
16+7=23 bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==52 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A128: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque que
la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 52 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128 y la ausencia A129
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el predicado
quedan intactos en la misma corrida sana.

**Bloques con exactamente 53 pasos propios (A130, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==53` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 53 pasos propios en esta traza: la salida literal es
`A130_RESUMEN cincuentatresPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A130_CINCUENTATRES` que emitir (no se fuerza ningún bloque). El
subconjunto ==53 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=16 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=341 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 52..54 = dos ceros seguidos de
un 1 — el hueco **37..53 en cero** sigue al 36 (el siguiente valor tras 53 es
54, con 1 bloque: `thumb:0x629D8`, grupo `emisor: desplazamiento por registro
en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta corrida), y
el resto del rango son **7 bloques con 477 pasos en [54-100]**: 16+7=23
bloques y 341+477=818 pasos, que cierra contra el rango [11-100] de A67 de la
misma salida. Esta observación es solo lectura en prosa del histograma de la
traza: el predicado ==53 sale únicamente del inventario, sin constante alguna
en código. Cita acotada como en A59–A129: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; verificación por
inspección más reproducción numérica) — aquí ni siquiera hay bloque que la
requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar
por qué ningún bloque tiene 53 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129 y la
ausencia A130 idénticos en ambas corridas sanas), los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 54 pasos propios (A131, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==54` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **1 bloque** con 54
pasos propios en esta traza: la salida literal es
`A131_CINCUENTACUATRO clave=thumb:0x629D8 grupo=emisor: desplazamiento por
registro en BLOQUE (fuera del subconjunto) alcancePorCierre=41
sumaPasosAlcance=1796219 patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene54PasosNo0_patronKDeSuBFSPropio` y
`A131_RESUMEN cincuentacuatroPasos=1 sumaPasosBloques=54 oncePasosA88=1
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
cincuentatresPasosA130=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`. El subconjunto ==54 (1 bloque, 54 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1=17 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54=395 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tiene 54 pasos, no 0) y patrón×k propios {} con k=0;
se mantiene la declaración de límite del alcanzador de A79 (la identidad de
un contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica)
para este bloque emitido. **Observación de histograma (lectura de esta
traza, recomputada en esta corrida desde sus 103 líneas `A59_BLOQUE`):**
conteos por pasos propios en 53..60 = 0,1,0,0,0,0,0,1 — el hueco **37..53 en
cero** que sigue al 36 se cierra en 54 (ese único bloque es el emitido aquí:
`thumb:0x629D8`, grupo `emisor: desplazamiento por registro en BLOQUE
(fuera del subconjunto)`, según su línea A59 de esta corrida), el siguiente
valor tras 54 es 60, con 1 bloque: `thumb:0x60E9E`, grupo `emisor:
operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su
línea A59 de esta corrida, y el resto del rango tras el 54 son **6 bloques
con 423 pasos en [55-100]**: 17+6=23 bloques y 395+423=818 pasos, que cierra
contra el rango [11-100] de A67 de la misma salida. Esta observación es solo
lectura en prosa del histograma de la traza: el predicado ==54 sale
únicamente del inventario, sin constante alguna en código. Lectura acotada a
esta traza/modelo: sin afirmar por qué ese bloque tiene 54 pasos ni
viabilidad al «arreglarlo» (decisión D5 fuera de alcance). Cita acotada como
en A59–A130: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes. La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130 y la lista A131 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 55 pasos propios (A132, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==55` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 55 pasos propios en esta traza: la salida literal es
`A132_RESUMEN cincuentacincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A132_CINCUENTACINCO` que emitir (no se fuerza ningún bloque). El
subconjunto ==55 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0=17 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0=395 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 54..60 = 1,0,0,0,0,0,1 — el
hueco **55..59 en cero** sigue al 54 (el siguiente valor tras 55 es 60, con
1 bloque: `thumb:0x60E9E`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida), y el
resto del rango son **6 bloques con 423 pasos en [56-100]** (el mismo
conjunto que [60-100] por el hueco): 17+6=23 bloques y 395+423=818 pasos,
que cierra contra el rango [11-100] de A67 de la misma salida. Esta
observación es solo lectura en prosa del histograma de la traza: el
predicado ==55 sale únicamente del inventario, sin constante alguna en
código. Cita acotada como en A59–A131: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque
que la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin
afirmar por qué ningún bloque tiene 55 pasos ni viabilidad al «arreglar»
bloque alguno (decisión D5 fuera de alcance). La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131 y la ausencia A132 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 56 pasos propios (A133, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==56` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 56 pasos propios en esta traza: la salida literal es
`A133_RESUMEN cincuentaseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A133_CINCUENTASEIS` que emitir (no se
fuerza ningún bloque). El subconjunto ==56 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0=17 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0=395 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 55..60 = 0,0,0,0,0,1 — el
hueco **55..59 en cero** sigue al 54 (el siguiente valor tras 56 es 60, con
1 bloque: `thumb:0x60E9E`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida), y el
resto del rango son **6 bloques con 423 pasos en [57-100]** (el mismo
conjunto que [60-100] por el hueco): 17+6=23 bloques y 395+423=818 pasos,
que cierra contra el rango [11-100] de A67 de la misma salida. Esta
observación es solo lectura en prosa del histograma de la traza: el
predicado ==56 sale únicamente del inventario, sin constante alguna en
código. Cita acotada como en A59–A132: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque
que la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin
afirmar por qué ningún bloque tiene 56 pasos ni viabilidad al «arreglar»
bloque alguno (decisión D5 fuera de alcance). La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132 y la ausencia A133
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 57 pasos propios (A134, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==57` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 57 pasos propios en esta traza: la salida literal es
`A134_RESUMEN cincuentasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A134_CINCUENTASIETE` que emitir (no se fuerza ningún bloque). El
subconjunto ==57 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0=17 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0=395 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 56..60 = 0,0,0,0,1 — el hueco
**55..59 en cero** sigue al 54 (el siguiente valor tras 57 es 60, con 1
bloque: `thumb:0x60E9E`, grupo `emisor: operación blx-reg (OpCPU 46) fuera
del subconjunto en BLOQUE`, según su línea A59 de esta corrida), y el resto
del rango son **6 bloques con 423 pasos en [58-100]** (el mismo conjunto
que [60-100] por el hueco): 17+6=23 bloques y 395+423=818 pasos, que cierra
contra el rango [11-100] de A67 de la misma salida. Esta observación es solo
lectura en prosa del histograma de la traza: el predicado ==57 sale
únicamente del inventario, sin constante alguna en código. Cita acotada como
en A59–A133: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 57
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133 y la
ausencia A134 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 58 pasos propios (A135, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==58` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 58 pasos propios en esta traza: la salida literal es
`A135_RESUMEN cincuentaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A135_CINCUENTAOCHO` que emitir (no se
fuerza ningún bloque). El subconjunto ==58 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0=17 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0=395 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 57..60 = 0,0,0,1 — el hueco
**55..59 en cero** sigue al 54 (el siguiente valor tras 58 es 60, con 1
bloque: `thumb:0x60E9E`, grupo `emisor: operación blx-reg (OpCPU 46) fuera
del subconjunto en BLOQUE`, según su línea A59 de esta corrida), y el resto
del rango son **6 bloques con 423 pasos en [59-100]** (el mismo conjunto
que [60-100] por el hueco): 17+6=23 bloques y 395+423=818 pasos, que cierra
contra el rango [11-100] de A67 de la misma salida. Esta observación es solo
lectura en prosa del histograma de la traza: el predicado ==58 sale
únicamente del inventario, sin constante alguna en código. Cita acotada como
en A59–A134: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 58
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134 y la ausencia A135 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 59 pasos propios (A136, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==59` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 59 pasos propios en esta traza: la salida literal es
`A136_RESUMEN cincuentanuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A136_CINCUENTANUEVE` que emitir (no se fuerza ningún bloque). El
subconjunto ==59 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0=17 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0=395 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 58..60 = 0,0,1 — el hueco
**55..59 en cero** que sigue al 54 queda cerrado por medición consecutiva
en 59 (el siguiente valor tras 59 es 60, con 1 bloque: `thumb:0x60E9E`,
grupo `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en
BLOQUE`, según su línea A59 de esta corrida; tras el 60, el siguiente valor
es 63, con 1 bloque: `thumb:0x69ECA`, grupo blx-reg según su línea A59), y
el resto del rango son **6 bloques con 423 pasos en [60-100]**: 17+6=23
bloques y 395+423=818 pasos, que cierra contra el rango [11-100] de A67 de
la misma salida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==59 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A135: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 59 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135 y la ausencia A136 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 60 pasos propios (A137, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==60` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **1 bloque** con 60
pasos propios en esta traza: la salida literal es
`A137_SESENTA clave=thumb:0x60E9E grupo=emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE alcancePorCierre=35 sumaPasosAlcance=1605
patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene60PasosNo0_patronKDeSuBFSPropio` y
`A137_RESUMEN sesentaPasos=1 sumaPasosBloques=60 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`. El subconjunto ==60 (1 bloque, 60 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1=18 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60=455 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tiene 60 pasos, no 0) y patrón×k propios {} con k=0;
se mantiene la declaración de límite del alcanzador de A79 (la identidad de
un contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica)
para este bloque emitido. **Observación de histograma (lectura de esta
traza, recomputada en esta corrida desde sus 103 líneas `A59_BLOQUE`):**
conteos por pasos propios en 59..63 = 0,1,0,0,1 — el hueco **55..59 en
cero** que sigue al 54 queda cerrado por medición consecutiva en 59, y el
60 es ese único bloque emitido aquí: `thumb:0x60E9E`, grupo `emisor:
operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su
línea A59 de esta corrida; el siguiente valor tras 60 es 63, con 1 bloque:
`thumb:0x69ECA`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida, y el resto del
rango tras el 60 son **5 bloques con 363 pasos en [61-100]**: 18+5=23
bloques y 455+363=818 pasos, que cierra contra el rango [11-100] de A67 de
la misma salida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==60 sale únicamente del inventario, sin
constante alguna en código. Lectura acotada a esta traza/modelo: sin
afirmar por qué ese bloque tiene 60 pasos ni viabilidad al «arreglarlo»
(decisión D5 fuera de alcance). Cita acotada como en A59–A136: lo fuerte es
la agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes. La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136 y la lista A137
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 61 pasos propios (A138, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==61` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 61 pasos propios en esta traza: la salida literal es
`A138_RESUMEN sesentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A138_SESENTAUN`
que emitir (no se fuerza ningún bloque). El subconjunto ==61 (0 bloques, 0
pasos) sale del interior del rango [11-100] de A67 presente en la misma
salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0=18 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0=455 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 60..63 = 1,0,0,1 — el hueco
**61..62 en cero** sigue al 60 (el siguiente valor tras 61 es 63, con 1
bloque: `thumb:0x69ECA`, grupo `emisor: operación blx-reg (OpCPU 46) fuera
del subconjunto en BLOQUE`, según su línea A59 de esta corrida; tras el 63,
el siguiente valor es 65, con 1 bloque: `thumb:0x6A1C6`, grupo `emisor:
operación extender (OpCPU 50) fuera del subconjunto en BLOQUE`, según su
línea A59 de esta corrida), y el resto del rango son **5 bloques con 363
pasos en [62-100]** (el mismo conjunto que [63-100] por el hueco): 18+5=23
bloques y 455+363=818 pasos, que cierra contra el rango [11-100] de A67 de
la misma salida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==61 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A137: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 61 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137 y la
ausencia A138 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 62 pasos propios (A139, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==62` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 62 pasos propios en esta traza: la salida literal es
`A139_RESUMEN sesentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A139_SESENTADOS` que emitir (no se fuerza ningún bloque). El
subconjunto ==62 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0=18 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0=455 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 61..63 = 0,0,1 — el hueco
**61..62 en cero** que sigue al 60 queda cerrado por medición consecutiva
en 62 (el siguiente valor tras 62 es 63, con 1 bloque: `thumb:0x69ECA`,
grupo `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en
BLOQUE`, según su línea A59 de esta corrida; tras el 63, el siguiente
valor es 65, con 1 bloque: `thumb:0x6A1C6`, grupo `emisor: operación
extender (OpCPU 50) fuera del subconjunto en BLOQUE`, según su línea A59
de esta corrida), y el resto del rango son **5 bloques con 363 pasos en
[63-100]**: 18+5=23 bloques y 455+363=818 pasos, que cierra contra el
rango [11-100] de A67 de la misma salida. Esta observación es solo lectura
en prosa del histograma de la traza: el predicado ==62 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A138: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 62
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138 y la ausencia A139 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 63 pasos propios (A140, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==63` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **1 bloque** con 63
pasos propios en esta traza: la salida literal es
`A140_SESENTATRES clave=thumb:0x69ECA grupo=emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE alcancePorCierre=54
sumaPasosAlcance=1662 patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene63PasosNo0_patronKDeSuBFSPropio` y
`A140_RESUMEN sesentatresPasos=1 sumaPasosBloques=63 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`. El subconjunto ==63 (1 bloque, 63 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1=19 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63=518 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tiene 63 pasos, no 0) y patrón×k propios {} con k=0;
se mantiene la declaración de límite del alcanzador de A79 (la identidad de
un contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica)
para este bloque emitido. **Observación de histograma (lectura de esta
traza, recomputada en esta corrida desde sus 103 líneas `A59_BLOQUE`):**
conteos por pasos propios en 62..65 = 0,1,0,1 — el hueco **61..62 en cero**
que sigue al 60 queda cerrado por medición consecutiva en 62, y el 63 es
ese único bloque emitido aquí: `thumb:0x69ECA`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida; el siguiente valor tras 63 es 65, con 1 bloque:
`thumb:0x6A1C6`, grupo `emisor: operación extender (OpCPU 50) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida, y el resto del
rango tras el 63 son **4 bloques con 300 pasos en [64-100]**: 19+4=23
bloques y 518+300=818 pasos, que cierra contra el rango [11-100] de A67 de
la misma salida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==63 sale únicamente del inventario, sin
constante alguna en código. Lectura acotada a esta traza/modelo: sin
afirmar por qué ese bloque tiene 63 pasos ni viabilidad al «arreglarlo»
(decisión D5 fuera de alcance). Cita acotada como en A59–A139: lo fuerte es
la agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes. La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139 y la lista A140 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 64 pasos propios (A141, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==64` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 64 pasos propios en esta traza: la salida literal es
`A141_RESUMEN sesentacuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A141_SESENTACUATRO` que emitir (no se fuerza ningún bloque). El subconjunto
==64 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0=19 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0=518 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 63..65 = 1,0,1 — el hueco
**64 en cero** sigue al 63 (el siguiente valor tras 64 es 65, con 1 bloque:
`thumb:0x6A1C6`, grupo `emisor: operación extender (OpCPU 50) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida; tras el 65, el
siguiente valor es 70, con 1 bloque: `thumb:0x616D0`, grupo `emisor:
desplazamiento por registro en BLOQUE (fuera del subconjunto)`, según su
línea A59 de esta corrida), y el resto del rango son **4 bloques con 300
pasos en [65-100]**: 19+4=23 bloques y 518+300=818 pasos, que cierra contra
el rango [11-100] de A67 de la misma salida. Esta observación es solo
lectura en prosa del histograma de la traza: el predicado ==64 sale
únicamente del inventario, sin constante alguna en código. Cita acotada como
en A59–A140: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 64
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140 y la ausencia A141
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 65 pasos propios (A142, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==65` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **1 bloque** con 65
pasos propios en esta traza: la salida literal es
`A142_SESENTACINCO clave=thumb:0x6A1C6 grupo=emisor: operación extender
(OpCPU 50) fuera del subconjunto en BLOQUE alcancePorCierre=35
sumaPasosAlcance=793 patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene65PasosNo0_patronKDeSuBFSPropio` y
`A142_RESUMEN sesentacincoPasos=1 sumaPasosBloques=65 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`. El
subconjunto ==65 (1 bloque, 65 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1=20 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65=583 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tiene 65 pasos, no 0) y patrón×k propios {} con k=0;
se mantiene la declaración de límite del alcanzador de A79 (la identidad de
un contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica)
para este bloque emitido. **Observación de histograma (lectura de esta
traza, recomputada en esta corrida desde sus 103 líneas `A59_BLOQUE`):**
conteos por pasos propios en 64..70 = 0,1,0,0,0,0,1 — el hueco **64 en
cero** sigue al 63, y el 65 es ese único bloque emitido aquí:
`thumb:0x6A1C6`, grupo `emisor: operación extender (OpCPU 50) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida; el siguiente
valor tras 65 es 70, con 1 bloque: `thumb:0x616D0`, grupo `emisor:
desplazamiento por registro en BLOQUE (fuera del subconjunto)`, según su
línea A59 de esta corrida, y el resto del rango tras el 65 son **3 bloques
con 235 pasos en [66-100]**: 20+3=23 bloques y 583+235=818 pasos, que cierra
contra el rango [11-100] de A67 de la misma salida. Esta observación es solo
lectura en prosa del histograma de la traza: el predicado ==65 sale
únicamente del inventario, sin constante alguna en código. Lectura acotada a
esta traza/modelo: sin afirmar por qué ese bloque tiene 65 pasos ni
viabilidad al «arreglarlo» (decisión D5 fuera de alcance). Cita acotada como
en A59–A141: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes. La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141 y la
lista A142 idénticos en ambas corridas sanas), los snapshots de A26/A27 y
el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 66 pasos propios (A143, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==66` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 66 pasos propios en esta traza: la salida literal es
`A143_RESUMEN sesentaseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A143_SESENTASEIS` que emitir (no se
fuerza ningún bloque). El subconjunto ==66 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0=20 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0=583 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 65..70 = 1,0,0,0,0,1 — el
hueco **66..69 en cero** sigue al 65 (el siguiente valor tras 66 es 70, con
1 bloque: `thumb:0x616D0`, grupo `emisor: desplazamiento por registro en
BLOQUE (fuera del subconjunto)`, según su línea A59 de esta corrida; tras
el 70, el siguiente valor es 75, con 1 bloque: `thumb:0x5FA1C`, grupo
`emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE`, según
su línea A59 de esta corrida), y el resto del rango son **3 bloques con 235
pasos en [67-100]** (el mismo conjunto que [70-100] por el hueco): 20+3=23
bloques y 583+235=818 pasos, que cierra contra el rango [11-100] de A67 de
la misma salida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==66 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A142: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 66 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142 y la ausencia A143 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 67 pasos propios (A144, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==67` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 67 pasos propios en esta traza: la salida literal es
`A144_RESUMEN sesentasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A144_SESENTASIETE` que emitir (no se fuerza ningún bloque). El subconjunto
==67 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0=20 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0=583 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 66..70 = 0,0,0,0,1 — el hueco
**66..69 en cero** sigue al 65 (el siguiente valor tras 67 es 70, con 1
bloque: `thumb:0x616D0`, grupo `emisor: desplazamiento por registro en
BLOQUE (fuera del subconjunto)`, según su línea A59 de esta corrida; tras
el 70, el siguiente valor es 75, con 1 bloque: `thumb:0x5FA1C`, grupo
`emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE`, según
su línea A59 de esta corrida), y el resto del rango son **3 bloques con 235
pasos en [68-100]** (el mismo conjunto que [70-100] por el hueco): 20+3=23
bloques y 583+235=818 pasos, que cierra contra el rango [11-100] de A67 de
la misma salida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==67 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A143: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 67 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143 y la ausencia A144 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 68 pasos propios (A145, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==68` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 68 pasos propios en esta traza: la salida literal es
`A145_RESUMEN sesentaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A145_SESENTAOCHO` que emitir (no se fuerza ningún bloque). El
subconjunto ==68 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0=20 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0=583 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 67..70 = 0,0,0,1 — el hueco
**66..69 en cero** sigue al 65 (el siguiente valor tras 68 es 70, con 1
bloque: `thumb:0x616D0`, grupo `emisor: desplazamiento por registro en
BLOQUE (fuera del subconjunto)`, según su línea A59 de esta corrida; tras
el 70, el siguiente valor es 75, con 1 bloque: `thumb:0x5FA1C`, grupo
`emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE`, según
su línea A59 de esta corrida), y el resto del rango son **3 bloques con 235
pasos en [69-100]** (el mismo conjunto que [70-100] por el hueco): 20+3=23
bloques y 583+235=818 pasos, que cierra contra el rango [11-100] de A67 de
la misma salida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==68 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A144: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 68 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144 y la ausencia A145
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 69 pasos propios (A146, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==69` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 69 pasos propios en esta traza: la salida literal es
`A146_RESUMEN sesentanuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A146_SESENTANUEVE` que emitir (no se
fuerza ningún bloque). El subconjunto ==69 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0=20 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0=583 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 68..70 = 0,0,1 — el hueco
**66..69 en cero** que sigue al 65 queda cerrado por medición consecutiva
en 69 (el siguiente valor tras 69 es 70, con 1 bloque: `thumb:0x616D0`,
grupo `emisor: desplazamiento por registro en BLOQUE (fuera del
subconjunto)`, según su línea A59 de esta corrida; tras el 70, el siguiente
valor es 75, con 1 bloque: `thumb:0x5FA1C`, grupo `emisor: operación mul
(OpCPU 21) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida), y el resto del rango son **3 bloques con 235 pasos en [70-100]**:
20+3=23 bloques y 583+235=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==69 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A145: lo fuerte es
la agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 69 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145 y la
ausencia A146 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 70 pasos propios (A147, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==70` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **1 bloque** con 70
pasos propios en esta traza: la salida literal es
`A147_SETENTA clave=thumb:0x616D0 grupo=emisor: desplazamiento por registro
en BLOQUE (fuera del subconjunto) alcancePorCierre=0 sumaPasosAlcance=0
patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene70PasosNo0_patronKDeSuBFSPropio` y
`A147_RESUMEN setentaPasos=1 sumaPasosBloques=70 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`. El subconjunto ==70 (1 bloque,
70 pasos) sale del interior del rango [11-100] de A67 presente en la misma
salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1=21 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70=653 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tiene 70 pasos, no 0; el alcance medido por el
camino genérico es 0) y patrón×k propios {} con k=0; se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica)
para este bloque emitido. **Observación de histograma (lectura de esta
traza, recomputada en esta corrida desde sus 103 líneas `A59_BLOQUE`):**
conteos por pasos propios en 69..75 = 0,1,0,0,0,0,1 — el hueco **66..69 en
cero** que sigue al 65 queda cerrado por medición consecutiva en 69, y el
70 es ese único bloque emitido aquí: `thumb:0x616D0`, grupo `emisor:
desplazamiento por registro en BLOQUE (fuera del subconjunto)`, según su
línea A59 de esta corrida; el siguiente valor tras 70 es 75, con 1 bloque:
`thumb:0x5FA1C`, grupo `emisor: operación mul (OpCPU 21) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida, y el resto del
rango tras el 70 son **2 bloques con 165 pasos en [71-100]**: 21+2=23
bloques y 653+165=818 pasos, que cierra contra el rango [11-100] de A67 de
la misma salida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==70 sale únicamente del inventario, sin
constante alguna en código. Lectura acotada a esta traza/modelo: sin
afirmar por qué ese bloque tiene 70 pasos ni viabilidad al «arreglarlo»
(decisión D5 fuera de alcance). Cita acotada como en A59–A146: lo fuerte es
la agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes. La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146 y la lista A147 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 71 pasos propios (A148, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==71` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 71 pasos propios en esta traza: la salida literal es
`A148_RESUMEN setentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A148_SETENTAUN` que emitir (no se fuerza ningún bloque). El
subconjunto ==71 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0=21 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0=653 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 70..75 = 1,0,0,0,0,1 — el
hueco **71..74 en cero** sigue al 70 (el siguiente valor tras 71 es 75, con
1 bloque: `thumb:0x5FA1C`, grupo `emisor: operación mul (OpCPU 21) fuera
del subconjunto en BLOQUE`, según su línea A59 de esta corrida; tras el
75, el siguiente valor es 90, con 1 bloque: `thumb:0x600A2`, grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`,
según su línea A59 de esta corrida), y el resto del rango son **2 bloques
con 165 pasos en [72-100]** (el mismo conjunto que [75-100] por el hueco):
21+2=23 bloques y 653+165=818 pasos, que cierra contra el rango [11-100] de
A67 de la misma salida. Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==71 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A147: lo fuerte es
la agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 71 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147 y la ausencia A148 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 72 pasos propios (A149, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==72` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 72 pasos propios en esta traza: la salida literal es
`A149_RESUMEN setentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A149_SETENTADOS` que emitir (no se
fuerza ningún bloque). El subconjunto ==72 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0=21 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0=653 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 71..75 = 0,0,0,0,1 — el hueco
**71..74 en cero** sigue al 70 (el siguiente valor tras 72 es 75, con 1
bloque: `thumb:0x5FA1C`, grupo `emisor: operación mul (OpCPU 21) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida; tras el 75, el
siguiente valor es 90, con 1 bloque: `thumb:0x600A2`, grupo `emisor:
operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su
línea A59 de esta corrida), y el resto del rango son **2 bloques con 165
pasos en [73-100]** (el mismo conjunto que [75-100] por el hueco): 21+2=23
bloques y 653+165=818 pasos, que cierra contra el rango [11-100] de A67 de
la misma salida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==72 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A148: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 72 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148 y la ausencia A149
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 73 pasos propios (A150, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==73` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 73 pasos propios en esta traza: la salida literal es
`A150_RESUMEN setentatresPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A150_SETENTATRES` que emitir (no se fuerza ningún bloque). El subconjunto
==73 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0=21 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0=653 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 72..75 = 0,0,0,1 — el hueco
**71..74 en cero** sigue al 70 (el siguiente valor tras 73 es 75, con 1
bloque: `thumb:0x5FA1C`, grupo `emisor: operación mul (OpCPU 21) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida; tras el 75, el
siguiente valor es 90, con 1 bloque: `thumb:0x600A2`, grupo `emisor:
operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su
línea A59 de esta corrida), y el resto del rango son **2 bloques con 165
pasos en [74-100]** (el mismo conjunto que [75-100] por el hueco): 21+2=23
bloques y 653+165=818 pasos, que cierra contra el rango [11-100] de A67 de
la misma salida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==73 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A149: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 73 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149 y la
ausencia A150 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 74 pasos propios (A151, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==74` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 74 pasos propios en esta traza: la salida literal es
`A151_RESUMEN setentacuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A151_SETENTACUATRO` que emitir (no se fuerza ningún bloque). El
subconjunto ==74 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0=21 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0=653 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 73..75 = 0,0,1 — el hueco
**71..74 en cero** que sigue al 70 queda cerrado por medición consecutiva
en 74 (el siguiente valor tras 74 es 75, con 1 bloque: `thumb:0x5FA1C`,
grupo `emisor: operación mul (OpCPU 21) fuera del subconjunto en BLOQUE`,
según su línea A59 de esta corrida; tras el 75, el siguiente valor es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida), y
el resto del rango son **2 bloques con 165 pasos en [75-100]**: 21+2=23
bloques y 653+165=818 pasos, que cierra contra el rango [11-100] de A67 de
la misma salida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==74 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A150: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 (la identidad de un contaminador alcanzador no
es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí ni siquiera
hay bloque que la requiera. Lectura acotada a esta traza/modelo: ausencia
medida, sin afirmar por qué ningún bloque tiene 74 pasos ni viabilidad al
«arreglar» bloque alguno (decisión D5 fuera de alcance). La equivalencia
de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150 y la ausencia A151 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 75 pasos propios (A152, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==75` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **1 bloque** con 75
pasos propios en esta traza: la salida literal es
`A152_SETENTACINCO clave=thumb:0x5FA1C grupo=emisor: operación mul (OpCPU 21)
fuera del subconjunto en BLOQUE alcancePorCierre=0 sumaPasosAlcance=0
patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene75PasosNo0_patronKDeSuBFSPropio` y
`A152_RESUMEN setentacincoPasos=1 sumaPasosBloques=75 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`. El subconjunto ==75 (1 bloque, 75 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tiene 75 pasos, no 0; el alcance medido por el
camino genérico es 0) y patrón×k propios {} con k=0; se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica)
para este bloque emitido. **Observación de histograma (lectura de esta
traza, recomputada en esta corrida desde sus 103 líneas `A59_BLOQUE`):**
conteos por pasos propios en 74..90 = 0,1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 —
el hueco **71..74 en cero** que sigue al 70 queda cerrado por medición
consecutiva en 74, y el 75 es ese único bloque emitido aquí:
`thumb:0x5FA1C`, grupo `emisor: operación mul (OpCPU 21) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida; el siguiente
valor tras 75 es 90, con 1 bloque: `thumb:0x600A2`, grupo `emisor:
operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su
línea A59 de esta corrida, y el resto del rango tras el 75 es **1 bloque
con 90 pasos en [76-100]**: 22+1=23 bloques y 728+90=818 pasos, que cierra
contra el rango [11-100] de A67 de la misma salida. Esta observación es solo
lectura en prosa del histograma de la traza: el predicado ==75 sale
únicamente del inventario, sin constante alguna en código. Lectura acotada a
esta traza/modelo: sin afirmar por qué ese bloque tiene 75 pasos ni
viabilidad al «arreglarlo» (decisión D5 fuera de alcance). Cita acotada como
en A59–A151: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes. La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151 y la lista A152 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 76 pasos propios (A153, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==76` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 76 pasos propios en esta traza: la salida literal es
`A153_RESUMEN setentaseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A153_SETENTASEIS` que emitir (no se fuerza ningún bloque). El subconjunto
==76 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 75..90 = 1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 76 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [77-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==76 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A152: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 76
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152 y la ausencia A153
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 77 pasos propios (A154, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==77` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 77 pasos propios en esta traza: la salida literal es
`A154_RESUMEN setentasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A154_SETENTASIETE` que emitir (no se fuerza ningún bloque). El
subconjunto ==77 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 76..90 = 0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 77 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [78-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==77 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A153: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 77
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153 y la
ausencia A154 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 78 pasos propios (A155, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==78` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 78 pasos propios en esta traza: la salida literal es
`A155_RESUMEN setentaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
setentasietePasosA154=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A155_SETENTAOCHO` que emitir (no se
fuerza ningún bloque). El subconjunto ==78 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 77..90 = 0,0,0,0,0,0,0,0,0,0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 78 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [79-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==78 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A154: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 78
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154 y la ausencia A155 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 79 pasos propios (A156, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==79` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 79 pasos propios en esta traza: la salida literal es
`A156_RESUMEN setentanuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
setentasietePasosA154=0 setentaochoPasosA155=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A156_SETENTANUEVE` que emitir (no se fuerza ningún bloque). El subconjunto
==79 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 78..90 = 0,0,0,0,0,0,0,0,0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 79 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [80-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==79 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A155: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 79
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155 y la ausencia A156 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 80 pasos propios (A157, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==80` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 80 pasos propios en esta traza: la salida literal es
`A157_RESUMEN ochentaPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A157_OCHENTA` que emitir (no se fuerza ningún bloque). El subconjunto
==80 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 79..90 = 0,0,0,0,0,0,0,0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 80 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [81-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==80 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A156: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 80
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156 y la ausencia A157
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 81 pasos propios (A158, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==81` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 81 pasos propios en esta traza: la salida literal es
`A158_RESUMEN ochentaunPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
ochentaPasosA157=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A158_OCHENTAUN` que emitir (no se fuerza
ningún bloque). El subconjunto ==81 (0 bloques, 0 pasos) sale del interior
del rango [11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 80..90 = 0,0,0,0,0,0,0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 81 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [82-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==81 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A157: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 81
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157 y la
ausencia A158 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 82 pasos propios (A159, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==82` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 82 pasos propios en esta traza: la salida literal es
`A159_RESUMEN ochentadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
ochentaPasosA157=0 ochentaunPasosA158=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A159_OCHENTADOS` que emitir (no se fuerza ningún bloque). El subconjunto
==82 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 81..90 = 0,0,0,0,0,0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 82 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [83-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==82 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A158: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 82
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158 y la ausencia A159 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 83 pasos propios (A160, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==83` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 83 pasos propios en esta traza: la salida literal es
`A160_RESUMEN ochentatresPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
ochentaPasosA157=0 ochentaunPasosA158=0 ochentadosPasosA159=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A160_OCHENTATRES` que emitir (no se fuerza ningún bloque). El
subconjunto ==83 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 82..90 = 0,0,0,0,0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 83 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [84-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==83 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A159: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 83
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159 y la ausencia A160 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 84 pasos propios (A161, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==84` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 84 pasos propios en esta traza: la salida literal es
`A161_RESUMEN ochentacuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
ochentaPasosA157=0 ochentaunPasosA158=0 ochentadosPasosA159=0
ochentatresPasosA160=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A161_OCHENTACUATRO` que emitir (no se
fuerza ningún bloque). El subconjunto ==84 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 83..90 = 0,0,0,0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 84 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [85-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==84 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A160: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 84
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160 y la ausencia A161
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 85 pasos propios (A162, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==85` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 85 pasos propios en esta traza: la salida literal es
`A162_RESUMEN ochentacincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
ochentaPasosA157=0 ochentaunPasosA158=0 ochentadosPasosA159=0
ochentatresPasosA160=0 ochentacuatroPasosA161=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A162_OCHENTACINCO` que emitir (no se fuerza ningún bloque). El subconjunto
==85 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 84..90 = 0,0,0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 85 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [86-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==85 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A161: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 85
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161 y la
ausencia A162 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 86 pasos propios (A163, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==86` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 86 pasos propios en esta traza: la salida literal es
`A163_RESUMEN ochentaseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
ochentaPasosA157=0 ochentaunPasosA158=0 ochentadosPasosA159=0
ochentatresPasosA160=0 ochentacuatroPasosA161=0 ochentacincoPasosA162=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A163_OCHENTASEIS` que emitir (no se fuerza ningún bloque). El
subconjunto ==86 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 85..90 = 0,0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 86 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [87-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==86 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A162: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 86
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162 y la ausencia A163 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 87 pasos propios (A164, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==87` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 87 pasos propios en esta traza: la salida literal es
`A164_RESUMEN ochentasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
ochentaPasosA157=0 ochentaunPasosA158=0 ochentadosPasosA159=0
ochentatresPasosA160=0 ochentacuatroPasosA161=0 ochentacincoPasosA162=0
ochentaseisPasosA163=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A164_OCHENTASIETE` que emitir (no se
fuerza ningún bloque). El subconjunto ==87 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 86..90 = 0,0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 87 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [88-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==87 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A163: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 87
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163 y la ausencia A164 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 88 pasos propios (A165, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==88` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 88 pasos propios en esta traza: la salida literal es
`A165_RESUMEN ochentaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1 setentaseisPasosA153=0
setentasietePasosA154=0 setentaochoPasosA155=0 setentanuevePasosA156=0
ochentaPasosA157=0 ochentaunPasosA158=0 ochentadosPasosA159=0
ochentatresPasosA160=0 ochentacuatroPasosA161=0 ochentacincoPasosA162=0
ochentaseisPasosA163=0 ochentasietePasosA164=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A165_OCHENTAOCHO` que emitir (no se fuerza ningún bloque). El subconjunto
==88 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 87..90 = 0,0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 88 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [89-100]** (el mismo conjunto que [90-100] por
el hueco): 22+1=23 bloques y 728+90=818 pasos, que cierra contra el rango
[11-100] de A67 de la misma salida. Esta observación es solo lectura en
prosa del histograma de la traza: el predicado ==88 sale únicamente del
inventario, sin constante alguna en código. Cita acotada como en
A59–A164: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos no son guardas independientes; y se
mantiene la declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 88
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164 y la ausencia A165
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 89 pasos propios (A166, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==89` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 89 pasos propios en esta traza: la salida literal es
`A166_RESUMEN ochentanuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A166_OCHENTANUEVE` que emitir (no se fuerza ningún bloque). El
subconjunto ==89 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0=22 ≤ 23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0=728 ≤ 818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 88..90 = 0,0,1 —
el hueco **76..89 en cero** sigue al 75 (el siguiente valor tras 89 es 90,
con 1 bloque: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida — el
último valor del rango [11-100] en esta traza), y el resto del rango son
**1 bloque con 90 pasos en [90-100]**: 22+1=23 bloques y 728+90=818 pasos,
que cierra contra el rango [11-100] de A67 de la misma salida. Esta
observación es solo lectura en prosa del histograma de la traza: el
predicado ==89 sale únicamente del inventario, sin constante alguna en
código. Cita acotada como en A59–A165: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque
que la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin
afirmar por qué ningún bloque tiene 89 pasos ni viabilidad al «arreglar»
bloque alguno (decisión D5 fuera de alcance). La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165 y la
ausencia A166 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 90 pasos propios (A167, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==90` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **1 bloque** con 90
pasos propios en esta traza: la salida literal es
`A167_NOVENTA clave=thumb:0x600A2 grupo=emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE alcancePorCierre=1 sumaPasosAlcance=45
patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene90PasosNo0_patronKDeSuBFSPropio` y
`A167_RESUMEN noventaPasos=1 sumaPasosBloques=90 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
ochentanuevePasosA166=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`. El subconjunto ==90 (1 bloque, 90 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90=818**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tiene 90 pasos, no 0; el alcance medido por el
camino genérico es 1, con suma de pasos del alcance 45) y patrón×k propios
{} con k=0; se mantiene la declaración de límite del alcanzador de A79 (la
identidad de un contaminador alcanzador no es recomputable externamente
desde las líneas A45 no emitidas; verificación por inspección más
reproducción numérica) para este bloque emitido. **Observación de
histograma (lectura de esta traza, recomputada en esta corrida desde sus
103 líneas `A59_BLOQUE`):** conteos por pasos propios en 89..100 =
0,1,0,0,0,0,0,0,0,0,0,0 — el hueco **76..89 en cero** que sigue al 75 queda
cerrado por medición consecutiva en 89, y el 90 es ese único bloque
emitido aquí: `thumb:0x600A2`, grupo `emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida (el
último valor del rango [11-100] en esta traza); el siguiente valor tras
90 es 108, con 1 bloque: `thumb:0x5FD62`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida (fuera ya del rango [11-100]), y el resto del rango tras el 90
son **0 bloques en [91-100]**: la cadena ==11..==90 suma 23 bloques y 818
pasos, que cierra exacta contra el rango [11-100] de A67 de la misma
salida. Esta observación es solo lectura en prosa del histograma de la
traza: el predicado ==90 sale únicamente del inventario, sin constante
alguna en código. Cita acotada como en A59–A166: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes. Lectura acotada a esta
traza/modelo: sin afirmar por qué solo este bloque tiene 90 pasos ni
viabilidad al «arreglar» bloque alguno (decisión D5 fuera de alcance). La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166 y la lista A167 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 91 pasos propios (A168, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==91` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 91 pasos propios en esta traza: la salida literal es
`A168_RESUMEN noventayunPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
ochentanuevePasosA166=0 noventaPasosA167=1 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A168_NOVENTAYUN` que emitir (no se fuerza ningún bloque). El subconjunto
==91 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos. **Observación de histograma (lectura de esta traza, recomputada
en esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos
propios en 90..108 = 1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia
**91..100 en cero** sigue al 90 único (el siguiente valor tras 91 — y tras
90 — es 108, con 1 bloque: `thumb:0x5FD62`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida, fuera ya del rango [11-100]), y el resto del rango son **0
bloques en [92-100]**: la cadena ==11..==91 sigue sumando 23 bloques y 818
pasos, que cierra exacta contra el rango [11-100] de A67 de la misma
salida (el 90, último valor del rango en esta traza, sigue siendo todo el
resto tras el 75). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==91 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A167: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 91
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167 y la ausencia A168 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 92 pasos propios (A169, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==92` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 92 pasos propios en esta traza: la salida literal es
`A169_RESUMEN noventadosPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A169_NOVENTADOS` que emitir (no se fuerza ningún bloque). El
subconjunto ==92 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos. **Observación de histograma (lectura de esta traza, recomputada
en esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos
propios en 91..108 = 0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia
**91..100 en cero** sigue al 90 único (el siguiente valor tras 92 — y tras
90 — es 108, con 1 bloque: `thumb:0x5FD62`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida, fuera ya del rango [11-100]), y el resto del rango son **0
bloques en [93-100]**: la cadena ==11..==92 sigue sumando 23 bloques y 818
pasos, que cierra exacta contra el rango [11-100] de A67 de la misma
salida (el 90, último valor del rango en esta traza, sigue siendo todo el
resto tras el 75). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==92 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A168: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 92
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168 y la ausencia A169
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 93 pasos propios (A170, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==93` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 93 pasos propios en esta traza: la salida literal es
`A170_RESUMEN noventatresPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
noventadosPasosA169=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A170_NOVENTATRES` que emitir (no se
fuerza ningún bloque). El subconjunto ==93 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos. **Observación de histograma (lectura de esta traza, recomputada
en esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos
propios en 92..108 = 0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia
**91..100 en cero** sigue al 90 único (el siguiente valor tras 93 — y tras
90 — es 108, con 1 bloque: `thumb:0x5FD62`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida, fuera ya del rango [11-100]), y el resto del rango son **0
bloques en [94-100]**: la cadena ==11..==93 sigue sumando 23 bloques y 818
pasos, que cierra exacta contra el rango [11-100] de A67 de la misma
salida (el 90, último valor del rango en esta traza, sigue siendo todo el
resto tras el 75). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==93 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A169: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 93
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169 y la
ausencia A170 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 94 pasos propios (A171, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==94` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 94 pasos propios en esta traza: la salida literal es
`A171_RESUMEN noventacuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
noventadosPasosA169=0 noventatresPasosA170=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A171_NOVENTACUATRO` que emitir (no se fuerza ningún bloque). El subconjunto
==94 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos. **Observación de histograma (lectura de esta traza, recomputada
en esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos
propios en 93..108 = 0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia
**91..100 en cero** sigue al 90 único (el siguiente valor tras 94 — y tras
90 — es 108, con 1 bloque: `thumb:0x5FD62`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida, fuera ya del rango [11-100]), y el resto del rango son **0
bloques en [95-100]**: la cadena ==11..==94 sigue sumando 23 bloques y 818
pasos, que cierra exacta contra el rango [11-100] de A67 de la misma
salida (el 90, último valor del rango en esta traza, sigue siendo todo el
resto tras el 75). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==94 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A170: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 94
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170 y la ausencia A171 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 95 pasos propios (A172, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==95` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 95 pasos propios en esta traza: la salida literal es
`A172_RESUMEN noventacincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A172_NOVENTACINCO` que emitir (no se fuerza ningún bloque). El
subconjunto ==95 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos. **Observación de histograma (lectura de esta traza, recomputada
en esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos
propios en 94..108 = 0,0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia
**91..100 en cero** sigue al 90 único (el siguiente valor tras 95 — y tras
90 — es 108, con 1 bloque: `thumb:0x5FD62`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida, fuera ya del rango [11-100]), y el resto del rango son **0
bloques en [96-100]**: la cadena ==11..==95 sigue sumando 23 bloques y 818
pasos, que cierra exacta contra el rango [11-100] de A67 de la misma
salida (el 90, último valor del rango en esta traza, sigue siendo todo el
resto tras el 75). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==95 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A171: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 95
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171 y la ausencia A172 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 96 pasos propios (A173, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==96` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 96 pasos propios en esta traza: la salida literal es
`A173_RESUMEN noventiseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
noventacincoPasosA172=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A173_NOVENTISEIS` que emitir (no se
fuerza ningún bloque). El subconjunto ==96 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos. **Observación de histograma (lectura de esta traza, recomputada
en esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos
propios en 95..108 = 0,0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia
**91..100 en cero** sigue al 90 único (el siguiente valor tras 96 — y tras
90 — es 108, con 1 bloque: `thumb:0x5FD62`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida, fuera ya del rango [11-100]), y el resto del rango son **0
bloques en [97-100]**: la cadena ==11..==96 sigue sumando 23 bloques y 818
pasos, que cierra exacta contra el rango [11-100] de A67 de la misma
salida (el 90, último valor del rango en esta traza, sigue siendo todo el
resto tras el 75). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==96 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A172: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 96
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172 y la ausencia A173
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 97 pasos propios (A174, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==97` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 97 pasos propios en esta traza: la salida literal es
`A174_RESUMEN noventasietePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
noventacincoPasosA172=0 noventiseisPasosA173=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A174_NOVENTASIETE` que emitir (no se fuerza ningún bloque). El subconjunto
==97 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos. **Observación de histograma (lectura de esta traza, recomputada
en esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos
propios en 96..108 = 0,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia
**91..100 en cero** sigue al 90 único (el siguiente valor tras 97 — y tras
90 — es 108, con 1 bloque: `thumb:0x5FD62`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida, fuera ya del rango [11-100]), y el resto del rango son **0
bloques en [98-100]**: la cadena ==11..==97 sigue sumando 23 bloques y 818
pasos, que cierra exacta contra el rango [11-100] de A67 de la misma
salida (el 90, último valor del rango en esta traza, sigue siendo todo el
resto tras el 75). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==97 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A173: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 97
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173 y la
ausencia A174 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 98 pasos propios (A175, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==98` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 98 pasos propios en esta traza: la salida literal es
`A175_RESUMEN noventaochoPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A175_NOVENTAOCHO` que emitir (no se fuerza ningún bloque). El
subconjunto ==98 (0 bloques, 0 pasos) sale del interior del rango [11-100]
de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos. **Observación de histograma (lectura de esta traza, recomputada
en esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos
propios en 97..108 = 0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia
**91..100 en cero** sigue al 90 único (el siguiente valor tras 98 — y tras
90 — es 108, con 1 bloque: `thumb:0x5FD62`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida, fuera ya del rango [11-100]), y el resto del rango son **0
bloques en [99-100]**: la cadena ==11..==98 sigue sumando 23 bloques y 818
pasos, que cierra exacta contra el rango [11-100] de A67 de la misma
salida (el 90, último valor del rango en esta traza, sigue siendo todo el
resto tras el 75). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==98 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A174: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 98
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174 y la ausencia A175 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 99 pasos propios (A176, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==99` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 99 pasos propios en esta traza: la salida literal es
`A176_RESUMEN noventanuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
noventaochoPasosA175=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A176_NOVENTANUEVE` que emitir (no se
fuerza ningún bloque). El subconjunto ==99 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos. **Observación de histograma (lectura de esta traza, recomputada
en esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos
propios en 98..108 = 0,0,0,0,0,0,0,0,0,0,1 — la ausencia
**91..100 en cero** sigue al 90 único (el siguiente valor tras 99 — y tras
90 — es 108, con 1 bloque: `thumb:0x5FD62`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida, fuera ya del rango [11-100]), y el resto del rango son **0
bloques en [100-100]**: la cadena ==11..==99 sigue sumando 23 bloques y 818
pasos, que cierra exacta contra el rango [11-100] de A67 de la misma
salida (el 90, último valor del rango en esta traza, sigue siendo todo el
resto tras el 75). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==99 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A175: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 99
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175 y la ausencia A176 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 100 pasos propios (A177, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==100` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 100 pasos propios en esta traza: la salida literal es
`A177_RESUMEN cienPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
noventaochoPasosA175=0 noventanuevePasosA176=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas `A177_CIEN` que
emitir (no se fuerza ningún bloque). El subconjunto ==100 (0 bloques,
0 pasos) sale del interior del rango [11-100] de A67 presente en la misma
salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango), y la suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos. **Observación de histograma (lectura de esta traza, recomputada
en esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos
propios en 99..108 = 0,0,0,0,0,0,0,0,0,1 — la ausencia
**91..100 en cero** sigue al 90 único (el siguiente valor tras 100 — y tras
90 — es 108, con 1 bloque: `thumb:0x5FD62`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de
esta corrida, fuera ya del rango [11-100]): la cadena ==11..==100, con sus
90 valores consecutivos medidos por predicado, sigue sumando 23 bloques y
818 pasos, que cierra exacta contra el rango [11-100] de A67 de la misma
salida (hecho aritmético de la cadena; el 90, último valor presente del
rango en esta traza, sigue siendo todo el resto tras el 75). Esta
observación es solo lectura en prosa del histograma de la traza: el
predicado ==100 sale únicamente del inventario, sin constante alguna en
código. Cita acotada como en A59–A176: lo fuerte es la agregación sobre
las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; verificación
por inspección más reproducción numérica) — aquí ni siquiera hay bloque
que la requiera. Lectura acotada a esta traza/modelo: ausencia medida, sin
afirmar por qué ningún bloque tiene 100 pasos ni viabilidad al «arreglar»
bloque alguno (decisión D5 fuera de alcance). La equivalencia de A36, los
conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176 y la ausencia A177
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 101 pasos propios (A178, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==101` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 101 pasos propios en esta traza: la salida literal es
`A178_RESUMEN cientounPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A178_CIENTOUN` que emitir (no se fuerza ningún bloque). El
subconjunto ==101 (0 bloques, 0 pasos) sale del interior del rango
[11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==101 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 100..108 =
0,0,0,0,0,0,0,0,1 — la ausencia **101..107 en cero** sigue al 90 único
(que sigue siendo el último valor presente del rango [11-100]); el
siguiente valor presente tras 101 — y tras 90 — es 108, con 1 bloque:
`thumb:0x5FD62`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida, fuera ya del
rango [11-100]: la cadena ==11..==101, con sus 91 valores consecutivos
medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
exacta contra el rango [11-100] de A67 de la misma salida (hecho
aritmético de la cadena; el 90 sigue siendo todo el resto tras el 75 y
==101 no aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==101 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A177: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 101
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177 y la
ausencia A178 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 102 pasos propios (A179, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==102` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 102 pasos propios en esta traza: la salida literal es
`A179_RESUMEN cientodosPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
cientounPasosA178=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A179_CIENTODOS` que emitir (no se
fuerza ningún bloque). El subconjunto ==102 (0 bloques, 0 pasos) sale del
interior del rango [11-100] de A67 presente en la misma salida (23/818;
junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==102 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 101..108 =
0,0,0,0,0,0,0,1 — la ausencia **101..107 en cero** sigue al 90 único
(que sigue siendo el último valor presente del rango [11-100]); el
siguiente valor presente tras 102 — y tras 90 — es 108, con 1 bloque:
`thumb:0x5FD62`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida, fuera ya del
rango [11-100]: la cadena ==11..==102, con sus 92 valores consecutivos
medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
exacta contra el rango [11-100] de A67 de la misma salida (hecho
aritmético de la cadena; el 90 sigue siendo todo el resto tras el 75 y
==102 no aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==102 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A178: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 102
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178 y la ausencia A179 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 103 pasos propios (A180, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==103` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 103 pasos propios en esta traza: la salida literal es
`A180_RESUMEN cientotresPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
cientounPasosA178=0 cientodosPasosA179=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A180_CIENTOTRES` que emitir (no se fuerza ningún bloque). El subconjunto
==103 (0 bloques, 0 pasos) sale del interior del rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==103 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 102..108 =
0,0,0,0,0,0,1 — la ausencia **101..107 en cero** sigue al 90 único
(que sigue siendo el último valor presente del rango [11-100]); el
siguiente valor presente tras 103 — y tras 90 — es 108, con 1 bloque:
`thumb:0x5FD62`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida, fuera ya del
rango [11-100]: la cadena ==11..==103, con sus 93 valores consecutivos
medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
exacta contra el rango [11-100] de A67 de la misma salida (hecho
aritmético de la cadena; el 90 sigue siendo todo el resto tras el 75 y
==103 no aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==103 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A179: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 103
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179 y la ausencia A180 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 104 pasos propios (A181, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==104` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 104 pasos propios en esta traza: la salida literal es
`A181_RESUMEN cientocuatroPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A181_CIENTOCUATRO` que emitir (no se fuerza ningún bloque). El
subconjunto ==104 (0 bloques, 0 pasos) se reconcilia contra el rango
[11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==104 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 103..108 =
0,0,0,0,0,1 — la ausencia **101..107 en cero** sigue al 90 único
(que sigue siendo el último valor presente del rango [11-100]); el
siguiente valor presente tras 104 — y tras 90 — es 108, con 1 bloque:
`thumb:0x5FD62`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida, fuera ya del
rango [11-100]: la cadena ==11..==104, con sus 94 valores consecutivos
medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
exacta contra el rango [11-100] de A67 de la misma salida (hecho
aritmético de la cadena; el 90 sigue siendo todo el resto tras el 75 y
==104 no aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==104 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A180: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 104
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180 y la ausencia A181
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 105 pasos propios (A182, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==105` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 105 pasos propios en esta traza: la salida literal es
`A182_RESUMEN cientocincoPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
cientocuatroPasosA181=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=true`, sin líneas `A182_CIENTOCINCO` que emitir (no se
fuerza ningún bloque). El subconjunto ==105 (0 bloques, 0 pasos) se
reconcilia contra el rango [11-100] de A67 presente en la misma salida
(23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==105 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 104..108 =
0,0,0,0,1 — la ausencia **101..107 en cero** sigue al 90 único
(que sigue siendo el último valor presente del rango [11-100]); el
siguiente valor presente tras 105 — y tras 90 — es 108, con 1 bloque:
`thumb:0x5FD62`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida, fuera ya del
rango [11-100]: la cadena ==11..==105, con sus 95 valores consecutivos
medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
exacta contra el rango [11-100] de A67 de la misma salida (hecho
aritmético de la cadena; el 90 sigue siendo todo el resto tras el 75 y
==105 no aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==105 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A181: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 105
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181 y la
ausencia A182 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 106 pasos propios (A183, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==106` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 106 pasos propios en esta traza: la salida literal es
`A183_RESUMEN cientoseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
cientocuatroPasosA181=0 cientocincoPasosA182=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=true`, sin líneas
`A183_CIENTOSEIS` que emitir (no se fuerza ningún bloque). El subconjunto
==106 (0 bloques, 0 pasos) se reconcilia contra el rango [11-100] de A67
presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==106 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 105..108 =
0,0,0,1 — la ausencia **101..107 en cero** sigue al 90 único
(que sigue siendo el último valor presente del rango [11-100]); el
siguiente valor presente tras 106 — y tras 90 — es 108, con 1 bloque:
`thumb:0x5FD62`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida, fuera ya del
rango [11-100]: la cadena ==11..==106, con sus 96 valores consecutivos
medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
exacta contra el rango [11-100] de A67 de la misma salida (hecho
aritmético de la cadena; el 90 sigue siendo todo el resto tras el 75 y
==106 no aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==106 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A182: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 106
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182 y la ausencia A183 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 107 pasos propios (A184, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==107` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 107 pasos propios en esta traza: la salida literal es
`A184_RESUMEN cientosietePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=true`, sin
líneas `A184_CIENTOSIETE` que emitir (no se fuerza ningún bloque). El
subconjunto ==107 (0 bloques, 0 pasos) se reconcilia contra el rango
[11-100] de A67 presente en la misma salida (23/818; junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=23** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0=818**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==107 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 106..108 =
0,0,1 — la ausencia **101..107 en cero** sigue al 90 único
(que sigue siendo el último valor presente del rango [11-100]); el
siguiente valor presente tras 107 — y tras 90 — es 108, con 1 bloque:
`thumb:0x5FD62`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida, fuera ya del
rango [11-100]: la cadena ==11..==107, con sus 97 valores consecutivos
medidos por predicado, sigue sumando 23 bloques y 818 pasos, que cierra
exacta contra el rango [11-100] de A67 de la misma salida (hecho
aritmético de la cadena; el 90 sigue siendo todo el resto tras el 75 y
==107 no aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==107 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A183: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 107
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183 y la ausencia A184 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 108 pasos propios (A185, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==108` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), hay **1 bloque** con 108
pasos propios en esta traza: la salida literal es
`A185_CIENTOCHO clave=thumb:0x5FD62 grupo=emisor: operación blx-reg (OpCPU 46)
fuera del subconjunto en BLOQUE alcancePorCierre=42 sumaPasosAlcance=4989
patronPropio={} kPropio=0
nota=noEsFanInDeCeroA69_tiene108PasosNo0_patronKDeSuBFSPropio` y
`A185_RESUMEN cientochoPasos=1 sumaPasosBloques=108 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
cientosietePasosA184=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=false`. OJO con la reconciliación, porque ==108 queda
fuera del rango [11-100] de A67: (a) el subtotal [11-100] desde los campos
==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
(la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
corrida), y (b) el total medido de la cadena ==11..==108 en esta corrida
es 24 bloques / 926 pasos — supera el rango de A67 en exactamente lo que
==108 aporta (1 bloque, 108 pasos), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108=926**, sin presentar
A67 como si ya emitiera el subconjunto), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. Alcance-por-cierre rotulado como
tal (no fan-in de cero: tiene 108 pasos, no 0; el alcance medido por el
camino genérico es 42, con suma de pasos del alcance 4989) y patrón×k
propios {} con k=0; se mantiene la declaración de límite del alcanzador de
A79 (la identidad de un contaminador alcanzador no es recomputable
externamente desde las líneas A45 no emitidas; verificación por inspección
más reproducción numérica) para este bloque emitido. **Observación de
histograma (lectura de esta traza, recomputada en esta corrida desde sus
103 líneas `A59_BLOQUE`):** conteos por pasos propios en 107..120 =
0,1,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia **101..107 en cero** (y la de
91..100) precede a este bloque único en 108: `thumb:0x5FD62`, grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`,
según su línea A59 de esta corrida (fuera ya del rango [11-100], cuyo
último valor presente sigue siendo el 90); el siguiente valor presente
tras 108 es 120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación
blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59
de esta corrida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==108 sale únicamente del inventario, sin
constante alguna en código. Cita acotada como en A59–A184: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos no son guardas independientes. Lectura acotada a esta
traza/modelo: sin afirmar por qué solo este bloque tiene 108 pasos ni
viabilidad al «arreglar» bloque alguno (decisión D5 fuera de alcance). La
equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184 y la lista A185
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 109 pasos propios (A186, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==109` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 109 pasos propios en esta traza: la salida literal es
`A186_RESUMEN cientonuevePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
cientosietePasosA184=0 cientochoPasosA185=1 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=false`, sin líneas
`A186_CIENTONUEVE` que emitir (no se fuerza ningún bloque). OJO con la
reconciliación, porque ==109 queda fuera del rango [11-100] de A67:
(a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
medido de la cadena ==11..==109 en esta corrida es 24 bloques / 926
pasos — supera el rango de A67 en exactamente lo que ==108 aportó
(1 bloque, 108 pasos), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0=926**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==109 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 108..120 =
1,0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia **109..119 en cero** (y la de
101..107) sigue al 108 único (que sigue siendo el primer valor presente
tras el 90, fuera ya del rango [11-100], cuyo último valor presente sigue
siendo el 90); el siguiente valor presente tras 109 — y tras 108 — es
120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida: la cadena ==11..==109, con sus 99 valores consecutivos medidos
por predicado, sigue sumando 24 bloques y 926 pasos, frente al subtotal
[11-100] exacto de 23/818 arriba desglosado (hecho aritmético de la
cadena; el 90 sigue siendo todo el resto del rango tras el 75 y ==109 no
aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==109 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A185: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 109
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184, la lista A185 y la
ausencia A186 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 110 pasos propios (A187, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==110` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 110 pasos propios en esta traza: la salida literal es
`A187_RESUMEN cientodiezPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`, sin
líneas `A187_CIENTODIEZ` que emitir (no se fuerza ningún bloque). OJO con
la reconciliación, porque ==110 queda fuera del rango [11-100] de A67:
(a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
medido de la cadena ==11..==110 en esta corrida es 24 bloques / 926
pasos — supera el rango de A67 en exactamente lo que ==108 aportó
(1 bloque, 108 pasos), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0=926**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==110 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 109..120 =
0,0,0,0,0,0,0,0,0,0,0,1 — la ausencia **109..119 en cero** (y la de
101..107) sigue al 108 único (que sigue siendo el primer valor presente
tras el 90, fuera ya del rango [11-100], cuyo último valor presente sigue
siendo el 90); el siguiente valor presente tras 110 — y tras 108 — es
120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida: la cadena ==11..==110, con sus 100 valores consecutivos medidos
por predicado, sigue sumando 24 bloques y 926 pasos, frente al subtotal
[11-100] exacto de 23/818 arriba desglosado (hecho aritmético de la
cadena; el 90 sigue siendo todo el resto del rango tras el 75 y ==110 no
aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==110 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A186: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 110
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184, la lista A185, la
ausencia A186 y la ausencia A187 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 111 pasos propios (A188, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==111` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 111 pasos propios en esta traza: la salida literal es
`A188_RESUMEN cientooncePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
cientodiezPasosA187=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=false`, sin líneas `A188_CIENTOONCE` que emitir (no se
fuerza ningún bloque). OJO con la reconciliación, porque ==111 queda
fuera del rango [11-100] de A67: (a) el subtotal [11-100] desde los campos
==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
(la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
corrida), y (b) el total medido de la cadena ==11..==111 en esta corrida
es 24 bloques / 926 pasos — supera el rango de A67 en exactamente lo que
==108 aportó (1 bloque, 108 pasos), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0=926**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==111 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 110..120 =
0,0,0,0,0,0,0,0,0,0,1 — la ausencia **109..119 en cero** (y la de
101..107) sigue al 108 único (que sigue siendo el primer valor presente
tras el 90, fuera ya del rango [11-100], cuyo último valor presente sigue
siendo el 90); el siguiente valor presente tras 111 — y tras 108 — es
120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida: la cadena ==11..==111, con sus 101 valores consecutivos medidos
por predicado, sigue sumando 24 bloques y 926 pasos, frente al subtotal
[11-100] exacto de 23/818 arriba desglosado (hecho aritmético de la
cadena; el 90 sigue siendo todo el resto del rango tras el 75 y ==111 no
aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==111 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A187: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 111
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184, la lista A185, la
ausencia A186, la ausencia A187 y la ausencia A188 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 112 pasos propios (A189, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==112` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 112 pasos propios en esta traza: la salida literal es
`A189_RESUMEN cientodocePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
cientodiezPasosA187=0 cientooncePasosA188=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=false`, sin líneas
`A189_CIENTODOCE` que emitir (no se fuerza ningún bloque). OJO con la
reconciliación, porque ==112 queda fuera del rango [11-100] de A67:
(a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
medido de la cadena ==11..==112 en esta corrida es 24 bloques / 926
pasos — supera el rango de A67 en exactamente lo que ==108 aportó
(1 bloque, 108 pasos), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0=926**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==112 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 111..120 =
0,0,0,0,0,0,0,0,0,1 — la ausencia **109..119 en cero** (y la de
101..107) sigue al 108 único (que sigue siendo el primer valor presente
tras el 90, fuera ya del rango [11-100], cuyo último valor presente sigue
siendo el 90); el siguiente valor presente tras 112 — y tras 108 — es
120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida: la cadena ==11..==112, con sus 102 valores consecutivos medidos
por predicado, sigue sumando 24 bloques y 926 pasos, frente al subtotal
[11-100] exacto de 23/818 arriba desglosado (hecho aritmético de la
cadena; el 90 sigue siendo todo el resto del rango tras el 75 y ==112 no
aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==112 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A188: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 112
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184, la lista A185, la
ausencia A186, la ausencia A187, la ausencia A188 y la ausencia A189
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 113 pasos propios (A190, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==113` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 113 pasos propios en esta traza: la salida literal es
`A190_RESUMEN cientotrecePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`, sin
líneas `A190_CIENTOTRECE` que emitir (no se fuerza ningún bloque). OJO con
la reconciliación, porque ==113 queda fuera del rango [11-100] de A67:
(a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
medido de la cadena ==11..==113 en esta corrida es 24 bloques / 926
pasos — supera el rango de A67 en exactamente lo que ==108 aportó
(1 bloque, 108 pasos), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0=926**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==113 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 112..120 =
0,0,0,0,0,0,0,0,1 — la ausencia **109..119 en cero** (y la de
101..107) sigue al 108 único (que sigue siendo el primer valor presente
tras el 90, fuera ya del rango [11-100], cuyo último valor presente sigue
siendo el 90); el siguiente valor presente tras 113 — y tras 108 — es
120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida: la cadena ==11..==113, con sus 103 valores consecutivos medidos
por predicado, sigue sumando 24 bloques y 926 pasos, frente al subtotal
[11-100] exacto de 23/818 arriba desglosado (hecho aritmético de la
cadena; el 90 sigue siendo todo el resto del rango tras el 75 y ==113 no
aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==113 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A189: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 113
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184, la lista A185, la
ausencia A186, la ausencia A187, la ausencia A188, la ausencia A189 y la
ausencia A190 idénticos en ambas corridas sanas), los snapshots de A26/A27
y el predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 114 pasos propios (A191, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==114` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 114 pasos propios en esta traza: la salida literal es
`A191_RESUMEN cientocatorcePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
cientotrecePasosA190=0 rango11100A67Bloques=23 rango11100A67Pasos=818
dentroDeRango=false`, sin líneas `A191_CIENTOCATORCE` que emitir (no se
fuerza ningún bloque). OJO con la reconciliación, porque ==114 queda
fuera del rango [11-100] de A67: (a) el subtotal [11-100] desde los campos
==11..==100 de esta misma salida es exactamente 23 bloques / 818 pasos
(la cadena ya igualaba el rango en ==90 y ==91..==100 son cero en esta
corrida), y (b) el total medido de la cadena ==11..==114 en esta corrida
es 24 bloques / 926 pasos — supera el rango de A67 en exactamente lo que
==108 aportó (1 bloque, 108 pasos), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0=926**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==114 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 113..120 =
0,0,0,0,0,0,0,1 — la ausencia **109..119 en cero** (y la de
101..107) sigue al 108 único (que sigue siendo el primer valor presente
tras el 90, fuera ya del rango [11-100], cuyo último valor presente sigue
siendo el 90); el siguiente valor presente tras 114 — y tras 108 — es
120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida: la cadena ==11..==114, con sus 104 valores consecutivos medidos
por predicado, sigue sumando 24 bloques y 926 pasos, frente al subtotal
[11-100] exacto de 23/818 arriba desglosado (hecho aritmético de la
cadena; el 90 sigue siendo todo el resto del rango tras el 75 y ==114 no
aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==114 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A190: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 114
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184, la lista A185, la
ausencia A186, la ausencia A187, la ausencia A188, la ausencia A189, la
ausencia A190 y la ausencia A191 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el predicado quedan intactos en la misma corrida
sana.

**Bloques con exactamente 115 pasos propios (A192, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==115` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 115 pasos propios en esta traza: la salida literal es
`A192_RESUMEN cientoquincePasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
cientotrecePasosA190=0 cientocatorcePasosA191=0
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`, sin
líneas `A192_CIENTOQUINCE` que emitir (no se fuerza ningún bloque). OJO con
la reconciliación, porque ==115 queda fuera del rango [11-100] de A67:
(a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
medido de la cadena ==11..==115 en esta corrida es 24 bloques / 926
pasos — supera el rango de A67 en exactamente lo que ==108 aportó
(1 bloque, 108 pasos), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0=926**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==115 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 114..120 =
0,0,0,0,0,0,1 — la ausencia **109..119 en cero** (y la de
101..107) sigue al 108 único (que sigue siendo el primer valor presente
tras el 90, fuera ya del rango [11-100], cuyo último valor presente sigue
siendo el 90); el siguiente valor presente tras 115 — y tras 108 — es
120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida: la cadena ==11..==115, con sus 105 valores consecutivos medidos
por predicado, sigue sumando 24 bloques y 926 pasos, frente al subtotal
[11-100] exacto de 23/818 arriba desglosado (hecho aritmético de la
cadena; el 90 sigue siendo todo el resto del rango tras el 75 y ==115 no
aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==115 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A191: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 115
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184, la lista A185, la
ausencia A186, la ausencia A187, la ausencia A188, la ausencia A189, la
ausencia A190, la ausencia A191 y la ausencia A192 idénticos en ambas
corridas sanas), los snapshots de A26/A27 y el predicado quedan intactos
en la misma corrida sana.

**Bloques con exactamente 116 pasos propios (A193, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==116` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 116 pasos propios en esta traza: la salida literal es
`A193_RESUMEN cientodieciseisPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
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
rango11100A67Bloques=23 rango11100A67Pasos=818 dentroDeRango=false`, sin
líneas `A193_CIENTODIECISEIS` que emitir (no se fuerza ningún bloque). OJO
con la reconciliación, porque ==116 queda fuera del rango [11-100] de
A67: (a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
medido de la cadena ==11..==116 en esta corrida es 24 bloques / 926
pasos — supera el rango de A67 en exactamente lo que ==108 aportó
(1 bloque, 108 pasos), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0=926**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==116 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 115..120 =
0,0,0,0,0,1 — la ausencia **109..119 en cero** (y la de
101..107) sigue al 108 único (que sigue siendo el primer valor presente
tras el 90, fuera ya del rango [11-100], cuyo último valor presente sigue
siendo el 90); el siguiente valor presente tras 116 — y tras 108 — es
120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida: la cadena ==11..==116, con sus 106 valores consecutivos medidos
por predicado, sigue sumando 24 bloques y 926 pasos, frente al subtotal
[11-100] exacto de 23/818 arriba desglosado (hecho aritmético de la
cadena; el 90 sigue siendo todo el resto del rango tras el 75 y ==116 no
aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==116 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A192: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) —
aquí ni siquiera hay bloque que la requiera. Lectura acotada a esta
traza/modelo: ausencia medida, sin afirmar por qué ningún bloque tiene 116
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). La equivalencia de A36, los conteos de
A38/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184, la lista A185, la
ausencia A186, la ausencia A187, la ausencia A188, la ausencia A189, la
ausencia A190, la ausencia A191, la ausencia A192 y la ausencia A193
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.
**Bloques con exactamente 117 pasos propios (A194, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==117` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 117 pasos propios en esta traza: la salida literal es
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
cientoquincePasosA192=0 cientodieciseisPasosA193=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=false`, sin
líneas `A194_CIENTODIECISIETE` que emitir (no se fuerza ningún bloque). OJO
con la reconciliación, porque ==117 queda fuera del rango [11-100] de
A67: (a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
medido de la cadena ==11..==117 en esta corrida es 24 bloques / 926
pasos — supera el rango de A67 en exactamente lo que ==108 aportó
(1 bloque, 108 pasos), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0=926**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==117 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 116..120 =
0,0,0,0,1 — la ausencia **109..119 en cero** (y la de
101..107) sigue al 108 único (que sigue siendo el primer valor presente
tras el 90, fuera ya del rango [11-100], cuyo último valor presente sigue
siendo el 90); el siguiente valor presente tras 117 — y tras 108 — es
120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida: la cadena ==11..==117, con sus 107 valores consecutivos medidos
por predicado, sigue sumando 24 bloques y 926 pasos, frente al subtotal
[11-100] exacto de 23/818 arriba desglosado (hecho aritmético de la
cadena; el 90 sigue siendo todo el resto del rango tras el 75 y ==117 no
aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==117 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A193: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 por bloque emitido (la
identidad de un contaminador alcanzador no es recomputable externamente
desde las líneas A45 no emitidas; verificación por inspección más
reproducción numérica) — aquí ni siquiera hay bloque que la requiera.
Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar por qué
ningún bloque tiene 117 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A39/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192/A193
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184, la lista A185, la
ausencia A186, la ausencia A187, la ausencia A188, la ausencia A189, la
ausencia A190, la ausencia A191, la ausencia A192 y la ausencia A193
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.
**Bloques con exactamente 118 pasos propios (A195, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==118` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 118 pasos propios en esta traza: la salida literal es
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
rango11100A67Pasos=818 dentroDeRango=false`, sin
líneas `A195_CIENTODIECIOCHO` que emitir (no se fuerza ningún bloque). OJO
con la reconciliación, porque ==118 queda fuera del rango [11-100] de
A67: (a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
medido de la cadena ==11..==118 en esta corrida es 24 bloques / 926
pasos — supera el rango de A67 en exactamente lo que ==108 aportó
(1 bloque, 108 pasos), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0=926**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==118 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 117..120 =
0,0,0,1 — la ausencia **109..119 en cero** (y la de
101..107) sigue al 108 único (que sigue siendo el primer valor presente
tras el 90, fuera ya del rango [11-100], cuyo último valor presente sigue
siendo el 90); el siguiente valor presente tras 117 — y tras 108 — es
120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida: la cadena ==11..==118, con sus 108 valores consecutivos medidos
por predicado, sigue sumando 24 bloques y 926 pasos, frente al subtotal
[11-100] exacto de 23/818 arriba desglosado (hecho aritmético de la
cadena; el 90 sigue siendo todo el resto del rango tras el 75 y ==118 no
aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==118 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A194: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 por bloque emitido (la
identidad de un contaminador alcanzador no es recomputable externamente
desde las líneas A45 no emitidas; verificación por inspección más
reproducción numérica) — aquí ni siquiera hay bloque que la requiera.
Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar por qué
ningún bloque tiene 118 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A39/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192/A193/A194
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184, la lista A185, la
ausencia A186, la ausencia A187, la ausencia A188, la ausencia A189, la
ausencia A190, la ausencia A191, la ausencia A192, la ausencia A193 y la ausencia A194
idénticos en ambas corridas sanas), los snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.

**Bloques con exactamente 119 pasos propios (A196, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==119` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque**
con 119 pasos propios en esta traza: la salida literal es
`A196_RESUMEN cientodiecinuevePasos=0 sumaPasosBloques=0
oncePasosA88=1 docePasosA89=1 trecePasosA90=1 catorcePasosA91=1
quincePasosA92=0 dieciseisPasosA93=1 diecisietePasosA94=0
dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1
veintiunoPasosA98=0 veintidosPasosA99=0 veintitresPasosA100=0
veinticuatroPasosA101=0 veinticincoPasosA102=0 veintiseisPasosA103=1
veintisietePasosA104=2 veintiochoPasosA105=3 veintinuevePasosA106=0
treintaPasosA107=0 treintaunPasosA108=0 treintadosPasosA109=0
treintatresPasosA110=0 treintacuatroPasosA111=0
treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0
cuarentaunPasosA118=0 cuarentadosPasosA119=0 cuarentaunPasosA120=0
cuarentaunoPasosA121=0 cuarentadosPasosA122=0 cuarentaunPasosA123=0
cuarentaunPasosA124=0 cuarentaunPasosA125=0 cuarentainuevePasosA126=0
cincuentaPasosA127=0 cincuentaunPasosA128=0 cincuentadosPasosA129=0
cincuentatresPasosA130=0 cincuentacuatroPasosA131=1
cincuentacincoPasosA132=0 cincuentaseisPasosA133=0
cincuentasietePasosA134=0 cincuentaochoPasosA135=0
cincuentanuevePasosA136=0 sesentaPasosA137=1 sesentaunPasosA138=0
sesentadosPasosA139=0 sesentatresPasosA140=1 sesentacuatroPasosA141=0
sesentacincoPasosA142=1 sesentaseisPasosA143=0 sesentasietePasosA144=0
sesentaochoPasosA145=0 sesentanuevePasosA146=0 setentaPasosA147=1
setentaunPasosA148=0 setentadosPasosA149=0 setentatresPasosA150=0
setentacuatroPasosA151=0 setentacincoPasosA152=1
setentaseisPasosA153=0 setentasietePasosA154=0 setentaochoPasosA155=0
setentanuevePasosA156=0 ochentaPasosA157=0 ochentaunPasosA158=0
ochentadosPasosA159=0 ochentatresPasosA160=0 ochentacuatroPasosA161=0
ochentacincoPasosA162=0 ochentaseisPasosA163=0 ochentasietePasosA164=0
ochentaochoPasosA165=0 ochentanuevePasosA166=0 noventaPasosA167=1
noventayunPasosA168=0 noventadosPasosA169=0 noventatresPasosA170=0
noventacuatroPasosA171=0 noventacincoPasosA172=0
noventiseisPasosA173=0 noventasietePasosA174=0 noventaochoPasosA175=0
noventanuevePasosA176=0 cienPasosA177=0 cientounPasosA178=0
cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0
cientocincoPasosA182=0 cientoseisPasosA183=0 cientosietePasosA184=0
cientochoPasosA185=1 cientonuevePasosA186=0 cientodiezPasosA187=0
cientooncePasosA188=0 cientodocePasosA189=0 cientotrecePasosA190=0
cientocatorcePasosA191=0 cientoquincePasosA192=0
cientodieciseisPasosA193=0 cientodiecisietePasosA194=0
cientodieciochoPasosA195=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=false` sin
líneas `A196_CIENTODIECINUEVE` que emitir (no se fuerza ningún bloque). OJO
con la reconciliación, porque ==119 queda fuera del rango [11-100] de
A67: (a) el subtotal [11-100] desde los campos ==11..==100 de esta misma
salida es exactamente 23 bloques / 818 pasos (la cadena ya igualaba el
rango en ==90 y ==91..==100 son cero en esta corrida), y (b) el total
medido de la cadena ==11..==119 en esta corrida es 24 bloques / 926
pasos — supera el rango de A67 en exactamente lo que ==108 aportó
(1 bloque, 108 pasos, `thumb:0x5FD62`), y por eso la emisión calculada dice
`dentroDeRango=false` sobre el total, tal como sale arriba, sin afirmar
igualdad con el rango para ese total. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0=24** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0=926**, sin presentar
A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya iguala el
rango, y ==119 queda fuera de él), y la suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 118..120 =
0,0,1 — la ausencia **109..119 en cero** (y la de
101..107) sigue al 108 único (que sigue siendo el primer valor presente
tras el 90, fuera ya del rango [11-100], cuyo último valor presente sigue
siendo el 90); el siguiente valor presente tras 119 — y tras 108 — es
120, con 1 bloque: `thumb:0x6020A`, grupo `emisor: operación blx-reg
(OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta
corrida: la cadena ==11..==119, con sus 109 valores consecutivos medidos
por predicado, sigue sumando 24 bloques y 926 pasos, frente al subtotal
[11-100] exacto de 23/818 arriba desglosado (hecho aritmético de la
cadena; el 90 sigue siendo todo el resto del rango tras el 75 y ==119 no
aporta al rango). Esta observación es solo lectura en prosa del
histograma de la traza: el predicado ==119 sale únicamente del inventario,
sin constante alguna en código. Cita acotada como en A59–A195: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos no son guardas independientes; y se mantiene la
declaración de límite del alcanzador de A79 por bloque emitido (la
identidad de un contaminador alcanzador no es recomputable externamente
desde las líneas A45 no emitidas; verificación por inspección más
reproducción numérica) — aquí ni siquiera hay bloque que la requiera.
Lectura acotada a esta traza/modelo: ausencia medida, sin afirmar por qué
ningún bloque tiene 119 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). La equivalencia de A36, los conteos de
A38/A39/A40/A41/A42/A43/A44/A45/A46/A47/A48/A49/A50/A51/A52/A53/A54/A55/A56/A57/A58/A59/A60/A61/A62/A63/A64/A65/A66/A67/A68/A69/A70/A71/A72/A73/A74/A75/A76/A77/A78/A79/A80/A81/A82/A83/A84/A85/A86/A87/A88/A89/A90/A91/A92/A93/A94/A95/A96/A97/A98/A99/A100/A101/A102/A103/A104/A105/A106/A107/A108/A109/A110/A111/A112/A113/A114/A115/A116/A117/A118/A119/A120/A121/A122/A123/A124/A125/A126/A127/A128/A129/A130/A131/A132/A133/A134/A135/A136/A137/A138/A139/A140/A141/A142/A143/A144/A145/A146/A147/A148/A149/A150/A151/A152/A153/A154/A155/A156/A157/A158/A159/A160/A161/A162/A163/A164/A165/A166/A167/A168/A169/A170/A171/A172/A173/A174/A175/A176/A177/A178/A179/A180/A181/A182/A183/A184/A185/A186/A187/A188/A189/A190/A191/A192/A193/A194/A195
(las 103 líneas A59, el desglose A60, la curva A61, la tabla A62, las colas
A63, el modo A64, la partición A65, la lista A66, los rangos A67, la matriz
A68, el fan-in A69, el histograma A70, la curva A71, el agregado A72, los 21
pares de A73, las combinaciones A74, los patrones A75, la matriz A76, la
partición A77, la ficha A78, la lista A79, la ausencia A80, la lista A81, la
ausencia A82, la lista A83, la lista A84, la lista A85, la lista A86, el
cierre A87, la lista A88, la lista A89, la lista A90, la lista A91, la
ausencia A92, la lista A93, la ausencia A94, la lista A95, la lista A96, la
lista A97, la ausencia A98, la ausencia A99, la ausencia A100, la ausencia
A101, la ausencia A102, la lista A103, la lista A104, la lista A105, la
ausencia A106, la ausencia A107, la ausencia A108, la ausencia A109, la
ausencia A110, la ausencia A111, la ausencia A112, la lista A113, la
ausencia A114, la ausencia A115, la ausencia A116, la ausencia A117, la
ausencia A118, la ausencia A119, la ausencia A120, la ausencia A121, la
ausencia A122, la ausencia A123, la ausencia A124, la ausencia A125, la
ausencia A126, la ausencia A127, la ausencia A128, la ausencia A129, la
ausencia A130, la lista A131, la ausencia A132, la ausencia A133, la
ausencia A134, la ausencia A135, la ausencia A136, la lista A137, la
ausencia A138, la ausencia A139, la lista A140, la ausencia A141, la
lista A142, la ausencia A143, la ausencia A144, la ausencia A145, la
ausencia A146, la lista A147, la ausencia A148, la ausencia A149, la
ausencia A150, la ausencia A151, la lista A152, la ausencia A153, la
ausencia A154, la ausencia A155, la ausencia A156, la ausencia A157, la
ausencia A158, la ausencia A159, la ausencia A160, la ausencia A161, la
ausencia A162, la ausencia A163, la ausencia A164, la ausencia A165, la
ausencia A166, la lista A167, la ausencia A168, la ausencia A169, la
ausencia A170, la ausencia A171, la ausencia A172, la ausencia A173, la
ausencia A174, la ausencia A175, la ausencia A176, la ausencia A177, la
ausencia A178, la ausencia A179, la ausencia A180, la ausencia A181, la
ausencia A182, la ausencia A183, la ausencia A184, la lista A185, la
ausencia A186, la ausencia A187, la ausencia A188, la ausencia A189, la
ausencia A190, la ausencia A191, la ausencia A192, la ausencia A193, la
ausencia A194 y la ausencia A195 idénticos en ambas corridas sanas), los
snapshots de A26/A27 y el
predicado quedan intactos en la misma corrida sana.


**Bloques con exactamente 120 pasos propios (A197, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==120` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **hay un bloque** con 120
pasos propios en esta traza: `thumb:0x6020A`, con grupo literal completo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`,
alcance-por-cierre de 5 contaminados de A40/A45 alcanzados
(sumaPasosAlcance=345) y patrón×k propio `{}` con k=0, por el camino genérico
por-bloque (grupo literal desde el mapa del error real, alcance-por-cierre
sobre contaminados emisibles∩alcanzados, patrón×k de su BFS). La salida
literal es
`A197_CIENTOVEINTE clave=thumb:0x6020A grupo=emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE alcancePorCierre=5 sumaPasosAlcance=345 patronPropio={} kPropio=0 nota=noEsFanInDeCeroA69_tiene120PasosNo0_patronKDeSuBFSPropio`
y el resumen, con los 110 términos de la cadena ==11..==120, es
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
El resumen declara `dentroDeRango=false` tal como sale. OJO con la
reconciliación, porque ==120 queda fuera del rango [11-100] de A67: (a) el
subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90 y
==91..==100 son cero en esta corrida), y (b) el total medido de la cadena
==11..==120 en esta corrida es 25 bloques / 1046 pasos — el rango de A67 se
supera en lo que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`) y ==120 (1
bloque, 120 pasos, `thumb:0x6020A`) aportan fuera de él — y por eso la emisión
calculada dice `dentroDeRango=false` sobre el total, tal como sale arriba, sin
afirmar igualdad con el rango para ese total ni presentar A67 como emisor de
subconjuntos. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1=25** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120=1046**, con 110 términos cada suma, sin
presentar A67 como si ya emitiera el subconjunto; la cadena ==11..==90 ya
iguala el rango, y ==120 no aporta a él. La suma de los 103 sigue siendo
1663693 con los 34 ceros de A66 idénticos. **Observación de histograma
(lectura de esta traza, recomputada en esta corrida desde sus 103 líneas
`A59_BLOQUE`):** conteos por pasos propios en 119..121 = 0,1,0 — la ausencia
**109..119 en cero** (y la de 101..107) sigue al 108 único, que sigue siendo
el primer valor presente tras el 90, fuera ya del rango [11-100], cuyo último
valor presente sigue siendo el 90; el valor 120 está presente con 1 bloque,
`thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida, y el siguiente
valor tras 120, es decir 121, está en cero. Esta observación es solo lectura
en prosa del histograma de la traza: el predicado ==120 sale únicamente del
inventario, sin constante de histograma ni de resultado en código. Cita
acotada como en A59–A196: lo fuerte es la agregación sobre las líneas/cierres
emitidos de esta corrida; los flags internos no son guardas independientes; y
se mantiene la declaración de límite del alcanzador de A79 por bloque emitido
(la identidad de un contaminador alcanzador no es recomputable externamente
desde las líneas A45 no emitidas; verificación por inspección más reproducción
numérica) — aquí el bloque emitido la requiere y se satisface por inspección.
Lectura acotada a esta traza/modelo: no se afirma por qué ese bloque tiene 120
pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de
alcance). Las equivalencias y conteos intactos en la misma corrida sana se
detallan en `docs/agents/A.md`.


**Bloques con exactamente 121 pasos propios (A198, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==121` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos), **no hay ningún bloque** con
121 pasos propios en esta traza: ausencia medida, sin línea
`A198_CIENTOVEINTIUNO` que emitir (no se fuerza ningún bloque). El recorrido es
el genérico por-bloque (grupo literal desde el mapa del error real,
alcance-por-cierre sobre contaminados emisibles∩alcanzados, patrón×k de su BFS)
aplicado al mismo inventario; al no satisfacer ninguna clave el predicado, no
hay grupo literal, alcance-por-cierre ni patrón×k que citar. El resumen, con los
111 términos de la cadena ==11..==121, es
`A198_RESUMEN cientoveintiunoPasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
trecePasosA90=1 catorcePasosA91=1 quincePasosA92=0 dieciseisPasosA93=1
diecisietePasosA94=0 dieciochoPasosA95=2 diecinuevePasosA96=1 veintePasosA97=1
veintiunoPasosA98=0 veintidosPasosA99=0 veintitresPasosA100=0 veinticuatroPasosA101=0
veinticincoPasosA102=0 veintiseisPasosA103=1 veintisietePasosA104=2
veintiochoPasosA105=3 veintinuevePasosA106=0 treintaPasosA107=0 treintaunPasosA108=0
treintadosPasosA109=0 treintatresPasosA110=0 treintacuatroPasosA111=0
treintacincoPasosA112=0 treintaseisPasosA113=1 treintasietePasosA114=0
treintaochoPasosA115=0 treintinuevePasosA116=0 cuarentaPasosA117=0 cuarentaunPasosA118=0
cuarentadosPasosA119=0 cuarentaunPasosA120=0 cuarentaunoPasosA121=0
cuarentadosPasosA122=0 cuarentaunPasosA123=0 cuarentaunPasosA124=0 cuarentaunPasosA125=0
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
noventasietePasosA174=0 noventaochoPasosA175=0 noventanuevePasosA176=0 cienPasosA177=0
cientounPasosA178=0 cientodosPasosA179=0 cientotresPasosA180=0 cientocuatroPasosA181=0
cientocincoPasosA182=0 cientoseisPasosA183=0 cientosietePasosA184=0 cientochoPasosA185=1
cientonuevePasosA186=0 cientodiezPasosA187=0 cientooncePasosA188=0 cientodocePasosA189=0
cientotrecePasosA190=0 cientocatorcePasosA191=0 cientoquincePasosA192=0
cientodieciseisPasosA193=0 cientodiecisietePasosA194=0 cientodieciochoPasosA195=0
cientodiecinuevePasosA196=0 cientoveintePasosA197=1 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=false`
El resumen declara `dentroDeRango=false` tal como sale. OJO con la
reconciliación, porque ==121 queda fuera del rango [11-100] de A67: (a) el
subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90 y
==91..==100 son cero en esta corrida), y (b) el total medido de la cadena
==11..==121 en esta corrida es 25 bloques / 1046 pasos — ==121 es ausencia y el
rango se supera en lo que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`) y ==120
(1 bloque, 120 pasos, `thumb:0x6020A`) aportan fuera de él, con ==91..==100 en
cero — y por eso la emisión calculada dice `dentroDeRango=false` sobre el total,
tal como sale arriba, sin afirmar igualdad con el rango para ese total ni
presentar A67 como emisor de subconjuntos. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0=25** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0=1046**, con 111 términos cada suma, sin presentar A67 como si ya emitiera el
subconjunto; la cadena ==11..==90 ya iguala el rango, ==91..==100 están en cero
y ==108/==120 no aportan a él. La suma de los 103 sigue siendo 1663693 con los
34 ceros de A66 idénticos. **Observación de histograma (lectura de esta traza,
recomputada en esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por
pasos propios en 120..122 = 1,0,0 — la ausencia 109..119 en cero (y la de
101..107) sigue al 108 único, que sigue siendo el primer valor presente tras el
90, fuera ya del rango [11-100], cuyo último valor presente sigue siendo el 90;
el valor 120 está presente con 1 bloque, `thumb:0x6020A`, grupo `emisor:
operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea
A59 de esta corrida; el valor 121 y los siguientes hasta 124 están en cero. Esta
observación es solo lectura en prosa del histograma de la traza: el predicado
==121 sale únicamente del inventario, sin constante de histograma ni de
resultado en código. Cita acotada como en A59–A197: lo fuerte es la agregación
sobre las líneas/cierres emitidos de esta corrida; los flags internos no son
guardas independientes; y se mantiene la declaración de límite del alcanzador de
A79 por bloque emitido (la identidad de un contaminador alcanzador no es
recomputable externamente desde las líneas A45 no emitidas; verificación por
inspección más reproducción numérica) — aquí no se emite ningún bloque, así que
no hay bloque emitido que la requiera. Lectura acotada a esta traza/modelo: no
se afirma por qué no hay bloques con 121 pasos ni viabilidad al «arreglar»
bloque alguno (decisión D5 fuera de alcance). Las equivalencias y conteos
intactos en la misma corrida sana se detallan en `docs/agents/A.md`.
**Bloques con exactamente 122 pasos propios (A199, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==122` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos; acumulador derivado del mapa
`pasosPorBloque40[clave]`), **no hay ningún bloque** con 122 pasos propios
en esta traza: ausencia medida, sin línea `A199_CIENTOVEINTIDOS` que emitir (no se
fuerza ningún bloque). El recorrido es el genérico por-bloque (grupo literal
desde el mapa del error real, alcance-por-cierre sobre contaminados emisibles∩
alcanzados, patrón×k de su BFS) aplicado al mismo inventario; al no satisfacer
ninguna clave el predicado, no hay grupo literal, alcance-por-cierre ni patrón×k
que citar. El resumen, con los 112 términos de la cadena ==11..==122, es
`A199_RESUMEN cientoveintidosPasos=0 sumaPasosBloques=0 oncePasosA88=1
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
cientodieciseisPasosA193=0 cientodiecisietePasosA194=0
cientodieciochoPasosA195=0 cientodiecinuevePasosA196=0
cientoveintePasosA197=1 cientoveintiunoPasosA198=0 rango11100A67Bloques=23
rango11100A67Pasos=818 dentroDeRango=false`
El resumen declara `dentroDeRango=false` tal como sale. OJO con la
reconciliación, porque ==122 queda fuera del rango [11-100] de A67: (a) el
subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90 y
==91..==100 son cero en esta corrida), y (b) el total medido de la cadena
==11..==122 en esta corrida es 25 bloques / 1046 pasos — ==122 es ausencia y el
rango se supera en lo que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`) y ==120
(1 bloque, 120 pasos, `thumb:0x6020A`) aportan fuera de él, con ==91..==100 en
cero — y por eso la emisión calculada dice `dentroDeRango=false` sobre el total,
tal como sale arriba, sin afirmar igualdad con el rango para ese total ni
presentar A67 como emisor de subconjuntos. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0=25** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0=1046**, con 112 términos cada suma, sin presentar A67 como si ya emitiera
el subconjunto; la cadena ==11..==90 ya iguala el rango, ==91..==100 están en
cero y ==108/==120 no aportan a él (==121 y ==122 están en cero). La suma de los
103 sigue siendo 1663693 con los 34 ceros de A66 idénticos. **Observación de
histograma (lectura de esta traza, recomputada en esta corrida desde sus 103
líneas `A59_BLOQUE`):** conteos por pasos propios en 121..123 = 0,0,0 — la
ausencia 109..119 en cero (y la de 101..107) sigue al 108 único, que sigue siendo
el primer valor presente tras el 90, fuera ya del rango [11-100], cuyo último
valor presente sigue siendo el 90; el valor 120 está presente con 1 bloque,
`thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU 46) fuera del
subconjunto en BLOQUE`, según su línea A59 de esta corrida; 121, 122 y 123 están
en cero. Esta observación es solo lectura en prosa del histograma de la traza:
el predicado ==122 sale únicamente del inventario, sin constante de histograma
ni de resultado en código. Cita acotada como en A59–A198: lo fuerte es la
agregación sobre las líneas/cierres emitidos de esta corrida; los flags internos
no son guardas independientes; y se mantiene la declaración de límite del
alcanzador de A79 por bloque emitido (la identidad de un contaminador
alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí no se emite
ningún bloque, así que no hay bloque emitido que la requiera. Lectura acotada a
esta traza/modelo: no se afirma por qué no hay bloques con 122 pasos ni
viabilidad al «arreglar» bloque alguno (decisión D5 fuera de alcance). Las
equivalencias y conteos intactos en la misma corrida sana se detallan en
`docs/agents/A.md`.
**Bloques con exactamente 123 pasos propios (A200, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==123` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos; acumulador derivado del mapa
`pasosPorBloque40[clave]`), **no hay ningún bloque** con 123 pasos propios en
esta traza: ausencia medida, sin línea `A200_CIENTOVEINTITRES` que emitir (no se
fuerza ningún bloque). El recorrido es el genérico por-bloque (grupo literal
desde el mapa del error real, alcance-por-cierre sobre contaminados emisibles∩
alcanzados, patrón×k de su BFS) aplicado al mismo inventario; al no satisfacer
ninguna clave el predicado, no hay grupo literal, alcance-por-cierre ni patrón×k
que citar. El resumen, con los 113 términos de la cadena ==11..==123, es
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
El resumen declara `dentroDeRango=false` tal como sale. OJO con la
reconciliación, porque ==123 queda fuera del rango [11-100] de A67: (a) el
subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90 y
==91..==100 son cero en esta corrida), y (b) el total medido de la cadena
==11..==123 en esta corrida es 25 bloques / 1046 pasos — ==123 es ausencia y el
rango se supera en lo que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`) y ==120
(1 bloque, 120 pasos, `thumb:0x6020A`) aportan fuera de él, con ==91..==100 en
cero — y por eso la emisión calculada dice `dentroDeRango=false` sobre el total,
tal como sale arriba, sin afirmar igualdad con el rango para ese total ni
presentar A67 como emisor de subconjuntos. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0=25** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0=1046**, con 113 términos cada suma, sin presentar A67 como si ya emitiera
el subconjunto; la cadena ==11..==90 ya iguala el rango, ==91..==100 están en
cero y ==108/==120 no aportan a él (==121, ==122 y ==123 están en cero). La
suma de los 103 sigue siendo 1663693 con los 34 ceros de A66 idénticos.
**Observación de histograma (lectura de esta traza, recomputada en esta corrida
desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en 123..126 =
0,0,0,1 — la ausencia 109..119 en cero (y la de 101..107) sigue al 108 único,
que sigue siendo el primer valor presente tras el 90, fuera ya del rango
[11-100], cuyo último valor presente sigue siendo el 90; el valor 120 está
presente con 1 bloque, `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU
46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida; 123
está en cero y 126 aparece con 1 bloque, `thumb:0x62A7E`, grupo `emisor:
desplazamiento por registro en BLOQUE (fuera del subconjunto)`. Esta observación
es solo lectura en prosa del histograma de la traza: el predicado ==123 sale
únicamente del inventario, sin constante de histograma ni de resultado en
código. Cita acotada como en A59–A199: lo fuerte es la agregación sobre las
líneas/cierres emitidos de esta corrida; los flags internos no son guardas
independientes; y se mantiene la declaración de límite del alcanzador de A79 por
bloque emitido (la identidad de un contaminador alcanzador no es recomputable
externamente desde las líneas A45 no emitidas; verificación por inspección más
reproducción numérica) — aquí no se emite ningún bloque, así que no hay bloque
emitido que la requiera. Lectura acotada a esta traza/modelo: no se afirma por
qué no hay bloques con 123 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). Las equivalencias y conteos intactos en la
misma corrida sana se detallan en `docs/agents/A.md`.
**Bloques con exactamente 124 pasos propios (A201, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==124` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos; acumulador derivado del mapa
`pasosPorBloque40[clave]`), **no hay ningún bloque** con 124 pasos propios en
esta traza: ausencia medida, sin línea `A201_CIENTOCUATRO` que emitir (no se
fuerza ningún bloque). El recorrido es el genérico por-bloque (grupo literal
desde el mapa del error real, alcance-por-cierre sobre contaminados emisibles∩
alcanzados, patrón×k de su BFS) aplicado al mismo inventario; al no satisfacer
ninguna clave el predicado, no hay grupo literal, alcance-por-cierre ni patrón×k
que citar. El resumen, que lleva `cientocuatroPasos` con el valor medido y los 113 campos de la cadena ==11..==123 (con ==124, los 114 términos de la cadena ==11..==124 en la enumeración), es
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
El resumen declara `dentroDeRango=false` tal como sale. OJO con la
reconciliación, porque ==124 queda fuera del rango [11-100] de A67: (a) el
subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90 y
==91..==100 son cero en esta corrida), y (b) el total medido de la cadena
==11..==124 en esta corrida es 25 bloques / 1046 pasos — ==124 es ausencia y el
rango se supera en lo que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`) y ==120
(1 bloque, 120 pasos, `thumb:0x6020A`) aportan fuera de él, con ==91..==100 en
cero — y por eso la emisión calculada dice `dentroDeRango=false` sobre el total,
tal como sale arriba, sin afirmar igualdad con el rango para ese total ni
presentar A67 como emisor de subconjuntos. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0=25** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0=1046**, con 114 términos cada suma, verificados término a término con la cadena ==11..==124 de esta salida; no se presenta A67 como si ya emitiera el subconjunto. La cadena ==11..==90 ya iguala el rango, ==91..==100 están en cero y ==108/==120 quedan fuera de él (==121, ==122, ==123 y ==124 están en cero). La suma de los 103 sigue siendo 1663693 con los 34 ceros de A66 idénticos.
**Observación de histograma (lectura de esta traza, recomputada en esta corrida
desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en 121..125 =
0,0,0,0,0 — la ausencia 109..119 en cero (y la de 101..107) sigue al 108 único,
que sigue siendo el primer valor presente tras el 90, fuera ya del rango
[11-100], cuyo último valor presente sigue siendo el 90; el valor 120 está
presente con 1 bloque, `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU
46) fuera del subconjunto en BLOQUE`, según su línea A59 de esta corrida; 124
está en cero y el 126 aparece con 1 bloque, `thumb:0x62A7E`, grupo `emisor:
desplazamiento por registro en BLOQUE (fuera del subconjunto)`. Esta observación
es solo lectura en prosa del histograma de la traza: el predicado ==124 sale
únicamente del inventario, sin constante de histograma ni de resultado en
código. Cita acotada como en A59–A200: lo fuerte es la agregación sobre las
líneas/cierres emitidos de esta corrida; los flags internos NO son guardas
independientes; y se mantiene la declaración de límite del alcanzador de A79 por
bloque emitido (la identidad de un contaminador alcanzador no es recomputable
externamente desde las líneas A45 no emitidas; verificación por inspección más
reproducción numérica) — aquí no se emite ningún bloque, así que no hay bloque
emitido que la requiera. Determinismo declarado con recuentos medidos en dos
corridas sanas: 116 líneas difieren en crudo, todas por campos de tiempo —28
claves temporales normalizadas, incluidos los derivados `pasosPorSegundo`,
`tiempoDrive`, `tiempoInstanciacionTotal` y `tiempoMixtoTramo`/`tiempoPuroTramo`
(100 líneas cada una)—, y 0 líneas difieren tras normalizar; `A201_RESUMEN` es
idéntico en crudo en ambas. Lectura acotada a esta traza/modelo: no se afirma por
qué no hay bloques con 124 pasos ni viabilidad al «arreglar» bloque alguno
(decisión D5 fuera de alcance). Las equivalencias y conteos intactos en la
misma corrida sana se detallan en `docs/agents/A.md`.


**Bloques con exactamente 125 pasos propios (A202, solo instrumento):**
seleccionando por el predicado exacto `pasosPropios==125` sobre el inventario
de A59 (sin hardcodear claves, conteos ni pasos; acumulador derivado del mapa
`pasosPorBloque40[clave]`), **no hay ningún bloque** con 125 pasos propios en
esta traza: ausencia medida, sin línea `A202_CIENTOVEINTICINCO` que emitir (no se
fuerza ningún bloque). El recorrido es el genérico por-bloque (grupo literal
desde el mapa del error real, alcance-por-cierre sobre contaminados emisibles∩
alcanzados, patrón×k de su BFS) aplicado al mismo inventario; al no satisfacer
ninguna clave el predicado, no hay grupo literal, alcance-por-cierre ni patrón×k
que citar. El resumen, que lleva `cientoVeinticincoPasos` con el valor medido y
los 114 campos de la cadena ==11..==124 (con ==125, los 115 términos de la
cadena ==11..==125 en la enumeración, no en el resumen), es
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
El resumen declara `dentroDeRango=false` tal como sale. OJO con la
reconciliación, porque ==125 queda fuera del rango [11-100] de A67: (a) el
subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90 y
==91..==100 son cero en esta corrida), y (b) el total medido de la cadena
==11..==125 en esta corrida es 25 bloques / 1046 pasos — ==125 es ausencia y el
rango se supera en lo que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`) y ==120
(1 bloque, 120 pasos, `thumb:0x6020A`) aportan fuera de él, con ==91..==100 en
cero — y por eso la emisión calculada dice `dentroDeRango=false` sobre el total,
tal como sale arriba, sin afirmar igualdad con el rango para ese total ni
presentar A67 como emisor de subconjuntos. Junto a
==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125
presentes en la misma salida, en orden ascendente: conteos
**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0=25** y pasos
**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0=1046**, con 115 términos cada suma, verificados
término a término con la cadena ==11..==125 de esta salida; no se presenta A67
como si ya emitiera el subconjunto. La cadena ==11..==90 ya iguala el rango,
==91..==100 están en cero y ==108/==120 quedan fuera de él (==121, ==122,
==123, ==124 y ==125 están en cero). La suma de los 103 sigue siendo 1663693
con los 34 ceros de A66 idénticos.
**Observación de histograma (lectura de esta traza, recomputada en esta corrida
desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en 122..126 =
0,0,0,0,1 — el 125 está en cero, el 126 aparece con 1 bloque, `thumb:0x62A7E`,
grupo `emisor: desplazamiento por registro en BLOQUE (fuera del subconjunto)`,
según su línea A59 de esta corrida; la ausencia 109..119 en cero (y la de
101..107) sigue al 108 único, que sigue siendo el primer valor presente tras el
90, fuera ya del rango [11-100], cuyo último valor presente sigue siendo el 90;
el valor 120 está presente con 1 bloque, `thumb:0x6020A`, grupo `emisor:
operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su línea
A59 de esta corrida. Esta observación es solo lectura en prosa del histograma
de la traza: el predicado ==125 sale únicamente del inventario, sin constante
de histograma ni de resultado en código. Cita acotada como en A59–A201: lo
fuerte es la agregación sobre las líneas/cierres emitidos de esta corrida; los
flags internos NO son guardas independientes; y se mantiene la declaración de
límite del alcanzador de A79 por bloque emitido (la identidad de un
contaminador alcanzador no es recomputable externamente desde las líneas A45 no
emitidas; verificación por inspección más reproducción numérica) — aquí no se
emite ningún bloque, así que no hay bloque emitido que la requiera.
Determinismo declarado con recuentos medidos en dos corridas sanas: 116 líneas
difieren en crudo, todas por campos de tiempo —28 claves temporales
normalizadas, incluidos los derivados `pasosPorSegundo`, `tiempoDrive`,
`tiempoInstanciacionTotal` y `tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas
cada una)—, y 0 líneas difieren tras normalizar; `A202_RESUMEN` es idéntico en
crudo en ambas. Lectura acotada a esta traza/modelo: no se afirma por qué no hay
bloques con 125 pasos ni viabilidad al «arreglar» bloque alguno (decisión D5
fuera de alcance). Las equivalencias y conteos intactos en la misma corrida
sana se detallan en `docs/agents/A.md`.

### A203 — bloques con exactamente 126 pasos propios (2026-12-14)

Predicado exacto `pasosPorBloque40[clave] != 126` sobre `lista59` (acumulador
derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
su BFS. En esta traza SÍ se emite un bloque, sin forzar ninguno:

`A203_CIENTOVEINTISEIS clave=thumb:0x62A7E grupo=emisor: desplazamiento por registro en BLOQUE (fuera del subconjunto) alcancePorCierre=54 sumaPasosAlcance=1796569 patronPropio={} kPropio=0 nota=noEsFanInDeCeroA69_tiene126PasosNo0_patronKDeSuBFSPropio`

grupo literal completo `emisor: desplazamiento por registro en BLOQUE (fuera
del subconjunto)`, alcance-por-cierre 54 (`sumaPasosAlcance=1796569`) y
patrón×k `{}` con `kPropio=0`.

El resumen lleva `cientoVeintiseisPasos` con el valor medido y 115 campos de la
cadena ==11..==125; los 116 términos de la suma ==11..==126 son de la
enumeración, no del resumen:

`A203_RESUMEN cientoVeintiseisPasos=1 sumaPasosBloques=126 oncePasosA88=1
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
dentroDeRango=false`

El resumen declara `dentroDeRango=false` tal como sale. OJO con la
reconciliación, porque ==126 queda fuera del rango [11-100] de A67: (a) el
subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
==91..==100 en cero), y (b) el total medido de la cadena ==11..==126 en esta
corrida es 26 bloques / 1172 pasos — 25 bloques / 1046 pasos más el bloque
único de ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) —; el rango se supera en
lo que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120
pasos, `thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan
fuera de él, con ==91..==100 y ==121..==125 en cero — y por eso la emisión
calculada dice `dentroDeRango=false` sobre el total, tal como sale arriba, sin
afirmar igualdad con el rango para ese total ni presentar A67 como emisor de
subconjuntos. Junto a

==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126

presentes en la misma salida, en orden ascendente: conteos

**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1**

y pasos

**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126**

con 116 términos cada suma, verificados término a término con la cadena
==11..==126 de esta salida; no se presenta A67 como si ya emitiera el
subconjunto. ==91..==100 y ==121..==125 están en cero; ==108, ==120 y ==126
quedan fuera del rango [11-100]. La suma de los 103 sigue siendo 1663693 con
los 34 ceros de A66 idénticos.

**Observación de histograma (lectura en prosa de esta traza, recomputada en
esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
la ventana ==121/==122/==123/==124/==125/==126 = 0/0/0/0/0/1 — un token por
valor citado, sin heredar la ventana de la sección anterior —; el 121 está en
cero, el 122 en cero, el 123 en cero, el 124 en cero, el 125 en cero y el 126
aparece con 1 bloque, `thumb:0x62A7E`, grupo `emisor: desplazamiento por
registro en BLOQUE (fuera del subconjunto)`, según su línea A59 de esta
corrida. El valor 120 está presente con 1 bloque, `thumb:0x6020A`, grupo
`emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, según su
línea A59 de esta corrida; la ausencia 109..119 en cero (y la de 101..107) sigue
al 108 único, primer valor presente tras el 90, fuera ya del rango [11-100],
cuyo último valor presente sigue siendo el 90. Esta observación es solo lectura
en prosa del histograma de esta traza: el predicado ==126 sale únicamente del
inventario, sin constante en código. Cita acotada como en A59–A202: lo fuerte
es la agregación sobre las líneas/cierres emitidos de esta corrida; los flags
internos NO son guardas independientes; y se mantiene la declaración de límite
del alcanzador de A79 por bloque emitido (la identidad de un contaminador
alcanzador no es recomputable externamente desde las líneas A45 no emitidas;
verificación por inspección más reproducción numérica) — aquí el bloque emitido
la requiere y se satisface por inspección.

Determinismo declarado en esta traza con recuentos medidos en dos corridas sanas: 539 líneas
de stdout y 9 de stderr en cada una; 116 líneas difieren en crudo, todas por
campos de tiempo —28 claves temporales normalizadas, incluidos los derivados
`pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
`tiempoMixtoTramo`/`tiempoPuroTramo` (100 líneas cada una)—, y 0 líneas difieren
tras normalizar; `A203_RESUMEN` y la línea `A203_CIENTOVEINTISEIS` son idénticas
en crudo en ambas, igual que el stderr (9 líneas TEX1), las 103 líneas
`A59_BLOQUE`, `A59_CENSO` (n=103, sumaPasosPropios=1663693) y
`A66_TOTAL_CEROS` (34). En la misma corrida: A36 `identicas=229` con
`eqTraspasoWasm=true` gateando, y snapshots `pasosPuro=1000000` /
`pasosMixtoWasm=1000000` intactos. Lectura acotada a esta traza/modelo: no se
afirma por qué este bloque tiene 126 pasos ni viabilidad al «arreglar» bloque
alguno (decisión D5 fuera de alcance). Las equivalencias y conteos intactos en
la misma corrida sana se detallan en `docs/agents/A.md`.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	7.817s` / `ok  	nucleo/cpu	0.187s`.

### A204 — bloques con exactamente 127 pasos propios (2026-12-14)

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
la misma corrida sana se detallan en `docs/agents/A.md`.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	2.372s` / `ok  	nucleo/cpu	0.010s`.

### A205 — bloques con exactamente 128 pasos propios (2026-12-14)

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
conteos intactos en la misma corrida sana se detallan en `docs/agents/A.md`.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	4.513s` / `ok  	nucleo/cpu	0.084s`.

### A206 — bloques con exactamente 129 pasos propios (2026-12-14)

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
conteos intactos en la misma corrida sana se detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (sha256; verificables con
`grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
para el stderr): `A206_RESUMEN` → `73d1ce255ea4a6f5b20a4b7f6d246d2a2437eb6342afe3754e51d5a9fa4437ad`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	5.699s` / `ok  	nucleo/cpu	0.013s`.

### A207 — bloques con exactamente 130 pasos propios (2026-12-14)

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
sana se detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (sha256; verificables con
`grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
para el stderr): `A207_RESUMEN` → `748a1728d62a3b947cfeb72408d282e98b89d83c1bab693d775779eaeb4e542f`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	3.492s` / `ok  	nucleo/cpu	0.076s`.

### A208 — bloques con exactamente 131 pasos propios (2026-12-14)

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
la misma corrida sana se detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (sha256; verificables con
`grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
para el stderr): `A208_RESUMEN` → `bba3004fa96fc2fb9935acdb028e669f487574714319f3d223a5d77bf3276139`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	15.305s` / `ok  	nucleo/cpu	0.185s`.

### A209 — bloques con exactamente 132 pasos propios (2026-12-14)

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
conteos intactos en la misma corrida sana se detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (sha256; verificables con
`grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
para el stderr): `A209_RESUMEN` → `f0d2ffee2c768cb61a13f643c1e405b00826044b0706424ee263066ea6f36853`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	13.892s` / `ok  	nucleo/cpu	0.105s`.


### A210 — bloques con exactamente 133 pasos propios (2026-12-14)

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
conteos intactos en la misma corrida sana se detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (sha256; verificables con
`grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
para el stderr): `A210_RESUMEN` → `74946d5d7ba27b11d64d0dc268aa9a67ec9b3af1cc5ce1f9edfaebab803e692d`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	7.401s` / `ok  	nucleo/cpu	0.103s`.


### A211 — bloques con exactamente 134 pasos propios (2026-12-21)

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
conteos intactos en la misma corrida sana se detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (sha256; verificables con
`grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
para el stderr): `A211_RESUMEN` → `4f3a82f0888b4179ba178639edcd6a589d5ff8525caef72f89281b837b92883b`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	0.951s` / `ok  	nucleo/cpu	0.010s`.


### A212 — bloques con exactamente 135 pasos propios (2026-12-21)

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
conteos intactos en la misma corrida sana se detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (sha256; verificables con
`grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
para el stderr): `A212_RESUMEN` → `6a88214ddfe732560b0003afaa2b1162d106c5baf55337c52949b111ed5801b0`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	0.977s` / `ok  	nucleo/cpu	0.010s`.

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
conteos intactos en la misma corrida sana se detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (sha256; verificables con
`grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
para el stderr): `A213_RESUMEN` → `39fe3ebc6d65910d7aa297f6c8dd8c1249a310c77680f98dd476a8f6f2bc0430`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	0.972s` / `ok  	nucleo/cpu	0.012s`.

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
conteos intactos en la misma corrida sana se detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (sha256; verificables con
`grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
para el stderr): `A214_RESUMEN` → `d4699225bf2ddeddc3b506a22460e642ad29640ff624c5552ab0d67de88cdf6c`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	0.987s` / `ok  	nucleo/cpu	0.010s`.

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
conteos intactos en la misma corrida sana se detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (sha256; verificables con
`grep '<linea>' salida | sha256sum` para las líneas y `sha256sum salida.err`
para el stderr): `A215_RESUMEN` → `860091e976fc2bfa59093a8ad700ae0dcbb4bd0d84888b8b012e3960b849ed81`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	1.180s` / `ok  	nucleo/cpu	0.017s`.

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

### A217 — bloques con exactamente 140 pasos propios (2026-12-21)

Predicado exacto `pasosPorBloque40[clave] != 140` sobre `lista59` (acumulador
derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
`A217_CIENTOCUARENTA` no aparece en ninguna de las dos corridas sanas y el
resumen declara `cientoCuarentaPasos=0` y `sumaPasosBloques=0`.

El resumen lleva `cientoCuarentaPasos` con el valor medido del predicado y 117
campos de la cadena ==11..==127; ==128, ==129, ==130, ==131, ==132, ==133,
==134, ==135, ==136, ==137, ==138, ==139 y ==140 solo aparecen como términos de
la enumeración dentro de `dentroDeRango`, no como campos del resumen. Los 130
términos de la suma ==11..==140 son de la enumeración, no del resumen:

`A217_RESUMEN cientoCuarentaPasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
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
reconciliación, porque ==140 queda fuera del rango [11-100] de A67: (a) el
subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
==91..==100 en cero), y (b) el total medido de la cadena ==11..==140 en esta
corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==139,
sin que ==140 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
`thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
de él, con ==91..==100, ==121..==125, ==127, ==128, ==129, ==130, ==131, ==132,
==133, ==134, ==135, ==136, ==137, ==138, ==139 y ==140 en cero — y por eso la
emisión calculada dice `dentroDeRango=false` sobre el total, tal como sale
arriba, sin afirmar igualdad con el rango para ese total ni presentar A67 como
emisor de subconjuntos. Atribución del recuento: `cientoCuarentaPasos=0` y
`sumaPasosBloques=0` son campos medidos por este A217 en `A217_RESUMEN`, no
heredados de A216; los 117 campos ==11..==127 y el subtotal 23/818 son de este
mismo `A217_RESUMEN`, y los trece términos ==128..==140 se recomputan de las 103
líneas `A59_BLOQUE` de esta corrida. Junto a

==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130/==131/==132/==133/==134/==135/==136/==137/==138/==139/==140

presentes en la misma salida, en orden ascendente: conteos

**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0**

y pasos

**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0+0+0+0+0+0+0+0+0+0+0**

con 130 términos cada suma, verificados término a término con la cadena
==11..==140 de esta salida (los primeros 129 términos coinciden con la cadena
==11..==139 de A216 y el último, ==140, es 0 en ambas sumas); no se presenta
A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
==128, ==129, ==130, ==131, ==132, ==133, ==134, ==135, ==136, ==137, ==138,
==139 y ==140 están en cero; ==108, ==120 y ==126 quedan fuera del rango
[11-100]. La suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos.

**Observación de histograma (lectura en prosa de esta traza, recomputada en
esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
la ventana ==132/==133/==134/==135/==136/==137/==138/==139/==140 =
0/0/0/0/0/0/0/0/0 — un token por valor citado, sin heredar la ventana de A216 —;
el 132, el 133, el 134, el 135, el 136, el 137, el 138, el 139 y el 140 están en
cero, según las líneas A59 de esta corrida. La ventana se deriva del resumen de
esta corrida, no de la sección anterior: `A217_RESUMEN` declara
`cientoVeintiseisPasos=1` y `cientoVeintisietePasos=0`, y la enumeración
`dentroDeRango` pone ==132, ==133, ==134, ==135, ==136, ==137, ==138, ==139 y
==140 en cero; comprobación explícita: el 1 cae en ==126, seis posiciones antes
de la ventana, que arranca en ==132, con ==127, ==128, ==129, ==130 y ==131 en
cero en medio, contra `cientoVeintiseisPasos=1`, `cientoVeintisietePasos=0` y
`cientoCuarentaPasos=0`, vector 0/0/0/0/0/0/0/0/0. El valor 126 aparece con
1 bloque, `thumb:0x62A7E`, grupo `emisor: desplazamiento por registro en BLOQUE
(fuera del subconjunto)`, según su línea A59 de esta corrida; el 120 está
presente con 1 bloque, `thumb:0x6020A`, grupo `emisor: operación blx-reg (OpCPU
46) fuera del subconjunto en BLOQUE`, y el 108 con 1 bloque, `thumb:0x5FD62`,
del mismo grupo, según sus líneas A59 de esta corrida; la ausencia 109..119 en
cero (y la de 101..107) sigue al 108 único, primer valor presente tras el 90,
fuera ya del rango [11-100], cuyo último valor presente sigue siendo el 90. Esta
observación es solo lectura en prosa del histograma de esta traza: el predicado
==140 sale únicamente del inventario, sin constante en código. Cita acotada como
en A59–A216: lo fuerte es la agregación sobre las líneas/cierres emitidos de
esta corrida; los flags internos NO son guardas independientes; y se mantiene
la declaración de límite del alcanzador de A79 por bloque emitido (la identidad
de un contaminador alcanzador no es recomputable externamente desde las líneas
A45 no emitidas; verificación por inspección más reproducción numérica) — aquí
no se emite ningún bloque, así que no hay bloque emitido que la requiera.

Determinismo declarado en esta traza con recuentos medidos en dos corridas
sanas: 553 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
`tiempoMixtoTramo`/`tiempoPuroTramo`—, y 0 líneas difieren tras normalizar;
`A217_RESUMEN` es idéntico en crudo en ambas, igual que las líneas
`A216_RESUMEN`, `A215_RESUMEN`, `A214_RESUMEN`, `A213_RESUMEN`, `A212_RESUMEN`,
`A211_RESUMEN`, `A210_RESUMEN`, `A209_RESUMEN`, `A208_RESUMEN`, `A207_RESUMEN`,
`A206_RESUMEN`, `A205_RESUMEN`, `A204_RESUMEN`, `A203_RESUMEN`,
`A203_CIENTOVEINTISEIS`, el stderr (9 líneas TEX1), las 103 líneas
`A59_BLOQUE`, `A59_CENSO` (n=103, sumaPasosPropios=1663693) y `A66_TOTAL_CEROS`
(34). En la misma corrida: A36 `identicas=229` con `eqTraspasoWasm=true`
gateando, y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos.
Lectura acotada a esta traza/modelo: no se afirma por qué no hay bloques con
140 pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y conteos intactos en la misma corrida sana se
detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (convención explícita: sha256 de
la línea tal cual la da `grep '<linea>' salida | sha256sum`, newline incluido, y
`sha256sum salida.err` para el stderr): `A217_RESUMEN` → `db51d9b22210269ddd4449b33837f7a46a76c493dac20ba89aa280f190b3ac6e`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	0.901s` / `ok  	nucleo/cpu	0.010s`.

### A218 — bloques con exactamente 141 pasos propios (2026-12-21)

Predicado exacto `pasosPorBloque40[clave] != 141` sobre `lista59` (acumulador
derivado del mapa, sin hardcodear claves/conteos/pasos), camino genérico
por-bloque: grupo con su cadena literal completa, alcance-por-cierre sobre los
contaminados de A40/A45 (rotulado así, no fan-in de cero) y patrón×k propios de
su BFS. En esta traza NO se emite ningún bloque, sin forzar ninguno: la línea
`A218_CIENTOCUARENTAUNO` no aparece en ninguna de las dos corridas sanas y el
resumen declara `cientoCuarentaUnoPasos=0` y `sumaPasosBloques=0`.

El resumen lleva `cientoCuarentaUnoPasos` con el valor medido del predicado y 117
campos de la cadena ==11..==127; ==128, ==129, ==130, ==131, ==132, ==133,
==134, ==135, ==136, ==137, ==138, ==139, ==140 y ==141 solo aparecen como
términos de la enumeración dentro de `dentroDeRango`, no como campos del resumen.
Los 131 términos de la suma ==11..==141 son de la enumeración, no del resumen:

`A218_RESUMEN cientoCuarentaUnoPasos=0 sumaPasosBloques=0 oncePasosA88=1 docePasosA89=1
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
reconciliación, porque ==141 queda fuera del rango [11-100] de A67: (a) el
subtotal [11-100] desde los campos ==11..==100 de esta misma salida es
exactamente 23 bloques / 818 pasos (la cadena ya igualaba el rango en ==90, con
==91..==100 en cero), y (b) el total medido de la cadena ==11..==141 en esta
corrida es 26 bloques / 1172 pasos — el mismo total de la cadena ==11..==140,
sin que ==141 aporte ningún bloque ni pasos (0/0) —; el rango se supera en lo
que ==108 (1 bloque, 108 pasos, `thumb:0x5FD62`), ==120 (1 bloque, 120 pasos,
`thumb:0x6020A`) y ==126 (1 bloque, 126 pasos, `thumb:0x62A7E`) aportan fuera
de él, con ==91..==100, ==121..==125, ==127, ==128, ==129, ==130, ==131, ==132,
==133, ==134, ==135, ==136, ==137, ==138, ==139, ==140 y ==141 en cero — y por
eso la emisión calculada dice `dentroDeRango=false` sobre el total, tal como
sale arriba, sin afirmar igualdad con el rango para ese total ni presentar A67
como emisor de subconjuntos. Atribución del recuento: `cientoCuarentaUnoPasos=0`
y `sumaPasosBloques=0` son campos medidos por este A218 en `A218_RESUMEN`, no
heredados de A217; los 117 campos ==11..==127 y el subtotal 23/818 son de este
mismo `A218_RESUMEN`, y los catorce términos ==128..==141 se recomputan de las
103 líneas `A59_BLOQUE` de esta corrida. Junto a

==11/==12/==13/==14/==15/==16/==17/==18/==19/==20/==21/==22/==23/==24/==25/==26/==27/==28/==29/==30/==31/==32/==33/==34/==35/==36/==37/==38/==39/==40/==41/==42/==43/==44/==45/==46/==47/==48/==49/==50/==51/==52/==53/==54/==55/==56/==57/==58/==59/==60/==61/==62/==63/==64/==65/==66/==67/==68/==69/==70/==71/==72/==73/==74/==75/==76/==77/==78/==79/==80/==81/==82/==83/==84/==85/==86/==87/==88/==89/==90/==91/==92/==93/==94/==95/==96/==97/==98/==99/==100/==101/==102/==103/==104/==105/==106/==107/==108/==109/==110/==111/==112/==113/==114/==115/==116/==117/==118/==119/==120/==121/==122/==123/==124/==125/==126/==127/==128/==129/==130/==131/==132/==133/==134/==135/==136/==137/==138/==139/==140/==141

presentes en la misma salida, en orden ascendente: conteos

**1+1+1+1+0+1+0+2+1+1+0+0+0+0+0+1+2+3+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+1+0+1+0+0+0+0+1+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+1+0+0+0+0+0+1+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0**

y pasos

**11+12+13+14+0+16+0+36+19+20+0+0+0+0+0+26+54+84+0+0+0+0+0+0+0+36+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+54+0+0+0+0+0+60+0+0+63+0+65+0+0+0+0+70+0+0+0+0+75+0+0+0+0+0+0+0+0+0+0+0+0+0+0+90+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0+108+0+0+0+0+0+0+0+0+0+0+0+120+0+0+0+0+0+126+0+0+0+0+0+0+0+0+0+0+0+0+0+0+0**

con 131 términos cada suma, verificados término a término con la cadena
==11..==141 de esta salida (los primeros 130 términos coinciden con la cadena
==11..==140 de A217 y el último, ==141, es 0 en ambas sumas); no se presenta
A67 como si ya emitiera el subconjunto. ==91..==100, ==121..==125, ==127,
==128, ==129, ==130, ==131, ==132, ==133, ==134, ==135, ==136, ==137, ==138,
==139, ==140 y ==141 están en cero; ==108, ==120 y ==126 quedan fuera del rango
[11-100]. La suma de los 103 sigue siendo 1663693 con los 34 ceros de A66
idénticos.

**Observación de histograma (lectura en prosa de esta traza, recomputada en
esta corrida desde sus 103 líneas `A59_BLOQUE`):** conteos por pasos propios en
la ventana ==133/==134/==135/==136/==137/==138/==139/==140/==141 =
0/0/0/0/0/0/0/0/0 — un token por valor citado, sin heredar la ventana de A217 —;
el 133, el 134, el 135, el 136, el 137, el 138, el 139, el 140 y el 141 están en
cero, según las líneas A59 de esta corrida. La ventana se deriva del resumen de
esta corrida, no de la sección anterior: `A218_RESUMEN` declara
`cientoVeintiseisPasos=1` y `cientoVeintisietePasos=0`, y la enumeración
`dentroDeRango` pone ==133, ==134, ==135, ==136, ==137, ==138, ==139, ==140 y
==141 en cero; comprobación explícita: el 1 cae en ==126, siete posiciones antes
de la ventana, que arranca en ==133, con ==127, ==128, ==129, ==130, ==131 y
==132 en cero en medio, contra `cientoVeintiseisPasos=1`,
`cientoVeintisietePasos=0` y `cientoCuarentaUnoPasos=0`, vector
0/0/0/0/0/0/0/0/0. El valor 126 aparece con 1 bloque, `thumb:0x62A7E`, grupo
`emisor: desplazamiento por registro en BLOQUE (fuera del subconjunto)`, según su
línea A59 de esta corrida; el 120 está presente con 1 bloque, `thumb:0x6020A`,
grupo `emisor: operación blx-reg (OpCPU 46) fuera del subconjunto en BLOQUE`, y
el 108 con 1 bloque, `thumb:0x5FD62`, del mismo grupo, según sus líneas A59 de
esta corrida; la ausencia 109..119 en cero (y la de 101..107) sigue al 108 único,
primer valor presente tras el 90, fuera ya del rango [11-100], cuyo último valor
presente sigue siendo el 90. Esta observación es solo lectura en prosa del
histograma de esta traza: el predicado ==141 sale únicamente del inventario, sin
constante en código. Cita acotada como en A59–A217: lo fuerte es la agregación
sobre las líneas/cierres emitidos de esta corrida; los flags internos NO son guardas
independientes; y se mantiene la declaración de límite del alcanzador de A79 por
bloque emitido (la identidad de un contaminador alcanzador no es recomputable
externamente desde las líneas A45 no emitidas; verificación por inspección más
reproducción numérica) — aquí no se emite ningún bloque, así que no hay bloque
emitido que la requiera.

Determinismo declarado en esta traza con recuentos medidos en dos corridas
sanas: 554 líneas de stdout y 9 de stderr en cada una; 116 líneas difieren en
crudo, todas por campos de tiempo —28 claves temporales normalizadas, incluidos
los derivados `pasosPorSegundo`, `tiempoDrive`, `tiempoInstanciacionTotal` y
`tiempoMixtoTramo`/`tiempoPuroTramo`—, y 0 líneas difieren tras normalizar;
`A218_RESUMEN` es idéntico en crudo en ambas, igual que las líneas
`A217_RESUMEN`, `A216_RESUMEN`, `A215_RESUMEN`, `A214_RESUMEN`, `A213_RESUMEN`,
`A212_RESUMEN`, `A211_RESUMEN`, `A210_RESUMEN`, `A209_RESUMEN`, `A208_RESUMEN`,
`A207_RESUMEN`, `A206_RESUMEN`, `A205_RESUMEN`, `A204_RESUMEN`, `A203_RESUMEN`,
`A203_CIENTOVEINTISEIS`, el stderr (9 líneas TEX1), las 103 líneas
`A59_BLOQUE`, `A59_CENSO` (n=103, sumaPasosPropios=1663693) y `A66_TOTAL_CEROS`
(34). En la misma corrida: A36 `identicas=229` con `eqTraspasoWasm=true`
gateando, y snapshots `pasosPuro=1000000` / `pasosMixtoWasm=1000000` intactos.
Lectura acotada a esta traza/modelo: no se afirma por qué no hay bloques con
141 pasos ni viabilidad al «arreglar» bloque alguno (decisión D5 fuera de alcance). Las equivalencias y conteos intactos en la misma corrida sana se
detallan en `docs/agents/A.md`.

Hashes citados y alcanzables desde esta corrida (convención explícita: sha256 de
la línea tal cual la da `grep '<linea>' salida | sha256sum`, newline incluido, y
`sha256sum salida.err` para el stderr): `A218_RESUMEN` → `348cdb514d0db741eba5ae98b060bcd99dcdc0ff39db2c6957fdb9b6d27f774b`;
`A59_CENSO`+`A66_TOTAL_CEROS` → `e5cfc73d6ba32487314fc651e3ba8c247e2c36a42efb7782ece72a8186194214`; stderr TEX1 → `9ffc9f5c60b1e92713fb2ab0e466b559dc9bcbc7f48ab2e750e0d04b01810f44`. Los tres
son idénticos en las dos corridas sanas.

Gate literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu` → `ok  	nucleo/recompilador	1.086s` / `ok  	nucleo/cpu	0.011s`.
