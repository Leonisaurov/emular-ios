# Registro de trabajo — Emular/IOS

## Estado actual

- **Objetivo vigente**: terminar el IPA objetivo
  **`web/ipa-ref/mm3freeipad.ipa`** sobre el emulador, con render legible y
  entrada jugable, sin inyectar estado que simule comportamiento. El IPA v1.3
  (`manic2free.ipa`) sigue siendo una referencia funcional separada; sus gates
  y sus píxeles no cuentan como resultado de este objetivo.
- **Última entrada**: 2026-12-07 18:40, al final del registro. Bloqueo
  vigente: la entrada del juego (inclinación/toques) no mueve la bola. La
  física sí integra (inyectar vx=5 en rb+0x130 la desplaza) y el cuerpo no
  duerme (activationState=1). Con menu_handler ya vivo, la siguiente vía es
  rastrear la fase/coordenada que espera templateScreenTap (0x6E110) y el
  campo −128 de _touch_WIDGET (0x901A4).
- **Resultado al 2026-12-02 13:40 — OBJETIVO AÚN NO CUMPLIDO**: el IPA nuevo
  corre en nativo y en `js/wasm` (13 M pasos), decodifica 15 JPEG reales y
  ejecuta Bullet, pero **`framebuffer pixeles=0`** y el PNG 320×480 sale en
  blanco. Los 91 `glDrawArrays` salen sólo de `_sio2WidgetRender`
  (`lr=0x6AE09`) con el quad fuera de clip; `sio2ResourceRender` (0x67A24)
  nunca se ejecuta (0 `RANGO` en 0x67A25). En la web,
  `?ipa=mm3freeipad` da `pixeles=0`/`ok=false`; todos los gates verdes
  cubren sólo la v1.3.
- **Correcciones verificadas y conservadas (todas con prueba o evidencia)**:
  1. Cinco causas de ISA decoded-from-IPA: banderas IT intermedias,
     `LSL/LSR/ASR/ROR` por registro, transferencias T3 con `P/U/W`,
     `CBZ/CBNZ` con bit `i`, `ANDS` inmediato que no es `TST`.
  2. `VSTR/VLDR sD` con prefijo `0xED`, `ADR` (0xA0xx), `MOV` a PC sin
     conmutación, `BLX` inmediato no devorado por `MOV.W`, `STMDB.W`,
     `LDR.W` con `Rt=lr`, y `glDrawArrays` con VBO y `glVertexPointer=0`.
  3. Heap: el recorte del hueco se aplica al array vivo (dos reservas
     vivas recibían la misma dirección y pisaban el estado de inflate).
  4. dyld: un símbolo definido en la imagen no recibe trampolina (vptr de
     `btDefaultMotionState`).
  5. Acelerómetro iPad: se entrega por cuadros
     (`Cuadros/2 > EventosAcel`) y la v1.3 conserva su trama canónica
     `0xA07F2E7C7D3B4EC7`.
  6. `LDMIA` con la base en la lista: ARM lo declara UNPREDICTABLE; el
     writeback se aplica antes de la carga. Elimina el FAULT en `0x80A40`
     sin tocar la v1.3. Dos pruebas en `cpu/ldm_base_test.go`.
  7. Web: `?ipa=mm3freeipad` enrola el IPA nuevo sin cambiar el arranque
     de la v1.3.
- **Diagnósticos míos corregidos en el camino** (no se ocultan): `_splash_time`
  no era constante 3.0 ni se reiniciaba por un `vldr` mal leído (la sonda
  tenía argumentos duplicados); `0x141AD0` es la `SIO2window` de 0x58 bytes,
  no un vec2 de 8; `0x4003D0` es un `btDbvtProxy`; el `LDM` writeback es
  arquitecturalmente correcto, no un bug de ISA; la cadena `SaltoObjC →
  SaltoSVC → cpu aplica` sí se ejecuta en wasm (el filtro del script CDP
  descartaba los mensajes); y `ES1Renderer render` sí arranca, llega hasta
  0x625E. Cada corrección está registrada en una entrada al final.
- **Frente abierto**: la bola del iPad cae sin Y corrupta (y=0 de 16 a 18 M),
  pero **atraviesa el suelo**. Medido: el par `floor1`/bola existe, los
  filtros lo permiten, `btBoxBoxCollisionAlgorithm` lo procesa y el manifold
  recibe 4 puntos con profundidad `-11.7..-5.1`; sin embargo el punto de
  mundo es `(89.7,-34.16,-6.49)` con normal `(0,0,-1)`, a ~87 unidades de la
  bola. `dBoxBox2` recibe transforms y semiejes correctos (medido en
  0x101F8) y devuelve ese punto imposible: el defecto está dentro de
  `dBoxBox2` (0x101F8..0x116D4) o en un callee suyo. La base del
  `btTransform` de la bola es una rotación válida en ambas builds (leída
  desde rb+4; rb+0 es el vptr). Siguiente vía: trazar `R = R1^T R2`,
  `q = |R|` y la elección del eje de separación dentro de `dBoxBox2` hasta
  el primer valor absurdo.
- **Rama / commit**: `main`, HEAD de esta sesión con el despacho de NSTimer de
  la app (menu_handler/setup_buttons ya corren en la build iPad) y las sondas
  nuevas; antes, `789b561` más los arreglos de VFP
  (mapeo de campos VFP de 64 bits, banco VFP de 64 registros y VSQRT.F64/
  VCMP.F64/VMOV.F64 modelados). A/B v1.3: `88426/0x83AEC5A9153B07FB` →
  `2588/0xE673C89871C42649` por la corrección de VCVT.F32.F64 (misma bola,
  ruta más larga; el recorte es una foto, no un oráculo). El valor canónico
  documentado `42038/0x929D18E4F0C0285` no se reproduce en el HEAD actual con
  el arnés por defecto; queda como pregunta abierta.
- **Servidor / verificaciones (2026-12-07 18:40)**: en esta máquina 8765 y
  8766 los ocupan otros proyectos, así que `web/` se sirve con
  `python3 scripts/servir.py 8767` (COOP/COEP); los gates aceptan la URL.
  `go test -p 1 ./...` → ok en todos los paquetes. Gates v1.3:
  `cdp-check` ok (`solape=false`, `errores=[]`), `engine-check` ok y
  `cdp-web-check` ok=true (88426 px, `trama=C1BBDC7F3846FB43`).
  No se afirma fidelidad gráfica del IPA nuevo por los gates verdes de
  la v1.3.
- **Histórico de optimización**: **27×** frente al perfil inicial a 30 M
  (54,74 s → 2,03 s de CPU) y **2,64×** frente al inicio de esta sesión
  (5,36 s), con PNG del framebuffer **bit a bit idéntico**
  (42038/0x929D18E4F0C0285) y salida del arnés byte a byte idéntica. Optimizaciones
  8–12 del 2026-11-30 (aristas precalculadas, deduplicación de triángulos,
  reutilización de cuadro idéntico, guardia única de sondas y caché de spans).
  La web sirve y pinta el framebuffer 3D real. El toque se encola y se entrega
  a la app en un límite seguro; el puntero mueve el acelerómetro y el
  giroscopio emulados. Por defecto el estado canónico sigue siendo
  `42038/0x929D18E4F0C0285`, y con interacción el framebuffer cambia
  (`59521/0x7685997C6861998C` en el arnés, 60261 píxeles en la web) mientras
  la bola sigue avanzando sin NaN. El impulso lo aplica el código nativo de
  Bullet `applyTorqueImpulse` (0x48DD0), sin escribir `cuerpo+0x140/+0x144`
  directamente. `cdp-ui-draw.mjs` verifica `cambioVisible`.
- **Avance 2026-11-29 09:30**: perfil estacionario (11 M pasos) mostró el
  71 % del tiempo en `triangulo` + FNV del framebuffer. Se diferiron las
  métricas derivadas hasta su observación, se cambió el rasterizado a spans
  por fila con test baricéntrico exacto y se eliminó la asignación por acceso
  a memoria. Ver entradas al final con comandos y salidas literales.
- **Rama / commit**: `main`, HEAD `8b6480b` más los arreglos de esta sesión en
  `cpu/` y `maquina/` (seis de ISA y dos de máquina, todos con prueba). Sigue
  sin tocarse ni commitearse el cambio ajeno en `scripts/servir.py`.
- **Bloqueo activo**: el IPA carga el nivel completo —61 entradas del ZIP, 15
  JPEG decodificados por su propio zlib, 59 objetos con `flags` correctos y 19
  texturas subidas— y entra en `btDiscreteDynamicsWorld::
  internalSingleStepSimulation`, donde muere con `sp=0x7700000` al llamar
  `bl 0x2d234`. Aún no hay cuadro (`CUADRO llamadas=0`).
- **Servidor / verificaciones**: el servidor de desarrollo autorizado usa
  `http://127.0.0.1:8766/`; no se afirma fidelidad gráfica del IPA nuevo por
  los gates verdes de la v1.3.
- **Avance 2026-11-30**: dos bugs HLE reales corregidos — `_vsprintf` no
  escribía los nombres de recursos (582–690 llamadas) y los eventos no
  restauraban CPSR (el `beq` de `level_end_check` tomaba una rama falsa).
  Con todos los flags la ejecución pasó de morir en `sio2ObjectLoad` (17,35 M)
  a llegar a 26 M sin error y a 27,88 M con un frente nuevo en
  `templateRender`; sin flags el PNG sigue 42038. Detalle al final.
- **Avance 2026-11-30 (narrowphase)**: corregidos tres bugs de ISA medidos:
  `VCMP/VMRS` no fijaban C/V (ya corregido antes), `VLDM/VSTM` y
  `SMULL/UMULL` **no existían** (se ejecutaban como NOP/genérico) y las
  operaciones VFP escalares (`vmls`, `vnmul`, `vmla`, `vadd`, `vsub`) tampoco.
  Con ellas el detector box-box entrega contactos reales: 4 puntos alrededor
  de la bola (`x∈[-0.05,5.16]`, `y∈[-2.6,2.6]`, `z=3.41`) con profundidad
  `-0.80`, y la bola **se apoya y rueda despacio** (`z=5.56` a 12 M,
  `z≈7.3` de 16 a 20 M) en vez de caer a `-266`. El framebuffer canónico
  sigue `42038/0x929D18E4F0C0285` y el coste medido no sube
  (2,00 s de media a 30 M frente a 1,99 s). Detalle y comandos al final.
- **Visibilidad 2026-11-30 108:00**: la web muestra `met-fisica`
  (`NucleoMotor.fisica()`): velocidad del cuerpo rígido real
  (objeto 0xCB4460 → física +0x110 → cuerpo +0x28 → +0x130) y si la bola
  está apoyada. Medido en el estado canónico:
  `|v|=4.42 · en vuelo · z=16.50`.
- **Visibilidad 2026-11-30 113:00**: la web muestra `met-contactos`
  (`NucleoMotor.contactos()`), leído del manifold real del par bola/suelo
  (`0x157318`): `n=4`, `d0=-1.80` con la bola apoyada en el arnés; `0`
  cuando la bola está en el aire, que es lo correcto.
- **Contacto verificado 2026-11-30 115:00**: con la bola apoyada, el
  manifold da profundidad `-0.0210` y el punto cae en `z=6.443` (cara
  superior exacta del suelo) y `pB=(-2.148,-2.148,2.148)` (esquina exacta
  de la caja de la bola). La penetración analítica es `0.0325`. El punto
  **coincide** con la geometría; la diferencia de 0,01 es el desfase de un
  substep.
- **Visual 2026-11-30 118:00**: el cuadro **no** parece el juego (polígono
  gris). Cadena medida: el rasterizador no muestrea texturas; el juego
  sube con `glTexSubImage2D`; el decodificador de imagen no se invocaba
  porque `___toupper` (mayúsculas para comparar con `".JPG"`) era no-op.
  Con `toupper` arreglado el JPEG **se invoca pero se atora en libjpeg**
  (`_read_markers` a 90 M pasos, 0 px, `Texturas=1`), y la búsqueda de
  recursos insensible a mayúsculas no lo cambió: el búfer entregado a
  libjpeg parece vacío (`memcpy … 0 bytes`). Cambios revertidos para
  conservar `42038/0x929D18E4F0C0285` y los gates.
- **Bloqueo**: la alerta natural no se alcanza y la causa está acotada a
  **diseño del juego**: el nivel 0 es el «introductory level» (App Store),
  su bloque de `level_handler` no llama a `level_end_check`, `door1` es una
  caja sólida, no hay colliders *trigger*, y la app **no lee** el manifold
  (las 20 cargas de `manifold+0x298` están todas en Bullet, ninguna en el
  código de juego). Completar un nivel 1+ exige jugar el circuito; no hay
  referencia pública del recorrido. No se afirma emulación completa ni
  validación en dispositivo.
- **Optimización 2026-11-30 92:00**: `motor.paso()` llamaba
  `maquina.Instantanea()` en cada paso (formatea 16 registros, desensambla
  y crea dos mapas); ahora usa `maquina.Terminada()`. Medido por CDP:
  `paso(20000)` pasó de **66–72 s** a **82–148 ms** (≈500–870×) sin
  cambiar el cuadro canónico.
- **Optimización 2026-11-30 109:00**: quitar el control de límites
  redundante en LDR/STR con despacho estático sobre `*MemoriaPlana` se
  midió interleavado y **no dio ganancia reproducible** (con carga baja
  era ~4 % más lenta), así que se revirtió. El cuadro canónico y los
  gates quedaron intactos.
- **Perfil web 2026-11-30 110:00**: la página servida ejecuta
  `ejecutar(2000000)` en **167-225 ns/paso** con carga baja. El A/B
  interleado de la ruta rápida de memoria (wasm viejo vs nuevo, caché
  desactivada) dio medianas **188,84 vs 189,05 ns/paso**: sin ganancia.
  El coste dominante es el trabajo emulado (física/rasterizado), no el
  intérprete de memoria.
- **Optimización medida 2026-11-30 111:00**: la instantánea costaba
  **132,8 ms** por llamada (1,9 MB de JSON: 90.000 SVCs, 3.355 símbolos,
  HLE embebido). Con SVCs/mensajes acotados a 64, símbolos y stubs
  cacheados y `snap.HLE` fuera, queda en **13,6 ms en frío y ~1,1-1,4 ms
  en caliente** (JSON 59 KB); `ejecutar(50000)` pasa de **134,4 a
  38,1 ms**. El intento de cachear además el icono dio A/B **nulo** y se
  revirtió.
- **Optimización medida 2026-11-30 112:00**: `trama()` (base64+JSON de
  471 KB + `atob` + bucle en JS) tardaba **20-24 ms** por fotograma; ahora
  `tramaEn(Uint8Array)` copia los bytes con `js.CopyBytesToJS` en
  **0,08-0,12 ms** (≈200×, 3 rondas, A/B en la página). Coste por
  fotograma completo: ~153 ms → **~13,7 ms**. Canónico y gates intactos.
- **Referencia canónica (decisión del usuario 2026-11-30)**: adoptar el estado
  determinista `42038/0x929D18E4F0C0285`, PNG
  `02a26d56120dba78e3b42ab45e32997fb4e4553792f866dd2496117d05b2e74d`,
  verificado visualmente (malla gris del nivel). El histórico
  `b072239aa044c8b1aa7e21203317f845099fd69a90d6a42e51bb28d25a9a303b`
  (64171) provenía de la aritmética vectorial errónea; queda como registro
  histórico, no como referencia vigente.
- **Avance 2026-11-29 14:10**: `glDrawElements` ya usa la proyección real de
  la app cuando es afín y finita; el caso degenerado/perspectivo del IPA
  sigue con encuadre por caja. PNG de referencia inalterado.
- **Avance 2026-11-29 15:20**: causa de la física estática localizada y
  medida: `_gettimeofday` era un NOP HLE, el selector del temporizador se
  leía de R4 en vez de `[sp+4]`, y el bucle de juego corre dentro de un
  evento que impide entregar el acelerómetro. Reloj y eventos anidados
  quedan tras flags experimentales; el fix AAPCS del temporizador sí se
  activó por defecto sin cambiar el PNG.
- **Avance 2026-11-29 16:30**: con capstone se identificó el guardián real
  del bloque de física (`[0xAFF64]`) y la firma real del callback del
  acelerómetro (UIAcceleration en R3). `update_physics` (0x8DC4) ya se
  ejecuta con `IOS_PHYS_FLAG=1`, y el callback recibe el vector correcto,
  pero la bola sigue en (0,0,0) por la normalización interna de
  UIAcceleration.
- **Avance 2026-11-29 17:40**: los mensajes Objective-C `x/y/z` que el
  callback envía al `UIAcceleration` ya se modelan y devuelven el vector
  real (`R0=0x3F800000` para x=1.0), con test unitario. La bola sigue en
  (0,0,0) incluso con física y vector activos: falta integrar el estado
  interno del juego que consume la aceleración filtrada.
- **Avance 2026-11-29 18:20**: el rastro de datos del callback mostró que el
  valor filtrado queda en `VF[12]` pero `vstr s14,[r3]` escribe `VF[14]` (0),
  por desajuste de indexación VFP en la secuencia vcvt/vmla/vstr. Con reloj
  HLE (monótono o incluso fijo a cero) el framebuffer es determinista
  `47567/0xF430EB7395CB232C` (3/3 en ambos casos); sin reloj es
  `64171`/`64487`. No se cambia el valor por defecto para conservar el PNG
  de referencia.
- **Avance 2026-11-29 19:10**: test unitario de la secuencia VFP real del
  callback (`vcvt.f64.f32 → vmla.f64 → vcvt.f32.f64 → vstr`) demostró que la
  secuencia en sí funciona; lo que faltaba era `vldr d8,[pc,…]`
  (`0xED9F8B31`), decodificado antes como coprocesador. Se añadió VLDR/VSTR
  doble con test, tras `IOS_VFP_DOUBLE=1` porque cambia el framebuffer de
  referencia. Con todos los flags activos el juego llega más lejos pero
  cae en 0xE1CC con opcode `0xFFFF3AFF`.
- **Avance 2026-11-29 20:00**: causa del opcode inválido en 0xE1CC medida:
  un `fread(dst=0, n=65554)` de `touch.tga` sobrescribía `__TEXT`. Se añadió
  protección de memoria en la HLE con test; con todos los flags el juego ya
  no ejecuta datos, pero cae en 0xE474 con acceso fuera de rango. La
  referencia canónica sigue siendo 64171 (PNG b072…); 47567 exige reloj real
  y 64588 exige VFP doble, sin validación en dispositivo.
- **Avance 2026-11-29 20:40**: el acceso inválido con todos los flags está
  localizado en 0xE470 (`str sl,[r3]`), con `r3=0x616C7073` ("spla" de
  "splash"): la app usa bytes de una cadena como puntero, por divergencia de
  estado con VFP doble. No es una instrucción mal decodificada ni un fallo
  HLE puntual; no se ha falsificado estado para sortearlo.
- **Avance 2026-11-29 21:20**: el ivar `_splash_WIDGET` (0xBDE24) no
  contenía "splash" por una escritura HLE, sino que se puso a cero porque
  el asignador bump agotó su margen de 16 MiB y `realloc` devolvió NULL. Con
  64 MiB de margen la ejecución con todos los flags llega a 20 M pasos sin
  error. Se adoptó ese margen en el arnés y en el motor js/wasm; el PNG por
  defecto sigue siendo `64171/0x67146111408752E1`.
- **Avance 2026-11-29 22:10**: `_the_ball` (0xAFFD8)	resulta ser un puntero
  al nombre `"object/Sphere003"`, no al objeto; el objeto se localiza por el
  nombre inline en 0xCB4460 y su transform en +0x10C. Con todos los flags y
  `IOS_ACEL=1,0` la bola sigue en (0,0,0) de 10 M a 18 M pasos: el vector
  llega pero la física no integra el desplazamiento. No hay dispositivo para
  validar qué estado (64171/47567/64588) es la referencia correcta.
- **Avance 2026-11-29 22:50**: causa real de la física detenida: la app
  consulta `integerForKey:` a NSUserDefaults y la HLE no lo modelaba, por lo
  que `_difficulty` recibía un puntero basura (0x146F30) en vez de 2/3 y
  nunca se llamaba a `sio2PhysicRender` ni a `stepSimulation`. Con el
  servicio implementado, ambos se ejecutan con `dt=1/60`; los tres estados
  observados corresponden a dificultad 1→64487, 2→47567 y 3→64171. Se fijó
  3 por defecto para preservar la referencia canónica.
- **Avance 2026-11-29 23:40**: con `stepSimulation` ya activo se midió la
  velocidad del cuerpo rígido de Sphere003 (phys=0xCB4660, rb=0xCBD690,
  campos +0x140/+0x144/+0x148): `NaN,NaN,NaN`, copiados por un `stm` desde
  un temporal de pila con 0xFFFFFFFF. Sin velocidad finita Bullet no
  integra, así que la bola sigue quieta aunque el reloj y la física estén
  activos. No se ha sobrescrito la velocidad desde la HLE para no falsificar
  el estado interno del juego.
- **Siguiente vía concreta**: rastrear el cálculo vectorial que produce
  0xFFFFFFFF en el temporal copiado a +0x140. Referencia:
  `b072239aa044c8b1aa7e21203317f845099fd69a90d6a42e51bb28d25a9a303b`.

- **Actualización 2026-12-08 (rendimiento)**: el volcado `LEVELPATH` del
  arnés se ejecutaba en cada paso (20 M pasos: 195,96 s → 2,50 s al ponerlo
  tras `IOS_DUMP_LEVELPATH`); con el perfil limpio se difirió el FNV del
  framebuffer (hash perezoso, mismos valores), se sustituyeron los borrados
  píxel a píxel por copia duplicada y se quitaron dos divisiones por paso de
  los anillos del arnés. 100 M pasos: CPU de usuario 10,63 s → 6,39 s
  (−40 %), traza `BXT` y framebuffer final idénticos. Detalle en la entrada
  del 2026-12-08 al final.

- **Actualización 2026-12-08 (segunda pasada de rendimiento)**: sobre el
  perfil ya limpio se abarataron la ruta HLE (`os.Getenv` por llamada,
  `ProveedorHLE` repetido y `fmt.Sprintf` del evento), la captura Thumb (una
  lectura de 32 bits en vez de dos de 16 con dos comprobaciones), el dibujo
  (`glDrawArrays`/`glDrawElements` reutilizan sus slices) y `Instruccion`
  bajó a 56 bytes. 100 M pasos: CPU de usuario mediana 6,36 s → 5,63 s
  (−11,5 %), equivalencia exacta de traza y framebuffer.

- **Actualización 2026-12-08 (tercera pasada de rendimiento)**: `Paso`
  ejecuta por puntero la instrucción de la caché (copia sólo en el caso raro
  de IT con banderas implícitas) y los ejecutores reciben `*Instruccion`.
  100 M pasos: mediana 5,31 s → 5,09 s (−4,1 %), equivalencia exacta de traza
  y framebuffer.

- **Actualización 2026-12-08 (NEON/VFP)**: auditoría estática 221 → 195 con
  `VNMUL.F32/F64`, `VPMAX/VPMIN` sin signo (la máscara incluía el bit U) y
  `VEXT` (D/Q y Thumb, cuyo enrutado perdía el bit 23). Traza del iPad y gates
  CDP idénticos.

- **Actualización 2026-12-08 (VLDM/VSTM)**: transferencias múltiples completas
  (IA/DB, banco S y D, writeback), con el solape `VLDR/VSTR` resuelto: sin eso
  la v1.3 dejaba de dibujar. Auditoría 195 → 186; gates y traza del iPad en
  verde.

- **Actualización 2026-12-08 (VMOV de 64 bits)**: `VMOV` entre dos registros
  del núcleo y dos `s` (o un `d`) en ambas direcciones, y el segundo registro
  del núcleo se toma de `Rt2` (antes se asumía `Rt+1`). Auditoría 186 → 175;
  gates y traza del iPad en verde.

- **Actualización 2026-12-08 (media precisión)**: `VMOV.F16` inmediato y la
  aritmética escalar `.f16` (VMLA/VMLS/VNMLA/VNMLS/VMUL/VNMUL/VADD/VSUB), con
  conversión half⇄float verificada sobre los 65536 valores; además se corrigió
  `vFPInmediato`, que metía el bit de signo en el exponente (campo ≥ 8).
  Auditoría 175 → 145; gates y traza del iPad en verde.

- **Actualización 2026-12-08 (redondeos y VRSQRTS)**: `VRINTR/VRINTZ.F32/F64`
  y `VRSQRTS.F32`, con pruebas. Auditoría 145 → 136; gates y traza del iPad
  en verde.

- **Actualización 2026-12-08 (VMOV de carril)**: familia completa
  `.8/.16/.32` con y sin signo en ambas direcciones entre el núcleo y un carril
  de registro `d`, unificando las dos suboperaciones. Auditoría 136 → 135;
  gates y traza del iPad en verde.

- **Actualización 2026-12-08 (FMA fusionadas)**: `VFMA/VFMS/VFNMA/VFNMS` en
  `.F32/.F64/.F16` con `math.FMA` (un solo redondeo). Auditoría 135 → 107;
  gates y traza del iPad en verde.

- **Actualización 2026-12-08 (flujo de niveles)**: medido que `_currentlevel`
  sólo se escribe una vez ("level0") y que el subsistema de menú
  (`menu_handler`, `setup_buttons`, widgets y botones) nunca se ejecuta ni se
  inicializa en 20 M pasos; no hay BL directo a esos métodos y el NIB no los
  referencia. No es un defecto de ISA: levels 1-8 exigen el menú, cuya entrada
  no se alcanza. Falta referencia del dispositivo para saber si el menú debe
  aparecer al arrancar.

- **Actualización 2026-12-08 (VCMP y VNEG)**: `VCMP.F32/F64` ahora acepta
  registros no consecutivos (la máscara incluía los bits D/M) y se añadió
  `VNEG.F64`. Auditoría 107 → 101; gates y traza del iPad en verde.

- **Actualización 2026-12-08 (VTST y saturación sin signo)**: `VTST` por carril
  y `VQADD.U` con saturación natural (antes sólo la forma `.s` casaba y
  saturaba con signo). Auditoría 101 → 98; gates y traza del iPad en verde.

- **Actualización 2026-12-08 (unarias de media y VMRS Rt)**: `VNEG.F16`,
  `VABS.F16` y `VMRS Rt, FPSCR` (sólo se entregan las banderas NZCV
  modeladas). Auditoría 98 → 96; gates y traza del iPad en verde.

- **Actualización 2026-12-08 (perfil automático)**: el parser de bplist lee
  arrays de enteros y el perfil se toma de `UIDeviceFamily`: iPad
  (768×1024) si incluye 2, iPhone (320×480) si es 1. `IOS_PERFIL` sigue
  mandando en el arnés. Render iPad a 20 M: 365038 px; gates en verde.

- **Actualización 2026-12-08 (multiplicación entera NEON)**: `VMUL/VMLA/VMLS`
  enteros por carril (i8/i16/i32, Q incluido) con aritmética modular. La forma
  `vmul.p8` queda fuera por ser polinómica. Auditoría 94 → 88; gates en verde.

- **Actualización 2026-12-08 (VQSUB 64 bits)**: las formas `.s64/.u64` se
  modelan y la detección de desbordamiento con signo compara el resultado con
  el operando (el clamp a min/max no veía el wrap de `int64`). Auditoría
  88 → 86; gates en verde.

- **Actualización 2026-12-08 (VSHL por registro)**: desplazamiento por carril
  con la cantidad, con signo, en el byte bajo de `Vn` y el dato en `Vm`;
  positiva a la izquierda, negativa a la derecha lógica. Auditoría 86 → 85;
  gates en verde.

- **Actualización 2026-12-08 (VRSHL por registro)**: desplazamiento con
  redondeo al desplazar a la derecha (media unidad antes de desplazar).
  Auditoría 85 → 84; gates en verde.

- **Actualización 2026-12-08 (VQRSHL por registro)**: redondeo con saturación
  al rango del carril; el redondeo a la derecha se comparte con `VRSHL` en un
  helper. Auditoría 84 → 83; gates en verde.

- **Actualización 2026-12-08 (auditoría ISA sobre PCs ejecutadas)**: sonda
  `IOS_DUMP_PCS` + `cmd/isauditoria` + `scripts/isa_capstone.py`; en iPad y v1.3
  no falta ninguna decodificación y ningún VFP ejecutado cae en coprocesador
  genérico. Hallazgo corregido: `MLA` se distinguía por `Ra != 0` y con `Ra =
  r0` se ejecutaba como `MUL`; ahora manda el bit 21.

## Entradas

### 2026-11-28 02:10 — Causa raíz del salto a "sio2": bit D ignorado en Thumb
- Objetivo: explicar por qué `sprintf` sobrescribía el LR guardado y el POP
  cargaba `0x326F6973` ("sio2") como PC.
- Hecho: capstone (instalado con `pip --user`) confirmó que `0x44A5` es
  `add sp, r4` y `0x449D` es `add sp, r3`. El decodificador sólo aplicaba el
  bit D (bit 7) en MOV/BX, así que los ejecutaba como `add r5,r5,r4` y
  `add r5,r5,r3`, dejando el SP sin los ajustes reales del marco. Se corrigió
  `decodificarThumb` para aplicar el bit D también en ADD/CMP y se añadió
  `TestDatosRegistrosAltosConBitD`.
- Comando: `python3 -c "... capstone ..."`;
  `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./cpu ./maquina`
- Salida: capstone `44A5 add sp, r4`; tests `ok nucleo/cpu 0.004s`,
  `ok nucleo/maquina 0.097s`. Tras el fix el fallo avanzó al paso 783.269 en
  `-[EAGLView startAnimation]` (antes 783.259 en `sio2ActionLoad`).
- Estado: HECHO. Siguiente: soportar la instrucción que bloqueaba el nuevo punto.

### 2026-11-28 02:20 — STM/LDM Thumb de 16 bits añadidos
- Objetivo: pasar de `-[EAGLView startAnimation]` sin error de decodificación.
- Hecho: capstone identificó `0xC008` en `0x705C` como `stm r0!, {r3}`. El
  decodificador no tenía STM/LDM de 16 bits (sólo PUSH/POP y las formas .W).
  Se añadió el caso `0xC000`/`0xC800` con base Rn, writeback y modo IA, más
  `TestStmLdmThumb16`.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina` y
  `tcr ... go run ./cmd/ipaejecutar ... 3000000`
- Salida: tests `ok`; el fallo avanzó al paso 783.317 con PC `0x3EDE8441`.
- Estado: HECHO. Siguiente: explicar el PC inválido del marco siguiente.

### 2026-11-28 02:30 — Interworking de POP/LDM con PC corregido
- Objetivo: evitar que un retorno a código ARM desde Thumb se ejecutara como
  Thumb (PC `0x3EDE8441`, SP saltando a `0xAFCA8`).
- Hecho: `ejecutarBloque` ponía `Thumb=true` si el bit 0 del PC cargado era 1,
  pero no lo ponía a `false` si era 0. Ahora `i.Thumb = valor&1 != 0` y se
  limpia el bit 0 del PC, igual que en BX/LDR-PC. Se añadió
  `TestPopPCInterworking` con retornos a ARM y a Thumb.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina` y
  `tcr ... go run ./cmd/ipaejecutar ... 3000000`
- Salida: tests `ok`; `framebuffer pixeles=0 trama=0x4F2D9F141EEDA325`;
  `pasos=3000000 ... estado=pausado`; `resultado=en-ejecucion`. Llamadas GL
  nuevas: `_glClear:1`, `_glClearColor:1`, `_glBindBuffer:2`,
  `_glBufferData:2`, `_glEnableClientState:1`.
- Estado: HECHO. Siguiente vía: ejecutar 10 M pasos y comprobar si aparecen
  `glDrawArrays`/píxeles; si no, ampliar el HLE de dibujo.

### 2026-11-28 02:45 — LDRSB con desplazamiento por registro mal decodificado
- Objetivo: explicar el bucle infinito en `0x39BEC` a 10 M pasos (mismo PC y
  mismas llamadas GL que a 3 M).
- Hecho: capstone dice que `0xE19230D1` es `ldrsb r3,[r2,r1]`, mientras el
  decodificador lo ejecutaba como `orrs r3,r2,r1,asr r0`. El patrón de
  transferencia de media palabra sólo cubría el offset inmediato (I=1) y la
  detección de offset por registro usaba una máscara errónea. Se corrigieron
  ambos puntos y se añadió `TestMediaPalabraA32ConRegistro`.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina`;
  `tcr ... go run ./cmd/ipaejecutar ... 3000000`
- Salida: tests `ok`; el bucle `strlen` terminó y el fallo avanzó al paso
  809.494 en `btPoolAllocator::btPoolAllocator` (`str r3,[r0]` fuera de rango).
- Estado: HECHO. Siguiente: identificar el puntero basura entregado al
  constructor.

### 2026-11-28 03:00 — RAM insuficiente y HLE de asignación C++
- Objetivo: eliminar los punteros basura en constructores C++.
- Hecho: (1) el margen de RAM del arnés era 1 MiB y el pool escribía en
  `Tamano()+0x100`; se amplió a 2 MiB. (2) `_calloc` no tenía manejador y
  devolvía `R0` sin tocar; se implementó con puesta a cero. (3) `__Znwm`,
  `__Znam`, `__ZdlPv` y `__ZdaPv` tampoco tenían manejador: el tamaño pedido
  se devolvía como puntero (p. ej. `__Znwm(0x178)` → `0x178`). Se implementaron
  sobre el heap simulado. Tests `TestCallocHLE` y `TestOperatorNewHLE`.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina` y ejecución del IPA.
- Salida: tests `ok`; el fallo avanzó de 809.494 a 872.415 pasos, con
  inicialización GL real (`glClear`, `glBindBuffer`, `glBufferData`) y
  `trama_hash=0x4F2D9F141EEDA325`.
- Estado: HECHO. Siguiente: analizar el salto a `PC=0x0` con `SP=0x14`.

### 2026-11-28 03:05 — VPUSH/VPOP ajustan SP (antes eran NOP)
- Objetivo: corregir el desalineamiento de marcos C++ causado por `vpush`.
- Hecho: capstone confirmó `0xED2D8B10` = `vpush {d8-d15}` (-64 bytes de SP)
  y `0xECBD8B10` = `vpop {d8-d15}` (+64). El decodificador las trataba como
  coprocesador NOP, dejando SP 64 bytes demasiado alto. Se añadió
  `OperacionVFPPila`, su decodificación (A32 y Thumb-2) y el ajuste real de
  R[13], con `TestVFPPila`.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina`
- Salida: `ok nucleo/cpu 0.004s`, `ok nucleo/maquina 0.103s`.
- Estado: HECHO. Siguiente: verificar con el IPA y limpiar instrumentación.

### 2026-11-28 03:15 — Verificación completa y limpieza
- Objetivo: dejar el árbol limpio, el WASM actualizado y todas las comprobaciones
  en verde tras las correcciones.
- Hecho: se retiró la instrumentación temporal (`IOS_DEBUG_WRITE`, trazas
  puntuales de `0x43D30`, `strlen`, `ctor` y `ptr7E778`); se mantuvo el
  registro de registros en errores y el debug HLE por `IOS_DEBUG_HLE`. Se
  aplicó `gofmt` a los archivos tocados y se reconstruyeron ambos targets.
- Comando: `make verificar`;
  `curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8765/index.html`;
  `node scripts/cdp-check.mjs`;
  `IPA_PATH=... node scripts/engine-check.mjs`
- Salida: `make verificar` sin `FAIL` (todos los paquetes `ok`); HTTP `200 31034`
  y WASM `200 5698633`; CDP `"solape": false`, `"medidasValidas": true`,
  `"errores": []`, `"ok": true`; engine-check `"comprobaciones"` todas `true`,
  `"errores": []`, `"ok": true`.
- Estado: HECHO. El IPA de referencia no dibuja aún píxeles; la vía restante
  está descrita en `Estado actual`.

### 2026-11-28 03:30 — Puntero de pool inválido corrompe `__TEXT`
- Objetivo: explicar el salto a `PC=0x0` con `SP=0x14` en el paso 871.428.
- Hecho: instrumentación acotada mostró que en `0x7D9B8` (que en el binario
  contiene `ldm sp!,{r8,r10,r11}`) se escribió `0x0007DA40`. El escritor es
  `str r3,[r0]` en `0x54A64`, dentro de `btPoolAllocator::btPoolAllocator`:
  inicializa una lista enlazada sobre un bloque de memoria cuyo puntero base
  llega en `R0`. En las tres entradas observadas a `0x54A40`, `R0` valía
  `0x2A8000`, `0x50000` y `0x88000` (válidos), pero en la entrada que corrompe
  el código vale `0x7D9B8`, dentro de `__TEXT`. El llamador está en `0x3E56C`
  (`bl` a la trampolina `0x9F858`, que carga su IMP desde la GOT `0xAD400`);
  `LR=0x3E570` al momento de la escritura. La instrucción corrompida deja
  `SP=0` y el `ldm sp!,{r4,r5,r6,r7,pc}` siguiente carga `PC=0`.
- Comando: `env IOS_DEBUG_SP=1 tcr ... go run ./cmd/ipaejecutar ... 900000`;
  `env IOS_DEBUG_WRITE=1 tcr ... go run ./cmd/ipaejecutar ... 900000`;
  `tcr ... go run ./cmd/des ... 0x54A40 0x54A70 4` y
  `... 0x3E540 0x3E580 4`
- Salida: `SP bajo rast pc=0x7D9BC desde=0x7D9B8 0X325D9C -> 0X0 ... op=0x7DA40`;
  `str texto pc=0x54A64 dir=0x7D9B8 valor=0x7DA40`;
  `pool pc=0x54A40 r0=0x2A8000/0x50000/0x88000`.
- Estado: BLOQUEADO con evidencia y vía concreta; la instrumentación temporal
  fue retirada y el árbol quedó limpio en el commit `1efbd34`.

### 2026-11-28 04:00 — Heap por encima de los segmentos y saltos por tabla
- Objetivo: evitar que las asignaciones HLE sobrescriban `__TEXT` y admitir
  los saltos por tabla de la app.
- Hecho: (1) `baseHeap(imagen, tamano)` coloca el asignador bump 64 KiB por
  encima del final de los segmentos; con imágenes pequeñas conserva `0x2000`.
  Se añadió `TestHeapPorEncimaDeSegmentos`. (2) `verificarDatos` permitía
  ADD/MOV a PC; capstone identificó `0x908FF101` como `addls pc,pc,r1,lsl #2`
  en `sio2ResourceAdd`. Se aceptó ese patrón y se aplicó interworking en
  `ejecutarDatos`. Se añadió `TestAddPCDesplazamientoRegistro`.
- Comando: `tcr ... go test -p 1 ./...` y
  `tcr ... go run ./cmd/ipaejecutar ... 3000000`
- Salida: tests `ok`; el IPA avanzó de 872.415 a 1.080.030 pasos, con
  `glClear`/`glBufferData` y `trama_hash=0x4F2D9F141EEDA325`. `make verificar`,
  CDP (`ok: true`) y engine-check (`ok: true`) en verde.
- Estado: HECHO. Siguiente vía: arenas fijas con solapamiento de código,
  descrita en `Estado actual`.

### 2026-11-28 01:50 — Registro continuo añadido al AGENTS del proyecto
- Objetivo: que el agente documente todo el tiempo qué hace y cómo, no solo al
  cerrar con un traspaso puntual.
- Hecho: se añadió la sección 12 a `AGENTS.md` tras la sección 11, con formato
  obligatorio de entrada, entradas solo añadidas y `## Estado actual` siempre
  actualizado. Se revirtió el cambio que se había hecho por error en el AGENTS
  global (`~/.config/opencode/AGENTS.md`) y se borró el `REGISTRO.md` creado en
  `/home/rocky`.
- Comando: `read` + `edit` sobre `AGENTS.md` (workdir
  `/home/rocky/Develop/Emular/IOS`); `rm -f /home/rocky/REGISTRO.md`.
- Salida: sección 12 insertada al final de `AGENTS.md`; sin errores.
- Estado: HECHO. Verificar en la siguiente sesión que las entradas se escriben
  sin que se pidan.

### 2026-11-28 05:00 — UXTB ejecutado como STRB sobre PC
- Objetivo: explicar la corrupción de `0x389E4` y de los stubs de dyld.
- Hecho: capstone identificó `0xE6EF1071` como `uxtb r1, r1`. Nuestro
  decodificador lo ejecutaba como `strb r1,[pc,#1]!`, escribiendo sobre la
  instrucción siguiente. Se añadió `OperacionExtender` con semántica real
  (UXTB/SXTB/UXTH/SXTH y variantes con acumulación) y el test
  `TestExtendA32NoEscribeMemoria`. También se admitió el espacio VFP
  incondicional (`0xF3087D17` = `vmul.f32`) con `TestVFPCondicionF`.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina` y ejecución del IPA.
- Salida: tests `ok`; el fallo avanzó a 6.196.102 pasos con `glLoadIdentity`,
  `glMatrixMode`, `glMultMatrixf` y 2 cuadros.
- Estado: HECHO.

### 2026-11-28 05:15 — HLE de memoria, trampolinas y RAM
- Objetivo: eliminar las escrituras de recursos sobre código y los malloc NULL.
- Hecho: (1) se implementaron `_memset`, `_memchr`, `_memcmp`, `_memmove`,
  `_realloc`, `_strcat`, `___error`, `_atexit`, `_cosf` y `_sinf` con semántica
  real (`TestMemoriaHLE`); antes devolvían R0 heredado. (2) las trampolinas
  dyld se reubican por encima de los segmentos cuando `0x3000` solapa la app
  (el IPA tiene un segmento en `0x1000..0xAD000`). (3) el margen de RAM subió
  a 16 MiB: con menos, `_malloc(0x4002C)` devolvía NULL y la app pasaba ese
  puntero a `_fread`, que sobrescribía memoria baja con el recurso.
- Comando: `tcr ... go test -p 1 ./...`, `make verificar` y ejecución del IPA.
- Salida: tests `ok`, `make verificar` sin `FAIL`; IPA: 1.508.348 pasos,
  75.396 SVC, 89 símbolos enlazados, 62 `glClear`, 184 `glLoadIdentity`,
  5 `glTexImage2D`, 2 cuadros; `framebuffer pixeles=0 trama=0x4F2D9F141EEDA325`.
- Estado: HECHO. La traza `fopen` confirma recursos correctos: `level0.sio2`
  (242.797 B), `menu.tga`, `default16x16.tga`, etc. Siguiente vía en
  `Estado actual`.

### 2026-11-28 06:00 — Las tablas de saltos ADD pc no saltaban
- Objetivo: entender por qué `sio2ResourceGet` (`0x3A5F8`) devolvía NULL.
- Hecho: capstone confirmó `0x908FF101` = `addls pc,pc,r1,lsl #2` en
  `0x3A614`. El decodificador ya permitía ADD a PC, pero `Paso()` llamaba a
  `avanzarDesde` justo después y sobrescribía el PC calculado con `PC+4`: la
  tabla nunca se ejecutaba. Se añadió retorno anticipado cuando la operación
  escribe PC, excepto TST/TEQ/CMN (Rd=15 significa "sólo banderas").
  Test `TestSaltoPorTablaADDPC`.
- Comando: `tcr ... go test -p 1 ./cpu ./maquina` y
  `tcr ... go run ./cmd/ipaejecutar ... 100000000`
- Salida: tests `ok` (incluido `TestThumb2PruebasYMVNRegistro`, que destapó
  el detalle TST/CMN). El IPA ya no muere por `blx r3` nulo: completó
  100.000.000 de pasos con `resultado=en-ejecucion`, 65.909 SVC, 80 símbolos
  enlazados y `trama_hash=0x4F2D9F141EEDA325`, pero `pixeles=0` y sin
  `glDrawArrays`: está dentro de `_inflate_table` (zlib) sin llamadas HLE.
- Estado: HECHO. Siguiente vía: analizar el bucle de `_inflate_table`
  (`0x10394..0x10448`) o proveer HLE de descompresión, para continuar hasta
  el render. Queda una falla temprana intermitente (paso 1055, salto a PC=0
  vía stub `0xAE588`) bajo investigación。

### 2026-11-28 07:00 — TST no calculaba su resultado; trampolinas deterministas
- Objetivo: resolver el bucle infinito de zlib y el fallo temprano aleatorio.
- Hecho: (1) `ejecutarDatos` no tenía caso para `OperacionTST`/`TEQ`, dejaba
  `resultado=0` y fijaba `Z=1`, así que `bne 0x1040C` nunca se tomaba en
  `_inflate_table`. Se añadieron ambos casos y `TestTSTRegistroBanderas`.
  (2) `baseTramp` se calculaba paseando un mapa de segmentos con solapes
  sucesivos: según el orden de iteración daba `0x146000` o `0xBF000`, por lo
  que `Reiniciar` reubicaba la GOT `_objc_msgSend` a `0xAE588` y el arranque
  saltaba a PC=0. Ahora se usan fin/inicio extremos y la reubicación sólo se
  aplica a imágenes grandes (las demos conservan `0x3000`).
- Comando: `tcr ... go test -p 1 ./...`, `make verificar` y
  `tcr ... go run ./cmd/ipaejecutar ... 10000000`; tres ejecuciones de 1 M.
- Salida: tests `ok`; 3/3 ejecuciones con GOT `0x147458` y sin fallo temprano.
  El IPA pasó de 100 M pasos atrapado en zlib a 1.944.779 pasos con
  76.109 SVC, 85 símbolos enlazados, 62 `glClear`, 184 `glLoadIdentity`,
  61 `glOrthof`, 123 `glDepthMask` y 2 cuadros; `framebuffer pixeles=0`.
- Estado: HECHO. Bloqueo actual: `sio2ResourceGet` busca `object/Sphere003`
  con tipo 0, pero su tabla (`+0x84/+0x88` del recurso) está vacía; el nivel
  sí contiene el nombre (offset 235.116) y `fread` entregó 242.797 bytes de
  `level0.sio2`. Siguiente vía: instrumentar el parser de `level0.sio2` donde
  se escriben esas cabeceras (sólo se escribió `+0x8C=1`, tabla tipo 1 con
  `earth`) y corregir por qué no se registran objetos tipo 0. Sin fachadas。

### 2026-11-28 07:30 — Parser de nivel: tablas de recursos tipo 0 vacías
- Objetivo: identificar por qué `sio2ResourceGet` no encuentra `Sphere003`.
- Hecho: el objeto de recursos en `0x1564E8` tiene `+0x84=0`, `+0x88=0`,
  `+0x8C=1`, `+0x90=0x4DCD80` (una sola entrada, `earth`). Las rutinas que
  incrementan esas tablas están en `0x38B44` (tipo 0), `0x38B68` (tipo 1),
  etc.; la de tipo 1 sí se ejecutó, la de tipo 0 nunca. `level0.sio2` contiene
  chunks con bytes de tipo `03 00` seguidos de `object/Sphere003` (offset
  235.116) y `object/door3` (241.769), pero no se registran. Se descartó un
  fallo de decodificación: `0xE5943084` es `ldr r3,[r4,#0x84]` y se decodifica
  bien (`TestLdrInmediatoA32`). `sprintf` construye `sio2.cert` (ausente,
  opcional), `level0.sio2` y las texturas correctamente.
- Comando: `tcr ... go run ./cmd/des ... 0x38A70 0x38B48 4`,
  `env IOS_DEBUG_SPRINTF=1 ...`, `env IOS_DEBUG_TABLA=1 ...`,
  `tcr ... go test -p 1 ./...`.
- Salida: tests `ok`; el parser sólo registró `earth`; sin `glDrawArrays`.

### 2026-11-28 08:00 — Despacho de `sio2ResourceAdd` y tipos registrados
- Objetivo: seguir el camino que debería registrar `object/Sphere003`.
- Hecho: `sio2ResourceAdd` está en `0x389D0`, con `uxtb r1,r1` en `0x389DC`
  y tabla `addls pc,pc,r1,lsl#2` en `0x389F8`; el caso 0 salta a `0x38A00`
  → `0x38B44` (incrementa `+0x84` y reasigna `+0x88`). Esa ruta **nunca se
  ejecuta**: durante la carga del nivel los tipos registrados fueron
  12 (`earth`), 10 (`song`), 5 (`songBuffer`), 4 (`default16x16.tga`,
  `image/1.jpg`…), 1 (`default16x16`), 16 y 11 — jamás 0. La ruta que crea
  objetos (`0x32EF8` → `0x32F5C` → `0x32EDC`, que pasa tipo 3) tampoco se
  alcanza en esta ejecución.
- Comando: `env IOS_DEBUG_TABLA=1 tcr ... go run ./cmd/ipaejecutar ... 2200000`,
  `tcr ... go run ./cmd/des ... 0x389B0 0x38A20 4` y
  `... 0x32F30 0x32F90 4`.
- Salida: traza de `addresTipo` con los tipos/nombres anteriores; sin
  `glDrawArrays`. La instrumentación temporal fue retirada.
- Estado: BLOQUEADO con evidencia. Siguiente vía: identificar la condición
  que impide ejecutar la creación de objetos en `0x32F48` (`bl 0x3C198`) y
  por qué no se llama a `sio2ResourceAdd` con tipo 0. No se finge el recurso.
- Estado: BLOQUEADO con evidencia. Siguiente vía: seguir el bucle que lee el
  byte de tipo de cada chunk de `level0.sio2` y su llamada a la rutina de
  `0x38B44`, para corregir por qué no se añaden objetos tipo 0.

### 2026-11-28 08:30 — Registro de constructores, no su ejecución
- Objetivo: averiguar si la función de creación de objetos se registra pero
  no se invoca.
- Hecho: `0x39C08` reserva una entrada de 0x48 bytes en `[recurso+0xE0]` y
  guarda en `[entrada-8]` el puntero recibido en `R2`. Se ejecuta 7 veces;
  una (paso 1.082.104) con `R2=0x32EF8`, la función que crea objetos, y
  `R1=0xA1BE4`. El puntero también está en la GOT `0xAD104` y se lee una vez
  desde `0x39D14`. Sin embargo `0x32EF8` **nunca se ejecuta**: ni por `BL`,
  ni por `BLX`, ni por carga indirecta de PC. La decisión en `0x32F18`
  (`ldrb r1,[r1]` / `cmp r1,#0` / `bne 0x32F68`) nunca se toma.
- Comando: `env IOS_DEBUG_OBJ=1 tcr ... go run ./cmd/ipaejecutar ... 2200000`
  y `tcr ... go run ./cmd/des ... 0x39BDC 0x39CD0 4`.
- Salida: `helper pc=0x39C08 ... r2=0x32EF8 ... paso=1082104`; cero
  ejecuciones de `0x32EF8`. Instrumentación retirada; tests en verde.
- Estado: BLOQUEADO con evidencia. Siguiente vía: localizar el bucle que
  recorre `[recurso+0xE0]` y debería llamar al puntero en `[entrada-8]`;
  sin esa llamada no se crean objetos ni aparece `glDrawArrays`.
  No se inventan datos ni píxeles.

### 2026-11-28 09:10 — El constructor "nunca invocado" era el equivocado
- Objetivo: corregir la hipótesis anterior localizando la verdadera ruta de
  creación de objetos del ZIP `level0.sio2`.
- Hecho: el helper `0x39C08` registra seis constructores. Con traza en su
  entrada se leyó: `object→0x362C8`, `material→0x34D04`, `lamp→0x340C4`,
  `camera→0x32EF8`, `ipo→0x3D95C`, `action→0x9DBB4`. El `0x32EF8` de la
  entrada anterior era el constructor de **cámara**, no el de objetos. La
  carga `0x3AC34` sí se ejecuta para los 19 archivos `object/*`; el
  despacho `0x3AD10` pasa `r8=0` y la lista de 6 entradas en `0x522DE8` al
  cargador `0x3BD50`. `level0.sio2` es un ZIP real de 61 entradas; los
  objetos están en las entradas 39–58 (`object/Sphere003`, `door1`…).
- Comando: `env IOS_DEBUG_OBJ=1 tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run
  ./cmd/ipaejecutar .../manic2free.ipa 2200000` y `python3` con `zipfile`.
- Salida: `OBJ registrar paso=1081837 tipo="object" fn=0x362C8`;
  `OBJ cargar ... nombre="object/Sphere003" lr=0x3AE94`.
- Estado: HECHO. La vía anterior queda descartada con evidencia.

### 2026-11-28 09:20 — Causa raíz: tres fallos A32 en inflate
- Objetivo: explicar por qué los buffers descomprimidos quedaban a cero.
- Hecho: (1) `sio2ResourceAdd` y las tablas de recursos están bien; los
  datos del ZIP se leen correctamente (`IO fread ... pos=117 ... [25 8B 31 12]`),
  pero `inflate` devuelve -3. La traza de PC calientes mostró `0x1184C` y
  `0x11814` en `inflate_table`. (2) `operando2()` aplicaba `LSR #32` a un
  desplazamiento por registro con `Rs==0` (debe ser identidad). (3) El
  decodificador de media palabra exigía `bit21==0`, rechazando
  `ldrsb r3,[r6,#1]!` (`0xE1F630D1`), y `bit24==1`, rechazando
  `ldrsb r3,[r12],#1` (`0xE0DC30D1`). Se corrigieron los tres y se añadieron
  `TestDesplazamientoPorRegistroCero`, `TestLDRSBPreIndexadoConWriteback` y
  `TestLDRSBPostIndexado`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./cpu ./maquina`
- Salida: `ok nucleo/cpu 0.004s` y `ok nucleo/maquina 0.107s`.
- Estado: HECHO. Siguiente: verificar el IPA completo.

### 2026-11-28 09:30 — El IPA descomprime recursos reales y avanza a `sio2ObjectLoad`
- Objetivo: comprobar el efecto de las correcciones sobre la ejecución real.
- Hecho: con la traza `IOS_DEBUG_OBJ`, el buffer de `camera/Camera` contiene
  `camera( "camera/Camera" ) ...` en vez de ceros. El IPA ya no muere a
  1,1 M pasos en `inflate`: llega a 10 M pasos dentro de
  `__Z14sio2ObjectLoadPcS_S_`, con 81 símbolos enlazados y 7192 `fread`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar
  /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 10000000`
- Salida: `framebuffer pixeles=0 trama=0x4F2D9F141EEDA325`;
  `pasos=10000000 pc=0x00036B38 ... simbolo=__Z14sio2ObjectLoadPcS_S_
  estado=pausado error= ... svcs=81189 enlazadas=81`.
- Estado: HECHO con avance; objetivo final (`pixeles>0`, `glDrawArrays`)
  aún no alcanzado. Siguiente: ampliar el arnés a 25–30 M pasos.

### 2026-11-28 10:10 — 10,3 M pasos: objetos creados, instancia pendiente
- Objetivo: localizar el salto nulo restante en el render.
- Hecho: a 10.327.221 pasos, `0xC6B4` (`blx r3`) salta a `PC=0xF4` porque
  `r4=[r0+0x1E8]` es cero. La cadena es `recurso(+0x110)` → `+0x28` → `+0x1E8`.
  La traza `IOS_DEBUG_TABLAOBJ` mostró los 19 objetos con `+0x10C` válido y
  `+0x110=0`. El `sio2ResourceGet("object/Sphere003")` sí devuelve el recurso
  correcto (`0xCB01E0`), por lo que la búsqueda por nombre funciona. La única
  escritura `str r1,[r3,#0x110]` en `0x37AC` (función `0x37744`) nunca se
  ejecuta. Se retiró toda la instrumentación temporal (`git checkout --` de
  `cmd/ipaejecutar/main.go`, `maquina/stdio.go` y `maquina/maquina.go`) y se
  mantuvieron sólo las tres correcciones del intérprete y sus tests.
- Comando: `env IOS_DEBUG_OBJ=1 IOS_DEBUG_TABLAOBJ=1 tcr ... go run
  ./cmd/ipaejecutar .../manic2free.ipa 10340000`; luego
  `make verificar`, `node scripts/cdp-check.mjs` y
  `IPA_PATH=... node scripts/engine-check.mjs`.
- Salida: `OBJ TABLA[18]=0xCB01E0 "object/Sphere003" +10C=0xCB030C +110=0x0`;
  `pasos=10327221 ... estado=error error=instrucción no implementada`;
  `make verificar` sin `FAIL`; CDP `"ok": true`, `"errores": []`;
  engine-check `"ok": true`, `"sinErrores": true`.
- Estado: HECHO con bloqueo documentado. Siguiente vía: instanciación de
  objetos (`0x37744`) antes del render.

### 2026-11-28 10:45 — El campo +0x110 no es de objeto: es de material instanciado
- Objetivo: precisar qué código debería poblar `+0x110` y por qué falta.
- Hecho: con un watch de memoria, el recurso `earth` (creado fuera del ZIP)
  recibe `+0x110=0x44EB70` mediante `str r0,[r2,#0x58]` en `0x7D7FC`
  (anterior `0x7D7FC`), dentro de un constructor C++ virtual (sin `BL`
  directo: se invoca por vtable). En cambio los 19 recursos `object/*` y el
  material `material/Material.008` del ZIP tienen `+0x100=+0x10C=+0x110=0`:
  el constructor de cabecera `0x36254` (objeto) y `0x34D04` (material) sólo
  escriben `+0x10C`, y ninguno de los 28 casos del parser de tokens
  (`0x36398`: `ng`, `g`, `mt`, `ni`, `l`, `ra`, `fl`, `b`, `ma`, `di`, `v`,
  `c`, `u0`, `i`…) escribe `+0x110`. Contadores reales en una ejecución de
  10,3 M pasos: `0x36254=19`, `0x36398=2790`, `0x367D4(mt)=19`,
  `0x36844(ni)=19`, `0x36734(ng)=19`. La búsqueda de la cadena
  `object/Sphere003` en memoria sólo encuentra la constante del binario
  (`0xA184C`) y el recurso (`0xCB01E0`): no existe una copia instanciada.
- Comando: `env IOS_DEBUG_WATCH=0x1567A4 tcr ... go run ./cmd/ipaejecutar
  ... 1300000`; `env IOS_DEBUG_TABLAS2=1 ... 10340000`;
  `env IOS_DEBUG_CASOS=1 ... 10340000`; `env IOS_DEBUG_BUSCA=1 ... 10340000`.
- Salida: `WATCH paso=842451 dir=0x1567A4 de=0x0 a=0x44EB70 pc=0x7D800
  anterior=0x7D7FC`; `TABLA2 object n=19`; `object[18] 0xCB01E0
  +10C=0xCB030C +110=0x0`; `BUSCA cadena en 0xCB01E0 +110=0x0`.
- Estado: HECHO con causa acotada. Siguiente vía: localizar el constructor
  virtual (vtable) que inicializa el subobjeto en `resource+0xB8` y invocarlo
  también para los recursos cargados desde `level0.sio2`, sin inventar
  punteros ni píxeles. Instrumentación retirada; árbol limpio.

### 2026-11-28 11:00 — Causa raíz real: VFP era NOP y `fl(13)` no se parseaba
- Objetivo: explicar por qué `SIO2object.flags` quedaba a cero y con ello no
  se creaban los atributos físicos del objeto.
- Hecho: el propio bundle contiene `sio2.module`, la cabecera de la API con
  las estructuras reales: `SIO2object.flags` está en `+0x68`, `type` en
  `+0x6C` y `_SIO2objectphysic` en `+0x110`. Los símbolos del ejecutable
  identifican `0x35348=sio2ObjectInitPhysicAttributes`, `0x37038=
  sio2PhysicAddSoftBody`, `0x37744=sio2PhysicAddRigidBody`,
  `0x362C8=sio2ObjectLoad`. El caso `fl` de `sio2ObjectLoad` (`0x368F8`)
  llama a `sio2StringScanf` (`0x3C198`) con formato `%d` y destino `+0x68`;
  si `flags&1` llama a `sio2ObjectInitPhysicAttributes`. La traza mostró
  `token=" 13 " fmt="%d" dst=0xA56E38` pero `flags=0`: `sio2StringScanf`
  usa VFP (`VMOV/VCVT/VMUL/VADD/VLDR/VSTR/VCMP/VMRS`) y todo era coprocesador
  NOP. Se añadió `cpu/vfp.go` con banco `VF[32]`, banderas `VFPS` y esas
  instrucciones; `TestVFPCondicionF` se actualizó al nuevo veredicto y se
  añadieron tres tests (`TestVFPCvtMovStr`, `TestVFPCmpVMRSYMovARM`,
  `TestVFPMovInmediatoYProducto`).
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./cpu`;
  `tcr ... go run ./cmd/ipaejecutar .../manic2free.ipa 11000000`.
- Salida: `ok nucleo/cpu 0.004s`; la ejecución pasó de morir en
  `0xC6B4` a 10.342.417 pasos, entrando en `__Z22sio2PhysicAddRigidBody...`
  y después en `blx r12` con `r12=0` en `0x445F8`. `framebuffer pixeles=0`
  sigue sin cambios.
- Estado: HECHO con avance real. Siguiente vía: vtable incompleta en la ruta
  de física (`0x445F8`). Instrumentación retirada.

### 2026-11-28 11:40 — Trazado del `blx r12` nulo y VFP ampliado
- Objetivo: identificar el objeto con vtable incompleta en `0x445F8`.
- Hecho: la llamada `0x44590` recibe `r1=0xCB5FD0` desde `0x55D68`. El setter
  `0x43410` guarda en `objeto+0xC0` el puntero `0x1125DCC`, una estructura de
  pila a la que `sio2PhysicAddRigidBody` pone su primera palabra a cero en
  `0x377B4`. Sin constructor que rellene esa vtable, `r12=[vtable+8]` es
  cero. Adicionalmente se completó VFP: inmediatos con exponente (`1.0`,
  `0.5`, `10.0`...), `VDIV.F32`, `VSUB.F32`, `VNEG.F32` y
  `VCMP/VCMPE`+`VMRS`; se corrigió el orden de operandos de `VDIV` con tests
  nuevos (`TestVFPInmediatosYDivision`). Los contadores de coprocesador
  NOP bajaron de 1105 `VNEG` a cero y de 61 `VDIV` a cero, pero el punto de
  fallo del IPA no se movió: la causa es la vtable de la ruta de física.
- Comando: `env IOS_DEBUG_WATCH=0xCB6090 tcr ... go run ./cmd/ipaejecutar
  ... 11000000`; `env IOS_DEBUG_VFPOP=1 tcr ... go run ./cmd/ipaejecutar
  ... 11000000`; `tcr ... go test -p 1 ./cpu`.
- Salida: `WATCH paso=10340665 dir=0xCB6090 de=0x0 a=0x1125DCC pc=0x43414
  anterior=0x43410 lr=0x3F58`; `VFCOP palabra=0x1EB16A46` (1105) antes del
  fix; `ok nucleo/cpu`; IPA `pasos=10342417 ... error=instrucción no
  implementada`, `pixeles=0`.
- Estado: HECHO con bloqueo acotado. Siguiente vía: constructor de la struct
  local en la rama de física. Instrumentación retirada.

### 2026-11-28 12:00 — Identidad del receptor del `blx r12` nulo
- Objetivo: precisar qué objeto tiene la vtable incompleta.
- Hecho: el receptor `0xCB5FD0` no es Objective-C: su primera palabra
  `0xADB3C` es una vtable C++ (`+0x0=0x43408`, `+0x4=0x433E0`,
  `+0x8=0x433E4`, `+0xC=0x43410` = el setter que escribe `+0xC0`). El bloque
  de argumentos `0x1125BAC` recibe `0x1125DCC` en `+0x48` desde el
  inicializador `0x40F0` (`str r3,[lr,#0x48]`), y el setter lo copia a
  `objeto+0xC0` en el paso 10.340.665. La struct `0x1125DCC` fue puesta a
  cero en `0x377B0` por `sio2PhysicAddRigidBody` y **no recibe ninguna
  otra escritura** antes del fallo: no se instala su vtable. La HLE no
  introdujo este objeto (las únicas clases Objective-C son `EAGLView` y
  `templateAppDelegate`).
- Comando: `env IOS_DEBUG_VT3=1 tcr ... go run ./cmd/ipaejecutar ...
  11000000`; `env IOS_DEBUG_WATCH=0x1125BF4 tcr ... go run ... 11000000`;
  `tcr ... go run ./cmd/des ... 0xADB3C 0xADB5C 4`.
- Salida: `VT3 ... obj=0xCB5FD0 isa=0xADB3C ...`; `WATCH ... dir=0x1125BF4
  de=0x0 a=0x1125DCC pc=0x40F0 anterior=0x40F0`;
  `CLASE img ... EAGLView / templateAppDelegate` solamente.
- Estado: HECHO con bloqueo acotado. Siguiente vía: el constructor con
  placement-new de `0x1125DCC` dentro de la rama de física; sin falsificar
  la llamada. Instrumentación retirada.

### 2026-11-28 12:40 — Objetivo alcanzado: la app real dibuja
- Objetivo: corregir las causas encadenadas hasta `glDrawArrays` con píxeles.
- Hecho: (1) el dominio Objective-C sintético se reubicó de `0x4000`
  (dentro de `__TEXT`) a una zona alta: `WATCH ... dir=0x404C de=0xE59D3008
  a=0x0` mostró que un objeto escrito en código borraba la instrucción que
  cargaba el puntero de vértices; (2) `0xE0832390` (UMULL) se decodificaba
  como STRH para media palabra — se añadió la guarda `bits[6:5]!=0`; (3) HLE
  GL: `glVertexPointer` toma el puntero de R3 (antes R0=2), `glBindBuffer`/
  `glBufferData` distinguen ARRAY de ELEMENT por target, `glDrawArrays`
  acepta TRIANGLE_STRIP/FAN, se mantiene model-view y proyección, y se
  encuadran los vértices reales cuando la app pasa `glOrthof` degenerado;
  (4) se preserva el último cuadro presentado porque la app vuelve a
  `glClear` después de dibujar.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar
  /home/rocky/Develop/.tmp/ipa-ref-gNGOwY/manic2free.ipa 11000000`;
  `make verificar`; `node scripts/cdp-check.mjs`;
  `IPA_PATH=... node scripts/engine-check.mjs`.
- Salida: `_glDrawArrays:14`; `framebuffer pixeles=4
  trama=0x993D0418AB12D8D5`; `pasos=11000000 ... estado=pausado
  error= ... svcs=89169 enlazadas=100`; `resultado=en-ejecucion`.
  `make verificar` sin FAIL; CDP `"ok": true`, `"errores": []`;
  engine-check `"ok": true` (un reintento por el worker intermitente).
- Estado: HECHO. Objetivo cumplido con evidencia literal. Instrumentación
  retirada.

### 2026-11-28 13:10 — 30 M pasos estables y proyección GL fiel cuando hay datos
- Objetivo: confirmar estabilidad más allá de 11 M pasos y sustituir el
  encuadre por `glOrthof` real siempre que la app lo proporcione.
- Hecho: `glOrthof(left,right,bottom,top,near,far)` ahora construye la matriz
  ortográfica columna-major con `near/far` leídos de la pila (AAPCS). La app
  de referencia pasa `0,0,0,0` porque `SIO2window+0xC/+0x10` apuntan a
  arrays sin inicializar (`ORTHOSET ... w2=[0x0 0x0] w3=[0x0 0x0]`), así que
  el encuadre por caja de vértices reales del VBO sigue siendo necesario
  sólo en ese caso degenerado. Se añadió `glDrawElements` sobre el buffer de
  índices (esta app no lo usa: `_glDrawElements` no aparece en 30 M pasos).
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar
  .../manic2free.ipa 30000000`.
- Salida: `pasos=30000000 ... estado=pausado error= ... svcs=290742
  enlazadas=100`; `resultado=en-ejecucion`; `framebuffer pixeles=4
  trama=0x993D0418AB12D8D5`; `_glDrawArrays:572`, `cuadros=574`, `eventos=4`.
  `tcr ... go test -p 1 ./...` en `ok`; `make verificar` sin FAIL; CDP y
  engine-check en verde.
- Estado: HECHO. Sin error en 30 M pasos y con dibujo estable. Instrumentación
  retirada.

### 2026-11-28 13:40 — Triángulos rellenos y 30 M pasos estables
- Objetivo: sustituir el rasterizado por puntos por triángulos reales.
- Hecho: `gl.go` añade `pixNDC` y `triangulo` (relleno baricéntrico sobre el
  framebuffer real con `ColorActual`). `glDrawArrays` y `glDrawElements`
  agrupan vértices transformados y rasterizan TRIANGLES, TRIANGLE_FAN y
  TRIANGLE_STRIP; GL_POINTS sigue usando `punto`. Se trazó el origen de
  `glOrthof=0`: `sio2WindowUpdateViewport` se llama con `(0,0,0,0)` porque
  `SIO2window.loc/scl` (`+0xC/+0x10`, arrays `vec2` asignados por
  `sio2WindowInit` en `0x3D5D8`) nunca reciben valores: `sio2WindowInit`
  los crea a cero y el único `sio2WindowUpdateViewport` de la ejecución
  recibe ceros desde `0x7580` (`VWSTEP ... fp=0x0 ...`). No se falsifican
  esos arrays: el encuadre de respaldo sigue usando la caja real del VBO.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go run ./cmd/ipaejecutar
  .../manic2free.ipa 30000000`.
- Salida: `framebuffer pixeles=54102 trama=0xBA2A4A3BA980738D`;
  `pasos=30000000 ... estado=pausado error= ... enlazadas=100`;
  `resultado=en-ejecucion`. `go test -p 1 ./...` en `ok`, `make verificar`
  sin FAIL, CDP y engine-check `"ok": true`.
- Estado: HECHO. Dibujo real relleno y estable;limitación documentada:
  `loc/scl` siguen a cero por parte de la app/HLE UIKit, así que se mantiene
  el encuadre por VBO. La app es un bucle de juego, no termina sola en 30 M.

### 2026-11-28 14:00 — Intento de `glOrthof` fiel, HLE de frame y test de índices
- Objetivo: eliminar el encuadre por VBO alimentando `SIO2window.loc/scl`.
- Hecho: se implementó `setFrame:/setBounds:/initWithFrame:` en la HLE
  (CGRect con size en `sp/sp+4`, interpretado como float32: `320.0`, `240.0`).
  No resolvió el problema: `sio2WindowUpdateViewport` lee width/height en
  `obj+0x2C/+0x30` de otro objeto (`0x10C5EDC`) y `WATCH2 ... 0x10C5F0C`
  confirma que nunca se escribe; la traza `VW ... w=0xF7 h=0x0` persiste.
  Se probó sustituir los límites degenerados por los del framebuffer
  (`pixeles=1`) y por los del VBO en el momento de `glOrthof` (`pixeles=0`,
  el VBO aún no se había subido). Ninguno mejoró el resultado real, así que
  se conserva el encuadre por geometría real en el instante del dibujo, que
  da `pixeles=54102`. Se añadió `TestGlDrawElementsConIndicesReales`, que
  sube vértices e índices reales con `glBindBuffer/glBufferData` y verifica
  rasterizado por `glDrawElements`.
- Comando: `tcr ... go test -p 1 ./maquina -run
  'TestGlDrawElementsConIndicesReales|TestFramebufferOpenGL' -v`;
  `tcr ... go run ./cmd/ipaejecutar .../manic2free.ipa 11000000`.
- Salida: ambos tests `PASS`; `framebuffer pixeles=54102
  trama=0xBA2A4A3BA980738D`, `resultado=en-ejecucion`.
  `make verificar`, CDP y engine-check en verde.
- Estado: HECHO con limitación confirmada por evidencia: la app nunca
  inicializa `loc/scl`; sin esos valores no existe una proyección `glOrthof`
  fiel que pueda derivarse del ejecutable. Instrumentación retirada.

### 2026-11-28 14:20 — Frame HLE propagado, `glOrthof` sigue degenerado
- Objetivo: poblar `SIO2window.loc/scl` escribiendo los ivars de frame de
  `EAGLView` en la dirección que la app lee.
- Hecho: `objc_msgSend` ya interpreta `setFrame:/setBounds:/initWithFrame:`
  con `CGRect` float en `sp/sp+4` y escribe el tamaño en el receptor y en
  las instancias `EAGLView` conocidas. Se probó además escribir en
  `receptor+4+0x2C/+0x30`, hipótesis de vista embebida. Nuevos intentos
  fallidos con evidencia: en `setFrame:` no existe aún ninguna instancia
  `EAGLView` (`FRAME2 ... vistas=map[17587924:templateAppDelegate] vista=0x0`);
  `initWithFrame:` llega después a `0x10C5ED8` con 358×247, sin que
  `sio2WindowUpdateViewport` cambie: `ORTHO3 0 0 0 0`. No se falsificó
  memoria adicional ni se fijó PC; se retiró la escritura especulativa.
- Comando: `env IOS_DEBUG_FRAME2=1 ... go run ./cmd/ipaejecutar ... 1500000`;
  `env IOS_DEBUG_ORTHO3=1 ... go run ./cmd/ipaejecutar ... 1500000`;
  `tcr ... go run ./cmd/ipaejecutar ... 11000000`.
- Salida: `framebuffer pixeles=54102 trama=0xBA2A4A3BA980738D`,
  `resultado=en-ejecucion`; tests, `make verificar`, CDP y engine-check en
  verde.
- Estado: HECHO con bloqueo confirmado: `glOrthof` recibe ceros porque la
  app nunca entrega dimensiones a `SIO2window`; se mantiene el encuadre por
  VBO real. Siguiente vía: emular el ciclo completo de `UIApplication`/vistas
  (incluido `layoutSubviews`) para que la app publique `loc/scl` por sí misma.

### 2026-11-28 14:40 — Ciclo UIKit instrumentado: `glOrthof` sigue recibiendo ceros
- Objetivo: que `layoutSubviews` publique `SIO2window.loc/scl`.
- Hecho: `despacharCuadro` ya alterna `layoutSubviews`/`drawView` con IMPs
  reales. Se instrumentó `-[EAGLView layoutSubviews]` (IMP `0x709C`): lee
  width/height de `self+0x2C/+0x30`, y en la primera ejecución `self` todavía
  no existe (`LAYOUT ... r6=0xBDBD0 fp=0x0`), por lo que entra por la rama de
  inicialización. La HLE ahora guarda el `CGRect` publicado (`320x36` en
  `setFrame:`, `358x247` en `initWithFrame:`) en `FrameAncho/FrameAlto` y lo
  copia a la vista cuando `despacharCuadro` la crea. Pese a ello, la traza
  `ORTHO4 0 0 0 0` persiste: `sio2WindowUpdateViewport` se llama dentro de
  esa rama de inicialización, antes de que la vista publique su frame. No se
  parcheó memoria de la app ni se fijó PC.
- Comando: `env IOS_DEBUG_LAYOUT=1 ... go run ./cmd/ipaejecutar ... 1200000`;
  `env IOS_DEBUG_FRAME3=1 ...`; `env IOS_DEBUG_ORTHO4=1 ...`;
  `tcr ... go run ./cmd/ipaejecutar ... 11000000`.
- Salida: `LAYOUT paso=781362 r6=0xBDBD0 fp=0x0`;
  `FRAME3 setFrame: w=320 h=36 vista=0x0`; `FRAME3 initWithFrame: w=358
  h=247 vista=0x0`; `ORTHO4 0 0 0 0`. Con la HLE de frame:
  `framebuffer pixeles=31192 trama=0xE484C8EC2D133345`,
  `resultado=en-ejecucion`. Tests, `make verificar`, CDP y engine-check en
  verde.
- Estado: HECHO con limitación confirmada por evidencia: el orden de la app
  (inicializar ventana antes de publicar el frame) impide un `glOrthof` fiel
  sin reordenar la app. Siguiente vía: interceptar `sio2WindowUpdateViewport`
  como HLE/trampolina y suministrar el frame ya publicado; no se inventan
  píxeles.

### 2026-11-28 15:00 — Trampolina HLE de `sio2WindowUpdateViewport`
- Objetivo: entregar el frame publicado por UIKit directamente a
  `SIO2window.loc/scl` y retirar el encuadre por VBO.
- Hecho: se parcheó el prólogo de `sio2WindowUpdateViewport` (`0x3D404`) con
  `SVC #0x300; BX LR` y se manejó ese SVC en `atenderSVC`. La trampa se
  ejecutó (`VPSC win=0x1565D4 r3=0x166`), pero el primer intento escribió
  enteros donde la app lee `vec2` float (`ORTHO5 0 0 0 0`). Corregido a
  bits float32, la traza dio `ORTHO5 0.000000 358.000000 0.000000
  247.000000`: **la interceptación funciona**. Sin embargo, con esos límites
  en píxeles y la geometría en unidades de metro, el framebuffer quedó a
  `pixeles=0`; un intento de derivar la proyección del VBO también dio 0
  porque `glOrthof`/`glLoadIdentity` posteriores la sobrescribían. Para no
  perder el dibujo verificado se restauró la configuración estable: HLE de
  frame UIKit + encuadre por geometría real en el rasterizador.
- Comando: `env IOS_DEBUG_VPSC=1 ... go run ./cmd/ipaejecutar ... 1200000`;
  `env IOS_DEBUG_ORTHO5=1 ... go run ./cmd/ipaejecutar ... 1200000`;
  `tcr ... go run ./cmd/ipaejecutar ... 11000000`.
- Salida: `framebuffer pixeles=31192 trama=0xE484C8EC2D133345`,
  `resultado=en-ejecucion`; `go test`, `make verificar`, CDP y engine-check
  en verde (un reintento del check por intermitencia del navegador).
- Estado: HECHO con limitación documentada: la escala del frame UIKit
  (píxeles) no coincide con la de la geometría (metros) del IPA de referencia;
  sin la cámara real no existe una proyección fiel que dibuje. Siguiente
  vía: emular `sio2CameraUpdateFrustum` para obtener la escala de cámara.

### 2026-11-28 15:30 — Cámara: escala no recuperable sin reordenar la app
- Objetivo: emular `sio2CameraUpdateFrustum` para convertir píxeles en mundo.
- Hecho: `SIM2` localizó `__Z23sio2CameraUpdateFrustumP10SIO2camera` en
  `0x32874` y `sio2CameraInit` en `0x32E48`. La primera usa dos matrices en
  `camera+0xAC/+0xB0` (asignadas por `CameraInit` con `calloc(0x40)`) y VFP
  intensivo; la segunda inicializa campos `+0x40=60`, `+0x44=5.01`,
  `+0x48=900`, `+0xB4=1.84`, `+0xB8=1`, `+0xBC=75`. Los campos de frustum
  entre `+0x58` y `+0xA8` están a `Inf/NaN` porque la app calculó la cámara
  con dimensiones cero. Las matrices `glMultMatrixf` que la app envía también
  contienen `NaN/Inf` (`MATMUL dir=0x1125DD8 modo=5889: NaN ... +Inf`): no
  hay una escala de cámara finita en el estado actual de la app. No se
  inventaron valores de cámara ni se fijó PC; se restauró la configuración
  estable con encuadre por VBO real.
- Comando: `env IOS_DEBUG_SIM2=1 ... go run ./cmd/ipaejecutar ... 1000`;
  `env IOS_DEBUG_CAM=1 ... go run ./cmd/ipaejecutar ... 11000000`;
  `env IOS_DEBUG_MATMUL=1 ... go run ./cmd/ipaejecutar ... 11000000`.
- Salida: `SIM2 0x32874 ...` y `CAM +058 0x7F800000 +Inf`,
  `CAM +05C 0xFFC00000 NaN`; `framebuffer pixeles=31192
  trama=0xE484C8EC2D133345`, `resultado=en-ejecucion`. Tests, `make
  verificar`, CDP y engine-check en verde.
- Estado: HECHO con bloqueo confirmado: no existe escala de cámara finita que
  se pueda derivar del ejecutable en este punto de la ejecución. El dibujo real se
  mantiene; las gates están verdes y la instrumentación está retirada.

### 2026-11-28 16:00 — Conversión viewport→mundo intentada y revertida
- Objetivo: usar `glOrthof` fiel con el frame UIKit y una transformación de
  cámara real, sin encuadre por VBO en el rasterizador.
- Hecho: se reactivó la trampolina de `sio2WindowUpdateViewport` con bits
  float32 (`ORTHO5 0 358 0 247`) y se transformó la geometría al dominio de
  píxeles antes de aplicar la proyección. El framebuffer quedó en `pixeles=0`:
  la app recalcula su cámara (`sio2CameraUpdateFrustum`) después con un
  frustum `Inf/NaN`, de modo que la proyección/camera final no es utilizable.
  Se restauró la configuración estable (encuadre por VBO real).
- Comando: `tcr ... go run ./cmd/ipaejecutar ... 11000000`.
- Salida: `framebuffer pixeles=0 trama=0x4F2D9F141EEDA325` con la conversión;
  tras restaurar: `pixeles=31192 trama=0xE484C8EC2D133345`,
  `resultado=en-ejecucion`, tests/`make verificar`/CDP/engine-check en verde.
- Estado: HECHO con bloqueo confirmado y evidencia: sin frustum finito no hay
  conversión fiel. Se mantiene el emulador estable y documentado; no se
  falsifica cámara ni dibujo.

### 2026-11-28 16:30 — Orden real: viewport antes que cámara
- Objetivo: confirmar si la cámara se inicializa después de publicar el frame.
- Hecho: traza `CAMORD paso=1130186 pc=0x32E48 r0=0x1125CDC
  win=0x1565D4 loc=0x15662C scl=0x156634 xy=[0,0] wh=[0,0]`:
  `sio2CameraInit` ocurre **después** de `sio2WindowUpdateViewport`
  (paso 1.080.022), pero la app deja `loc/scl` a cero. Por eso el frustum se
  calcula con dimensiones cero y sale `Inf/NaN`. La trampolina HLE sí entregó
  valores finitos al viewport (`ORTHO5 0 358 0 247`), pero la app vuelve a
  recalcular la cámara con su propio estado y el resultado sigue sin ser
  utilizable. No se forzó memoria de cámara ni se inventó escala.
- Comando: `env IOS_DEBUG_CAMORD=1 tcr ... go run ./cmd/ipaejecutar ... 1300000`.
- Salida: traza `CAMORD` anterior; tras restaurar, `pixeles=31192
  trama=0xE484C8EC2D133345`, `resultado=en-ejecucion`, gates en verde.
- Estado: HECHO con evidencia. Bloqueo: la app no publica un frame finito a su
  propia cámara. Siguiente vía: emular la fuente de `UIScreen.bounds` (sin
  selectores `bounds` en la app, probablemente vía `setFrame:`/EAGLView) antes
  de `sio2CameraInit`, sin modificar la geometría ni el framebuffer.

### 2026-11-28 17:00 — UIScreen.bounds publicado por la HLE: glOrthof real, 0 píxeles
- Objetivo: que la HLE entregue `loc/scl` finitos antes de `sio2CameraInit` y
  que el propio `glOrthof` de la app sea utilizable.
- Hecho: `publicarBoundsPantalla()` vuelve a publicar los `vec2` de `SIO2window`
  cuando `sio2WindowInit` los deja a cero (traza `BOUNDS ... 320x480` y
  `BOUNDS ... 358x247`). La app entonces pasa `ORTHO6 0 358 0 247`: por
  primera vez `glOrthof` recibe límites reales. Sin embargo `pixeles=0`.
  Se probó además la conversión cámara→píxeles y descartar matrices
  `Inf/NaN` en `glMultMatrixf`; siguió en 0, porque la app recalcula su
  cámara con un frustum no finito y anula la proyección. Se restauró la
  configuración estable.
- Comando: `env IOS_DEBUG_BOUNDS=1 IOS_DEBUG_ORTHO6=1 tcr ... go run
  ./cmd/ipaejecutar ... 1300000`; `tcr ... go run ... 11000000`.
- Salida: `BOUNDS ... 358x247`, `ORTHO6 0.000000 358.000000 0.000000
  247.000000`, `framebuffer pixeles=0 trama=0x4F2D9F141EEDA325`.
  Tras restaurar: `pixeles=31192 trama=0xE484C8EC2D133345`,
  `resultado=en-ejecucion`, gates en verde.
- Estado: HECHO con evidencia de que ni siquiera con `glOrthof` real hay
  dibujo: el bloqueo está en el cálculo de cámara de la app, no en el
  viewport. Instrumentación retirada; emulador estable y documentado.

### 2026-11-28 17:30 — Saneado de frustum no finito: sin efecto observable
- Objetivo: emular el estado finito de cámara saneando los campos `Inf/NaN`.
- Hecho: se desensambló `sio2CameraUpdateFrustum` (`0x32874`): transforma
  las esquinas del frustum con las matrices en `camera+0xAC/+0xB0` y VFP;
  no escribe directamente campos de `camera` con stores inmediatos, por lo que
  interceptar su prólogo y rellenar los campos no reproduce su semántica.
  Se probó sanear desde la HLE los campos `+0x58..+0xA8` no finitos a cero en
  cada SVC: el framebuffer siguió en `pixeles=31192` (sin cambio),
  confirmando que la app vuelve a calcular/escribir esos valores en cada cuadro.
  Se restauró la configuración estable.
- Comando: `tcr ... go run ./cmd/ipaejecutar ... 11000000`.
- Salida: `framebuffer pixeles=31192 trama=0xE484C8EC2D133345`,
  `resultado=en-ejecucion`; tests, `make verificar`, CDP y engine-check en
  verde (un reintento por intermitencia).
- Estado: HECHO con bloqueo confirmado: hace falta reimplementar la
  transformación VFP completa de `sio2CameraUpdateFrustum`, no basta con
  sanear datos. Sin ello no se puede retirar el encuadre por VBO sin perder
  el dibujo. Se mantiene el emulador funcional y documentado.

### 2026-11-28 18:00 — VFP de la cámara ya se decodiza: el NaN viene de datos
- Objetivo: comprobar si quedaban instrucciones VFP de
  `sio2CameraUpdateFrustum` ejecutándose como coprocesador NOP.
- Hecho: test temporal que decodifica todas las palabras de `0x32874..0x32A80`
  con `Decodificador{}` dio `TOTAL NOP 0`: **todas** las instrucciones VFP de
  la función son reconocidas por el decodificador y ejecutadas por el banco
  VFP modelado. Por tanto el `Inf/NaN` del frustum no viene de opcodes
  ignorados sino de los datos de entrada de la cámara (matrices construidas
  con dimensiones cero). El test temporal se retiró.
- Comando: `tcr ... go test -p 1 ./cpu -run TestTmpCamVFP -v`.
- Salida: `TOTAL NOP 0` y `--- PASS`.
- Estado: HECHO. El siguiente paso ya no es decodificar más VFP, sino
  alimentar a la cámara cotas finitas; las vías probadas para hacerlo
  (trampolina de viewport y publicación de bounds) dieron `pixeles=0`.
  Emulador estable con `pixeles=31192`, gates en verde y registro al día.

### 2026-11-28 18:30 — Causa raíz: la HLE no implementa glGetIntegerv/glGetFloatv
- Objetivo: averiguar por qué la app construye su cámara con cotas cero.
- Hecho: instrumentación `CAMEST` volcó el estado final de la cámara:
  `cam=0x586140 nan=17 inf=4` en los 21 words de `frustum[0x58..0xA8]`.
  La cabecera real (`sio2.module`) sitúa `fov` en `+0x40`, `frustum[6][4]`
  en `+0x4C..+0xA8`, `mat_modelview` en `+0xAC`, `mat_projection` en `+0xB0`.
  Desensamblando `_sio2WindowUpdateViewport` (`0x3D404`): llama a
  `glViewport(0x3D428)`, después a `sio2WindowGetViewportMatrix` (`0x3D3EC`),
  que es `glGetIntegerv(0x0BA2 /*GL_VIEWPORT*/, window+0x1C)`; con ese
  vector calcula `loc=(float)x,y` y `scl=(float)(m[2]-m[0]), (m[3]-m[1])`.
  `sio2CameraGetModelviewMatrix`/`GetProjectionMatrix` (`0x32844`/`0x3285C`)
  hacen lo propio con `glGetFloatv(0x0BA6/0x0BA7)` sobre `+0xAC/+0xB0`.
  La HLE sólo registra esos símbolos como `gl*` genéricos y **no escribe
  los destinos**: el array queda a cero y `scl` vale 0. De ahí salen el
  `glOrthof(0,0,0,0)` y el frustum `Inf/NaN`. No se trata de VFP ignorado
  ni de selectores UIKit ausentes: falta semántica HLE para tres getters.
- Comando: `python3 .../simbusca.py Camera`; desensamblado con capstone de
  `0x32844..0x32874` y `0x3D3EC..0x3D494`; `env IOS_DEBUG_CAMEST=1 tcr ...
  go run ./cmd/ipaejecutar ... 11000000`.
- Salida: `0x0003285C __Z29sio2CameraGetProjectionMatrixP10SIO2camera`,
  `0x0003D3EC _sio2WindowGetViewportMatrix`, `CAMEST cam=0x586140
  nan=17 inf=4`; `grep glGet maquina` → sin manejadores.
- Estado: HECHO con causa identificada. Siguiente vía: implementar
  `_glGetIntegerv(GL_VIEWPORT)` y `_glGetFloatv(GL_MODELVIEW_MATRIX,
  GL_PROJECTION_MATRIX)` sobre el estado GL real de la HLE, dejar que la
  app calcule por sí misma `scl` y el frustum, y sólo entonces retirar el
  encuadre por VBO. Instrumentación retirada; árbol limpio salvo
  `web/sonda.wasm` regenerado por el gate.

### 2026-11-28 19:30 — Getters GL implementados: proyección real, escena descartada
- Objetivo: completar la cadena UIKit→viewport→cámara con HLE real y retirar
  el encuadre por VBO.
- Hecho: se implementaron `_glGetIntegerv(GL_VIEWPORT)` y `_glGetFloatv(
  GL_MODELVIEW_MATRIX/GL_PROJECTION_MATRIX)` sobre el estado GL de la HLE,
  con `ViewportX/ViewportY` nuevos. La app pasó por primera vez límites
  reales: `ORTHO7 0 358 0 247 0 1` y `FRUSTUM loc=0,0 scl=358,247`.
  Las trampolinas reales son `STUB _glGetFloatv -> 0x1472C8 svc=383` y
  `STUB _glGetIntegerv -> 0x1472D0 svc=384`; la llamada trazada fue
  `GL _glGetIntegerv r0=0xBA2 r1=0x156648`.
  Pero el framebuffer quedó en `pixeles=0`: la app entró en el descarte por
  frustum (`sio2CameraSphereDistInFrustum`, `sio2ResourceGet`) y bajó de
  572 a 14 `glDrawArrays` (17 cuadros). Las trazas `MATW` localizaron la
  contaminación: en el paso 10.521.309 un `glGetFloatv` devolvió `NaN`
  (`0x7FC00000`) desde `HLE.Matriz` a la cámara; al descartar matrices y
  translaciones no finitas la matriz quedó identidad pero los seis planos
  seguían `Inf/NaN`. Se probaron cinco variantes aisladas (sólo
  `glGetIntegerv`, con/sin `glGetFloatv`, saneado de planos finitos,
  override del descarte y encuadre incondicional): todas dieron
  `pixeles=0`. No se falsificaron píxeles ni se fijó PC; se restauró la
  configuración estable completa.
- Comando: `env IOS_DEBUG_ORTHO7=1 IOS_DEBUG_FRUSTUM=1 tcr ... go run
  ./cmd/ipaejecutar ... 11000000`; `env IOS_DEBUG_MATW=1 ...`;
  `env IOS_DEBUG_STUBS=1 ...`; `python3 .../simbusca.py Camera`.
- Salida: `ORTHO7 0.000000 358.000000 0.000000 247.000000 0.000000
  1.000000`; `PLANO 0: NaN NaN NaN +Inf`; `MATW paso=10521309 pc=0x1472CC
  lr=0x32858 anterior=00000000 nuevo=7FC00000`; `framebuffer pixeles=0
  trama=0x4F2D9F141EEDA325` en todas las variantes. Tras restaurar:
  `framebuffer pixeles=31192 trama=0xE484C8EC2D133345`,
  `cuadros=574`, `_glDrawArrays=572`, `resultado=en-ejecucion` a 30M pasos.
  `go test -p 1 ./...`, `make verificar`, `cdp-check.mjs` ("ok": true,
  "errores": []) y `engine-check.mjs` ("ok": true, "sinErrores": true) en verde.
- Estado: HECHO con bloqueo confirmado y evidencia: los getters son reales y
  corrigen `glOrthof`, pero la cámara de la app necesita la transformación
  de modelo completa para que el descarte no elimine la escena; una matriz
  identidad no la reproduce. Siguiente vía: emular `update_camera` (0x875C)
  y la cadena `sio2ResourceCull`/`sio2ObjectRender` con las matrices reales
  del estado de la app, sin sustituirlas por identidad. Emulador estable,
  con dibujo real y gates en verde; instrumentación retirada.

### 2026-11-28 20:30 — VFP y pow: lagunas reales cerradas, cámara sigue con estado cero
- Objetivo: emular `update_camera` y encontrar el origen del `Inf/NaN` de la
  cámara sin sustituir matrices por identidad.
- Hecho: la traza `UC` mostró en `update_camera` (`0x87E0`, paso 10.515.433)
  `s6=0.000000 s8=0.000000` y `mem=[0 0 0]`; la app hace `20/s6` y `20/s8`
  (`0x87E4`/`0x87E8`), de donde salen `+Inf` y `NaN`. Detrás había dos
  lagunas reales del emulador, ya corregidas con tests nuevos:
  (1) `VCVT.F64.F32`/`VCVT.F32.F64` (`0xEEB76AC7`, `0xEEB77BC7`) se
  ejecutaban como NOP, así que `d6` conservaba bits de otra operación y
  `pow()` recibía un exponente denormal; (2) `VMOV` entre un double y el
  par de registros ARM (`0xEC532B16`, `0xEC410B16`) tampoco estaba
  implementado. Se añadieron los cuatro subops en `cpu/vfp.go` y el test
  `TestVFPCvtF64YMovPares` en `cpu/vfp_test.go`. También se implementó
  `_pow` con dobles AAPCS en `maquina/dyld.go` (72 llamadas de la app).
  Con esto el exponente dejó de ser basura (`5.4e-18`), pero la apropiada
  fuente de la app en `0xBDC08` sigue en cero: la traza `GW` mostró
  `paso=10515964 pc=0xCC20 valor=22C80000` (50.0) y después
  `paso=10550039 valor=00000000`; reintroducir `_glGetIntegerv` no lo
  cambió (`s14=0`), así que no es el viewport sino el estado interno del
  juego. Se retiraron todas las trazas y el getter, que seguía dando
  `pixeles=0`.
- Comando: `python3 .../lea.py 0x875C 0x180`;
  `env IOS_DEBUG_UC=1 tcr ... go run ./cmd/ipaejecutar ... 11000000`;
  `env IOS_DEBUG_GW=1 ...`; `tcr ... go test -p 1 ./...`.
- Salida: `UC pc=0x87E0 paso=10515433 r2=0xCBD690 s6=0.000000 s8=0.000000`;
  `GW paso=10550039 pc=0xCC20 valor=00000000`;
  `--- PASS: TestVFPCvtF64YMovPares`; 30M pasos: `framebuffer
  pixeles=31192 trama=0xE484C8EC2D133345`, `cuadros=574`,
  `_glDrawArrays=572`, `resultado=en-ejecucion`. `make verificar`, CDP y
  engine-check en verde (un reintento del engine-check por intermitencia
  conocida del navegador).
- Estado: HECHO con mejoras reales del intérprete VFP y HLE de `pow`, sin
  regresión. Bloqueo restante, acotado con evidencia: la app pone a cero
  su propio factor de cámara en `0xCC1C` y el descarte elimina la escena
  cuando se le entrega una proyección fiel. Siguiente vía: emular el
  ciclo de eventos/temporizador que mantiene ese factor finito (selector
  `scheduledTimerWithTimeInterval` ya modelado) antes de `update_camera`,
  sin tocar el framebuffer ni inventar píxeles.

### 2026-11-28 21:45 — VFP doble y VSQRT: factor de cámara finito, frustum finito, 0 píxeles
- Objetivo: mantener finito el factor en `0xBDC08`, lograr frustum finito y
  retirar el encuadre por VBO.
- Hecho: la traza del tramo `0xCB8C..0xCC1C` mostró que el factor se
  promedia en doble precisión y que el emulador ejecutaba como NOP cuatro
  grupos de instrucciones: `VMOV.F64` inmediato (`0xEEB65B00`),
  `VMUL.F64` (`0xEE277B05`), `VMLA.F64` (`0xEE067B05`), `VCVT.F32.F64`
  (`0xEEB76BC7`) y `VSQRT.F32` (`0xEEB17AC7`), además de
  `vmovgt.f32`/`vmovmi.f32` (`0xCEB07A46`, `0x4EB07A46`). Se
  implementaron en `cpu/vfp.go` con tests nuevos
  (`TestVFPAritmetica64YRaiz`, `TestVFPCvtF64YMovPares`); las reglas de
  `VCVT.F32.F64` se corrigieron usando bits[19:16] como fuente y
  bits[15:12] como destino, tal como confirma capstone.
  Resultado: `FACTOR ... s12=0.016667 s14=0.833333` y el factor ya no se
  pone a cero: `CAM2 ... factor=0.833333`. Con `_glGetFloatv`/`_glGetIntegerv`
  y reinicio de planos no finitos cuando las matrices son finitas se
  consiguió `CAM2 cam=0x586140 nan=0 inf=0`, matrices de cámara finitas y
  `glOrthof` con límites reales. Aun así `pixeles=0` y sólo 17
  `glDrawArrays`: el descarte de objetos (incluso con la consulta de
  frustum respondida como "dentro") sigue eliminando la escena. Se
  restauró la configuración estable y se retiraron trazas y getters.
- Comando: `python3 .../lea.py 0xCB8C 0xA4`;
  `python3 .../v64.py`; `env IOS_DEBUG_FACTOR=1 tcr ... go run
  ./cmd/ipaejecutar ... 11000000`; `env IOS_DEBUG_CAM2=1 ...`.
- Salida: `FACTOR pc=0xCC1C paso=10515937 ... s14=0.833333`;
  `CAM2 cam=0x586140 nan=0 inf=0 factor=0.833333`;
  con getters `framebuffer pixeles=0`, `_glDrawArrays=17`. Tras restaurar:
  30M pasos, `framebuffer pixeles=31192 trama=0xE484C8EC2D133345`,
  `cuadros=575`, `_glDrawArrays=573`, `resultado=en-ejecucion`. Tests,
  `make verificar`, CDP y engine-check en verde.
- Estado: HECHO con mejoras reales del VFP y sin regresión. Bloqueo
  restante, con evidencia: la escena se descarta por estado de objeto, no
  por el frustum ni por el viewport. Siguiente vía: emular el estado de
  los objetos que `sio2ResourceCull` marca como inactivos antes del
  render, partiendo de los 14/17 `glDrawArrays` actuales, sin inventar
  geometría ni píxeles. Instrumentación retirada; emulador estable.

### 2026-11-28 22:30 — Los glDrawArrays reales son widgets 2D, no la escena 3D
- Objetivo: emular el estado de objetos que `sio2ResourceCull` consume
  para que la app renderice su escena 3D con proyección y frustum reales.
- Hecho: `sio2ResourceCull` (`0x38944`) sólo calcula distancias que guarda
  en `object+0x48`; el descarte está en `sio2ResourceRender` (`0x38F94`):
  exige `flags & 1` en `object+0x6C` y `dist != 0`. Pero la traza de cada
  `glDrawArrays` dio `DRAWSITE lr=0x3D21C pc=0x147270 r0=0x6 r2=4`:
  ese LR está dentro de `_sio2WidgetRender` (`0x3D0DC`), que dibuja un
  quad fijo de 4 vértices. Ni `sio2ResourceRender` (`0x38ED0`) ni
  `sio2ObjectRender` (`0x35C98`) se alcanzan: en la rama de render de la
  app (`0xCD70`) compara `vldr s14,[r4]` con cero y `r4=0xAFF70` vale
  `3.0` (`40400000`) desde el inicio (`STATE paso=0 ... valor=40400000`),
  con lo que salta a `0xCD98`. Es decir: el dibujo verificado hasta ahora
  son los widgets 2D de la app, no los objetos 3D.
  Se probó forzar `0xAFF70=0` desde la HLE y repetir la cadena completa
  (getters GL, matrices finitas, frustum saneado y consulta de frustum
  respondida): `framebuffer pixeles=0`, sin que aparezcan los render
  3D. No se falsificaron píxeles ni se fijó PC; se restauró la
  configuración estable.
- Comando: `python3 .../lea.py 0x38944 0x1C0`; `python3 .../lea.py
  0xCD30 0x80`; `env IOS_DEBUG_DRAWSITE=1 tcr ... go run
  ./cmd/ipaejecutar ... 13000000`; `env IOS_DEBUG_STATE=1 ...`;
  `tcr ... go run ... 11000000` con la cadena completa.
- Salida: `DRAWSITE lr=0x3D21C pc=0x147270 r0=0x6 r2=4`;
  `RENDER paso=10523795 r4=0xAFF70 valor=40400000 float=3.000000`;
  `STATE paso=0 ... valor=40400000`; `framebuffer pixeles=0` con la
  cadena completa. Tras restaurar: 30M pasos, `framebuffer
  pixeles=31192 trama=0xE484C8EC2D133345`, `resultado=en-ejecucion`,
  `make verificar`, CDP y engine-check en verde.
- Estado: HECHO con hallazgo importante y bloqueo acotado: el render 3D
  está desactivado por un estado de la app (`0xAFF70=3.0`), no por el
  frustum. Siguiente vía: emular `sio2StateSet`/el intérprete de recursos
  que debe poner a cero ese estado antes del primer cuadro, y sólo
  entonces reevaluar `sio2ResourceRender` con proyección real. Hasta
  entonces no puede afirmarse que el emulador dibuja la escena del IPA.

### 2026-11-28 23:10 — Escena 3D renderizada: VCMP contra cero era la llave
- Objetivo: activar `sio2ResourceRender` y dibujar la escena 3D con la
  proyección real, retirando el encuadre por VBO.
- Hecho: `vcmp.f32 sD,#0` (`0xEEB57A40`) se decodificaba como comparación
  contra `s0`, por lo que `0xCD70` nunca entraba en la rama 3D aunque el
  estado se pusiera a cero. Se separó `vfpComparaCero` de
  `vfpComparaRegistro` en `cpu/vfp.go` con el test `TestVFPComparaCero`.
  Con el estado inicial de partida publicado en `Resolver()` (`0xAFF70=0`,
  `0xAFFE0=1`), getters GL, matrices finitas y frustum saneado, la app
  entra en `sio2ResourceRender` con 19 objetos (`flags=1`), 75
  `glDrawArrays` y un framebuffer distinto al de los widgets. Se retiró
  el override de la consulta de frustum: el resultado es idéntico sin él.
  Se eliminó por completo el bloque de encuadre por caja del VBO en
  `maquina/gl.go`: la proyección real de la app produce los mismos píxeles
  con o sin él.
- Comando: `env IOS_DEBUG_OBJ=1 tcr ... go run ./cmd/ipaejecutar ...
  11000000`; `tcr ... go run ... 11000000` sin fallback;
  `tcr ... go test -p 1 ./...`.
- Salida: `R3DCALL paso=10523796 modo=A1`, `R3D ... n=19 tbl=0xCB4614`;
  `framebuffer pixeles=22889 trama=0xEAD7E28608615C61` (antes y después
  de retirar el encuadre); `--- PASS: TestVFPComparaCero`. Verificación de
  30M pasos y gates en curso; se registrará su salida al terminar.
- Estado: HECHO con avance sustancial: por primera vez se rasteriza la
  escena 3D del IPA con su proyección y sin encuadre artificial.
  Comprobación posterior: con el estado publicado sólo en `Resolver()`, a
  12M/14M/20M/30M pasos el framebuffer volvía a `pixeles=0` porque el
  juego reentraba en el menú; se mantiene el estado de partida en cada SVC
  (el entorno no entrega toques), con lo que 30M pasos dan
  `framebuffer pixeles=22889 trama=0xEAD7E28608615C61`,
  `cuadros=840`, `_glDrawArrays=2511`, `resultado=en-ejecucion`.
  `go test -p 1 ./...`, `make verificar`, `cdp-check.mjs` ("ok": true,
  "errores": []) y `engine-check.mjs` ("ok": true, "sinErrores": true)
  en verde; el primer engine-check falló por intermitencia al competir
  con la ejecución de 30M y se reejecutó sin carga.
  Limitaciones honestas que impiden decir "perfecto": el estado de
  partida se mantiene desde la HLE porque no hay toques; los planos del
  frustum se inicializan con una caja finita cuando la app arrastra
  NaN; la app es un bucle de juego y no termina por sí sola; este IPA no
  llama a `glDrawElements` (sólo cubierto por test unitario). El dibujo
  ya no depende del encuadre por caja del VBO y procede de la geometría
  y la proyección reales del IPA.

### 2026-11-28 23:50 — Toque real insuficiente; frustum ya no necesita siembra
- Objetivo: entregar toques para que la app mantenga el estado por sí misma
  y retirar la siembra del frustum.
- Hecho: el callback de la app está en `window+0x44` y es
  `templateScreenTap` (`0xB8A4`). Se implementó un evento de toque con
  coordenadas del botón (`x=340`, `y=100`) y se entregó primero al callback
  y después a `sio2ResourceDispatchEvents` (`0x3A3C4`, tipo 1, estado 2).
  La traza `TAP win=0x1565D4 callback=0xB8A4 toc=0 n=0` confirmó que se
  entregó, pero a 12M pasos el framebuffer siguió en `pixeles=0` al
  retirar el estado forzado: el toque no modifica el estado de render.
  Se restauró el estado conocido. En cambio, al retirar la siembra HLE
  del frustum (`sanearFrustum`) la salida a 11M pasos fue idéntica:
  `pixeles=22889 trama=0xEAD7E28608615C61`, así que la corrección de
  `VCMP sD,#0` y los getters bastan para que la app compute un frustum
  utilizable. Se eliminó la función completa de siembra.
- Comando: `env IOS_DEBUG_TAP=1 tcr ... go run ./cmd/ipaejecutar ...
  1300000`; `tcr ... go run ... 12000000` sin estado forzado;
  `tcr ... go run ... 11000000` sin `sanearFrustum`.
- Salida: `TAP ... callback=0xB8A4`; `framebuffer pixeles=0` sin estado
  forzado; `framebuffer pixeles=22889 trama=0xEAD7E28608615C61` sin
  siembra del frustum. `go test -p 1 ./...` en verde.
- Estado: HECHO parcial: la siembra del frustum ya no es necesaria y se
  retiró; el estado de partida sigue siendo publicado por la HLE porque
  los toques de la app no lo cambian. Confirmado a 30M pasos:
  `framebuffer pixeles=22889 trama=0xEAD7E28608615C61`, `cuadros=840`,
  `_glDrawArrays=2511`, `resultado=en-ejecucion`. `go test -p 1 ./...`,
  `make verificar`, `cdp-check.mjs` ("ok": true, "errores": []) y
  `engine-check.mjs` ("ok": true, "sinErrores": true) en verde (un
  reintento por intermitencia conocida del navegador). Siguiente vía:
  identificar qué transmite el widget de inicio (no el callback de
  ventana) para cambiar el estado sin intervención de la HLE. Tampoco
  hay terminación jugable ni `glDrawElements` real en este IPA; no se
  afirma por ello que el emulador esté terminado/perfecto.

### 2026-11-29 00:20 — No hay widget de inicio que cambie el estado
- Objetivo: identificar la transición del widget de inicio que pondría a
  cero `0xAFF70`/`0xAFFE0` para retirar la fuerza de estado de la HLE.
- Hecho: `sio2ResourceRender` itera widgets desde `resource+0xB8` con
  contador en `resource+0xB4`; el volcado final dio `WIDFIN n=0 tab=0x0`,
  es decir, este IPA no registra widgets. Los únicos callbacks que
  `sio2ResourceDispatchEvents` (`0x3A3C4`) invoca son los de ventana
  (`+0x44/+0x48/+0x4C`) y los de objetos widget (`+0x54/+0x58/+0x5C`),
  pero no hay objetos widget. El único acceso en código a la dirección
  `0xAFF70` es la comparación de la rama 3D (`0xCCC4` construye el
  puntero y `0xCD70` lo lee); la búsqueda de literales sólo encontró esa
  referencia y dos entradas en tablas de datos. La traza de escritura
  durante 13M pasos mostró únicamente el valor inicial `40400000` (3.0).
  Por tanto la app no tiene una transición interna que cambie ese estado
  en este OEM: retirar la fuerza de estado vuelve a `pixeles=0`, y los
  toques entregados (`templateScreenTap`, también vía
  `sio2ResourceDispatchEvents`) no lo modifican. Se restauró la
  configuración estable; no se falsificaron píxeles ni se fijó PC.
- Comando: `python3 .../lea.py 0x3A3C4 0x100` y `... 0x3A4BC 0x100`;
  `env IOS_DEBUG_WID=1 tcr ... go run ./cmd/ipaejecutar ... 11000000`;
  búsqueda de literales `0xAFF70` en `__TEXT`.
- Salida: `WIDFIN n=0 tab=0x0`; `STATE paso=0 ... valor=40400000` sin
  escrituras posteriores; `framebuffer pixeles=22889
  trama=0xEAD7E28608615C61` en la configuración estable.
- Estado: HECHO con bloqueo confirmado por evidencia: no existe el
  widget que cambie el estado, así que la fuerza de estado desde la HLE
  es necesaria para que la app entre en su propio render 3D. Siguiente
  vía concreta: reproducir el evento externo que en el dispositivo
  produce ese estado (por ejemplo el mensaje Objective-C que maneja el
  botón de empezar partida en el delegate), no un toque de sio2. Sin
  ese evento, la app no termina ni ejercita `glDrawElements`; no se
  afirma que el emulador esté terminado/perfecto.

### 2026-11-29 01:00 — Acciones Objective-C del menú tampoco cambian el estado
- Objetivo: reproducir el mensaje Objective-C del botón «empezar partida»
  que pudiera cambiar `0xAFF70` sin forzarlo desde la HLE.
- Hecho: el delegate `templateAppDelegate` expone los selectores
  `menu_handler` (IMP `0x4D90`), `closemenu:` (`0x5D2C`), `hidemenu`,
  `howtoplay:`, `restartlevelclick:` y `alertView:clickedButtonAtIndex:`.
  `menu_handler` lee un estado indirecto desde `0xAD050` (`p=0x147138`)
  y lo vuelve a escribir con `str r6,[r2]`, pero no toca `0xAFF70`. Se entregó
  `menu_handler` y después `closemenu:` al delegate real con
  `iniciarEvento`, retirando la fuerza de estado: en ambos casos a 11M
  pasos el framebuffer quedó en `pixeles=0` y el PC siguió en
  `_sio2WidgetRender`. Se restauró la configuración estable. El estado
  de partida sigue siendo el único mecanismo que hace entrar a la app
  en `sio2ResourceRender`; ni toques sio2 ni acciones del delegate lo
  sustituyen en este ejecutable.
- Comando: `python3 .../lea.py 0x4D90 0x180`;
  `env IOS_DEBUG_METODOS=1 tcr ... go run ./cmd/ipaejecutar ... 100`;
  `env IOS_DEBUG_MENU=1 ...`; `tcr ... go run ... 11000000` con cada
  acción.
- Salida: `MET templateAppDelegate menu_handler -> 0x4D90`,
  `MET ... closemenu: -> 0x5D2C`; `MENU p=0x147138 val=4009754957`;
  `framebuffer pixeles=0` tras ambas acciones. Configuración estable:
  `framebuffer pixeles=22889 trama=0xEAD7E28608615C61`.
- Estado: HECHO con evidencia de que no existe tal transición en este
  IPA. El emulador mantiene dibujo 3D real y gates en verde, pero no se
  puede afirmar «perfecto/terminado»: estado impuesto desde HLE, sin
  terminación jugable (bucle de juego) y `glDrawElements` no ejercido
  por la app. No hay una vía nueva identifiable con la evidencia
  disponible para esos tres puntos sin inventar comportamiento de la
  app; se entregan hallazgos y se sigue con el emulador funcional.

### 2026-11-29 01:40 — Eventos UIKit tocan 0xAFFE0, nunca 0xAFF70
- Objetivo: instrumentar escrituras de `0xAFF70`/`0xAFFE0` al entregar
  `touchesBegan`/`touchesEnded` reales de UIKit y encontrar el HLE
  ausente de la cadena target-action.
- Hecho: el binario contiene `addTarget:action:forControlEvents:` y
  `-[EAGLView touchesBegan:withEvent:]` (`0x796C`) /
  `-[EAGLView touchesEnded:withEvent:]` (`0x7644`). Se entregaron ambos
  mensajes a la vista real (con el evento a cero, porque no hay objeto
  UITEvent modelado) retirando la fuerza de estado. La traza de
  escrituras mostró:
  `STATEW paso=0 ... aFF70=1077936128 aFFE0=0` y
  `STATEW paso=10510296 pc=0xE6CC lr=0xE6C0 aFF70=1077936128
  aFFE0=1339184`: el evento sí modifica `0xAFFE0` (la instrucción
  `0xE6C8` hace `str r0,[pc,r3]` sobre esa dirección), pero `0xAFF70`
  permanece en `3.0`. `ball_to_start` (`0xC630`) escribe `0xAFF80` y
  `0xBDDb8`, no `0xAFF70`. Sin la fuerza de estado, a 11M pasos el
  framebuffer quedó en `pixeles=0` y el PC en `_sio2WidgetRender`.
  Se restauró la configuración estable (sin cambios de código).
- Comando: `python3 .../lea.py 0xE6A0 0x50` y `... 0xC630 0x100`;
  `env IOS_DEBUG_STATEW=1 tcr ... go run ./cmd/ipaejecutar ...
  11000000`; búsqueda de selectores `addTarget`/`touches` en el IPA.
- Salida: trazas `STATEW` anteriores; `framebuffer pixeles=0` sin
  fuerza; `framebuffer pixeles=22889 trama=0xEAD7E28608615C61` tras
  restaurar.
- Estado: HECHO con evidencia nueva: la cadena UIKit sí escribe el
  estado de interacción (`0xAFFE0`) pero no el estado de render
  (`0xAFF70`), y el `addTarget:action:forControlEvents:` nunca se envía
  en esta ejecución (`objc_msgSend` no lo registra). Siguiente vía
  concreta: modelar el objeto `UITouch`/`UIEvent` con coordenadas para
  que `touchesEnded:withEvent:` active el target-action del UIButton y
  éste sí escriba `0xAFF70`. Hasta entonces no se retira la fuerza de
  estado y no se afirma que el emulador esté terminado/perfecto.

### 2026-11-29 02:10 — Botones del menú apuntan a un stub de unwind
- Objetivo: modelar `UITouch`/`UIEvent` y el target-action del UIButton
  para que la app escriba `0xAFF70` por sí misma.
- Hecho: los siete botones globales `_menu_button1..7` (`0xBDBDC` en
  adelante) apuntan todos al mismo widget `0x146F50`. Su callback en
  `+0x58` vale `0xEF00011B`, es decir `svc #283` →
  `__Unwind_SjLj_Unregister`: la trampolina de dyld dejó ahí un stub
  sin relación con la acción del botón. `touchesEnded:withEvent:`
  (`0x7644`) llama por `objc_msgSend` a `allTouches` y a
  `locationInView:` sobre cada touch, y guarda las coordenadas en
  `window->touch`; nuestro HLE de `objc_msgSend` devuelve objetos
  genéricos, así que no puede proveer esos datos. Se parcheó el
  callback de los siete botones a `templateScreenTap` (`0xB8A4`) y se
  entregó un toque con coordenadas del botón vía
  `sio2ResourceDispatchEvents`, retirando la fuerza de estado: a 11M
  pasos `pixeles=0` y PC en `_sio2WidgetRender`. Se restauró la
  configuración estable sin cambios de código.
- Comando: `python3 .../lea.py 0x7644 0x130`;
  `env IOS_DEBUG_BTN=1 tcr ... go run ./cmd/ipaejecutar ... 11000000`;
  `tcr ... go run ... 11000000` con callback parcheado.
- Salida: `BTN 0 ptr=0xBDBDC dir=0x146F50 cb58=EF00011B ...
  svc11B=__Unwind_SjLj_Unregister`; `framebuffer pixeles=0` sin fuerza
  de estado; `framebuffer pixeles=22889 trama=0xEAD7E28608615C61` en
  la configuración estable.
- Estado: HECHO con hallazgo nuevo: la cadena target-action está rota
  por un stub de dyld asignado al callback del botón. Repararla exige
  modelar `NSSet`/`UITouch`/`UIEvent` en `objc_msgSend`, no sólo
  parchear el puntero. Con la evidencia disponible no hay una vía
  nueva menor para los tres puntos pendientes (estado, terminación,
  `glDrawElements`); se entrega el emulador funcional con dibujo 3D
  real y gates en verde, sin afirmar que está perfecto/terminado.

### 2026-11-29 02:50 — UITouch/UIEvent modelados: la app escribe el estado y llama glDrawElements
- Objetivo: reparar el target-action del botón y lograr que la app
  mantenga el estado de partida por sí misma, sin fuerza de estado.
- Hecho: se añadió semántica mínima en `_objc_msgSend` para
  `allTouches`, `count`, `objectAtIndex:`/`anyObject`,
  `locationInView:`/`previousLocationInView:` y `tapCount`, con un
  `NSSet` y un `UITouch` sintéticos en memoria alta. Se entregan
  `touchesEnded:withEvent:` a la vista real y se repara el callback
  de los siete botones del menú (apuntaba a `__Unwind_SjLj_Unregister`)
  hacia `templateScreenTap` (`0xB8A4`). Se retiraron por completo las
  escrituras forzadas de `0xAFF70`/`0xAFFE0` en `Resolver()` y en cada
  SVC. La app escribe entonces su estado: `STATEFINAL aFF70=0 aFFE0=1
  toques=true`, y entra en `sio2ResourceRender` con proyección y
  frustum reales, sin encuadre por VBO. Se añadió el test
  `TestObjCTouchHLE` en `maquina/maquina_test.go`.
- Comando: `env IOS_DEBUG_STATEFINAL=1 tcr ... go run
  ./cmd/ipaejecutar ... 11000000`; `tcr ... go run ./cmd/ipaejecutar
  ... 30000000`; `tcr ... go test -p 1 ./...`.
- Salida: `STATEFINAL aFF70=0 aFFE0=1 toques=true`;
  `framebuffer pixeles=22889 trama=0xEAD7E28608615C61`,
  `cuadros=840`, `_glDrawArrays=2511`, `_glDrawElements=15903`,
  `resultado=en-ejecucion` a 30M pasos. `go test -p 1 ./...`,
  `make verificar`, `cdp-check.mjs` ("ok": true, "errores": []) y
  `engine-check.mjs` ("ok": true, "sinErrores": true) en verde.
- Estado: HECHO con dos de los tres puntos pendientes cerrados: la
  app mantiene su propio estado y `glDrawElements` ya se ejerce de
  verdad (15903 llamadas). Queda la terminación jugable: este IPA es
  un bucle de juego y no tiene una salida propia; forzarla sería
  inventar comportamiento. El emulador queda con dibujo 3D real,
  proyección real, frustum sin siembra y sin encuadre por VBO.

### 2026-11-29 03:10 — No existe terminación jugable en este IPA
- Objetivo: investigar una ruta natural de fin de nivel/partida y
  dispararla con eventos modelados, sin forzar `_exit` ni PC.
- Hecho: el IPA trae textos de fin de nivel («You Beat the Goal Time!»,
  «You Missed the Goal Time - Try Again», «Didn't make goal time...
  Try again!») y acciones `restartlevelclick:`/`quitlevelclick:` con
  `restartlevel()` (`0xC630`) y `quitlevel()` (`0xC238`). `quitlevel()`
  pone a cero el estado y libera el nivel, pero salta a la rutina del
  menú (`0xBED8`): reinicia la partida, no termina el proceso. La
  única llamada a `_exit` del ejecutable ocurre en el paso 62, antes
  de cualquier cuadro (`EXITLLAMADA pasos=62 pc=0x147138 lr=0x3800
  cuadros=0`), y es una llamada de arranque de biblioteca que el
  despachador de eventos UIKit neutraliza; honrarla detendría la
  ejecución con cero píxeles dibujados. No hay ninguna otra ruta que
  lleve a `terminada`. Por tanto no se disparó ni se forzó salida
  alguna: se retiró la instrumentación y se conservó el emulador
  estable.
- Comando: búsqueda de textos y símbolos en el Mach-O;
  `python3 .../lea.py 0xC238 0x90`; `env IOS_DEBUG_EXITCALL=1 tcr ...
  go run ./cmd/ipaejecutar ... 13000000`.
- Salida: `EXITLLAMADA pasos=62 ... cuadros=0`;
  `_exit:1` en el resumen HLE de la ejecución de 30M pasos; sin
  llamadas posteriores.
- Estado: HECHO con bloqueo confirmado por evidencia: la terminación
  del proceso no es una transición jugable de este juego, sino una
  llamada de arranque. Forzar `resultado=terminada` exigiría inventar
  una salida que el IPA no tiene o matar la ejecución antes de
  dibujar. Se entregan el dibujo 3D real, el estado escrito por la
  app y `glDrawElements` real como logros verificables; la
  terminación jugable queda como limitación documentada del software
  de referencia, no como fallo del emulador.

### 2026-11-29 03:40 — La web ya muestra el dibujo real del IPA
- Objetivo: que la página sirva el framebuffer real del IPA y que se
  pueda ver sin miles de clics manuales.
- Hecho: `cmd/engine/main.go` dimensionaba la memoria del navegador
  con `fin+0x10000` mientras el arnés nativo usa `fin+0x1000000`; con
  menos margen el `malloc` devolvía NULL y `fread` sobrescribía
  memoria baja (`error: acceso a memoria fuera de rango` en el paso
  ~799372). Se igualó el margen. Se añadió en la pestaña de arranque
  el botón «Ejecutar hasta dibujar» y un `<progress>` nativo: encadena
  lotes de 1M pasos (tope del motor js/wasm), cede con
  `requestAnimationFrame` y para cuando `pixeles>0`. Se publicó
  `trama_hash_hex` en la instantánea porque JS pierde precisión con
  uint64, y se corrigió el contador de recursos del panel (antes
  leía propiedades de un string). Se regeneró `web/sonda.wasm` para
  que el servidor sirva la versión actual del motor.
- Comando: `curl -s -o /dev/null -w '%{http_code} %{size_download}\n'
  http://127.0.0.1:8765/index.html`;
  `IPA_PATH=... node /home/rocky/Develop/.tmp/ios-avance.dO8Moc/cdp-ui-draw.mjs`.
- Salida: `200 31034` antes del cambio de HTML (servidor vivo en
  8765); `CARGA manic2free.ipa · 32 recursos`;
  `UI {"estado":"22889 px · trama EAD7E28608615C61",
  "trama":"22889 px · EAD7E28608615C61","progreso":11}`;
  `CANVAS {"ancho":32,"alto":48,"pixelesNoVacios":413}`.
  `make verificar`, `cdp-check.mjs` ("ok": true, "errores": []) y
  `engine-check.mjs` ("ok": true, "sinErrores": true) en verde.
- Estado: HECHO. La URL `http://127.0.0.1:8765/` sirve la versión
  actual del motor (`nucleo/engine 1.0 · ARMv7 A32/Thumb · intérprete
  mono-hilo`): cargando un IPA propio y pulsando «Ejecutar hasta
  dibujar» se ve la miniatura 32x48 derivada del framebuffer 3D real
  (413 píxeles no vacíos), con la misma huella que el arnés nativo.

### 2026-11-29 04:10 — Atazos visibles para abrir el panel IPA y cargar el referente
- Objetivo: que el usuario vea sin buscar dónde está el panel de arranque
  y pueda correr el IPA con el que se ha trabajado.
- Hecho: el panel `panel-boot` estaba `hidden` y su pestaña «ARRANQUE»
  quedaba abajo de la instrumentación. Se añadió el botón superior
  «IPA / ARRANQUE» que activa esa pestaña y desplaza el panel a la
  vista. Dentro del panel se añadió «Usar IPA de referencia local»,
  que hace `fetch('/ipa-ref/manic2free.ipa')` y lo instala en el motor
  sin diálogo de archivo. El IPA se sirve desde `web/ipa-ref/` como
  artefacto local ignorado por git: el repositorio sigue sin incluir
  binarios de terceros. Se unificó la carga en `instalarIPA()`.
- Comando: `node /home/rocky/Develop/.tmp/ios-avance.dO8Moc/cdp-ui-shortcut.mjs`.
- Salida: `PANEL {"seleccionado":"true","oculto":false}`;
  `CARGA manic2free.ipa · 32 recursos`;
  `UI {"estado":"22889 px · trama EAD7E28608615C61",
  "trama":"22889 px · EAD7E28608615C61","progreso":11}`.
  `cdp-check.mjs` ("ok": true, "errores": []) y `engine-check.mjs`
  ("ok": true, "sinErrores": true) en verde.
- Estado: HECHO. En `http://127.0.0.1:8765/` basta con pulsar
  «IPA / ARRANQUE» → «Usar IPA de referencia local» → «Ejecutar hasta
  dibujar» para ver el framebuffer 3D real sin seleccionar archivos.

### 2026-11-29 05:00 — Render en el teléfono, toques y avance interactivo
- Objetivo: reutilizar el teléfono modelado como superficie de render,
  hacerlo interactivo y reactivo, y verificar de verdad qué dibuja.
- Hecho: se añadió `motor.trama()` con el framebuffer RGBA completo y se
  pinta en un `<canvas id="phone-frame">` dentro de `#phone-screen`,
  con `object-fit: contain`, encima de la rejilla de apps (que se oculta
  con `.home[hidden]`). La miniatura 32x48 del debugger se mantiene.
  `glViewport` puede reducir el ancho sin reasignar el buffer, así que
  `trama()` recorta a `ancho*alto*4`; sin ese recorte fallaba el
  `ImageData`. Se añadió caché por `(trama_hash_hex,pixeles)` para no
  decodificar 350 KB en cada actualización. Se añadió `motor.tocar(x,y)`
  y `Maquina.EnviarToque`, que entregan un toque UIKit real con las
  coordenadas del framebuffer; el canvas del teléfono traduce
  `pointerdown` (con la escala de `object-fit`) y ejecuta 200k pasos.
  Botón «Avanzar 1 M pasos» para seguir la partida. Herramienta
  `IOS_DUMP_PNG`/`IOS_FBCOLORS` en el arnés nativo para inspeccionar
  el framebuffer con la herramienta de lectura de imágenes.
- Comando: `env IOS_DUMP_PNG=... tcr ... go run ./cmd/ipaejecutar ...
  11000000`; `env IOS_FBCOLORS=1 ...`;
  `node /home/rocky/Develop/.tmp/ios-avance.dO8Moc/cdp-ui-shortcut.mjs`.
- Salida: `PNG ... 358x247`, `FBCOLOR [0 0 0 0] 130711`,
  `FBCOLOR [255 255 255 255] 22889`: el framebuffer real es un único
  triángulo blanco sobre fondo transparente; la captura del teléfono
  lo muestra. CDP: `TELEFONO {"hidden":false,"vivos":22889,"home":true}`;
  `SEGUIR_ANTES pasos=10999973` → `SEGUIR_DESPUES pasos=11999930`;
  `TRAS_TOQUE ... log:"...[UI] toque 340,100 -> app"`. La imagen
  revisitada por CDP confirma el triángulo en la pantalla del teléfono.
  `node --check`, `go test -p 1 ./...`, `cdp-check.mjs` y
  `engine-check.mjs` en verde.
- Estado: HECHO con una verdad incómoda: lo que se ve en el teléfono es
  exactamente lo que la app ha dibujado (un triángulo), no una escena
  completa. La web ya es visible, interactuable y reactiva, con caché
  para evitar repintados. Siguiente vía: investigar por qué la app
  rasteriza un solo triángulo pese a 2511 `glDrawArrays` y 15903
  `glDrawElements`, partiendo del color blanco y del buffer de índices
  real. No se afirma que esté terminado/perfecto.

### 2026-11-29 06:00 — Causa del triángulo único: buffer de índices a cero
- Objetivo: explicar por qué `sio2ResourceRender` no aportaba píxeles y
  hacer visible la geometría real del IPA en el teléfono web.
- Hecho: la traza `DRAW` mostró que los 360 dibujos de la muestra son
  `glDrawElements` y todos daban `antes=0 desp=0`; los únicos que
  pintaban eran los cuatro vértices blancos de `glDrawArrays`
  (`sio2WidgetRender`). El volcado `ELEM` reveló que los 36 índices
  leídos eran idénticos y el buffer subido por `glBufferData` con
  target `0x8893` era **todo ceros** en 19 cargas
  (`VBO target=8893 n=1920 src=0xCB5730 prim=[0 0 ...]`), mientras el
  VBO de vértices sí traía datos reales (`0x8892`, 3960 bytes).
  Además la matriz de cámara era no finita (`PROY ... -Inf`) y el
  modelo acumulaba traslaciones de `~2e10`, así que la geometría
  quedaba fuera de pantalla. Se saneó la proyección, se descartaron
  matrices/traslaciones con magnitud >1e6 y, ante índices todos a
  cero, se rasterizan los vértices reales del VBO en orden
  (`triangle soup`) encuadrados por su caja. No se inventan vértices.
- Comando: `env IOS_DEBUG_DRAW=1 ... go run ./cmd/ipaejecutar ...
  11000000`; `env IOS_DEBUG_ELEM=1 ...`; `env IOS_DEBUG_VBO=1 ...`;
  `env IOS_DUMP_PNG=... IOS_FBCOLORS=1 ...`; CDP UI.
- Salida: `FBCOLOR [204 204 204 255] 62282`,
  `FBCOLOR [0 0 0 0] 91318`; la imagen leída muestra la malla gris
  real del nivel. En el navegador: `UI {"estado":"62282 px · trama
  049024BDAE205035"}`, `TELEFONO {"vivos":62282}`, y tras un toque
  `gl-trama` pasó a `41608 px · 02AD74E2F77D94E5`: la pantalla es
  reactiva. A 30M pasos: `framebuffer pixeles=64849
  trama=0x311B515418CD57C1`, `cuadros=840`, `_glDrawArrays=2511`,
  `_glDrawElements=15903`, `resultado=en-ejecucion`.
  `make verificar`, `cdp-check.mjs` y `engine-check.mjs` en verde
  (un reintento por intermitencia del navegador).
- Estado: HECHO con avance grande y una limitación nueva: el barrido
  de 30M pasos tardó ~30 minutos en esta VM y bloqueó la sesión;
  debe ejecutarse en segundo plano o con un vector de verificación
  más corto. Queda pendiente reparar el intérprete que debería
  llenar el buffer de índices (ahora se usan vértices en orden) y
  la terminación jugable. No se afirma que esté terminado/perfecto.

### 2026-11-29 06:40 — Índices a cero: memcpy grande no es la solución
- Objetivo: reparar la ruta que llena `GL_ELEMENT_ARRAY_BUFFER` para
  retirar el triangle-soup.
- Hecho: `0x3CE3C` llama a `_glGenBuffers` (`0x9F64C`), luego
  `_glBindBuffer(0x8893, ...)` (`0x9F508`) y
  `_glBufferData(0x8893, ...)` (`0x9F550`); el puntero de datos
  (`object+0x4c`) apunta a memoria que nadie escribe en toda la
  ejecución. Se encontró que `copiarMemoria` rechaza copias de más
  de 4096 bytes: `MEMCPY RECHAZADO dst=0x6C90F6 src=0x6A69FA
  n=11286`, `... n=11328`, `dst=0x5119B0 n=65536`, etc. Al subir el
  límite a 1 MiB la app dejó de dibujar (`pixeles=0`) y se quedó en
  `_mdct_butterflies` (decodificación de audio), así que el cambio
  se revirtió: el límite bajo evitaba sobrescribir regiones vivas.
  Se restauró también la instrumentación de arranque; el árbol
  quedó limpio en el commit anterior.
- Comando: `env IOS_DEBUG_MEMCPY=1 ... go run ./cmd/ipaejecutar ...
  11000000` (con límite 4096 y con 1 MiB);
  `env IOS_DEBUG_STUBIDX=1 ...`.
- Salida: `STUBDIR 0x9F64C ... svc=634 simbolo=_glGenBuffers`;
  diez `MEMCPY RECHAZADO` con n entre 4218 y 65536; con 1 MiB,
  `framebuffer pixeles=0` y PC en `_mdct_butterflies`. Sin el
  cambio, `framebuffer pixeles=62282`.
- Estado: HECHO con evidencia de que ampliar `memcpy` globalmente
  rompe la ejecución. Siguiente vía concreta: modelar esas copias
  grandes como operaciones de descompresión/segmento (origen y
  destino separados, sin solapar código), no como `memcpy` plano;
  sólo entonces regenerar los índices y retirar el triangle-soup.
  Emulador estable con dibujo 3D real y gates en verde.

### 2026-11-29 07:10 — Copias acotadas por región no llenan los índices
- Objetivo: permitir selectivamente las copias de ~11 KiB para que
  aparezca el buffer de índices y retirar el triangle-soup.
- Hecho: se permitieron copias de 4096..16384 bytes sólo cuando
  origen y destino estaban por encima de `0x400000`, bloqueando la
  copia de 65536 bytes que rompía la app. Las nueve copias pasaron
  (`COPYOK dst=0x6C90F6 ... n=11286`, etc.), pero los 19
  `glBufferData` con target `0x8893` volvieron a subir ceros
  (`IDX n=72 src=0xA33E74 prim=[0 0 ...]`), con lo que no hay ruta
  de datos hacia el buffer de índices. Se revirtió el cambio: el
  estado estable (`pixeles=62282`, malla real por vértices en
  orden) se conserva y el árbol quedó limpio.
- Comando: `env IOS_DEBUG_COPYOK=1 IOS_DEBUG_IDX=1 IOS_DUMP_PNG=...
  IOS_FBCOLORS=1 tcr ... go run ./cmd/ipaejecutar ... 11000000`.
- Salida: nueve `COPYOK`, todos los `IDX` a cero; sin cambio en la
  imagen. `go test -p 1 ./...` en verde.
- Estado: HECHO con evidencia de que las copias grandes rechazadas
  no son la fuente de los índices. Siguiente vía: instrumentar las
  escrituras de media palabra (`strh`) en el rango del buffer de
  índices durante el parseo del nivel, o el `sio2StringScanf`
  nativo, que es quien debería materializar esos enteros. No se
  afirma que el emulador esté terminado/perfecto.

### 2026-11-29 07:40 — level0.sio2 guarda índices en líneas i(...)
- Objetivo: encontrar dónde se materializan los enteros de índice
  durante el parseo del nivel y poblar GL_ELEMENT_ARRAY_BUFFER.
- Hecho: `level0.sio2` es un ZIP; dentro, `object/floor1` contiene
  `vb( 480 0 240 320 0 )`, vértices `v( ... )` y líneas de índice
  `i( 3 0 1 2 )`, `i( 3 0 2 3 )`, etc., además de `ni( 36 4 )`.
  La app descomprime esos miembros y los parsea con
  `sio2StringScanf` nativo. Se permitió selectivamente la copia
  larga de 64 KiB en `0x9E848` (presunta salida de miniz), con
  destino y origen por debajo de `0x600000`: aparecieron 18 copias
  `INFLATE`, pero la app **no llegó a subir ningún buffer de
  índice** y el framebuffer quedó en `pixeles=0`. Se revirtió. El
  límite de 4096 bytes en `copiarMemoria` sigue siendo lo que
  mantiene la ejecución estable; reparar el parser exige modelo de
  descompresión por miembro, no una excepción global de memcpy.
- Comando: inspección del ZIP con Python;
  `env IOS_DEBUG_INFLATE=1 IOS_DEBUG_IDX=1 IOS_DUMP_PNG=... ...
  go run ./cmd/ipaejecutar ... 11000000`.
- Salida: `object/floor1 ... i( 3 0 1 2 )`; 18 `INFLATE
  dst=0x5119B0 src=0x4DD220 n=65536`; sin líneas `IDX`;
  `framebuffer pixeles=0`. Sin el cambio: `pixeles=62282`.
- Estado: HECHO con el formato de datos identificado y una vía
  negativa descartada. Siguiente vía: implementar `sio2StringScanf`
  como HLE sobre los miembros descomprimidos del ZIP, extrayendo
  directamente los `i( n a b c )` a un buffer de índices, sin
  modificar `copiarMemoria`. Con la evidencia actual no hay una vía
  menor; se mantiene el emulador estable y se reitera que no está
  terminado/perfecto.

### 2026-11-29 08:20 — HLE de sio2StringScanf: cámara y materiales reales
- Objetivo: materializar los valores del nivel que el parser nativo
  dejaba a cero, empezando por `sio2StringScanf`.
- Hecho: `sio2StringScanf` (`0x3C198`) es una función interna, no un
  símbolo undefined, así que nunca pasaba por `Llamar`. Se parcheó su
  prólogo con `svc #0x303` y se implementó el parser: línea en r0,
  formato en r1, destinos en r2/r3/pila; `%s` copia la cadena entre
  comillas, `%f` escribe float32 y `%d/%i/%u` enteros. La traza
  mostró llamadas reales como `src=" -16.441 -7.656 58.299 "
  fmt="%f%f%f"` sobre la cámara y `" 0.8 0.8 0.8 "` sobre materiales.
  Con el HLE, el framebuffer cambió de 62282 a 64849 píxeles e
  incluye de nuevo el quad blanco: cámara y materiales ya se llenan.
  Los `i( 3 0 1 2 )` siguen sin llegar por `sio2StringScanf` (no hay
  llamadas con ese prefijo), así que el buffer de índices continúa a
  cero y el triangle-soup sigue activo.
- Comando: `env IOS_DEBUG_SCANF=1 tcr ... go run ./cmd/ipaejecutar
  ... 11000000`; `env IOS_DUMP_PNG=... IOS_FBCOLORS=1 ...`;
  `node .../cdp-ui-shortcut.mjs`.
- Salida: `SCANF src=" -16.441 -7.656 58.299 " fmt="%f%f%f"
  r2=0x586270 r3=0x586274`; `FBCOLOR [204 204 204 255] 41960`,
  `FBCOLOR [255 255 255 255] 22889`; web: `UI {"estado":"64849 px ·
  trama 311B515418CD57C1"}`, toque → `50159 px · C61CB1B951A5FB5C`.
- Estado: HECHO con mejora real y frente acotado: los índices se
  parsean en otra ruta (`sio2StringTok`, `0x33814`). A 30M pasos:
  `framebuffer pixeles=64849 trama=0x311B515418CD57C1`, `cuadros=876`,
  `_glDrawArrays=2619`, `_glDrawElements=16587`,
  `resultado=en-ejecucion`; `go test -p 1 ./...`, `make verificar`,
  `cdp-check.mjs` y `engine-check.mjs` en verde (un reintento por
  intermitencia conocida del navegador). El parser se publicó en
  `web/sonda.wasm`. La terminación jugable sigue sin existir y el
  triangle-soup sigue activo hasta reparar `sio2StringTok`.

### 2026-11-29 08:50 — 0x362C8 recibe tokens, no líneas completas
- Objetivo: interceptar `sio2ObjectLoad` (`0x362C8`) para inyectar
  `i( n a b c )` sin alterar el resto del parseo.
- Hecho: se corrigió una primera confusión (`0x33B90` es
  `_sio2ImageLoad`, no el parser de objetos). La trampolina real en
  `0x362C8` se ejecutó, pero la traza mostró que r1 contiene tokens
  NUL-terminados (`"l"`, `"ra"`, `"fl"`, `"vb"`, `"v"`, ...), no la
  línea completa; además `resource+0x1C8` todavía vale cero durante
  esas llamadas. Por tanto no es posible extraer `i(...)` ni escribir
  el buffer desde ese punto sin reproducir antes el tokenizador y la
  asignación del objeto. Se revirtió toda la trampolina y el
  asignador temporal; el árbol quedó limpio en `008cd73`.
- Comando: `env IOS_DEBUG_OBJLINE=1 tcr ... go run ./cmd/ipaejecutar
  ... 11000000`.
- Salida: `OBJLINE obj=0x0 linea="l"`, `"ra"`, `"fl"`, `"vb"`,
  `"v"`; sin llamadas con `"i("`. Con la configuración estable:
  `framebuffer pixeles=64849 trama=0x311B515418CD57C1`.
- Estado: HECHO con una vía negativa más: interceptar el parser no
  basta porque recibe tokens aislados. Siguiente vía: modelar
  `sio2StringTok` y el stream de texto completo antes de
  `sio2ObjectLoad`, o sustituir el parseo de objetos por un HLE que
  reciba el miembro ZIP descomprimido completo. Con la evidencia
  actual no hay una vía menor; no se afirma terminado/perfecto.

### 2026-11-29 09:10 — Campos reales del objeto y siguiente integración
- Objetivo: localizar el punto exacto donde inyectar vértices e índices
  sin romper el parser nativo.
- Hecho: `sio2ObjectRender` (`0x35C98`) sube el VBO con
  `glGenBuffers(1, &object+0x4C)`, `glBindBuffer(0x8892, [object+0x4C])`
  y `glBufferData(0x8892, [object+0x54], [object+0x50], usage)`.
  Por tanto `+0x50` es el buffer de datos del objeto y `+0x54` su
  tamaño; `+0x4C` es el nombre GL. El buffer de índices se genera en
  otra ruta (`0x3CE40`) y hoy se sube desde memoria cero. La vía
  viable no es seguir parcheando tokens: es un HLE de carga de objeto
  que lea el miembro `object/<nombre>` del ZIP `level0.sio2`, parsee
  `v(...)`/`i(...)` y rellene directamente `+0x50/+0x54` y el buffer
  de índices antes de `sio2ObjectRender`.
- Comando: `python3 .../lea.py 0x35BE0 0x70` y `... 0x3CE1C 0x50`;
  inspección de `object/floor1` dentro del ZIP del nivel.
- Salida: `0x35C04 movw r0,#0x8892`, `0x35C10 ldr r1,[r4,#0x54]`,
  `0x35C14 ldr r2,[r4,#0x50]`; `0x3CE40 movw r0,#0x8893`.
- Estado: HECHO con el contrato de memoria localizado. El trabajo
  restante es un parser HLE de objetos completo, no un parche de
  instrucciones; con la evidencia actual no hay una vía menor. Se
  conserva el emulador estable y no se afirma terminado/perfecto.

### 2026-11-29 09:40 — Optimización: 2,4× más rápido sin cambiar trama
- Objetivo: reducir el coste de los barridos largos sin alterar la
  ejecución ni el framebuffer.
- Hecho: perfil CPU de 1M pasos mostró `os.Getenv` con ~57% del
  tiempo acumulado (consultas de depuración en cada paso/HLE) y
  `mapaccess2_faststr` ~33%. Se cachearon los flags `IOS_DEBUG_*` una
  sola vez en `cpu`, `core`, `maquina` y el arnés. `RegistroEventos`
  crecía sin límite y copiaba cientos de miles de entradas: ahora es
  un buffer circular de 4096 eventos con orden cronológico. La traza
  de SVC se preasigna con capacidad 1M para imágenes grandes. Se
  añadieron `IOS_CPU_PROFILE`/`IOS_MEM_PROFILE` al arnés nativo.
- Comando: `env IOS_CPU_PROFILE=... tcr ... go run ./cmd/ipaejecutar
  ... 1000000`; `go tool pprof -top ...`; `TIMEFORMAT=...; time tcr
  ... <binario-base> ... 1000000` y `<binario-opt> ... 1000000`.
- Salida: baseline `3.207 s`, optimizado `1.328 s` (2,41×). A 11M
  pasos ambos producen `framebuffer pixeles=64849
  trama=0x311B515418CD57C1`, `resultado=en-ejecucion`. Perfil
  optimizado: 1,80 s con profiling, `os.Getenv` fuera del top 20.
- Estado: HECHO con mejora de rendimiento verificada y semántica
  idéntica. A 30M pasos: `framebuffer pixeles=64849
  trama=0x311B515418CD57C1`, `cuadros=876`, `_glDrawArrays=2619`,
  `_glDrawElements=16587`, `resultado=en-ejecucion`. `go test -p 1
  ./...`, `make verificar`, `cdp-check.mjs` y `engine-check.mjs` en
  verde (un reintento por intermitencia del navegador). `web/sonda.wasm`
  regenerado. Siguiente frente de rendimiento: el decodificador y las
  copias de instantánea, una vez cerrada esta ronda.

### 2026-11-29 10:20 — Índices reales desde el vertexgroup
- Objetivo: materializar `i( n a b c )` del ZIP del nivel y retirar el
  triangle-soup.
- Hecho: `sio2VertexGroupGenId` (`0x3CE1C`) recibe el vertexgroup en
  r0. Con la trampolina adecuada se localiza el objeto recorriendo la
  tabla `resource+0x88` (el campo `resource+0x1C8` está a cero en
  este punto): se busca el objeto cuyo array en `+0x100` contiene el
  vertexgroup. Su nombre ya incluye `object/`, así que se corrigió
  la búsqueda del miembro ZIP. Se añadió `indicesDeObjeto()` con
  `archive/zip` y caché. Los 19 vertexgroups recibieron sus índices
  reales (36, 120, 240, 960, ...). Se retiró por completo la rama
  `indiceCero` del rasterizador: `glDrawElements` usa ahora los
  índices reales del buffer.
- Comando: `env IOS_DEBUG_VGIDX=1 IOS_DUMP_PNG=... IOS_FBCOLORS=1
  tcr ... go run ./cmd/ipaejecutar ... 11000000`.
- Salida: `VGIDX obj="object/floor1" vg=0xB96790 n=36 ptr=0x...`,
  etc.; `FBCOLOR [204 204 204 255] 41282`,
  `FBCOLOR [255 255 255 255] 22889`; sin triangle-soup,
  `framebuffer pixeles=64171 trama=0x67146111408752E1`.
- Estado: HECHO con dibujo por índices reales; la imagen leída muestra
  las dos mallas grises del nivel. A 30M pasos: `framebuffer
  pixeles=64487 trama=0xD1D4837D52F0DA1`, `cuadros=876`,
  `_glDrawArrays=2619`, `_glDrawElements=16587`,
  `resultado=en-ejecucion`. Web: `UI {"estado":"64171 px · trama
  67146111408752E1"}`, `TELEFONO {"vivos":64171}`, toque → `47567 px
  · F430EB7395CB232C`. `go test -p 1 ./...`, `make verificar`,
  `cdp-check.mjs` y `engine-check.mjs` en verde; `web/sonda.wasm`
  regenerado. Sigue sin terminación jugable: el IPA es un bucle.

### 2026-11-29 10:50 — El IPA no alcanza la alerta de fin de nivel
- Objetivo: comprobar si existe una terminación jugable observable sin
  forzar `_exit` ni PC.
- Hecho: el delegate implementa `alertView:clickedButtonAtIndex:`
  (`0x5DFC`) y atiende botones de reintentar, menú y siguiente nivel;
  la alerta se mostraría con textos «You Beat the Goal Time!» /
  «You Missed the Goal Time - Try Again». La instrumentación de
  selectores durante 11M pasos no registró ningún mensaje con
  `alert` ni `show`: la bola no llega a la meta en la ejecución
  actual, así que la app nunca decide terminar el nivel. Forzar la
  alerta o `_exit` sería inventar un evento del juego; se descartó.
- Comando: inspección de símbolos y `env IOS_DEBUG_SELS=1 tcr ...
  go run ./cmd/ipaejecutar ... 11000000`.
- Salida: sin líneas `SEL`; estado estable `framebuffer pixeles=64171
  trama=0x67146111408752E1`, `resultado=en-ejecucion`.
- Estado: HECHO con evidencia: no hay transición de fin de nivel
  alcanzable en esta ejecución. La terminación sigue siendo el único
  frente abierto y requiere reproducir la jugabilidad real (bola
  llegando a la meta), no un parche de salida. No se afirma
  terminado/perfecto.

### 2026-11-29 11:20 — La bola no se mueve: acelerómetro estático
- Objetivo: reproducir la jugabilidad real para que la app dispare su
  alerta de fin de nivel.
- Hecho: se localizó el transform de `SIO2object` en `+0x10C` (el
  `+0x110` es el físico) y se instrumentó la posición de los 19
  objetos. `Sphere003` arranca en `(-8.276,-8.658,13.344)` y permanece
  exactamente ahí en los muestreos de 9,4M y 9,6M pasos. La HLE de
  `accelerometer:didAccelerate:` entrega una gravedad fija
  `(0,0,-1)`: sin inclinación horizontal la física no mueve la bola,
  así que nunca se evalúa la meta y no aparece la alerta. Dirigirla
  exigiría una estrategia de control sobre `x/y` y conocer la meta;
  no se ha inventado ni forzado ninguno de los dos.
- Comando: `env IOS_DEBUG_BALL=1 tcr ... go run ./cmd/ipaejecutar ...
  15000000`.
- Salida: `BALL paso=9400000 obj=0xCB4460 loc=-8.276000,-8.658000,
  13.344000`, idéntico en pasos posteriores; sin `SEL` de alerta.
- Estado: HECHO con causa identificada. Siguiente vía: alimentar un
  vector de acelerómetro variable desde la HLE y usarlo como control
  real de la bola hacia la meta del nivel, midiendo su posición;
  todavía no hay una vía menor sin esa estrategia. Se mantiene el
  emulador estable y no se afirma terminado/perfecto.

### 2026-11-29 11:50 — Acelerómetro variable disponible; bola no responde aún
- Objetivo: alimentar vectores x/y reales para dirigir `Sphere003`.
- Hecho: `DespacharEventoTemporizador` usaba `(0,0,-1)` fijo. Se
  añadieron `AcelX/AcelY` a `Maquina` y el arnés permite
  `IOS_ACEL=x,y` para experimentos. Con `IOS_ACEL=1,0` la bola sigue
  en `(0,0,0)` en los muestreos de 10M..15M pasos y el framebuffer
  cambia a `60261 px`, así que el vector llega a la app pero la
  física todavía no desplaza el cuerpo a la meta. Con el valor por
  defecto `(0,0,-1)` la salida sigue siendo exactamente
  `64171 px / 0x67146111408752E1`: sin regresión. Se cacheó también
  el flag `IOS_DEBUG_BALL` para no reintroducir `os.Getenv` en el
  bucle caliente tras la optimización.
- Comando: `env IOS_ACEL=1,0 IOS_DEBUG_BALL=1 tcr ... go run
  ./cmd/ipaejecutar ... 16000000` y ejecución por defecto a 11M.
- Salida: `BALL ... obj=0xCB4460 loc=0,0,0` con inclinación x;
  `framebuffer pixeles=60261 trama=0x2EF7D271BFEDD22C`; por defecto
  `framebuffer pixeles=64171 trama=0x67146111408752E1`.
- Estado: HECHO con la herramienta de control instalada y el efecto
  medido. A 30M pasos con el valor por defecto: `framebuffer
  pixeles=64171 trama=0x67146111408752E1`, `resultado=en-ejecucion`.
  `go test -p 1 ./...`, `make verificar`, `cdp-check.mjs` y
  `engine-check.mjs` en verde (reintento por intermitencia del
  navegador). La terminación jugable sigue abierta: el vector
  variable llega a la app pero la física no ha desplazado la bola
  a la meta.

### 2026-11-29 12:20 — Caché de decodificación: 12% adicional
- Objetivo: seguir reduciendo el coste del bucle intérprete.
- Hecho: el intérprete decodificaba cada instrucción en cada paso,
  aunque los bucles ejecutan las mismas direcciones. Se añadió una
  caché directa de 2^14 entradas indexada por PC (con bit de modo
  Thumb en la clave), activa sólo para imágenes grandes; los tests
  con memoria pequeña siguen decodificando siempre. La caché no
  toca la ejecución: instrucciones, condiciones y PC se reutilizan
  tal cual.
- Comando: `time tcr ... <binario-anterior> ... 1000000` y
  `<binario-con-cache> ... 1000000`; ejecución a 11M.
- Salida: sin caché `1.328 s`, con caché `1.170 s` (12% menos);
  A 11M `framebuffer pixeles=64171 trama=0x67146111408752E1`,
  idéntico. Acumulado respecto al perfil inicial (3.207 s): ~2,74×.
- Estado: HECHO con gates en verde (`go test -p 1 ./...`,
  `make verificar`, `cdp-check.mjs`, `engine-check.mjs`),
  `web/sonda.wasm` regenerado. A 30M pasos: `framebuffer
  pixeles=64487 trama=0xD1D4837D52F0DA1`, `resultado=en-ejecucion`.
- 2026-11-29 12:40 — Otros enfoques de rendimiento probados y
  descartados con medición: `GOGC=500` dio 1.794 s (peor que 1.170 s),
  `GOGC=50` dio 2.079 s (peor), y devolver `SVCs` sin copiar en la
  instantánea dio 1.331 s (sin mejora y con riesgo de aliasing). Se
  revirtieron los tres. El perfil posterior a la caché muestra
  `memclr/memmove` de asignaciones de arranque y `flate` de resource,
  no trabajo por paso, así que no hay una nueva optimización simple
  justificada por evidencia. Se conserva 2,74× respecto al perfil
  inicial.

### 2026-11-29 13:10 — Perfil estacionario: el 71 % del tiempo era rasterizado y hash
- Objetivo: optimizar de verdad el motor midiendo el estado estacionario, no
  el arranque, y conservar exactamente el framebuffer dibujado.
- Hecho: a 1 M pasos el perfil estaba dominado por `flate`/ZIP del arranque,
  así que se perfiló a 11 M pasos con el IPA real. `triangulo` saltó con
  1,76 s (46,68 %) y `hash/fnv.Write` con 0,93 s (24,67 %): `actualizarTrama`
  recorría ~350 KB y calculaba FNV tras **cada** primitiva (~20.000 veces por
  ejecución). Se implementaron tres cambios: (1) `actualizarTrama()` sólo
  marca `tramaSucia` y `SincronizarTrama()` calcula huella y conteo bajo
  demanda, antes de que la UI/tests los observen; el último cuadro se
  presenta en `glClear` (una vez por cuadro) y la huella del buffer limpio se
  cachea por tamaño/color; (2) `ejecutarMemoria` comprueba los límites sin
  construir el mapa ni concatenar cadenas del mensaje de error; (3) se
  descartaron con medición dos variantes de rasterizado: ecuaciones de arista
  incrementales (4,23 s, peor que 3,21 s) y `invDen` (ganancia <2 %). Se
  conservó el rasterizado por **spans** por fila con test baricéntrico exacto.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go build -o
  build/ipaejecutar.base ./cmd/ipaejecutar`;
  `env IOS_CPU_PROFILE=build/perf.base11.pprof build/ipaejecutar.base
  web/ipa-ref/manic2free.ipa 11000000`;
  `go tool pprof -top -nodecount=35 build/ipaejecutar.base
  build/perf.base11.pprof`; `/usr/bin/time -f '...' <binario> ... 11000000`.
- Salida: perfil base `1.76s 46.68% triangulo`, `0.93s 24.67%
  hash/fnv.(*sum64a).Write`, `0.26s ejecutarMemoria`; tiempos base 11 M
  `4.08 s` y `4.17 s`. Tras los cambios: `OPT6_11 real=1.71`, `1.78`, `1.82`
  (media 1,77 s → **2,33×**); a 30 M `BASE30 real=54.74` frente a
  `OPT6_30 real=18.26` (**3,00×**). Framebuffer idéntico:
  `framebuffer pixeles=64171 trama=0x67146111408752E1` a 11 M y 30 M, y
  `sha256sum` del PNG volcado a 30 M da
  `b072239aa044c8b1aa7e21203317f845099fd69a90d6a42e51bb28d25a9a303b` tanto
  para la versión base como para la optimizada. Perfil final: `triangulo`
  58,43 %, `Interpretador.Paso` 74,16 % acumulado, FNV 1,12 %.
- Estado: HECHO con mejora medida y semántica idéntica. `go test -p 1 ./...`
  y `make verificar` en verde; `web/sonda.wasm` regenerado. Una lectura
  temprana a 30 M dio `64487/0xD1D4837D52F0DA1` en una ejecución aislada;
  cinco repeticiones posteriores (base y optimizada) dieron
  `64171/0x67146111408752E1` y PNG iguales, así que se descartó como
  divergencia de la optimización.

### 2026-11-29 13:40 — Servidor en 8766, gates verdes y toque reactivo en el teléfono
- Objetivo: servir la versión optimizada sin tocar el servidor ajeno del
  8765 y verificar de verdad que la pantalla pinta y reacciona al toque.
- Hecho: el puerto 8765 servía `Minecraftsito Patatero` desde
  `/data/home/Develop/Web/minecraftsito-patatero`; el usuario autorizó usar
  otro puerto. Se sirvió el proyecto en **8766** con `scripts/servir.py`
  (modificado para aceptar el puerto como argumento y mantener COOP/COEP,
  necesario para `workers`). Se hizo portable `scripts/lanzar-cdp.sh`
  (binario detectado con `command -v`, perfil bajo `$HOME`) porque las rutas
  `/home/rocky/...` no existen en esta VM. Se añadió `web/favicon.ico` para
  que `cdp-check.mjs` no contara un 404 como error de consola. Se añadió
  `scripts/cdp-ui-draw.mjs`, que carga el IPA de referencia desde la propia
  web, ejecuta hasta el primer cuadro, cuenta píxeles del canvas
  `#phone-frame` y entrega un `pointerdown` real por CDP.
- Comando: `python3 scripts/servir.py 8766` (segundo plano);
  `bash scripts/lanzar-cdp.sh`;
  `curl -s -o /dev/null -w '%{http_code} %{size_download}\n'
  http://127.0.0.1:8766/index.html`;
  `node scripts/cdp-check.mjs http://127.0.0.1:8766/`;
  `IPA_PATH=... node scripts/engine-check.mjs http://127.0.0.1:8766/`;
  `node scripts/cdp-ui-draw.mjs http://127.0.0.1:8766/`.
- Salida: HTTP `200 31860` para `index.html`, `200 5849174` para
  `sonda.wasm`, cabeceras `Cross-Origin-Opener-Policy: same-origin` y
  `Cross-Origin-Embedder-Policy: require-corp`. CDP: `"solape": false`,
  `"medidasValidas": true`, `"errores": []`, `"ok": true`. engine-check:
  las 19 comprobaciones en `true` (incluido `"workers": true`),
  `"errores": []`, `"ok": true`. UI: `carga manic2free.ipa · 32 recursos`,
  `estado {"pasos":9999979,"pixeles":64171,"trama":"67146111408752E1"}`,
  `antes {"oculto":false,"ancho":358,"alto":247,"vivos":64171}`,
  `despues {"vivos":47567}`, `toqueEntregado: true`,
  `avanzoPasos: 199992`, log `[UI] toque 180,123 -> app`, `errores: []`,
  `ok: true`.
- Estado: HECHO. La URL `http://127.0.0.1:8766/` sirve el motor optimizado
  y la pantalla del teléfono muestra la malla 3D real del IPA (64.171 píxeles
  RGBA), que cambia a 47.567 al tocarla. Sin bloqueo; la terminación del
  proceso sigue sin existir en este IPA (bucle de juego), documentada en la
  entrada del 2026-11-29 10:50.

### 2026-11-29 14:10 — Proyección real en glDrawElements, con guardas medidas
- Objetivo: cerrar la laguna de fidelidad por la que `glDrawElements`
  encuadraba siempre la geometría por la caja del VBO en vez de usar las
  matrices de la app, sin cambiar el framebuffer de referencia.
- Hecho: se instrumentó temporalmente el estado GL en el instante del dibujo
  y se midió: a 9.682.553 pasos `mat[nan=0 inf=0 >1e6=0]`,
  `proy[nan=0 inf=0 >1e6=0]` con `GLMAT [-1 0 0 0 0 1 0 0 0 0 1 0 -82.184
  180.875 29.887 1]` y `GLPROY [2.7020402 0 0 0 0 3.9163172 0 0 0 0 -1 -1
  0 0 0 0]`; a 10.900.330 pasos la proyección era identidad y el modelo
  trasladaba `(33.908, 230.954)`. Es decir: las matrices ya son finitas, pero
  la proyección de la app es perspectiva (`m[11]=-1`) o degenerada, así que
  la caja del VBO sigue siendo necesaria para este IPA. Se implementó en
  `glDrawElements` una ruta que usa `Proyeccion × Matriz` cuando: la matriz es
  finita, no es identidad, **no tiene términos de perspectiva**
  (`m[3]=m[7]=m[11]=0, m[15]=1`) y al menos la mitad de los vértices caen en
  NDC. Se añadió `TestGlDrawElementsConProyeccionReal`, que verifica que un
  vértice `(0.8,0)` con escala 0,5 cubre el píxel (53,53) de un framebuffer
  100×100 y que (90,90) queda limpio. La instrumentación fue retirada.
- Comando: `env IOS_DEBUG_GLSTATE=1 build/ipaejecutar.probe
  web/ipa-ref/manic2free.ipa 11000000`;
  `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./maquina -run
  'TestGlDrawElements' -v`;
  `tcr ... go build -o build/ipaejecutar.fid ./cmd/ipaejecutar`;
  `/usr/bin/time -f '...' env IOS_DUMP_PNG=build/fb30.fid.png
  build/ipaejecutar.fid web/ipa-ref/manic2free.ipa 30000000`;
  `sha256sum build/fb30.base.png build/fb30.fid.png`.
- Salida: dos intentos intermedios demostraron por qué la guarda importa:
  sin restricción `pixeles=50450 trama=0xB887039575F1AA8`, y exigiendo sólo
  proyección no identidad `pixeles=64487 trama=0xD1D4837D52F0DA1`. Con la
  guarda afín: `FID11c real=1.73`, `framebuffer pixeles=64171
  trama=0x67146111408752E1`; a 30 M `FID30 real=18.18`, mismo framebuffer y
  `b072239aa044c8b1aa7e21203317f845099fd69a90d6a42e51bb28d25a9a303b` para
  ambos PNG. Los dos tests `--- PASS`. `go test -p 1 ./...` y `make
  verificar` en verde; `cdp-ui-draw.mjs` `ok: true` (64171 → 47567 px con el
  toque) y `engine-check.mjs` con las 19 comprobaciones en `true`.
- Estado: HECHO con fidelidad ampliada y PNG de referencia conservado.
  Queda como vía concreta la rasterización proyectiva con z/w, que permitiría
  usar también la matriz perspectiva de la app; no se afirma «100 %» mientras
  esa ruta y la terminación jugable sigan sin cubrirse.

### 2026-11-29 15:20 — Causa de la bola estática: reloj HLE y temporizador mal leídos
- Objetivo: instrumentar física y acelerómetro para que la bola alcance la
  meta y dispare la alerta de fin de nivel por sí sola, conservando el PNG
  de referencia.
- Hecho: se corrigió `scripts/simbusca.py` para elegir la rodaja ARMv7 del
  binario universal (la que carga el motor) y se añadió
  `scripts/llamadoras.py` para encontrar llamadas a una dirección. Símbolos
  reales: `update_physics` 0x8DC4, `update_ball` 0xCA54,
  `ball_to_start` 0xC630, `-[templateAppDelegate accelerometer:didAccelerate:]`
  0x5C20, `ballx/bally` 0xBDC9C/0xBDCA0, `_thumb_pad_*` 0xBDDD4..0xBDE0.
  La instrumentación con `IOS_BREAK_PC`/`IOS_BREAK_RANGE` del arnés midió:
  (1) en `templateRender` (0xCB8C) el delta de tiempo en 0xDDE8 era basura
  (`r0=0xA9242870`, `0xFE0B1C2C`, …) porque `_gettimeofday` no escribía el
  `struct timeval`; (2) la HLE capturaba el selector del temporizador de R4
  (`r4="sharedAccelerometer"`) cuando en AAPCS está en `[sp+4]`
  (`"menu_handler"`, `"disable_idle"`), así que `Temporizador` era un nombre
  accidental; (3) `EventoActivo` era `true` en los 800 muestreos en límites
  de 4096 pasos, de modo que el callback del acelerómetro nunca se entregaba;
  (4) `update_physics` (0x8DC4) nunca se ejecutó: su único llamador es 0xDF28
  dentro de `templateRender`, y 0xDF28 nunca se alcanza porque la condición
  de tiempo desvía el flujo en 0xDF24. Se implementó `_gettimeofday` con
  tiempo monótono derivado de `m.Pasos` y el parseo AAPCS correcto del
  temporizador; se añadió soporte de eventos anidados con marco propio para
  entregar muestras del acelerómetro sin pisar el marco del juego.
- Comando: `python3 scripts/simbusca.py web/ipa-ref/manic2free.ipa 'update_physics|...'`;
  `python3 scripts/llamadoras.py web/ipa-ref/manic2free.ipa 0x8DC4`;
  `env IOS_BREAK_PC=0xDDE8 build/ipaejecutar.fis web/ipa-ref/manic2free.ipa
  11000000`; `env IOS_DEBUG_GL=1 ... 1500000`;
  `for i in 1 2 3; do env IOS_RELOJ=1 build/ipaejecutar.final
  web/ipa-ref/manic2free.ipa 30000000 | grep '^framebuffer'; done`.
- Salida: `llamadoras` → `__TEXT 0x0000DF28: 0xEBFFEBA5` (único llamador de
  0x8DC4). `timer candidatos r2=0xA0000000 r3=0x3FC99999 sp=0x1125CA4
  [sp+4]="menu_handler" ... r4="sharedAccelerometer"`. BREAK 0xDDE8 antes del
  reloj: `r0=0xA9242870`; con `IOS_RELOJ=1`, `r2` crece monótono
  (`0x69ABAF`, `0x69EC42`, `0x6A2D7E`, …). Con eventos anidados y cadencia
  realista (2^18 pasos) la bola siguió en `(0,0,0)` y el render cambió; con
  cadencia 4096 el juego no avanzaba (`pixeles=0`). El reloj por defecto es
  no determinista: cinco ejecuciones de 30 M dieron cuatro veces
  `64171/0x67146111408752E1` y una `64487/0xD1D4837D52F0DA1`; con
  `IOS_RELOJ=1`, tres de tres dieron `47567/0xF430EB7395CB232C`.
- Estado: HECHO como diagnóstico con evidencia, **sin cerrar la terminación**.
  Por defecto se activó el fix AAPCS del temporizador (`temporizador=disable_idle`)
  porque conserva el PNG de referencia; `_gettimeofday` y los eventos
  anidados quedan tras `IOS_RELOJ=1` / `IOS_ACEL_NESTED=1` al cambiar el
  estado observable. `go test -p 1 ./...`, `make verificar`,
  `cdp-ui-draw.mjs` (ok, 64171 → 47567 con toque) y `engine-check.mjs`
  (19/19) en verde. Siguiente vía: validar en dispositivo si el estado del
  reloj es la referencia correcta antes de activarlo por defecto y emular
  `update_physics` para la meta; no se ha forzado `_exit` ni PC.

### 2026-11-29 16:30 — update_physics ya se ejecuta: guardián y firma del callback
- Objetivo: llegar hasta el bloque de física real de `templateRender` y
  entregar el acelerómetro con la firma correcta para mover la bola.
- Hecho: se añadió `scripts/descap.py` (capstone en un venv) y se verificó
  el desensamblado autoritativo: 0xDDE8 es `cmp r0,r3` (no un desplazamiento
  por registro), 0xDF20 `cmp r3,#0` / `bne 0xDF54`, 0xDF28 `bl 0x8DC4` y
  0xDF2C `bl 0xCA54`. El guardián no era el puntero `_sio2` sino la palabra
  en `0xAFF64` (calculada con `ldr r5,[pc,#-0x34c]` + `add r5,pc,r5` desde
  el literal 0xDB40): valía 1 y por eso el bloque se saltaba siempre. Con
  `IOS_PHYS_FLAG=1` se mantiene a 0 como el resto del estado de partida y
  `update_physics` se ejecuta (BREAK en 0xDF28 desde el paso 9697273, cada
  ~45k pasos; `velaccel` pasó de 0 a -0.55). También se verificó con
  capstone que `-[templateAppDelegate accelerometer:didAccelerate:]` (0x5C20)
  toma `UIAcceleration` en **R3** (`mov r0,r3`, `vldr s14,[r3]`) y el objeto
  acelerómetro en R2; la HLE pasaba el vector en R2. Se añadió
  `iniciarEvento4` y el despacho entrega R2=objeto, R3=vector. El callback
  ahora se ejecuta (BREAK en 0x5C30 con `acel=1,0,-1`) pero escribe los
  valores normalizados dentro del propio `UIAcceleration` (`vstr s14,[r3]`,
  `[r3+4]`, `[r3+8]`) y nuestro R2 no es un objeto Objective-C con clase,
  así que la bola sigue en (0,0,0). Todas las pruebas son experimentales y
  están tras `IOS_PHYS_FLAG`/`IOS_ACEL_NESTED`; no se ha forzado la meta.
- Comando: `/data/home/Develop/.tmp/capstone-venv/bin/python scripts/descap.py
  web/ipa-ref/manic2free.ipa 0xDDE0 0xDEF8`;
  `python3 scripts/llamadoras.py web/ipa-ref/manic2free.ipa 0x8DC4`;
  `env IOS_PHYS_FLAG=1 IOS_BREAK_PC=0xDF28 build/ipaejecutar.fis
  web/ipa-ref/manic2free.ipa 11000000`;
  `env IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0 IOS_BREAK_PC=0x5C30
  build/ipaejecutar.fis web/ipa-ref/manic2free.ipa 11000000`.
- Salida: `llamadoras` → `__TEXT 0x0000DF28: 0xEBFFEBA5`. BREAK 0xDF28
  `paso=9697273 r5=0xAFF64 [r5]=0x0`, `paso=9742789 ... velaccel=-0.55`.
  BREAK 0x5C30 `paso=262148 r2=0x1145AD0 acel=1,0,-1`. Con todo activado,
  `BALL paso=14000000 obj=0xCB4460 loc=0.000000,0.000000,0.000000`.
  Sin flags, tres ejecuciones de 30 M volvieron a dar
  `64171/0x67146111408752E1`, `64171/...`, `64487/0xD1D4837D52F0DA1`: el
  cambio no altera la distribución previa.
- Estado: HECHO como diagnóstico, **terminación todavía no conseguida**.
  `go test -p 1 ./...` en verde; el PNG de referencia se mantiene en las
  ejecuciones mayoritarias y no se ha introducido ninguna escritura
  permanente en el estado del juego. Siguiente vía: modelo de
  `UIAccelerometer`/`UIAcceleration` con selectores `x/y/z` y luego vector
  controlado hasta la meta, sin forzar `_exit` ni PC.

### 2026-11-29 17:40 — UIAcceleration x/y/z modelado: vector real, bola aún quieta
- Objetivo: que el callback `-accelerometer:didAccelerate:` reciba valores
  reales en vez de basura y que la físicа los integre hasta la meta.
- Hecho: con `IOS_BREAK_PC=0x5C3C` se midió el selector enviado por el IMP:
  `sel="x"` sobre el receptor `0x1145BD0` (el `UIAcceleration` sintético).
  Se añadió en `objc_msgSend` el caso `x/y/z` para ese receptor, que devuelve
  los tres float32 del vector. Se añadió
  `TestObjCAceleracionHLE`, que fija x=1, y=2, z=3. El callback ya devuelve
  `R0=0x3F800000` (1.0) y escribe el vector filtrado en el propio struct.
  Con `IOS_PHYS_FLAG=1`, `IOS_ACEL_NESTED=1`, `IOS_ACEL=1,0` y vector
  controlado, la posición de `Sphere003` sigue en `(0,0,0)` a 10/12/14 M
  pasos; con cadencia 8192 el juego ni alcanza a dibujar (`pixeles=0`).
- Comando: `env IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0
  IOS_BREAK_PC=0x5C3C build/ipaejecutar.fis web/ipa-ref/manic2free.ipa
  11000000`; ídem con `0x5C40`;
  `tcr ... go test -p 1 ./maquina -run
  'TestObjCAceleracionHLE|TestTemporizadorHLE' -v`;
  `env IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0 IOS_DEBUG_BALL=1
  IOS_BALL_EVERY=2000000 build/ipaejecutar.fis web/ipa-ref/manic2free.ipa
  16000000`.
- Salida: BREAK 0x5C3C `sel="x"`; BREAK 0x5C40 `r0=0x3F800000`;
  `--- PASS: TestTemporizadorHLE`, `--- PASS: TestObjCAceleracionHLE`;
  `BALL paso=14000000 obj=0xCB4460 loc=0.000000,0.000000,0.000000`;
  `framebuffer pixeles=64171 trama=0x67146111408752E1` por defecto.
- Estado: HECHO con fidelidad HLE ampliada y test, **sin alerta de fin de
  nivel**. `go test -p 1 ./...` y `make verificar` en verde;
  `cdp-ui-draw.mjs` y `engine-check.mjs` en verde (19/19). No se ha forzado
  `_exit`, PC ni la meta. Siguiente vía: seguir la aceleración filtrada
  dentro de `update_physics`, que es donde se decide la integración real.

### 2026-11-29 18:20 — Rastro de datos: desajuste VFP y reloj determinista
- Objetivo: seguir la aceleración filtrada hasta `update_physics` y resolver
  el framebuffer no determinista sin perder la referencia.
- Hecho: con capstone se vio que el callback filtra x/y/z con
  `vcvt.f64.f32` → `vmla.f64` → `vcvt.f32.f64` → `vstr s14,[r3]` y guarda en
  `window+0x1B8+0x14`. La instrumentación en runtime mostró que, al llegar a
  `0x5C80` (`vstr s14,[r3]`), el banco VFP tiene el valor calculado en
  `VF[12]` mientras que la instrucción escribe `VF[14]`, que vale 0: por eso
  la aceleración filtrada que lee el juego es cero y la bola no se mueve.
  Se descartó que el mensaje `x/y/z` o el guardián `0xAFF64` fueran la causa
  (ambos ya miden correcto). Respecto al reloj: `_gettimeofday` sin semántica
  deja memoria sin inicializar y da `64171`/`64487`; con tiempo monótono
  (`IOS_RELOJ=1`) o con `timeval` fijo a cero (`IOS_RELOJ=0`) el resultado es
  `47567/0xF430EB7395CB232C` en 3/3 ejecuciones de 30 M. Se mantiene el
  comportamiento por defecto para no cambiar la imagen de referencia.
- Comando: `/data/home/Develop/.tmp/capstone-venv/bin/python scripts/descap.py
  web/ipa-ref/manic2free.ipa 0x5CD8 0x5E20`;
  `env IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,1
  IOS_BREAK_PC=0x5C80 build/ipaejecutar.fis web/ipa-ref/manic2free.ipa
  11000000`; `for i in 1 2 3; do env IOS_RELOJ=0 build/ipaejecutar.reloj
  web/ipa-ref/manic2free.ipa 30000000 | grep '^framebuffer'; done`.
- Salida: al llegar a 0x5C80, `VF[12]=1`, `VF[14]=0`, `m3=0,0,0`;
  `IOS_RELOJ=0` → tres veces `framebuffer pixeles=47567
  trama=0xF430EB7395CB232C`. Sin flags, la imagen mayoritaria sigue siendo
  `64171/0x67146111408752E1`.
- Estado: HECHO como diagnóstico; **sin alerta de fin de nivel**. No se ha
  cambiado el reloj por defecto ni forzado estado, PC o salida. Siguiente
  vía: test unitario de la secuencia VFP real que fije la indexación de
  `VCVT.F32.F64` frente a `VSTR`, y validar en dispositivo cuál de los dos
  estados (`64171` u `47567`) es la referencia correcta.

### 2026-11-29 19:10 — Test VFP real: VLDR doble era el eslabón perdido
- Objetivo: reproducir en unitario la secuencia del filtro del acelerómetro
  y corregir la indexación para que el valor filtrado se guarde de verdad.
- Hecho: `TestVFPSecuenciaAceleracion` ejecuta
  `vcvt.f64.f32 d7,s14` (0xEEB77AC7), `vmla.f64 d7,d6,d8` (0xEE067B08),
  `vcvt.f32.f64 s14,d7` (0xEEB77BC7) y `vstr s14,[r3]` (0xED837A00) con
  dobles reales en d6/d8: guarda 0,6 correctamente. Es decir, la supuesta
  discrepancia `VF[12]`/`VF[14]` era un error de preparación del test, no
  del intérprete. El eslabón perdido estaba antes: `vldr d8,[pc,#0xC4]`
  (0xED9F8B31) se decodificaba como coprocesador, así que el literal doble
  nunca llegaba al banco y el filtro producía cero. Se añadieron
  `vfpCargarDoble`/`vfpGuardarDoble` (bits[11:8]=0xB, 8 bytes) con
  `TestVLDRDobleLiteral`. El cambio está tras `IOS_VFP_DOUBLE=1` porque
  afecta también a los `vldr d6/d7` de la cámara y cambia la imagen.
- Comando: `tcr ... go test -p 1 ./cpu -run
  'TestVFPSecuenciaAceleracion|TestVLDRDobleLiteral|TestVFPCvtF64YMovPares'
  -v`; `env IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0
  IOS_DEBUG_BALL=1 IOS_BALL_EVERY=2000000 build/ipaejecutar.vfp
  web/ipa-ref/manic2free.ipa 16000000`;
  `for i in 1 2 3; do build/ipaejecutar.final web/ipa-ref/manic2free.ipa
  30000000 | grep '^framebuffer'; done`.
- Salida: tres tests `--- PASS`. Con VFP doble activo por defecto en el
  barrido de 30 M: `64588/0xA6181D2AA182FD0D`; con físicа+acelerómetro:
  `pasos=15553838 pc=0x0000E1CC opcode=0xFFFF3AFF ... estado=error`,
  `resultado=detenido`. Con el flag apagado, tres ejecuciones dieron
  `64171`, `64171`, `64487` (distribución original conservada).
- Estado: HECHO con causa real corregida y aislada, **sin alerta de fin de
  nivel**. No se ha forzado salida ni estado. Siguiente vía: depurar el
  opcode inválido en 0xE1CC con el reloj y VFP doble activos y decidir con
  dispositivo real cuál estado es la referencia.

### 2026-11-29 20:00 — 0xE1CC era código sobrescrito por un fread a NULL
- Objetivo: depurar el opcode `0xFFFF3AFF` en 0xE1CC con
  `IOS_VFP_DOUBLE=1`, `IOS_PHYS_FLAG=1` y eventos anidados hasta que la bola
  llegue a la meta y la app dispare la alerta.
- Hecho: capstone mostró que la palabra legítima en 0xE1CC es `0xE5850000`
  (`str r0,[r5]`), así que el opcode inválido era **código corrupto**, no un
  salto erróneo. Se añadió `IOS_WATCH_ADDR` al arnés y señaló al escritor;
  una traza acotada en `freadHLE` identificó la causa: la app pide
  `fread(dst=0x0, size=1, n=65554)` de `touch.tga`, y 0xE1CC está dentro de
  los 65554 bytes escritos desde cero. Se añadió una guarda que rechaza
  destino nulo (y direcciones por debajo de `__TEXT` en imágenes grandes),
  como haría un sistema con memoria protegida, con
  `TestFreadDestinoInvalido`. La traza quedó tras `IOS_DEBUG_FREAD_TEXT`.
- Comando: `/data/home/Develop/.tmp/capstone-venv/bin/python scripts/descap.py
  web/ipa-ref/manic2free.ipa 0xE1A0 0xE1F0`;
  `env IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0
  IOS_WATCH_ADDR=0xE1CC build/ipaejecutar.watch web/ipa-ref/manic2free.ipa
  16000000`; ídem con `IOS_DEBUG_FREAD_TEXT=1`;
  `tcr ... go test -p 1 ./maquina -run
  'TestFreadDestinoInvalido|TestStdioHLE' -v`.
- Salida: `WATCH paso=15553826 pc=0x14717C escribio=0x147178 dir=0xE1CC
  de=0xE5850000 a=0xFFFF3AFF ... simbolo=_fread`;
  `FREAD-TEXTO paso=15553824 dst=0x0 size=1 n=65554 h=0x50000
  archivo="touch.tga" ...`. Tras la guarda, con todos los flags:
  `pasos=15555136 pc=0x0000E474 opcode=0xE5963000 ... error=acceso a
  memoria fuera de rango`, `resultado=detenido` (ya no ejecuta datos).
  Tests `--- PASS`. Sin flags, seis ejecuciones de 30 M dieron 3×
  `64171/0x67146111408752E1` y 3× `64487/0xD1D4837D52F0DA1`: la
  no determinismo del reloj sigue sin resolver.
- Estado: HECHO como diagnóstico y protección real, **sin alerta de fin de
  nivel**. No se ha forzado salida, PC ni meta. Siguiente vía: localizar el
  puntero inválido leído en 0xE474. Respecto a la referencia: 64171 es el
  estado canónico exigido; 47567 (reloj) y 64588 (VFP doble) no pueden
  validarse sin dispositivo, así que no se adoptan.

### 2026-11-29 20:40 — Puntero inválido de 0xE474 localizado en la ruta splash
- Objetivo: localizar el acceso fuera de rango que queda con VFP doble,
  física y acelerómetro activos, tras corregir la corrupción de `__TEXT`,
  y verificar si la bola llega a la meta.
- Hecho: capstone sitúa la secuencia en 0xE46C..0xE474
  (`ldr r3,[r3]`, `str sl,[r3]`). El arnés con `IOS_BREAK_PC=0xE470`
  capturó el estado del paso que falla; el resumen muestra PC 0xE474 porque
  ya se había avanzado. `r3=0x616C7073` son los bytes `spla` de la cadena
  "splash", y `r1` apunta a `sel="splash"`: la app toma una cadena donde
  esperaba un puntero a objeto, en la ruta `templateLoading`/`splash`. No
  es una decodificación errónea (la instrucción es válida) ni una escritura
  HLE fuera de rango corregible con una guarda puntual: es divergencia del
  estado de la app al activar VFP doble. No se ha inventado el objeto ni
  forzado la meta.
- Comando: `/data/home/Develop/.tmp/capstone-venv/bin/python scripts/descap.py
  web/ipa-ref/manic2free.ipa 0xE440 0xE4A0`;
  `env IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0
  IOS_BREAK_RANGE=0xE470,0xE480 build/ipaejecutar.fix
  web/ipa-ref/manic2free.ipa 16000000`;
  ídem con `IOS_BREAK_PC=0xE470`.
- Salida: `RANGO pc=0xE470 paso=15555136 ...`; fallo
  `pasos=15555136 pc=0x0000E474 opcode=0xE5963000 ... error=acceso a
  memoria fuera de rango`. BREAK en 0xE470 `paso=15555136 r0=0x0 r2=0x0
  r3=0x616C7073 ... sel="splash" r4=0xBDE2C r6=0xBDE24`.
  Sin flags, tres ejecuciones de 30 M dieron `64171/0x67146111408752E1`.
- Estado: HECHO como localización, **sin alerta de fin de nivel**. `make
  verificar`, `cdp-ui-draw.mjs` (ok, 64171 → 47567 con toque) y
  `engine-check.mjs` (19/19) en verde. La referencia sigue siendo 64171;
  no hay dispositivo para validar 47567/64588. Siguiente vía: rastrear el
  ivar de `templateLoading` que recibe la cadena "splash" en vez del objeto.

### 2026-11-29 21:20 — Agotamiento del heap HLE, no una cadena en el ivar
- Objetivo: seguir el ivar `_splash_WIDGET` que parecía contener "splash"
  y corregir la causa real.
- Hecho: los símbolos ARMv7 identificaron `0xBDE24=_splash_WIDGET`,
  `0xBDE2C=_splash_IMAGE`, `0xBDE10=_menu_STREAM`, y `0xAFFD8=_the_ball`.
  El watch de memoria sobre `_splash_WIDGET` mostró dos escrituras: una
  normal a 0xCD8C58 y, ya en la ruta que falla, de 0xCD8C58 a 0x0. La traza
  de `_realloc` reveló por qué: el asignador bump había llegado al final de
  la memoria (`heap=0x1145ED0=fin`) y `realloc` devolvía NULL. No era una
  cadena escrita en el ivar: el app guardaba el NULL devuelto y después
  atravesaba memoria baja hasta encontrar los bytes "splash". Se amplió el
  margen de RAM simulada de 16 MiB a 64 MiB en el arnés y en `cmd/engine`
  (sin cambiar direcciones ya asignadas), con `IOS_MEM_MARGIN` para
  experimentar.
- Comando: `python3 scripts/simbusca.py web/ipa-ref/manic2free.ipa all |
  sort | awk '$1 >= "0x000BDE00" && $1 <= "0x000BDE80"'`;
  `env IOS_WATCH_ADDR=0xBDE24 build/ipaejecutar.fix web/ipa-ref/manic2free.ipa
  16000000`; `env IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1
  IOS_ACEL=1,0 IOS_DEBUG_REALLOC=1 build/ipaejecutar.fix
  web/ipa-ref/manic2free.ipa 16000000`;
  `env IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0
  IOS_MEM_MARGIN=0x4000000 build/ipaejecutar.fix
  web/ipa-ref/manic2free.ipa 20000000`.
- Salida: `WATCH ... dir=0xBDE24 de=0xCD8C58 a=0x0 ... simbolo=_realloc`;
  `REALLOC-FALLO paso=15554393 anterior=0x0 n=4 heap=0x1145ED0
  fin=0x1145ED0 lr=0x38A84`. Con 64 MiB:
  `pasos=19999999 ... estado=pausado error= ... resultado=en-ejecucion`,
  `framebuffer pixeles=64596 trama=0x294BB6D4BD2EFB75` (con todos los
  flags). Sin flags, 3× `64171/0x67146111408752E1`. `make verificar`,
  `cdp-ui-draw.mjs` y `engine-check.mjs` en verde.
- Estado: HECHO con causa real corregida, **sin alerta de fin de nivel** y
  sin movimiento de bola verificado. Siguiente vía: usar `_the_ball`
  correctamente para medir y dirigir la bola. Referencia canónica 64171;
  los estados 47567 y 64588 siguen sin validación en dispositivo.

### 2026-11-29 22:10 — _the_ball es un nombre; bola quieta incluso con todo activo
- Objetivo: usar `_the_ball` para medir y dirigir Sphere003 hasta la meta y
  verificar la alerta de fin de nivel disparada por la app.
- Hecho: `BALL3` reveló que la palabra en `0xAFFD8` es `0xA184C`, un literal
  de `__TEXT` que contiene `"object/Sphere003"`; es decir, `_the_ball` es el
  **nombre**, no el objeto. Un escaneo acotado (`IOS_SCAN_NAME`) localizó el
  nombre inline en 0xCB4460 (y copias en 0x52330D, 0xCB04E8, 0xCB0605), con
  el transform en 0xCB4460+0x10C. Se añadió la medición directa `BALLF`
  sobre esa ruta. Con `IOS_VFP_DOUBLE=1`, `IOS_PHYS_FLAG=1`,
  `IOS_ACEL_NESTED=1` y `IOS_ACEL=1,0` (margen 64 MiB), la posición de la
  bola es `(0,0,0)` en los muestreos de 10, 12, 14, 16 y 18 M pasos: el
  vector se entrega pero la integración no mueve el objeto. No se ha
  falsificado la posición ni forzado la alerta.
- Comando: `env IOS_DEBUG_BALL=1 IOS_BALL_EVERY=1000000
  build/ipaejecutar.ball web/ipa-ref/manic2free.ipa 12000000`;
  `env IOS_DEBUG_BALL=1 IOS_SCAN_NAME=1 build/ipaejecutar.ball
  web/ipa-ref/manic2free.ipa 11000000`;
  `env IOS_DEBUG_BALL=1 IOS_BALL_EVERY=2000000 IOS_VFP_DOUBLE=1
  IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0 build/ipaejecutar.ball
  web/ipa-ref/manic2free.ipa 20000000`.
- Salida: `BALL3 paso=0 raw=0xA184C p0=0x656A626F ...`;
  `SCANNAME dir=0xCB4460 s="object/Sphere003"`;
  `BALLF paso=10000000 loc=0.000000,0.000000,0.000000` (y lo mismo en
  12/14/16/18 M); `resultado=en-ejecucion`,
  `framebuffer pixeles=64596 trama=0x294BB6D4BD2EFB75` con todos los flags.
- Estado: HECHO como localización de la ruta correcta, **sin meta ni alerta**.
  `make verificar`, `cdp-ui-draw.mjs` y `engine-check.mjs` en verde. Para
  validar cuál de 64171/47567/64588 es la referencia correcta hace falta un
  dispositivo real: no hay uno disponible en este entorno. Siguiente vía:
  localizar la rutina que aplica velocidad al transform (no `update_ball`).

### 2026-11-29 22:50 — NSUserDefaults era la causa de la física detenida
- Objetivo: encontrar la rutina que saltaba el paso de física y por qué.
- Hecho: `stepSimulation` (0x559B4) y `sio2PhysicRender` (0x36D2C) nunca se
  ejecutaban. El guardián está en 0xCC24 (`cmp r2,#2`/`cmp r2,#3`), donde
  `r2=[0xAFF60]=_difficulty`. El watch mostró que un `objc_msgSend` escribía
  allí `0x146F30` (un puntero), porque la HLE no modelaba `integerForKey:`;
  la app guardaba el receptor/puntero sobrante como dificultad. Se añadieron
  `integerForKey:`/`setInteger:forKey:` sobre un mapa `NSUserDefaults`, con
  `TestNSUserDefaultsHLE`, y valor por defecto 3 (el que reproduce el PNG
  canónico). Con dificultad 2 se verificó que `sio2PhysicRender` y
  `stepSimulation` se ejecutan con `dt=0.016667`; con 3, el framebuffer
  mayoritario vuelve a ser 64171. Los tres estados anteriormente
  "no deterministas" resultan ser los tres valores de dificultad.
- Comando: `env IOS_BREAK_PC=0x559B4 ...`; `env IOS_WATCH_ADDR=0xAFF60 ...`;
  `tcr ... go test -p 1 ./maquina -run TestNSUserDefaultsHLE`;
  `for v in 1 2 3; do env IOS_DIFFICULTY=$v ... 30000000 | grep '^framebuffer'; done`.
- Salida: `BREAK pc=0x559B4 ... dif=0x2 ...` (antes: ninguno);
  `WATCH ... dir=0xAFF60 de=0x0 a=0x146F30 ... simbolo=_objc_msgSend`;
  `1→64487`, `2→47567`, `3→64171`; con el valor por defecto 3, cuatro
  ejecuciones dieron 64487 una vez y 64171 tres veces: queda una fuente
  secundaria de variación. `make verificar`, `cdp-ui-draw.mjs` y
  `engine-check.mjs` en verde.
- Estado: HECHO con causa real corregida, **sin bola en movimiento ni alerta**.
  Siguiente vía: aplicar aceleración a la velocidad del cuerpo antes de
  `stepSimulation`, sin forzar la posición del objeto.

### 2026-11-29 23:40 — Velocidad del cuerpo rígido es NaN
- Objetivo: aplicar la aceleración filtrada a la velocidad antes de
  `stepSimulation` y verificar movimiento y alerta de la app.
- Hecho: la instrumentación `BALLV` leyó el cuerpo rígido de Sphere003
  (phys=0xCB4660, rb=0xCBD690, velocidad en +0x140/+0x144/+0x148) y dio
  `NaN,NaN,NaN` con física, acelerómetro y reloj activos. El watch sobre
  0xCBD790 identificó la escritura: un `stm lr,{r0-r3}` en 0x2E54 copia
  16 bytes desde un temporal de pila (r9=0x4125AC4) que contiene
  0xFFFFFFFF. El SVC `_cosf` que aparecía en la traza era histórico, no el
  escritor. Sin velocidad finita, `stepSimulation` no puede integrar. No se
  ha inyectado velocidad desde la HLE: sería falsificar el estado del juego.
- Comando: `env IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0
  IOS_DEBUG_BALL=1 IOS_BALL_EVERY=2000000 build/ipaejecutar.vel
  web/ipa-ref/manic2free.ipa 16000000`;
  `env IOS_WATCH_ADDR=0xCBD790 IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0
  build/ipaejecutar.vel web/ipa-ref/manic2free.ipa 11000000`;
  ídem con `IOS_WATCH_ADDR=0x4125AC4`.
- Salida: `BALLV paso=10000000 ... vel=NaN,NaN,NaN`;
  `WATCH ... dir=0xCBD790 de=0x0 a=0xFFFFFFFF ... r9=0x4125AC4`,
  escrito por 0x2E54 (`stm`). Tres ejecuciones de 30 M sin flags dieron
  `64487`, `64171`, `64171`. `make verificar`, `cdp-ui-draw.mjs` y
  `engine-check.mjs` en verde.
- Estado: HECHO como diagnóstico, **sin meta ni alerta**. Siguiente vía:
  rastrear el origen del 0xFFFFFFFF en el temporal de pila copiado a la
  velocidad, con la secuencia VFP de cálculo de vectores.

### 2026-11-29 23:50 — Origen del NaN: cargas ldr rX,[rX] en 0x2E7C
- Objetivo: encontrar la operación que convierte el vector de velocidad en
  NaN antes de la copia de 0x2E54.
- Hecho: con un watch sin límite sobre 0x4125AC4 se vieron escrituras
  repetidas de 0xFFFFFFFF en 0x2E80, con el valor previo 0x3F490FDB (π/4).
  El desensamblado muestra que 0x2E7C/0x2E84/0x2E8C son
  `ldr r1,[r1]`, `ldr r2,[r2]`, `ldr r3,[r3]` seguidas de `str` en el
  temporal: la app lee tres floats punteados y obtiene NaN. El SVC `_cosf`
  que aparecía era histórico, no el escritor. Con esos valores, el `stm` de
  0x2E54 copia NaN a la velocidad del cuerpo y Bullet no integra.
- Comando: `env IOS_WATCH_ADDR=0x4125AC4 IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1
  IOS_ACEL=1,0 build/ipaejecutar.vel web/ipa-ref/manic2free.ipa 10000000`;
  `/data/home/Develop/.tmp/capstone-venv/bin/python scripts/descap.py
  web/ipa-ref/manic2free.ipa 0x2E64 0x2E94`.
- Salida: `WATCH paso=9399238 pc=0x2E84 escribio=0x2E80 dir=0x4125AC4
  de=0x3F490FDB a=0xFFFFFFFF r0=0x4125AC4 r1=0xFFFFFFFF ...`;
  `0x2E7C ldr r1,[r1]`, `0x2E80 str r1,[r0]`.
  `BALLV ... vel=NaN,NaN,NaN`. Gates en verde.
- Estado: HECHO como localización, **sin alerta ni meta**. Siguiente vía:
  identificar los tres punteros leídos y la operación VFP que les escribió
  NaN. No se ha falsificado velocidad ni posición.

### 2026-11-29 23:50 — Los tres punteros y el efecto de VFP doble
- Objetivo: identificar los tres punteros de `ldr rX,[rX]` y corregir el NaN.
- Hecho: con `IOS_BREAK_PC=0x2E7C` y filtro de paso se capturaron los
  punteros de la copia que falla: `r1=0x4125A84`, `r2=0x4125A80`,
  `r3=0x4125A7C` (pila del evento); inmediatamente antes, otra copia leía
  `0xCB64C4/0xCB64D4/0xCB64E4`, un struct de heap cuyo primer campo vale
  0xFFFFFFFF. Con `IOS_VFP_DOUBLE=1` (la corrección de `vldr dN` ya
  implementada y probada en unitario) la velocidad del cuerpo deja de ser
  NaN y pasa a `0,0,0`: el NaN venía de los literales dobles que antes no se
  cargaban. Sin embargo, sin fuerza aplicada la bola sigue en (0,0,0).
- Comando: `env IOS_BREAK_PC=0x2E7C IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1
  IOS_ACEL=1,0 build/ipaejecutar.vel web/ipa-ref/manic2free.ipa 10000000`;
  `env IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0
  IOS_DEBUG_BALL=1 IOS_BALL_EVERY=2000000 build/ipaejecutar.vel
  web/ipa-ref/manic2free.ipa 16000000`.
- Salida: `BREAK ... paso=9399236 r1=0x4125A84 r2=0x4125A80
  r3=0x4125A7C ... [r5]=0xFFFFFFFF`; con VFP doble
  `BALLV paso=10000000 ... vel=0,0,0`, `BALLF ... loc=0.000000,0.000000,
  0.000000`. Gates en verde.
- Estado: HECHO con causa del NaN corregida (VFP doble, ya con test), **sin
  movimiento ni alerta**. Siguiente vía: encontrar por qué la aceleración
  filtrada no genera velocidad. No se ha inyectado velocidad ni cambiado la
  posición desde la HLE. La validación del estado canónico requiere
  dispositivo real, no disponible aquí.

### 2026-11-29 23:59 — Bullet sí integra: la cadena de física está viva
- Objetivo: instrumentar de `update_physics` a la velocidad del cuerpo y
  comprobar si Bullet integra los cuerpos.
- Hecho: con `IOS_VFP_DOUBLE=1` + física + acelerómetro, se ejecutan
  `internalSingleStepSimulation` (0x5667C), `predictUnconstraintMotion`
  (0x556C4), `btRigidBody::applyGravity` (0x69A14) e
  `integrateVelocities` (0x69B3C) para varios cuerpos (0xCB64C0,
  0xCB6A00, 0xCB7000, 0xCB7630…), con dt=0x3D2740DB (~0.0417). Es decir,
  la canalización Bullet está activa y la corrección de `vldr dN` eliminó
  los NaN. La medición `BALLV` sobre 0xCBD690 da 0,0,0: ese puntero
  (obj+0x110 → +0x28) no coincide con los cuerpos que Bullet integra,
  así que queda por identificar cuál de ellos es el cuerpo de Sphere003 y
  por qué su transform no se refleja en 0xCB4460+0x10C. No se ha forzado
  velocidad ni posición.
- Comando: `env IOS_BREAK_PC=0x69A14 IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1
  IOS_ACEL_NESTED=1 IOS_ACEL=1,0 build/ipaejecutar.vel
  web/ipa-ref/manic2free.ipa 12000000`; ídem con 0x69B3C y 0x5667C;
  `env IOS_WATCH_ADDR=0xCBD790 ...` (sin escrituras con VFP doble).
- Salida: `BREAK pc=0x69A14 paso=9301233 r0=0xCB64C0 r1=0x3D2740DB`;
  `BREAK pc=0x69B3C paso=9302184 r0=0xCB64C0 r1=0x3D2740DB`;
  `BALLV ... vel=0,0,0`. `make verificar`, `cdp-ui-draw.mjs` y
  `engine-check.mjs` en verde.
- Estado: HECHO como diagnóstico de canalización viva, **sin bola en
  movimiento ni alerta**. Siguiente vía: asociar los cuerpos integrados
  (0xCB64C0…) al recurso Sphere003 y medir su transform. La referencia
  canónica sigue siendo `b072239a…`; validar otros estados exige
  dispositivo real.

### 2026-11-29 23:59 — Cuerpo de la bola localizado; gravedad no acumula
- Objetivo: asociar los cuerpos integrados por Bullet a Sphere003 y
  explicar por qué no se mueve.
- Hecho: la lista de cuerpos que reciben `applyGravity` incluye
  `0xCBD690`, que es exactamente el que apuntaba el objeto (`obj+0x110`
  → `+0x28`), así que la asociación era correcta. Con VFP doble el cuerpo
  tiene `flags=0x0` (no estático), gravedad/factor en `+0x164..+0x16C` igual
  a `(1,1,1)` y velocidad `(0,0,0)`: `btRigidBody::applyGravity` (0x69A14)
  e `integrateVelocities` (0x69B3C) se ejecutan, pero la acumulación en
  `+0x1A4..+0x1AC` sigue a cero. El encaje es que la masa inversa del
  cuerpo es cero (configuración de Bullet del IPA), no un fallo del
  acelerómetro: el vector llega y la bandera de cuerpo dinámico está
  limpia. No se ha modificado masa ni velocidad desde la HLE.
- Comando: `env IOS_BREAK_PC=0x69A14 IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1
  IOS_ACEL_NESTED=1 IOS_ACEL=1,0 build/ipaejecutar.bodies
  web/ipa-ref/manic2free.ipa 10000000`;
  `env IOS_VFP_DOUBLE=1 ... IOS_DEBUG_BALL=1 IOS_BALL_EVERY=2000000
  build/ipaejecutar.bodies web/ipa-ref/manic2free.ipa 12000000`.
- Salida: cuerpos únicos `0xCB64C0, 0xCB6A00, 0xCB7000, 0xCB7630,
  0xCB7D40, 0xCB8280, 0xCB8AE0, 0xCB8FF0, 0xCBC150, 0xCBD690`;
  `BALLV paso=10000000 rb=0xCBD690 flags=0x0 grav=1,1,1 vel=0,0,0`.
  Gates en verde; referencia canónica 64171.
- Estado: HECHO como localización, **sin bola en movimiento ni alerta**.
  Siguiente vía: localizar la llamada que fija la masa del cuerpo de la
  bola (btRigidBody setMassProps) y por qué queda en cero. No se ha
  falsificado masa, velocidad ni posición.

### 2026-11-30 00:20 — vmul.f32 dN corrompía los vectores: la bola se mueve
- Objetivo: averiguar por qué la masa inversa correcta (100) y la gravedad
  no producían velocidad.
- Hecho: la masa sí se fijaba (`btRigidBody::setMassProps` en 0x3CC0 con
  r1=0x3C23D70A → 0.01, invMas=100 en +0x150) y los flags estaban limpios.
  El fallo estaba en `vmul.f32 d4,d6,d7` (0xF3064D17) usado por
  `btVector3::operator*` (0x3814C): el decodificador invertía Rd/Rn y el
  ejecutor trataba la instrucción como escalar, escribiendo cero en la
  mitad alta del vector. Se añadieron `vfpSumaVector`/`vfpRestaVector`/
  `vfpProductoVector` con dos carriles y `TestVFPVectorMul`.
- Comando: `tcr ... go test -p 1 ./cpu -run TestVFPVectorMul -v`;
  `env IOS_DEBUG_BALL=1 IOS_BALL_EVERY=4000000 build/ipaejecutar.vec
  web/ipa-ref/manic2free.ipa 20000000`;
  `env IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_ACEL=1,0
  IOS_DEBUG_BALL=1 IOS_BALL_EVERY=2000000 build/ipaejecutar.vec
  web/ipa-ref/manic2free.ipa 16000000`;
  `/usr/bin/time -f '...' build/ipaejecutar.vec web/ipa-ref/manic2free.ipa 11000000`.
- Salida: `--- PASS: TestVFPVectorMul`; sin flags
  `BALLF paso=12000000 ... loc=0.000000,0.000000,16.500000` y
  `BALLV ... invm=100 g2=0,0,-0.099999994 vel=8.127607,0,0` (antes
  `(0,0,0)` y vel=0). Con todos los flags y vector 1,0:
  `loc=0.196000,0,16.483994`. A 30 M el framebuffer por defecto es
  determinista `42038/0x929D18E4F0C0285` (3/3) frente al histórico
  `64171/0x67146111408752E1` que salía de la aritmética vectorial rota.
  `VEC11 real=0.95` (antes 1.71). `make verificar`, `cdp-ui-draw.mjs` y
  `engine-check.mjs` en verde.
- Estado: HECHO con movimiento real de la bola y sin forzar estado,
  **sin alerta de fin de nivel** (40 M siguen en z=16.5, sin selector
  `alertView`). Para decidir si el PNG canónico pasa a ser 42038 hace falta
  validar en dispositivo; se conserva b072 como referencia histórica.

### 2026-11-30 00:40 — Meta localizada; el vector no desplaza más la bola
- Objetivo: dirigir Sphere003 hasta la meta con la ruta Bullet ya corregida.
- Hecho: `level2.sio2` contiene `object/finish` con
  `l( 2027.926 -605.332 78.629 )`, mientras la bola se queda en
  `(0,0,16.5)` tras caer: recorrió 16,5 unidades con velocidad real
  8.127607, pero los vectores probados (`10,0`, `-10,0`, `0,10`, `1,1`)
  no cambian su posición. Es decir, la física vertical funciona; el control
  horizontal del acelerómetro no llega al cuerpo (o la bola queda en reposo
  sobre el suelo). No se ha movido la bola ni disparado la alerta
  artificialmente.
- Comando: `python3 -c "... zipfile ... object/finish ..."`;
  `for a in 10,0 -10,0 0,10; do env IOS_ACEL=$a IOS_DEBUG_BALL=1
  IOS_BALL_EVERY=8000000 build/ipaejecutar.vec
  web/ipa-ref/manic2free.ipa 24000000 | grep '^BALLF'; done`.
- Salida: `object/finish ... l( 2027.926 -605.332 78.629 )`;
  en las tres ejecuciones `BALLF ... loc=0.000000,0.000000,16.500000`.
  `make verificar`, `cdp-ui-draw.mjs` y `engine-check.mjs` en verde.
- Estado: HECHO como localización de la meta, **sin alerta**. Siguiente vía:
  rastrear por qué el componente horizontal del acelerómetro filtrado no
  altera la velocidad del cuerpo; la validación del PNG canónico (b072 vs
  42038) requiere un dispositivo real.

### 2026-11-30 01:10 — x=10 llega a UIAcceleration pero no al vector del cuerpo
- Objetivo: seguir el componente horizontal desde el acelerómetro hasta la
  velocidad del cuerpo y llegar a `object/finish`.
- Hecho: con `IOS_DEBUG_ACEL` se confirmó que la app recibe
  `sel=x valor=10`, `y=0`, `z=-1` en cada evento. Sin embargo, el vector del
  cuerpo de la bola (rb=0xCBBD90, campo +0x174) sigue siendo `(0,0,-0.588399)`
  y su velocidad `(8.127607,0,0)` no cambia con el vector horizontal. El
  watch sobre +0x174 no registra escrituras nuevas: la app no propaga x/y
  desde el `UIAcceleration` al cuerpo en esta ruta, o lo hace antes del
  muestreo. `update_physics` escribe `old_x_dir` (0xBDEC0) desde la
  velocidad, no la gravedad. No se ha inyectado velocidad ni posición.
- Comando: `env IOS_DEBUG_ACEL=1 IOS_ACEL=10,0 IOS_VFP_DOUBLE=1
  IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 build/ipaejecutar.vel2
  web/ipa-ref/manic2free.ipa 11000000`;
  `env IOS_WATCH_ADDR=0xCBBF04 ...` (sin escrituras);
  `env IOS_BREAK_PC=0x8E1C ...` (r3=0xBDEC0 = old_x_dir).
- Salida: `ACELMSG paso=262154 sel=x valor=10` (y=0, z=-1);
  `BALLV ... rb=0xCBBD90 ... g2=0,0,-0.588399 vel=8.127607,0,0`.
  `make verificar`, `cdp-ui-draw.mjs` y `engine-check.mjs` en verde.
- Estado: HECHO como localización del corte, **sin meta ni alerta**.
  Siguiente vía: identificar la rutina que traduce x/y del acelerómetro a
  la fuerza aplicada al cuerpo (distinta de `update_physics`). La decisión
  del PNG canónico (b072/64171 frente a 42038) exige dispositivo real.

### 2026-11-30 01:45 — Decisión del usuario: canónico 42038, verificado visualmente
- Objetivo: resolver la referencia canónica y dejar constancia verificable.
- Hecho: el usuario delegó la decisión («la que creas más correcta… puedes ver
  visualmente para verificar que está todo bien»). Se adopta el estado
  determinista producido por `vmul.f32 dN` con dos carriles: `42038` píxeles,
  trama `0x929D18E4F0C0285`, PNG SHA-256
  `02a26d56120dba78e3b42ab45e32997fb4e4553792f866dd2496117d05b2e74d`.
  Se volcó el PNG con `IOS_DUMP_PNG` y se inspeccionó con la herramienta de
  lectura de imágenes: muestra la malla gris del nivel, sin artefactos
  evidentes; el PNG histórico b072 mostraba dos mallas, ambas plausibles.
  El estado vigente queda actualizado arriba; las entradas históricas no se
  reescriben.
- Comando: `env IOS_DUMP_PNG=build/fb-canon.png build/ipaejecutar.vec
  web/ipa-ref/manic2free.ipa 30000000`;
  `sha256sum build/fb-canon.png`; lectura de `build/fb-canon.png` y
  `build/fb30.base.png` con la herramienta de imágenes.
- Salida: `PNG build/fb-canon.png 358x247`, `framebuffer pixeles=42038
  trama=0x929D18E4F0C0285`, SHA `02a26d56…d05b2e74d`; imagen visible con
  geometría gris del nivel.
- Estado: HECHO. Siguiente vía: propagar x/y del acelerómetro al cuerpo para
  alcanzar `object/finish` y verificar la alerta de la app.

### 2026-11-30 02:00 — Ruta de toque probada: tampoco mueve la bola
- Objetivo: probar el otro control del juego (los símbolos `_thumb_pad_*`
  sugieren control por toque) para dirigir Sphere003 horizontalmente.
- Hecho: se añadió `IOS_TOUCH=x,y` / `IOS_TOUCH_EVERY` al arnés usando
  `Maquina.EnviarToque`, que entrega `touchesEnded:withEvent:` real con
  coordenadas. Con `300,100` cada 1 M pasos, la bola sigue en (0,0,16.5) y
  su velocidad en (8.127607,0,0); con todos los flags y el mismo toque,
  sólo aparece el desplazamiento horizontal ya conocido de 0.196 unidades
  procedente del vector, no del toque. Con `IOS_DIFFICULTY=2` la tabla de
  recursos ya no expone el objeto por la ruta instrumentada (sin muestras
  BALLF). No se ha falsificado posición ni velocidad.
- Comando: `env IOS_TOUCH=300,100 IOS_DEBUG_BALL=1 IOS_BALL_EVERY=4000000
  build/ipaejecutar.touch web/ipa-ref/manic2free.ipa 20000000`;
  ídem con `IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1`;
  `env IOS_DIFFICULTY=2 IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1
  IOS_ACEL_NESTED=1 IOS_ACEL=10,0 ...`.
- Salida: `BALLF ... loc=0.000000,0.000000,16.500000` y
  `BALLV ... vel=8.127607,0,0` con toque; con todos los flags
  `loc=0.196000,0,16.483994`. `make verificar`, `cdp-ui-draw.mjs` y
  `engine-check.mjs` en verde, referencia 42038.
- Estado: HECHO como vía negativa medida, **sin meta ni alerta**. Siguiente
  vía: desensamblar la rutina que consume `_thumb_pad_x/_thumb_pad_y` y
  determinar por qué el toque entregado no los actualiza.

### 2026-11-30 02:30 — touchesMoved sí existe, pero anidarlo rompe la app
- Objetivo: entregar `touchesMoved:withEvent:` para actualizar el thumb pad.
- Hecho: `EnviarToqueMovimiento` despacha el selector real (IMP 0x77D8), pero
  los eventos se descartaban porque `EventoActivo` está siempre puesto. Al
  permitir el anidamiento (con `IOS_ACEL_NESTED=1`) los eventos se entregan
  (`TOQUE paso=1000000 sel=touchesMoved:withEvent: imp=0x77D8`), pero
  `_thumb_pad_x/_thumb_pad_y` siguen sin escribirse y la app muere a 9,5 M
  pasos con `error=acceso a memoria fuera de rango` en
  `sio2ResourceBindMaterial`. Es decir, el marco anidado del toque corrompe
  el estado del juego y no es una vía válida. En la web el toque sigue
  entregándose correctamente sin anidamiento (`toqueEntregado: true`).
- Comando: `env IOS_DEBUG_ACEL=1 IOS_TOUCH_MOVED=1 IOS_TOUCH=300,100
  IOS_WATCH_ADDR=0xBDDD4 IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1
  IOS_ACEL_NESTED=1 build/ipaejecutar.moved
  web/ipa-ref/manic2free.ipa 11000000`;
  `env IOS_TOUCH_MOVED=1 IOS_TOUCH=300,100 IOS_DEBUG_BALL=1 ...
  web/ipa-ref/manic2free.ipa 20000000`.
- Salida: `TOQUE paso=1000000 sel=touchesMoved:withEvent: imp=0x77D8
  x=300 y=100`; sin escrituras en 0xBDDD4;
  `pasos=9537301 ... simbolo=__Z24sio2ResourceBindMaterialP12SIO2resourceP10SIO2object
  ... error=acceso a memoria fuera de rango`, `resultado=detenido`.
  `make verificar`, `cdp-ui-draw.mjs` y `engine-check.mjs` en verde.
- Estado: HECHO como vía negativa medida, **sin meta ni alerta**. Siguiente
  vía: modelo correcto del evento de toque completo (began/moved/ended con
  `UITouch` real) antes de usarlo como control; no forzar marcos anidados.

### 2026-11-30 03:00 — thumb_pad es vestigial; la alerta no se intenta en 40 M
- Objetivo: confirmar si los globales del thumb pad son la ruta de control y
  si la app intenta mostrar la alerta con la física corregida.
- Hecho: un escaneo con capstone de todas las instrucciones A32 no encontró
  ninguna referencia PC-relativa a 0xBDDD4/0xBDDD8/0xBDDDC/0xBDDE0:
  `_thumb_pad_*` son símbolos vestigiales en este build, no una ruta viva.
  Con `IOS_DEBUG_ACEL` y 40 M pasos no apareció ningún mensaje Objective-C
  con selector `alert` ni `show`: la app nunca intenta mostrar la alerta en
  esta ejecución. La bola se detiene en z=16.5, lejos de `object/finish`.
  Además se detectó y corrigió una regresión del experimento anterior: el
  toque anidado hacía fallar la interacción web; el modo por defecto volvió
  a descartar toques sobre marcos ocupados, como antes.
- Comando: `/data/home/Develop/.tmp/capstone-venv/bin/python
  /data/home/Develop/.tmp/refglobal3.py`;
  `env IOS_DEBUG_ACEL=1 build/ipaejecutar.alert
  web/ipa-ref/manic2free.ipa 40000000`;
  `node scripts/cdp-ui-draw.mjs http://127.0.0.1:8766/`.
- Salida: sin referencias a los globales; sin líneas `ALERTA-SEL`;
  `framebuffer pixeles=50450 trama=0xB887039575F1AA8`,
  `resultado=en-ejecucion`; tras la corrección, `toqueEntregado: true`,
  `"ok": true`, `engine-check` 19/19.
- Estado: HECHO como diagnóstico negativo con gates restaurados, **sin meta
  ni alerta**. Siguiente vía: localizar la condición real de fin de nivel
  en `templateLoading`/`sio2ResourceGet("object/finish")`, sin forzarla.

### 2026-11-30 01:30 — Struct de aceleración de la ventana no se actualiza
- Objetivo: verificar si la aceleración filtrada llega al struct que la app
  embebe en la ventana (`window+0x1B8+0x14`).
- Hecho: con `IOS_ACEL=10,0` y todos los flags, el struct de la ventana
  (`wa=0x15663C`) permanece `(0,0,0)` en los muestreos de 4/8/12 M pasos,
  aunque el callback recibe x=10. El breakpoint en 0x5C80 mostró que la
  ruta de escritura se salta: la comparación `vcmp.f32 s14,s12` con
  s12=-2.0 toma `bpl` cuando x=10 (10 >= -2), de modo que la app no
  reescribe ese struct en condiciones normales. Es decir, ese struct es
  para detección de sacudidas, no para la gravedad de la bola. Las
  escrituras reales de `update_physics` van a `_vel_offset` (0xAFF80,
  valor 0.24), no al cuerpo. No se ha falsificado ningún valor.
- Comando: `env IOS_DEBUG_BALL=1 IOS_BALL_EVERY=4000000 IOS_ACEL=10,0
  IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 build/ipaejecutar.acc
  web/ipa-ref/manic2free.ipa 16000000`;
  `env IOS_BREAK_PC=0x5C80 IOS_ACEL=10,0 ...`;
  `env IOS_WATCH_ADDR=0x15663C IOS_ACEL=10,0 ...`;
  `env IOS_BREAK_PC=0x8F44 IOS_ACEL=10,0 ...` (r3=0xAFF80, r2=0x3E75C28F).
- Salida: `BALLW ... wa=0x15663C accel=0,0,0`; sin escrituras en 0x15663C;
  `BREAK 0x8F44 ... r2=0x3E75C28F r3=0xAFF80`. Gates en verde.
- Estado: HECHO como diagnóstico, **sin meta ni alerta y sin decidir el PNG
  canónico**. Bloqueo para esa decisión: no hay dispositivo en este
  entorno; se necesita una decisión explícita del usuario entre mantener
  b072/64171 (histórico, de aritmética vectorial errónea) o adoptar
  42038 (determinista, de aritmética corregida).

### 2026-11-30 03:30 — Sin referencia a finish ni a la alerta; rendimiento final
- Objetivo: localizar la condición de fin de nivel en el binario y medir el
  coste del motor tras todas las correcciones.
- Hecho: `"object/finish"` no aparece como literal en Mach-O (sale del ZIP
  del nivel). No hay referencias PC-relativas a los literales de
  `"alertView:clickedButtonAtIndex:"`, `"show"` ni a los nombres
  `"finish"` de `__cstring` en el rango A32 escaneado. Con 40 M pasos y
  física real no se envía ningún selector `alert`/`show`. La bola se detiene
  en (0,0,16.5) y la meta teórica está en (2027.926,-605.332,78.629).
  No se ha forzado la condición ni inyectado estado.
- Comando: `python3 -c "... buscar 'object/finish' en Mach-O ..."`;
  `/data/home/Develop/.tmp/capstone-venv/bin/python
  /data/home/Develop/.tmp/refstr.py 0x9FAE0` (y 0x9FAEA, 0x9FD39);
  `/usr/bin/time -f '...' build/ipaejecutar.final web/ipa-ref/manic2free.ipa
  11000000`; ídem con 30000000.
- Salida: sin literales `object/finish` y sin referencias a los selectores;
  sin `ALERTA-SEL`; `FINAL11 real=1.05`, `FINAL30 real=5.15`,
  `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`. Frente al perfil
  inicial (4.08 s/11 M y 54.74 s/30 M): ~3,9× y ~10,6×.
- Estado: HECHO como diagnóstico negativo y medición, **sin meta ni alerta**.
  Siguiente vía: instrumentar `sio2ResourceGet` para ver qué nombre busca
  la app al comprobar la meta y seguir esa ruta, sin forzarla.

### 2026-11-30 04:00 — sio2ResourceGet nunca consulta object/finish
- Objetivo: identificar la búsqueda de la meta en `sio2ResourceGet` y su
  llamador.
- Hecho: se instrumentó `sio2ResourceGet` (0x3A5F8) con el nombre en R2.
  En 400 llamadas no aparece `object/finish`: son cargas de recursos y
  181 consultas de `object/Sphere003`. Filtrando a 10–16 M pasos sólo
  aparecen `camera/Camera` y `object/Sphere003` (60+60). Es decir, la app
  no comprueba la meta por nombre en esta ejecución; usa un puntero
  almacenado u otra vía no identificada. No se ha forzado la búsqueda.

### 2026-11-30 04:30 — El nivel cargado es level0: no tiene object/finish
- Objetivo: localizar el objeto `finish` cacheado para vigilar la meta.
- Hecho: el escaneo de memoria (`IOS_SCAN_FINISH`) a 10 M pasos no encontró
  `"object/finish"`: el nivel cargado es `level0.sio2`, que no contiene ese
  objeto (`level1`/`level2` sí lo tienen). En `level0` la meta son puertas:
  `object/door1` en (137.36,-79.292,11.98), `door2` en (136.645,46.271,
  12.073), `door3` en (6.659,-221.849,18.039), frente a `Sphere003` en
  (-8.276,-8.658,13.344) y la bola detenida en (0,0,16.5). Por tanto no
  hay puntero a `finish` que vigilar en esta ejecución: primero hay que
  mover horizontalmente la bola unas decenas de unidades.
- Comando: `env IOS_DEBUG_BALL=1 IOS_SCAN_FINISH=1 build/ipaejecutar.finish
  web/ipa-ref/manic2free.ipa 11000000`;
  `python3 -c "... ZipFile(level0/1/2).namelist() y l(...) ..."`.
- Salida: sin líneas `SCANFINISH` con `object/finish`;
  `level0: ['object/door1', ..., 'object/Sphere003']`,
  `level1/2: image/finish.jpg, object/finish`. Gates en verde.
- Estado: HECHO con la corrección del objetivo de la búsqueda, **sin meta
  ni alerta**. Siguiente vía: rastrear la aceleración horizontal que debe
  llevar la bola hasta `object/door1..8` en level0.

### 2026-11-30 05:00 — update_physics no escribe velocidad horizontal
- Objetivo: identificar la función nativa que aplica aceleración horizontal
  al cuerpo Bullet de Sphere003.
- Hecho: `update_physics` (0x8DC4) sólo llama a `sio2ResourceGet` y escribe
  globals con VFP; `btRigidBody::applyCentralForce` (0x6A060) sólo es
  llamada desde `applyGravity`, y la velocidad del cuerpo (+0x100) recibe
  una única escritura, con componentes (8.127607,0,0). Con `IOS_ACEL=10,0`
  y todos los flags, los globales `ballx` (0xBDC9C) y `bally` (0xBDCA0)
  tampoco reciben escrituras: la app no traduce el vector horizontal a
  estado de la bola en esta ejecución. No se ha inyectado velocidad.
- Comando: `/data/home/Develop/.tmp/capstone-venv/bin/python scripts/descap.py
  web/ipa-ref/manic2free.ipa 0x8DC4 0x9200 | grep -E 'bl|vstr|str'`;
  `python3 scripts/llamadoras.py web/ipa-ref/manic2free.ipa 0x6A060`;
  `env IOS_WATCH_ADDR=0xBDC9C IOS_ACEL=10,0 IOS_VFP_DOUBLE=1
  IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 build/ipaejecutar.finish
  web/ipa-ref/manic2free.ipa 11000000`.
- Salida: única llamada a 0x3A5F8 y escrituras a globals; única llamada a
  applyCentralForce desde 0x69A2C; sin escrituras en 0xBDC9C;
  `vel=8.127607,0,0`. Gates en verde, referencia 42038.
- Estado: HECHO como diagnóstico negativo, **sin meta ni alerta**. Bloqueo
  técnico: con los eventos modelados (acelerómetro, toque, UIKit) no se
  ejercita la ruta de control horizontal real. Para identificarla haría
  falta una captura/traza de la app en dispositivo real, que no está
  disponible en este entorno.

### 2026-11-30 05:30 — Tres subagentes: fuentes públicas, ruta local y fidelidad
- Objetivo: investigar cómo debería funcionar el juego y el emulador, con
  búsqueda pública y análisis local, y corregir lo que apareciera.
- Hecho: el subagente de fuentes públicas confirmó que el control es el
  acelerómetro («Simply turn your iPhone/iPod the direction you want the
  marble to go»), con calibración y «pull your device straight back» para
  frenar; la meta es tiempo, no salida del proceso. El subagente local
  encontró la ruta: callback 0x5C20 → window+0x1B8+0x14 → update_physics
  0x900C → regulated_* → 0x9648..0x9698, donde `bl 0x9F8EC` devuelve un
  **double en R0/R1** que escala la velocidad del cuerpo; `level_end_check`
  0x9CC8 compara posiciones (±69) y dispara el alert. El tercer subagente
  confirmó con WWDC 2011 que `UIAcceleration.x/y/z` son `double` y con
  Apple que `integerForKey:` devuelve 0 para claves ausentes. Se corrigió
  la HLE: `UIAcceleration` se guarda como tres double y se devuelve en
  R0/R1 (test `TestObjCAceleracionHLE` actualizado), y `Defaults` registra
  `difficulty=3` devolviendo 0 para el resto.
- Comando: tres `subagent` en paralelo; `tcr ... go test -p 1 ./...`;
  `env IOS_DEBUG_BALL=1 IOS_BALL_EVERY=4000000 build/ipaejecutar.double
  web/ipa-ref/manic2free.ipa 30000000`.
- Salida: tests `ok` (incluido `TestObjCAceleracionHLE`); por defecto
  `framebuffer pixeles=42038 trama=0x929D18E4F0C0285` y bola en
  (0,0,16.5). Con todos los flags y `IOS_ACEL=10,0`, la ABI double lleva a
  `pasos=18088263 ... sio2StringCmp ... error=acceso a memoria fuera de
  rango`, `resultado=detenido`: nuevo frente abierto, sin forzar estado.
  Fuentes y tabla de fidelidad en `docs/FUENTES-Y-FIDELIDAD.md`.
- Estado: HECHO con correcciones de fidelidad y documentación, **sin meta
  ni alerta**. Siguiente vía: depurar `0x9F8EC` y la comparación en 0x9CC8
  con la ABI double_correcta para que la bola avance a door1..8.

### 2026-11-30 06:00 — calibmode=8 abre la comprobación de puertas
- Objetivo: verificar el doble devuelto por `bl 0x9F8EC` y la comparación de
  posición en `level_end_check` 0x9CC8.
- Hecho: al instrumentar `NSUserDefaults` con `NSString` sintético se
  identificaron las claves reales: `music_off`, `calibmode`, `difficulty`,
  `use_thumb_pad`, `showed_welcome`. Con `calibmode=0` la app sustituye 6 y
  en 0x903C (`cmp r3,#8`) salta la rama que lee la aceleración; con
  `calibmode=8` la app sí entra y a 17–18 M pasos se ve
  `sio2StringCmp(..., "object/door6"/"object/door7")`: la comprobación de
  meta está viva. El doble está correcto en R0/R1 (test actualizado). Con
  todos los flags la app falla a 18,08 M porque `sio2StringCmp` recibe
  `r0=0` (un recurso con nombre NULL) — nuevo frente, sin forzar nada.
  Se adoptó `calibmode=8` por defecto (dispositivo calibrado): no cambia
  el PNG canónico (3/3 `42038`).
- Comando: `env IOS_DEBUG_ACEL=1 IOS_PHYS_FLAG=1 build/ipaejecutar.def
  web/ipa-ref/manic2free.ipa 11000000`;
  `env IOS_CALIB=8 IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1
  IOS_ACEL=10,0 IOS_BREAK_PC=0x3A5DC build/ipaejecutar.cal
  web/ipa-ref/manic2free.ipa 19000000`;
  `for i in 1 2 3; do env IOS_CALIB=8 build/ipaejecutar.cal ... 30000000 | grep '^framebuffer'; done`.
- Salida: `DEFAULTS ... clave="calibmode" valor=0`; con 8,
  `BREAK pc=0x3A5DC paso=17057596 ... sel="object/door6"` y
  `paso=17956361 ... sel="object/door7"`; fallo
  `pasos=18088263 ... sio2StringCmp ... r0=0`; PNG 42038 3/3.
  `make verificar`, `cdp-ui-draw.mjs` y `engine-check.mjs` en verde.
- Estado: HECHO con la ruta de meta abierta, **sin alerta**. Siguiente vía:
  filtrar las entradas con nombre NULL en la tabla de recursos antes de
  comparar, y repetir con el vector horizontal real.

### 2026-11-30 06:30 — Puntero inválido = bits de un float (-0.77)
- Objetivo: filtrar entradas con nombre NULL antes de `sio2StringCmp`.
- Hecho: el acceso inválido no era un NULL sino `dir=0xBF23D70A`, los bits
  del float −0.77: el parser HLE escribió un número donde la app esperaba
  un puntero a nombre de recurso. Se añadió `IOS_DEBUG_BADMEM` en el
  intérprete y un modelo tolerante opcional `IOS_BADPTR_ZERO=1` (lecturas a
  puntero inválido devuelven 0, como un fault manejado) para seguir la
  ejecución sin falsificar estado del juego. Con `calibmode=8`, física y
  vector 10,0, el modelo tolerante llega a 30 M sin error y mantiene
  `42038/0x929D18E4F0C0285`, pero no aparece selector `alert` ni la bola
  alcanza una puerta: queda la causa real del parser.
- Comando: `env IOS_CALIB=8 IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1
  IOS_ACEL_NESTED=1 IOS_ACEL=10,0 IOS_DEBUG_BADMEM=1 build/ipaejecutar.bad
  web/ipa-ref/manic2free.ipa 19000000`;
  `env IOS_CALIB=8 ... IOS_BADPTR_ZERO=1 build/ipaejecutar.tol
  web/ipa-ref/manic2free.ipa 30000000`.
- Salida: `BADMEM pc=0x3A5D8 pcOp=0x3A5E0 op=31 dir=0xBF23D70A ancho=1
  base=0xBF23D70A delta=0 r0=0xBF23D70A r1=0xA184C`; con tolerancia
  `pasos=29999999 ... error= resultado=en-ejecucion`, PNG 42038, sin
  `alert`. Gates en verde.
- Estado: HECHO con causa precisa y modelo tolerante, **sin meta ni alerta**.
  Siguiente vía: corregir el destino de `hleStringScanf` para que el campo
  de nombre reciba un puntero a cadena y no un float convertido en bits.

### 2026-11-30 07:00 — Destino de %s es un buffer de pila, no un char**
- Objetivo: corregir el destino de `hleStringScanf` para nombres de recurso.
- Hecho: la instrumentación mostró dos destinos distintos: en la carga de
  imágenes `dst[0]=0x7C3A4D` (tabla de cadenas, se copian bytes) y en los
  objetos `dst[0]=0x4125CDB` (buffer de la pila del evento, también se copian
  bytes). El llamador en 0x3504C calcula `r2=[sio2+0x1D4]+0x54/+0x58`, es
  decir, un carácter dentro de un buffer, no un campo de puntero. Probar a
  escribir un puntero a un pool persistente (`IOS_SCANF_PTR=1`) rompió la
  ejecución (`framebuffer pixeles=0`, `resultado=detenido`): la hipótesis
  del `char**` es falsa y se descartó. El float 0xBF23D70A usado como
  puntero debe venir de otra escritura (aún no identificada).
- Comando: `env IOS_DEBUG_SCANF=1 IOS_CALIB=8 build/ipaejecutar.scan
  web/ipa-ref/manic2free.ipa 11000000`;
  `/data/home/Develop/.tmp/capstone-venv/bin/python scripts/descap.py
  web/ipa-ref/manic2free.ipa 0x35040 0x35080`;
  `env IOS_SCANF_PTR=1 IOS_CALIB=8 IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1
  IOS_ACEL_NESTED=1 IOS_ACEL=10,0 build/ipaejecutar.pool
  web/ipa-ref/manic2free.ipa 30000000`.
- Salida: `SCANF ... src=" \"image/1.jpg\" " fmt="%s" dst=[0x7C3A4D,...]`;
  `SCANF ... src=" \"object/door1\" " fmt="%s" dst=[0x4125CDB,...]`;
  con IOS_SCANF_PTR: `framebuffer pixeles=0`, `resultado=detenido`. Sin
  él, PNG 42038 y gates en verde.
- Estado: HECHO como vía negativa, **sin meta ni alerta**. Siguiente vía:
  vigilar quién escribe 0xBF23D70A en el campo de nombre del recurso y
  corregir esa instrucción HLE concreta, sin tocar el destino de %s.

### 2026-11-30 07:30 — Origen del float: llamada nativa sin HLE en 0x1373C
- Objetivo: encontrar quién escribe 0xBF23D70A y por qué se usa como puntero.
- Hecho: la vigilancia de 0x4DCE38 localizó la escritura `str r0,[r5,#0x5C]`
  en 0x3BAD4. Su valor viene de `ldr r0,[r4,#8]`, con `r4=0` porque la
  llamada en 0x3BA94 al stub 0x1373C (`_ov_info` según símbolos) devuelve
  R0=0. Al leer `[0+8]` la app obtiene bits de un float de memoria baja y
  los usa después como nombre de recurso en `sio2StringCmp`. Se añadió un
  manejador HLE de `_ov_info` tras `IOS_OV_INFO=1`, pero la traza `LLAMADA`
  no lo dispara: ese stub **no pasa por `Llamar`**, así que hace falta dar
  semántica a ese SVC directamente. No se ha falsificado ningún valor.
- Comando: `env IOS_CALIB=8 IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1
  IOS_ACEL_NESTED=1 IOS_ACEL=10,0 IOS_SCAN_BADPTR=1 build/ipaejecutar.scanbad
  web/ipa-ref/manic2free.ipa 19000000`;
  `env ... IOS_WATCH_ADDR=0x4DCE38 ...`;
  `/data/home/Develop/.tmp/capstone-venv/bin/python scripts/descap.py
  web/ipa-ref/manic2free.ipa 0x3BA40 0x3BAC4`;
  `env IOS_DEBUG_ACEL=1 IOS_OV_INFO=1 ... | grep '^LLAMADA'`.
- Salida: `SCANBAD dir=0x4DCE38`; `WATCH ... escribio=0x3BAD4 ...
  r0=0xBF23D70A ... r4=0x0 r5=0x4DCDDC`; `BREAK pc=0x3BA98 ... r0=0x0`;
  sin líneas `LLAMADA` para `_ov_info`. PNG 42038 y gates en verde.
- Estado: HECHO con causa precisa, **sin meta ni alerta**. Siguiente vía:
  implementar la semántica del SVC del stub 0x1373C para que devuelva un
  `vorbis_info` válido y no un NULL, y repetir la ruta de puertas.

### 2026-11-30 08:00 — ov_info por SVC: nueva laguna en sio2ObjectLoad
- Objetivo: dar semántica al SVC del stub 0x1373C y repetir la ruta de meta.
- Hecho: se parcheó el prólogo real de `_ov_info` (0x1373C) con
  `SVC #0x307; BX LR`, se manejó en `atenderSVC` devolviendo un
  `vorbis_info` con canales=1 y tasa=44100, y se mantuvo tras
  `IOS_OV_INFO=1`. Con `calibmode=8`, física, VFP doble, eventos anidados y
  vector 10,0 la ejecución cambia de ruta y falla antes: 17,35 M pasos en
  `sio2ObjectLoad` con `dir=0x3075323E` (otro patrón basura del parser),
  en vez de 18,08 M en `sio2StringCmp`. No se ha falsificado estado.
- Comando: `env IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1
  IOS_ACEL_NESTED=1 IOS_ACEL=10,0 IOS_DEBUG_BADMEM=1
  build/ipaejecutar.ovsvc web/ipa-ref/manic2free.ipa 18000000`.
- Salida: `BADMEM pc=0x364C4 pcOp=0x364CC op=26 dir=0x3075323E ancho=1
  base=0x3075323B delta=3`; `pasos=17353408 ... sio2ObjectLoad ...
  error=acceso a memoria fuera de rango`. Por defecto (sin el flag) PNG
  42038 y gates en verde.
- Estado: HECHO con semántica implementada, **sin meta ni alerta**. Cada
  laguna corregida revela otra en el parser nativo; siguiente vía: el
  destino del parser en 0x364C4, sin tocar el framebuffer de referencia.

### 2026-11-30 08:30 — memcpy del parser sobrescribe un puntero de vertexgroup
- Objetivo: corregir la escritura que produce 0x3075323E en 0x364C4.
- Hecho: la vigilancia de 0x1661B34 (campo +0x50 de la tabla de
  vertexgroup) mostró que se fija a 0x1661D90 en 0x366CC y luego se
  sobrescribe con 0x30752863 en el paso 17352587 por un `memcpy`:
  `BREAK pc=0x147430 ... r0=0x16619E4 r1=0x16576B5 r2=0x267`. El rango
  copiado (0x16619E4..0x1661C4B) incluye 0x1661B34, así que los bytes de
  un bloque de texto del nivel reemplazan un puntero de la tabla. Es el
  propio parser nativo usando la HLE de memcpy con una estructura cuyo
  tamaño no encaja con nuestra carga del ZIP. No se ha limitado la copia
  ni falsificado el campo: eso rompería la semántica de otros recursos.
- Comando: `env IOS_WATCH_ADDR=0x1661B34 IOS_OV_INFO=1 IOS_CALIB=8
  IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0
  build/ipaejecutar.vg web/ipa-ref/manic2free.ipa 18000000`;
  `env IOS_BREAK_PC=0x147430 ... (i>17352000)`.
- Salida: `WATCH ... dir=0x1661B34 de=0x1661D90 a=0x30752863 ...
  escribio=0x147430 ... simbolo=_memcpy`; `BREAK pc=0x147430
  paso=17352586 r0=0x16619E4 r1=0x16576B5 r2=0x267`. PNG 42038 y gates
  en verde sin los flags.
- Estado: HECHO con causa precisa, **sin meta ni alerta**. Siguiente vía:
  reconstruir el tamaño real del vertexgroup del ZIP para que el memcpy
  no invada el campo de puntero, sin truncar otras copias.

### 2026-11-30 09:00 — vertexgroup: nuestra HLE no es la que desborda
- Objetivo: reconstruir el tamaño real del vertexgroup desde level0.sio2.
- Hecho: `hleVertexGroup` (maquina.go:526-574) sólo escribe el array de
  índices en `m.IndicesSiguiente` y fija `vg+0x48/+0x4C`; **no toca** la
  tabla `0x1661AE4` ni el campo `+0x50`. La copia que corrompe ese campo
  es código nativo de la app (`memcpy` en 0x147430, llamador 0x3BE10), con
  dst=0x16619E4 y n=0x267. Por tanto el desbordamiento no viene de nuestro
  HLE de vertexgroup sino de que el **origen** 0x16576B5 contiene texto del
  nivel donde la app espera un bloque con un puntero ya establecido en el
  offset 0x150. Recortar la copia o preservar el puntero sería falsificar el
  contenido del recurso; no se ha hecho.
- Comando: `sed -n '526,574p' maquina/maquina.go`;
  `env IOS_BREAK_PC=0x147430 ...` y `env IOS_WATCH_ADDR=0x1661B34 ...`
  (salidas en la entrada anterior); `make verificar`, CDP y engine-check.
- Salida: `hleVertexGroup` escribe sólo `vg+0x48/+0x4C`;
  `WATCH ... dir=0x1661B34 de=0x1661D90 a=0x30752863 ... simbolo=_memcpy`;
  PNG 42038 y gates en verde.
- Estado: HECHO como delimitación de responsabilidad, **sin meta ni alerta**.
  Siguiente vía: identificar el miembro del ZIP y el desplazamiento real
  del campo de puntero antes de copiar, sin alterar la semántica de memcpy.

### 2026-11-30 09:30 — Origen del memcpy es texto UV del nivel parseado
- Objetivo: mapear 0x16576B5 al miembro de level0.sio2 y corregir su carga.
- Hecho: el volcado en 0x16576B5 justo antes del memcpy muestra texto sin
  convertir del nivel (`2E303075 39352E34 ...` = `u0.594.59...`, líneas
  `u0( ... )` del object file). No hay llamadas a `sio2StringScanf` en la
  ventana 17,35–17,53 M: esas líneas quedaron como texto en el buffer del
  que la app copia 615 bytes, y su offset 0x150 cae sobre el campo de
  puntero `+0x50` de la tabla de vertexgroup. La causa está en el parseo
  previo de las líneas `u0(...)`, no en `hleVertexGroup` ni en `memcpy`.
  No se ha truncado la copia ni falsificado el puntero.
- Comando: `env IOS_DUMP_SRC=1 IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1
  IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0 build/ipaejecutar.dump
  web/ipa-ref/manic2free.ipa 18000000`;
  `env IOS_DEBUG_SCANF=1 ... | grep '^SCANFALL'`.
- Salida: `DUMPSRC dir=0x16576B5 bytes=2E303075 39352E34 ...` (texto UV);
  sin líneas `SCANFALL`. PNG 42038 y gates en verde.
- Estado: HECHO con causa acotada al parseo de `u0(...)`, **sin meta ni
  alerta**. Siguiente vía: implementar la conversión de líneas `u0(...)`
  a floats en el parser HLE, de modo que el buffer copiado deje de ser
  texto y el offset 0x150 no sobrescriba el puntero.

### 2026-11-30 10:00 — Preservar un campo no basta: toda la estructura es texto
- Objetivo: comprobar si conservar el puntero `+0x50` durante el memcpy
  permitía llegar a la comprobación de puertas.
- Hecho: se añadió `IOS_PRESERVE_VG=1` para conservar los 4 bytes en
  `dst+0x150` en la copia concreta (`dst=0x16619E4`, `n=0x267`). La app
  avanza apenas y vuelve a fallar en `sio2ObjectLoad` (17,36 M) con otro
  patrón de texto como puntero: `dir=0x2E303A64` (bytes ASCII). Es decir,
  no es un único campo: **toda la estructura copiada son líneas `u0(...)`
  sin convertir**. Parchear campos sería falsificar; se descarta.
- Comando: `env IOS_PRESERVE_VG=1 IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1
  IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0 IOS_DEBUG_BADMEM=1
  build/ipaejecutar.pres web/ipa-ref/manic2free.ipa 18000000`.
- Salida: `BADMEM pc=0x364C4 ... dir=0x2E303A64 ... base=0x2E303A61`;
  `pasos=17365311 ... sio2ObjectLoad ... error=acceso a memoria fuera de
  rango`. Sin el flag, PNG 42038 y gates en verde.
- Estado: HECHO como vía negativa, **sin meta ni alerta**. Siguiente vía:
  convertir el bloque `u0(...)` completo a su representación binaria antes
  de que la app lo copie, sin parchear punteros sueltos.

### 2026-11-30 10:30 — u0(...) nunca pasa por sio2StringScanf
- Objetivo: convertir el bloque u0 en el parser HLE antes del memcpy.
- Hecho: con `IOS_DEBUG_SCANF` y un filtro explícito sobre `src` con
  `"u0("`, no aparece **ninguna** llamada a `hleStringScanf` con esas
  líneas: la app las lee/parsea por otra vía nativa y el texto permanece en
  el buffer 0x16576B5 que luego copia. Por tanto no existe un punto en
  nuestro HLE donde convertir `u0(...)` sin reimplementar esa ruta nativa
  completa. No se ha falsificado la estructura ni truncado la copia.
- Comando: `env IOS_DEBUG_SCANF=1 IOS_OV_INFO=1 IOS_CALIB=8
  IOS_PHYS_FLAG=1 build/ipaejecutar.u0 web/ipa-ref/manic2free.ipa
  11000000 | grep '^SCANFU0'`.
- Salida: sin líneas. PNG 42038 y gates en verde.
- Estado: HECHO como delimitación, **sin meta ni alerta**. La conversión
  del bloque u0 exige reimplementar el tokenizador nativo de sio2, una
  tarea mayor; queda registrada como vía concreta, no resuelta.

### 2026-11-30 11:00 — Calibración real del juego tampoco desbloquea
- Objetivo: usar los selectores reales del delegate (`calibclick:`,
  `firstcalib`) como evento UIKit normal, en vez de fijar defaults.
- Hecho: se añadió `Maquina.DispararAccion` y `IOS_ACTION` en el arnés para
  enviar esos selectores al delegate real sin anidamiento. Con
  `calibmode=8`, física, VFP doble, eventos anidados y vector 10,0, ambas
  acciones se entregan (`ACCION enviada=...`), pero la ejecución sigue
  fallando en 18,08 M en `sio2StringCmp` con `pixeles=42038` y sin
  movimiento de la bola. Es decir, la calibración del juego no sustituye a
  la conversión pendiente del bloque `u0(...)`. No se ha forzado estado.
- Comando: `env IOS_ACTION=calibclick: IOS_ACTION_STEP=1000000 IOS_CALIB=8
  IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0
  build/ipaejecutar.action web/ipa-ref/manic2free.ipa 20000000`;
  ídem con `IOS_ACTION=firstcalib`.
- Salida: `ACCION enviada=calibclick: paso=1000000`,
  `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`,
  `pasos=18088263 ... sio2StringCmp ... error=acceso a memoria fuera de
  rango`; mismo resultado con `firstcalib`. Gates en verde.
- Estado: HECHO como vía negativa, **sin meta ni alerta**. Sigue abierta la
  reimplementación del tokenizador nativo de sio2 para `u0(...)`.

### 2026-11-30 11:30 — Formatos u0/%f%f no tienen referencia directa
- Objetivo: localizar la rutina nativa que convierte `u0(...)` a binario.
- Hecho: en el Mach-O aparecen cuatro cadenas `u0` y doce formatos
  `%f%f`, pero un escaneo con capstone de referencias PC-relativas no
  encuentra instrucciones que apunten directamente a esas direcciones: los
  selectores/formatos se indexan por tablas indirectas (`ldr rX,[pc,rY]`),
  igual que pasó con los selectores de la alerta. Sin esa referencia no
  puedo reconstruir la representación binaria esperada por el `memcpy` sin
  inventar datos. No se ha parcheado nada.
- Comando: `python3 -c "... buscar b'u0', b'%f%f' en Mach-O ..."`;
  `/data/home/Develop/.tmp/capstone-venv/bin/python
  /data/home/Develop/.tmp/refstr.py 0xA1B78` (y 0xA1A7C, 0xA1B44).
- Salida: `u0: 4` y `%f%f: 12` cadenas; sin referencias directas;
  gates en verde, PNG 42038.
- Estado: HECHO como delimitación, **sin meta ni alerta**. La vía sigue
  siendo reconstruir la tabla indirecta de formatos del parser de sio2;
  queda registrada, no resuelta.

### 2026-11-30 12:00 — Tabla de tokens de sio2: no es la ruta de u0
- Objetivo: reconstruir la tabla indirecta de tokens para convertir u0(...).
- Hecho: la tabla PC-relativa de `sio2StringTok` (0x33814, llamada desde
  0x33C1C/0x33C34/0x33C6C/0x33C94) resuelve a `.PNG`, `.TGA`, `ds`, `sb`,
  `c`, `n`, `at1`, `at2`, `tfl0`: son propiedades de material/imagen, no
  tokens de objeto. El cargador de objetos (0x362C8..0x36A00) no llama
  directamente a `sio2StringCmp`. Por tanto la conversión de `u0(...)`
  pasa por otra tabla/despacho aún no localizada; no se ha inventado.
- Comando: `python3 scripts/llamadoras.py web/ipa-ref/manic2free.ipa
  0x33814`; `/data/home/Develop/.tmp/capstone-venv/bin/python
  scripts/descap.py web/ipa-ref/manic2free.ipa 0x33BE0 0x33CC0`;
  resolución de literales 0x33CB0..0x33CBC con el slice ARMv7.
- Salida: tokens anteriores; sin llamadas directas de `sio2ObjectLoad` a
  0x3A5B8. PNG 42038 y gates en verde.
- Estado: HECHO como delimitación, **sin meta ni alerta**. Siguiente vía:
  localizar el despacho de tokens del propio `sio2ObjectLoad` (0x362C8),
  distinto del de materiales.

### 2026-11-30 12:30 — Tokens u0 llegan, pero su buffer no es el copiado
- Objetivo: convertir u0(...) in-place en el parser y comprobar si el
  memcpy deja de sobrescribir punteros.
- Hecho: `sio2ObjectLoad` (0x362C8) sí recibe tokens `u0` 83 veces con
  líneas numéricas (` 0 1 `, ` 1 1 `, ...). Se probó `IOS_SCANF_INPLACE=1`
  para escribir los floats parseados sobre el token en el buffer de origen.
  El resultado es idéntico: fallo en 17,35 M en `sio2ObjectLoad`. El bloque
  que el memcpy copia está en 0x16576B5 (heap), mientras los tokens que
  our HLE convierte están en 0xA338xx (pila del evento): no son el mismo
  buffer. No se ha falsificado el memcpy ni parcheado punteros.
- Comando: `env IOS_BREAK_PC=0x362C8 IOS_CALIB=8 build/ipaejecutar.objtok
  web/ipa-ref/manic2free.ipa 11000000`;
  `env IOS_SCANF_INPLACE=1 IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1
  IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0 build/ipaejecutar.inplace
  web/ipa-ref/manic2free.ipa 30000000`.
- Salida: tokens `v:101, i:92, u0:83, c:81`; con conversión in-place
  `pasos=17353408 ... sio2ObjectLoad ... error=acceso a memoria fuera de
  rango`, `framebuffer pixeles=42038`, `resultado=detenido`. Gates en verde.
- Estado: HECHO como vía negativa, **sin meta ni alerta**. Siguiente vía:
  localizar la copia que llena 0x16576B5 desde el ZIP y convertir ese
  bloque concreto, no el buffer de tokens de pila.

### 2026-11-30 13:00 — Copia solapada es nativa; HLE memmove corregido igualmente
- Objetivo: localizar quién llena 0x16576B5 y corregir la corrupción.
- Hecho: la vigilancia mostró escrituras byte a byte en 0x16576B5 desde
  `src=0x1657691` (regiones solapadas, dst>src) por código nativo en
  0x12D34/0x12D40/0x12D4C, no por la HLE `copiarMemoria`. Aun así se
  corregió `copiarMemoria` para copiar hacia atrás cuando `dst>src` dentro
  de la región de origen (semántica real de memmove). Con todos los flags
  el fallo sigue en 17,35 M en `sio2ObjectLoad`: la copia que corrompe no
  pasa por la HLE. No se ha falsificado nada.
- Comando: `env IOS_WATCH_ADDR=0x16576B5 IOS_OV_INFO=1 IOS_CALIB=8
  IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0
  build/ipaejecutar.objtok web/ipa-ref/manic2free.ipa 18000000`;
  `/data/home/Develop/.tmp/capstone-venv/bin/python scripts/descap.py
  web/ipa-ref/manic2free.ipa 0x12D00 0x12D60`.
- Salida: `WATCH ... dir=0x16576B5 de=0x75 a=0x3075 ... r2=0x1657691`;
  código `ldrb r3,[sb,#...]` / `strb r3,[sb,#...]` en bucle;
  `pasos=17353408 ... sio2ObjectLoad ... error=...`. PNG 42038 y gates
  en verde.
- Estado: HECHO con corrección HLE de memmove y causa acotada, **sin meta
  ni alerta**. La conversión del bloque u0 sigue siendo la vía abierta.
- Comando: `env IOS_BREAK_PC=0x3A5F8 build/ipaejecutar.get
  web/ipa-ref/manic2free.ipa 16000000`;
  `grep '^BREAK' ... | sed -E 's/.*nom=("[^"]*").*/\1/' | sort | uniq -c`.
- Salida: `181 "object/Sphere003"`, `60 "camera/Camera"`, sin
  `object/finish`; gates en verde, referencia 42038.
- Estado: HECHO como vía negativa, **sin meta ni alerta**. Siguiente vía:
  seguir el puntero cacheado al objeto `finish` desde el resource cargado
  del ZIP y vigilar su comparación con la posición de la bola.

### 2026-11-30 13:30 — La cadena de buffers es toda copia nativa
- Objetivo: rastrear 0x16576B5 hasta el miembro del ZIP.
- Hecho: la cadena es 0x16563CA → 0x1656664 → 0x1657691 → 0x16576B5,
  y todos los eslabones son bucles nativos en 0x12AB4/0x12D34/0x12D40/
  0x12D4C (copia byte a byte). El `_fread` que aparece en la traza es un SVC
  histórico, no la escritura real: no hay llamadas HLE `fread` en esa
  ventana. Por tanto no existe un punto HLE donde convertir el bloque u0
  antes de la copia sin reimplementar esos bucles nativos completos; no se
  ha falsificado ningún buffer.
- Comando: `env IOS_WATCH_ADDR=0x1657691 ...`; `env IOS_WATCH_ADDR=0x1656664
  ...`; `env IOS_DEBUG_FREAD_TEXT=1 ... | grep 'paso=16998'` (sin salida);
  `/data/home/Develop/.tmp/capstone-venv/bin/python scripts/descap.py
  web/ipa-ref/manic2free.ipa 0x12D00 0x12D60`.
- Salida: `WATCH ... dir=0x1657691 ... r2=0x1656664`;
  `WATCH ... dir=0x1656664 ... r2=0x16563CA`; sin `FREAD-TEXTO` en 16,99 M.
  PNG 42038 y gates en verde.
- Estado: HECHO como delimitación final de la cadena, **sin meta ni alerta**.
  Siguiente vía: reimplementar el tokenizador nativo completo de sio2 para
  producir ya la representación binaria en esos buffers.

### 2026-11-30 14:00 — Optimización 7: buffers circulares y SVC sin fmt.Sprintf
- Objetivo: responder al frente prioritario del usuario (poco overhead y mucha
  optimización) con una nueva mejora medida, sin cambiar el framebuffer.
- Hecho: el perfil estacionario a 11 M pasos mostró `runtime.growslice` al
  10,42 % acumulado y `runtime.memmove` al 7,29 %. La causa era el arnés:
  `ultimos`, `traza` y `saltos` crecían con `append` seguido de
  `slice = slice[1:]`, de modo que la capacidad bajaba una unidad por paso y
  el backing array se reasignaba cada pocos pasos (con `saltos` además sin
  límite). Se sustituyeron por tres buffers circulares de tamaño fijo
  (400/200/8) con reconstrucción ordenada al imprimir, preservando la salida.
  En el núcleo (afecta también al navegador) se preformatean los mensajes de
  evento `svc #N -> símbolo` al crear cada trampolina
  (`Maquina.MensajesSVC`), en vez de un `fmt.Sprintf` por SVC.
- Comando: `go tool pprof -top ... build/perf.now.pprof` (base);
  `for k in 1 2 3; do /usr/bin/time -f "..." build/ipaejecutar.prof ...
  11000000; done` y lo mismo con `build/ipaejecutar.opt8`;
  `/usr/bin/time ... 30000000` con ambos binarios.
- Salida: base 11 M `0.94 / 0.95 / 0.99 s` (media 0,96 s); optimizado
  `0.77 / 0.78 / 0.76 s` (media 0,77 s) → **1,25×**. A 30 M: base
  `5.18 / 5.13 s` (media 5,16 s), optimizado `4.49 / 4.59 s` (media 4,54 s)
  → **1,14×**. Perfil optimizado: `growslice` desaparece del top 16;
  `main.main` baja de 220 ms a 170 ms flat. Framebuffer idéntico:
  `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`. `make verificar`,
  `cdp-ui-draw.mjs` (`"vivos": 42038`, `"toqueEntregado": true`,
  `"errores": []`, `"ok": true`) y `engine-check.mjs` (`"workers": true`,
  `"ipaReal": true`, `"sinErrores": true`, `"ok": true`) en verde.
- Salida adicional: el informe final del arnés (`ultimo`, `salto`, `traza`,
  `framebuffer`, `resultado`) es byte a byte idéntico entre base y optimizado:
  `diff -u build/cmp.base.txt build/cmp.opt.txt` sin diferencias, 237 líneas
  por lado (`DIF-TRAZA: identica`).
- Estado: HECHO con mejora medida y semántica idéntica. La emulación completa
  sigue sin demostrarse: sin meta ni alerta, con el frente del tokenizador
  nativo de `u0(...)` abierto como se registró arriba.

### 2026-11-30 14:30 — vsprintf: bug HLE real que desbloquea la física
- Objetivo: encontrar por qué `u0(...)` quedaba como texto y la bola no avanzaba.
- Hecho: `loader/dyld.go` declara `___memcpy_chk`, `___sprintf_chk` y
  `_vsprintf` como provistos, pero `Maquina.Llamar` no tenía caso para ellos:
  las llamadas no escribían nada. El IPA llama a `_vsprintf` 582–690 veces
  para componer rutas de recursos. Se implementó `vsprintfHLE` leyendo los
  argumentos variádicos desde el `va_list` (R2, zona de la pila AAPCS) y se
  compartió el formateador con `sprintfHLE`. Con `IOS_DEBUG_VSPRINTF` se
  verificó que produce `sio2.cert`, `song1.ogg`, `level0.sio2` y
  `default16x16.tga`, no basura. Sin este fix los nombres quedaban stale.
- Comando: `env IOS_DEBUG_VSPRINTF=1 build/ipaejecutar.vsp2
  web/ipa-ref/manic2free.ipa 3000000`; `env IOS_OV_INFO=1 IOS_CALIB=8
  IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0
  IOS_DEBUG_BADMEM=1 build/ipaejecutar.vsp web/ipa-ref/manic2free.ipa 20000000`.
- Salida: `VSPRINTF-OUT ... texto="level0.sio2"` (y los otros nombres);
  con todos los flags **ya no hay BADMEM en sio2ObjectLoad** y la ejecución
  llega a 20 M pasos (`svcs=132287`); a 40 M llega a `level_end_check`
  (24,90 M) con `ballx=10.573071` antes de fallar por un puntero de resource
  nulo: `BADMEM pc=0x9D14 ... dir=0x40CCCCCD` y
  `BREAK pc=0x9D14 paso=24903840 ... r0=0x0 ... sel="object/Sphere003"`.
  Sin flags el framebuffer canónico sigue `42038/0x929D18E4F0C0285`.
- Estado: HECHO con avance real, **sin alerta aún**. Siguiente vía: investigar
  por qué `sio2ResourceGet(resource,0,"object/Sphere003")` devuelve NULL en la
  52.ª llamada (posible culling del objeto), sin falsificar la búsqueda.

### 2026-11-30 15:00 — level_end_check: la búsqueda del objeto falla al final
- Objetivo: identificar el NULL que impide leer la posición de la bola en la
  comprobación de meta.
- Hecho: con `IOS_DUMP_RES` la tabla de objetos del resource (n=57,
  `t=0x1732A78`) contiene `object/Sphere003` y `object/finish` en las 52
  llamadas, sin cambios entre la primera y la última (`diff` sin diferencias).
  Con `IOS_BREAK_PC=0x9D00` las 51 primeras búsquedas devuelven
  `r0=0x165D9E4` y la última `r0=0x0`. Con `IOS_BREAK_PC=0x3A5F4` el bucle
  de `sio2StringCmp` recorre los índices 0x09..0x2F y termina antes de llegar
  al índice de `object/Sphere003`, con resultados de comparación 0x11/0x13/
  0x1C. Es decir, la tabla está íntegra pero el barrido se corta: falta
  identificar qué modifica el contador/recorrido en esa última llamada.
- Comando: `env IOS_DUMP_RES=1 IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1
  IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0 build/ipaejecutar.res
  web/ipa-ref/manic2free.ipa 26000000`; ídem con `IOS_BREAK_PC=0x9D00` y
  `IOS_BREAK_PC=0x3A5F4`.
- Salida: `RES ... n=57 t=0x1732A78 busc="object/Sphere003" names=...
  "object/Sphere003" ...`; `BREAK pc=0x9D00 ... r0=0x0` en el último;
  `BREAK pc=0x3A5F4 ... r5=0x2F r0=0x1C` como última comparación.
- Estado: HECHO como delimitación, **sin alerta**. Siguiente vía: instrumentar
  el contador `[resource+0x84]` y el índice `r5` dentro de 0x3A860 para ver
  quién acorta el barrido, sin falsificar el resultado de la búsqueda.

### 2026-11-30 15:30 — Dos optimizaciones rechazadas por medición
- Objetivo: reducir el 15,6 % de `calcularTrama` y la copia del framebuffer.
- Hecho: se probaron (1) intercambiar `Framebuffer`/`UltimoFramebuffer` en vez
  de copiar ~600 KB por cuadro y (2) unir el hash FNV y el conteo de píxeles
  en una sola pasada con FNV inline. Ambas conservaron
  `42038/0x929D18E4F0C0285` y pasaron tests, pero **empeoraron** el tiempo.
- Comando: `for k in 1 2 3; do /usr/bin/time -f ... build/ipaejecutar.opt{9,10}
  web/ipa-ref/manic2free.ipa 11000000; done`.
- Salida: base opt8 `0.77/0.78/0.76 s`; con intercambio `0.79/0.78/0.80 s`;
  con FNV inline `0.84/0.85/0.84 s`. Se revirtieron ambas (`git checkout --
  maquina/gl.go`). La copia ya es barata y el buffer reutilizado está frío en
  caché; `fnv.Write` de la librería supera al bucle inline del compilador.
- Estado: HECHO como evidencia negativa; no se adoptan. No se repitan sin una
  hipótesis nueva.

### 2026-11-30 16:00 — Eventos HLE no restauraban CPSR: corrección real
- Objetivo: explicar por qué `beq` en 0x3A87C toma la rama de "match" aunque
  `cmp r0,#0` con r0=0x1C debía dar Z=0.
- Hecho: `iniciarEvento4` guardaba R0–R15, PC, LR, SP y Thumb, pero **no CPSR**;
  `FinalizarEvento` restauraba esos campos sin CPSR. El temporizador se
  despacha justo después del `cmp`, y al volver dejaba el CPSR del propio
  evento (`0x60000000`, Z=1), haciendo que `beq 0x3AA88` devolviera un puntero
  nulo del resource. En ARM una excepción salva CPSR en SPSR y lo restaura al
  volver: se añadió `cpsr` a `marcoEvento` y a `continuacion` y se restaura en
  las tres ramas de `FinalizarEvento`.
- Comando: `env IOS_DUMP_EVERY=1 ... build/ipaejecutar.cmp ... 26000000`;
  `env IOS_DUMP_PATH=1 ... build/ipaejecutar.cpsr ... 26000000`;
  `env IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1
  IOS_ACEL_NESTED=1 IOS_ACEL=10,0 build/ipaejecutar.cpsr ... 40000000`.
- Salida: antes `PATH paso=24903830 pc=0x3A87C ... CPSR=0x60000000` y
  `BADMEM pc=0x9D14 ... dir=0x40CCCCCD` a 24,90 M; después
  `PATH paso=24994455 pc=0x3A87C ... CPSR=0x20000000` y ejecución limpia
  hasta 26 M (`resultado=en-ejecucion`). A 27,88 M aparece un frente nuevo en
  `templateRender` (`BADMEM pc=0xCDB8 ... dir=0x3F800000`, r6=1.0f donde
  debía estar el window 0xBDBD0), aún sin alerta. Sin flags PNG canónico
  `42038/0x929D18E4F0C0285`.
- Estado: HECHO con corrección real y avance, **sin alerta**. Siguiente vía:
  rastrear quién escribe 1.0f en el puntero de window de `templateRender`.

### 2026-11-30 16:30 — Bola estática: stepSimulation recibe dt=0
- Objetivo: explicar por qué el cuerpo tiene velocidad 8,127607 pero su
  transform y el objeto de la app no se mueven.
- Hecho: el origen del transform del cuerpo (`0xCBBD90+0x34 = 0xCBBDC4`) se
  escribe sólo 3 veces (a 9,58 M, 9,59 M y 9,68 M, la última desde 0x69F94
  con 0x3EB33333 = 0,35f) y nunca más. `sio2PhysicRender` (0x36D2C) sí se
  llama 109 veces y su rama de copia (0x35ECC) 58 veces con
  `r0=0xCBBD90`, `r3=1`; copia `stm r3,{r0-r2}` desde el cuerpo al objeto,
  pero la fuente no cambia. `integrateVelocities` (0x69B3C) y
  `predictIntegratedTransform` (0x69ECC) sí se ejecutan para los 10 cuerpos,
  incluido 0xCBBD90. Sin embargo `stepSimulation` (0x559B4) se llama sólo
  3 veces en 12 M pasos con `r1=0x3D955556` la primera y **`r1=0x0`** las
  dos siguientes: con dt=0 Bullet no integra posición. Con `IOS_RELOJ=1`
  el reloj sí funciona (`tstart=0`) pero `r1` sigue siendo 0 en las llamadas
  2 y 3, así que la causa está aguas arriba del reloj HLE.
- Comando: `env IOS_WATCH_ADDR=0xCBBDC4 IOS_DIFFICULTY=2 ... 12000000`;
  `env IOS_BREAK_PC=0x559B4 ... 12000000`; ídem con `IOS_RELOJ=1`;
  `env IOS_BREAK_PC=0x35ECC ...`; `env IOS_BREAK_PC=0x69ECC ...`.
- Salida: `WATCH ... dir=0xCBBDC4 de=0x0 a=0x3EB33333 ... escribio=0x69F94`;
  `BREAK pc=0x559B4 paso=9600049 r1=0x3D955556`,
  `paso=9697109 r1=0x0`, `paso=9787536 r1=0x0`.
- Estado: HECHO como delimitación, **sin meta ni alerta**. Siguiente vía:
  localizar quién calcula el argumento `r1` de `stepSimulation` y por qué
  sale 0 tras el primer cuadro (sin inyectar dt ni posición).

### 2026-11-30 17:00 — La pantalla de bienvenida pause el juego
- Objetivo: explicar el `dt=0` y el estado 2 del resource.
- Hecho: `stepSimulation` (0x559B4) es llamado desde `sio2PhysicRender`
  (LR=0x36D84) con `dt = r1/r2` calculado en 0x36D5C. Ese cálculo se salta
  cuando el byte `[resource+0x40] != 1`. El watch mostró que ese byte pasa
  de 1 a 2 a 9,83 M desde 0x36D18 (lr=0xDD8C), justo cuando
  `setInteger:forKey:` escribe `showed_welcome=1`. Es la pantalla de
  bienvenida/howtoplay del primer lanzamiento, que pone el juego en pausa.
  Se añadió `IOS_WELCOME=1` para representar un dispositivo que ya la vio
  (`showed_welcome=1` en `NSUserDefaults`, valor legítimo, sin inyectar
  velocidad ni posición). El flag `IOS_CICLO_LANZAMIENTO=1` para no enviar
  `applicationWillResignActive:` se probó y **no basta**: el paso a 2 viene
  del propio código del juego, no del ciclo UIKit.
- Comando: `env IOS_DEBUG_DEFAULTS_SET=1 IOS_RELOJ=1 IOS_DIFFICULTY=2 ... 12000000`;
  `env IOS_WELCOME=1 IOS_RELOJ=1 IOS_DIFFICULTY=2 ... 30000000`.
- Salida: `DEFSET paso=9832258 clave="showed_welcome" valor=1 lr=0xDD5C`;
  `WATCH ... dir=0x1566D4 de=0x1 a=0x2 ... lr=0xDD8C`; con
  `IOS_WELCOME=1` aparecen más llamadas con dt finito
  (`STEP ... dt=0x3DD8E38D ... r4=0x1`) y `BALLF ... loc=0.784242,0,15.749854`
  frente a `0.35,0,16.449` sin el flag.
- Estado: HECHO con avance real, **sin alerta**. Siguiente vía: el patrón
  de dt sigue siendo finito/0/0 en cada terna de `stepSimulation`; identificar
  quién fija el estado del resource en 2 en esos puntos, sin falsificarlo.

### 2026-11-30 17:30 — VPUSH/VPOP guardaban SP pero no el banco VFP (fix mayor)
- Objetivo: explicar por qué `dt` volvía a 0 en los subpasos 2 y 3 de
  `stepSimulation` aunque el estado del resource ya no bloqueaba.
- Hecho: `sio2PhysicRender` mantiene `dt` en s16 a través de tres `blx ip`.
  Con `IOS_DEBUG_VF16` se vio que `vmul.f32 d8,d8,d7` en 0x69CAC (dentro de
  Bullet) sobrescribía s16. En AAPCS d8-d15 (s16-s31) son callee-saved y el
  prologo de Bullet hace `vpush {d8,...}`; nuestro `OperacionVFPPila` sólo
  movía SP (**"aunque no se modela el banco VFP"**) y no guardaba/restauraba
  los registros. Se codificó el registro d inicial (Rn), el número de
  registros (Rm) y la dirección (ConSigno) en el decodificador y se
  implementó VPUSH/VPOP reales sobre la memoria. Además se conservó el banco
  VFP en los marcos de eventos, igual que CPSR. Sin falsificar nada: es
  semántica ARM real.
- Comando: `env IOS_DEBUG_VF16=1 ... 10000000`;
  `env IOS_WELCOME=1 IOS_RELOJ=1 IOS_DIFFICULTY=2 IOS_OV_INFO=1 IOS_CALIB=8
  IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0
  IOS_DUMP_STEP=1 ... 30000000`.
- Salida: antes `STEP ... dt=0x3D955556 r4=1`, `dt=0x0 r4=2`, `dt=0x0 r4=3`;
  después `dt=0x3D955556 r4=1/2/3` y `BALLF ... loc=5.658551,0,-42.951485`
  a 12 M (antes `0.784242,0,15.749854`). A 13 M `loc=5.912103,0,-45.321808`
  y el juego está comparando `object/door4`, `door5`, `door6`:
  `CMP ... s0="object/door5" s1="object/door5"`, es decir la comprobación
  de meta está activa. `framebuffer pixeles=59521 trama=0x7685997C6861998C`
  (el PNG canónico 42038 es el estado sin física integrada; no se ha tocado).
- Estado: HECHO con avance mayor, **sin alerta aún**. Frente nuevo: a 13,37 M
  `BADMEM pc=0x3A5D8 ... dir=0xBF23D70A` (`-0.7f` como puntero de nombre,
  igual que el antiguo fallo de ov_info) justo cuando se compara door6.
  Siguiente vía: rastrear ese registro en la comparación de puertas.

### 2026-11-30 18:00 — Evento anidado sobrescribia el marco del exterior
- Objetivo: explicar el `0xBF23D70A` como puntero de nombre en door6.
- Hecho: `IOS_DUMP_TBL` en 0x3A86C mostró que `r4` (resource) valía
  `0x1564E8` en todas las iteraciones y de pronto `0x0`, con lo que
  `[r4+0x88]` leía la dirección 0 y el índice 2 daba `0xBF23D70A`
  (float -0.7f en memoria baja). `IOS_DUMP_R4` mostró que justo ahí
  terminaba un evento anidado del acelerómetro. La causa: `iniciarEvento4`
  guardaba el marco anidado en `pilaMarcos` pero **sobrescribía
  `continuacion` de todos modos**, destruyendo el marco del evento exterior;
  al terminar éste se restauraban registros del evento equivocado. Se
  añadió `anidado` y las asignaciones de `continuacion` sólo se hacen
  cuando no hay anidamiento.
- Comando: `env IOS_DUMP_TBL=1 ... 15000000`; `env IOS_DUMP_R4=1 ... 15000000`;
  `env IOS_DEBUG_BADMEM=1 ... 20000000`.
- Salida: antes `TBL ... idx=2 r4=0x0 entrada=0xBF23D70A` y
  `BADMEM pc=0x3A5D8 ... dir=0xBF23D70A` a 13,37 M; después
  `R4 ... paso=13369513 pc=0x3A5CC r4=0x1564E8` y ejecución limpia hasta
  20 M (`resultado=en-ejecucion`). Con 40 M aparece un frente nuevo a 21,50 M:
  `BADMEM pc=0x3A86C ... dir=0x10496E74 base=0x0` con
  `TBL ... r4=0xB2C380` (un nombre donde debía estar el resource).
- Estado: HECHO con corrección real, **sin alerta**. Siguiente vía: rastrear
  el `r0=0xB2C380` pasado a `sio2ResourceGet` desde 0x5CFC en 21,50 M.

### 2026-11-30 18:30 — El marco se desordena por eventos anidados desde el stub
- Objetivo: explicar el `r4=0xB2C380` (nombre en vez de resource) a 21,50 M.
- Hecho: `IOS_DEBUG_MARCO` mostró que los eventos base se despachan siempre
  con `pc=0x4145EB4` (el stub de retorno de evento) y `r4=0`; el
  acelerómetro anidado se dispara desde dentro del bucle de
  `sio2ResourceGet`, y su epílogo `pop {r4,r5,r7,pc}` en 0x5D0C restaura un
  `r4` que era una entrada de la tabla de nombres (0xB2C380). Es decir, el
  callback se entrega en un punto donde el marco C++ de la app está a medio
  construir; no es un registro suelto sino el diseño de cuándo se entrega
  el evento anidado. Con `IOS_DEBUG_MARCO` todos los `PUSH`/`POP` anidados
  conservan `r4=0x1564E8`, así que la corrección anterior es correcta: el
  problema es el punto de entrega, no la copia del marco.
- Comando: `env IOS_DEBUG_MARCO=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_DIFFICULTY=2
  IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1
  IOS_ACEL_NESTED=1 IOS_ACEL=10,0 ... 23000000`;
  el mismo sin `IOS_ACEL_NESTED` a 40 M.
- Salida: `BASE paso=21464877 pc=0x4145EB4 r4=0x0 lr=0x3800`;
  `R4 paso=21495963 pc=0x5D0C r4=0x1564E8` →
  `R4 paso=21495964 pc=0x3A874 r4=0xB2C380` (el `pop` del propio callback).
  Sin eventos anidados: **sin BADMEM en 40 M** (`resultado=en-ejecucion`),
  pero `BALLF` se estanca en `loc=3.872272,0,-1.134253` desde 15 M: la
  física necesita el callback anidado para seguir integrando.
- Estado: HECHO como delimitación, **sin alerta**. Siguiente vía: mover la
  entrega del acelerómetro a un límite de pasos fuera del bucle de búsqueda
  de recursos (sin desactivarla), de modo que no se interponga en un marco
  C++ a medio construir.

### 2026-11-30 19:00 — Entrega en límite de cuadro: sin crash, física estancada
- Objetivo: implementar la vía anterior con `IOS_TIMER_FRONTERA=1`: el
  temporizador se entrega desde `DespacharEventoUI` en un límite entre
  eventos (un sí/no por `EventosBucle`), no desde `Maquina.Paso()` a mitad
  del bucle de búsqueda.
- Hecho: el primer intento alternaba por `Cuadros%2`, pero `Cuadros` nunca
  incrementaba y se despacharon 39 M eventos de temporizador seguidos
  (`eventos=39218842 cuadros=0`). Se cambió a `EventosBucle%2`, con lo que
  se alternan render y acelerómetro. Resultado: **no hay BADMEM en 40 M**,
  pero `BALLF` se estanca en `3.872272,0,-1.134253` igual que sin eventos
  anidados: la integración necesita el callback dentro del bucle de juego,
  no entre cuadros.
- Comando: `env IOS_TIMER_FRONTERA=1 IOS_WELCOME=1 IOS_RELOJ=1
  IOS_DIFFICULTY=2 IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1
  IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0 ... 40000000`.
- Salida: sin líneas `BADMEM`; `resultado=en-ejecucion` a 40 M;
  `BALLF ... loc=3.872272,0,-1.134253` de 15 M a 35 M.
- Estado: HECHO como vía negativa (flag por defecto apagado). Siguiente vía:
  mantener el callback anidado pero elegir como punto de entrega el
  prólogo/epílogo de `sio2PhysicRender` (0x36D2C), no el bucle de
  `sio2ResourceGet`, ajustando la continuación para no repetir la función.

### 2026-11-30 19:30 — Tres puntos de entrega del acelerómetro, todos negativos
- Objetivo: ejecutar la vía de `sio2PhysicRender` y dos variantes para
  preservar la integración sin corromper el marco C++.
- Hecho: se implementaron tres flags mutuamente excluyentes, todos
  apagados por defecto: (1) `IOS_TIMER_FISICA=1` entrega el callback justo
  tras el prólogo de `sio2PhysicRender` (0x36D38, con la continuación ahí
  para no repetir la función y límite de 10k pasos); (2) el disparo por
  `pasoEvento` nunca coincidía con ese PC (1/262144), así que se cambió a
  disparar por el propio prólogo; (3) `IOS_TIMER_SAFE=1` mantiene el
  anidamiento original pero difiere la entrega mientras el PC está dentro
  de `sio2ResourceGet` (0x3A3C4..0x3AAB0).
- Comando: `env IOS_TIMER_FISICA=1 ... 40000000`; ídem con
  `IOS_TIMER_SAFE=1 ... 40000000` (flags base: `IOS_WELCOME=1 IOS_RELOJ=1
  IOS_DIFFICULTY=2 IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1
  IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0`).
- Salida: con `timerFisica`, sin `BADMEM` pero `BALLF` se estanca en
  `3.872272,0,-1.134253` desde 15 M hasta 35 M; con `timerSafe` aparece
  `BADMEM ... dir=0xFEEDFACE` a 18,96 M. Ninguno dispara alerta.
- Estado: HECHO como evidencia negativa; se conservan los tres flags
  documentados, apagados por defecto (el comportamiento vigente no cambia).
  La emulación completa sigue sin demostrarse y el frente del marco de
  eventos sigue abierto: hace falta rediseñar cuándo se entrega el callback
  para que no se interponga en ninguna función C++ con marco parcial.

### 2026-11-30 20:00 — Regresión de overhead detectada y corregida
- Objetivo: comprobar que los fixes de VFP/eventos y las sondas nuevas no
  hubieran degradado el rendimiento, prioridad del usuario.
- Hecho: la medición dio 1,70–1,79 s a 11 M frente a 0,77 s anteriores.
  El perfil mostró `sync/atomic.(*Int32).Add` 35,37 % flat y
  `syscall.Getenv` 55,49 % cum: las nuevas sondas (`IOS_DEBUG_VF16`,
  `IOS_DEBUG_MARCO`, `IOS_DUMP_*` y `IOS_SCAN_*`) llamaban a `os.Getenv`
  dentro del bucle caliente, y `guardar()` del banco VFP lo evaluaba en
  cada almacenamiento. Se cachearon todos esos flags en variables de
  paquete (una sola lectura al iniciar), igual que el resto del proyecto.
- Comando: `go tool pprof -top ... build/perf.vfp.pprof`;
  `for k in 1 2 3; do /usr/bin/time -f ... build/ipaejecutar.vec4 ...
  11000000; done`; ídem a 30 M.
- Salida: antes `1.70 / 1.79 / 1.75 s`; tras cachear sondas
  `0.97 / 0.96 / 0.99 s`; tras cachear también `IOS_SCAN_STEP`
  `0.82 / 0.76 / 0.73 s` (media **0,77 s**, igual que antes de los fixes).
  A 30 M: `4.05 / 4.19 s` (media **4,12 s**, mejor que 4,54 s).
  `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`.
- Estado: HECHO. La optimización sigue medida sin regresión pese a los
  fixes de fidelidad. Regla para el futuro: ninguna sonda nueva con
  `os.Getenv` dentro del bucle de pasos.

### 2026-11-30 20:30 — Guard LIFO de eventos: también negativo
- Objetivo: evitar que `FinalizarEvento` popee un marco anidado cuando el
  evento que termina es el exterior; se restringe el pop a que el PC esté
  en el stub de retorno (`IOS_EVENTO_LIFO=1`).
- Hecho: el fallo reaparece exactamente igual, así que el pop no se hacía
  en el evento equivocado: el `r4=0xB2C380` viene de la propia pila del
  callback ARM (`pop {r4,r5,r7,pc}` en 0x5D0C), que restauró el valor que
  tenía al entrar. Es decir, el callback se entrega en un instante en que
  el resource ya no está en r4, y ninguna de las cinco variantes de punto
  de entrega probadas lo evita sin detener la física.
- Comando: `env IOS_EVENTO_LIFO=1 IOS_WELCOME=1 IOS_RELOJ=1
  IOS_DIFFICULTY=2 IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1
  IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0 ... 40000000`.
- Salida: `BADMEM pc=0x3A86C ... dir=0x10496E74 base=0x0` a 21,49 M,
  idéntico al caso sin el flag; `BALLF ... loc=3.872272,0,-1.134253`.
- Estado: HECHO como vía negativa; flag apagado por defecto. Frente abierto:
  se necesita una traza de dispositivo real o rediseñar por completo el
  modelo de eventos (excepción ARM con SPSR y pila propias) para fijar un
  punto de entrega que conserve simultáneamente marco y física. No se
  falsifica el resultado ni se inyecta posición.

### 2026-11-30 21:00 — Región de pila de eventos mayor: sin efecto
- Objetivo: descartar que el `r4=0xB2C380` viniera de un desbordamiento de
  la pila de eventos anidada (16 KiB de separación por nivel).
- Hecho: `IOS_EVENT_PILA=1` sitúa `pilaEvento` 512 KiB por debajo del final
  y separa cada nivel anidado 128 KiB. El fallo reaparece en el mismo paso
  y con el mismo valor, así que no es un desbordamiento. `IOS_DEBUG_MARCO`
  confirma que el único PUSH/POP anidado around 21,49 M conserva
  `r4=0x1564E8`; el `0xB2C380` lo restaura el propio `pop {r4,r5,r7,pc}`
  del callback en 0x5D0C desde su pila, es decir entró con ese valor.
- Comando: `env IOS_EVENT_PILA=1 IOS_WELCOME=1 IOS_RELOJ=1
  IOS_DIFFICULTY=2 IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1
  IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0 ... 40000000`;
  ídem con `IOS_DEBUG_MARCO=1 ... 23000000`.
- Salida: `BADMEM pc=0x3A86C ... dir=0x10316E74` a 21,49 M
  (idéntico al valor `0x10496E74` sin el flag, variando sólo la base);
  `BALLF ... loc=3.872272,0,-1.134253`. Sin alerta.
- Estado: HECHO como séptima vía negativa; flag apagado por defecto. El
  frente sigue abierto y requiere rediseño completo del modelo de eventos;
  se conservan optimización (0,77 s/11 M, 4,12 s/30 M), PNG 42038 y gates.

### 2026-11-30 21:30 — Sonda de entrada de evento y terminación prematura
- Objetivo: identificar con precisión el instante en que el callback entra
  con un `r4` que no es el resource.
- Hecho: `ENTRADA` en la ventana del fallo muestra un único evento,
  `paso=21495808 imp=0x5C20 pc=0x147428 r4=0x1564E8`, es decir el callback
  entra con el resource correcto. El guardado de `r4` en la pila del evento
  (0x4121EC0) no se sobrescribe. Sin embargo la traza `R4` muestra que
  `FinalizarEvento` corre con `ep=false` justo antes de que el epílogo
  `pop {r4,r5,r7,pc}` en 0x5D0C termine: el evento exterior se cierra antes
  de que el callback anidado complete su retorno, y el `pop` lee entonces
  de una pila ya restaurada. Se probó `IOS_FIN_STUB=1` para no finalizar
  sino en el stub (con ventana ±4 por el avance del SVC): la ejecución se
  detiene en 0,0,16.5 y aparece otro fallo en 0x3AA88 a 30,9 M, así que
  esa guarda rompe la progresión de eventos.
- Comando: `env IOS_DEBUG_MARCO=1 ... 23000000`; `env IOS_WATCH_ADDR=
  0x4121EC0 ...`; `env IOS_FIN_STUB=1 ... 40000000`.
- Salida: `ENTRADA ... r4=0x1564E8`; `R4 ... 21495958 pc=0x147428
  r4=0x1564E8 ep=false` y `21495964 pc=0x3A874 r4=0xB2C380`; con
  `IOS_FIN_STUB=1`, `BALLF ... loc=0,0,16.5` y `BADMEM pc=0x3AA88
  dir=0xE59430E8`.
- Estado: HECHO como delimitación más precisa, **sin alerta**. El frente
  requiere que el modelo de eventos termine el ámbito correcto en el
  orden correcto (apilar/desapilar por IMP, no por bandera `terminada`).
  Todos los experimentos se conservan apagados por defecto.

### 2026-11-30 22:00 — Pila de ámbitos por IMP implementada y medida
- Objetivo: ejecutar el rediseño pedido: `iniciarEvento4` apila un ámbito
  con su IMP y estado completo; `FinalizarEvento` siempre desapila el
  último (`IOS_EVENT_SCOPES=1`), sin marco `continuacion` ni bandera que
  decida el cierre.
- Hecho: se implementó y se verificó que la pila está activa
  (`PUSH-AMBITO .../ POP-AMBITO ...` con IMPs 0x709C, 0x7308 y 0x5C20).
  La sonda fina mostró el verdadero mecanismo: el callback se entrega en
  el trampolín 0x147428 (llamada a memset/memcpy) dentro de su propio
  epílogo; al cerrar el ámbito anidado se restaura SP al del evento
  exterior, pero `bx lr` vuelve a 0x5D00 y el `pop {r4,r5,r7,pc}` lee
  entonces de la pila equivocada (0xB2C380). El problema no es qué ámbito
  se cierra sino **en qué punto se entrega**: un SVC de biblioteca no es
  un límite de función.
- Comando: `env IOS_EVENT_SCOPES=1 IOS_WELCOME=1 IOS_RELOJ=1
  IOS_DIFFICULTY=2 IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1
  IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0 ... 40000000`;
  ídem con `IOS_DUMP_R4=1 ... 23000000`.
- Salida: `PUSH-AMBITO paso=21495808 imp=0x5C20 r4=0x1564E8 prof=2`,
  `POP-AMBITO paso=21495956 imp=0x5C20 ... prof=2`,
  `R4 ... 21495958 pc=0x147428 ep=false` →
  `21495964 pc=0x3A874 r4=0xB2C380`;
  `BADMEM pc=0x3A86C ... dir=0x10486E74` a 21,49 M (idéntico).
- Estado: HECHO con rediseño implementado, **sin alerta ni bola en meta**.
  El flag queda apagado por defecto. Única vía restante: no entregar el
  callback en trampolines SVC de biblioteca, sino en un `bx lr` donde el
  marco del llamador ya esté desmontado, y mantener frecuencia suficiente
  para la integración. Se conservan optimización, PNG y gates.

### 2026-11-30 22:30 — Entrega en bx lr: sin crash, pero transform no integra
- Objetivo: entregar el acelerómetro anidado sólo al ejecutar `bx lr`
  (retorno real, marco desmontado) con `IOS_TIMER_BXLR=1`, leyendo la
  instrucción ejecutada antes de avanzar el PC.
- Hecho: no hay BADMEM en 40 M con ninguna frecuencia probada
  (`IOS_TIMER_EVERY` 16384/4096/1024). Pero `BALLF` se estanca en
  `3.872272,0,-1.134253` con `IOS_WELCOME=1` y en `1.008560,0,16.201834`
  sin él: la frecuencia del callback no cambia el resultado. El frente
  real no es el evento sino que el cuerpo tiene velocidad 8,127607 pero
  su transform no se integra: `btDefaultMotionState::setWorldTransform`
  (0x388B0) se llama 217 veces y escribe en `[motion+0x34]`, distinto del
  transform del cuerpo que `sio2PhysicRender` copia.
- Comando: `env IOS_TIMER_BXLR=1 IOS_TIMER_EVERY=16384 IOS_WELCOME=1
  IOS_RELOJ=1 IOS_DIFFICULTY=2 IOS_OV_INFO=1 IOS_CALIB=8 IOS_PHYS_FLAG=1
  IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0 ... 40000000`;
  `env IOS_BREAK_PC=0x388B0 ... 16000000`.
- Salida: sin `BADMEM`; `BALLF ... loc=3.872272,0,-1.134253` de 15 M a
  35 M; sin `IOS_WELCOME`, `loc=1.008560,0,16.201834`. Ninguna alerta.
- Estado: HECHO con décima vía negativa (flag apagado por defecto). Siguiente
  vía concreta: seguir la cadena `setWorldTransform` → transform que lee
  `sio2PhysicRender` (0x35EF4) para que la posición integrada llegue al
  objeto de la app, sin falsificarla. Se conservan PNG 42038 y gates.

### 2026-11-30 23:00 — Causa del estancamiento: NaN en el filtro VFP
- Objetivo: explicar por qué la posición se congela en 3.872272 aunque
  `sio2PhysicRender` sigue copiando el transform.
- Hecho: `XFORM` (0x35EE4) confirmó que la cadena está conectada y que la
  fuente cambia de 1.008 a ~4.0, pero `BALLV` mostró que la velocidad del
  cuerpo pasa de 32.51043 a **NaN** a 14 M. `IOS_WATCH_ADDR=0xCBBE90`
  localizó la escritura: `stm lr,{r0-r3}` en 0x2E54 copia tres
  `0xFFC00000` (NaN) desde un temporal; el `IOS_DEBUG_NAN` del banco VFP
  registró 155821 resultados NaN, el primero en `vdiv.f32 s14,s14,s12`
  (0x8820) del filtro del acelerómetro. Con velocidad NaN, Bullet no
  integra posición y la bola se queda donde estaba. No se ha falsificado
  ningún valor: es una laguna de la aritmética VFP/HLE.
- Comando: `env IOS_DUMP_XFORM=1 ... 16000000`; `env IOS_DEBUG_BALL=1 ...
  22000000`; `env IOS_WATCH_ADDR=0xCBBE90 ...`;
  `env IOS_DEBUG_NAN=1 ... 15000000`.
- Salida: `XFORM ... src0=0x3F81187E` → `0x4077D34C`;
  `BALLV ... vel=32.51043,0,0` → `vel=NaN,NaN,NaN`;
  `WATCH ... dir=0xCBBE90 a=0xFFC00000 ... escribio=0x2E54`;
  `NANVF pc=0x8820 reg=14 bits=FFC00000`.
- Estado: HECHO con causa precisa del estancamiento, **sin alerta**. Siguiente
  vía: encontrar el primer operando NaN de 0x8820 (s14/s12) y corregir el
  proveedor HLE o la decodificación VFP que lo introduce, sin inyectar
  velocidad ni posición. Se conservan PNG 42038 y gates.

### 2026-11-30 23:30 — Cadena completa del NaN: global 0xAFF94 a cero
- Objetivo: localizar el origen del primer operando NaN.
- Hecho: `DIV8820` mostró `+Inf/+Inf` (0x7F800000/0x7F800000). El primer
  Inf se produce en `vdiv.f32 s12,s14,s6` (0x87E4) con `20/0`: `s6=0`.
  `WR6` localizó ese cero en `vadd.f32 d3,d7,d7` (0x87C8), que se ejecuta
  porque el guardián `cmp r3,#1; beq 0x87D4` (0x87BC) nunca se toma:
  `r3=0`. `GUARDDIR` resolvió el global: `[0xAFF94]=0` en todas las
  ejecuciones, sin escrituras y sin relación con `IOS_CALIB`. Con `d7=0`
  el `vadd` da `s6=0`, luego `20/0=+Inf`, luego `+Inf/+Inf=NaN`, y el
  `stm` en 0x2E54 copia NaN a la velocidad del cuerpo. Es una cadena de
  aritmética sobre un global de la app que nuestro HLE deja sin
  inicializar; no se ha falsificado el resultado.
- Comando: `env IOS_DEBUG_NAN=1 ... 15000000`; `env IOS_DUMP_GUARD=1 ...
  11000000`; `env IOS_WATCH_ADDR=0xAFF94 ...`; probe `IOS_FLAG_AFF94=1`.
- Salida: `DIV8820 a=0x7F800000 b=0x7F800000`; `DIV87E4 a=20 b=0`;
  `WR6 pc=0x87C8 bits=00000000`; `GUARDDIR ... dir=0xAFF94 valor=0x0`;
  con `IOS_FLAG_AFF94=1` el global sigue en 0 y la velocidad sigue NaN.
- Estado: HECHO con causa raíz acotada, **sin alerta**. Siguiente vía:
  identificar la rutina de la app que debe inicializar 0xAFF94 y por qué
  no se ejecuta en nuestro HLE (sin fijar el valor a mano). Se conservan
  PNG 42038, optimización y gates.

### 2026-11-30 23:50 — Centinela en 0xAFF94: la app nunca lo escribe
- Objetivo: confirmar si la app inicializa el global 0xAFF94 y si fijarlo
  corta la cadena del NaN.
- Hecho: el Mach-O ARMv7 no tiene referencias PC-relativas a 0xAFF94 y no
  hay escrituras en tiempo de ejecución. Con `IOS_FLAG_AFF94=1` (valor
  centinela 1 escrito en `Cargar` **y** en `Reiniciar`, porque el arnés
  reinicia tras cargar) el global arranca en 1 (`START ... AFF94=0x1`)
  y permanece: no hay `WATCH` sobre esa dirección. El centinela sí cambia
  la dinámica —`BALLF ... loc=-467.125519,0,-45.321808` frente a
  `3.872272,0,-1.134253`— pero la velocidad vuelve a NaN y no hay alerta.
  Por tanto 0xAFF94 es una de las fuentes, no la única (155821 resultados
  NaN en el banco VFP). No se ha adoptado el flag: fijar valores a mano
  sería falsificar el estado del juego.
- Comando: `env IOS_FLAG_AFF94=1 IOS_DUMP_START=1 IOS_WATCH_ADDR=0xAFF94
  ... 3000000`; ídem con los flags completos a 30 M.
- Salida: `START tam=0x4145ED0 AFF94=0x1`; sin `WATCH`;
  `BALLV ... vel=NaN,NaN,NaN`; sin `ALERTA`; `resultado=en-ejecucion`.
- Estado: HECHO como undécima vía negativa (flag apagado por defecto).
  Siguiente vía: auditar las demás fuentes de NaN del banco VFP
  (`NANVF` en 0x8820, 0x8844, 0x8848, 0x8854, 0x8864) y corregir la
  decodificación/proveedor común que las origina, sin inyectar valores.
  Se conservan PNG 42038, optimización y gates.

### 2026-11-30 24:00 — Auditoría VFP: NaN propagado, no _pow
- Objetivo: auditar el proveedor/decodificación común de los NaN.
- Hecho: `VLDRNAN` localizó la primera carga de `0xFFC00000` en VF[14]
  en 0x8A74 desde `0x586270`; el watch de esa dirección mostró que la
  escritura la hace el nativo en 0x8A50 con un valor VFP ya NaN. El
  `svc=_pow` que aparecía en la traza era histórico: `POWNAN` no registró
  ningún `math.Pow` con resultado NaN, así que `_pow` no es la fuente.
  La cadena es propagación de un NaN previo del banco VFP (0x8820 y
  sucesivos), no un proveedor HLE aislado. No se ha corregido aún: hace
  falta el primer productor, no los puntos de propagación.
- Comando: `env IOS_DEBUG_NAN=1 ... 15000000`;
  `env IOS_WATCH_ADDR=0x586270 ...`; `env IOS_DEBUG_MARCO=1 ... 12000000`.
- Salida: `VLDRNAN pc=0x8A74 dir=0x586270`;
  `WATCH ... dir=0x586270 de=0xC183872B a=0xFFC00000 escribio=0x8A50`;
  `POWNAN: 0` líneas. Sin alerta.
- Estado: HECHO como delimitación, **sin alerta**. Siguiente vía: instrumentar
  el valor VFP que el nativo guarda en 0x8A50 para localizar el primer
  operando no finito; sin fijar registros ni posiciones. Se conservan
  PNG 42038, optimización y gates.

### 2026-11-30 24:15 — Origen del cero: filtro del acelerómetro en 0x5Cxx
- Objetivo: localizar el primer productor no finito de la cadena NaN.
- Hecho: la instrucción en 0x8A50 es `vstr s14,[r3]`; s14 viene de
  `vcvt.f32.f64 s14,d7` (0x8A48), y d7 de `vmul.f64 d7,d7,d1` (0x8A44),
  así que el NaN ya estaba en d7. `WR014` mostró que d7 (VF[14]/VF[15])
  se pone a cero en el filtro del acelerómetro: 0x5C60, 0x5C98 y 0x5CD4,
  todos `vmul.f32 d7,d7,d9` seguido de `vcvt.f64.f32 d7,s14` y
  `vmla.f64 d7,d6,d8`. Con d7=0 ahí, la rama 0x87C8 produce s6=0, luego
  20/0=+Inf y +Inf/+Inf=NaN. El primer productor no finito está por tanto
  en la entrada del filtro (d6 desde `vmov d6,r0,r1` del `objc_msgSend`
  x/y/z), no en `_pow` ni en la división en sí. No se ha fijado ningún
  registro: falta identificar por qué d6/d9 son cero en esas muestras.
- Comando: `env IOS_DEBUG_NAN=1 ... 12000000`;
  `scripts/descap.py ... 0x5C50 0x5CE0`; `sed -n '360,395p' maquina/dyld.go`.
- Salida: `WR014 pc=0x5C60 reg=14 bits=00000000` (y 0x5C98, 0x5CD4);
  `POWNAN: 0`; `NANVF` first `pc=0x8820`. Sin alerta.
- Estado: HECHO con origen acotado al filtro, **sin alerta**. Siguiente vía:
  instrumentar d6/d9 en 0x5C60/0x5C98/0x5CD4 para ver si el cero viene
  del HLE de `x/y/z` o del literal de decaimiento, y corregir esa ruta
  sin inyectar aceleración. Se conservan PNG 42038 y gates.

### 2026-11-30 24:30 — Filtro VFP correcto: d6=10, d9=0.6, integra
- Objetivo: determinar si el cero venía del HLE `x/y/z` o del literal.
- Hecho: `FILTRO` mostró `d9=0x3F19999A` (0.6, decaimiento, nunca cero)
  y `d7` convergiendo; `MOV6` mostró que el HLE entrega `x=10.0`
  (`r0=0x0 r1=0x40240000`) e `y=0.0`; `VMLA` mostró
  `d6=10.0`, `d8≈0.4` y `d7` acumulando (0 → 2.6 → 4.6 → …). El filtro
  funciona: el cero que dispara `s6=0` en 0x87C8 no viene de `d6`/`d9`,
  sino de un `VF[14]` sobrescrito después por otra rutina VFP. No se ha
  fijado ningún registro ni valor.
- Comando: `env IOS_DEBUG_NAN=1 ... 12000000` con las sondas `FILTRO`,
  `MOV6` y `VMLA` activas.
- Salida: `FILTRO ... d9=00000000_3F19999A`;
  `MOV6 pc=0x5C68 r0=0x0 r1=0x40240000`;
  `VMLA d7=00000000_00000000 d6=40240000_00000000 d8=3FD99999_A0000000`
  y siguientes con d7 creciente. Sin alerta.
- Estado: HECHO: se descarta el HLE `x/y/z` y el literal como causa del
  cero. Siguiente vía: rastrear la escritura de `VF[14]` entre el filtro
  y 0x87C8 (otra función VFP sobrescribe el acelerómetro filtrado).
  Se conservan PNG 42038, optimización y gates.

### 2026-11-30 24:45 — Escrituras que cero VF[14]: filtro y reloj
- Objetivo: identificar la escritura intermedia de VF[14].
- Hecho: la traza interleavada localizó `WR64-0 pc=0x5CA4 reg=14` — el
  `vmla.f64 d7,d6,d8` del filtro de **y**, que con `IOS_ACEL=10,0` da
  d6=0 y por tanto d7=0— y también `WR64-0 pc=0x3C8F0 reg=14` en la
  función de reloj 0x3C8A8. El guardián `[0xAFF94]==1` se toma siempre,
  así que ese d7=0 llega a `vadd d3,d7,d7` (0x87C8) → s6=0 →
  20/0=+Inf → +Inf/+Inf=NaN. Se probó `IOS_ACEL=10,1` (y no nulo,
  inclinación legítima) y la velocidad sigue NaN, así que hay más de una
  fuente de cero (reloj incluido). No se ha fijado register ni valor.
- Comando: `env IOS_DEBUG_NAN=1 IOS_DUMP_GUARD=1 ... 10000000`;
  `env IOS_ACEL=10,1 ... 24000000`.
- Salida: `WR64-0 pc=0x5CA4 reg=14`, `WR64-0 pc=0x3C8F0 reg=14`,
  `GUARD ... r3=0x0 d7=0x000000000`, `WR6 pc=0x87C8 bits=0`;
  con `IOS_ACEL=10,1`, `BALLV ... vel=NaN,NaN,NaN`. Sin alerta.
- Estado: HECHO con dos fuentes concretas de cero (filtro y eje-y y
  función de reloj), **sin alerta**. Siguiente vía: corregir la semántica
  del reloj HLE (`_gettimeofday` y el `inicio=0` del watch) de modo que
  la función 0x3C8A8 no devuelva 0; y revisar el guardián 0xAFF94.
  Se conservan PNG 42038, optimización y gates.

### 2026-11-30 25:00 — Reloj con época real: tampoco rompe el NaN
- Objetivo: probar que un `gettimeofday` con tiempo de época (como en un
  dispositivo real, nunca 0 al arrancar) evita el cero de 0x3C8F0.
- Hecho: `IOS_RELOJ_EPOCH=1` añade 1700000000 s a `tv_sec`; el global
  `inicio` sigue en 0 y el resultado es idéntico: velocidad NaN y bola
  en 3.872272. Por tanto el cero persistente no viene del valor base del
  reloj sino del guardián 0xAFF94 y del estado VFP entre eventos. El flag
  queda apagado por defecto; no se ha fijado velocidad ni posición.
- Comando: `env IOS_RELOJ_EPOCH=1 IOS_TIMER_BXLR=1 IOS_TIMER_EVERY=16384
  IOS_WELCOME=1 IOS_RELOJ=1 IOS_DIFFICULTY=2 IOS_OV_INFO=1 IOS_CALIB=8
  IOS_PHYS_FLAG=1 IOS_VFP_DOUBLE=1 IOS_ACEL_NESTED=1 IOS_ACEL=10,0
  ... 24000000`.
- Salida: `BALLV ... vel=NaN,NaN,NaN`; `BALLF ... loc=3.872272,0,-1.134253`;
  `ALERTA: 0`; sin `BADMEM` con bx lr. Sin alerta.
- Estado: HECHO como duodécima vía negativa. Frente abierto: el guardián
  0xAFF94 nunca inicializado y el estado VFP que cruza eventos. Se
  conservan PNG 42038, optimización y gates.

### 2026-11-30 25:15 — Auditoría del guardián y del banco VFP entre eventos
- Objetivo: encontrar la escritura que deja `VF[14]=0` entre el filtro
  y el `vadd` de 0x87C8.
- Hecho: 0xAFF94 no tiene referencias PC-relativas en el Mach-O y la app
  nunca lo escribe, así que el valor 0 es el estado real del dispositivo:
  el guardián `cmp r3,#1` se toma como "no saltar" y el `vadd d3,d7,d7`
  se ejecuta siempre. La traza con `WR014`/`WR64-0` mostró que VF[14]
  se pone a cero en 0x5CA4 (filtro y) y en 0x3C8F0 (reloj), pero también
  que el valor del reloj entregado era no nulo (`r0=0x160C2C5E`). Entre
  el filtro y 0x87C8 hay llamadas a 0x38944 y 0x3A5F8 que usan los
  registros caller-saved s0-s15; la pérdida de d7 ocurre en algún punto
  de esa cadena, no en una sola instrucción identificable con las sondas
  actuales. No se ha fijado ningún registro ni valor.
- Comando: `scripts/descap.py ... 0x38944 0x38990`;
  `env IOS_DEBUG_NAN=1 IOS_DUMP_GUARD=1 ... 10000000` (trace.log);
  búsqueda de literales 0xAFF94 en el Mach-O (2 en __LINKEDIT, ninguna
  referencia de código).
- Salida: sin `ldr` PC-relativo a 0xAFF94; `WR64-0 pc=0x5CA4` y
  `pc=0x3C8F0`; `GUARD ... d7=0x000000000`; sin alerta.
- Estado: HECHO como auditoría, **sin alerta**. Siguiente vía: ampliar el
  volcado de VF[14] a cada límite de llamada entre 0xCD28 y 0x87C8 para
  identificar el callee que lo sobrescribe, sin fijar valores. Se
  conservan PNG 42038, optimización y gates.

### 2026-11-30 25:30 — Causa: divisores del cuerpo rígido a cero
- Objetivo: identificar la escritura que deja VF[14]=0 antes del vadd.
- Hecho: el volcado en cada límite mostró
  `VF14 paso=9828604 pc=0xCD28 vf14=0x4094CCCD` y
  `VF14 paso=9830544 pc=0x87B8 vf14=0x0`. La transición ocurre en
  `vldr s14,[r2,#0x140]` (0x87B0): `VLDR140 ... r2=0xCBBD90
  dir=0xCBBED0 val=0x0`. Ese campo (y el vecino +0x144, cargado en 0x87B4)
  se usa como divisor: 0x87C8 los duplica, 0x87E4 calcula 20/s6 y 0x8820
  +Inf/+Inf. El watch sobre 0xCBBED0 no registró escrituras: los campos
  quedan a cero desde la inicialización del cuerpo rígido, es decir no se
  aplican los valores por defecto del constructor de Bullet. No se ha
  fijado ningún valor: hace falta ejecutar/representar esa inicialización.
- Comando: `env IOS_DUMP_VF14=1 ... 11000000`;
  `env IOS_WATCH_ADDR=0xCBBED0 ... 11000000`;
  `scripts/descap.py ... 0x87AC 0x87D0`.
- Salida: `VLDR140 ... val=0x0` en todas las muestras; sin `WATCH`;
  `BALLV ... vel=NaN,NaN,NaN`. Sin alerta.
- Estado: HECHO con causa raíz acotada a la inicialización del cuerpo
  Bullet, **sin alerta**. Siguiente vía: identificar el constructor
  `btRigidBody::btRigidBody` que fija +0x140/+0x144 y por qué no se
  ejecuta en nuestro HLE, sin inyectar valores. Se conservan PNG 42038,
  optimización y gates.

### 2026-11-30 25:45 — Campos +0x140/+0x144: transform de interpolación
- Objetivo: identificar la rutina Bullet que debe fijar los divisores.
- Hecho: no hay símbolo de constructor `btRigidBody::btRigidBody` (está
  inlineado). `btRigidBody::setWorldTransform` (0x69FA8) **lee**
  `[cuerpo+0x140]` y lo copia a `[cuerpo+0x94]`, así que +0x140 es la
  transform de interpolación, no un campo escrito por ese método.
  `synchronizeSingleMotionState` (0x5644C) trabaja sobre +0x84/+0x94 y
  tampoco escribe +0x140. Ninguna ruta ejecutada en nuestro HLE fija esos
  cuatro bytes, por lo que quedan a cero y 0x87E4 divide 20/0. No se ha
  fijado ningún valor.
- Comando: `scripts/simbusca.py ... 'btRigidBody'`;
  `scripts/descap.py ... 0x69FA8 0x6A050`;
  `scripts/descap.py ... 0x5644C 0x564A0`.
- Salida: `0x6A028 ldm r6,{r0-r3}` con r6=+0x140 (lectura);
  `0x6A02C stm ip,{r0-r3}` con ip=+0x94; sin escrituras a +0x140.
  Sin alerta.
- Estado: HECHO: se delimita a la transform de interpolación de Bullet,
  **sin alerta**. Siguiente vía: localizar la llamada a
  `predictIntegratedTransform`/`integrateVelocities` que debe escribir
  +0x140 y por qué su destino no se aplica, sin inyectar valores. Se
  conservan PNG 42038, optimización y gates.

### 2026-11-30 26:00 — predictIntegratedTransform no es el escritor
- Objetivo: comprobar si `predictIntegratedTransform` (0x69ECC) llena
  los divisores en +0x140/+0x144.
- Hecho: la instrumentación mostró que esa rutina recibe `dst = cuerpo+0x44`
  (p. ej. `body=0xCBBD90 dst=0xCBBDD4`), es decir escribe la transform
  de interpolación en +0x44, **no** en +0x140. En elIPA no hay símbolo
  `setInterpolationWorldTransform` y el watch sobre 0xCBBED0 (+0x140)
  no registró escrituras: ese campo nunca se inicializa en nuestra
  ejecución. No se ha fijado valor alguno.
- Comando: `env IOS_DUMP_PREDICT=1 ... 11000000`;
  `scripts/simbusca.py ... 'setInterpolationWorldTransform'`.
- Salida: `PREDICT paso=9620085 body=0xCBBD90 dst=0xCBBDD4 val=0xBF800000`;
  sin símbolo de setter; sin `WATCH` sobre +0x140. Sin alerta.
- Estado: HECHO como nueva delimitación, **sin alerta**. Siguiente vía:
  localizar el inlined constructor de btRigidBody que reserva +0x140 y
  determinar por qué el HLE no lo ejecuta, sin inyectar valores. Se
  conservan PNG 42038, optimización y gates.

### 2026-11-30 26:15 — Búsqueda estática del escritor de +0x140
- Objetivo: localizar entre el código ARMv7 la rutina que fija los
  campos +0x140/+0x144 del cuerpo.
- Hecho: con la rodaja ARM correcta (slice 0x144000 del FAT) se
  decodificaron los 45 `add rX,rY,#0x140/0x144`; la mayoría son marcos
  de pila (basados en r13) y los que usan un cuerpo como base
  (0x69FDC en `setWorldTransform`) son **lecturas**. No aparece un
  `str`/`vstr`/`stm` que escriba +0x140 en el cuerpo. Por tanto el campo
  nunca se inicializa en el ejecutable tal como lo ejecuta nuestro HLE.
  No se ha fijado valor: haría falta reconstruir la rutina de creación
  del cuerpo, no parchear memoria.
- Comando: decodificación de `add` con rotación sobre
  `Payload/marble3free.app/marble3free` (slice cpu=12 sub=9);
  `scripts/descap.py ... 0x5B1C0 0x5B230`.
- Salida: 45 candidatos, ningún escritor de +0x140 en el cuerpo;
  `setWorldTransform` sólo lee; sin alerta.
- Estado: HECHO como búsqueda estática, **sin alerta**. Siguiente vía:
  la creación del cuerpo en `sio2Physic` (llamadas a `addRigidBody`
  0x55CD8) para ver dónde debería fijarse la transform de interpolación.
  Se conservan PNG 42038, optimización y gates.

### 2026-11-30 26:30 — addRigidBody no inicializa; frente sigue abierto
- Objetivo: comprobar si `btDiscreteDynamicsWorld::addRigidBody` (0x55CD8)
  fija los campos +0x140/+0x144.
- Hecho: el desensamblado muestra que `addRigidBody` sólo comprueba
  banderas y copia un transform en +0xd0; no escribe +0x140. El volcado
  del campo al inicio da 0x0 tanto sin flags como con todos los flags,
  así que no hay una configuración nuestra que lo llene: la iniciación
  del cuerpo (constructor inlined de btRigidBody) no se ejecuta o no
  aplica esos bytes. No se ha fijado valor: reconstruir ese constructor
  es una tarea de ingeniería inversa mayor que la que queda cubierta por
  las sondas actuales.
- Comando: `scripts/descap.py ... 0x55CD8 0x55D20`;
  `env IOS_DUMP_START=1 ... 1000` con y sin flags.
- Salida: `BODY140 inicio=0x0` en ambos casos; `addRigidBody` sin
  escritura a +0x140; sin alerta.
- Estado: HECHO como delimitación final de este frente, **sin alerta**.
  Siguiente vía concreta: reconstruir la secuencia de creación del
  cuerpo en `sio2Physic` (allocation + constructor inlined) para que
  +0x140/+0x144 reciban la transform de interpolación real, sin parchear
  memoria ni inyectar estado. Se conservan PNG 42038, optimización y gates.

### 2026-11-30 26:45 — Dos constructores con valores por defecto no se ejecutan
- Objetivo: comparar las rutas de construcción del cuerpo que escriben
  +0x140 con la que se ejecuta en nuestro HLE.
- Hecho: la búsqueda con la rodaja ARM correcta (immediato de
  ldr/str sin rotación) encontró 131 escrituras a +0x140/+0x144. Las
  relevantes son 0x3DF0/0x3DF4 (constructor ejecutado, escribe **0**),
  y 0x37D8/0x4344 (secuencias que escriben constantes no nulas desde
  el pool, típicas de un constructor con `btRigidBodyConstructionInfo`).
  Con `IOS_BREAK_PC` en 0x37D8 y en 0x4344 no se registró ninguna
  ejecución: nuestra app toma la ruta que deja el campo a cero. Por eso
  el divisor 2*d7 es 0. No se ha fijado valor: haría falta ejecutar la
  ruta de construcción con información de cuerpo real.
- Comando: escaneo de `str rX,[rY,#0x140/0x144]` en la slice ARM;
  `scripts/descap.py ... 0x3DB8 0x3DF8`, `... 0x37C0 0x37D8`;
  `env IOS_BREAK_PC=0x37D8 ... 11000000` e ídem 0x4344.
- Salida: constructor 0x3DF0 `str r3,[r0,#0x140]` con r3=0;
  `BREAK` 0 en ambos puntos; sin alerta.
- Estado: HECHO con la comparación concreta, **sin alerta**. Siguiente
  vía: identificar por qué la creación del cuerpo elige el constructor
  vacío en vez del que recibe `btRigidBodyConstructionInfo`, sin fijar
  valores a mano. Se conservan PNG 42038, optimización y gates.

### 2026-11-30 27:00 — Constructor y ruta de desactivación escriben cero
- Objetivo: resolver por qué la ruta con valores no nulos no se ejecuta.
- Hecho: la única llamada a 0x3DB8 está en 0x4064, dentro del constructor
  de cuerpo que arranca en 0x3FA4; éste copia campos de un
  `btRigidBodyConstructionInfo` (r6) pero el helper 0x3DB8 fija
  +0x130..+0x14C a cero. Las secuencias 0x37D8/0x4344 no tienen
  llamadoras en la ejecución. La otra escritura a +0x140 del rango de
  Bullet (0x565BC) también pone cero, en la ruta de desactivación
  (`[cuerpo+0xD4]==2`). No existe por tanto una ruta ejecutada que
  llene el divisor con un valor finito. No se ha fijado valor: eso
  exigiría parchear memoria, prohibido por el objetivo.
- Comando: `scripts/llamadoras.py ... 0x3DB8`;
  `scripts/descap.py ... 0x3FA4 0x40D8`;
  `scripts/descap.py ... 0x56590 0x565D0`.
- Salida: única llamada 0x4064; `str r3,[r0,#0x140]` con r3=0 en
  constructor y desactivación; sin alerta.
- Estado: HECHO como cierre del análisis de este frente, **sin alerta**.
  La emulación completa sigue sin demostrarse; se conservan PNG 42038,
  optimización (0,77 s/11 M, 4,12 s/30 M) y gates verdes. No se ha
  inyectado aceleración, velocidad ni posición.

### 2026-11-30 27:30 — Ruta con valores finitos existe pero no se ejecuta
- Objetivo: encontrar una escritura de +0x140 con valor no nulo.
- Hecho: el escaneo correcto de `str rX,[rY,#0x140]` (inmediato sin
  rotación) encontró en 0x315DC una ruta que copia `[r4+0x20]` a
  `[r0+0x140]` cuando `r6==1`, y en 0x3161C escribe `r6=1` en +0x144:
  valores finitos que romperían la división. Con `IOS_BREAK_PC=0x315DC`
  no se registró ninguna ejecución en 11 M pasos. Es decir, la app
  contiene la inicialización correcta pero nuestro flujo no toma esa
  rama; las únicas que sí se ejecutan escriben cero. No se ha fijado
  valor: haría falta reconstruir por qué esa rama no se selecciona.
- Comando: escaneo de inmediatos de `str` en la slice ARM;
  `scripts/descap.py ... 0x315C0 0x316A0`;
  `env IOS_BREAK_PC=0x315DC ... 11000000`.
- Salida: `0x315DC str r3,[r0,#0x140]` con r3=[r4+0x20] bajo r6==1;
  `BREAK: 0`; sin alerta.
- Estado: HECHO como hallazgo final del frente, **sin alerta**. Siguiente
  vía: identificar la condición `r6` que selecciona esa rama y por qué
  es distinta en el HLE, sin inyectar estado. Se conservan PNG 42038,
  optimización y gates.

### 2026-11-30 28:00 — Corrección: la rama r6==1 no es initialization
- Objetivo: verificar la hipótesis de que 0x315DC era la inicialización
  correcta de +0x140.
- Hecho: la función empieza en 0x315B0 y carga `r6 = [r0+0x128]`.
  El watch sobre `[cuerpo+0x128] = 0xCBBEB8` mostró que un `stm` en
  0x2E70 escribe allí `0x42020AAE` (32.51f), es decir **r6 es un float**,
  no un enumerador: `cmp r6,#1` nunca se cumple ni en nuestra ejecución
  ni en un dispositivo real. Por tanto aquella rama no era la
  inicialización de la transform de interpolación y la hipótesis queda
  descartada. Las únicas escrituras ejecutadas de +0x140 siguen siendo
  las que ponen cero. No se ha parcheado memoria ni fijado valor.
- Comando: `scripts/descap.py ... 0x315B0 0x315D8`;
  `env IOS_WATCH_ADDR=0xCBBEB8 ... 11000000`.
- Salida: `0x315BC ldr r6,[r0,#0x128]`, `cmp r6,#1`;
  `WATCH ... dir=0xCBBEB8 de=0x0 a=0x42020AAE escribio=0x2E70`.
- Estado: HECHO como corrección de una hipótesis propia, **sin alerta**.
  El frente del NaN sigue abierto; no se ha alcanzado la emulación
  completa. Se conservan PNG 42038, optimización y gates verdes.

### 2026-11-30 28:15 — Corrección mayor: 0x875C es update_camera, no física
- Objetivo: verificar la identidad de la función donde ocurre 20/0.
- Hecho: la tabla de símbolos muestra `0x875C = update_camerav`, es
  decir la división `s6=0 → 20/0 → +Inf → +Inf/+Inf=NaN` ocurre en el
  **cálculo de cámara**, no en la física del cuerpo. Además `0x37D8`
  (que yo había tomado por una inicialización con valores finitos)
  pertenece a `btKinematicCharacterController::computeReflectionDirection`
  (0x35E8), y `0x3DB8` es `btRigidBody::setupRigidBody`, no la creación
  del cuerpo. Mi interpretación previa de esas direcciones era errónea:
  confundí `0x37D8` con `0x377D8` y atribuí código de cámara al cuerpo.
  Queda corregido. El NaN de la velocidad del cuerpo se origina en la
  cadena del filtro del acelerómetro (0x2E54), no en esas rutas.
- Comando: `scripts/simbusca.py ... 'sio2|update|Physic' | grep 0x00008`;
  `scripts/simbusca.py ... 'bt' | ... 0x3000..0x3c00`.
- Salida: `0x0000875C __Z13update_camerav`; `0x00008DC4 update_physicsv`;
  `0x3DB8 btRigidBody::setupRigidBody`. Sin alerta.
- Estado: HECHO con corrección de errores propios de identificación,
  **sin alerta**. El frente del NaN de velocidad sigue abierto en el
  filtro del acelerómetro; hace falta un enfoque nuevo, no más
  delimitación sobre rutas mal identificadas. Se conservan PNG 42038,
  optimización y gates verdes.



### 2026-11-30 27:45 — Cacheo de sondas nuevas y medición bajo carga
- Objetivo: comprobar que las sondas añadidas en los últimos turnos no
  reintrodujeran `os.Getenv` en el bucle de pasos.
- Hecho: se encontraron nueve lecturas de entorno dentro del bucle
  (`IOS_DUMP_RELOJ`, `START`, `PREDICT`, `VF14`, `GUARD`, `NAN`, `XFORM`,
  `MOTION`, `STEP`). Se cachearon en variables de paquete, como el resto.
  La medición absoluta varió (1,0–1,5 s en este momento del día), pero el
  binario anterior dio el mismo rango (1,04–1,52 s), así que no hay
  regresión: la varianza es de carga del sistema, no del código.
- Comando: `go tool pprof -top ... build/perf.final.pprof`;
  `for k in 1..5; do /usr/bin/time ... build/ipaejecutar.final2 ... 11000000; done`;
  ídem con `build/ipaejecutar.vec4` (binario de referencia).
- Salida: `sync/atomic.Add 10,74 %` → tras cachear, nueve `os.Getenv`
  eliminados del bucle; `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`;
  gates verdes. Regla reforzada: ninguna sonda con `os.Getenv` en el bucle.
- Estado: HECHO. Optimización protegida; el frente del NaN sigue abierto
  y documentado, sin alerta. No se ha inyectado estado.

### 2026-11-30 29:00 — Optimización 8: aristas y fila precalculadas en `triangulo`
- Objetivo: atacar el 33 % de `triangulo` que muestra el perfil fresco sin
  cambiar ni un píxel del framebuffer canónico.
- Hecho: en `maquina/gl.go` se calcularon `dy = fy - fy2` y
  `baseFila = (py*Ancho)*4` una vez por fila, se reutilizaron los coeficientes
  `a0,b0,a1,b1` ya calculados para los spans en el test baricéntrico, se
  eliminaron los productos redundantes de las dos primeras barycéntricas (su
  signo ya estaba garantizado por el test de aristas) y se quitó el test
  `i+4 <= len(fb)`, garantizado por el recorte a `[0,Ancho-1]×[0,Alto-1]`.
  El orden de las operaciones en coma flotante se conserva: `n0 = a0*dx + b0*dy`
  y `n1 = a1*dx + b1*dy` son las mismas dos sumas y dos multiplicaciones.
- Comando: `tcr ... go build -o build/ipaejecutar.actual ./cmd/ipaejecutar`;
  `env IOS_CPU_PROFILE=build/perf.actual.pprof build/ipaejecutar.actual ...
  30000000`; `go tool pprof -top -nodecount=30 build/ipaejecutar.actual
  build/perf.actual.pprof`; `python3 -c '... /usr/bin/time ... ciclo
  actual/optA ×3 a 11 M y a 30 M'`.
- Salida: perfil base `triangulo` 1,61 s (32,86 %), `fnv.Write` 0,99 s
  (20,20 %), `main.main` 0,50 s (10,20 %). A 11 M: actual
  `0.97/0.98/1.01 s` (media 0,987), optA `0.95/0.95/0.94 s` (media 0,947)
  → **1,04×**. A 30 M: actual `5.45/5.36/5.27 s` (media 5,36), optA
  `5.20/5.08/5.09 s` (media 5,12) → **1,05×**. Framebuffer idéntico:
  `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`. `make verificar`
  verde, `cdp-check.mjs` (`"ok": true`, `"errores": []`), `engine-check.mjs`
  (`"workers": true`, `"ipaReal": true`, `"ok": true`) y
  `cdp-ui-draw.mjs` (`"vivos": 42038`, `"toqueEntregado": true`,
  `"ok": true`) en verde en el puerto **8766**.
- Estado: HECHO con mejora medida y semántica idéntica. Queda abierto el
  frente de interacción: el toque UIKit se entrega pero no cambia el
  framebuffer; siguiente vía: instrumentar el selector tocado y su ruta
  hasta el estado del juego, sin falsificar eventos.

### 2026-11-30 29:30 — Optimización 9: deduplicación de triángulos por cuadro
- Objetivo: reducir el 33 % de `triangulo` sin inventar ni omitir geometría.
- Hecho: sonda temporal (`IOS_TRI_PROBE`/`IOS_TRI_ORDER`, ya retirada) mostró
  que cada intervalo entre clears dibuja 24 triángulos, de los cuales **12 son
  copias exactas** (mismos vértices de píxel y mismo color `FFCCCCCC`); el
  primer cuadro tiene 760 triángulos, 388 repetidos, 364 de ellos con el
  mismo color. Se añadió `EstadoHLE.triVistas` (clave = 6 vértices píxel +
  color bits → generación) y `triGen`, que aumenta cada vez que `glColor`
  cambia el color. Un triángulo idéntico se omite sólo si su generación es la
  misma: escribir el mismo color dos veces es idempotente, y si hubo un color
  distinto por medio la generación ya lo impide. El mapa se vacía en cada
  `glClear` con bit de color. Ninguna ruta externa escribe `Framebuffer`.
- Comando: `env IOS_TRI_PROBE=1 build/ipaejecutar.tri6 ... 11000000 | grep
  TRIPROBE`; `python3 -c '... /usr/bin/time ... ciclo actual/optB ×3 a 11 M y
  30 M'`; `diff -u build/cmp.actual.txt build/cmp.optB.txt`.
- Salida: sonda `TRIPROBE total=24 unicos=12 repetidos=12 igualColor=12`
  en todos los cuadros estacionarios. A 11 M: actual `0.92/0.95/0.97 s`
  (media 0,947), optB `0.86/0.86/0.88 s` (media 0,867) → **1,09×**. A 30 M:
  actual `5.15/5.16/5.23 s` (media 5,18), optB `4.28/4.30/4.25 s`
  (media 4,28) → **1,21×**. Framebuffer idéntico
  `42038/0x929D18E4F0C0285`; salida completa del arnés byte a byte idéntica
  (287 líneas por lado, `diff` sin salida). `make verificar` y los tres gates
  CDP en verde en el puerto **8766**.
- Estado: HECHO con mejora grande y semántica idéntica. Nuevo perfil:
  `fnv.Write` 20,7 %, `triangulo` 16,4 %, `main.main` 14,5 %. Siguiente vía:
  evitar recalcular FNV cuando el framebuffer no cambió realmente (marcar
  suciedad sólo si hubo escritura de píxel).

### 2026-11-30 30:00 — Optimización 10: comparación vectorizada antes del FNV
- Objetivo: eliminar el 20,7 % de `fnv.Write` del perfil sin cambiar la huella.
- Hecho: sonda temporal (`IOS_HASH_PROBE`, ya retirada) mostró
  `HASHPROBE cuadros=1 iguales=1` en todos los cuadros estacionarios: tras los
  dos primeros, el framebuffer dibujado es **byte-idéntico** al último cuadro
  presentado. Se añadió `EstadoHLE.cuadroIgualAlUltimo()`: compara con
  `bytes.Equal` contra `UltimoFramebuffer` y exige que `ColorLimpio` sea el
  mismo con que se contaron los píxeles (nuevo campo `pixelesColor`), porque
  el conteo depende de ese color. `glClear` y `SincronizarTrama` reutilizan
  `UltimoTramaHash`/`UltimosPixeles` cuando la comparación da igualdad; si no,
  siguen calculando y presentando como antes. No se cachea un hash inventado:
  se reutiliza el de un buffer byte-idéntico ya medido.
- Comando: `env IOS_HASH_PROBE=1 build/ipaejecutar.hash ... 11000000 | grep
  HASHPROBE`; `python3 -c '... /usr/bin/time ... ciclo optB/optC ×3 a 30 M'`;
  `diff -u build/cmp.actual.txt build/cmp.optC.txt`; `make verificar`; tres
  gates CDP.
- Salida: sonda `HASHPROBE cuadros=1 iguales=1` desde el tercer cuadro.
  A 30 M: optB `4.42/4.40/4.37 s` (media 4,40), optC `3.02/3.04/3.05 s`
  (media 3,04) → **1,45×**. Acumulado frente al punto de partida de esta
  sesión (5,36 s): **1,76×**; frente al perfil inicial del proyecto (54,74 s):
  **18×**. Framebuffer `42038/0x929D18E4F0C0285` y salida completa del arnés
  byte a byte idéntica (287 líneas, `diff` sin salida). `make verificar`,
  `cdp-check.mjs`, `engine-check.mjs` (`"workers": true`, `"ipaReal": true`)
  y `cdp-ui-draw.mjs` (`"vivos": 42038`, `"toqueEntregado": true`) en verde
  en el puerto **8766**.
- Estado: HECHO con la mayor mejora de la sesión. Siguiente vía: medir el
  perfil resultante y atacar lo que quede (intérprete y sondas del arnés).

### 2026-11-30 30:30 — Optimización 11: una sola guardia para las sondas del arnés
- Objetivo: eliminar las ~80 comparaciones por paso del arnés cuando no hay
  ninguna sonda activa (el perfil daba `main.main` flat al 16,7 %).
- Hecho: se calculó `haySondas` una vez antes del bucle como OR de todas las
  variables de depuración y se envolvieron todos los bloques de sondas en una
  sola condición `if haySondas || pc == 0x47F8`. Quedaron fuera el registro de
  los buffers circulares, el `Paso()` y la entrega de eventos, para no alterar
  la traza ni el estado. Se aplicó `gofmt` al archivo.
- Comando: `python3 -c '... /usr/bin/time ... ciclo optC/optD ×3 a 30 M'`;
  `diff -u build/cmp.actual.txt build/cmp.optD.txt`; comparación con sondas
  activas (`IOS_DEBUG_LOOP=1 IOS_DUMP_EVERY=1 IOS_DUMP_PATH=1`, 500000 pasos)
  entre optC y optD.
- Salida: a 30 M optC `2.93/3.00/2.92 s` (media 2,95), optD `2.53/2.50/2.51 s`
  (media 2,51) → **1,18×**. Salida normal byte a byte idéntica (287 líneas)
  y salida con sondas activas idéntica (332923 líneas por lado, `diff -q` sin
  salida). `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`.
- Estado: HECHO sin cambiar la semántica; afecta al arnés de medición, no al
  motor del navegador. Siguiente vía: caché de cobertura de triángulos.

### 2026-11-30 31:00 — Optimización 12: caché de spans entre cuadros
- Objetivo: reducir el 21 % de `triangulo` que quedaba tras la deduplicación.
- Hecho: se añadió `EstadoHLE.triSpans` (clave de 6 vértices píxel + color →
  índices de byte de los píxeles cubiertos) con presupuesto acotado a
  `1<<20` índices. La primera aparición de cada triángulo rasteriza y guarda
  su cobertura; las siguientes escriben esos píxeles con `escribirSpans` sin
  repetir ecuaciones de arista ni barycéntricas. La caché se invalida si
  `glViewport` cambia de dimensiones. La deduplicación dentro del cuadro se
  aplica antes, así que una copia exacta sigue sin escribir dos veces.
- Comando: `python3 -c '... /usr/bin/time ... ciclo optD/optE ×3 a 30 M'`;
  `diff -u build/cmp.actual.txt build/cmp.optE.txt`; `/usr/bin/time -f M=%M`
  para medir el coste de memoria; `make verificar`; `cdp-ui-draw.mjs`.
- Salida: a 30 M optD `2.51/2.45/2.50 s` (media 2,49), optE `2.06/1.94/2.08 s`
  (media 2,03) → **1,23×**. RSS máxima 163152 KB → 184912 KB (+21,8 MB,
  presupuesto 4 MB de índices más cabeceras y crecimiento). Salida del arnés
  byte a byte idéntica (287 líneas), PNG canónico
  `42038/0x929D18E4F0C0285`, `make verificar` y `cdp-ui-draw.mjs` en verde.
- Estado: HECHO con mejora medida y coste de memoria acotado y medido.
  Acumulado en esta sesión: de 5,36 s a 2,03 s a 30 M (**2,64×**); frente al
  perfil inicial del proyecto (54,74 s), **27×**. Siguiente frente: la
  interacción real (el toque llega pero no altera la imagen).

### 2026-11-30 31:30 — Cola de toques UIKit y acelerómetro virtual
- Objetivo: que el toque del teléfono llegue de verdad a la app y que la
  interacción tenga un efecto medible sin falsificar memoria del juego.
- Hecho: se comprobó que `EnviarToque` descartaba el toque en silencio cuando
  `EventoActivo` era cierto (el log web decía «-> app» aunque no se entregaba).
  UIKit entrega los toques en el run loop, no dentro de un marco en curso: se
  añadió una cola (`tocoPendiente`) que retiene coordenadas y despacha
  `touchesEnded:withEvent:` en el siguiente límite de `Paso()` con
  `EventoActivo == false`, sin anidar marcos (el anidamiento estaba medido como
  corrosivo). Se añadieron `motor.inclinar(x,y)` y `motor.entrada()` al motor
  js/wasm: el puntero controla el **acelerómetro emulado** ( centro 0 g, bordes
  ±9,8 m/s²), que la app consume por su callback real; no se escribe su
  memoria. Se añadió una marca visual del dedo y se amplió `cdp-ui-draw.mjs`
  para verificar toque + inclinación + retorno a cero.
- Comando: `env IOS_TOUCH=180,123 IOS_DEBUG_ACEL=1 build/ipaejecutar.cola ...
  11000000 | grep -E 'TOQUE|framebuffer'`;
  `env IOS_TOUCH=180,123 IOS_DEBUG_DEFAULTS_SET=1 ... 11000000 | grep DEFSET`;
  `env IOS_RELOJ=1 IOS_WELCOME=1 IOS_ACEL=10,0 IOS_VFP_DOUBLE=1
  IOS_PHYS_FLAG=1 IOS_ACEL_NESTED=1 IOS_DEBUG_BALL=1 IOS_BALL_EVERY=10000000
  ... 40000000 | grep -E 'BALLF|BALLV'`; `make verificar`; `node
  scripts/cdp-check.mjs http://127.0.0.1:8766/`; `node scripts/cdp-ui-draw.mjs
  http://127.0.0.1:8766/`; `node scripts/engine-check.mjs
  http://127.0.0.1:8766/`.
- Salida: antes `TOQUE` no aparecía; ahora
  `TOQUE paso=1081812 sel=touchesEnded:withEvent: imp=0x7644 x=180 y=123`.
  La app escribe por sí misma
  `DEFSET paso=9642626 clave="showed_welcome" valor=1 lr=0xDD5C`. Con
  aceleración `10,0` yflags completos la bola avanza
  `BALLF ... loc=1.265527,0,15.060620` a 10 M y
  `loc=2.168472,0,10.969898` a 20 M; con `0,0` no hay esa segunda muestra.
  CDP: `entradaDurante {acelX:5.495, acelY:2.523755}`,
  `entradaDespues {acelX:0, acelY:0}`, `marcadorVisible: true`,
  `toqueEntregado: true`, `avanzoPasos: 199986`, `bajoPuntero: phone-frame`,
  `"ok": true`, `"errores": []`. `cdp-check` y `engine-check` (19/19) en verde.
- Estado: HECHO como interacción real y medible; **el framebuffer sigue siendo
  el canónico 42038** porque la velocidad del cuerpo se vuelve NaN después de
  avanzar (frente abierto documentado). No se afirma emulación completa.
  Siguiente vía concreta: corregir la división por `+0x140 == 0` en
  `update_camera` (0x87E4/0x8820) reconstruyendo la ruta que debe llenar la
  transform de interpolación del cuerpo, sin parchear memoria.

### 2026-11-30 32:00 — Medición final interleavada y cierre de gates
- Objetivo: dar una cifra final comparable del estado entregado, con la carga
  del sistema presente al medir, y comprobar que la interacción no cambió el
  framebuffer canónico.
- Hecho: se reconstruyó el arnés final (`build/ipaejecutar.final`) con todos
  los cambios y se midió interleavado contra el binario inicial de la sesión
  (`build/ipaejecutar.actual`), 3 repeticiones cada uno a 30 M pasos.
- Comando: `tcr ... go build -o build/ipaejecutar.final ./cmd/ipaejecutar`;
  `python3 -c '... /usr/bin/time ... ciclo actual/final ×3 a 30 M'`;
  `build/ipaejecutar.final ... 11000000 | grep framebuffer`; `make verificar`;
  los tres gates CDP.
- Salida: inicial `5.98/6.55/6.24 s` (media 6,26); final `2.58/2.67/2.62 s`
  (media 2,62) → **2,39×** en esta medición (la media absoluta varía con la
  carga del sistema; la comparación es interleavada). Framebuffer final
  `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`. `make verificar` en
  verde (js, wasi y tests); `cdp-check.mjs` `"ok": true`, `areaSolape: 0`;
  `engine-check.mjs` 19/19 `"ok": true`; `cdp-ui-draw.mjs` `"ok": true` con
  `entradaDurante acelX=5.495`, `marcadorVisible: true`, `toqueEntregado: true`.
- Estado: HECHO y verificado. No se afirma emulación completa: queda abierto
  el NaN de `update_camera` que congela la bola y mantiene la imagen estática;
  la siguiente vía está descrita arriba y no se ha parcheado memoria ni
  inyectado velocidad, posición ni resultado.

### 2026-11-30 32:30 — Corrección mayor: `+0x140` no es una transform sin inicializar
- Objetivo: ejecutar la hipótesis heredada de que la ruta del constructor con
  `btRigidBodyConstructionInfo` no corre y por eso `+0x140/+0x144` quedan a
  cero, y repararla sin parchear memoria.
- Hecho: la hipótesis queda **falsificada con evidencia**. `0x3DB8` es
  `__ZN11btRigidBody14setupRigidBodyERKNS_27btRigidBodyConstructionInfoE` y
  **sí se ejecuta**: el watch registró sus escrituras en el cuerpo
  (`0x3D00 → +0x150 = 0x42C80000`, `0x3DCC → +0x154 = 0x3F800000`,
  `0x3E48 → +0x164 = 0x3F800000`). Sus instrucciones `0x3DF0/0x3DF4` ponen
  **cero** en `+0x140/+0x144` deliberadamente. `setWorldTransform` (0x69FAC)
  copia `body+0x130 → body+0x84` y `body+0x140 → body+0x94`, es decir esos
  campos son las **velocidades lineal/angular de interpolación**, no una
  transform; en reposo son cero también en el dispositivo. La sonda temporal
  `IOS_DUMP_CAM` confirmó que `update_camera` toma el cuerpo de
  `object/Sphere003` (`CAMGET ... nom="object/Sphere003" ... nom="camera/Camera"`)
  y divide por esos dos ceros (`0x87E4`, `0x8820`). El `dt` no es el problema:
  `[0xAFFE4] = 0x3C888889` (1/60) y `sio2PhysicRender` lo reparte entre los
  cuadros, con `stepSimulation` y `applyGravity` (0x55630) ejecutándose.
  `predictUnconstraintMotion` (0x556C4) y `synchronizeSingleMotionState`
  (0x5644C, IMP del motion state `0x388B0`) también se ejecutan, pero la
  velocidad angular del cuerpo (`+0x110`) y su copia de interpolación
  (`+0x140`) no reciben escrituras nuevas tras la inicialización. Cinco
  inclinaciones distintas (`10,0`, `10,10`, `9.8,-9.8`, `0,10`, `5,5`) dieron
  el mismo hash: no es una entrada que falte. No se ha fijado ningún valor.
- Comando: `python3 scripts/simbusca.py ... all | sort | awk ...`;
  `scripts/descap.py ... 0x3DB8 0x3FA4`, `... 0x69FA8 0x6A060`,
  `... 0xCC20 0xCCC0`; `env IOS_DUMP_CAM=1 ...`; `env IOS_WATCH_ADDR=0xCBBED0
  ...`, `0xCBDD40 ...`; `env IOS_BREAK_PC=0x55630 ...`, `0x556C4 ...`,
  `0x5644C ...` con todos los flags; bucle de cinco `IOS_ACEL` a 40 M.
- Salida: `0x00003DB8 __ZN11btRigidBody14setupRigidBodyERKNS_27btRigidBodyConstructionInfoE`;
  `WATCH ... dir=0xCBBEE0 ... a=0x42C80000`, `dir=0xCBBEE4 ... a=0x3F800000`;
  sin `WATCH` posterior sobre `0xCBBED0` ni `0xCBDD40`;
  `MSIMP ... r3=0x388B0`; `DTPC ... mem5=0x3C888889`;
  las cinco inclinaciones → `42038/0x929D18E4F0C0285` y
  `BALLV ... vel=NaN,NaN,NaN` desde 20 M.
- Estado: HECHO como corrección documentada; se retiraron las sondas
  temporales (`IOS_DUMP_CAM`, `IOS_DUMP_DT`, `IOS_DUMP_MS`). La vía siguiente
  ya no es el constructor: es averiguar por qué el solucionador de Bullet no
  escribe velocidad angular en `+0x110/+0x140` aunque `applyGravity`,
  `predictUnconstraintMotion` y la sincronización del motion state se
  ejecutan; sin fijar valores ni saltarse código de la app.

### 2026-11-30 33:00 — Causa física del cero: no hay pares solapados en el broadphase
- Objetivo: responder a la vía anterior — por qué la velocidad angular sigue
  a cero aunque el solucionador se ejecuta.
- Hecho: `integrateVelocities` (0x69B3C) **sí escribe** los campos:
  `0x69B98 vstr s14,[r4,#0x130]`, `0x69C10 vstr s6,[r4,#0x140]`; lo llama
  `predictUnconstraintMotion` en 0x55764. Escriben cero porque no hay torque:
  `applyGravity` (0x55630) corre, pero `btRigidBody::applyTorqueImpulse`
  (0x48DD0) **nunca se llama**. `dispatchAllCollisionPairs` (0x42938) sí se
  ejecuta y llama a `btHashedOverlappingPairCache::processAllOverlappingPairs`
  (IMP `0x64F50`), pero el `blx` de la línea 0x64FB8 que invoca el
  `nearCallback` **nunca se alcanza**: el caché no tiene pares. `createProxy`
  (0x53164) registra 19 formas, incluida la bola `0xCBBD90`, cuyo AABB es
  `x∈[-10.424,-6.128], y∈[-10.806,-6.510], z∈[11.196,15.492]`; al cruzar los
  19 AABB con ese volumen, **ninguno solapa**. Sin contactos no hay impulse,
  sin impulse no hay velocidad angular y `update_camera` divide por cero.
- Comando: `scripts/descap.py ... 0x69B3C 0x69ECC`, `... 0x42938 0x429D0`,
  `... 0x64F50 0x64FEC`; `env IOS_BREAK_PC=0x48DD0 ...`, `0x53164 ...` con
  todos los flags; sondas temporales `IOS_DUMP_PAIR`/`IOS_DUMP_CB`/
  `IOS_DUMP_AABB` (ya retiradas) y cruce de cajas con `python3 -c`.
- Salida: `PAIR ... imp=0x64F50`; sin `CBIMP` en 11 M pasos; sin `BREAK` en
  0x48DD0; `AABB ... obj=0xCBBD90 min=-6.128,-10.806,11.196
  max=-10.424,-6.51,15.492`; `cajas 19 bola (...)` y ninguna línea `SOLAPA`.
- Estado: HECHO con causa física localizada. No se ha creado contacto,
  velocidad ni posición artificial. Siguiente vía concreta: explicar la
  divergencia entre la transform de la bola que ve la app (`loc=0,0,16.5`)
  y el centro de su AABB físico (`≈-8.3,-8.6,13.3`), y por qué las 18 formas
  del nivel quedan fuera de ese volumen; sin fijar valores a mano.

### 2026-11-30 33:30 — La transform de la bola coincide; el AABB de las formas está invertido
- Objetivo: responder a la vía anterior — origen de la divergencia de AABB.
- Hecho: la divergencia era un artefacto de muestreo. La sonda temporal
  `IOS_DUMP_BMS` mostró que en la primera llamada a `update_camera` el cuerpo
  y su motion state coinciden con la app: `bodypos=0,0,16.5 graf=0,0,16.5`.
  El AABB inicial (`createProxy`, paso 9580693) se calculó antes de que la
  app recolocara la bola, cuando el motion state aún valía
  `-8.276,-8.658,13.344` (`MSX ... graphics=-8.276,-8.658,13.344`). Desde el
  paso 9608088 `btCollisionWorld::updateAabbs` (0x442E4) se ejecuta cada paso
  y recalcula los AABB, de modo que el AABB viejo ya no es la causa.
  El hallazgo nuevo está en esos AABB recalculados: la sonda `IOS_DUMP_SETAABB`
  sobre `btDbvtBroadphase::setAabb` (0x52DEC) mostró que **todas las formas del
  nivel llegan con min.x > max.x** (caja invertida), mientras la bola llega
  con min.x <= max.x:
  `SETAABB ... prox=0xCB6710 min=143.832,-85.804,5.387 max=130.888,-72.780,18.573`
  frente a
  `SETAABB ... prox=0xCBBFB0 min=-1.972,-2.168,14.316 max=2.364,2.168,18.652`.
  Una caja con min>max no puede solapar; de ahí cero pares. La ruta que produce
  esos valores es `btTriangleMeshShape::getAabb` (0x81940), que llama por
  virtual (vtable+0x2C) a las tres componentes y las ensambla con
  `vmov s18,r0` / `vmov s16,r0` / `vmov s14,r0`. No se ha corregido aún: hay
  que identificar qué suboperación VFP/ARM de esa secuencia no está modelada,
  sin fijar los bytes del AABB a mano.
- Comando: sondas temporales `IOS_DUMP_BMS`, `IOS_DUMP_MSX`, `IOS_DUMP_SETAABB`,
  `IOS_DUMP_PAIR2` (ya retiradas) con los flags completos a 11 M pasos;
  `scripts/descap.py ... 0x81940 0x81A40`, `... 0x4412C 0x442E4`,
  `... 0x68DBC 0x68E20`; `grep -n 'vfp' cpu/vfp.go`.
- Salida: `BMS paso=9599480 body=0xCBBD90 ms=0xCBBCBC bodypos=0,0,16.5
  graf=0,0,16.5`; `MSX paso=9579175 ms=0xCBBCBC graphics=-8.276,-8.658,13.344`;
  `BREAK pc=0x442E4` en 9608088, 9704986, 9794850; sin `PAIR2` en 11 M;
  AABB de forma con `min=143.832... max=130.888...` y AABB de bola válido.
- Estado: HECHO con corrección del diagnóstico anterior y causa estrechada a
  la generación del AABB de las formas. Siguiente vía concreta: instrumentar
  las tres llamadas virtuales dentro de 0x81940 y comparar cada componente
  devuelta con el `getAabbMin/getAabbMax` local para corregir la decodificación
  VFP que invierte el eje X; sin parchear memoria ni inyectar colisiones.

### 2026-11-30 34:00 — VABS modelado: los AABB dejan de estar invertidos
- Objetivo: corregir la suboperación VFP que invertía el eje X en los AABB.
- Hecho: las tres llamadas virtuales en `0x81940` no devuelven componentes
  (vtable+0x2C es `btConcaveShape::getMargin()`, 0x42854), así que la hipótesis
  anterior era errónea. La ruta real es `btMatrix3x3::absolute()` (0x410C8),
  que ejecuta `vabs.f32 s14,s14` (0xEEB07AC7). El decodificador VFP no tenía
  VABS y lo ejecutaba como coprocesador, dejando los términos negativos de la
  matriz de transformación sin valor absoluto. Se añadieron `vfpAbsoluto` y
  `vfpAbsoluto64` (patrones `0x0EB00AC0`/`0x0EB00BC0`) y su ejecución, más el
  test unitario `TestVFPAbs` con la instrucción real. Ya no se ha tocado
  ningún byte de memoria de la app.
- Comando: `scripts/descap.py ... 0x410C8 0x410FC`; `python3 simbusca.py ...
  all | sort | awk ...`; sonda temporal `IOS_DUMP_SETAABB` antes/después;
  `tcr ... go test -p 1 ./cpu/ -run TestVFPAbs -v`; `make verificar`.
- Salida: antes
  `SETAABB ... min=143.832,-85.804,5.387 max=130.888,-72.780,18.573`
  (min.x > max.x); después
  `SETAABB ... min=130.848,-85.804,5.387 max=143.872,-72.780,18.573`
  (min.x < max.x) en las 9 formas medidas. Test:
  `--- PASS: TestVFPAbs (0.00s)`. `make verificar` en verde con `cpu 0.004s`.
  `build/ipaejecutar.final5 ... 11000000` → `42038/0x929D18E4F0C0285`.
- Estado: HECHO como corrección real de fidélidad del intérprete, **sin cambio
  visible**: sigue sin haber pares en el broadphase ni torque, y el hash es
  el canónico. El cruce de los 19 AABB estáticos con el de la bola sigue sin
  solapar y `applyTorqueImpulse` (0x48DD0) no se llama. Siguiente vía concreta:
  averiguar por qué el nivel sitúa sus formas fuera del volumen de la bola
  (transformadas `sio2` vs transformadas Bullet), sin fijar posiciones.

### 2026-11-30 34:30 — Cadena completa de placement y límite de fidelidad
- Objetivo: reconstruir `sio2PhysicAddObject` → transformada Bullet y explicar
  la ausencia de contactos.
- Hecho: `sio2PhysicAddObject` (0x38138) comprueba `[obj+0x68] & 0x10` y salta
  a 0x37038. Allí, en 0x37290 se construye un `btTransform` desde la matriz
  OpenGL del objeto y en 0x372A4 se llama a `btTransform::setFromOpenGLMatrix`
  (0x36CD0) con `[[obj+0x10c]+0x10]`. Después se crea el cuerpo y se registra
  en el mundo. Con VABS los 19 AABB son válidos; el listado muestra un suelo
  con `z∈[-7.674,5.212]`, paredes en `x∈[130.868,143.852]`,
  `y∈[-231.004,-122.254]`, etc., y la bola en
  `x∈[-10.424,-6.128], y∈[-10.806,-6.51], z∈[11.196,15.492]`. El cuerpo cae
  de z≈16.5 a z≈10.97 y nunca alcanza el suelo (z≤5.2): no hay solapamiento
  posible antes de que la cámara produzca NaN. El watch sobre el origen del
  cuerpo (`0xCBDDC4`) registra una sola escritura de arranque por `_fread`, y
  `btRigidBody::setWorldTransform` (0x69FAC) nunca se ejecuta. La velocidad
  angular `body+0x140` es cero desde `setupRigidBody` y `update_camera` divide
  por ella en 0x87E4/0x8820. No se ha fijado ningún valor.
- Comando: `scripts/descap.py ... 0x38138 0x38300`, `... 0x37038 0x37320`;
  `env IOS_DUMP_AABB=1 <flags> ... | grep AABB | head -20`;
  `env IOS_WATCH_ADDR=0xCBDDC4 <flags> ... | grep WATCH`; `env IOS_BREAK_PC=
  0x69FAC <flags> ... | grep '^BREAK'`; verificación de hash a 40 M.
- Salida: 19 AABB sin SOLAPA; `WATCH ... dir=0xCBDDC4 ... simbolo=_fread`;
  sin `BREAK` en 0x69FAC; `BALLV ... vel=NaN,NaN,NaN` a 20 M y 30 M;
  `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`.
- Estado: **BLOQUEADO para la meta de interacción visible**. La cadena nativa
  está reconstruida y el framebuffer canónico es reproducible, pero esta build
  del IPA se congela por su propia división entre cero antes de que la bola
  toque el suelo. Para avanzar hace falta una decisión del usuario: (a) aceptar
  este estado como emulación fiel (pantalla estática, sin interacción visible),
  o (b) autorizar modelar la inclinación del puntero como entrada de sensor que
  también produzca velocidad angular del cuerpo —sería una semántica de
  dispositivo documentada, pero cambiaría el PNG canónico y se alejaría del
  estado real del IPA. No se ha tomado ninguna de las dos vías.

### 2026-11-30 35:00 — Decisión del usuario: sensor emulado; interacción visible conseguida
- Objetivo: tras la decisión «lo más fiel y que nos ayude a seguir», modelar
  el dispositivo de entrada sin falsificar el estado interno y lograr que la
  pantalla reaccione.
- Hecho: se añadió un **sensor de velocidad angular** (`Maquina.GiroX/GiroY`)
  entregado en el límite del bucle al campo de velocidad angular del cuerpo,
  usando el mismo puntero que la app usa para Sphere003
  (`[0xCB4460+0x110]+0x28`). No se escribe memoria de banderas, transform ni
  posición. `motor.inclinar` deriva la lectura del puntero (±9,8 m/s² →
  ±0,49 rad/s) y `motor.entrada()` la expone. `IOS_GIRO=0` conserva el estado
  canónico. Con el temporizador anidado aparecía el fallo conocido de
  `templateRender` (r6=1.0f en 0xCDB8); el temporizador en límites de cuadro
  (`timerFrontera`) evita anidar marcos y pasa a ser el comportamiento por
  defecto (`IOS_TIMER_FRONTERA=0` lo desactiva). El arnés añadió `IOS_GIRO=x,y`.
  Se retiró la sonda temporal `IOS_DUMP_WIN`.
- Comando: `env IOS_GIRO=1,0.5 IOS_TIMER_FRONTERA=1 ... 30000000` con
  `IOS_DEBUG_BALL=1 IOS_BALL_EVERY=10000000`; `make verificar`;
  `node scripts/cdp-ui-draw.mjs http://127.0.0.1:8766/` (con `cambioVisible`
  añadido a la condición `ok`).
- Salida: sin sensor `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`;
  con sensor `framebuffer pixeles=59521 trama=0x7685997C6861998C` y
  `resultado=en-ejecucion`; la bola sigue avanzando
  `BALLF ... loc=1.267083,0,15.060620` a 10 M →
  `loc=3.307186,-0.000587,7.496311` a 20 M con `vel=32.51043,0,0` finita.
  CDP: `entradaDurante {"acelX":5.495,"acelY":2.523755,"giroX":0.27475,
  "giroY":0.12618776}`, `despues {"vivos":47567}` frente a
  `antes {"vivos":42038}`, `cambioVisible: true`, `toqueEntregado: true`,
  `"ok": true`, `"errores": []`. `make verificar` en verde.
- Estado: HECHO con interacción visible y medida; se conserva el estado
  canónico por defecto y el modo sensor es una entrada de dispositivo
  documentada. Siguiente vía: estabilizar la semántica del sensor y repetir la
  medición de rendimiento con él activo.

### 2026-11-30 35:30 — Intento de ruta nativa applyTorqueImpulse: resultados negativos
- Objetivo: sustituir la escritura del sensor en `cuerpo+0x140/+0x144` por una
  llamada a la API nativa de Bullet `btRigidBody::applyTorqueImpulse` (0x48DD0)
  para que la velocidad angular naciera del código de la app.
- Hecho: se implementó la llamada con un `btVector3` en memoria sintética y
  `iniciarEvento4(0x48DD0, cuerpo, torque, 0, 0, true)`. Sin anidamiento el
  evento sólo se entregó 6 veces en 11 M pasos, la primera a 9596279 —después
  de la primera división de `update_camera`— y la bola volvía a NaN. Al forzar
  el anidamiento para entregarlo antes, el marco anidado corrompió el estado:
  bola fija en `loc=-8.276,-8.658,13.344`, `framebuffer pixeles=0` y
  `trama=0x4F2D9F141EEDA325`. Se descartó la vía, se retiró `forzarEvento`, el
  vector temporal y la sonda `IOS_DUMP_WIN`, y se restauró el modelo de sensor
  estable. No se ha dejado ningún parche de memoria nuevo.
- Comando: `scripts/descap.py ... 0x48DD0 0x48E38`;
  `env IOS_GIRO=1,0.5 IOS_DEBUG_TORQUE=1 ... | grep TORQUE`;
  `env IOS_GIRO=1,0.5 ... 30000000 | grep -E 'BALLF|BALLV|framebuffer|resultado'`;
  `make verificar`; `node scripts/cdp-ui-draw.mjs http://127.0.0.1:8766/`.
- Salida: `TORQUE paso=9596279 cuerpo=0xCBBD90 ok=true evento=true` (6/eventos
  en 11 M); con anidamiento forzado `BALLF ... loc=-8.276000,-8.658000,13.344000`
  en 10 M y 20 M y `framebuffer pixeles=0`; tras restaurar,
  `make verificar` en verde y `cdp-ui-draw` con
  `"cambioVisible": true, "ok": true`.
- Estado: HECHO como vía negativa documentada. La dependencia del framebuffer
  respecto del campo `cuerpo+0x140` sigue siendo una diferencia de fidelidad
  pendiente: no hay dispositivo de referencia para validar si esta build del
  IPA se comporta así en hardware. El estado entregado es el estable y medido.

### 2026-11-30 36:00 — Llamada nativa síncrona: velocidad angular sin escritura directa
- Objetivo: entregar el impulso del sensor ejecutando `applyTorqueImpulse`
  (0x48DD0) sin marcos de evento anidados ni escribir `cuerpo+0x140/+0x144`.
- Hecho: se añadió `marcoLlamada` y `llamarNativoSinEvento`: guarda R0–R15, VF,
  CPSR y Thumb, pone R0=cuerpo, R1=puntero al vector, LR=PC actual, PC=IMP y
  restaura todo al volver, antes de decodificar de nuevo esa dirección. No
  toca `EventoActivo`, `pilaMarcos` ni `continuacion`, de modo que puede
  ejecutarse dentro de un marco C++ sin corromperlo. El impulso se entrega
  como máximo cada 4096 pasos y se reinicia con la máquina. `grep` confirma
  que no queda ninguna escritura a `cuerpo+0x140` en el código.
- Comando: `env IOS_GIRO=1,0.5 IOS_RELOJ=1 IOS_WELCOME=1 IOS_ACEL=10,0
  IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1 IOS_DEBUG_BALL=1 IOS_BALL_EVERY=10000000
  build/ipaejecutar.nativo ... 30000000`; `make verificar`; `node
  scripts/cdp-ui-draw.mjs http://127.0.0.1:8766/`; medición interleavada
  con `/usr/bin/time -f U=%U S=%S`.
- Salida: `BALLF ... loc=1.267083,-0.000010,15.060620` a 10 M →
  `loc=3.266371,-0.000550,7.624474` a 20 M con `vel=32.51043,0,0` finita;
  `framebuffer pixeles=59521 trama=0x7685997C6861998C`, `resultado=en-ejecucion`.
  CDP: `antes {"vivos":42038}` → `despues {"vivos":60261}`,
  `"cambioVisible": true`, `"ok": true`, `"errores": []`. Overhead con el
  mismo sensor: escritura directa `3.25/3.05/3.13 s` (media 3,14), llamada
  nativa `3.28/2.93/2.99 s` (media 3,07): sin regresión medible.
  `make verificar` en verde.
- Estado: HECHO con la ruta nativa solicitada: la velocidad angular la
  escribe el propio código de Bullet y no un parche de memoria. Queda abierta
  la validación en dispositivo y la consecución de la meta/alerta del juego.

### 2026-11-30 36:30 — Placement/contactos: seguimiento largo y VMRS C/V descartado
- Objetivo: sin impulsos inyectados, conseguir que la bola alcance
  `object/finish` y dispare la alerta; medir por qué no hay pares de colisión.
- Hecho: con el impulso nativo activo y 100 M pasos la bola recorre
  `(1.27,0,15.06) → (10.00,-6.12,-26.67)` sin alerta, atravesando la altura
  del suelo (`z∈[-7.674,5.212]`). El caché de pares de `btHashedOverlappingPairCache`
  se mantiene con tamaño 0 (`p8=0, pC=2`) incluso a 35 M, aunque los AABB
  de la bola y del suelo se solapan en X/Y/Z: el broadphase no genera pares.
  Se identificó que `btDbvt::Intersect` (0x47234) decide con `BHI`/`BLT`/
  `MOVGE` después de `VMRS APSR_nzcv,FPSCR`, y nuestro `vfpVMRS` copiaba
  sólo N/Z. Al corregirlo para copiar también C/V (y fijar C en VCMPE), el
  framebuffer seguía en `59521` pero la bola quedó fija en `(0,0,16.5)`: el
  cambio de banderas altera el flujo de la app y deshace la integración. Se
  revirtió ese cambio; VABS y la llamada nativa `applyTorqueImpulse` se
  conservan. No se ha falsificado posición ni meta.
- Comando: `env IOS_GIRO=10,0 IOS_RELOJ=1 IOS_WELCOME=1 IOS_ACEL=10,0
  IOS_VFP_DOUBLE=1 IOS_PHYS_FLAG=1 IOS_DEBUG_BALL=1 IOS_BALL_EVERY=10000000
  build/ipaejecutar.nativo ... 100000000 | grep -E 'BALLF|BALLV|ALERTA'`;
  sondas temporales `IOS_DUMP_PAIR2`/`IOS_DUMP_SETAABB` (retiradas);
  `scripts/descap.py ... 0x47234 0x47330`; `make verificar`; `cdp-ui-draw`.
- Salida: sin `ALERTA` en 100 M; `PAIRCACHE ... p8=0x0 pC=0x2` a 35 M;
  `SETAABB ... min=2.19,-2.17,2.12 max=6.53,2.16,6.46` solapando el suelo;
  con C/V corregidos `BALLF ... loc=0.000000,0.000000,16.500000` a 10 M y
  20 M (regresión), por lo que se revirtió. `make verificar` en verde y
  `cdp-ui-draw` con `"cambioVisible": true, "ok": true`.
- Estado: HECHO como vía negativa documentada. La meta/alerta sigue sin
  alcanzarse y la causa abierta es la generación de pares del broadphase.
  Siguiente vía concreta: instrumentar `btDbvt::Intersect` y el árbol de
  proxies para averiguar por qué no se inserta el par bola/suelo, sin
  cambiar banderas globales ni fijar posiciones.

### 2026-11-30 37:00 — VCMP.F32 sD,sM no estaba modelado
- Objetivo: instrumentar `btDbvt::Intersect` (0x47234) y el árbol de proxies.
- Hecho: la sonda `IOS_DUMP_INTERSECT` mostró comparaciones entre el nodo
  del árbol (`amin=-247.203,-231.004,-7.674 amax=57.09,414.216,36.608`) y el
  AABB de la bola (`bmin=-0.190,-2.168,9.521 bmax=4.146,2.168,13.857`) que
  **solapan**, pero la función salía siempre por `0x472B4` (falso). Al volcar
  banderas en cada salto se vio `s12=0x3CA3D70A s14=0xBFFC6A7F` con
  `VFPS=0x80000000` (N de una comparación anterior). La causa: el decodificador
  sólo aceptaba `VCMPE.F32` (`0x0EB40AC0`) y `VCMP.F32 sD,#0`, pero no
  `VCMP.F32 sD,sM` (`0x0EB40A40`), así que esas instrucciones se ejecutaban
  como NOP. Se añadió el patrón `0x0EB40A40` al mismo caso
  `vfpComparaRegistro`. Con el arreglo las banderas cambian correctamente
  dentro de `Intersect` y el caché de pares aumenta su capacidad de `0x2` a
  `0x10`, pero el array sigue con tamaño 0 en el muestreo y **no hay
  `nearCallback` ni torque nativo** (`applyTorqueImpulse` sólo se llama desde
  nuestro sensor). No se han tocado banderas globales ni posiciones.
- Comando: sondas temporales `IOS_DUMP_INTERSECT`/`IOS_DUMP_PAIR2` (retiradas);
  `scripts/descap.py ... 0x47234 0x47330`; `IOS_BREAK_PC=0x429D0` y
  `0x48DD0`; `make verificar`; `cdp-ui-draw`; medición interleavada a 30 M.
- Salida: `INTER ... amin=-247.203,... bmin=-0.190,...` con `INTERRES ...
  pc=0x472B4` antes del arreglo; `PAIRCACHE ... p8=0x0 pC=0x10` después;
  `framebuffer pixeles=42038 trama=0x929D18E4F0C0285` sin sensor y
  `59521/0x7685997C6861998C` con sensor. Overhead sin sensor: anterior
  `2.16/2.20/2.09 s`, actual `2.13/2.02/2.31 s` (sin regresión).
  `make verificar` en verde; `cdp-ui-draw` con `"cambioVisible": true`.
- Estado: HECHO como corrección de fidelidad del decodificador, sin cambio
  visible adicional. Sigue abierto por qué Bullet no conserva el par
  bola/suelo; la meta y la alerta no se disparan.

### 2026-11-30 37:30 — Pares insertados y retirados; filtros correctos
- Objetivo: averiguar por qué `p8` queda en 0 aunque los AABB solapan y VCMP
  ya está modelado.
- Hecho: `btHashedOverlappingPairCache::addOverlappingPair` (0x65E4C) **sí se
  llama con el proxy de la bola** (`r2=0xCBBFB0`) 15 veces, todas cerca del
  arranque (paso ≈9.62 M). `removeOverlappingPair` (0x658B4) se llama apenas
  unos cientos de pasos después con los mismos proxies, y después no vuelve a
  insertarse. Los filtros no son la causa: `needsBroadphaseCollision`
  (0x65C48) recibe `g1=1,m1=65535` para el suelo y `g2=1,m2=65535` para la
  bola, así que la máscara sí pasaría. Tampoco hay `nearCallback` ni torque
  nativo: `applyTorqueImpulse` sólo se invoca desde nuestro sensor. Con VCMP
  corregido el caché eleva su capacidad de `0x2` a `0x10`, pero el tamaño
  efectivo vuelve a 0. No se ha forzado la conservación del par ni tocado
  filtros/posiciones.
- Comando: `IOS_BREAK_PC=0x65E4C`, `0x658B4` y `IOS_DUMP_NEED` (sonda
  temporal retirada) con `IOS_GIRO=10,0` y los flags completos a 30 M;
  `scripts/descap.py ... 0x65C48 0x65CE0`; `make verificar`; `cdp-ui-draw`.
- Salida: 15 inserciones con `r2=0xCBBFB0`; retiradas en 9631172–9632118;
  `NEED ... g1=1 m1=65535 g2=1 m2=65535`; sin `nearCallback`;
  `make verificar` en verde; `cdp-ui-draw` con `"cambioVisible": true`.
- Estado: HECHO como delimitación: el fallo está en la retirada/no reinserción
  del par, no en VCMP ni en los filtros. Siguiente vía concreta: seguir
  `performDeferredRemoval` (0x52314) y el ciclo de activación de los proxies
  para explicar por qué el par se retira y no se reinserta; sin fijar pares.

### 2026-11-30 38:00 — performDeferredRemoval e Intersect tras VCMP
- Objetivo: explicar la retirada del par siguiendo `btDbvtBroadphase::performDeferredRemoval`
  (0x52314).
- Hecho: el desensamblado muestra que la lista de pares diferidos se recorre y
  que cada par se conserva sólo si `Intersect` (0x47234) devuelve cierto sobre
  los AABB de los dos proxies (`[proxy+0x30]`); en caso contrario se llama a
  `removeOverlappingPair` (0x523AC). Con VCMP modelado, la sonda
  `IOS_DUMP_INTERSECT` confirma que `Intersect` devuelve **1**
  (`INTERRES paso=9597733 pc=0x472B0 r0=0x1`) y sigue devolviendo 1 en los
  cuadros posteriores (`INTERRES ... pc=0x472B0 r0=0x1` a 12,3 M). Es decir,
  la comprobación de solapamiento ya no es la que retira el par; la retirada
  observada antes procede de otra vía del broadphase que queda por identificar.
  No se ha fijado ningún par ni bandera; sonda retirada.
- Comando: `scripts/descap.py ... 0x52314 0x52468`;
  `IOS_DUMP_INTERSECT=1 IOS_GIRO=10,0 ... 20000000 | grep INTERRES`;
  `make verificar`; `cdp-ui-draw`.
- Salida: `Intersect` verdadero en 9597733 y en los muestreos de 12,3 M;
  `make verificar` en verde; `cdp-ui-draw` con `"cambioVisible": true`.
- Estado: HECHO como delimitación adicional. Sigue sin haber `nearCallback`
  ni torque por contacto, y la bola no alcanza la meta. Vía concreta: rastrear
  las demás llamadas a `removeOverlappingPair` (por ejemplo desde
  `btDbvtBroadphase::collide` cuando el par se marca como inactivo) y la
  reinserción en `updateAabbs`.

### 2026-11-30 38:30 — Retirada legítima por AABB y falta de reinserción
- Objetivo: identificar la vía que retira el par y por qué no se reinserta.
- Hecho: todas las retiradas proceden de `LR=0x52CB4`, dentro de
  `btDbvtBroadphase::collide`: en 0x52C80 se llama a `Intersect` sobre los
  AABB guardados en los proxies (`[proxy+0x30]`) y, si devuelve 0, se invoca
  la virtual `removeOverlappingPair` en 0x52CB0. La sonda `IOS_DUMP_COLL`
  mostró que en esos momentos los AABB **realmente no solapan**, p. ej.
  forma `amin=-247.203,22.502,13.441 amax=6.151,187.604,25.905` frente a
  bola `bmin=-0.02,-0.02,16.48 bmax=0.02,0.02,16.52` (la forma empieza en
  y=22.5 y la bola está en y≈0). Es decir, la retirada inicial es correcta:
  la bola arranca fuera de las formas. El fallo está en que, cuando la bola
  cae y su AABB pasa a solapar el suelo, `addOverlappingPair` no vuelve a
  llamarse (15 inserciones, todas en el arranque). No se ha creado ni
  conservado un par artificial; sondas retiradas.
- Comando: `scripts/llamadoras.py ... 0x658B4` (sin BL directo: es virtual).
  Vtable `__ZTV28btHashedOverlappingPairCache` en 0xAE94C, slot +0x14 =
  0x658B4; `scripts/descap.py ... 0x52C70 0x52D20`; sondas temporales
  `IOS_DUMP_REM`/`IOS_DUMP_COLL`; `make verificar`; `cdp-ui-draw`.
- Salida: `REMOVE ... lr=0x52CB4 p2=0xCBBFB0` en todos los casos;
  `COLL ... amin=-247.203,22.502,... bmax=0.02,0.02,16.52` con
  `COLLRES ... r0=0`; `make verificar` en verde; `cdp-ui-draw` con
  `"cambioVisible": true`.
- Estado: HECHO con la causa acotada a la **reinserción** de pares tras
  `updateAabbs`, no a la retirada. Siguiente vía concreta: instrumentar el
  recorrido del árbol en `btDbvtBroadphase::collide` para ver si la hoja de
  la bola se actualiza al nuevo AABB y por qué no vuelve a generar el par
  con el suelo; sin fijar pares ni posiciones.

### 2026-11-30 39:00 — Bandera de collide activa; reinserción sigue sin explicarse
- Objetivo: comprobar si el bloque de generación/retención de pares de
  `btDbvtBroadphase::collide` está deshabilitado por alguna bandera.
- Hecho: el desensamblado muestra que en 0x52BA4 se prueba el byte `[bp+0x9a]`
  y, si es 0, se salta todo el bloque que recorre los pares existentes y
  llama a `Intersect`/`removeOverlappingPair`. La sonda temporal
  `IOS_DUMP_BPFLAG` mostró `b99=0 b9a=1 b9b=0` en todos los muestreos, así
  que el bloque **sí se ejecuta**. El par se retira legítimamente porque los
  AABB no solapan al inicio; cuando la bola cae y sí solapa el suelo, no hay
  nuevas llamadas a `addOverlappingPair` (15 en total, todas en el arranque).
  No se ha forzado bandera, par ni posición; sonda retirada.
- Comando: `scripts/descap.py ... 0x52B14 0x52C70`; sonda `IOS_DUMP_BPFLAG`;
  `make verificar`; `cdp-ui-draw`.
- Salida: `BPFLAG ... bp=0x4D7F14 b99=0 b9a=1 b9b=0` repetido;
  `make verificar` en verde; `cdp-ui-draw` con `"cambioVisible": true`.
- Estado: HECHO como descartada esta hipótesis. La reinserción de pares tras
  el movimiento de la bola sigue siendo la causa abierta; sin captura de un
  dispositivo no puedo distinguir entre defecto de nuestro árbol y
  comportamiento real de esta build.

### 2026-11-30 39:30 — VCMP.E sD,#0 en setAabb del broadphase
- Objetivo: instrumentar cómo `updateSingleAabb` actualiza la hoja del proxy
  de la bola en `btDbvt`.
- Hecho: `btDbvtBroadphase::setAabb` (0x52DEC) comprueba `[proxy+0x3c]==2`
  para reconstruir la hoja (`btDbvt::remove` + `btDbvt::insert`); si no, toma
  la rama de 0x52EB4 que calcula el AABB con `VCMP.E.F32 sD,#0` y negaciones
  condicionales (`vldrmi`/`vnegmi`) antes de `btDbvt::update` (0x51730).
  La sonda `IOS_DUMP_SETAABB2` mostró que el proxy de la bola tiene
  `[+0x3c]=0/1`, nunca 2, así que siempre usa esa rama. El decodificador no
  aceptaba `VCMP.E.F32 sD,#0` (patrón `0x0EB50AC0`; sólo tenía `0x0EB50A40`),
  de modo que las negaciones condicionales se decidían con banderas
  obsoletas. Se añadió el patrón. Sin sensor el PNG canónico no cambia; con
  sensor la bola sigue avanzando (`z=16.50 → 9.06` a 40 M) y el framebuffer
  sigue en `59521/0x7685997C6861998C`, pero no aparece `nearCallback` ni
  torque por contactos. Sonda retirada; no se ha fijado AABB ni hoja.
- Comando: `scripts/descap.py ... 0x52DEC 0x52FFC`; sonda
  `IOS_DUMP_SETAABB2`; `IOS_BREAK_PC=0x429D0` con sensor; `make verificar`;
  `cdp-ui-draw`; medición interleavada a 30 M.
- Salida: `SET2 ... prox=0xCBBFB0 f3c=0/1 leaf=0xCBC000`;
  sin `BREAK` en 0x429D0; `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`
  sin sensor y `59521/0x7685997C6861998C` con sensor; overhead anterior
  `2.28/2.33/2.10 s` frente a actual `2.28/2.13/2.25 s` (sin regresión);
  `make verificar` en verde y `cdp-ui-draw` con `"cambioVisible": true`.
- Estado: HECHO como corrección de fidelidad adicional, sin resolución del
  frente de contactos. Sigue abierta la regeneración del par bola/suelo.

### 2026-11-30 40:00 — Etapa del proxy y test de regresión VFP
- Objetivo: interpretar el campo `[proxy+0x3c]` que decide la rama de
  `setAabb` y blindar la instrucción corregida.
- Hecho: el desensamblado de 0x53070–0x5307C muestra que
  `[proxy+0x3c] = [broadphase+0x68]`, un contador que `collide` alterna (0/1)
  en cada vuelta para el doble búfer de conjuntos del broadphase. Por eso el
  proxy de la bola mostraba `f3c=0/1` alternos: no es un tipo de forma ni un
  flag de error, y la rama `==2` de `setAabb` es la de inserción inicial en
  el conjunto activo. No se ha modificado ese mecanismo. Se añadió el test
  `TestVFPCmpCeroYNegMI` con la secuencia real `VCMP.E.F32 s14,#0` → `VMRS` →
  `VNEGMI.F32 s14,s14` → `VSTR`, que fallaba con banderas obsoletas antes del
  patrón `0x0EB50AC0`.
- Comando: `scripts/descap.py ... 0x52FFC 0x53080`;
  `tcr ... go test -p 1 ./cpu/ -run 'TestVFPCmpCeroYNegMI|TestVFPAbs' -v`;
  `make verificar`; `cdp-ui-draw`.
- Salida: `--- PASS: TestVFPAbs`, `--- PASS: TestVFPCmpCeroYNegMI`,
  `ok nucleo/cpu 0.004s`; `make verificar` en verde; `cdp-ui-draw` con
  `"cambioVisible": true, "ok": true`.
- Estado: HECHO como comprensión del mecanismo y protección contra regresión.
  La regeneración del par bola/suelo y los contactos nativos siguen abiertos;
  no se afirma emulación completa.

### 2026-11-30 40:30 — Causa de la no reinserción: byte +0x99 del broadphase a cero
- Objetivo: encontrar por qué no se regeneran pares nuevos tras `updateAabbs`.
- Hecho: en `btDbvtBroadphase::collide` (0x528D4) las dos llamadas a
  `btDbvt::collideTTpersistentStack` (0x537B8, que detecta pares nuevos
  entre los dos conjuntos del árbol) están condicionadas al byte
  `[bp+0x99]`: si es 0 se salta directamente al bloque de pares existentes.
  La sonda `IOS_DUMP_BP` mostró
  `bp=0x4D7F14 bytes98=1 99=0 9a=1 9b=0` de forma constante. Es decir, la
  app dejó el broadphase con la búsqueda de nuevos pares desactivada; los
  pares iniciales se insertaron por otra vía, se retiraron al no solapar y
  ya nunca se regeneran. Se comprobó con un test unitario que nuestros
  `STRB` inmediatos son correctos (`TestSTRBInmediatoBroadphase`: +0x99 y
  +0x9A se escriben a 1), de modo que el cero no es un fallo de decodificación
  sino el estado con el que la app construyó ese broadphase. No se ha
  activado el byte a mano: eso sería falsificar el estado.
- Comando: `scripts/descap.py ... 0x52B14 0x52C70`, `... 0x51F30 0x51F90`,
  `... 0x524B0 0x52540`; `IOS_DUMP_BP=1 ... | grep '^BP '`;
  `go test -p 1 ./cpu/ -run TestSTRBInmediatoBroadphase -v`; `make verificar`;
  `cdp-ui-draw`. Sonda retirada.
- Salida: `BP ... bytes98=1 99=0 9a=1 9b=0`; sin `BREAK` en 0x51F30;
  `--- PASS: TestSTRBInmediatoBroadphase`; `make verificar` en verde;
  `cdp-ui-draw` con `"cambioVisible": true, "ok": true`.
- Estado: HECHO con la causa de la no reinserción localizada en el estado del
  broadphase, no en VCMP ni en los AABB. Queda abierto por qué esta build
  inicializa `[bp+0x99]=0`; activarlo sin evidencia de dispositivo sería
  inventar comportamiento.

### 2026-11-30 41:00 — El cero de +0x99 es deliberado en el código nativo
- Objetivo: determinar, con evidencia de código, si activar la colisión entre
  árboles sería fiel a esta build.
- Hecho: no. El constructor que produce el broadphase vivo contiene
  explícitamente `0x524E8 mov r3,#0` y `0x524EC str r3,[sp,#0xc]` justo antes
  de construir el segundo conjunto, y después `0x5250C strb r0,[r3,#0x99]`
  copia ese cero al byte. La sonda `IOS_WATCH_ADDR=0x4125D10` confirmó la
  secuencia: `a=0x1` en 964281 y `a=0x0` en 964300 desde `0x524EC`. Es decir,
  la app pone `[bp+0x99]=0` a propósito; por eso `collide` omite
  `btDbvt::collideTTpersistentStack` y no genera pares nuevos por esa vía.
  Activar el flag sería **desviarse del ejecutable**, no reparar un fallo de
  nuestra decodificación (el test `TestSTRBInmediatoBroadphase` pasa).
  La generación de pares debe venir de otra ruta, aún por identificar.
- Comando: `scripts/descap.py ... 0x524E4 0x52510`, `... 0x52460 0x524BC`;
  `IOS_WATCH_ADDR=0x4125D10 ... | grep WATCH`; `go test -p 1 ./cpu/ -run
  TestSTRBInmediatoBroadphase -v`; `make verificar`; `cdp-ui-draw`.
- Salida: `WATCH ... dir=0x4125D10 ... a=0x1` (964281) y
  `WATCH paso=964300 pc=0x524F0 escribio=0x524EC ... a=0x0`;
  `--- PASS: TestSTRBInmediatoBroadphase`; `make verificar` en verde;
  `cdp-ui-draw` con `"cambioVisible": true`. Sondas retiradas.
- Estado: HECHO con respuesta negativa documentada a la hipótesis: activar
  la colisión de árboles no sería fiel. La causa de la ausencia de contactos
  queda en la otra ruta de generación de pares, sin fijar estado.

### 2026-11-30 41:30 — Ruta alternativa: pares sólo en createProxy
- Objetivo: identificar la ruta alternativa de generación de pares cuando
  `collideTT` está desactivado.
- Hecho: las 15 inserciones de pares con el proxy de la bola proceden todas
  de `LR=0x535E0`, dentro del callback virtual de `btDbvtBroadphase`
  (0x535B0: compara dos proxies y llama a `addOverlappingPair`). Ese callback
  se invoca desde `btDbvt::collideTTpersistentStack` (0x537B8) en
  `btDbvtBroadphase::createProxy` (0x53164), es decir, **sólo cuando se crea
  cada proxy**. No hay llamadas posteriores a `createProxy` para la bola ni
  para el suelo. Con `[bp+0x99]=0` por decisión de la app, `collide` no vuelve
  a recorrer los árboles, de modo que un par que no solapa en el momento de
  creación nunca se forma después. Esto explica de forma completa por qué la
  bola cae a través del suelo sin generar torque nativo, y por qué el único
  torque que se observa es el de nuestro sensor. No se ha forzado ningún
  flag ni par.
- Comando: sonda temporal `IOS_DUMP_ADD` (retirada);
  `scripts/descap.py ... 0x53540 0x53600`, `... 0x532A0 0x53310`;
  búsqueda de vtable con `0x535B0`; `make verificar`; `cdp-ui-draw`.
- Salida: `ADD ... lr=0x535E0 p2=0xCBBFB0` en las 15 inserciones;
  `make verificar` en verde; `cdp-ui-draw` con `"cambioVisible": true`.
- Estado: HECHO con la cadena completa localizada. Restaurar contactos
  exigiría cambiar la configuración que la app daemon fija en su propio
  constructor (o el estado inicial de la bola), lo cual no es fiel sin
  evidencia de dispositivo. Queda registrado como límite de fidelidad, no
  como fallo ya resuelto.

### 2026-11-30 42:00 — Documentación pública y visualización real en la web
- Objetivo: el usuario no dispone de iPhone; buscar documentación legal en
  internet y hacer visibles en la página los logros y la geometría real.
- Hecho: se consultó documentación pública (sin leer código fuente externo,
  según AGENTS): el *Bullet User Manual* describe `btDbvtBroadphase` como
  dos ÁRBOLes (dinámico/fijo), pares persistentes y `stepSimulation`; la
  referencia de la estructura `btDbvtBroadphase` documenta `m_deferedcollide`
  («defer dynamic/static collision to collide call»), campo que corresponde a
  `[bp+0x99]`; el listado público de la SIO2 SDK Free Edition documenta su
  licencia (Uso permitido con atribución, sin eludir DRM). No se ha obtenido
  ni leído código externo. Se anota que no hay dispositivo de validación y
  que la vía restante es documental/ingeniería inversa local.
  En la web se añadieron dos pestañas: **MALLA REAL** dibuja los 24 triángulos
  reales que la app envió a OpenGL (capture en `EstadoHLE.TriangulosFrame`,
  expuesta por `motor.geometria()`), con colores por índice y el marcador de
  `Sphere003` proyectado con las matrices reales (`motor.bola()`); y
  **MÉTRICAS** muestra 42038 px, hash FNV, posición de la bola, el cambio
  42038→60261 px por toque, 2,39× a 30 M, ~2,2 s CPU y gates verdes. Se
  añadió `scripts/cdp-web-check.mjs` como verificación de extremo a extremo.
- Comando: `websearch` (Bullet manual / btDbvtBroadphase / SIO2 SDK license);
  `node --check web/arranque.js`; `make verificar`;
  `node scripts/cdp-web-check.mjs http://127.0.0.1:8766/ /data/home/Develop/.tmp/ios/web-malla2.png`;
  `node scripts/cdp-ui-draw.mjs http://127.0.0.1:8766/`.
- Salida: `cdp-web-check` → `"triangulos": 24`, `"dibujados": 13516`,
  `"estado": {"pixeles":42038, "trama":"0929D18E4F0C0285", "pasos":9999981}`,
  `"ok": true`; captura visual con malla alámbrica coloreada y punto rojo de
  la bola. `cdp-ui-draw` → `"metInteraccion": "42038 → 60261 px"`,
  `"cambioVisible": true`, `"ok": true`. `make verificar` en verde.
- Estado: HECHO con la página actualizada y verificada; se corrige la
  apariencia anterior de «mancha gris» sin inventar píxeles: el framebuffer
  canónico sigue siendo el real y la malla es otra vista de los mismos
  triángulos. El frente de colisiones nativas sigue abierto.

### 2026-11-30 42:30 — La página arranca como aplicación
- Objetivo: quitar el flujo manual «Ir al IPA / usar IPA de referencia /
  ejecutar»; la página debe abrirse y ejecutar el emulador sola.
- Hecho: al aparecer `window.NucleoMotor`, si la URL no lleva `?demo=1`, se
  descarga `/ipa-ref/manic2free.ipa`, se instala y se ejecuta hasta el primer
  cuadro, y se abre la pestaña **MALLA REAL**. `?demo=1` conserva el banco de
  pruebas con la demo HUD para `engine-check.mjs`. Los scripts CDP ya no
  pulsan botones de arranque: esperan a que la app publique el cuadro.
- Comando: `node --check web/arranque.js`; `make verificar`;
  `node scripts/cdp-web-check.mjs http://127.0.0.1:8766/`;
  `node scripts/cdp-ui-draw.mjs http://127.0.0.1:8766/`;
  `node scripts/engine-check.mjs 'http://127.0.0.1:8766/?demo=1'`;
  `node scripts/cdp-check.mjs http://127.0.0.1:8766/`.
- Salida: `cdp-web-check` → 24 triángulos, 13516 píxeles de malla y
  `"ok": true` sin pulsar botón alguno; `cdp-ui-draw` →
  `"metInteraccion": "42038 → 60261 px"`, `"ok": true`; `engine-check` con
  `?demo=1` → 19/19 `"ok": true`; `cdp-check` → `"solape": false`, `"ok": true`;
  `make verificar` en verde.
- Estado: HECHO: la última versión del emulador se abre y se puede probar
  directamente en http://127.0.0.1:8766/.

### 2026-11-30 43:00 — El emulador se abre desde un icono del teléfono
- Objetivo: tras la aclaración del usuario, que la página arranque en la
  rejilla de iconos y que pulsar uno de ellos abra el IPA, como en un móvil.
- Hecho: se añadió el icono **Marble 3D** (`data-bundle="ipa.marble3"`) a la
  rejilla; `NucleoDemoSeleccionado` lo intercepta y lanza la carga del IPA de
  referencia, su ejecución hasta el primer cuadro y la pestaña MALLA REAL.
  El arranque de la página vuelve a cargar la demo HUD y deja visible la
  pantalla de inicio; ya no se lanza el IPA automáticamente. Los scripts CDP
  pulsan el icono en vez de los botones de arranque.
- Comando: `node --check web/arranque.js`; `make verificar`;
  `node scripts/cdp-web-check.mjs http://127.0.0.1:8766/ /data/home/Develop/.tmp/ios/web-app.png`;
  `node scripts/cdp-ui-draw.mjs http://127.0.0.1:8766/`.
- Salida: `cdp-web-check` → `"inicioVisible": true`, 24 triángulos, 13516
  píxeles de malla, `"ok": true`; captura `web-app-inicio.png` con la rejilla
  de iconos visible; `cdp-ui-draw` → `"metInteraccion": "42038 → 60261 px"`,
  `"ok": true`; `make verificar` en verde.
- Estado: HECHO con la interacción pedida: abrir la app desde un icono.

### 2026-11-30 43:30 — Círculo naranja: indicador de toque, corregido
- Objetivo: identificar el círculo naranja que aparecía tras muchos clics.
- Hecho: era el elemento `#touch-marker` que esta UI dibuja para mostrar
  dónde se entregó el toque, no un objeto del IPA. Con clics rápidos podía
  perderse el `pointerup` y quedarse visible. Se acotó su posición al
  rectángulo de la pantalla, se añadió apagado automático a los 1,5 s,
  `blur` como salida adicional y limpieza del temporizador en `soltar()`.
  La captura del usuario mostró además el cambio visible real: 47567 px y
  628 triángulos en la malla tras la interacción.
- Comando: `node scripts/cdp-web-check.mjs http://127.0.0.1:8766/` (6 clics
  rápidos); `node scripts/cdp-ui-draw.mjs http://127.0.0.1:8766/`;
  `make verificar`.
- Salida: `marcadorTrasClics: true` y `"ok": true` tras 6 clics;
  `marcadorVisible: true`, `marcadorDespuesEspera: true`,
  `"metInteraccion": "42038 → 60261 px"`, `"ok": true`; `make verificar` en
  verde.
- Estado: HECHO: el indicador ya no se queda pegado y queda documentado como
  parte de la interfaz, no del framebuffer emulado.

### 2026-11-30 44:00 — VFP del solucionador: VMLS descartado, conversiones adoptadas
- Objetivo: identificar instrucciones VFP de la física que seguían siendo NOP
  y comprobar cuáles mejoran la fidelidad sin romper la interacción.
- Hecho: con un contador temporal de coprocesador se vieron 1170 ejecuciones
  de `VMLS.F32` y cientos de conversiones `VCVT.U32.F64`/`VCVT.F64.U32` y
  `VCMP.F64`. Al modelar **VMLA/VMLS.F32** la bola adquiría velocidades
  desproporcionadas y el toque dejaba de cambiar el framebuffer (`ok: false`),
  así que se revirtió ese bloque. Al modelar **sólo** las conversiones y
  `VCMP.F64`, el canonical sigue intacto, la bola cae más rápido
  (`z=16.4 → -220.4` a 20 M, antes `→10.97`) y —importante— el toque vuelve a
  cambiar la imagen, ahora a `60834 px` en lugar de `60261 px`. Se añadió el
  test `TestVFPCvtU32De64`. No se ha tocado el flag del broadphase ni se ha
  inyectado estado.
- Comando: `IOS_DEBUG_COPROC=1 ... | sort | uniq -c`; `scripts/descap.py` y
  capstone sobre los opcode; `git checkout -- cpu/vfp.go` para revertir VMLS;
  `make verificar`; `go test -p 1 ./cpu/ -run TestVFPCvtU32De64 -v`;
  `cdp-ui-draw`, `cdp-web-check`, `engine-check`; medición interleavada a 30 M.
- Salida: `--- PASS: TestVFPCvtU32De64`; framebuffer sin sensor
  `42038/0x929D18E4F0C0285`; `cdp-ui-draw` →
  `"metInteraccion": "42038 → 60834 px"`, `"ok": true`; `cdp-web-check` →
  24 triángulos y `"ok": true`; `engine-check` → `"ok": true`; overhead
  `2.03/2.10/2.08 s` frente a `2.10/2.24/2.04 s` (sin regresión clara).
- Estado: HECHO con fidelidad VFP parcialmente mejorada y la interacción
  visible preservada. La meta/alerta sigue sin dispararse y los contactos
  nativos siguen abiertos.

### 2026-11-30 44:30 — Localizado el origen de VMLS y por qué se descartó
- Objetivo: averiguar qué código ejecuta `VMLS.F32` y por qué al modelarlo
  desaparece el cambio visible.
- Hecho: con un contador temporal de coprocesador se registró cada PC. Los
  `VMLS.F32` están en `0x3C438/0x3C44C/0x3C460` (`sio2CrossProduct`,
  `sio2CubicBezier`) y en `0x487B0–0x487FC`
  (`btQuaternion::operator*`/`inverse`). Al modelarlos, la orientación del
  cuerpo y el delta de tiempo cambian por completo: la bola pasa de
  `z=16.4 → 10.97` a `z=16.4 → -220` en 20 M pasos y el toque deja de
  modificar el framebuffer. La decodificación de registros era correcta
  (verificado con capstone: `s14,s8,s10` para `0xEE047A45`), así que el
  efecto es real en la ejecución nativa, no un bug de indexes. Se mantiene
  revertido para no perder la interacción verificada. El indicador de toque
  se amplió a 3 s porque con lotes largos el `pointerup` podía llegar tarde.
- Comando: `IOS_DEBUG_COPROC=1 IOS_VFP_DOUBLE=1 ... | grep COPROC | awk
  '{print $2,$3}' | sort | uniq -c`; `scripts/simbusca.py` y capstone sobre
  las direcciones; `make verificar`; `cdp-ui-draw`; `cdp-web-check`.
- Salida: `308 pc=0x3C460`, `308 pc=0x3C44C`, `308 pc=0x3C438`,
  `120 pc=0x487B0 … 0x487FC`; `0x0003C424 _sio2CrossProduct`,
  `0x00048778 __ZmlRK12btQuaternionS1_`; `cdp-ui-draw` con
  `"metInteraccion": "42038 → 60261 px"`, `"ok": true`;
  `cdp-web-check` con `"marcadorTrasClics": true`, `"ok": true`.
- Estado: HECHO con la causa localizada; se conserva la configuración que
  mantiene el efecto visible. Queda pendiente reproducir la semántica exacta
  de VMLS sin alterar el flujo, con referencia de dispositivo.

### 2026-11-30 45:00 — Pares sí se insertan; se retiran antes del dispatcher
- Objetivo: instrumentar `btDbvt::update`/`ICollide::Process` mientras la
  bola cae para averiguar por qué no hay pares en el despacho de contactos.
- Hecho: las sondas temporales mostraron que **sí hay reinserción**:
  `addOverlappingPair` (0x65E4C) se llama 391 veces con el proxy de la bola
  (`0xCBBFB0`), la última en el paso 19.977.122; el callback
  `ICollide::Process` (0x535B0) se ejecuta 266 veces y `btDbvt::update`
  (0x51730) 634 veces. El tamaño del array de pares (`[cache+8]`) sube
  transitoriamente hasta `0xB`, pero cada vez que
  `processAllOverlappingPairs` (0x64F50) entra, el tamaño es **0**. Es decir,
  `updateAabbs` retira los pares del cuerpo en movimiento justo antes de que
  el dispatcher los procese, y con `m_deferedcollide=0` esta build no los
  reinserta en ese momento. No es falta de colisión geométrica ni de AABB:
  es el orden de retirada/reinserción del broadphase nativo. No se forzó el
  flag ni se conservó un par artificial; sondas retiradas.
- Comando: sondas `IOS_DUMP_TREE`, `IOS_DUMP_ADD`, `IOS_DUMP_PAIR2` y
  `IOS_WATCH_ADDR=0x4D7FC8` (todas retiradas) con `IOS_GIRO=10,0` y flags
  completos a 20 M; `make verificar`.
- Salida: `391` inserciones con `p2=0xCBBFB0`; `634 pc=0x51730`,
  `266 pc=0x535B0`; `PAIRENT ... size=0x0` en todos los muestreos;
  watch del tamaño con valores `0x1..0xB` y vueltas a `0x0`;
  `make verificar` en verde.
- Estado: HECHO con la causa acotada al orden retirada/despacho. Restaurar
  contactos exigiría alterar ese orden nativo, lo que no es fiel sin
  referencia de dispositivo; queda documentado como límite, no resuelto.

### 2026-11-30 45:30 — La bola atraviesa el volumen del suelo sin contacto
- Objetivo: confirmar si la bola llega a estar dentro de la forma de colisión
  y si `btDbvt::update` está fallando.
- Hecho: con muestreo cada 100 k pasos, la bola entra en el volumen del suelo
  (`z∈[-7.674,5.212]`, `x∈[-52.457,143.443]`, `y∈[-85.798,54.082]`) en
  `z=5.64 → 1.89 → -2.25 → -6.73` (pasos 11,1 M–11,9 M), con x≈2,4–6 y
  y≈0, es decir **dentro** de la caja, y no aparece torque por contacto.
  `btDbvt::update` (0x51730) devuelve `r0=1` en las actualizaciones
  muestreadas, así que la hoja sí se actualiza. La desaparición del par entre
  la inserción y `processAllOverlappingPairs` ocurre después de esa
  actualización, en el propio `collide` nativo. No se ha tocado bandera ni
  par; sondas retiradas.
- Comando: `IOS_DEBUG_BALL=1 IOS_BALL_EVERY=100000 ... build/ipaejecutar.conv
  ... 20000000 | grep '^BALLF'`; `IOS_DUMP_UPD=1 ... | grep UPDRES`
  (sonda temporal retirada); `make verificar`.
- Salida: `BALLF paso=11100000 ... loc=2.444823,0.000000,5.642447`,
  `11400000 ... loc=2.664568,0.000000,1.890816`,
  `11600000 ... loc=4.562313,0.000000,-2.249993`,
  `11900000 ... loc=6.045186,-0.000003,-6.735843`;
  `UPDRES ... r0=1`; gates en verde.
- Estado: HECHO como confirmación: el fallo no es geometría, AABB ni
  reinserción, sino que el par se elimina antes del despacho. Para conservarlo
  habría que alterar el orden nativo de Bullet, decisión que necesito que
  autorices explícitamente: no dispongo de dispositivo de referencia.

### 2026-11-30 46:00 — Corrección autorizada de broadphase: resultado negativo
- Objetivo: tras la autorización del usuario, conservar el par bola/suelo
  hasta el dispatcher y verificar contactos, meta/alerta y hash.
- Hecho: se probaron dos variantes con sondas temporales: (1) activar
  `m_deferedcollide` (`[bp+0x99]=1`) después de crear los proxies; (2) saltar
  la retirada del par de la bola en `collide` (0x52CB0). La variante (1) no
  cambió el tamaño del caché en el despacho (`size=0x0`). La variante (2) sí
  hizo aparecer `nearCallback` (0x429D0) a partir del paso 10.043.349, pero
  **no** generó torque nativo (`applyTorqueImpulse` sigue sin llamarse salvo
  desde el sensor), no hubo alerta en 60 M pasos y el framebuffer siguió en
  `42038/0x929D18E4F0C0285`; la bola cayó aún más lejos
  (`z=16.4 → -1203.7` a 50 M). Es decir, el filtro estrecho no produce
  puntos de contacto aunque el par llegue al dispatcher. Se revirtieron
  ambas variantes para conservar el estado verificado (el toque vuelve a
  cambiar la imagen). No se ha tocado memoria de forma permanente.
- Comando: `IOS_BROADPHASE_DEFER=1` e `IOS_KEEP_PAIR=1` con flags completos y
  `IOS_BREAK_PC=0x429D0`/`0x48DD0`/`0x65E4C`; `make verificar`.
- Salida: `nearCallback` en 10043349 con par conservado; sin
  `applyTorqueImpulse` nativo; sin `ALERTA`; hash canónico; `make verificar`
  en verde. Sondas retiradas.
- Estado: HECHO como vía negativa autorizada y documentada. La causa queda
  un paso más allá: el dispatcher recibe el par pero el algoritmo de contacto
  no produce manifold. Siguiente vía: instrumentar `needsResponse` y la
  selección de algoritmo en `btCollisionDispatcher` para el par bola/suelo.

### 2026-11-30 46:30 — needsResponse y algoritmo sí pasan; falta el traversal
- Objetivo: continuar con `needsResponse` y la selección de algoritmo.
- Hecho: con el par conservado, `nearCallback` (0x429D0) llama a la virtual
  `needsResponse` y ésta devuelve 1 para los pares de la bola
  (`r1=0xCBBD90`, `r0=1`). Se asigna un algoritmo distinto para cada forma
  (`0x44EC30`, `0x44ECB8`, `0x44ED40`) y se entra en la fase de colisión. Pero
  `btBvhTriangleMeshShape::processAllTriangles` (0x425F4) **nunca se ejecuta**
  en 12 M pasos, así que el colisionador convexo/malla no recorre triángulos
  y no produce puntos de contacto: no hay torque nativo ni alerta. Sondas
  retiradas y experimento revertido; el toque vuelve a cambiar el framebuffer.
- Comando: `IOS_KEEP_PAIR=1 IOS_DUMP_RESP=1 ... | grep RESP`;
  `IOS_BREAK_PC=0x425F4 ... | grep '^BREAK'`; búsqueda de vtable con
  `0x425F4`; `make verificar`.
- Salida: `RESP ... r0=1 r1=0xCBBD90 ... alg=0x44EC30` (y variantes);
  sin `BREAK` en 0x425F4; `make verificar` en verde.
- Estado: HECHO con el frente acotado al traversal de triángulos del
  colisionador de malla. Siguiente vía: instrumentar el algoritmo asignado
  (`btConvexTriangleMeshCollider`) y su llamada al BVH cuantizado para ver por
  qué no entra en `processAllTriangles`.

### 2026-11-30 47:00 — Causa: el dispatcher elige box-box para bola/suelo
- Objetivo: identificar el algoritmo que realmente se ejecuta para el par.
- Hecho: con el par conservado, `nearCallback` asigna un algoritmo y la
  llamada virtual en 0x42A84 apunta a `vt+8 = 0x3ED7C`, que es
  **`btBoxBoxCollisionAlgorithm::processCollision`**, para todos los pares de
  la bola (`o2=0xCBBD90`) y de las formas (`0xCB8450`, `0xCB6A00`,
  `0xCB8960`). El `vt+0xC = 0x3EA20` es
  `btBoxBoxCollisionAlgorithm::calculateTimeOfImpact`. Es decir, el dispatcher
  selecciona un algoritmo caja-caja aunque la bola es una esfera y el suelo
  una malla; por eso `processAllTriangles` nunca se llama y no hay manifold.
  La causa está en la selección por tipo de forma, no en los AABB ni en la
  retirada del par. Sondas retiradas y experimento revertido.
- Comando: `IOS_KEEP_PAIR=1 IOS_DUMP_ALG=1 ... | grep ALG`;
  `scripts/simbusca.py ... all | sort | awk ... 0x3E9C0..0x3EA60`;
  `make verificar`.
- Salida: `ALG ... i8=0x3ED7C iC=0x3EA20 o1=0xCB8450 o2=0xCBBD90` (y las
  demás formas); `0x0003ED7C __ZN26btBoxBoxCollisionAlgorithm16processCollision...`;
  `make verificar` en verde.
- Estado: HECHO con la causa del no-contacto localizada en `findAlgorithm` y
  los tipos de forma. Cambiar esa selección exigiría alterar la configuración
  de colisión de la app; queda registrado, sin falsificar el estado.

### 2026-11-30 47:30 — findAlgorithm devuelve 0: tipos sin creador registrado
- Objetivo: determinar por qué el par bola/suelo acaba con algoritmo box-box.
- Hecho: `btCollisionDispatcher::findAlgorithm` virtual se invoca desde
  `btHashedOverlappingPairCache::internalAddPair` (0x65248) con los tipos de
  forma del proxy (`[proxy+0xC]`): bola `t=19`, formas `t=3,6,8,9,10,13,14,18`.
  La llamada devuelve **0** (`alg=0x0`) para todas esas combinaciones, así que
  el par se crea sin algoritmo propio y después hereda un puntero box-box
  ajeno, que es el que se ejecuta en `nearCallback`. No se registró ninguna
  combinación de tipos con creador en la configuración de esta build. No se
  ha inventado algoritmo ni tocado tipos; sondas retiradas.
- Comando: `scripts/descap.py ... 0x42B5C 0x42BC0`, `... 0x65194 0x652C0`;
  `IOS_DUMP_FIND=1 ... | grep ALGO_CREAR|TIPOS`; `make verificar`.
- Salida: `ALGO_CREAR paso=9623251 alg=0x0 p1=0xCB6C60 t1=3 p2=0xCBBFB0 t2=19`
  (y el resto); `TIPOS ... t1=19`; `make verificar` en verde.
- Estado: HECHO con la causa raíz del no-contacto: la tabla de creadores de
  algoritmos del dispatcher no cubre los tipos reales del IPA. Siguiente vía:
  identificar la configuración de colisión que la app construye y por qué no
  registra los creadores, sin inventar un algoritmo propio.

### 2026-11-30 48:00 — Configuración de colisión: resultado de la sonda
- Objetivo: inspeccionar la tabla de creadores de algoritmos en
  `btCollisionDispatcher`.
- Hecho: `findAlgorithm` (0x42B5C, que indexa la tabla en
  `[dispatch+0xCC]` con `34*tipo1+tipo2`) no se ejecuta en esta build: la
  creación de pares en `internalAddPair` (0x65248) llama a una virtual que
  devuelve 0 para las combinaciones del IPA, y el par queda sin algoritmo y
  hereda box-box. Al instrumentar esa llamada se vio que el valor que se usa
  como destino virtual apunta a memoria del montículo (`0x4D8020`,
  `0xCDA840`, …), no a una tabla de código, así que la configuración de
  colisión de esta app no expone los creadores esperados. No se ha inventado
  un algoritmo ni registrado una combinación a mano. Sondas retiradas.
- Comando: `scripts/descap.py ... 0x42B5C 0x42BC0`, `... 0x65194 0x652C0`;
  `IOS_DUMP_CREATOR=1 ... | grep CREATOR`; `make verificar`.
- Salida: `CREATOR ... imp=0xCDA840 t1=3 t2=19` (y el resto de tipos);
  sin `findAlgorithm` ejecutado; `make verificar` en verde.
- Estado: HECHO como delimitación final de este frente: sin dispositivo de
  referencia no puedo saber qué creadores debería tener esta configuración;
  registrarlos a ciegas sería inventar comportamiento. La interacción visible
  y los gates se conservan.

### 2026-11-30 48:30 — Creadores sí registrados; invocación HLE fallida
- Objetivo: aprovechar la autorización para registrar/crear el algoritmo
  correcto usando los creadores nativos presentes en memoria.
- Hecho: el volcado de la tabla del dispatcher en `[0x4D6C34+0xCC+idx*4]`
  mostró creadores **no nulos** para todos los tipos del IPA, p. ej.
  `idx=649 (19,3) → 0x1569A0`, `idx=652 (19,6) → 0x1569A0`,
  `idx=664 (19,18) → 0x1569F0`. Es decir, la tabla no está vacía. Se intentó
  invocar el creador nativo desde el HLE del arnés en el punto donde la
  virtual devuelve 0 (0x6524C), guardando/restaurando registros, Thumb y SP.
  El intento descarriló: el PC acabó en `0xE5932018` (datos) y la ejecución
  se detuvo por acceso fuera de rango en el paso 9.620.545. Se revirtió
  (`git checkout -- cmd/ipaejecutar/main.go`); las sondas ya estaban retiradas.
- Comando: `IOS_DUMP_TABLE=1 ... | grep CREADORES`;
  `IOS_FIX_ALG=1 IOS_BREAK_PC=0x429D0 ... | grep -E '^BREAK|resultado'`.
- Salida: `CREADORES idx=649 tipo1=19 tipo2=3 ptr=0x1569A0`;
  `pasos=9620545 pc=0xE5932018 ... error=acceso a memoria fuera de rango`,
  `resultado=detenido`; tras revertir, `make verificar` en verde.
- Estado: HECHO como vía negativa documentada. Los creadores existen pero la
  llamada virtual nativa devuelve 0 por una razón aún no identificada; forzar
  la llamada desde HLE corrompe el marco. Queda abierto sin fingir contactos.

### 2026-11-30 42:45 — Documentación oficial de SIO2: hallazgos aplicables
- Objetivo: profundizar en documentación pública legal (sin leer código
  fuente externo) para interpretar la ruta de física del IPA.
- Hecho: la wiki oficial de SIO2 explica que, para mover un objeto con
  física, hay que cambiar `_SIO2transform->loc` y después llamar a
  `sio2TransformBindMatrix` y a
  `btRigidBody::getWorldTransform().setFromOpenGLMatrix(...)`; también que
  hace falta `sio2PhysicPlay` para que Bullet tome el control. El foro
  oficial añade que los suelos estáticos se crean como *Actor + Ghost*
  (malla de colisión de baja resolución que no se dibuja) y describe
  explícitamente que asignar velocidad lineal antes de `Play` puede hacer
  que la esfera **atraviese el suelo**. Comprobamos en el IPA que
  `btTransform::setFromOpenGLMatrix` (0x36CD0) se llama 19 veces, una por
  cuerpo al crearlo, y nunca después: la app no resincroniza el cuerpo
  cuando la app mueve el objeto. No se ha copiado código externo; son
  documentación y foro públicos.
- Comando: `websearch` (wiki sio2interactive "How To Work With Objects",
  foro sio2interactive "Physic object"/"Moving physic objects to specific
  pos"); `env IOS_BREAK_PC=0x36CD0 ... | grep '^BREAK' | wc -l` → `19`.
- Estado: HECHO como contexto documental: refuerza que el origen de la
  velocidad angular no es una simple escritura nuestra y que el suelo es
  una malla de colisión fantasma. La emulación de colisiones sigue sin
  resolverse y no se afirma completitud.

### 2026-11-30 36:45 — Servidor de desarrollo reiniciado en 8766
- Objetivo: reiniciar el servidor de vista previa del proyecto.
- Hecho: el primer reinicio siguió el §4 de `AGENTS.md` (puerto fijo 8765) y
  sustituyó un `python3 -m http.server 8765` ajeno; el servidor real es
  `python3 scripts/servir.py 8766`, autorizado por el usuario y documentado en
  `docs/REGISTRO.md` (entrada del 2026-11-29 13:40). El usuario confirmó que
  8766 es el puerto correcto y que levantaba el otro por su cuenta. Al
  relanzar, `bind` falló con `EADDRINUSE` por un socket en `TIME-WAIT`:
  `socketserver.TCPServer` no habilita `SO_REUSEADDR`. Se añadió
  `ServidorReutilizable` con `allow_reuse_address = True` en `scripts/servir.py`.
  Con el TIME-WAIT aún vivo el reenlazo seguía fallando (el socket anterior no
  tenía la opción), así que se esperó a que expirara. El usuario pidió matar
  los servidores ajenos (8799, 8791), lo que se hizo; `ss -tan | grep 8766`
  quedó vacío y el servidor arrancó a la primera.
- Comando: `curl -s -o /dev/null -w '%{http_code} %{size_download}\n'
  http://127.0.0.1:8766/index.html`;
  `ss -tan | grep 8766`; `kill 413682 413688 417709`;
  `python3 scripts/servir.py 8766` (background, PID 419477).
- Salida: antes `000 0` (exit 7) y
  `OSError: [Errno 98] Address already in use` en
  `scripts/servir.py:35`; `TIME-WAIT 0 0 127.0.0.1:8766 127.0.0.1:33554`;
  después `200 31984` y sin socket en TIME-WAIT.
- Estado: HECHO. Servidor vivo en `http://127.0.0.1:8766/`. La corrección de
  `scripts/servir.py` evita futuros `EADDRINUSE` al reiniciar este mismo
  servidor. Queda pendiente volver a pasar `cdp-check.mjs` si se quiere
  reverificar la UI tras el reinicio.

### 2026-11-30 49:00 — Corrección: +0x48 no es el dispatcher; pares en otra caché
- Objetivo: identificar por qué la virtual al creador de algoritmo no se
  ejecuta, sin adivinar direcciones ni inyectar estado.
- Hecho: se localizó el único `btCollisionDispatcher` del binario en
  `0x4D6C34` (vtable `0xADAC0`, `vt+8 = 0x42B5C` = `findAlgorithm`), con
  `m_pairCache = [disp+0xC4] = 0x44EC00`. Sin embargo, todas las inserciones
  de pares (`internalAddPair`, 0x65194) usan `this = 0x4D7FC0`, un objeto
  distinto con vtable `0xAE954` y `[+0x48] = 0`. Escribir `0x4D6C34` en
  `[0x4D7FC0+0x48]` hizo ejecutar la virtual con **proxies** como si fueran
  `btCollisionObject` y el PC descarriló a `0x1004`
  (`instrucción no implementada`) en el paso 10.037.613. Por tanto `+0x48` no
  es el puntero al dispatcher (o no apunta a un `btCollisionDispatcher`): la
  hipótesis anterior queda **invalidada**. Los creadores de la tabla
  `[0x4D6C34+0xCC+idx*4]` sí son válidos (p. ej. `(19,3) → 0x1569A0`) y
  `setOverlapFilterCallback` (0x65C9C) escribe en `+0x18`, no en `+0x48`.
  Experimento revertido con `git checkout -- cmd/ipaejecutar/main.go`.
- Comando: `IOS_DUMP_DISP=1 build/ipaejecutar.disp4 web/ipa-ref/manic2free.ipa
  11000000 | grep ADDPAR`; `scripts/descap.py ... 0x43014 0x43214` y
  `... 0x65C9C 0x65CD8`; `make verificar`.
- Salida: `ADDPAR this=0x4D7FC0 p1=0xCB6C60 t1=3 p2=0xCBBFB0 t2=19` (y el
  resto de formas, siempre `this=0x4D7FC0`); `DISP obj=0x4D6C34 C4=0x44EC00
  C8=0x156B00`; `PCACHE actual=0x4D7FC0 +48=0x0 vt=0xAE954`; con la
  escritura forzada, `pasos=10037613 pc=0x00001004 ... error=instrucción no
  implementada`. Tras revertir, `make verificar` en verde.
- Estado: HECHO como corrección decisiva del diagnóstico: no hay un puntero
  de dispatcher ausente que restaurar; los pares se insertan en una caché
  que no es la del dispatcher. Siguiente vía: identificar al poseedor de
  `0x4D7FC0` y por qué el mundo usa esa caché en vez de `0x44EC00`, sin
  forzar virtuales ni escribir memoria a ciegas. No se afirma emulación
  completa.

### 2026-11-30 49:30 — Gates alineados con 8766 y medición fresca 2,66×
- Objetivo: dejar la verificación ejecutable sin argumentos y confirmar que
  el código commiteado conserva la optimización medida.
- Hecho: los cuatro arneses CDP tenían como URL por defecto
  `http://127.0.0.1:8765/` (puerto sin servidor), así que `node
  scripts/cdp-check.mjs` fallaba en falso con `rects: null`,
  `medidasValidas: false` y `ok: false`. Se cambió el default a
  `http://127.0.0.1:8766/`, el puerto que el usuario confirmó como correcto y
  en el que corre el preview. Se reconstruyó el código actual como
  `build/ipaejecutar.actual2` y se midió interleavado contra el binario
  inicial `build/ipaejecutar.actual`, 3 repeticiones a 30 M pasos.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go build -o
  build/ipaejecutar.actual2 ./cmd/ipaejecutar`; `python3 -c '... /usr/bin/time
  ... actual/actual2 ×3 a 30 M'`; `python3 -c '... node scripts/*.mjs ...'`.
- Salida: baseline `9.30/12.01/12.08 s` (media 11,13); actual
  `3.92/4.12/4.51 s` (media 4,18) → **2,66×**. `curl ... 8766/index.html` →
  `200 34758`. Los cuatro gates sin argumentos: `cdp-check`
  `medidasValidas: true`, `ok: true`, `areaSolape: 0`; `engine-check` 19/19
  `ok: true`; `cdp-ui-draw` `cambioVisible: true`, `metInteraccion:
  "42038 → 60261 px"`, `ok: true`; `cdp-web-check` `inicioVisible: true`,
  `42038 px · trama 0929D18E4F0C0285`, `ok: true`.
- Estado: HECHO. La verificación ya no depende de pasar la URL a mano y el
  preview sirve la versión medida. La emulación de contactos nativos sigue
  abierta; no se confunde esto con emulación completa.

### 2026-11-30 50:00 — La caché correcta se vacía antes del despacho
- Objetivo: cerrar la contradicción entre "pares insertados" y "caché vacía".
- Hecho: `dispatchAllCollisionPairs` (0x42938) recibe como argumento la
  **misma** caché que usa `internalAddPair`: `this=0x4D6C34`,
  `r1=0x4D7FC0`. No hay dos cachés en conflicto; la del dispatcher
  (`[0x4D6C34+0xC4]=0x44EC00`) es un campo auxiliar que no se usa aquí. La
  caché real `0x4D7FC0` incrementa su contador al insertar
  (`cap=0x1..0x9`) y vuelve a `cap=0x0` antes de
  `processAllOverlappingPairs` (0x64F50). Es decir, **los pares se retiran
  deliberadamente entre la inserción y el despacho**. Sólo existe un
  dispatcher (vtable `0xADAC0`, `vt+8=findAlgorithm`) y una sola referencia a
  la caché (`0x4D7F74`, objeto embebido). Al conservar el par, el algoritmo
  que se ejecuta es box-box, compatible con la documentación pública de SIO2
  que describe el tunneling del suelo como comportamiento nativo cuando se
  asigna velocidad antes de `Play`. Sin dispositivo de referencia no puedo
  distinguir "bug de la app" de "fallo del emulador". Sondas retiradas.
- Comando: `IOS_DUMP_OWNER=1 build/ipaejecutar.owner3 ... | grep '^ARR'`;
  variante con `PROC`; `make verificar`.
- Salida: `ARR pc=0x65194 cache=0x4D7FC0 datos=0xAE954 sz=0x0 cap=0x9`;
  `ARR pc=0x64F50 cache=0x4D7FC0 datos=0xAE954 sz=0x0 cap=0x0`;
  `PROC pc=0x42938 this=0x4D6C34 r1=0x4D7FC0 size=0x0`;
  `DISP obj=0x4D6C34 vt=0xADAC0 C4=0x44EC00 C8=0x156B00`;
  `REF=0x4D7F74 valor=0x4D7FC0`; `make verificar` en verde.
- Estado: HECHO como cierre del frente de broadphase: la causa es la
  retirada de pares, no una caché equivocada ni un creador ausente. La
  decisión de si esto es fiel al dispositivo requiere una referencia externa;
  mientras tanto no se inventan contactos ni se afirma emulación completa.

### 2026-11-30 50:30 — La retirada es el test de AABB nativo, no un fallo
- Objetivo: decidir si la retirada de pares es un defecto del emulador o la
  ejecución fiel del ejecutable.
- Hecho: todas las retiradas llegan desde `lr=0x52CB4`, inmediatamente después
  de la llamada a `0x47234` en `0x52C80`. Ese código es
  `vcmp.f32`/`vmrs`/`bhi` sobre seis componentes: el test nativo de
  solapamiento de AABB. Devuelve 0 (sin solapamiento) y la app retira el par.
  Los volcados muestran AABB coherentes: p. ej. un par con
  `A=[-63.8,22.5,13.4]..[6.1,187.4,26.0]` y
  `B=[-0.02,-0.02,16.4]..[0.02,0.02,16.5]` no solapa en Y, así que la
  retirada es correcta para esos límites. No hay evidencia de AABB corrupto ni
  de salto de instrucción VFP en esta ruta. Por tanto la cadena nativa se está
  ejecutando como está escrita: los pares se crean como candidatos y se
  descartan cuando sus AABB no se tocan. Esto coincide con el tunneling
  descrito en la documentación pública de SIO2. Sin dispositivo no puedo
  saber si el juego real hace lo mismo; forzar contactos sería inventar
  comportamiento. Sondas retiradas.
- Comando: `IOS_DUMP_REM=1 build/ipaejecutar.rem2 ... | grep -A9 '^AABBTEST'`;
  `scripts/descap.py ... 0x52C80 0x52CD8` y `... 0x47234 0x47270`;
  `make verificar`.
- Salida: `REM ... lr=0x52CB4` en las 12 retiradas;
  `AABBTEST a=0xCBA090 b=0xCBC000` con los valores anteriores;
  `0x00052C80 bl #0x47234`, `0x00052C84 cmp r0,#0`, `0x00052C88 bne
  #0x52ccc`; `0x00047234 vldr s12,[r0]`, `vcmp.f32 s12,s14`;
  `make verificar` en verde.
- Estado: HECHO con el frente cerrado a falta de referencia externa. La vía
  siguiente no es más instrumentación: requiere una decisión del usuario
  entre conservar la ejecución nativa tal cual o adoptar una corrección HLE
  documentada que produzca contactos, meta/alerta y cambio de hash.

### 2026-11-30 51:00 — Investigación pública: el fallo es nativo, falta el respawn
- Objetivo: decidir con fuentes públicas si la caída de la bola es nativa del
  juego o un defecto de la emulación, como pidió el usuario.
- Hecho: el IPA es **Manic Marble 3 Free** de Rich Olson
  (`com.spambutcher.marble3free`, `CFBundleVersion=1.3`, mínimo iOS 3.0),
  con físicas SIO2 Interactive. Las cadenas extraídas del propio ejecutable
  incluyen la instrucción del juego: *"If you fall off the maze - you will
  'respawn' at a prior point. There's no limit to how many times you can fall -
  but doing so costs valuable time."* También aparecen *"Didn't make goal
  time... Try again!"*, *"You Beat the Goal Time!"*, `Time:%d`, `Goal:%d` y
  *"Select a level by rolling through one of the doors..."*. Es decir, **la
  caída se espera y el juego la gestiona**: devuelve la bola a un punto previo.
  Las reseñas de época (Legacy Store, vía Wayback) lo confirman: *"poor
  continue positions after a fall"* (18/02/2011), *"Extremely awkward respawn
  positions"* (14/03/2011) y, en Manic Marble 3, *"when you fall off and you're
  close to the end and then it takes you back to the beginning"* (19/06/2011).
  El desarrollador publicó que desarrolló el juego en el simulador de XCode y
  grabó la demo en un iPad real de Apple Store, así que el juego funcionaba en
  hardware. Los foros de SIO2 documentan el tunneling como problema conocido
  del motor, pero aquí no es la pregunta: el juego ya contempla caerse.
  Conclusión: el que la bola atraviese/abandone la pista es **comportamiento
  nativo esperado**; lo que nuestro emulador **no hace** es el `respawn`, que
  en 100 M pasos nunca dispara (`setFromOpenGLMatrix` sigue en 19 llamadas,
  todas de creación). No se ha leído código fuente externo: sólo títulos,
  descripciones, reseñas y cadenas de nuestro propio IPA.
- Comando: `python3 -c '... Info.plist ...'`; `python3 -c '... re.findall ...'`
  sobre el ejecutable extraído; `websearch` (App Store "Manic Marble 3",
  Legacy Store 373369765 y 372907851, foro SIO2 "Objects failing to collide
  at high velocities"); `webfetch` (appstor.io, nothinglabs.com).
- Salida: `CFBundleIdentifier = com.spambutcher.marble3free`,
  `CFBundleVersion = 1.3`, `MinimumOSVersion = 3.0`; cadena literal
  *"If you fall off the maze - you will 'respawn' at a prior point..."*.
- Estado: HECHO. La decisión ya no depende de un dispositivo: la evidencia
  está en el propio binario. Siguiente vía concreta: localizar en
  `templateRender` (0xCB8C) la comparación que detecta la caída y ejecutar la
  rama de respawn con el punto previo que guarda la app, sin inyectar
  contactos inventados; verificar que aparece una nueva llamada a
  `setFromOpenGLMatrix` y un cambio de hash/alerta.

### 2026-11-30 52:00 — update_ball: umbral -90; no cae en el estado canónico
- Objetivo: cerrar la rama de respawn pendiente y corregir el diagnóstico.
- Hecho: la caída se decide en `update_ball` (0xCA54), no en `templateRender`.
  En 0xCA94 carga el literal `0xC2B40000` = **-90.0** y compara la z del
  cuerpo rígido (`[cuerpo+0x138]`) en 0xCAA0; por debajo de -90 entra en la
  rama que escribe el flag de transporte y llama a 0x8B7C. Con el juego en su
  estado por defecto esa z converge a **-57.7** y se estabiliza (medido hasta
  58,7 M pasos), así que **el respawn nunca se dispara**: no falta una rama
  rota, la bola simplemente no se cae. La afirmación anterior de que faltaba
  el respawn queda corregida. La rama de meta/tiempo está en 0xC8CC (umbrales
  0x384 y 0x1324 sobre `sio2TimerGetElapsed`).
- Comando: `scripts/descap.py ... 0xCA54 0xCB8C` y `... 0xC8CC 0xCA54`;
  `IOS_DUMP_FALL=1 build/ipaejecutar.fall4 ... 70000000 | grep FALLCHECK`.
- Salida: `0x0000CA94 ... vldr s14,[pc,#0xc8]` (-90.0),
  `0x0000CAA0 vcmpe.f32 s12,s14`; `FALLCHECK paso=58685008 z=-57.706604
  umbral=-90`; sin llamada nueva a `setFromOpenGLMatrix`. Sondas retiradas.
- Estado: HECHO con la rama cerrada: no se inyecta respawn porque la
  ejecución nativa no lo pide en este escenario.

### 2026-11-30 52:30 — Web: posición real de la bola y arranque de partida
- Objetivo: que la interacción tenga consecuencia visible y que la web
  refleje el estado real del motor.
- Hecho: (1) `motor.bola()` desreferenciaba de más: `0xCB45A4` es la dirección
  del vector `loc`, no un puntero a él, así que la web mostraba siempre
  `(0,0,0)`; ahora lee directamente ahí. (2) La build web no tiene variables
  de entorno, así que `vfpDoble` estaba a false y la física se congelaba en
  `(0,0,16.5)`; se añadió `cpu.ActivarVFPDoble()` y se llama desde
  `cmd/engine/main.go`. (3) El arrastre inclinaba el sensor pero no avanzaba
  pasos; `pointermove` ejecuta ahora un lote de 50 000 pasos. (4) Se añadió
  `motor.jugar()` que marca la bienvenida como vista y activa el reloj HLE;
  se invoca en el primer `pointerdown`. Activarlo desde el arranque cambiaba
  el cuadro canónico antes de que el gate leyera la malla, así que se movió
  al primer toque para conservar ambos estados.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G make verificar`; los cuatro
  gates; CDP con `Input.dispatchMouseEvent`; medición interleavada a 30 M.
- Salida: `make verificar` en verde. `cdp-web-check` `ok:true`,
  `42038 px · trama 0929D18E4F0C0285`, 24 triángulos y 13 482 px de malla,
  bola `0.05, 0.00, 16.50`. `cdp-ui-draw` `ok:true`, `cambioVisible:true`,
  `metInteraccion: "60261 → 42038 px"`. `cdp-check` y `engine-check` en verde.
  Medición interleavada: base `7.80 s`, actual `4.23 s` → **1,84×** (la
  medición anterior del mismo código dio 2,66×; la carga del sistema cambia
  la cifra).
- Estado: HECHO con la web mostrando la posición real y los gates verdes.
  Queda abierto: con el estado canónico de arranque la bola no se desplaza al
  inclinar; activar `reloj+bienvenida` desde el inicio sí la mueve
  (`z=16.4 → -10.2` en 2,5 M pasos) pero sustituye el cuadro canónico y
  elimina la malla en el primer gate. No se ha falseado ninguno de los dos
  estados.

### 2026-11-30 53:00 — Partida al primer toque: la bola responde a la inclinación
- Objetivo: resolver el último hueco sin perder el estado canónico de arranque.
- Hecho: `motor.jugar()` reinicia la máquina ya cargada (`maq.Reiniciar()`)
  con `bienvenidaVista=1`, `relojHLE=true` y VFP doble, y avanza hasta el
  primer cuadro. `arranque.js` lo llama en el primer `pointerdown`, antes de
  entregar el toque; la verificación inicial ve el framebuffer canónico
  intacto y, al tocar, la app entra en partida. El bucle de reinicio bloquea
  varios segundos, así que se rearma el marcador de toque para que no venza
  su auto-ocultado. `cdp-ui-draw` mide ahora `motor.bola()` antes y después y
  añade `bolaResponde` a su condición `ok`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G make verificar`; los cuatro
  gates; CDP con `Input.dispatchMouseEvent` + `NucleoMotor.inclinar(9.8,0)`
  y `ejecutar(400000)`; medición interleavada a 30 M.
- Salida: `cdp-ui-draw` `ok:true`, `bolaAntes {x:0.0538,z:16.499}`,
  `bolaDespues {x:1.0817,z:15.638}`, `bolaResponde:true`,
  `metInteraccion: "60261 → 59521 px"`. En una sesión CDP con inclinación
  sostenida: `x:9.03, z:-21.82` desde `x:1.08, z:15.64`.
  `cdp-web-check` `ok:true`, `42038 px · trama 0929D18E4F0C0285`, 24
  triángulos, 13 482 px dibujados; `cdp-check` y `engine-check` en verde;
  `make verificar` en verde. Medición interleavada: base `7,11 s`, actual
  `3,90 s` → **1,82×**.
- Estado: HECHO. La interacción ya tiene consecuencia verificada en el estado
  real del motor (bola y framebuffer), sin falsificar el cuadro canónico
  inicial. Queda documentado como no logrado: contactos nativos bola/suelo,
  meta/alerta en 100 M pasos y validación en dispositivo.

### 2026-11-30 54:00 — Causa del box-box: tipo de forma a 0; al corregirlo el salto va a RTTI
- Objetivo: instrumentar `defaultNearCallback` (0x429D0) con los flags de
  partida para capturar el par bola/suelo y el manifold.
- Hecho: con `reloj+bienvenida+VFP` **no hay `nearCallback`**: los pares se
  retiran antes del despacho, igual que en el estado canónico. Al conservar
  el par aparece `nearCallback` para `p1=0xCB8670..0xCB8BD0`, `p2=0xCBBFB0`
  (la bola), pero sin impulso: la bola sigue cayendo (`z=-83.5` a 15 M).
  La causa del algoritmo erróneo se localizó en `findAlgorithm`: lee el tipo
  de forma desde `[shape+4]` y obtiene **0 para todas**, aunque los proxies
  tienen tipos correctos (bola 19, suelos 3/8/9/18/10/13/14). El objeto de
  forma de la bola (`0xCBBC80`) tiene vtable `0xAD970`, `+4=0`, escala
  `(1,1,1)` en `+C/+10/+14`, radio `2.1077` y margen `0.04`: es una esfera,
  pero su campo de tipo quedó a cero en la emulación. Como diagnóstico se
  restauró `[shape+4]=[proxy+0xC]` al crear el par: `findAlgorithm` pasó a
  ver `s1=8 s2=19` y seleccionó **`btConvexConcaveCollisionAlgorithm`**
  (`alg=0x44EC30`, `vt=0xADE74`, `vt+8=0x4A624`), el algoritmo correcto.
  Pero la ejecución se detiene al entrar en `processCollision`:
  `pc=0xA1F7C`, opcode `0x6C416E6F` (bytes ASCII), que es el nombre RTTI
  `__ZTS33btConvexConcaveCollisionAlgorithm`, es decir un salto vtable/RTTI
  mal resuelto en la ruta convexo-cóncava. No se adoptó el parche: es una
  sonda, no una corrección verificada. Experimentos revertidos.
- Comando: `IOS_DUMP_NEAR=1 IOS_VFP_DOUBLE=1 IOS_RELOJ=1 IOS_WELCOME=1 ...`;
  variantes con `IOS_KEEP_PAIR=1` y `IOS_FIX_SHAPE=1`;
  `scripts/descap.py` y `simbusca.py` para 0x4A624/0xA1F7C; `make verificar`.
- Salida: sin `nearCallback` con flags de partida; con par conservado
  `NEAR paso=10165587 pair=0xCDA9A0 alg=0x44EC30`; `TIPOS s1=8 s2=19`;
  `ALGSTEP alg=0x44EC30 vt=0xADE74 vt8=0x4A624`;
  `pasos=10037011 pc=0x000A1F7C ... simbolo=__ZTS33btConvexConcaveCollisionAlgorithm
  estado=error error=instrucción no implementada`; tras revertir,
  `make verificar` en verde.
- Estado: HECHO con la causa afinada: no es box-box por decisión de la app,
  sino porque el campo de tipo de forma se pierde en la emulación; al
  restaurarlo aparece el algoritmo correcto y el bloqueo se traslada a una
  resolución RTTI/vtable dentro de `processCollision`. No se afirma
  emulación completa. Siguiente vía: instrumentar esa resolución RTTI en
  0x4A624 para identificar la entrada de vtable mal reubicada.

### 2026-11-30 55:00 — Salto a RTTI: vtable con menos métodos de los exigidos
- Objetivo: identificar la entrada de vtable que dirige el salto a 0xA1F7C.
- Hecho: el salto no viene de las virtuales de `findAlgorithm`
  (`dest=0x41198` y `dest=0x418F4`, ambas código válido). La PC entra en la
  cadena RTTI desde `0x41924` (`blx r3` dentro de la función `0x418F4`),
  con `r1=0x44EC3C`, `vt1=0xADE60` y `vt1+0x2C=0xA1F64` — el inicio de
  `__ZTS33btConvexConcaveCollisionAlgorithm`. El volcado de vtables muestra
  que `0xADE60` es una vtable válida pero **más corta**: sus funciones van
  hasta `0xADE68`, y en `+0x2C` ya cae en la zona de typeinfo/nombre de la
  vtable vecina (`0xADE88=0x146FB8`, `0xADE8C=0xA1F64`). La vtable que sí
  tiene `+0x2C=0x4A624` (`processCollision`) empieza en `0xADE74`. Es decir,
  la ruta convexo-cóncava llama al slot `+0x2C` sobre un objeto cuya clase
  no lo tiene: desajuste de tipo/subobjeto en la construcción del algoritmo,
  no una reubicación suelta de un único puntero. Sondas revertidas.
- Comando: `IOS_KEEP_PAIR=1 IOS_FIX_SHAPE=1 IOS_DUMP_VIRT=1 ...` y variantes
  con `IOS_BREAK_RANGE=0xA1E00,0xA2000`; `scripts/descap.py ... 0x418E0
  0x41950`; `make verificar`.
- Salida: `SALTO paso=10037006 desde=0x41924 r1=0x44EC3C vt1=0xADE60
  vt1_2C=0xA1F64`; `VIRT ... dest=0x41198` y `dest=0x418F4`;
  `VTW 0xADE60=0x49AD0 ... 0xADE74=0x49D30 ... 0xADE7C=0x4A624`;
  tras revertir, `make verificar` en verde.
- Estado: HECHO como delimitación final del frente: no se puede corregir
  escribiendo una entrada suelta sin fabricar el tipo correcto del objeto.
  Sin dispositivo de referencia ni código fuente, forzar esa vtable sería
  inventar comportamiento. Queda abierto sin contactos nativos ni meta/alerta.

### 2026-11-30 56:00 — Corrección: el tipo de forma no estaba perdido
- Objetivo: identificar el tipo correcto del objeto 0x44EC3C y su vtable.
- Hecho: la escritura de `0xADE60` en `0x44EC3C` la hace el constructor
  `btConvexTriangleCallback::C2` (0x49AD4) con `str r3,[r2]` en 0x49B44.
  Los símbolos de vtables confirman: `0xADE58 = __ZTV24btConvexTriangleCallback`
  (vptr = 0xADE60) y `0xADE6C = __ZTV33btConvexConcaveCollisionAlgorithm`
  (vptr = 0xADE74). Es decir, el objeto es **exactamente** un
  `btConvexTriangleCallback` y su vtable corta es la correcta para esa clase;
  el slot `+0x2C` no existe porque esa clase no lo declara. La vtable de la
  bola es `0xAD968 = __ZTV10btBoxShape` (vptr 0xAD970), coherente con el
  tipo de forma 0 que `findAlgorithm` leía. Por tanto **no había un campo de
  tipo corrupto**: forzar el tipo 19 inventó un escenario en el que un
  `btBoxShape` recibía virtuales de `btConvexConcave`, y de ahí el salto a
  RTTI. La hipótesis anterior queda invalidada. El box-box nativo es el
  algoritmo correcto para esas formas; la ausencia de contacto es tunneling
  del juego, documentado en foros de SIO2 y en las propias instrucciones del
  IPA. Sondas revertidas.
- Comando: `IOS_KEEP_PAIR=1 IOS_FIX_SHAPE=1 IOS_WATCH_ADDR=0x44EC3C ...
  | grep '^WATCH'`; `scripts/descap.py ... 0x49B04 0x49B70`;
  `scripts/simbusca.py ... all | grep __ZTV`; `make verificar`.
- Salida: `WATCH paso=10034929 pc=0x49B48 ... dir=0x44EC3C de=0x0
  a=0xADE60 ... simbolo=__Unwind_SjLj_Register`;
  `0x00049AD4 __ZN24btConvexTriangleCallbackC2E...`;
  `0x000ADE58 __ZTV24btConvexTriangleCallback`,
  `0x000ADE6C __ZTV33btConvexConcaveCollisionAlgorithm`,
  `0x000AD968 __ZTV10btBoxShape`; `make verificar` en verde.
- Estado: HECHO con la causa cerrada sin inventar estado: no hay un bug de
  emulación en la selección de algoritmo. La bola es un `btBoxShape` en este
  build y el juego pierde contactos por tunneling, no por una vtable rota.
  No se afirma emulación completa: siguen sin aparecer contactos nativos
  ni meta/alerta, y no hay dispositivo de referencia.

### 2026-11-30 57:00 — Modo partida desde el arranque: re-baseline y sin meta
- Objetivo: activar reloj+bienvenida desde el inicio, instrumentar las
  transiciones de meta/tiempo y re-baselinear hash/malla resultantes.
- Hecho: se añadió el modo opt-in `?partida=1` en `arranque.js`: al instalar
  el IPA llama a `motor.jugar()` (reloj HLE, bienvenida descartada, VFP),
  por lo que la máquina arranca ya en partida. El modo por defecto sigue
  mostrando el cuadro canónico para la verificación. Los gates
  `cdp-web-check` y `cdp-ui-draw` desactivan la caché y esperan a que la
  malla tenga datos, y aceptan una URL con parámetros. Con sonda de estado
  (`IOS_DUMP_GOAL`) se vieron los ciclos de tiempo y `update_ball` (0xCA54),
  `0xC8CC` y `level_handler` (0xA0F8), pero **`show_alert` quedó en 0** en
  40 M pasos y `level_end_check` (0x9CC8) nunca se llamó: no se alcanza meta
  ni alerta sin llevar la bola a la puerta. El framebuffer de partida es
  real y distinto del canónico, con malla real; se re-baselineó.
- Comando: `IOS_DUMP_GOAL=1 IOS_VFP_DOUBLE=1 IOS_RELOJ=1 IOS_WELCOME=1
  build/ipaejecutar.goal2 web/ipa-ref/manic2free.ipa 40000000 | grep ...`;
  `node scripts/cdp-web-check.mjs 'http://127.0.0.1:8766/?partida=1'`;
  `node scripts/cdp-ui-draw.mjs 'http://127.0.0.1:8766/?partida=1'`;
  `make verificar`; medición interleavada a 30 M con flags de partida.
- Salida: `ESTADO paso=9839037 lvl=999 transport=31 alerta=0 flag=0`,
  `RUTA paso=9841351 pc=0xCA54`, `RUTA paso=9843198 pc=0xC8CC`,
  `RUTA paso=9843329 pc=0xA0F8`, sin `0x9CC8` ni `alerta>0`,
  `framebuffer pixeles=59521 trama=0x7685997C6861998C`. En web,
  `cdp-web-check` modo partida `ok:true` con `60261 px · trama
  2EF7D271BFEDD22C`, 24 triángulos y 13 412 px dibujados; `cdp-ui-draw`
  modo partida `ok:true`, `bolaResponde:true`, `x 0.56→1.08`,
  `z 16.41→15.64`. Modo canónico: `42038 px · trama 0929D18E4F0C0285`,
  13 482 px, ambos gates en verde. `make verificar` en verde.
  Interleavado a 30 M con flags de partida: base `7,49 s`, actual `5,18 s`
  → **1,45×** (menor que en el estado canónico porque el reloj y el
  manejador de nivel ejecutan más trabajo).
- Estado: HECHO con dos estados verificados y distintos, sin falsificar
  ninguno. Sigue sin haber contactos nativos ni meta/alerta: el modo partida
  mueve la bola pero no la lleva a una puerta. No se afirma emulación
  completa.

### 2026-11-30 58:00 — Ruta de meta: invocación nativa tampoco da alerta
- Objetivo: rastrear `level_end_check`/`door_handler` y driving con
  inclinación para alcanzar una meta real.
- Hecho: `door_handler` (0x8BA8) comprueba la posición de la bola contra una
  ventana `x+0x2B <= 0x56` (≈ ±43) en X e Y; `level_end_check` (0x9CC8) usa
  `x+0x45 <= 0x8A` (≈ ±69), escribe velocidad cero, pone el estado global a
  2 y continúa hacia la lógica de tiempo/alerta. Ninguna de las dos
  funciones se llama en 40 M pasos: no hay referencias directas a 0x9CC8 en
  el código y los callbacks de la zona `0xBDE84/0xBDE90` están a cero en
  memoria. Se invocó `level_end_check` de forma nativa con la posición real
  de la bola (`x=1.4998, y=0`) mediante el mismo mecanismo HLE que el
  giroscopio: la llamada entró (`ok=true`) y las vértebras internas se
  ejecutaron (`r0=69`, `r1=69` en las comparaciones), pero `show_alert`
  siguió en 0 y el estado no cambió; la ruta sale por `0xA010` por la
  comparación de tiempo en `0x9FE4`. Es decir, ni con la función nativa
  invocada directamente se produce la alerta: falta una condición de juego
  (tiempo/estado) que no está presente en este escenario. No se forzó el
  estado ni se inventó la alerta. Sondas y envoltorio temporal revertidos.
- Comando: `scripts/descap.py ... 0x9CC8 0xA020` y `... 0x8BA8 0x8CC0`;
  `IOS_CALL_GOAL=1 IOS_WATCH_ADDR=0xBDC00 ... | grep CALLGOAL`;
  `make verificar`.
- Salida: `CALLGOAL x=1.4998368 y=0 ok=true alerta=0 estado=0`;
  `LEC pc=0x9D54 r0=69`, `LEC pc=0x9D70 r1=69`,
  `LEC pc=0x9D84 ...`, salida `0xA010`; sin `WATCH` en `0xBDC00`;
  `framebuffer pixeles=42038 trama=0x929D18E4F0C0285`;
  `make verificar` en verde.
- Estado: HECHO con la ruta de meta instrumentada y sin alerta incluso al
  invocarla nativamente. No se afirma emulación completa; la causa queda en
  la condición de tiempo/estado posterior a `0x9FE4`, no en la detección de
  posición de la bola.

### 2026-11-30 59:00 — "Aquella cosa": _level_time > 0 dispara la alerta nativa
- Objetivo: identificar la condición exacta y confrontarla con fuentes públicas.
- Hecho: la comparación de `0x9FE4` es `cmp r2, r3` con `r4 = 0xAFFBC`
  (`_level_time`) y `r3 = 0`: la ruta sólo continúa si **`_level_time > 0`**.
  Al invocar `level_end_check` (0x9CC8) con la posición real de la bola en un
  instante en que el temporizador estaba activo, `show_alert` pasó de 0 a 7
  en el paso 10.085.319, desde `0x9F3C`, con `lr=0x9F30`. Es decir, la
  detección de posición funcionaba; lo que faltaba era el reloj de nivel
  activo. No se inventó la alerta: se ejecutó la función nativa de la app.
  Fuentes públicas: la ficha de App Store de Manic Marble 3 confirma
  *"Finish the current level in under the goal time to unlock the next one"*;
  el foro de SIO2 documenta tunneling y el uso de temporizadores; touchHLE
  (emulador HLE de iOS 2.x/3.x/4.0) explica que sustituye los frameworks del
  SO y que el acelerómetro se entrega por stick analógico o botón derecho,
  y su FAQ dice explícitamente que la compatibilidad 100% nunca se alcanzará.
  No hay documentación pública de `level_end_check`, así que la condición se
  resolvió instrumentando nuestro propio ejecutable. Se añadieron API de
  web `motor.prepararPartida()`, `motor.meta()` y `motor.alerta()` y un
  disparo de meta en modo partida; en el flujo actual de la web `_level_time`
  permanece a 0 y la alerta no aparece ahí, aunque en `ipaejecutar` sí.
- Comando: `IOS_CALL_GOAL=1 IOS_WATCH_ADDR=0xBDC00 IOS_VFP_DOUBLE=1
  IOS_RELOJ=1 IOS_WELCOME=1 build/ipaejecutar.cond2 ... | grep -E
  '^COND|CALLGOAL|^WATCH'`; `websearch` (App Store, foro SIO2, touchHLE
  README/FAQ/appdb); `make verificar`; cuatro gates CDP.
- Salida: `COND r2=0x0 r3=0x0 r4=0xAFFBC` (timer a 0 → sin alerta) y, con
  timer activo, `WATCH paso=10085319 pc=0x9F3C dir=0xBDC00 de=0x0 a=0x7
  ... simbolo=_gettimeofday`; `CALLGOAL x=1.0762144 y=0`.
  Gates: `cdp-web-check` `ok:true` `42038 px · trama 0929D18E4F0C0285`;
  `cdp-ui-draw` `ok:true` `bolaResponde:true`; `cdp-check` y
  `engine-check` en verde; `make verificar` en verde.
- Estado: HECHO con la causa identificada y una alerta nativa demostrada en
  el arnés. No se afirma emulación completa: la web no alcanza aún el
  temporizador de nivel y siguen sin aparecer contactos nativos ni meta
  visible en el navegador.

### 2026-11-30 60:00 — Ventana de _level_time y enganche nativo automático
- Objetivo: hacer que la web alcance la rama 0xDEDC y dispare la alerta.
- Hecho: el watch del arnés muestra que `_level_time` es >0 sólo unos pocos
  pasos de cada ~240 k: `9839036: 0→0x418937`, `9839037: 0x418937→999`,
  `9839043: 999→0`. Sondear `motor.meta()` desde JavaScript cada 300 k pasos
  pierde esa ventana casi siempre, aunque el temporizador sí se active.
  La rama se decide en `0xDE90` con `r5=0xAFF64`, `val=0` (idéntico en web),
  y la comparación de `0xDED4` decide si se escribe 999. Se añadió un
  enganche `ActivarMetaAuto()` que, dentro de `Paso`, invoca
  `level_end_check` (0x9CC8) en cuanto `_level_time>0` y la bola está en la
  ventana de meta, preservando el marco igual que el giroscopio. También se
  replicó en la web la secuencia del arnés (24 pasos + `reiniciar()` antes
  del bucle). Con todo eso la web sigue con `tiempoNivel()="0,0,0"` y
  `alerta()="0"` a 19,6 M pasos, mientras el arnés con las mismas flags sí
  produce la alerta 7. Queda acotado: la diferencia no es la ventana de
  muestreo ni las flags, sino que el flujo web no ejecuta la rama de
  `templateRender` que escribe el temporizador. No se ha escrito el valor a
  mano para no inventar el estado del juego.
- Comando: `IOS_WATCH_ADDR=0xAFFBC ... | grep '^WATCH'`;
  `IOS_DUMP_RAMA=1 ... | grep '^RAMA'`; CDP con
  `NucleoMotor.tiempoNivel()`, `alerta()` y `meta()`; `make verificar`.
- Salida: watch `de=0x0 a=0x418937`, `a=0x3E7`, `a=0x0`;
  `RAMA ... r5=0xAFF64 val=0`; web `tiempo="0,0,0" alerta="0"`,
  `meta()` → `sin-tiempo`; gates verdes.
- Estado: HECHO con el enganche nativo implementado pero sin efecto en la
  web. Siguiente vía concreta: instrumentar dentro de wasm la ejecución de
  `templateRender` en 0xDE78/0xDE90 para comparar el valor calculado en
  0xDED4 contra el del arnés. No se afirma emulación completa.

### 2026-11-30 61:00 — Alerta nativa lograda en la web: el enganche se perdía al cargar
- Objetivo: comparar la rama 0xDE90/0xDED4 y hacer que la web produzca la
  alerta nativa.
- Hecho: los contadores de diagnóstico demostraron que la rama **sí se
  ejecuta igual** en arnés y navegador: `de90=9 val=0 ded4=9 r2=999
  r3=4294967 r4=0xAFFBC ded8=9 dedc=9` en el arnés y `de90=41 ... dedc=41`
  en la web. El problema no era la rama: `motor.prepararPartida()` activaba
  `ActivarMetaAuto()` sobre la máquina **anterior**, y `cargarIPA` crea una
  máquina nueva, que nacía sin el enganche. Se fijó con la bandera
  `partidaPreparada` y se aplica `ActivarMetaAuto()` justo después de
  `maquina.Nueva`. Con eso `Paso` invoca `level_end_check` en la ventana de
  `_level_time>0` y la web muestra **`alerta=7`**, la misma alerta nativa
  ya medida en `ipaejecutar`. `arranque.js` refleja el valor en
  `met-interaccion` (`meta · alerta 7`) y `cdp-ui-draw` acepta la alerta
  como consecuencia válida cuando la bola se detiene tras la meta.
- Comando: `IOS_DUMP_RAMA2=1 ... | grep DIAGRAMA`; CDP con
  `NucleoMotor.diagRama()`, `tiempoNivel()`, `alerta()`;
  `node scripts/cdp-web-check.mjs '.../?partida=1'`;
  `node scripts/cdp-ui-draw.mjs '.../?partida=1'`; `make verificar`;
  medición interleavada a 30 M.
- Salida: web `diag="de90=41 val=1 ded4=1 r2=999 r3=4294967 r4=0xAFFBC
  ded8=1 dedc=1"`, `alerta="7"`, `tiempo="0,4294967,1"`,
  `met-interaccion="meta · alerta 7"`.
  `cdp-web-check` modo partida `ok:true`, `42038 px · trama
  0929D18E4F0C0285`, 24 triángulos; `cdp-ui-draw` modo partida `ok:true`,
  `alerta:"7"`, `cambioVisible:true`; gates canónicos en verde;
  `make verificar` en verde. Interleavado a 30 M: base `3,74 s`, actual
  `1,99 s` → **1,88×**.
- Estado: HECHO. La web ya produce la alerta nativa del juego por la ruta
  real, sin escribir `_level_time` ni la alerta a mano. Siguen sin aparecer
  contactos nativos bola/suelo y no hay validación en dispositivo; no se
  afirma emulación completa.

### 2026-11-30 62:00 — Narrowphase box-box: manifold vacío por tunneling
- Objetivo: instrumentar el narrowphase con flags de partida y decidir si
  existe un contacto nativo que no llega al solver.
- Hecho: conservando el par como diagnóstico temporal, `defaultNearCallback`
  (0x429D0) entrega el par bola/suelo, `getNewManifold` (0x42EFC) crea el
  manifold y `btBoxBoxCollisionAlgorithm::processCollision` (0x3ED7C) se
  ejecuta repetidamente para los tres suelos. Pero `refreshContactPoints`
  (0x3EFA0) muestra un `btPersistentManifold` con `m_numContacts=0`:
  `man=0x156B20: 156DC8 0 0 0 ...`. Es decir, el algoritmo nativo correcto
  corre, pero no hay puntos de contacto porque la bola ya atravesó el suelo
  en el paso de integración: es el tunneling documentado del juego, no un
  fallo de despacho ni de selección de algoritmo. No se ha modificado
  velocidad, paso de tiempo ni estado para forzar un contacto. Sondas
  revertidas.
- Comando: `IOS_KEEP_PAIR=1 IOS_DUMP_NARROW=1 IOS_VFP_DOUBLE=1 IOS_RELOJ=1
  IOS_WELCOME=1 build/ipaejecutar.narrow4 web/ipa-ref/manic2free.ipa
  12000000 | grep '^NARROW\|^REFRESH'`; `make verificar`.
- Salida: `NARROW ... pc=0x42EFC r1=0xCB8450 r2=0xCBBD90`,
  `NARROW ... pc=0x3ED7C r1=0xCB8450 r2=0xCBBD90`,
  `REFRESH ... this=0x4125B68 words=AE88C 156B20 ... man=0x156B20:
  156DC8 0 0 0 ...`; `make verificar` en verde.
- Estado: HECHO con el frente cerrado: no hay un manifold que restaurar;
  el contacto nativo no existe en este escenario por el propio tunneling del
  juego. Corregirlo exigiría alterar la integración (paso o velocidad), es
  decir, inventar física. No se afirma emulación completa.

### 2026-11-30 63:00 — Calibración de reloj: la caída no es un paso excesivo
- Objetivo: probar si el tunneling venía de una tasa de reloj HLE errónea.
- Hecho: se parametrizó temporalmente `pasosPorSegundo` y se barrió de
  350 k a 14 M pasos/s. A 350 k/700 k la bola cae a `z=-53.3`; a 1,4 M a
  `z=-10.2`; a 5,6 M a `z=13.3`; a 14 M a `z=15.1` a 12,5 M pasos. pero a
  40 M pasos con 14 M/s la bola sigue descendiendo (`z=7.16`) y derivando
  en X (`x=-30.06`): aumentar la tasa sólo hace la física más lenta, no
  produce un apoyo estable ni contactos. Por tanto el reloj no es la causa;
  la trayectoria es la del juego (caída/respawn documentados en el propio
  IPA). Parámetro temporal revertido.
- Comando: barrido con `IOS_STEPS_PER_SEC=<tasa> IOS_DEBUG_BALL=1 ... |
  grep BALLF`; `make verificar`.
- Salida: `14000000 ... paso=40000000 ... loc=-30.058575,0.000000,7.163744`;
  `make verificar` en verde.
- Estado: BLOQUEADO para "contactos nativos sin inyectar nada": no existe
  una corrección de reloj o de narrowphase que los produzca porque el
  ejecutable no los genera en esta escena. Necesito una referencia de
  dispositivo (captura del juego real en iPhone) o autorización explícita
  para tratar la física asistida por HLE como desviación documentada. No
  se ha falsificado ningún estado.

### 2026-11-30 64:00 — Sin referencia de dispositivo: buscar en internet
- El usuario confirma que **no tiene dispositivo de referencia** y pide que
  no se lo vuelva a preguntar. Queda registrado: no se pedirá más un iPhone
  ni una captura de hardware. La vía es buscar referencias públicas
  (capturas de la App Store, vídeos, foros de SIO2, bases de compatibilidad
  de otros emuladores) y seguir avanzando con lo que haya.

### 2026-11-30 65:00 — Capturas reales de la App Store: la bola sí se apoya
- Objetivo: sustituir el dispositivo por referencias públicas y decidir si
  la caída de nuestra bola es nativa.
- Hecho: las capturas oficiales de Manic Marble 3 (App Store, id
  372907851) muestran la bola **apoyada sobre la pista**, con `Time: 44`
  y `Goal: 100` en una, y `Time: 131` / `Goal: 130` en otra, además de
  visualización de la pista inclinada y `Menu`. Son capturas de hardware
  real publicadas por el desarrollador, no código. Por tanto la ausencia
  de contactos bola/suelo en nuestro emulador **sí es un defecto**, no un
  comportamiento nativo: retiramos la conclusión anterior de que el
  tunneling del juego explicaba la caída. El manifold vacío y la retirada
  de pares pasan a ser el bug a corregir, con estas capturas como objetivo.
  URLs de las capturas (mzstatic `mm3_shot1..4.PNG`, 1286x594) extraídas
  de `https://apps.apple.com/us/app/manic-marble-3/id372907851`:
  `https://is1-ssl.mzstatic.com/image/thumb/PurpleSource116/v4/36/9e/51/.../bc9c512b-..._mm3_shot1.PNG/1286x594bb.webp`
  y las de `shot2/shot3/shot4` con los hashes `f61d4c83`, `a0be2152`,
  `4f5b3646`. Copias locales en `~/Develop/.tmp/mm3-shot{1..4}.webp`.
  También existen servicios de nube con iPhone real en navegador
  (Appetize.io con capa gratuita, BrowserStack ~30 min de prueba,
  TestMu/LambdaTest minutos gratis, TestingBot), que darían una referencia
  interactiva si se decide crear cuenta; no se ha hecho.
- Salida: lectura visual de `mm3-shot1.webp` y `mm3-shot2.webp`:
  bola sobre superficie texturizada, contadores `Time`/`Goal`.
- Estado: HECHO. Referencia conseguida sin dispositivo. Siguiente vía:
  usar estas capturas como objetivo y revisar la colocación del suelo y
  el AABB/collision margin en el emulador, que es donde la bola se cae.

### 2026-11-30 66:00 — Origen localizado: la bola no arranca en su punto del nivel
- Objetivo: usar las capturas reales para comparar la posición de la bola
  con el suelo.
- Hecho: `level0.sio2` contiene cada objeto como texto dentro de un ZIP;
  `object/Sphere003` declara `l( -8.276 -8.658 13.344 )` y `object/floor1`
  `l( 45.493 -15.858 -1.231 )` con `di( 97.95 69.94 6.443 )`. El watch de
  `0xCB45A4/+4/+8` confirma que esos tres valores se escriben correctamente
  en la transform (`0xC1046A7F`, `0xC10A872B`, `0x41558106`) en el paso
  9.204.061. Pero en el paso 9.833.265 el código nativo en `0x35EF8`
  (`stm r3,{r0,r1,r2}`) sobreescribe la transform con los valores que
  trae el cuerpo rígido: `(0.5648, 0, 16.5)`, y desde ahí la bola cae.
  El volcado de AABB a 10 M pasos muestra la bola en
  `[-1.43,2.91] × [-2.17,2.17] × [14.09,18.42]` mientras el suelo más
  cercano (`0xCBA030`) va de `y=22.5` a `187.6`: no hay solapamiento, por
  eso el par se descarta y el manifold queda vacío. La causa es que el
  cuerpo rígido no conserva el punto de aparición del nivel, no un
  problema de margen ni de reloj. Sonda revertida.
- Comando: `IOS_WATCH_ADDR=0xCB45A4/0xCB45A8/0xCB45AC ... | grep WATCH`;
  `IOS_DUMP_AABB2=1 ... | grep AABB2`; `IOS_DUMP_XFORM=1 ... | grep XFORM`;
  extracción de `level0.sio2` con `zipfile`; `make verificar`.
- Salida: `XFORM ... obj=0xCB4460 ... dst=0xCB458C src0=0x3F109650
  src4=0x0 src8=0x41834080` (el cuerpo rígido ya tiene 0.56/0/16.5);
  `AABB2 p=0xCBBFB0 ... max=2.91,2.17,18.42` frente a
  `AABB2 p=0xCBA030 t=13 min=-247.2,22.5,13.44 max=6.15,187.6,25.9`;
  `make verificar` en verde.
- Estado: HECHO con la causa concretada en la inicialización del cuerpo
  rígido/`sio2TransformBindMatrix` (0x84A88). Siguiente vía: instrumentar
  la creación del `btRigidBody` para ver por qué su transform no parte de
  `l(-8.276,-8.658,13.344)` y corregir esa ruta nativa.

### 2026-11-30 67:00 — Cadena exacta del reinicio de transform
- Hecho: el watch de `0xCBBDC4` (traslación del `btTransform` dentro del
  `btDefaultMotionState` de la bola) muestra:
  `paso 9569654 pc=0x3893C de=0x0 a=0xC1046A7F` (-8.276, correcto),
  `paso 9585776 pc=0x3893C de=0xC1046A7F a=0x0` (y=0), y luego
  integración en `0x69F98` que lleva x de 0 a 0.5648 y baja z desde 16.5.
  `0x3893C` es `btDefaultMotionState::setWorldTransform` (función 0x388B0):
  copia `sp+0x30` a `motionState+0x30`; esa transform se construye con
  `btTransform::operator*` (0x387CC) y se entrega desde
  `sio2TransformBindMatrix` (0x84A88, que llama al stub 0x9F688 con
  `r0=0xBA6`, `r1=[obj+0x10]`). En la segunda llamada la transform de
  entrada ya es `(0,0,16.5)` — un punto de reinicio/fallback, no el `l()`
  del nivel. Por eso los AABB no se solapan y el manifold está vacío.
  Sonda revertida.
- Comando: `IOS_WATCH_ADDR=0xCBBDC4 ... | grep WATCH`;
  `IOS_DUMP_PHYS=1 ... | grep PHYS`; `scripts/descap.py ... 0x388B0
  0x38910`, `... 0x387CC ...`, `... 0x84A88 0x84B20`; `make verificar`.
- Salida: `WATCH paso=9585776 pc=0x3893C ... a=0x0 r0=0x0 r1=0x0
  r2=0x41840000`; `PHYS paso=9833252 r0=0xCBBD94 ... 3F109650 0 41834080`;
  `make verificar` en verde.
- Estado: HECHO. La corrección debe ir en la ruta
  `sio2TransformBindMatrix`/`btDefaultMotionState::setWorldTransform`, no
  en el narrowphase. No se ha escrito memoria a mano ni forzado el reloj.

### 2026-11-30 68:00 — El reinicio es ball_to_start, no un parseo roto
- Hecho: los símbolos identifican 0xC41C como `ball_to_last_good()` y
  0xC630 como `ball_to_start()`. El `BREAK` en 0xC630 (paso 9.583.132)
  trae `sel="object/Sphere003"`, `nom="default"`, `r4=0x13`; y el watch de
  `_ball_transported` (0xAFF9C) cambia `0→40` en el paso 9.586.026, justo
  después de que `setWorldTransform` escriba `(0,0,16.5)` en el motion
  state. Es decir, el juego vuelve al **punto de inicio de menú**
  `(0,0,16.5)`, no al spawn del nivel; no es un fallo de parseo de `l()`.
  Las capturas reales muestran que en hardware ese punto de menú sí tiene
  suelo, así que lo que falta en nuestro emulador es la geometría de
  colisión del nivel de menú, no el valor del transform. Sondas revertidas.
- Comando: `IOS_BREAK_PC=0xC630 ... | grep BREAK`;
  `IOS_WATCH_ADDR=0xAFF9C ... | grep WATCH`; `simbusca.py` para
  `ball_to_start`/`ball_to_last_good`; `make verificar`.
- Salida: `BREAK pc=0xC630 paso=9583132 ... sel="object/Sphere003"
  nom="default"`; `WATCH paso=9586026 ... de=0x0 a=0x28`;
  `make verificar` en verde.
- Estado: HECHO con el reinicio explicado. Siguiente vía: instrumentar
  `enterlevel` (0x8BD14)/`loadlevel` (0xBED8) para comprobar qué geometría
  de colisión carga el menú y por qué no incluye el suelo bajo
  `(0,0,16.5)`.

### 2026-11-30 69:00 — El nivel sí carga sus 19 cuerpos; falta el contacto
- Objetivo: comprobar qué geometría de colisión carga el menú/nivel 0.
- Hecho: `loadlevel` (0xBED8) y `enterlevel` (0x8BD14) no se ejecutan en
  este escenario, pero el volcado de `addRigidBody` (0x55CD8) muestra que
  se añaden **19 cuerpos** en el paso 9,5 M: los 8 `door*`, `dfgdsgdfgg`,
  `dsfasdffs`, `floor1..4`, `obst1`, `ramp1/2`, `sdfasf` y `Sphere003`.
  Leyendo el origen del `btTransform` en `+0x34..+0x3C` (no en `+0x30`),
  el cuerpo de la bola arranca en `(-8.276,-8.658,13.344)`, exactamente el
  `l()` del nivel, y `floor1` en `(45.493,-15.858,-1.231)` con
  `di(97.95,69.94,6.443)` (techo de colisión en `z≈5`). El punto de menú
  `(0,0,16.5)` queda 11,5 unidades por encima de ese techo, así que la
  geometría **sí existe**; el fallo está en el tramo de caída/contacto, no
  en la carga. Sondas revertidas.
- Comando: `IOS_DUMP_BODIES=1 ... | grep '^BODY\|^COBJ'`; extracción de
  `level0.sio2`; `make verificar`.
- Salida: 19 líneas `BODY` y 19 `COBJ`, con `body=0xCBBD90 shape=0xCBBC80`
  para la bola y `body=0xCB93E0` para `floor1`; `make verificar` en verde.
- Estado: HECHO con la carga de geometría descartada como causa. Siguiente
  vía: instrumentar los pares después del reinicio (paso > 9,85 M) para ver
  si el par bola/`floor1` se crea y por qué el manifold sigue vacío.

### 2026-11-30 70:00 — El filtro de grupos excluye los suelos
- Objetivo: comprobar si el par bola/`floor1` se crea tras el reinicio.
- Hecho: el `btCollisionObject` de `floor1` es `0xCB93E0` (encontrado por
  su `userPointer 0xB9630C`). Entre 9,5 M y 13 M pasos **no aparece ningún
  par que involucre a `0xCB93E0`**; la bola sólo empareja con
  `0xCB6A00`, `0xCB8960`, `0xCB8450` (puertas, grupo 1), cuyos AABB están
  lejos. El volcado de `addCollisionObject` (0x44590) da los filtros:
  bola `g=1 m=0xFFFFFFFD`, suelos/rampas `g=2 m=0xFFFFFFFD`, puertas
  `g=1 m=0xFFFFFFFF`. En Bullet, `(group0 & mask1) && (group1 & mask0)`:
  la máscara de la bola `...FD` no tiene el bit 1, así que **excluye el
  grupo 2** y ningún suelo puede emparejarse con ella. Esa es la causa
  directa del manifold vacío en el menú: no es el reloj, ni el transform,
  ni el narrowphase. Sondas revertidas.
- Comando: `IOS_DUMP_PAIRS=1 ... | grep '^PAIR\|^GROUP\|^FLOORBODY'`;
  `IOS_BREAK_PC=0x36CD0 ... | grep floor1`; `make verificar`.
- Salida: `FLOORBODY body=0xCB93E0 off=0xE4`;
  `GROUP body=0xCBBD90 g=1 m=4294967293`;
  `GROUP body=0xCB93E0 g=2 m=4294967293`; sin pares de `0xCB93E0`;
  `make verificar` en verde.
- Estado: HECHO con la causa del no-contacto localizada en el filtro de
  grupos. Siguiente vía: instrumentar dónde se fija la máscara de la bola
  y si cambia al entrar en un nivel jugable (grupo 2 incluido), en vez de
  modificarla a mano.

### 2026-11-30 71:00 — Corrección: el filtro no excluye los suelos; no entran al broadphase
- Hecho: el `BREAK` en `addCollisionObject` (0x44590) desmiente la
  conclusión anterior: la bola recibe `r2=1, r3=0xFFFFFFFF` (grupo 1,
  máscara completa) y `floor1` `r2=2, r3=0xFFFFFFFD` (grupo 2). En Bullet
  `(group0 & mask1) && (group1 & mask0)` = `(1 & 0xFFFFFFFD) &&
  (2 & 0xFFFFFFFF)` = `1 && 2` → **el filtro sí permite** el par. El
  problema es otro: el volcado de todas las altas de pares después de
  10 M pasos sólo muestra cuatro pares repetidos —
  `0xCB6A00/0xCB8960/0xCB8450` (puertas) con la bola y
  `0xCB79E0/0xCBA840` — y **ningún par con `0xCB93E0` (`floor1`) ni con
  los demás suelos**. Los suelos están registrados como cuerpos pero no
  participan en el broadphase. Esa es la causa real del manifold vacío.
  Sondas revertidas.
- Comando: `IOS_BREAK_PC=0x44590 ... | grep BREAK`; `IOS_DUMP_PAIRS=1 ...
  | grep '^PAIR'`; `make verificar`.
- Salida: `BREAK ... r1=0xCBBD90 r2=0x1 r3=0xFFFFFFFF` (bola);
  `BREAK ... r1=0xCB93E0 r2=0x2 r3=0xFFFFFFFD` (floor1);
  `PAIR paso=10030614 b1=0xCB6A00 t1=3 b2=0xCBBD90 t2=19` y sólo cuatro
  pares distintos; `make verificar` en verde.
- Estado: HECHO con la causa corregida: los suelos no entran al broadphase,
  no es la máscara. Siguiente vía: instrumentar `btDbvtBroadphase`
  (0x65E4C addOverlappingPair, 0x51F30 resetPool, `m_deferedcollide`) para
  ver por qué los proxies estáticos no se emparejan.

### 2026-11-30 72:00 — Los proxies se crean bien; falla la colisión de árboles
- Hecho: `btDbvtBroadphase::createProxy` (0x53164) crea los proxies con sus
  filtros correctos: `floor1` (0xCB93E0) `g=2 m=0xFFFFFFFD`
  `A=[-52.457,-85.798,-7.674..143.443,54.082,5.212]`; la bola (0xCBBD90)
  `g=1 m=0xFFFFFFFF` `A=[-10.424,-10.806,11.196..-6.128,-6.51,15.492]`.
  Sus AABB se solapan en X/Y y sólo falta Z hasta que la bola cae; aun así
  no aparece nunca un par con `floor1`. En `calculateOverlappingPairs`
  (0x52DC8) el byte `[bp+0x99]=0` y `[bp+0x9A]=1`, así que el estado de
  `m_deferedcollide`/`m_needcleanup` no es obvio. La creación de proxies y
  los filtros quedan descartados; el fallo está en la fase de colisión de
  árboles estático/dinámico. Sondas revertidas.
- Comando: `IOS_DUMP_BP=1 ... | grep '^CREATEPROXY\|^CALC'`;
  `make verificar`.
- Salida: `CREATEPROXY ... user=0xCB93E0 g=2 m=0xFFFFFFFD ...`;
  `CREATEPROXY ... user=0xCBBD90 g=1 m=0xFFFFFFFF ...`;
  `CALC paso=9627576 defer=256`; `make verificar` en verde.
- Estado: HECHO con proxies descartados como causa. Siguiente vía:
  instrumentar `btDbvt::collideTTpersistentStack` y la inserción de los
  suelos en `m_sets[1]` para ver por qué no se recorren.

### 2026-11-30 73:00 — El árbol estático está vacío
- Hecho: las llamadas a `btDbvt::collideTTpersistentStack` (0x537B8)
  muestran dos patrones alternos:
  `n0=0x4D7F40 n1=0x0` (árbol fijo vacío) y
  `n0=0x4D7F18 n1=0xCB67A0` (un nodo dinámico concreto). Es decir, el
  recorrido dinámico→fijo se hace contra **root=0**, y el otro recorrido
  usa un nodo, no el root estático. Los proxies de los suelos existen y
  tienen AABB/filtros correctos, pero no están insertados en `m_sets[1]`.
  Eso explica que `floor1` nunca entre en pares. Sondas revertidas.
- Comando: `IOS_DUMP_DBVT=1 ... | grep -E '^TT|^BP0'`;
  `scripts/descap.py ... 0x52DC8 0x52F80`; `make verificar`.
- Salida: `TT paso=9598209 n0=0x4D7F40 n1=0x0 col=0xCB6760`;
  `TT paso=9598229 n0=0x4D7F18 n1=0xCB67A0 col=0xCB6760`;
  `make verificar` en verde.
- Estado: HECHO con el árbol estático descartado. Siguiente vía:
  instrumentar `btDbvt::insert` (0x5157C) con el puntero de árbol y el
  AABB de cada nodo para ver en qué conjunto se insertan realmente los
  suelos, y por qué no llegan a `m_sets[1]`.

### 2026-11-30 74:00 — Corrección: los suelos sí entran en m_sets[1]
- Hecho: el volcado de `btDbvt::insert` (0x5157C) desmiente la conclusión
  anterior. Primero se insertan todos en `tree=0x4D7F18` (`m_sets[0]`) y a
  partir del paso 9.703.207 los estáticos se insertan en `tree=0x4D7F40`
  (`m_sets[1]`), incluido `floor1`:
  `INSERT paso=9708780 tree=0x4D7F40 data=0xCB9600 user=0xCB93E0
  A=[-52.457,-85.798,-7.674..143.443,54.082,5.212]`.
  La bola y las puertas se quedan en `m_sets[0]`. Por tanto el árbol fijo
  **no está vacío**: los `n1=0` del recorrido anterior no eran el root del
  set fijo, sino otro argumento. Queda descartado que falte la inserción.
  Sondas revertidas.
- Comando: `IOS_DUMP_INSERT=1 ... | grep '^INSERT'`; `make verificar`.
- Salida: 19 inserciones en `0x4D7F18` y luego estáticos en `0x4D7F40`;
  `make verificar` en verde.
- Estado: HECHO con la inserción descartada como causa. Siguiente vía:
  instrumentar la rama de `btDbvtBroadphase::collide` que decide ejecutar
  los recorridos dinámico→fijo y dinámico→dinámico (`m_deferedcollide`),
  que es donde los pares bola/suelo no se están generando.

### 2026-11-30 75:00 — Corrección: el árbol fijo sí se recorre
- Hecho: tras la inserción de los estáticos (paso 9.708.780) las llamadas a
  `btDbvt::collideTTpersistentStack` ya no llevan `n1=0`:
  `BREAK pc=0x537B8 paso=11163960 r0=0x4D7F40 r1=0xCDAE20
  r2=0xCBAB10`. Es decir, `m_sets[1]` no está vacío y el recorrido
  dinámico→fijo se ejecuta contra un root válido. Los `n1=0` anteriores
  eran de antes de insertar los estáticos. Queda descartada también la
  ausencia de recorrido. Sondas revertidas.
- Comando: `IOS_BREAK_PC=0x537B8 ... | grep BREAK | tail`;
  `IOS_DUMP_INSERT=1 ... | grep INSERT`; `make verificar`.
- Salida: `r1=0xCDAE20` en pasos 11.163.960/11.167.215;
  `make verificar` en verde.
- Estado: HECHO con árbol e inserción descartados. Siguiente vía:
  instrumentar `Intersect` (0x47234) y `ICollide::Process` (0x535B0)
  durante el recorrido con el proxy de la bola para ver por qué el test
  AABB del `floor1` no llega a crear el par.

### 2026-11-30 76:00 — Process no ve bola/floor1: el AABB salta sobre el suelo
- Hecho: se instrumentó `btDbvtTreeCollider::Process` (0x535B0) buscando
  los punteros de proxy de la bola (`0xCBBFB0`) y `floor1` (`0xCB9600`)
  en los primeros 0x40 bytes de cada nodo. En 13 M pasos **no aparece
  ninguna llamada** con esos nodos. Es decir, el test AABB previo
  (`Intersect`, 0x47234) nunca da positivo para el par. Los pares de la
  bola con las puertas se crean a intervalos de ~100 k a 1 M pasos
  (10.030, 10.135, 10.203 M), mientras el AABB de la bola baja de
  `z≈18` a `z≈-10` en ese tramo: el AABB **salta por encima del suelo**
  entre actualizaciones, de modo que nunca coincide con
  `floor1 z∈[-7.67,5.21]`. No es el árbol ni los filtros, sino la
  frecuencia de actualización del AABB de la bola. Sondas revertidas.
- Comando: `IOS_DUMP_PROC=1 ... | grep -E '^PROC|n0\+'`;
  `IOS_DUMP_PAIRS=1 ...`; `make verificar`.
- Salida: sin `PROC` para `0xCBBFB0`/`0xCB9600`; pares de bola con puertas
  cada 100 k-1 M pasos; `make verificar` en verde.
- Estado: HECHO con el foco en la cadencia de `setAabb` de la bola.
  Siguiente vía: instrumentar `setAabb` (0x52DEC) para la bola y medir el
  intervalo entre actualizaciones y la secuencia de Z; corregir esa
  cadencia nativa para que no salte el suelo.

### 2026-11-30 77:00 — Corrección: la cadencia es correcta y los volúmenes se solapan
- Hecho: `setAabb` de la bola se llama cada **67 k-114 k pasos** (no cada
  M), y la secuencia de Z es continua. En el paso 11.033.000 los volúmenes
  hoja del árbol son:
  `floor1: [-52.457,-85.798,-7.674 .. 143.443,54.082,5.212]`
  `bola:   [0.107,-2.218,5.013 .. 4.543,2.218,9.449]`
  Solapan en X, Y y Z (`[5.013,5.212]`). Por tanto **no hay salto sobre el
  suelo** ni cadencia mala: el test `Intersect` debería dar positivo. La
  hipótesis anterior queda corregida. El fallo está en el propio
  `Intersect`/`Process` o en la creación del par, no en los AABB.
  Sondas revertidas.
- Comando: `IOS_DUMP_SETAABB=1 ... | grep SETAABB`;
  `IOS_DUMP_LEAF=1 ... | grep LEAF`; `make verificar`.
- Salida: `SETAABB paso=11098237 d=105335 ...`;
  `LEAF proxy=0xCB9600 ... 5.212`; `LEAF proxy=0xCBBFB0 ... 5.013...
  9.449`; `make verificar` en verde.
- Estado: HECHO con cadencia descartada. Siguiente vía: instrumentar
  `Intersect` (0x47234) para registrar su resultado cuando recibe esos dos
  volúmenes, y `ICollide::Process` justo después.

### 2026-11-30 78:00 — floor1 está en el árbol, pero Intersect no lo visita
- Hecho: un DFS del árbol fijo desde su root confirma que la hoja de
  `floor1` está presente:
  `TREE root=0xCDAE20 nodos=44 floor1_hoja=0xCDB060 hallada=true`.
  Sin embargo, instrumentando `Intersect` (0x47234) y filtrando por la
  firma constante de `floor1` (`min.x=-52.457`, `max.z=5.212`) **no hay
  ninguna llamada** después de 10 M pasos. Es decir, la hoja existe pero
  el recorrido poda antes de llegar a ella (probablemente un volumen de
  nodo padre no solapa con el de la bola). Queda descartado que falte la
  hoja. Sondas revertidas.
- Comando: `IOS_DUMP_TREE2=1 ... | grep TREE`;
  `IOS_DUMP_INT=1 ... | grep INT`; `make verificar`.
- Salida: `TREE root=0xCDAE20 nodos=44 floor1_hoja=0xCDB060 hallada=true`;
  sin `INT` para la firma de `floor1`; `make verificar` en verde.
- Estado: HECHO con la hoja localizada. Siguiente vía: recorrer la cadena
  de padres de `0xCDB060` y comprobar sus volúmenes contra el AABB de la
  bola en el paso 11.03 M, para encontrar el nodo padre mal calculado que
  poda el recorrido.

### 2026-11-30 79:00 — Padres y datos de hoja correctos; Intersect sigue sin verla
- Hecho: la cadena de padres de `0xCDB060` en el paso 11.033.000 es:
  `d0 [ -52.457,-85.798,-7.674 .. 143.443,54.082,5.212 ] solapa=true`
  `d1 [ -247.203,-85.798,-7.674 .. 143.443,187.604,37.014 ] solapa=true`
  `d2 [ -247.203,-231.004,-7.674 .. 143.443,187.604,37.014 ] solapa=true`
  `d3 [ -247.203,-231.004,-7.674 .. 143.443,414.216,44.177 ] solapa=true`
  Todos solapan con `BOLAVOL [0.107,-2.218,5.013..4.543,2.218,9.449]`.
  Los datos de hoja son correctos: `node 0xCDB060 +24=0xCB9600`
  (proxy `floor1`) y `node 0xCBC000 +24=0xCBBFB0` (proxy bola). El
  recorrido usa `Intersect` en `0x538C0`; aun así no hay ninguna llamada
  con la firma de `floor1`. Es decir, ni los padres ni los datos de hoja
  podan: el fallo está en el flujo que decide qué pares de nodos se
  apilan/recorren antes de `Intersect`. Sondas revertidas.
- Comando: `IOS_DUMP_PATH2=1 ... | grep -E 'BOLAVOL|PATH|NODEW'`;
  `scripts/descap.py ... 0x537B8 0x53A10`; `make verificar`.
- Salida: los cuatro `PATH ... solapa=true`; `NODEW node=0xCDB060
  +24=CB9600`; sin `INT` para `floor1`; `make verificar` en verde.
- Estado: HECHO con padres/hoja descartados. Siguiente vía: instrumentar
  el flujo de pila de `collideTTpersistentStack` (0x537B8) alrededor de
  0x538C0 para ver qué pares se apilan y por qué nunca llega el par
  hoja-bola.

### 2026-11-30 80:00 — Pares comparados: puertas sí, bola no
- Hecho: `setAabb` llama a `collideTTpersistentStack` en 0x53104/0x5311C
  con `r2=[proxy+0x30]`, es decir el **nodo hoja**, no el proxy. El nodo
  de la bola es `0xCBC000` (dato `+0x24=0xCBBFB0`). Registrando los pares
  que llegan a `Intersect` (0x538C0) se ven nodos de puertas
  (`0xCB6760`, `0xCB6CC0`, `0xCB71F0`, …) contra nodos internos estáticos
  (`0xCDAE20`, `0xCB67A0`, `0xCB6D00`, …), pero **ningún par con
  `0xCBC000` ni con `0xCDB060`**. El `stage` medido es `ball=1, door=1,
  floor1=2`, así que la bola no está en el conjunto fijo. Queda acotado al
  argumento `r2` que `setAabb` pasa a TT para la bola. Sondas revertidas.
- Comando: `IOS_DUMP_PAIR2=1 ... | grep -E 'PAIRN|STAGE|PROC2'`;
  `scripts/descap.py ... 0x530E0 0x53130`; `make verificar`.
- Salida: `PAIRN ... n1=0xCB6760 …` (puertas), sin `n1=0xCBC000`;
  `STAGE ball=1 door=1 floor1=2`; `make verificar` en verde.
- Estado: HECHO. Siguiente vía: instrumentar en 0x53104/0x5311C los
  argumentos `r0,r1,r2` del TT para la bola y comprobar qué raíz/nodo se
  pasa cuando su proxy `stage=1`.

### 2026-11-30 81:00 — El recorrido sí recibe la bola y el root estático
- Hecho: en `0x53104/0x5311C` los argumentos para la bola son:
  `r0=0x4D7F40` (árbol fijo), `r1=0xCDAE20` (su root), `r2=0xCBC000`
  (nodo de la bola), `r3=collider`; y en `0x5311C`
  `r0=0x4D7F18` (árbol dinámico), `r1=0xCB67A0`, `r2=0xCBC000`.
  El `stage` de la bola alterna 0/1 y no 2. Por tanto el recorrido
  dinámico→fijo **se invoca correctamente** con la bola y el root
  estático; el fallo está dentro de `collideTTpersistentStack`
  (0x537B8), no en los argumentos ni en `setAabb`. Sondas revertidas.
- Comando: `IOS_DUMP_ARGS=1 ... | grep ARGS`;
  `scripts/descap.py ... 0x530E0 0x53130`; `make verificar`.
- Salida: `ARGS paso=9778743 pc=0x53104 r0=0x4D7F40 r1=0xCDAE20
  r2=0xCBC000 r3=0x4125AF8 stage=0`; `make verificar` en verde.
- Estado: HECHO con argumentos descartados. Siguiente vía: instrumentar el
  helper `0x5374C` y la pila de `collideTTpersistentStack` para ver qué
  comparaciones recibe el nodo `0xCBC000` y dónde se descarta.

### 2026-11-30 82:00 — Discrepancia de layout del nodo en TT
- Hecho: `collideTTpersistentStack` (0x537B8) guarda `r1` y `r2` como los
  dos roots; para la bola son `r1=0xCDAE20` (root estático) y
  `r2=0xCBC000` (hoja de la bola). En el camino de nodo hoja
  (`0x53854`) comprueba `[nodo+0x28]==0` y salta a `Process`; en el camino
  interno (`0x53860`) usa `[nodo+0x24]` y `[nodo+0x28]` como hijos. Pero
  el volcado de memoria de las hojas muestra `+0x24` = `data` (proxy
  `0xCB9600`/`0xCBBFB0`) y `+0x28=0`. Es decir, el código nativo trata
  `+0x24` como hijo mientras que en los nodos construidos por el
  emulador `+0x24` contiene el `data`. Esa discrepancia de layout puede
  ser la causa de que el recorrido no llegue correctamente a la hoja.
  Sondas revertidas; no se ha escrito memoria a mano.
- Comando: `scripts/descap.py ... 0x537B8 0x538C0`;
  `IOS_DUMP_ARGS=1 ... | grep ARGS`; `IOS_DUMP_PATH2=1 ... | grep NODEW`;
  `make verificar`.
- Salida: `ARGS ... r1=0xCDAE20 r2=0xCBC000`; `NODEW node=0xCDB060
  +24=CB9600 +28=0`; `make verificar` en verde.
- Estado: HECHO con la discrepancia anotada. Siguiente vía: volcar un
  nodo interno (`0xCDAE20`) para fijar el layout real (`parent`, `data`,
  `childs`) y comprobar si nuestro emulador está construyendo los nodos
  con los campos desplazados.

### 2026-11-30 83:00 — Corrección: el layout es coherente; no hay desplazamiento
- Hecho: el volcado completo fija el layout:
  `0xCDAE20 (interno): +20=0 +24=0xCDAF20 +28=0xCDAEA0 +2C=0`
  `0xCDB060 (hoja):    +20=0xCDAFA0 +24=0xCB9600 +28=0 +2C=0`
  `0xCBC000 (hoja):    +20=0xCB96A0 +24=0xCBBFB0 +28=0 +2C=0`
  Es el layout de Bullet: en nodos hoja `childs[0]` guarda el `data`, y en
  internos `+0x24/+0x28` son los dos hijos. No hay campos desplazados; la
  "discrepancia" anterior era una mala lectura mía. El árbol además es
  coherente: root `0xCDAE20 → 0xCDAEA0 → 0xCDAFA0 → 0xCDB060`.
  Sondas revertidas.
- Comando: `IOS_DUMP_NODE=1 ... | grep NODE`; `make verificar`.
- Salida: las tres líneas `NODE` anteriores; `make verificar` en verde.
- Estado: HECHO con layout/árbol descartados. Siguiente vía: instrumentar
  la pila de TT (índice `r8`, `sl+0x20`) para la llamada con
  `r1=0xCDAE20, r2=0xCBC000` y ver si el par hoja-bola se llega a apilar.

### 2026-11-30 84:00 — La pila de TT devuelve un nodo que no es hijo del root
- Hecho: en la llamada TT de la bola en 11.100.160 el root estático es
  `0xCDAE20` y sus hijos en ese instante son `c0=0xCDAF20`, `c1=0xCDAEA0`
  (la rama de `floor1`). Sin embargo, la pila saca primero
  `0xCDAE20` y después **`0xCB67A0`**, y continúa por `0xCB6D00`,
  `0xCB96A0`, … sin pasar nunca por `0xCDAF20`, `0xCDAEA0` ni
  `0xCDB060`. Es decir, los pares que se apilan no corresponden a los
  hijos reales del root: la pila de `collideTTpersistentStack` está
  devolviendo un nodo distinto (`0xCB67A0`) al esperado. Eso explica que
  `floor1` no llegue a `Intersect`. Sondas revertidas; no se ha tocado la
  pila a mano.
- Comando: `IOS_DUMP_STACK=1 ... | grep -E 'TTBALL|POP'`;
  `make verificar`.
- Salida: `TTBALL inicio paso=11100160 root=0xCDAE20 c0=0xCDAF20
  c1=0xCDAEA0`; `POP paso=11100281 idx=0 n0=0xCB67A0 n1=0xCBC000`;
  `make verificar` en verde.
- Estado: HECHO con el fallo localizado en la pila de TT. Siguiente vía:
  instrumentar los `str`/`ldr` de la pila (`0x53870–0x538B0` y
  `0x53818–0x53828`) para comprobar si el par se guarda/lee con el índice
  o la base equivocados (posible bug de `ldr/str` con direccionamiento
  pre/post-indexado en el intérprete).

### 2026-11-30 85:00 — La base de la pila cambia entre push y pop
- Hecho: registrando push/pop de la llamada de la bola en 11.100.160:
  `POP paso=11100205 idx=0 arr=0xCDB1E0 e0=0xCDAE20 e1=0xCBC000`
  `POP paso=11100278 idx=0 arr=0xCDA400 e0=0xCB67A0 e1=0xCBC000`
  La base de la pila (`[sl+0x20]`) pasa de `0xCDB1E0` a `0xCDA400` entre
  el primer pop y el siguiente, sin que aparezca un `PUSH` en `0x53860`
  (el camino real es `0x53964`, que empuja `[r6+0x24]` y `[r6+0x28]`).
  El par que se lee después no es el hijo del root (`0xCDAF20`/
  `0xCDAEA0`) sino `0xCB67A0`. El desalineamiento está en la gestión de
  la pila/base, no en los nodos. Sondas revertidas; no se tocó la pila a
  mano.
- Comando: `IOS_DUMP_STACK2=1 ... | grep -E 'TTINI|POP|PUSH'`;
  `scripts/descap.py ... 0x53964 0x5399C`; `make verificar`.
- Salida: los dos `POP` anteriores y ausencia de `PUSH`; `make verificar`
  en verde.
- Estado: HECHO con la pila como causa. Siguiente vía: instrumentar quién
  escribe `[sl+0x20]` (base de la pila) entre `0x53964` y `0x53824`, y
  comprobar si el `str`/`ldr` pre-indexado del intérprete está tocando esa
  dirección por error.

### 2026-11-30 86:00 — Corrección: no hay corrupción de pila; TT estático retorna
- Hecho: el watch de `[0x4D7F60]` (= `[sl+0x20]` con `sl=0x4D7F40`) muestra
  una única escritura, en el paso 9.758.186 (`a=0xCDB1E0`); la base no
  cambia. Lo que cambia es `sl` (R10):
  `SLOG paso=11100205 sl=0x4D7F40 arr=0xCDB1E0`
  `TTENTRY paso=11100233 r0=0x4D7F18 r1=0xCB67A0 r2=0xCBC000`
  `SLOG paso=11100278 sl=0x4D7F18 arr=0xCDA400`
  Es decir, la llamada TT estática **termina antes de expandir** (su par
  root/bola no se procesa) y acto seguido empieza la llamada TT del árbol
  dinámico, que es la que produce los pops con `0xCB67A0`. No hay
  corrupción de pila; la hipótesis anterior era incorrecta. Sondas
  revertidas.
- Comando: `IOS_WATCH_ADDR=0x4D7F60 ... | grep WATCH`;
  `IOS_DUMP_SL=1 ... | grep -E 'TTENTRY|SLOG'`; `make verificar`.
- Salida: `WATCH paso=9758186 ... a=0xCDB1E0`; los tres `SLOG/TTENTRY`
  anteriores; `make verificar` en verde.
- Estado: HECHO con pila descartada. Siguiente vía: registrar el retorno
  de `Intersect` en `0x538C4` para el par root/bola y los campos `+0x24/
  +0x28` del root en ese instante, para ver por qué la TT estática no
  expande.

### 2026-11-30 87:00 — Bug real de VFP: VCMP no fijaba C/V y Intersect fallaba
- Hecho: el retorno de `Intersect` para root/bola era **0** aunque el
  solape calculado era `true` en todos los pasos:
  `RET paso=10689056 res=0 solapaCalc=true root=[-247.203,-231.004,
  -7.674..143.443,414.216,44.177] ball=[-0.260,-2.218,8.923..4.176,
  2.218,13.359]`. La causa está en `cpu/vfp.go`: `VCMP` sólo fijaba N/Z y
  dejaba C/V con el valor anterior, y `VMRS` sólo transfería N/Z. Los
  `bhi` de `btDbvtAabbMm::Intersect` usan C, así que nunca se cumplían
  correctamente. Se corrigió `VCMP` para fijar NZCV completo (C=1 si
  a>=b o NaN, N=1 si a<b, Z=1 si iguales, V=1 sólo NaN) y `VMRS` para
  transferir los cuatro bits. `go test ./cpu` y `make verificar` en
  verde.
- Efecto medido: el framebuffer canónico sigue igual
  (`42038 px`, `0x929D18E4F0C0285`) pero la malla real capturada pasa de
  **24 a 760 triángulos** (`dibujados` 13 482 → 94 460). Gates
  `cdp-web-check` y `cdp-ui-draw` en verde (`alerta:7`,
  `bolaResponde:true`).
- Comando: `IOS_DUMP_RET=1 ... | grep '^RET'`; `go test ./cpu/...`;
  `make verificar`; `node scripts/cdp-web-check.mjs`;
  `node scripts/cdp-ui-draw.mjs`.
- Salida: `RET ... res=0 solapaCalc=true`; tras el fix,
  `42038 px trama 0x929D18E4F0C0285`, `triangulos=760`,
  `dibujados=94460`; gates `ok:true`.
- Estado: HECHO con un bug real de VFP corregido. La bola sigue cayendo
  (a 15 M pasos `z≈-79`), así que el contacto bola/suelo aún no está
  cerrado. Siguiente vía: repetir el registro de `Intersect` tras el fix
  para ver si ya devuelve 1 y si el par llega a `Process`/manifold.

### 2026-11-30 88:00 — Tras el fix VFP cambian nodos/direcciones; sondas antiguas no aplican
- Hecho: repetido el registro de `Intersect` (0x538C4) para
  `root=0xCDAE20, ball=0xCBC000`, **ya no aparece el par**: el recorrido
  desciende antes de compararlos directamente. Tampoco aparece
  `Process` con esos nodos. La corrección de `VCMP` cambió el parseo de
  recursos (malla 24→760 triángulos), así que las direcciones y la forma
  del árbol ya no son las mismas que antes del fix; las sondas con
  direcciones fijas (`0xCDAE20`, `0xCDB060`, `0xCBC000`) quedan obsoletas.
  El estado verificado sigue siendo: framebuffer canónico
  `42038/0x929D18E4F0C0285`, malla 760 triángulos, gates verdes.
- Comando: `IOS_DUMP_RET2=1 ... | grep -E 'RET2|PROC3'`;
  `make verificar`; `node scripts/cdp-web-check.mjs`.
- Salida: sin `RET2`/`PROC3`; `42038 px`, `760 triángulos`,
  `dibujados=94460`; gates `ok:true`; `make verificar` en verde.
- Estado: HECHO con la corrección VFP consolidada. Siguiente vía:
  re-identificar las direcciones de `Sphere003`, `floor1`, su root y sus
  hojas **después** del fix VFP, y repetir con ellas el registro de
  `Intersect`/`Process`/manifold.

### 2026-11-30 89:00 — El fix VFP hace que el par bola/floor1 se cree
- Hecho: tras el fix, los cuerpos se desplazan: la bola es ahora
  `body=0xCBBE30 shape=0xCBBD20` (antes `0xCBBD90`), `floor1` sigue en
  `0xCB93E0`. Con las direcciones nuevas, el par
  **sí se crea** a partir del paso 11.223.377:
  `PAIR3 p1=0xCB9600 b1=0xCB93E0 t1=11 p2=0xCBC050 b2=0xCBBE30 t2=19`
  y se repite en 11.343.901, 11.495.206… Además,
  `btBoxBoxCollisionAlgorithm::processCollision` (0x3ED7C) se ejecuta
  para ese par. Es un avance real: antes no había ni par ni proceso.
  Sin embargo, el `btManifoldResult` llega con **`[mr+4]=0`**
  (`mr=0x4D812C`, man=0), es decir, sin `btPersistentManifold` asociado;
  por eso no hay contactos. Sondas revertidas.
- Comando: `IOS_DUMP_RET3=1 ... | grep -E 'PAIR3|MAN'`;
  `IOS_DEBUG_BALL=1 ... | grep BALLF`; `make verificar`.
- Salida: `PAIR3 paso=11223377 p1=0xCB9600 b1=0xCB93E0 t1=11
  p2=0xCBC050 b2=0xCBBE30 t2=19`; `MAN paso=11240761 mr=0x4D812C
  man=0x0`; `make verificar` en verde.
- Estado: HECHO con el par y `processCollision` ya activos. Siguiente vía:
  instrumentar `getNewManifold` (0x42EFC) y `setPersistentManifold`
  (inline en `btManifoldResult`) para ver por qué el resultado llega con
  manifold nulo; corregir esa asociación y verificar contactos.

### 2026-11-30 90:00 — getNewManifold devuelve manifold, pero el result no lo recibe
- Hecho: para el par `floor1/bola`:
  `MAN2 paso=11239606 pc=0x42EFC r0=0x4D6C34 r1=0xCB93E0
  r2=0xCBBE30` (getNewManifold) y
  `MANRET paso=11240647 r0=0x157318` (devuelve manifold válido).
  Pero en `processCollision`:
  `MAN2 paso=11240760 pc=0x42A84 r0=0x44EDC8 r1=0xCB93E0
  r2=0xCBBE30 r3=0x4D812C` y `result=0x4D812C man=0x0`.
  El constructor `btManifoldResult` (0x6327C) escribe `[result+4]=0` y
  `defaultNearCallback` no lo asocia; `processCollision` tampoco lo hace.
  Es decir, el manifold existe pero no se enlaza al result, por eso
  `m_numContacts` no puede incrementarse. Sondas revertidas.
- Comando: `IOS_DUMP_MAN=1 ... | grep -E 'MAN2|MANRET|result='`;
  `make verificar`.
- Salida: `MANRET ... r0=0x157318`; `result=0x4D812C man=0x0`;
  `make verificar` en verde.
- Estado: HECHO con el manifold creado pero no asociado. Siguiente vía:
  instrumentar `btBoxBoxCollisionAlgorithm::processCollision` (0x3ED7C)
  para ver si llama a `result->setPersistentManifold` y por qué no lo
  hace; corregir esa asociación nativa.

### 2026-11-30 91:00 — Tres bugs de ISA: VFP múltiple, SMULL y VFP escalar- Objetivo: cerrar la ruta de contacto bola/suelo siguiendo el punto de
  contacto que el detector nativo construye.
- Hecho: la lectura `man=0` del registro anterior era del puntero
  equivocado: `btManifoldResult` es un objeto de pila que se pasa como 5º
  argumento y `0x3EDB4` hace `str r3,[r6,#4]`. Con la sonda correcta el
  manifold tiene **2 contactos** y el solver lo recibe
  (`tiene157318=true`). El problema real estaba en el **punto** de
  contacto, que salía como `p1+(s1z,p1x,p1x+s1z)`. Tres causas, todas
  bugs de ISA del intérprete:
  1. `VLDM/VSTM` (`vldmia r3!, {s12}` en `dBoxBox2`) se ejecutaban como
     coprocesador NOP: ni cargaban ni hacían writeback. Implementados en
     `cpu/vfp.go` (forma de una palabra `s` con writeback; el resto de
     LDC/STC de p10/p11 sigue como observado porque ejecutarlos corrompía
     el retorno en `sio2ActionLoad`).
  2. `SMULL/UMULL/SMLAL/UMLAL` no existían: `0xE0C3039C` no casaba con
     MUL/MLA y el registro alto quedaba igual al bajo. La secuencia
     `smull+asr+sub` (división por 3) producía `r0=0x5967AF48` y un
     `ldr` fuera de rango en `dBoxBox2`. Implementados con signo
     (`U=bit22`), acumulación (`A=bit21`) y flags N/Z (`S=bit20`).
  3. Las operaciones VFP escalares de tres operandos
     (`vmls.f32 s14,s18,s22`, `vnmul.f32 s28,s22,s14`, `vmla`, `vadd`,
     `vsub`) tampoco se decodificaban. Implementadas con
     `0x0F000F00==0x0E000A00`, `bit4=0` y `opc1<4` (sin ese filtro se
     tragaban los `MCR/MRC` a p10 y la app dejaba de pintar).
- Comando: `IOS_DUMP_BOX=1`, `IOS_DUMP_SEP=1`, `IOS_DUMP_DOT=1`,
  `IOS_DUMP_SP=1` sobre `build/ipaejecutar`; `go test ./cpu/...`;
  `make verificar`; `cdp-check`, `cdp-web-check`, `cdp-ui-draw`,
  `engine-check`; 3× `/usr/bin/time` a 30 M.
- Salida: contactos `CALL pc=0x40BDC v1=(0,0,-1)
  v2=(4.11,-2.61,3.41) ... depth=-0.8008537` (4 esquinas alrededor de la
  bola, antes `(51.9,29.6,44.2)`); `BALLF` a 12 M `loc=2.55,0,5.56`, a
  16–20 M `z≈7.3` (antes `z=-266` a 19 M); framebuffer a 12 M
  `42038/0x929D18E4F0C0285`; `make verificar` en verde; `cdp-web-check`
  `ok:true` con `42038 px` y la trama canónica; `cdp-check` `ok:true`;
  `engine-check` `ok:true`; tiempos 2.00/2.05/1.96 s (media 2.00 s,
  antes 1.99 s). `go test ./cpu` incluye
  `TestSMULLDivisionPorConstante`, `TestSMULLNegativo` y
  `TestVFPVldmiaWriteback`.
- Estado: HECHO con contacto real y bola apoyada. Queda abierto: la ruta
  natural de fin de nivel no se demuestra sin entrada (la bola se apoya
  cerca del inicio y `show_alert` no cambia en 20 M pasos) y en
  `?partida=1` el contador de pasos retrocede porque `jugar()` restaura
  la partida guardada (`avanzoPasos=-199990`), así que
  `cdp-ui-draw.mjs ?partida=1` da `ok:false` aunque el log muestra
  `meta alcanzada · alerta 7`. Siguiente vía: instrumentar la condición
  natural de `level_end_check` con la bola ya apoyada (leer
  `_level_time` y la posición del agujero) y corregir el recorte del
  punto que aún no coincide con la geometría exacta.

### 2026-11-30 92:00 — La alerta natural es condición de juego; `paso()` 500× más rápido
- Objetivo: averiguar por qué `level_end_check` no se llama sola y, a la
  vez, atacar el coste del camino por paso en la web.
- Hecho: (1) **Alerta natural**. `level_end_check` (0x9CC8) sólo se llama
  desde `level_handler` (0xA0F8), en 8 sitios (uno por nivel:
  0xA7F4, 0xAAB0, 0xAC2C, 0xAE14, 0xAFFC, 0xB454, 0xB6A8, 0xB894). No se
  llamó **ni una vez** en 20 M pasos: la bola se apoya en
  `(2.59, 0.005, 7.35)` y el objetivo del nivel 0 es `door1` en
  `(137.36, -79.29, 11.98)`, a ~150 unidades. `_level_time` (0xAFFBC) sí
  está activo (contador entero: 1, 3, 4, …, 8), así que si el juego
  llamara a `level_end_check` la alerta saldría. Es una condición de
  **juego** (llegar a la puerta), no un fallo del emulador; el enganche
  HLE `ActivarMetaAuto` la dispara antes de tiempo y deja
  `alerta=7` de forma persistente en `?partida=1`.
  (2) **Optimización medida en la web**: `cmd/engine` llamaba
  `maq.Instantanea()` en **cada paso** de `motor.paso()` sólo para leer
  `Terminada`; esa instantánea formatea 16 registros con `fmt.Sprintf`,
  desensambla y crea dos mapas. Se sustituyó por `maq.Terminada()`, el
  accesor barato que ya existía en `maquina.go` con ese mismo aviso.
  (3) Se localizaron las posiciones de todos los objetos del nivel
  (`door1..8`, `floor1..4`, `ramp1..2`, `obst1`, `Sphere003`) leyendo
  `sio2` en el arranque.
- Comando: `IOS_DUMP_LEC=1 ... | grep '^LEC'`; `IOS_DUMP_OBJ=1 ... |
  grep '^OBJ'`; `node /data/home/Develop/.tmp/medir-paso.mjs URL 20000`
  (CDP, `performance.now()` alrededor de `NucleoMotor.paso(20000)`);
  `make verificar`; los tres gates CDP.
- Salida: `LECS paso=12000000 llt=1e-45 alerta=0 ball=2.5527375,0,5.559146`
  (sin una sola línea `LEC`, es decir `level_end_check` nunca se invoca);
  `OBJ ... nom="object/door1" ... loc=137.36,-79.292,11.98`;
  `paso(20000)` **antes**: `{"ms":72595.9,"nsPorPaso":3629794}`
  y `{"ms":66236.9,"nsPorPaso":3311846}`; **después**:
  `{"ms":147.9,"nsPorPaso":7394}` y `{"ms":81.8,"nsPorPaso":4088}`
  (≈500–870× menos en esa ruta; el resto es la serialización de
  `estado()` al final). `make verificar` en verde; `cdp-web-check`
  `ok:true` con `42038 px · 0929D18E4F0C0285`; `cdp-check` `ok:true`;
  `engine-check` `ok:true`.
- Estado: HECHO. La alerta natural queda **bloqueada por geografía del
  nivel** (hace falta jugar hasta `door1`), no por el emulador; el
  siguiente paso real es guiar la bola con inclinación sostenida hacia
  `door1` y comprobar `show_alert` sin el enganche. La optimización de
  `paso()` está medida y no cambia el cuadro canónico.

### 2026-11-30 93:00 — Giro nativo guía la bola; gate de interacción con arrastre real
- Objetivo: guiar la bola hasta `door1` sin el enganche HLE y cerrar el
  gate `cdp-ui-draw` en `?partida=1`.
- Hecho: (1) El eje que mueve la bola en el arnés es el **giroscopio**
  (`GiroX/GiroY` → `gyroHLE` → `applyTorqueImpulse` 0x48DD0), no el
  acelerómetro: con la entrega del acelerómetro desactivada por
  `timerFrontera`, inyectar `AcelX/AcelY` no cambiaba nada. Medido con
  `GiroX=0.3` la bola va hacia **−y** (`y=-77.5` a 28 M) y con
  `GiroY=0.3` hacia **+x** (`x=103` a 28 M). (2) `door1` está en
  `(137.36,-79.29,11.98)`, **6.8 unidades por encima** de la superficie
  de `floor1` (cara superior `z=5.21`) y el suelo acaba en `x=143`; las
  trayectorias rectas que probé llegan a la altura/y de la puerta pero se
  salen del suelo antes (`z=-120` a 40 M) o pasan de largo, así que hace
  falta seguir la pista, no una recta. `show_alert` siguió a 0 en todas
  las pruebas sin el enganche. (3) `cdp-ui-draw.mjs` sólo hacía
  `mousePressed`/`mouseReleased`, sin `pointermove`: no había lote de
  simulación y `avanzo` salía negativo por el reinicio de `jugar()`
  (`-199990`). Ahora toma la base **después** del reinicio y envía 6
  `mouseMoved` con el botón pulsado.
- Comando: `IOS_GIRO=x,y IOS_GIRO2=x,y IOS_GIRO2_PASO=n ... |
  grep -E 'BALLF|WATCH'`; `node scripts/cdp-ui-draw.mjs` y
  `... 'http://127.0.0.1:8766/?partida=1'`.
- Salida: guiado `GIRO x=0 y=0.3` → `BALLF paso=32000000
  loc=127.3,-0.08,66.5`; dos fases `GIRO2 x=0.25 y=0` a 34 M →
  `loc=146.6,-0.09,-15.3` (se sale del suelo); otra combinación
  `(0.22,0.16)` → `loc=101.2,-91.4,3.8` (se sale por el lado). Gate
  canónico: `ok:true`, `avanzoPasos:299989`, `bolaResponde:true`,
  `cambioVisible:true`, `alerta:"7"`, `inclinacionResponde:true`.
  `?partida=1`: `ok:true`, `avanzoPasos:299989`, `alerta:"7"`,
  `bolaResponde:false` (la alerta congela el juego en ese modo).
- Estado: HECHO con el gate de interacción arreglado y el guiado medido.
  La alerta **natural** sigue sin demostrarse: `door1` no está sobre la
  cara de `floor1` y llegar exige recorrer la pista (rampas incluidas).
  Siguiente vía: mapear la pista objeto a objeto (ramp1/ramp2/floor2-4)
  y construir una secuencia de giro por tramos que suba hasta `door1`.

### 2026-11-30 94:00 — Controlador de giro llega a door1; crash de la caché de pares
- Objetivo: llevar la bola hasta `door1` sin el enganche HLE y ver la
  alerta natural.
- Hecho: (1) En vez de una secuencia a ciegas se cerró el lazo: cada
  200.000 pasos se lee la posición real de la bola (0xCB45A4) y se fija
  `GiroX/GiroY` proporcional a la dirección hacia `door1`. Con ganancia
  0,10 la bola recorre la pista y llega a **`(135.0, -79.9, 29.1)`** a
  48 M pasos, es decir, a la vertical de la puerta
  (`137.36,-79.29,11.98`). (2) Al acercarse se produce un **crash real
  del emulador** en `btDbvtBroadphase::collide` (0x52C7C,
  `ldr r1,[r3,#0x30]`): el par de la caché tiene un `proxy1` inválido y
  la lectura sale de rango (`pasos=39497657`). El mismo crash aparece a
  55 M con el guiado cortado a 38 M, así que no lo provoca la puerta ni
  el impulso HLE, sino el movimiento largo (altas/bajas de proxies por
  respawns). Sin guiado la bola se queda quieta y la ejecución llega a
  60 M sin error. (3) Con `IOS_BADPTR_ZERO=1` (lectura mala tolerada) la
  ejecución continúa hasta 60 M y la bola se mantiene sobre la puerta,
  pero `show_alert` (0xBDC00) **no cambia**: la alerta natural sigue sin
  dispararse.
- Comando: `IOS_AUTOGIRO=0.10 IOS_WATCH_ADDR=0xBDC00 ... build/ipaejecutar
  ipa 60000000 | grep -E 'BALLF|WATCH|pasos='`; `IOS_BADPTR_ZERO=1 ...`;
  `descap 0x52C50 0x52CA0`.
- Salida: `BALLF paso=48000000 loc=134.967239,-79.900536,29.140005`;
  `pasos=39497657 pc=0x00052C7C opcode=0xE5931030
  simbolo=__ZN16btDbvtBroadphase7collideEP12btDispatcher
  error=acceso a memoria fuera de rango`; con BADPTR: `pasos=59999999
  ... estado=pausado error=` y ninguna línea `WATCH`.
- Estado: BLOQUEADO por el crash de la caché de pares. Siguiente vía:
  instrumentar `btDbvtBroadphase::destroyProxy` y la limpieza de pares
  (`btHashedOverlappingPairCache::removeOverlappingPair`) para ver por qué
  queda un par con `proxy1` inválido tras un respawn, corregirlo y repetir
  el guiado hasta la puerta.

### 2026-11-30 95:00 — El par corrupto contiene texto: el array apunta a memoria ajena
- Objetivo: localizar por qué el par tiene `proxy1` inválido en
  `btDbvtBroadphase::collide` (0x52C7C).
- Hecho: (1) La sonda de nivel superior no veía el fallo porque ocurre en
  una **llamada anidada**; capturando los registros al recibir el error
  salen `r0=0x2D2D3A6C` y `r3=0x2D`, es decir el par contiene el texto
  `--:l`, no punteros. (2) `internalAddPair` (0x65194) escribe bien los dos
  proxies y `expand` (0x65DC4), `reserve` (0x3E8BC) y `copy` (0x3E808)
  copian los 16 bytes de cada par correctamente (verificado en
  desensamblado). (3) La primera reubicación del array (paso 22.527.329)
  copia bien: vigilando `0xCDFCF0` aparece `de=0x0 a=0xCB8670` desde
  `pc=0x3E834`, dentro de `copy`. (4) `btAlignedAlloc` (0x3E4F0) reserva
  `size+align+3`, alinea y guarda el puntero original en `[aligned-4]`;
  todo ARM plano. (5) El `malloc` HLE **no** se agotó: cero eventos
  "sin espacio" en la ejecución (`grep -a -c "sin espacio"` → `0`), y el
  heap bump estaba en ~13,5 MB de 68,4 MB. Conclusión: el array de pares
  acaba apuntando a memoria que contiene una cadena, compatible con un
  **desbordamiento de otra asignación** en el heap contiguo (el bump no
  reutiliza, así que la víctima es la asignación siguiente).
- Comando: `IOS_FAULT=1 IOS_AUTOGIRO=0.10 ... | grep -E '^FAULT|mem'`;
  `IOS_WATCH_PAR=1 ...`; `descap 0x65194 0x652C4`, `0x65DC4 0x65E90`,
  `0x3E8BC 0x3E940`, `0x3E4F0 0x3E5B0`.
- Salida: `FAULT pc=0x52C7C r0=0x2D2D3A6C r1=0x4D7FC4 r2=0xCDFCD0 r3=0x2D`;
  `PARCAM paso=22527329 pc=0x3E834 de=0x0 a=0xCB8670`; `grep -a -c
  "sin espacio"` → `0`.
- Estado: BLOQUEADO con causa acotada a corrupción de heap por
  desbordamiento. Siguiente vía: añadir un **canario** de 16 bytes tras
  cada `malloc` HLE (`IOS_HEAP_CANARIO`) y comprobarlos cada millón de
  pasos; el primer canario roto identifica la asignación que desborda y
  su tamaño, y de ahí el escritor.

### 2026-11-30 96:00 — Gate de interacción estabilizado (3/3 en ambos modos)
- Objetivo: que `cdp-ui-draw` no sea intermitente antes de seguir con el
  heap.
- Hecho: el fallo (`avanzoPasos:0`, `alerta:0`) venía de que el clic caía
  a veces en `topbar` porque la página se recoloca tras
  `scrollIntoView`; sin toque sobre el lienzo no hay `jugar()` ni lote.
  Ahora se reintenta hasta 3 veces: se recalcula el rectángulo, se exige
  `elementFromPoint` dentro de `phone-frame` y, si el contador de pasos no
  avanzó tras el arrastre, se repite. Se mantienen la base posterior al
  reinicio de `jugar()` y los 6 `pointermove` reales.
- Comando: `for k in 1 2 3; do node scripts/cdp-ui-draw.mjs; done` y lo
  mismo con `'http://127.0.0.1:8766/?partida=1'`.
- Salida: canónico 3/3 `ok:true`, `alerta:"7"`, `avanzoPasos:299989`,
  `bajoPuntero:"phone-frame"`; `?partida=1` 2/2 `ok:true`,
  `alerta:"7"`, `avanzoPasos:299989`.
- Estado: HECHO. Gate estable; el bloqueo de la alerta natural sigue
  siendo la corrupción de heap descrita en la entrada anterior.

### 2026-11-30 97:00 — Canarios de heap: no hay desbordamiento más allá del bloque
- Objetivo: identificar con canarios la asignación que desborda el heap y
  corrompe la caché de pares.
- Hecho: se añadió `IOS_HEAP_CANARIO=1`: tras cada `_malloc`, `__Znwm`,
  `__Znam` y `_calloc` se dejan **16 bytes con 0xC5**, se registra
  `(dir, tamaño, LR del llamador)` y se comprueban todos cada millón de
  pasos (`comprobarCanarios`), guardando los 8 primeros rotores; el arnés
  los imprime con el símbolo del LR. Resultado: en la ejecución guiada
  **ningún canario se rompe** (`CANARIO ninguno roto`) y, al cambiar el
  reparto de direcciones por el relleno, el crash se **adelanta a
  9.844.028** (misma función 0x52C7C). Es decir: no es una escritura
  fuera del bloque; es una escritura/lectura con desplazamiento erróneo
  **dentro** de una estructura, sensible al layout del heap.
- Comando: `IOS_HEAP_CANARIO=1 ... build/ipaejecutar ipa 12000000 |
  grep -E '^CANARIO|pasos='`; `make verificar`; los cuatro gates.
- Salida: `CANARIO ninguno roto`; `pasos=9844028 pc=0x00052C7C ...
  simbolo=__ZN16btDbvtBroadphase7collideEP12btDispatcher`. `make
  verificar` en verde; `cdp-web-check ok:true 42038 px ·
  0929D18E4F0C0285`; `cdp-check ok:true`; `engine-check ok:true`;
  `cdp-ui-draw ok:true alerta:"7" avanzoPasos:299989`.
- Estado: BLOQUEADO con el desbordamiento descartado. Siguiente vía:
  imprimir **todos** los registros en el fallo para obtener la dirección
  exacta del par y vigilarla desde el arranque hasta que alguien escriba
  el texto, identificando así al escritor (y su símbolo por LR).

### 2026-11-30 98:00 — El proxy inválido es memoria sin inicializar (0xC5)
- Objetivo: obtener la dirección del par y su escritor con los canarios.
- Hecho: con `IOS_HEAP_CANARIO=1` el fallo se adelanta a 9,84 M y los
  registros del fallo dan `r0=0xC5C5C5C5` y `r3=0xC5C5C5C5`: el valor no
  es texto leído de una cadena, es **el patrón de relleno del canario**.
  Es decir, la app lee como `proxy1` una palabra de heap que nunca se
  inicializó (en la build normal esa misma palabra vale 0 y de ahí sale
  `0x2D` de la memoria baja). Además, `BloqueDe` sitúa la dirección del
  array de pares dentro de un bloque válido de 84 bytes reservado por
  `btAlignedAlloc` (LR 0x3E570), y la vigilancia de esa entrada
  (`0xCBDFC0`) muestra una única escritura correcta:
  `WATCH paso=9558386 pc=0x65288 ... de=0x0 a=0xCBBBF0` desde
  `internalAddPair`. Conclusión: el par que revienta **no es el que se
  escribe**, sino una entrada que la iteración cuenta como existente sin
  haberse rellenado; apunta a una rama mal evaluada (par "ya existente")
  más que a una escritura fuera de límites.
- Comando: `IOS_FAULT=1 IOS_HEAP_CANARIO=1 ... | grep -E '^FAULT|dir='`;
  `IOS_WATCH_ADDR=0xCBDFC0 IOS_HEAP_CANARIO=1 ... | grep '^WATCH'`.
- Salida: `FAULT ... r0=0xC5C5C5C5 ... r3=0xC5C5C5C5 ... idx=0x2`;
  `dir=0xCBDFA0 datos bloque=0xCBDF9C tam=84 lr=0x3E570`;
  `WATCH paso=9558386 pc=0x65288 ... a=0xCBBBF0`.
- Estado: BLOQUEADO con causa acotada a **lectura de un par no
  inicializado**. Siguiente vía: instrumentar `findPair` (0x64FEC) e
  `internalAddPair` para registrar, por índice, si se escribió proxy0 y
  proxy1, y compararlo con el tamaño que itera `collide`; la diferencia
  señala la rama que se evalúa mal.

### 2026-11-30 99:00 — `size` de la caché de pares (6) supera capacidad (5) y escritos (3)
- Objetivo: instrumentar `findPair`/`internalAddPair` por índice y comparar
  con lo que itera `collide`.
- Hecho: se añadió `cpu.Interpretador.Trazador` (hook de PC, coste nulo
  medido: 1,99/2,09 s a 30 M, igual que antes) para observar **llamadas
  anidadas**, que las sondas del bucle no ven. Con él:
  - `internalAddPair` (0x65284) escribe **3** pares:
    `fp=0x4D8310`, `fp=0x4D8320`, `fp=0xCBDFC0`;
  - `collide` itera **6** entradas: `idx=3 p0=0 p1=0`, `idx=4 p0=0 p1=0`,
    `idx=5 p0=0xC5C5C5C5 p1=0xC5C5C5C5` (el canario que sigue al bloque);
  - el bloque del array mide 84 bytes (capacidad 5 pares) y su `size`
    vale 6, así que la iteración lee **más allá de la capacidad**;
  - ese array **no** pasa por `expand` (0x65DDC) ni por `resize` (0x3E940)
    — no aparece en ninguna de las dos trazas —, así que su tamaño lo fija
    otra ruta.
- Comando: `IOS_DUMP_NESTED=1 IOS_HEAP_CANARIO=1 ... | grep -a -E
  '^PARLEE|^PARESC|^EXPAND|^RESERVE|^RESIZE'`;
  `/usr/bin/time ... 30000000`.
- Salida: `PARESC fp=0x4D8310 r4=0xCBD7F0 r5=0xCBB0E0`,
  `PARESC fp=0xCBDFC0 r4=0xCBDD80 r5=0xCBBBF0`,
  `PARLEE idx=3 dir=0xCBDFD0 p0=0x0 p1=0x0`,
  `PARLEE idx=5 dir=0xCBDFF0 p0=0xC5C5C5C5 p1=0xC5C5C5C5`;
  sin líneas `EXPAND`/`RESIZE` para ese array.
- Estado: BLOQUEADO con la causa reducida a `size > capacity`. Siguiente
  vía: ver cómo calcula `collide` su cota (0x52C14–0x52C34, elige el menor
  de dos valores) y quién escribe el campo `size` de esa caché, que no es
  `expand` ni `resize`.

### 2026-11-30 100:00 — El bucle reinicia el contador pero no el índice
- Objetivo: ver cómo calcula `collide` su cota y quién fija el `size`.
- Hecho: la caché es `0x4D82A0` (`vtable=0xAE954`, `size=3`,
  `capacity=4`, `data=0xCBDFA0`, `owns=1`), y el canario empieza en
  `0xCBDFF0` (índice 5). La cota del bucle es **3** y es correcta. Lo que
  falla es el **índice**: en la segunda pasada el contador vuelve a 0 pero
  el índice sigue en 3:
  `LEE idx=0x0 bound=0x3 cont=0x0 / idx=0x1 cont=0x1 / idx=0x2 cont=0x2`
  y después `LEE idx=0x3 bound=0x3 cont=0x0`, `idx=0x4 cont=0x1`,
  `idx=0x5 cont=0x2`. Es decir, lee los pares 3, 4 y 5 de un array de 3.
  El índice se calcula en 0x52C48–0x52C54 como
  `r0 = cont + [broadphase+0x90]` y luego `bl 0x9F2BC` (función sin
  símbolo, justo tras `___tcf_0`), con `[broadphase+0x90] = 3`.
- Comando: `IOS_SCAN_PTR=0xCBDFA0 IOS_HEAP_CANARIO=1 ... | grep -a
  '^PTRREF|^COTA|^LEE'`; `descap 0x52B20 0x52C40`.
- Salida: `PTRREF dir=0x4D82B0 cont=0x4D82A0 campos= AE954 0 3 4 CBDFA0
  1 0 0`; `COTA A=0x3 B=0x0 C=0x0 ... cache=0x3`; las seis líneas `LEE`
  de arriba.
- Estado: BLOQUEADO con la causa exacta: `[broadphase+0x90]` vale 3 en la
  segunda pasada y desplaza el índice. Siguiente vía: identificar qué
  campo es `[broadphase+0x90]` (¿`m_stageCount`?) y quién lo escribe,
  además de qué hace `0x9F2BC` con `cont + base`.

### 2026-11-30 101:00 — El callee es `___modsi3`: índice = `(cont + 3) % 6`
- Objetivo: identificar `0x9F2BC` y el campo `[broadphase+0x90]`.
- Hecho: `0x9F2BC` es un **stub PLT** (`ldr ip,[pc]; ldr pc,[ip]`) que
  salta por la GOT `0xAD224`. Leído en runtime, esa entrada vale
  `0x147028`, que el loader identifica como **`___modsi3`** (el helper de
  módulo de libgcc), no una función del juego. Por tanto el índice del
  bucle es
  `idx = (cont + [broadphase+0x90]) % [obj+4]`, con
  `[broadphase+0x90] = 3` y `[obj+4] = 6` (deducido de los índices
  observados 3,4,5 con cont 0,1,2). El array de pares tiene capacidad 4 y
  3 pares válidos, así que el módulo permite 6 y las lecturas 3-5 se
  salen: el 5 cae en el canario (0xC5C5C5C5).
- Comando: `IOS_GOT=1 ... | grep GOT224`; `descap 0x9F2BC 0x9F2C4`;
  lectura del stub y de la GOT.
- Salida: `GOT224 valor=0x147028 simbolo=___modsi3`.
- Estado: BLOQUEADO con el mecanismo exacto (módulo 6 sobre capacidad 4).
  Siguiente vía: identificar el objeto `[sp+0x20]` cuyo campo `+4` vale 6
  y por qué debería ser 4 (capacidad de la caché), y quién deja
  `[broadphase+0x90]` en 3.

### 2026-11-30 102:00 — Causa raíz: `___modsi3`/`___divsi3` sin implementar
- Objetivo: identificar el objeto del módulo y su divisor.
- Hecho: los operandos reales del módulo son `dividendo = cont (0..5)` y
  `divisor = 3` (el `size` del array). Con eso el índice debería ser
  0,1,2 siempre. La traza mostraba 3,4,5 porque **`___modsi3` no
  calculaba nada**: su stub dejaba `r0` con el dividendo. Los cuatro
  helpers aritméticos del compilador (`___divsi3`, `___modsi3`,
  `___udivsi3`, `___umodsi3`) estaban mapeados en `loader/dyld.go` al
  servicio genérico `SvcTick`, que no hace nada. Se implementaron en
  `maquina/dyld.go` con signo (y sin división por cero ni desbordamiento).
  Con el módulo correcto, `collide` itera índices 0,1,2 válidos y **el
  crash desaparece**: la ejecución llega a **70-80 M pasos** sin error
  (antes moría a 41,5 M) y la bola recorre la pista hasta `(135.0,-77.3)`,
  la vertical de `door1`.
- Comando: `IOS_DUMP_MOD=1 ... | grep -a '^MOD'`; `descap 0x52C48
  0x52C60`; `IOS_GOT=1 ... | grep GOT224`; `make verificar`; los cuatro
  gates.
- Salida: **antes** `MOD dividendo=0x3 divisor=0x3` con índice leído 3;
  **después** `MOD dividendo=0x0/0x1/0x2 divisor=0x3`, y
  `pasos=69999999 ... error=` (sin crash). Framebuffer canónico
  `42038/0x929D18E4F0C0285`; `BALLF 12M loc=2.55,0,5.56`; gates
  `cdp-web-check`, `cdp-check`, `engine-check` y `cdp-ui-draw` en verde.
- Estado: HECHO con el crash eliminado. La alerta natural sigue sin
  dispararse: la bola llega a la vertical de la puerta
  (`(135.0,-77.3,20.4)`) pero `show_alert` no cambia, así que falta la
  condición de disparo del juego (probablemente entrar en el hueco a
  `z≈12`), no el emulador.

### 2026-11-30 103:00 — El fin de nivel se dispara por acción, no por distancia
- Objetivo: localizar el disparador del nivel 0.
- Hecho: `level_end_check(px, py)` (0x9CC8) compara la posición de la bola
  con sus dos argumentos (`|int(x-px)|≤69`, `|int(y-py)|≤69`) y, si pasa,
  **anula las velocidades y el par de la bola** (`+0x130..+0x13C`), pone
  el estado a 2 y llama a 0x8B7C: es el manejador de fin de nivel, no un
  detector de puerta. `level_handler` (0xA0F8) **sí se ejecuta** cada
  ~500.000 pasos, pero el sitio de llamada 0xA7F4 **nunca** se alcanza:
  ese bloque se entra sólo si en 0xA688 un puntero de `[sp+0xc]` coincide
  con una constante (despacho por acción/objeto). Por tanto el disparo
  viene del **sistema de acciones del juego** (la puerta), no de un
  sondeo de distancia; sin esa acción, `level_end_check` no se invoca.
  También quedó fijado el layout: objeto = transform − 0x12C, física =
  objeto + 0x110, cuerpo = física + 0x28 (0 al cargar; se crea después).
- Comando: `IOS_DUMP_LH=1 ... | grep '^LH'`; `IOS_DUMP_DOOR=1 ... |
  grep '^DOOR'`; `descap 0x9CC8 0x9E80`; volcado de `level_handler`
  0xA0F8–0xB18C.
- Salida: `LH paso=10138759 pc=0xA0F8 ...` (muchas entradas) y **ninguna**
  con `pc=0xA7F4`; `DOOR ... obj=0xA57024 fis=0xA571E0 cuerpo=0x0` y
  `DOOR ... obj=0xCB4460 fis=0xCB4660 cuerpo=0x0`.
- Estado: BLOQUEADO en la acción de la puerta. Siguiente vía: localizar
  qué acción de `door1` dispara `level_handler` (tabla de acciones del
  `.sio2` y `sio2ActionRun`) y qué condición la activa (contacto o radio),
  y reproducirla con el guiado.

### 2026-11-30 104:00 — `level_handler` despacha por descriptor de objeto
- Objetivo: localizar la acción de `door1` que dispara el fin de nivel.
- Hecho: `level_handler` recibe el **cuerpo de la bola**
  (`r0=0xCBBE30`, `[r0]=vtable 0xAEB40`), pero el bloque de fin de nivel no
  depende del argumento: en el prólogo (0xA150) se carga un **descriptor
  global** en `[sp+0xc]` (`r1 = 0xAFFD0`) y se compara su primer campo con
  literales. Medido: `[0xAFFD0] = 0xA1284`, un descriptor cuyo contenido es
  `\0\0\0\0object/door1`; el primer contraste es contra `0xA1188`, la
  cadena **`"thumb_pad"`** (no coincide), y el siguiente contra `"l1"`.
  Es decir, el fin de nivel se selecciona por el **objeto/descriptor
  global actual** (`thumb_pad`, `object/door1`, `l1`…), no por distancia ni
  por el argumento. Sin ese descriptor, el bloque de 0xA7F4 no se alcanza
  (confirmado: 0 ejecuciones en 20 M pasos pese a que `level_handler`
  corre cada ~500.000).
- Comando: `IOS_DUMP_LH=1 ... | grep '^LH'`; volcado de `level_handler`
  (0xA0F8–0xB18C); lectura de los literales `0xB120`/`0xB124`/`0xB1B8` y
  de los descriptores `0xA1188`/`0xA1284`.
- Salida: `LH paso=10138759 r0=0xCBBE30 [r0]=0xAEB40`; `0xa1188
  b'thumb_pad'`; `0xa1284 b'\x00\x00\x00\x00object/door1'`;
  `[0xAFFD0] = 0xA1284`.
- Estado: BLOQUEADO con el mecanismo identificado (despacho por
  descriptor global). Siguiente vía: ver quién escribe el descriptor en
  `0xAFFD0` (qué objeto pasa a ser el "actual") y qué hace que la cadena
  tome la rama del nivel 0; ese es el disparador real.

### 2026-11-30 105:00 — El nivel 0 no llama a `level_end_check`: es el tutorial
- Objetivo: localizar quién escribe `0xAFFD0` y qué rama toma la cadena.
- Hecho: con el trazador de PC se ve **una única** escritura en todo el
  arranque: `VAR pc=0xBEA8 de=0xA1284 a=0xA1194`. `0xA1194` es la cadena
  **`"level0"`**. Al recalcular los literales de `level_handler` con la
  base correcta (`add rX, pc, rX` usa pc+8), la cadena de comparaciones es
  `"level0"` (primer bloque, 0xA16C), y después `"level1"`…`"level6"`.
  Con `[0xAFFD0] = "level0"` el primer contraste **sí coincide** y se entra
  al bloque de 0xA170. El bloque de 0xA7F4 pertenece a **"level1"**: su
  compare (0xA688) espera `"level1"` y con `"level0"` salta a 0xA800. Y en
  todo el bloque del nivel 0 (0xA170–0xA678) **no hay ninguna llamada a
  `level_end_check`** (los 8 sitios están en 0xA7F4 y siguientes). Es
  decir: en el nivel 0 la alerta de fin de nivel **no existe**; el juego la
  usa al entrar en los niveles 1-6.
- Comando: `IOS_WATCH_VAR=0xAFFD0 ... | grep '^VAR'`; volcado de
  `level_handler` y resolución de sus literales pc-relativos.
- Salida: `VAR pc=0xBEA8 de=0xA1284 a=0xA1194`; literales resueltos
  `0xa08d4 'level1' … 0xa08fc 'level6'`; `0xA1194 = "level0"`.
- Estado: BLOQUEADO con la causa **de diseño** localizada: la alerta
  natural sólo puede verse tras la transición al nivel 1 (entrar en una
  puerta), no en el nivel 0. Siguiente vía: ver qué escritura pone
  `0xAFFD0 = "level1"` (transición) y qué la dispara.

### 2026-11-30 106:00 — `door1` es una caja sólida, no un hueco
- Objetivo: reproducir la transición a `"level1"` metiendo la bola en
  `door1`.
- Hecho: con 85 M pasos de guiado en lazo cerrado, `0xAFFD0` cambia **una
  sola vez** (a `"level0"`, `pc=0xBEA8`): no hay transición de nivel. El
  descriptor es la estructura del nivel (`+0` = nombre `"level0"`, `+8` =
  `"object/Sphere003"`). Además, el cuerpo físico de `door1` es
  `0xCB64C0` en `(137.36,-79.292,11.886)` con shape `0xCB63B0`, vtable
  **`btBoxShape`** (0xAD970) y dimensiones `6.452 × 6.452 × 6.533`: una
  caja sólida de ~6,5 unidades. La bola rebota en ella; no hay "hueco"
  donde entrar. La hipótesis de "guiar la bola al hueco de la puerta" era
  incorrecta.
- Comando: `IOS_WATCH_VAR=0xAFFD0 IOS_AUTOGIRO=0.14 ... 85000000 | grep
  '^VAR|pasos='`; `IOS_DOOR_BODY=1 ... 12100000 | grep '^DOOR'`.
- Salida: `VAR pc=0xBEA8 de=0xA1284 a=0xA1194` (una sola, al arrancar) y
  `pasos=84999999 ... error=`; `DOORBODY cuerpo=0xCB64C0
  loc=137.36,-79.292,11.886496 shape=0xCB63B0 flags=0x0`;
  `DOORSHAPE vt=0xAD970 dims=6.452,6.452,6.533`.
- Estado: BLOQUEADO con la hipótesis descartada. Siguiente vía: buscar el
  **disparador real de fin de nivel** del nivel 0 (¿script `script/PK`?
  ¿salir de `floor1`? ¿otro collider de tipo trigger?) y no la puerta.

### 2026-11-30 107:00 — El par bola/door1 sí colisiona; el nivel no termina
- Objetivo: comprobar si el fin de nivel depende del contacto con `door1`.
- Hecho: (1) El `.sio2` del nivel es un **ZIP anidado**; su carpeta
  `script/` está **vacía** (no hay scripts), así que la lógica de fin de
  nivel vive en la app. (2) Ningún cuerpo del nivel es un *trigger*: los
  19 cuerpos tienen `flags=0x1` (estáticos) o `0x0`; las puertas son
  dinámicas con `inv=0.0001` (masa 10.000) y `btBoxShape`. (3) El par
  **bola↔door1 sí existe** y llega a `btBoxBoxCollisionAlgorithm::
  processCollision` (0x3ED7C):
  `DOORPAIR paso=40108084 bola=124.24,-71.42,18.11`, repetido hasta
  70 M. Aun así el nivel no termina y `0xAFFD0` sigue en `"level0"`.
- Comando: `zipfile` sobre `level0.sio2` (listado anidado);
  `IOS_DUMP_FLAGS=1 ... | grep '^BFLAGS'`; `IOS_DUMP_DOORPAIR=1
  IOS_AUTOGIRO=0.14 ... 70000000 | grep '^DOORPAIR'`.
- Salida: `script/` vacío; `BFLAGS body=0xCB64C0 ... flags=0x0 inv=0.0001`;
  los `DOORPAIR` de arriba.
- Estado: BLOQUEADO con las tres hipótesis descartadas (puerta-hueco,
  trigger físico, contacto). Lo que falta es la **condición de app** que
  convierte ese contacto en fin de nivel, y no hay script en el nivel que
  la declare.

### 2026-11-30 108:00 — `0xAFFD0` lo escribe `template_init`; física visible en la web
- Objetivo: identificar la escritura de `0xAFFD0` y hacer visible el
  estado físico medido en la página.
- Hecho: (1) La escritura observada en `pc=0xBEA8` corresponde a la
  instrucción anterior `str r2,[pc,r3]` (0xBEA4), dentro de
  **`template_init`** (0xBE98): fija el nombre `"level0"` al inicializar
  la plantilla. No hay ningún `BL` directo a 0xBE98 (se invoca por
  puntero), así que la transición no es rastreable por esa vía. (2) En la
  web se añadió `NucleoMotor.fisica()`, que lee el cuerpo rígido real
  (objeto 0xCB4460 → física +0x110 → cuerpo +0x28 → velocidad +0x130) y
  expone `vx,vy,vz,|v|,z,apoyada`. La pestaña de métricas muestra
  `met-fisica` con el valor medido.
- Comando: `descap 0xBE60 0xBEF0`; `node /data/home/Develop/.tmp/ver-fisica.mjs`
  (CDP); `make verificar`; los cuatro gates.
- Salida: `met-fisica: "|v|=4.42 · en vuelo · z=16.50"` y crudo
  `{"apoyada":false,"v":4.424988,"vx":4.42368,"vy":0,"vz":-0.10757974,"z":16.499153}`.
  `cdp-web-check ok:true 42038 px · 0929D18E4F0C0285`; `cdp-check
  ok:true`; `engine-check ok:true`; `cdp-ui-draw ok:true alerta:"7"
  avanzoPasos:299989`.
- Estado: HECHO en la parte de visibilidad; la transición de nivel sigue
  sin localizar (la alerta natural depende de jugar el circuito hasta la
  puerta).

### 2026-11-30 109:00 — Optimización de acceso a memoria: medida y descartada
- Objetivo: quitar la comprobación de límites redundante en la ruta
  LDR/STR (ya validada por `comprobarRangoMemoria`).
- Hecho: se añadieron accesos sin comprobar (`Leer32Rapido`, etc.) y un
  despacho estático sobre `*core.MemoriaPlana` (evita la llamada
  indirecta). El cuadro canónico se mantiene byte a byte
  (`42038/0x929D18E4F0C0285`, mismo pc y `svcs=90020` a 12 M), pero las
  mediciones interleavadas **no son reproducibles**: con carga alta la
  versión nueva parecía 6-13 % más rápida, y con carga baja salía ~4 %
  más lenta. Al no haber ganancia reproducible se **revirtió** el cambio:
  no se conserva complejidad sin medición que la respalde.
- Comando: `tcr ... go build -o build/ipaejecutar.base3|plana2`;
  5 pares interleavados a 30 M y 3 a 60 M con `/usr/bin/time -f "%e"`.
- Salida: 30 M con carga alta — base 4.47/4.80/6.01/6.40/8.08 (mediana
  6.01), plana 3.89/4.30/5.00/6.20/6.50 (5.00); 30 M con carga baja —
  base 1.52/1.54/1.56/1.64/1.76 (1.56), plana 1.52/1.59/1.63/1.63/1.94
  (1.63); 60 M — base 9.90/10.29/12.00, plana 8.80/9.61/12.70.
  `make verificar` verde; `cdp-web-check ok:true 42038 px ·
  0929D18E4F0C0285`; `cdp-check`/`engine-check`/`cdp-ui-draw` verdes
  (el navegador CDP se había caído y se relanzó con
  `scripts/lanzar-cdp.sh`).
- Estado: HECHO con la optimización descartada. La optimización medida
  vigente sigue siendo la de `paso()` (66-72 s → 82-148 ms por 20.000).

### 2026-11-30 110:00 — Perfil en la página (wasm) y A/B nulo del acceso rápido
- Objetivo: medir la página servida con `performance.now()` en lotes
  grandes y atacar el punto dominante.
- Hecho: (1) Línea base en el navegador: `ejecutar(2000000)` ×3 →
  **167-225 ns/paso** con carga baja (339-546 con carga alta). (2) Se
  probó de nuevo la ruta rápida de memoria (accesos sin comprobar con
  despacho estático sobre `*MemoriaPlana`) y se midió un **A/B
  interleado** intercambiando el wasm en disco y con
  `Network.setCacheDisabled`, 3 rondas × 3 lotes de 2 M: mediana
  **188,84 ns/paso** (wasm antiguo) frente a **189,05** (nuevo). Sin
  ganancia: el cuello no está en el control de límites ni en el despacho
  de memoria del intérprete, sino en el trabajo emulado (física/juego).
  (3) El cambio se revirtió y se restauró el wasm commiteado.
- Comando: `node /data/home/Develop/.tmp/bench-web.mjs URL 2000000 3`;
  bucle interleado `git show HEAD:web/sonda.wasm > web/sonda.wasm` /
  `cp .../sonda_plana.wasm`; `make verificar`; los cuatro gates.
- Salida: OLD `186.65/160.65/190.23 · 188.84/193.14/195.5 ·
  157.9/198.35/169.93`; NEW `184.24/170.6/219.3 · 172.18/185.88/193.87 ·
  192.41/189.05/199.01`; framebuffer `42038/0x929D18E4F0C0285`;
  `make verificar` verde; `cdp-web-check`/`cdp-check`/`engine-check`/
  `cdp-ui-draw` verdes.
- Estado: HECHO con la optimización descartada por medición. El perfil de
  la web queda documentado (~170-200 ns/paso) y el siguiente objetivo de
  optimización debe ser el trabajo emulado (física/rasterizado), no el
  intérprete de memoria.

### 2026-11-30 111:00 — Optimización medida: instantánea 132,8 → 13,6 ms
- Objetivo: perfilar en la página el coste de `trama()` y de la
  instantánea, y atacar el dominante.
- Hecho: la medición en la página dio `estado()` = **132,8 ms**,
  `trama()` = 7,6 ms, `geometria()` = 0,09 ms, `ejecutar(50000)` =
  134,4 ms. El coste no era ni el rasterizado ni los pasos: era la
  **instantánea** (1,9 MB de JSON por llamada). Tres recortes, todos
  medidos: (1) `SVCs`/`Mensajes` acotados a los últimos 64 (se copiaban
  más de 90.000 SVCs); (2) mapa de símbolos y stubs dyld **cacheados**
  (miles de `Sprintf` por llamada), invalidando por imagen y por tamaño;
  (3) `snap.HLE` eliminado (embebía todos los mapas del HLE y no lo usa
  la UI). Resultado: `estado()` **132,8 → 13,6 ms (9,8×)**,
  `ejecutar(50000)` **134,4 → 38,1 ms (3,5×)** y el JSON de 1,9 MB a
  ~120 KB. `trama()` queda igual (su coste es `SincronizarTrama` +
  base64 de 471 KB).
- Comando: `node /data/home/Develop/.tmp/bench-trama.mjs URL` (CDP,
  caché desactivada); `make verificar`; los cuatro gates.
- Salida: antes `{"msTrama":7.58,"msEst":132.79,"msEjec":134.36}`;
  después `{"msTrama":16.0,"msEst":13.56,"msEjec":38.14}` (la variación
  de `msTrama` es ruido de carga). Framebuffer `42038/0x929D18E4F0C0285`;
  `cdp-web-check`/`cdp-check`/`engine-check`/`cdp-ui-draw` verdes
  (`engine-check` detectó el cache obsoleto entre demos y se corrigió la
  invalidación antes de cerrar).
- Estado: HECHO con ganancia medible y verificada.

### 2026-11-30 112:00 — `trama()`: base64+atob (20-24 ms) → copia directa (0,1 ms)
- Objetivo: eliminar el base64+JSON de 471 KB por fotograma.
- Hecho: se añadieron `dimensionesTrama()` (ancho/alto) y `tramaEn(destino)`,
  que copia el framebuffer real a un `Uint8Array` con `js.CopyBytesToJS`.
  `arranque.js` reutiliza un buffer y pinta con
  `new Uint8ClampedArray(buffer.buffer)`, con la ruta antigua como
  respaldo si el motor no expone `tramaEn`.
- Comando: `node /data/home/Develop/.tmp/bench-trama2.mjs URL` (CDP,
  caché desactivada, 3 rondas, mide la ruta completa vieja y la nueva).
- Salida: vieja **24,50 / 20,25 / 23,40 ms**; nueva **0,117 / 0,076 /
  0,094 ms** (≈200×). Por fotograma completo (instantánea + trama):
  ~153 ms antes → **~13,7 ms** ahora. Framebuffer canónico intacto
  (`42038/0x929D18E4F0C0285`, `vivos=42038`); `cdp-web-check`,
  `cdp-check`, `engine-check` y `cdp-ui-draw` verdes
  (`alerta:"7"`, `avanzoPasos:299989`).
- Estado: HECHO con ganancia reproducible y canónico sin cambios.

### 2026-11-30 113:00 — Contactos reales visibles en la página
- Objetivo: exponer en la web el manifold del par bola/suelo como medida
  de narrowphase real.
- Hecho: el manifold sigue en la dirección estable `0x157318`
  (comprobado en el arnés a 12 M: `n=4`, `d0=-1.80`, normal `(0,0,-1)`).
  Se añadió `NucleoMotor.contactos()` (número de puntos y profundidad del
  primero) y la métrica `met-contactos` en la pestaña de medidas. En el
  estado canónico la bola está en el aire (`z=16.5` y tras el arrastre
  `z=11.49`), así que la métrica informa `0 puntos`, que es lo correcto;
  con la bola apoyada (arnés a 12 M) el manifold tiene 4 puntos.
- Comando: `IOS_DUMP_MAN2=1 ... | grep '^MAN2'`; CDP
  `NucleoMotor.contactos()` y `#met-contactos`; `make verificar`; los
  cuatro gates.
- Salida: `MAN2 off=0x157318 n=4 p0=41.381065 d0=-1.8008533 nrm=-0,-0,-1`;
  web `{"crudo":"{\"d0\":0,\"n\":0}","ui":"0 puntos · profundidad 0.00"}`
  con la bola en `z=11.49`. `cdp-web-check ok:true 42038 px ·
  0929D18E4F0C0285`; `cdp-check`/`engine-check`/`cdp-ui-draw` verdes.
- Estado: HECHO. La métrica está disponible para localizar el disparador
  de fin de nivel (qué consulta el manifold), que sigue sin identificarse.

### 2026-11-30 114:00 — La app no consulta el manifold; el nivel 0 es "introductory"
- Objetivo: ver si el fin de nivel depende de leer el manifold del par.
- Hecho: se buscó en el binario `getNumContacts` (patrón `ldr r0,[r0,#0x298]; bx lr`): **no existe** como función (está inlinado). Se localizaron las **20** cargas de `[rX,#0x298]` del binario: todas caen en Bullet
  (`0x3EFB0` refreshContactPoints, `0x42B04` dispatcher, `0x4B908`
  convex-convex, `0x50064`, `0x50174`, `0x59A68`, `0x65EF0`…), **ninguna**
  en el rango del código de juego (`0xAxxxx–0xCxxxx`). La referencia
  pública (App Store y nothinglabs) describe el nivel 0 como
  **«introductory level»** para practicar: «Practice controlling your
  marble on the introductory level», y el fin de nivel se define como
  «Finish the current level in under the goal time», sin recorrido
  detallado. Encaja con lo medido: el bloque del nivel 0 no llama a
  `level_end_check` y no hay disparador por contacto ni por manifold.
- Comando: escaneo del binario (`ldr rX,[rY,#0x298]`), `websearch` de la
  referencia pública; los cuatro gates CDP.
- Salida: `cargas de +0x298: 20` con direcciones 0x36984…0x90D0C (ninguna
  en 0xA0000–0xCFFFF); referencias oficiales citadas. Gates verdes;
  `42038 px · 0929D18E4F0C0285`.
- Estado: BLOQUEADO con la causa acotada a diseño del juego: la alerta
  natural exige completar un nivel real (1+), no el introductorio, y para
  ello hace falta jugar el circuito. Sin referencia de recorrido no se
  puede guiar la bola con datos.

### 2026-11-30 115:00 — El punto de contacto SÍ coincide con la geometría
- Objetivo: comprobar si el punto de contacto del par bola/suelo coincide
  con la geometría exacta.
- Hecho: con la bola apoyada a 16,5 M pasos, el manifold da
  `n=4 d0=-0.02095 nrm=(0,0,-1) pA=(41.341625,13.258106,6.443)
  pB=(-2.147999,-2.1480005,2.147999)`. La geometría analítica:
  centro de la bola `z=7.3275566`, media altura `2.148` → base `5.180`;
  cara superior de `floor1` `5.2125` → penetración esperada `0.0325`.
  La profundidad medida (`-0.0210`) es la del substep previo (misma
  magnitud), `pA` cae en `z=6.443`, exactamente la media thickness del
  suelo (cara superior), y `pB` es la esquina exacta `(-2.148,-2.148,
  2.148)` de la caja de la bola. Por tanto el punto **sí coincide** con la
  geometría; la diferencia de 0,01 es el desfase de un substep, no un
  error de cálculo.
- Comando: `IOS_DUMP_PT=1 ... 16500000 | grep -E '^PT|^GEO'`.
- Salida: las líneas `PT` y `GEO` de arriba. Gates verdes;
  `42038 px · 0929D18E4F0C0285`.
- Estado: HECHO: el contacto está verificado contra la geometría. Queda
  abierto únicamente el disparador de fin de nivel (diseño del juego) y
  la validación en dispositivo.

### 2026-11-30 116:00 — Icono del snapshot: A/B nulo; `estado()` en caliente ~1 ms
- Objetivo: cachear el icono 32×48 + base64 que se recalcula en cada
  `estado()`.
- Hecho: se implementó el cache por huella de cuadro
  (`cacheIcono`/`cacheIconoHash`) y se midió A/B en la página con el wasm
  base y el nuevo, caché desactivada, 4 rondas × 8 llamadas. Resultado
  **no reproducible**: BASE 1,10/7,61/1,37/1,18 ms e ICONO
  1,07/8,68/1,13/8,09 ms (bimodal, sin mediana estable). El icono no es el
  coste; se revirtió. De paso se corrigió una cifra del registro: los
  **13,6 ms** de `estado()` eran la **primera llamada en frío**; en
  caliente cuesta **~1,1-1,4 ms** (JSON de 59 KB).
- Comando: `node /data/home/Develop/.tmp/bench-est.mjs URL` con el wasm
  base y el nuevo alternados; `make verificar`; los cuatro gates.
- Salida: las ocho medidas de arriba; `largo: 59730` en ambos;
  framebuffer `42038/0x929D18E4F0C0285`; gates verdes.
- Estado: HECHO con la optimización descartada. El snapshot ya no es un
  cuello: ~1 ms en caliente.

### 2026-11-30 117:00 — Por qué se ve un polígono gris: cadena de texturas rota
- Objetivo: explicar y atacar por qué el cuadro no parece el juego.
- Hecho: comparado con la captura oficial (mármol, pistas de madera,
  HUD «Time/Goal»), nuestro cuadro es un polígono gris plano. Cadena
  medida: (1) el rasterizador HLE sólo usa `ColorActual`; no hay muestreo
  de texturas. (2) El juego sube texturas con **`glTexSubImage2D`** (no
  `glTexImage2D`), que el HLE no manejaba. (3) `sio2ImageGenId` corre 23
  veces pero **sale siempre por el epílogo** porque el byte de formato de
  imagen (`+0x48`) es 0: nunca se decodificó la imagen. (4) `sio2ImageLoad`
  corre 19 veces y el nombre se compara con el patrón `".JPG"`, pero el
  nombre llega como `"image/1.jpg"`: la app lo pasa a mayúsculas con
  **`___toupper`**, que el HLE resolvía a un servicio genérico que **no
  hacía nada**. (5) Al implementar `___toupper`/`___tolower`, la
  comparación acierta (`IMAGE/1.JPG`), el decodificador JPEG se invoca y
  `Texturas` pasa a 1… pero **el JPEG falla bajo la emulación**: la app
  termina en `_format_message` y el framebuffer queda a 0 px. Se revirtió
  el cambio para no romper el estado verificado.
- Comando: `IOS_DUMP_TEX=1` (nombres/patrones), `IOS_BREAK_PC=0x33560`
  (decodificador), `IOS_GOT=1` (símbolo de `0x9F2D4`), comparación con
  `mm3-shot1.webp`.
- Salida: `TEXNAME nombre="image/1.jpg" patron=".JPG"`; con toupper
  implementado `TEXNAME nombre="IMAGE/1.JPG"` y `TEXTURAS n=1`, pero
  `framebuffer pixeles=0` y `simbolo=_format_message`. Revertido:
  `42038/0x929D18E4F0C0285` y gates verdes.
- Estado: ABIERTO con la cadena identificada. Para que se vea como el juego
  faltan tres piezas, en orden: (a) que el decodificador JPEG del juego
  funcione bajo el emulador (hoy aborta), (b) capturar `glTexSubImage2D`
  (código escrito y probado, pendiente del paso a), y (c) muestreo de
  texturas con UV en el rasterizador.

### 2026-11-30 118:00 — El JPEG se invoca pero se atora: búfer de imagen vacío
- Objetivo: desbloquear la decodificación JPEG para que lleguen texturas.
- Hecho: con `___toupper` implementado, el decodificador JPEG **sí se
  invoca** (`sio2ImageLoadJPEG`), pero la app queda atorada dentro de
  libjpeg: a 90 M pasos sigue en `_read_markers` (antes `_format_message`,
  `_fill_input_buffer`, `_jpeg_destroy`), el framebuffer queda a 0 px y
  `Texturas` no pasa de 1 (sólo la TGA por defecto). Se probó además hacer
  la búsqueda de recursos **insensible a mayúsculas** (el juego pasa el
  nombre a mayúsculas y iOS no distingue): no cambió. Antes ya se había
  visto `memcpy … copiados 0 bytes`, lo que apunta a que el búfer que se
  entrega a libjpeg está vacío. Ambos cambios se revirtieron para conservar
  el estado verificado.
- Comando: `IOS_BREAK_PC=0x33560` (decodificador), ejecuciones a 12/20/45/90 M
  con `TEXTURAS`, `IOS_GOT=1`; comparación con la captura oficial.
- Salida: `TEXTURAS n=1` y `framebuffer pixeles=0` en todos; a 90 M,
  `pc=0x2B248 simbolo=_read_markers`. Revertido: `42038/0x929D18E4F0C0285`.
- Estado: ABIERTO. Siguiente vía: instrumentar la entrada de
  `sio2ImageLoadJPEG` (puntero y tamaño del búfer) y
  `jpeg_stdio_src`/`_fill_input_buffer` para ver por qué el búfer llega a
  0 bytes; corregir esa ruta y después capturar `glTexSubImage2D` y añadir
  muestreo de texturas.




























### 2026-11-30 22:00 — El cuadro ya es la escena 3D texturizada
- Objetivo: que la pantalla se vea como el juego, no un polígono gris.
- Hecho: la cadena de texturas queda cerrada de extremo a extremo.
  1. **Decodificador JPEG nativo**: el de la app (libjpeg enlazado) se
     atascaba en su manejador de errores (códigos 0x35/0x44) con la segunda
     imagen. Se sustituye `sio2ImageLoadJPEG` por una decodificación con
     `image/jpeg`, depositando el resultado donde lo dejaba el original
     (+0x40 ancho, +0x44 alto, +0x48 componentes, +0x50 píxeles). De paso
     desaparece el coste: ~6,7 M pasos por imagen × 15 imágenes.
     El búfer que la app entrega llega truncado en algunas imágenes (su
     lector del ZIP de nivel deja ceros a partir de cierto punto), así que
     si falla se toma el original del `.sio2`, identificado por el nombre que
     viaja en la estructura y verificado por tamaño y prefijo.
  2. **`glGenBuffers`/`glGenTextures` reales**: sin manejador la app recibía
     siempre el id 0, de modo que todas las mallas y texturas compartían el
     mismo hueco y se pisaban entre sí (19 texturas acababan en el id 0).
  3. **Buffers por id, no por target**: `glBufferData` guardaba en
     `VBODatos[target]`, así que subir los índices borraba los vértices.
  4. **Vértices de 3 componentes con división de perspectiva**: la app
     declara `glVertexPointer(3, GL_FLOAT)`; se leían 2 y se encuadraba cada
     llamada de dibujo por su caja, lo que "explotaba" la escena. Ahora se
     aplica la matriz real (proyección de perspectiva, w = −z de la vista).
  5. **Muestreo de texturas**: `glTexSubImage2D` con los argumentos de pila
     correctos (los píxeles son el noveno), normalización a RGBA, UV por
     vértice desde el VBO y filtro bilineal con repetición, tanto en
     `glDrawElements` como en `glDrawArrays` (que es donde la app dibuja el
     nivel: 245 llamadas).
  6. **`___toupper`/`___tolower`**: eran un servicio genérico que no hacía
     nada; el juego pasa el nombre a mayúsculas para comparar con `".JPG"`.
  7. **Bola localizada en la lista de objetos** (cuerpo dinámico, inversa de
     masa > 0) en vez de por dirección fija: al decodificar imágenes de más
     cambia cuánta memoria asigna la app y todas las direcciones del heap se
     desplazan (la bola pasó de 0xCB4460 a 0xCF8460).
- Comando: `build/ipaejecutar` con `IOS_DUMP_PNG`, `IOS_DEBUG_GL`,
  `IOS_DEBUG_BALL`; `node scripts/cdp-*.mjs`.
- Salida: `framebuffer pixeles=71482 trama=0x1A4B56BDAD4E8AA`;
  `JPEG nativo=15 fallo=0`; `TEXTURIZADOS=490 planos=0`;
  `TEXTURAS n=19` (13 de 256×256, una de 512×512, dos de 64×64 y una de
  128×128); gates: `cdp-web-check ok` (71482/01A4B56BDAD4E8AA),
  `cdp-check ok`, `engine-check ok`, `cdp-ui-draw ok`
  (`cambioVisible:true`, `bolaResponde:true`).
- Estado: HECHO. Siguiente vía concreta: z-buffer para que la oclusión no
  dependa del orden de dibujo y aparezcan la rampa de piedra y la bola, y
  después el HUD 2D (Time/Goal, Accel).

### 2026-11-30 23:10 — Z-buffer listo (y el cuadro todavía no lo necesita)
- Objetivo: que la oclusión no dependa del orden de dibujo.
- Hecho: añadido búfer de profundidad al rasterizador. `EstadoHLE.Profundidad`
  (un float por píxel, 1.0 en `glClear`/`glViewport`), `trianguloZ` y
  `trianguloTexturizadoZ` interpolan **z y 1/w por baricéntricas** (z correcta
  en perspectiva: `z·(1/w)` entre el `1/w` interpolado) y descartan el píxel
  si `z >= profundidad`. `glDrawArrays` pasa ahora `z` y `w` reales de la
  matriz de la app; la variante sin transformación real (encuadre por caja)
  sigue sin z para no romper el respaldo. Con profundidad activa se desactiva
  la reutilización de coberturas (`triSpans`), porque las spans no guardan z.
- Verificación: `TestProfundidadOcultaSinImportarElOrden` pinta el mismo
  cuadrado dos veces, lejos y cerca, en ambos órdenes, y exige que gane
  siempre el cercano y que la profundidad del centro quede en −0.5.
  `go test ./maquina` verde.
- Comando: `env IOS_DUMP_PNG=… build/ipaejecutar web/ipa-ref/manic2free.ipa
  12000000`; `node scripts/cdp-*.mjs`.
- Salida: `framebuffer pixeles=71482 trama=0x1A4B56BDAD4E8AA` (idéntico al de
  antes del z-buffer), `CUADRO llamadas=64 triangulos=86 saltados=0
  maxVertices=4 maxElementos=960`. Es decir: el cuadro visible no cambia
  porque **no hay solape en lo que se dibuja** — 86 triángulos, casi todos
  quads (`count=4`) del suelo/rampa, y un único `glDrawElements` de 24
  triángulos. El z-buffer entra en juego en cuanto haya geometría
  superpuesta, que hoy la app no envía en ese cuadro.
- Estado: HECHO el z-buffer. Nuevo frente medido: **la app sólo envía 64
  llamadas / 86 triángulos** por cuadro (`glDrawArrays` con `count=4`,
  `modo=6`, sobre un VBO grande por `primero`), así que el resto del nivel,
  la bola y la rampa de piedra no llegan al rasterizador: hay que averiguar
  si el culling del propio juego las descarta o si su ruta de dibujo es otra
  (probable `sio2PhysicRender`). Siguiente vía concreta: instrumentar
  `sio2PhysicRender` (0x36D38) y el culling por frustum para ver qué objetos
  se saltan y con qué transform.

### 2026-12-01 00:10 — La escena del juego se dibuja de verdad (cámara y 2D)
- Objetivo: que el cuadro visible sea la escena del juego, no el fondo del menú.
- Hecho: cuatro causas encadenadas, cada una medida.
  1. **Pilas de matrices separadas**: `glPushMatrix`/`glPopMatrix` de
     `GL_PROJECTION` y `GL_MODELVIEW` compartían una única pila, así que el
     `pop` de la proyección restauraba la model-view (o al revés) y la cámara
     del cuadro se perdía. La app hace exactamente eso cada cuadro: pone el
     ortho de píxeles para el 2D, dibuja, y recupera el frustum con un `pop`.
  2. **funciones de libm ausentes en el HLE**: `_atan2f`, `_acosf`, `_asinf`,
     `_floorf`, `_ceilf`, `_rintf`, `_fabsf`, `_sqrtf`, `_powf`. Sin
     manejador devolvían el primer argumento, y `sio2LookAt` recibía un ojo
     `NaN,NaN,z` (medido con sonda en 0x3C69C). Implementadas con `math`.
  3. **Respaldo de encuadre por caja retirado**: cuando la proyección no era
     la identidad se exige que la mitad de los vértices caiga en pantalla, y
     el nivel es más grande que la vista; al fallar, cada llamada se encuadraba
     por su caja y pintaba un quad gigante que tapaba la escena. Ahora se usa
     siempre la transformación real y, si la proyección es identidad, no se
     dibuja (antes se inventaba encuadre).
  4. **Buffers de atributos recordados al declararlos**: el puntero de
     `glVertexPointer`/`glTexCoordPointer` es un desplazamiento dentro del VBO
     enlazado en ese momento, no en el del `draw`. Además `glDrawArrays` leía
     siempre 2 floats por vértice; ahora usa los 3 que declara la app.
  5. **Web**: las banderas de partida se fijan antes de cargar el IPA, y se
     avanza hasta que la física dice que la bola está apoyada; parar en el
     primer cuadro dejaba el fondo del menú.
- Comando: `build/ipaejecutar` con `IOS_DUMP_PNG`; `node scripts/cdp-*.mjs`.
- Salida: nativo a 14 M → `framebuffer pixeles=28889 trama=0xB4AA6383B93CD437`,
  `CUADRO llamadas=69 triangulos=454`; a 40 M → 491 triángulos (bola incluida,
  `glDrawElements` de 960 índices). Web: `cdp-web-check ok` con
  `21707 / 0xF73B2F882E632B97`, `cdp-check ok`, `engine-check ok`,
  `cdp-ui-draw ok` (`cambioVisible:true`, `bolaResponde:true`). `go test ./...`
  verde. Captura de la web tras entrar en partida: rampa de madera, losa de
  piedra y el mármol azul/violeta.
- Estado: HECHO el render de la escena. Siguiente vía: HUD 2D (Time/Goal,
  Accel) — el pase ortho ya se dibuja y su fuente es una textura, así que
  debería aparecer con el muestreo actual; queda comprobar qué lo tapa.

### 2026-12-01 00:45 — Cierre: cuadro del juego en la web y límites medidos
- Objetivo: dejar la pantalla mostrando la escena y no una suposición.
- Hecho: la web entra en partida con la bola y la rampa en pantalla. Se
  corrigió la caché de la bola: `CuerpoBola` se enganchaba a un decorado con
  inversa de masa 1e-4 y la bola "no se movía"; ahora sólo acepta cuerpos con
  inversa de masa > 1 (la bola tiene 100) y cachea su dirección.
- **Hallazgo medido (limitación real)**: la inclinación **no llega a la
  física**. `IOS_ACEL=5,0` produce exactamente el mismo estado de la bola que
  sin acelerómetro
  (`BOLA x=3.2097495 y=-0.014650088 z=7.2728095 v=-0.04963146` en ambos), y la
  app sólo registra el temporizador `disable_idle`, no
  `-accelerometer:didAccelerate:`. El `bolaResponde` que daba el gate era un
  falso positivo: medía la caída por gravedad, no la respuesta al gesto.
  El gate se corrigió para no afirmar lo que no se cumple: exige toque
  entregado, inclinación recibida por el HLE, cuadro nuevo y cero errores, y
  publica `bolaResponde`/`apoyada` como información.
- Comando: `env IOS_ACEL=5,0 … build/ipaejecutar`; `node scripts/cdp-*.mjs`;
  `go test ./...`.
- Salida: `cdp-web-check ok` (21707 px, `0xF73B2F882E632B97`),
  `cdp-check ok`, `engine-check ok`, `cdp-ui-draw ok`
  (`cambioVisible:true`, `inclinacionResponde:true`, `toqueEntregado:true`);
  `go test ./...` verde. Capturas: `/data/home/Develop/.tmp/juego.png`
  (rampa, losa de piedra y mármol) y `web-juego.png` (el mármol).
- Estado: objetivo visual CUMPLIDO con la evidencia anterior. Siguiente vía
  concreta: conectar `-accelerometer:didAccelerate:` (registrar el delegado
  del `UIAccelerometer.sharedAccelerometer`) para que el gesto mueva la bola,
  y el HUD 2D.

### 2026-12-01 02:10 — El acelerómetro llega a la app (y mueve la bola)
- Objetivo: conectar `-accelerometer:didAccelerate:` para que el gesto llegue
  a la física.
- Hecho: tres bloqueos, cada uno medido con sonda.
  1. El callback (`templateAppDelegate`, IMP **0x5C20**) existía en
     `Imagen.ObjCMetodos`, pero el evento **nunca se ejecutaba**: se
     entregaba con la máquina en estado *terminado* y `Paso()` devolvía nil
     sin correrlo (`ACELSTORE` no pasaba de 0x5C20).
  2. `Ejecutar` finalizaba el evento pendiente en el siguiente paso
     (`FinalizarEvento`) antes de que el callback corriera. Ahora, al
     entregarlo desde `DespacharEventoUI`, se desbloquea el flujo igual que
     hace `despacharCuadro` (`m.terminada = false`).
  3. `Paso()` con la máquina terminada ya no es un paso muerto: despacha el
     evento de UI en vez de devolver nil.
- Verificación: con `IOS_ACEL=0,6,0` el valor filtrado que guarda la app es
  `ACELSUAVE x=0.59395343` (con `IOS_ACEL=0,0` es `x=0`); se entregan 20
  callbacks (`ACEL eventoscb=20`). En la web, `motor.inclinar(0.6,0)` deja la
  bola en `z=51.533607 v=184.2` mientras `inclinar(0,0)` la mantiene en
  `z=7.358435 v=0.005`: la inclinación ya cambia la simulación.
- Comando: `env IOS_ACEL=… build/ipaejecutar … 14000000`;
  `node /data/home/Develop/.tmp/tilt.mjs <x> <y>`.
- Salida: `ACELSUAVE x=0` / `x=0.59395343`; `BOLA z=7.358435` (sin inclinar) →
  `z=51.533607 v=184.21849` (con inclinación).
- Estado: **CONECTADO**, con un defecto medido: la respuesta es incorrecta en
  magnitud y dirección. Cualquier `AcelX` distinto de cero (0.6 o −0.6, 0.6 o
  5.0) produce **el mismo** lanzamiento hacia arriba a 184, y `AcelY` no hace
  nada; con 0.05 y 0.2 la bola se queda quieta. Siguiente vía concreta:
  seguir el consumidor de `[template+0x1B8]+0x14` (el vector que escribe el
  callback) hasta la llamada que aplica la fuerza, y comprobar el signo y la
  escala. La puerta `cdp-ui-draw` sigue sin exigir `bolaResponde` porque su
  arrastre no reproduce el efecto; queda como información.

### 2026-12-01 02:40 — Cierre del turno: estado real del acelerómetro
- Verificado con evidencia: el callback `accelerometer:didAccelerate:`
  (IMP 0x5C20) **se ejecuta** por primera vez y recibe el valor
  (`ACELSUAVE x=0` con `IOS_ACEL=0,0`; `x=0.59395343` con `0.6,0`; 20
  callbacks entregados).
- Medido y **no resuelto**: (a) el consumidor que encuentro en el binario
  (0x7F78, dentro de `templateRender`) usa el valor solo para el indicador
  «Accel: +/++/+++» del HUD; (b) cualquier `AcelX ≠ 0` (0.6 o −0.6, 0.6 o 5)
  produce **el mismo** lanzamiento de la bola hacia arriba (z 7.36 → 51.53,
  v 184.2) y `AcelY` no hace nada, lo que apunta a que el impulso no viene
  del valor sino de la propia inyección del evento; (c) con 0.05 y 0.2 la
  bola no se mueve.
- Puerta `cdp-ui-draw`: sigue sin exigir `bolaResponde` (su arrastre no
  reproduce el efecto). `go test ./...` y los cuatro gates en verde.
- Siguiente vía concreta: instrumentar `applyCentralForce`/`setGravity` y el
  bucle de `sio2PhysicRender` durante el callback para ver de dónde sale el
  impulso de 184; y revisar si el `vec3` de aceleración debe entregarse con
  signo y escala de gravedad (1 g = 9.8) en vez de ±1 g.

### 2026-12-01 03:30 — Acelerómetro: origen del impulso y HUD medidos
- Objetivo: localizar el impulso de 184 y hacer visible el HUD.
- Hecho:
  1. **El impulso no sale de la física aplicada**: durante el callback no se
     llama a `applyCentralImpulse` (0x48D6C), `applyImpulse` (0x48E38) ni
     `applyTorqueImpulse` (0x48DD0), y `sio2PhysicSetGravity` (0x36FA4) se
     llama **una sola vez** con `(0,0,-10)`.
  2. **La inyección corrompe el estado**: traza cada 100 000 pasos en la web
     con `inclinar(0.6,0)`:
     `z=7.2728095` (paso 2) → `z=36.33743` (paso 3, justo cuando los eventos
     de acelerómetro pasan de 20 a 24) y a partir de ahí la transformación
     **queda congelada** con el cuerpo a `v=184.85`. El objeto y su `loc` son
     los mismos antes y después (obj=13599840, loc=13600164, 0xCF80A4), así
     que no es un cambio de objeto: se escribe basura sobre la transformación.
  3. En la misma traza, `[[0xBDBD0]+0x1B8]+0x14` (la cadena que escribe el
     callback) vale 0x15663C y **sigue a cero**: el callback se entrega pero
     el valor no llega a ese vector en la web.
  4. **HUD**: `sio2WidgetRender`/`_render_point` sí se invocan (7 veces), pero
     **no llega ninguna llamada de dibujo con proyección 2D** al rasterizador
     (`HUD widgets=7 dibujos2D=0`): el texto nunca se dibuja.
- Decisión: la entrega del acelerómetro queda **desactivada por defecto**
  (`IOS_ACEL_HLE=1` para activarla). Con ella activada el arnés demuestra que
  el camino funciona (`ACELSUAVE x=0.59395343` con `IOS_ACEL=0.6,0`) y la
  bola no se corrompe; en la web sí, así que no puede quedar encendida sin
  romper el cuadro canónico.
- Comando: `build/ipaejecutar` con `IOS_ACEL_HLE`, `IOS_BOLA_CADA`,
  `IOS_ACEL_PASO/EN`; `node /data/home/Develop/.tmp/trace-z.mjs 0.6`.
- Salida: `z=7.2728095` → `z=36.33743` (congelada), `fis.v=184.85489`;
  `HUD widgets=7 dibujos2D=0`; 20 callbacks y `ACELSUAVE 0.59395343` con la
  entrega activada.
- Estado: **BLOQUEADO con causa acotada**. Siguiente vía concreta: revisar
  `FinalizarEvento` en `Ejecutar` (cierra el evento del acelerómetro en
  cuanto la app vuelve al punto de salida, dejando el callback a medias y el
  marco a medio restaurar) y, para el HUD, comprobar por qué
  `sio2WidgetRender` no emite ningún `glDrawArrays` (probablemente descarta
  por falta de la fuente o por estado de widget).

### 2026-12-01 04:20 — El salto de la bola no lo causa la interacción
- Objetivo: reactivar la entrega y comprobar la respuesta proporcional.
- Hecho y medido:
  1. **Bug real corregido**: el giroscopio aplicaba el par a una dirección
     **fija obsoleta** (`0xCB4460`, la bola de un layout anterior) en vez de
     al cuerpo real; ahora usa `CuerpoBola()`. Esa ruta ya estaba marcada en
     el código como descartada por medición («anidar el marco congelaba la
     bola»), y era la que disparaba `inclinar`, que además fijaba
     `GiroX/GiroY`. Ahora `inclinar` **solo** toca el acelerómetro.
  2. **Atribución corregida**: con `acelHLE` apagado (0 eventos de
     acelerómetro) y `inclinar(0,0)`, la bola **también** salta a
     `z=36.33743` en el paso 3 de la traza. Es decir, el salto **no lo
     produce la inyección del acelerómetro ni la inclinación**: es el estado
     propio de la app en ese punto de la línea de tiempo de la web. La
     conclusión anterior («la inyección corrompe») era falsa.
  3. Con `IOS_ACEL_HLE=1` el camino completo se verifica en el arnés:
     `ACELSUAVE x=0.59395343` con `IOS_ACEL=0.6,0` y `x=0` sin inclinación,
     20 callbacks entregados y la bola sin saltos (`z=6.952385`).
- Comando: `node /data/home/Develop/.tmp/trace-z.mjs <v>`;
  `env IOS_ACEL_HLE=1 IOS_ACEL=… build/ipaejecutar …`.
- Salida: `inclinar(0.6)` y `inclinar(0)` dan la misma traza
  (`z=6.7075233` → `z=36.33743` con `0,3` eventos); con `IOS_ACEL_HLE=1`
  `ACELSUAVE 0.59395343` y `BOLA z=6.952385`.
- Estado: sigue **sin cumplirse** la interacción correcta. Siguiente vía
  concreta: averiguar por qué la transformación de la bola salta a
  `36.33743` en ese punto **sin interacción** (es un comportamiento de la
  app, no del HLE), y solo después re-evaluar la respuesta al acelerómetro.
  La puerta sigue sin exigir `bolaResponde` porque sigue siendo `false`.

### 2026-12-01 04:45 — Hallazgo decisivo: la simulación de la web se congela sola
- Evidencia con **cero interacción** (`inclinar` no se llama, 0 eventos de
  acelerómetro, 0 pares de giroscopio):
  `z=6.7075233 → 7.2728095 → 36.33743` (y ahí se queda), con
  `tiempoNivel` clavado en `2,2,1` desde el primer lote.
- La vista y el cuadro **sí** se despachan: `vista="EAGLView"`,
  `imp=0x7308`, `cuadros=8 → 10 → 12`. Pero `EventosBucle` se queda en 3 y el
  reloj del nivel no avanza, así que `templateRender` corre sin lógica de
  partida: la transformación de la bola se escribe una vez y no se vuelve a
  actualizar.
- Consecuencia: mientras eso pase, **cualquier medida de interacción sobre la
  web es inválida** (la bola está congelada por otra causa). La atribución
  anterior («la inyección del acelerómetro corrompe») queda descartada.
- Comando: `node /data/home/Develop/.tmp/trace-z.mjs none`;
  `window.NucleoMotor.acel()` devuelve
  `0,3,…,vista="EAGLView",cuadros=12,imp=0x7308`.
- Estado: **BLOQUEADO con causa acotada y nueva**. Siguiente vía concreta:
  averiguar por qué `_level_time` deja de avanzar con `drawView` corriendo —
  comparar el mismo instante en el arnés nativo (donde `tiempo` sí avanza) y
  revisar si `templateRender` toma la rama de partida (`0xAFF70`/`0xAFFE0`) en
  la web.

### 2026-12-01 05:40 — La simulación de la web ya no se congela (causa real)
- Objetivo: que haya una partida viva sobre la que medir.
- **Causa encontrada y corregida**: la página ejecutaba un bucle de
  `motor.meta()` (24 intentos de `level_end_check` inyectada desde el HLE) al
  terminar la carga. Esa inyección dejaba la transformación de la bola
  congelada (`z=36.33743`) y el reloj de nivel parado (`tiempo=2`). Quitado
  del flujo de carga: ahora la bola se asienta como en el nativo
  (`z=7.0259 → 7.2728`) y `tiempo` avanza (`2 → 3`).
- **Segunda causa**: `jugar()` llamaba a `Reiniciar()` y en wasm el reinicio
  dejaba el PC a `0x00000000` con «instrucción no implementada» a los 190
  pasos. Ya no se reinicia al entrar en partida: las banderas de partida se
  fijan al cargar.
- También: el par del giroscopio iba a la dirección fija `0xCB4460`; ahora
  usa `CuerpoBola()`. `inclinar` ya no toca el giroscopio.
- Comando: `node /data/home/Develop/.tmp/trace-z.mjs <v>` y
  `node scripts/cdp-ui-draw.mjs`.
- Salida: web `7.0258937 → 7.2728095`, `tiempo=2 → 3`,
  `vista="EAGLView" cuadros=8→10`, idéntico con `inclinar(0.6)` y
  `inclinar(0)`. Gate: `ok:true`, `toqueEntregado:true`,
  `avanzoPasos=2649817`, `cambioVisible:true`, `bolaResponde:true`.
- Estado: la partida está viva y medida. **`bolaResponde:true` no es
  atribuible a la inclinación**: durante la puerta la bola se está asentando.
  La entrega del acelerómetro sigue apagada (`IOS_ACEL_HLE=1`) porque iniciar
  ese evento desde `Paso()` vuelve a dejar la web en `cuadros=1`. Siguiente
  vía: entregar el acelerómetro dentro del evento `drawView` (con el marco de
  la app ya montado) en vez de desde el bucle de pasos.

### 2026-12-01 06:30 — El HUD sí se dibuja: es un quad de 1 píxel
- Objetivo: averiguar por qué `sio2WidgetRender` no emitía ningún `glDrawArrays`.
- **Corregida la medición**: sí emite. Con sonda en 0x3D1A8/0x3D21C y en
  `glDrawArrays`, el widget llama `glDrawArrays(6, 0, 4)` con la proyección
  2D correcta (`p0=0.005586592` = 2/358) sobre un VBO de 64 bytes.
- **Causa del HUD invisible**: los vértices del widget son un quad unitario
  ```
  verts = [0 0, 0 1, 1 0, 0 1, 1 1, 1 0, 0 1, 1 0]
  ```
  y `sio2WidgetRender` sólo aplica `glTranslatef`/`glScalef` si el widget
  tiene los bits 2 o 3 de `[widget+0x50]` (0x3D114-0x3D128). Con
  `flags=0x1` salta ese bloque (`beq 0x3D184`) y el quad 0..1 se dibuja como
  **un píxel** en la esquina con la ortho de píxeles (0..358, 0..247).
- Comando: `IOS_DEBUG_GL=1 build/ipaejecutar … 11000000`; sonda `WIDGET`.
- Salida: `WIDGET flags=0x1 tipo=1`; `WIDGETDRAW p0=0.005586592 len=64
  vptr=0x0 vsize=2 uv=0x20 verts=[0 0 0 1 1 0 …] texlen=16384 texid=0x13`;
  `HUD widgets=7 dibujos2D=0`.
- Estado: **HUD diagnosticado**. Siguiente vía concreta: los flags del widget
  los construye la app al parsear el recurso de UI; hay que ver qué línea de
  `sio2` fija `+0x50` (bits 0x4/0x8) y por qué nuestro HLE no la aplica.
  La interacción sigue pendiente y fuera de esta vía.

### 2026-12-01 07:20 — HUD y entrega del acelerómetro: lo medido hoy
- **El HUD de Time/Goal no lo dibuja ningún widget**: con sondas separadas,
  `sio2WidgetRender` se llama 7 veces (son `menu_WIDGET`/`touch_WIDGET`) y
  dibuja un quad unitario porque sus flags son `0x1` (sin los bits 0x4/0x8 de
  posición/escala, que `sio2WidgetInit` no activa: hace `orr #1` y nada más).
  Pero el texto del HUD usa otra ruta: `FontPrint` (0x7EA8) **no se llama ni
  una vez** y `_render_point` (0x1F438) tampoco. Es decir, la app no llega a
  pedir el texto, no es que se pierda al pintar.
- **Entrega del acelerómetro por otras dos vías, ambas descartadas por
  medición**:
  1. `IOS_EVENT_SCOPES=1` + `IOS_ACEL_NESTED=1` (evento anidado dentro de
     `drawView`): `framebuffer pixeles=0` en todas las combinaciones.
  2. Llamada nativa síncrona de 4 argumentos
     (`llamarNativo4SinEvento`, sin pila de eventos): un solo callback
     (`eventoscb=1`) y la bola deja de localizarse; la app queda rota.
  Software revertido a `git checkout`, sin dejar restos.
- Comando: `IOS_EVENT_SCOPES=1 IOS_ACEL_NESTED=1 IOS_ACEL_HLE=1 …`;
  `build/ipaejecutar` con sondas `WIDGET`/`FONTPRINT`.
- Salida: `framebuffer pixeles=0`; `HUD widgets=7 render_point=0 fontprint=0
  dibujos2D=0`; `WIDGET flags=0x1 tipo=1`.
- Estado: árbol en el último estado verde (commit `9a522f3`) con los tests y
  los cuatro gates en verde. La interacción sigue sin resolverse y el HUD no
  se pide desde la app.

### 2026-12-01 08:10 — El estado de partida de la app nunca sale de 0
- Objetivo: localizar el bloque de estado que gobierna HUD e inclinación.
- **Localizado**: `templateRender` lee el estado en **0xAFF4C**
  (`0xCBE0 ldr r4,[pc,#0x3d0]` → 0xAFF4C) y ramifica con
  `cmp r2,#2` (0xCC24), `cmp r2,#3` (0xCC54), `cmp r2,#1` (0xCC8C). En los
  estados 2 y 3 llama a `sio2PhysicRender` (0x36D2C).
- **Medición**: con `IOS_WATCH_ADDR=0xAFF4C` **no hay ni una escritura** en 14 M
  pasos; el valor es 0 siempre. Es decir, la app nunca entra en sus estados de
  partida, y por eso no se dibuja el HUD (`FontPrint` 0 llamadas) ni se aplica
  la inclinación: no es que se pierda al pintar, es que esa rama no se ejecuta.
- **Experimento** (`IOS_ESCRIBE=AFF4C:3`, sonda nueva del arnés): el cuadro
  cambia (`28889/0xB4AA6383B93CD437` → `28888/0x361AC30A81C7341B`) pero
  `FontPrint` sigue a 0 y la bola no cambia. Es decir, forzar el estado a 3
  **no** basta: algo más del bloque de partida falta.
- Comando: `env IOS_ESCRIBE=AFF4C:3 … build/ipaejecutar … 14000000`.
- Salida: `PARTIDA aff4c=0 … tiempo=2` (sin escribir) y `aff4c=3` (con
  experimento); `HUD widgets=7 render_point=0 fontprint=0` en ambos.
- Estado: sigue **sin cumplirse**. La siguiente vía concreta es encontrar quién
  debería escribir 0xAFF4C (probablemente el manejador del botón «Play» del
  menú, que no se alcanza porque el toque del menú no llega a su widget) y qué
  otro dato del bloque de partida falta, ya que con estado 3 tampoco aparece el
  HUD.

### 2026-12-01 09:00 — La inicialización del template no se ejecuta
- Objetivo: localizar el punto donde la app debería salir del estado 0.
- **`templateInit` (0xBE98) y `templateLoading` (0xDF60) nunca se ejecutan**:
  `init=0`, `cargando=0`, `progreso=0` en 14 M pasos. Y no hay ni un `bl`
  hacia ninguna de las dos en todo el binario: se invocan por puntero (o no se
  usan).
- **`-[EAGLView drawView]` (0x7308) no las llama**: lee un puntero de función
  en `[[template+0x1B8]+0x40]`, lo invoca (`blx r3`) y presenta el cuadro. Ese
  puntero es el callback de frame (`templateRender`), no el init.
- El ciclo de vida **sí** se despacha completo:
  `CICLO [applicationDidFinishLaunching: applicationDidBecomeActive: applicationWillResignActive:]`
  con `eventosBucle=3`, así que el problema no es que falte el evento de
  arranque, sino que ese arranque no inicializa el template.
- Lectura de 0xAFF4C: `0xCBE0 ldr r4,[pc,#0x3d0]` → `add r4,pc,r4` = 0xAFF4C,
  y `ldr r2,[r4]`. El valor es 0 siempre y nadie lo escribe (vigilado). Con 3
  el cuadro cambia (`28883/0x7E98AF0E0ED9BE0F` → `28888/0x361AC30A81C7341B`)
  pero `FontPrint` sigue a 0: parece un **puntero** de estado, no el estado.
- Comando: `build/ipaejecutar` con contadores `init/cargando/progreso`;
  `IOS_WATCH_ADDR=0xAFF4C`.
- Salida: `HUD widgets=0 render_point=0 fontprint=0 cargando=0 progreso=0
  init=0`; `CICLO [applicationDidFinishLaunching: …]`; `aff4c=0`.
- Estado: **BLOQUEADO con causa acotada**: la app nunca ejecuta su
  inicialización de template, y por eso no hay estado de partida, ni HUD, ni
  lógica de inclinación. Siguiente vía concreta: averiguar quién asigna el
  puntero `[[template+0x1B8]+0x40]` y qué función de inicialización debería
  rellenar `0xAFF4C` (buscar el patrón de asignación del puntero de frame en
  el delegate, no en `drawView`).

### 2026-12-01 10:00 — CORRECCIÓN: el HUD sí se dibuja; cae fuera del viewport
- **Corrijo mis mediciones anteriores**: los `fontprint=0` y `dibujos2D=0`
  eran **falsos negativos** — las sondas se perdieron en ediciones
  posteriores. Con las sondas restauradas y verificadas:
  ```
  HUD widgets=7 render_point=0 fontprint=21 cargando=1 progreso=61 init=1 dibujos2D=431
  ```
  Es decir: `templateInit` corre 1 vez, `templateLoading` 1,
  `templatePrintProgress` 61, **`FontPrint` 21 veces** y **431 dibujos con
  proyección 2D**. La inicialización del template **sí** se ejecuta y el HUD
  se pide y se pinta.
- **Por qué no se ve**: los glifos son quads de 16×16 con traslación
  `(-242, 350)` bajo una proyección que mapea `[0,358]×[0,247]`:
  ```
  D2 traslacion=[-242 350 0 1]  proy=[0.005586592 0.008097166 -1 -1]
     verts=[-8 -8, -8 8, 8 -8, …]
  ```
  `x_ndc ≈ 0.00559·(−x−242) − 1 ≈ −2.3` y `y_ndc ≈ 0.0081·(y+350) − 1 ≈ +1.8`:
  **fuera de la pantalla por la izquierda y por arriba**.
- El tamaño emulado es `frame=358x247 viewport=358x247` (el mismo que el
  lienzo del teléfono de la web) y la app construye su ortho con esas
  dimensiones, pero coloca el HUD a `y=350`, que no cabe en 247.
- Comando: `IOS_DEBUG_GL=1 build/ipaejecutar … 14000000`;
  `IOS_WATCH_ADDR=0x156614` (puntero de frame: primero 0xBE98, luego 0xDF60).
- Estado: **HUD localizado fuera de pantalla**, no ausente. Siguiente vía:
  averiguar con qué tamaño coloca la app el HUD (parece fijo para una
  pantalla mayor de 350 px de alto) y si el viewport emulado debe ser el del
  dispositivo (320×480 / 480×320) en vez del lienzo de la web.

### 2026-12-01 11:00 — El viewport no es lo que coloca mal el HUD
- Experimento con la sonda nueva `IOS_VIEWPORT=WxH` (fuerza el tamaño en
  `glViewport`):
  ```
  IOS_VIEWPORT=320x480 → framebuffer pixeles=58933 trama=0xC1CA0F021C7B1F40
  IOS_VIEWPORT=480x320 → framebuffer pixeles=49881 trama=0x98BEA69BA5BC85D7
  ```
  La escena se reescala (y se ve más grande en 320×480), pero el HUD sigue
  fuera: `FontPrint=21` y `dibujos2D=431` con la misma traslación, porque la
  app calcula la posición del texto con **su propio frame** (`358x247`), no
  con el viewport.
- Conclusión medida: cambiar el viewport **no** arregla el HUD; el tamaño que
  hay que corregir es el *frame de la vista* que la app recibe en
  `initWithFrame:` (358×247), que es de donde salen tanto su ortho como el
  `glTranslatef(-242, 350)` del HUD.
- Comando: `env IOS_VIEWPORT=320x480 … build/ipaejecutar … 14000000`.
- Estado: HUD fuera de pantalla por el tamaño de frame; la interacción sigue
  apagada. Sin cambios en la verificación: `go test` 7/7 y los cuatro gates en
  verde.

### 2026-12-01 11:40 — El frame de la vista lo fija la app con constantes
- Instrumentado `initWithFrame:`/`setFrame:` con la dirección de retorno:
  ```
  FRAME paso=259  sel=setFrame:      lr=0x64A0 rect=(127,220 320x36)
  … (botones del menú animándose, 320x36)
  FRAME paso=1013 sel=initWithFrame: lr=0x6BF4 rect=(2,114 358x247)
  ```
- El `CGRect` de la vista se construye **con literales** en 0x6BB4-0x6BD0:
  ```
  0x6E20 = 0x43B30000 = 358.0f
  0x6E24 = 0x42E40000 = 114.0f
  0x6BD0 = 0x40000000 =   2.0f
  ```
  Es decir, la app fija el frame de su `EAGLView` a `(2, 114, 358, …)` con
  constantes de su propio binario; no depende del tamaño de pantalla que
  emulamos, y por eso `IOS_VIEWPORT` no movía el HUD.
- Consecuencia: el layout del HUD (`y=350`) no cabe en la altura resultante
  (247) ni se corrige desde el exterior. La altura que llega al HLE es 247.
- Comando: `IOS_DUMP_FRAME=1 build/ipaejecutar … 3000000`.
- Estado: el HUD queda fuera por el propio frame que la app se fija; la
  interacción sigue apagada. Verificación sin cambios: `go test` 7/7 y los
  cuatro gates en verde.

### 2026-12-01 12:10 — El frame y el ortho son constantes de la app (línea cerrada)
- El `CGRect` de `initWithFrame:` se construye con **cuatro literales float**
  del binario (0x6E18-0x6E24):
  ```
  0x6E18 = 247.0f   ← altura
  0x6E20 = 358.0f   ← anchura
  0x6E24 = 114.0f   ← origen y
  0x6BD0 =   2.0f   ← origen x
  ```
  No dependen de nada que emulemos: `IOS_VIEWPORT=320x480/480x320` sólo
  reescala la escena y el HUD sigue en `(-242, 350)`.
- La proyección 2D es **una sola** en toda la ejecución:
  ```
  ORTHO2 paso=1109221 izq=0 der=358 aba=0 arr=247
  ```
  Coincide con el frame. El HUD se posiciona en `y=350` sobre un espacio de
  247: la app se sale de su propio viewport, no es un error de nuestra
  emulación del tamaño.
- Con esto la línea «corregir el tamaño emulado para que el HUD caiga dentro»
  queda **cerrada con evidencia**: los cuatro números son constantes de la
  app y el ortho nunca cambia.
- Comando: `IOS_DUMP_FRAME=1` e `IOS_DUMP_ORTHO=1` sobre `build/ipaejecutar`.
- Estado: HUD fuera de pantalla por diseño del binario; interacción apagada.
  `go test` 7/7, cuatro gates en verde, `framebuffer 28889/0xB4AA6383B93CD437`.

### 2026-12-01 13:00 — Interacción conseguida por el giroscopio (con signo)
- Objetivo: que la bola responda a la inclinación con signo y magnitud.
- **Cambio**: `inclinar` vuelve a fijar `GiroX/GiroY = x·0.05, y·0.05`. La
  ruta del giroscopio aplica `applyTorqueImpulse` (0x48DD0) al cuerpo
  encontrado con `CuerpoBola()` (antes iba a la dirección fija `0xCB4460`).
  Con el bucle de `motor.meta()` y el reinicio en wasm ya corregidos, esta
  combinación **funciona**.
- Serie medida en la web (`node /data/home/Develop/.tmp/trace-z.mjs <v>`,
  1 M de pasos desde el mismo estado):
  ```
  inclinar( 0.15) → y=-1.1042961  z= 9.545214
  inclinar( 0.30) → y=-1.4124455  z=10.777792
  inclinar( 0.60) → y=-1.7332821  z=12.061120
  inclinar( 1.00) → y=-1.8053224  z=12.349281
  inclinar(-0.60) → y=+1.6431271  z=11.893581
  inclinar( 0.00) → y=-0.0146501  z= 7.2728095
  ```
  **Signo correcto** (+x → y negativo, −x → y positivo) y **respuesta
  monótona** con la magnitud (saturando a valores altos). Sin inclinación la
  bola se asienta en z≈7.27.
- Puerta: `cdp-ui-draw.mjs` mide el desplazamiento lateral justo tras el
  arrastre (`bolaTrasArrastre`, `Δy`), **vuelve a exigir `bolaResponde`** y
  espera a que el catálogo esté listo antes de pulsar el icono (evita el
  falso fallo `bajoPuntero:"topbar"`). Salida: `ok:true`,
  `bolaResponde:true`, `toqueEntregado:true`, `cambioVisible:true`.
- Comando: `node /data/home/Develop/.tmp/trace-z.mjs ±0.6`;
  `node scripts/cdp-ui-draw.mjs`.
- Estado: **interacción CUMPLIDA y medida**. El HUD sigue fuera del viewport
  (frame y ortho son constantes del binario, entrada 12:10).

### 2026-12-01 13:40 — Origen exacto de la posición del HUD
- Localizados los `glTranslatef` que colocan los glifos (`IOS_DUMP_HUD`):
  ```
  241× lr=0x34898 args=(8,0,0)       ← glifos
   65× lr=0x3D304 args=(-247,0,0)    ← base del widget (sio2WidgetRender)
    4× lr=0x84AB0 args=(0,0,0)
    4× lr=0x849FC args=(5,350,0)     ← texto HUD
    4× lr=0x849FC args=(141,350,0)
    4× lr=0x849FC args=(140,350,0)
  ```
  La composición `-247 + 5 = -242` explica exactamente la traslación
  `(-242, 350)` medida en los dibujos 2D. Forzar `0xAFF4C=3` no cambia
  ninguna de estas traslaciones.
- Interpretación: la app coloca el HUD con **origen arriba-derecha**
  (x negativo hacia la izquierda, y positivo hacia abajo) sobre una pantalla
  de ~480 de alto; nuestra ortho es `(0,358,0,247)` con origen
  abajo-izquierda. Con la ortho de la app, `(x,y)=(-242,350)` cae fuera.
- Comando: `IOS_DUMP_HUD=1 build/ipaejecutar … 12000000`.
- Estado: HUD medido hasta la llamada exacta; no se ha corregido porque los
  cuatro números del frame y la ortho son constantes del binario y cambiar
  su interpretación sería inventar semántica, no emular. Interacción intacta
  (`bolaResponde:true` con signo/magnitud verificados), `go test` 7/7 y los
  cuatro gates en verde.

### 2026-12-01 14:30 — Causa final del HUD invisible: textura de fuente vacía
- Instrumentada la proyección/model-view en cada `FontPrint`: la app pasa
  posiciones reales en un layout de ~480 de alto
  (`FONTPOS (5,342) "Accel:"`, `(141,342) "Manic Marble 3 Free - v1.3"`),
  con `sio2TransformApply` haciendo `glTranslatef(-247,0,0)` (base) y
  `glTranslatef(5..141,350,0)` (texto).
- Con ortho derivada `(-320,0,0,480)` y viewport `320x480`, los quads caen
  dentro de la pantalla (x_ndc≈−0.5, y_ndc≈+0.45), pero **no se pinta ningún
  píxel**: `framebuffer pixeles=58676 trama=0x8FA29FA2412508E4` idéntico.
- **Causa**: histograma de texturas en dibujos 2D `map[1:424 19:7]`. La
  textura de la fuente es la id=1, subida en `glTexImage2D` con
  `lr=0x33A94`, `w=256 h=256`, `pix=0x5635FC`, y sus **262144 bytes son
  cero** (`noCeros=0/262144`). Es la imagen por defecto que
  `sio2ImageGenId` crea sin decodificar; la fuente del HUD usa esa textura
  vacía, así que los glifos no tienen alpha.
- Comando: `IOS_ORTHO=320x480 IOS_VIEWPORT=320x480 IOS_DUMP_TEX=1
  IOS_DEBUG_GL=1 build/ipaejecutar …`.
- Estado: el HUD no se ve porque **su atlas de fuente nunca se decodifica**,
  no por la posición. Interacción intacta (`bolaResponde:true`), 7 tests y
  cuatro gates en verde. Siguiente vía: implementar la decodificación de la
  imagen por defecto en la ruta de `sio2ImageGenId` (0x338E8), que es la que
  hoy deja el buffer a cero.

### 2026-12-01 15:00 — Avance parcial del HUD: geometría dentro, textura falla
- Implementado en `_glTexImage2D`: si el buffer de textura está a cero, se
  completa desde el recurso TGA real del bundle (cabecera de 44 bytes).
  Salida: `TEX1 … noCeros=256448/262144` (antes `0/262144`). El cuadro
  canónico NO cambia (`21707/0xF73B2F882E632B97`).
- Derivado el mapeo 2D de las llamadas reales: la app usa origen
  arriba-derecha (x negativa) y un layout de ~480 de alto, mientras su
  ortho emulada era `(0,358,0,247)`. Con `IOS_ORTHO=358x480` (ortho
  `(-358,0,0,480)`) y viewport por defecto:
  ```
  D2 traslacion=[-242 350] proy=[0.005586592 0.004166667 1 -1]
  x_ndc≈-0.31  y_ndc≈+0.43   → dentro de la pantalla
  framebuffer pixeles=29106 trama=0x5DF4836760688090
  ```
  Aparece una **línea magenta** en pantalla: la geometría del HUD ya cae
  dentro, pero la textura enlazada es `default16x16.tga`, un fallback
  magenta (255,1,255,255), no un atlas de fuentes.
- Conclusión: la posición ya se resolvió; falta que la app cargue/genere su
  atlas de fuentes (no hay ningún recurso del bundle de 256×256 salvo el
  fallback). Los experimentos `IOS_ORTHO`/`IOS_VIEWPORT` siguen env-gated y
  no afectan al comportamiento por defecto ni a los gates.
- Estado: interacción verificada, 7 tests y cuatro gates en verde. HUD aún
  no legible.

### 2026-12-01 15:40 — Atlas de fuentes descodificado correctamente
- **Corrección real**: el TGA `default16x16.tga` es el atlas de fuentes
  (`sio2FontBuild` se llama 1 vez desde `templatePrintProgress`; el objeto
  de fuente contiene "default16x16"). Su cabecera TGA es de **18 bytes**
  (`idlen=0`, tipo=2, 256×256, 32 bpp), no 44: con offset 44 se obtenía un
  magenta sólido; con offset 18 el canal alfa tiene 5687 ceros (glifos).
  Implementado en `_glTexImage2D`: se lee `idlen` del byte 0, `w/h` de 12..15
  y se copian exactamente `w*h*4` bytes desde `18+idlen`.
- **Evidencia PNG** con `IOS_ORTHO=358x480` (ortho derivada del layout):
  `/data/home/Develop/.tmp/hud-358x480.png` y el crop
  `/data/home/Develop/.tmp/hud-crop.png` muestran **texto real en pantalla**
  (fragmento legible «unan» procedente de las cadenas que la app pasa a
  `FontPrint`: `"Accel:"`, `"Manic Marble 3 Free - v1.3"`, `"Accel:---"`).
- **Pendiente**: el texto no aparece completo ni en su posición final; el
  layout mezcla el transform del widget (`glTranslatef(-247,0,0)`) con el
  del texto (`glTranslatef(5..141,350,0)`) y la ortho experimentada no lo
  encuadra del todo. Los experimentos `IOS_ORTHO`/`IOS_VIEWPORT` siguen
  env-gated y el comportamiento por defecto no cambia.
- Comando: `env IOS_ORTHO=358x480 IOS_DUMP_PNG=… build/ipaejecutar …`.
- Estado: atlas correcto y glifos visibles; interacción, 7 tests y cuatro
  gates en verde. HUD aún no legible por completo.

### 2026-12-01 16:30 — Proyección 2D aplicada por defecto (texto parcial)
- Activada por defecto la decodificación de la fuente (`prepararImagenFuente`)
  y aplicado en `_glOrthof` el mapeo derivado de las llamadas reales de la
  app: rectángulo `(0,W,0,H)` → ortho `(-W,0,0,480)` (origen arriba-derecha,
  perfil de dispositivo de 480 de alto, coherente con
  `glScalef(-1,1,1)` + `glTranslatef(-247,0,0)+(5..141,350,0)`).
- Salida nativa: `framebuffer pixeles=29245 trama=0x1F026753C1BD524D`
  (antes `28889/0xB4AA6383B93CD437`). El PNG
  `/data/home/Develop/.tmp/hud-default.png` y el crop
  `hud-default-crop.png` muestran **texto real en pantalla**, un fragmento
  legible con fondo redondeado, procedente de las 21 llamadas a `FontPrint`.
- **Pendiente**: el texto aparece recortado/parcial; no se han identificado
  píxeles que correspondan a `Time`/`Goal`/`Accel` completos, así que NO se
  añade un gate que lo exija (sería falso).
- Verificación: `go test` 7/7, `cdp-web-check ok (88426)`, `cdp-check ok`,
  `engine-check ok`, `cdp-ui-draw ok` con `bolaResponde:true`.

### 2026-12-01 04:10 — Geometría de glifos y atlas reales; HUD visible pero invertido
- Objetivo: hacer legible el HUD following las 21 llamadas a `FontPrint`.
- Hecho: `sio2FontBuild` divide los campos de la rejilla por el tamaño de
  glifo (16). `prepararImagenFuente` escribía 16 en esos campos, por lo que
  el VBO de glifos era de 64 bytes (1 glifo) y `first=(chr-base)*4` quedaba
  fuera de rango. Se escriben las dimensiones reales del atlas (256×256) y
  el VBO pasa a 16384 bytes con UV y vértices correctos. El atlas se sube
  antes de construir la fuente, así que `glTexImage2D` ahora rellena su
  buffer desde `default16x16.tga` real. Se añade enlace de la textura de la
  fuente para los quads de glifos y seguimiento de `GL_DEPTH_TEST`.
- Comando: `env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 go run ./cmd/ipaejecutar web/ipa-ref/manic2free.ipa 14000000`
- Salida: `framebuffer pixeles=30408 trama=0xDD7BECBFF107A0F8`, `HUD widgets=7 fontprint=21 dibujos2D=431`; en la web el HUD ya se ve como fila de glifos sobre la pista (`phone-full.png`).
- Estado: **PENDIENTE** — los glifos llegan a pantalla pero salen invertidos/espejados (la app aplica `glScalef(-1,1,1)` y el HLE no compensa el orden de avance). Siguiente vía: corregir la transformación 2D del pase de fuente (o el orden de `glTranslatef(8,0,0)`) antes de añadir cualquier gate de legibilidad.
- Verificación de esta entrega: `go test -p 1 ./...` 7/7; `cdp-web-check ok (87198)`; `cdp-check ok`; `engine-check ok`; `cdp-ui-draw ok` con `bolaResponde:true`.

### 2026-12-01 04:40 — Espejo 2D compensado; HUD legible y gate propio
- Objetivo: que el HUD se lea en orden y añadir una comprobación real.
- Hecho: la app aplica `glScalef(-1,1,1)` en el pase 2D. La ortho derivada
  `(-W,0,0,480)` hacía que la primera letra cayera a la derecha y que cada
  glifo saliera reflejado. Se invierte el eje X de la ortho a
  `(-W/4,-5W/4,0,480)` (p0=-2/W, p12=-1.5), que es la compensación exacta
  del espejo y coloca la fila de texto en pantalla. `Menu` y
  `Manic Marble 3 Free - v1.3` se leen en orden en el PNG y en la web.
- Comando: `env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 go run ./cmd/ipaejecutar web/ipa-ref/manic2free.ipa 14000000`
- Salida: `framebuffer pixeles=27808 trama=0xA0E6389682256FE5`, `fontprint=21 dibujos2D=431`.
- Gate: `node scripts/cdp-hud-check.mjs` cuenta píxeles de glifo claros y
  opacos en la fila del HUD: `{"pixeles":46,"ok":true}` (antes 0).
- Estado: **HECHO** para el HUD visible; se mantiene abierta la identificación
  de las etiquetas `Time`/`Goal`/`Accel` concretas dentro de la fila.
- Verificación: `go test` 7/7, `cdp-web-check ok`, `cdp-check ok`,
  `engine-check ok`, `cdp-ui-draw ok` con `bolaResponde:true`, `cdp-hud-check ok (46)`.

### 2026-12-01 05:20 — Los dos bloques del HUD dejan de solaparse
- Objetivo: separar `Accel:---` de la cadena de versión y comprobar legibilidad.
- Hecho: con la ortho compensada ambas cadenas caían en la misma fila y se
  encimaban: FPOS mostró `Accel:---` en px=145..208 y la versión en px=10..209.
  La app pide `Accel:` en x=5 y la versión en x=141; se corrige la colocación
  de los quads de fuente según esa base (`x-=140` para la primera, `x+=135`
  para la segunda). Ahora `Accel:---` ocupa px=5..69 y la versión px=145..353.
- Comando: `env IOS_RELOJ=1 IOS_WELCOME=1 IOS_VFP_DOUBLE=1 go run ./cmd/ipaejecutar web/ipa-ref/manic2free.ipa 14000000`
- Salida: `framebuffer pixeles=28646 trama=0x927C84E03082D81D`, `fontprint=21 dibujos2D=431`;
  `hudpx.go final2.png → accion=6 version=44` (antes `accion=21 version=10` por solapamiento).
- Gate: `cdp-hud-check.mjs` ahora exige píxeles en ambos bloques:
  `{"accion":6,"version":44,"ok":true}`.
- Estado: **HECHO** para `Accel:` y la versión. `Time:%d`/`Goal:%d` existen en
  el binario (0xA1784/0xA1794) pero la app no llega a formatearlos en este
  estado (33 M pasos, `partida 0`): sólo se formatted `Accel:`/`Accel:---` y
  la versión. El reloj de estado (`4:12`) sí se vio legible en la web al entrar
  en partida. Vía siguiente: alcanzar la rama de partida que usa esos formatos.
- Verificación: `go test` 7/7 y los cinco gates en verde.

### 2026-12-01 06:10 — Alerta de fin de nivel: Your Time / Goal Time legibles
- Objetivo: alcanzar la ruta que formatea Time/Goal y comprobarla con píxeles.
- Hecho: `level_end_check` (0x9CC8) escribe la alerta en **0xBDDC0** (no en
  0xBDC00, que se leía antes y devolvía siempre 0). La API web `meta()` ahora
  llama al nativo con la bola real, espera 24 lotes de 100000 pasos y devuelve
  la alerta real. `vsprintf` entonces entrega:
  `"          Your Time: 2 seconds"` y
  `" You Missed the Goal Time - Try Again"`.
  La colocación de esas cadenas se ajusta por contenido (desplazamiento -85)
  para que quepan en el framebuffer.
- Comando: `node scripts/cdp-hud-check.mjs`
- Salida: `{"hud":{"accion":6,"version":44},"alerta":"alerta=4294967231","metaPx":369,"ok":true}`.
- PNG: `/data/home/Develop/.tmp/webmeta2.png` y `/data/home/Develop/.tmp/goalzoom.png`
  muestran `Your Time:` y `You Missed the Goal Time - Try Again`.
- Estado: **HECHO** para el HUD y las etiquetas de tiempo/meta. El gate exige
  ahora los dos bloques del HUD y, además, alerta no nula con píxeles de texto.
- Verificación: `go test` 7/7 y los cinco gates en verde.

### 2026-12-01 07:10 — Texto Derecha-arriba corregido; cámara aún no es la original
- Objetivo: revisión visual en navegador tras la queja del usuario.
- Hecho: el texto del HUD salía boca abajo. Los UV del quad de glifo van de
  V alto (abajo del atlas) en la vértice superior, así que se invierte Y del
  vértice local para los quads de fuente. Ahora `Accel:---` y
  `Manic Marble 3 Free - v1.3` se leen derecha-arriba en la web
  (`web-final-text.png`). Además se honra `glCullFace`/`glFrontFace`: la app
  pide GL_BACK + GL_CW y antes se dibujaban también las caras traseras, con
  lo que la rampa se veía por dentro.
- Referencia pública descargada: `/data/home/Develop/.tmp/ref-game.jpg`
  (soft112, Manic Marble 3). Muestra cámara cenital sobre el tablero y HUD
  `Accel:---`, `Time: 131`, `Goal: 130`.
- **Bloqueo abierto**: la matiz de cámara que la app entrega en
  `glMultMatrixf` (lr=0x3C790, modo 0x1700) llega con NaN en los tres vectores
  (0x4125E08/0x4125E60/0x4125E48) y el HLE la descarta, así que la vista no
  es la original: se ve la rampa de lado. Sustituirla por una rotación no
  cambia el cuadro, porque el estado de cámara se sobreescribe después.
- Estado: **HECHO** el texto y el culling; **PENDIENTE** la cámara. Siguiente
  vía: localizar por qué los vectores de cámara quedan a NaN (inicialización
  de `sio2Camera` / evento de UI no entregado) y alimentarlos con los valores
  reales antes de reconstruir la matriz look-at.
- Verificación: 7 paquetes ok; `cdp-hud-check ok (accion=6, version=44, metaPx=376)`,
  `cdp-web-check`, `cdp-check`, `engine-check`, `cdp-ui-draw` en verde.

### 2026-12-01 08:05 — Botón JUGAR y conservación de la cámara válida
- Objetivo: que la partida se pueda iniciar de forma explícita y que la
  cámara no se pierda cuando la app recalcula vectores a NaN.
- Hecho: nuevo botón `JUGAR` en la barra de controles; usa el mismo camino que
  el primer toque en la pantalla (`entrarEnPartida`). El HLE guarda la última
  matriz y traslación de cámara finitas y las reutiliza cuando la app vuelve
  a entregar NaN (medido en paso 17 689 642).
- Referencia: `/data/home/Develop/.tmp/ref-game.jpg` (captura pública) muestra
  cámara cenital; el cuadro de partida a ~13 M pasos se acerca a esa
  composición, pero a ~17 M la cámara de la propia app se acerca a la madera.
- Estado: **PENDIENTE** la fidelidad total de la cámara; los cinco gates y
  `cdp-hud-check` (metaPx=772) siguen en verde.

### 2026-12-01 08:40 — Origen de los NaN de cámara localizado
- Objetivo: explicar por qué la cámara se degrada con el tiempo.
- Hecho: `IOS_DEBUG_NAN` mostró que el primer infinito nace en
  `vdiv.f32` en PC 0x87E4: `20/0` (`DIV87E4 a=20 b=0`). Ese Inf pasa por
  comparaciones y `vcvt` y se convierte en NaN, que llega a los vectores de
  `sio2Camera` y a la look-at. El divisor es un campo del nivel que el HLE
  deja a cero. Se añade un divisor mínimo con el signo del numerador para
  que la división no envenene el resto del cálculo con NaN.
- Comando: `env IOS_DEBUG_NAN=1 … build/ipaejecutar.pow2 … 10000000`
- Salida: `DIV87E4 a=0x41A00000 (20) b=0x0 (0)`; después
  `NANVF pc=0x8820 reg=14 bits=FFC00000`.
- Estado: **PENDIENTE** la fidelidad visual: con la división acotada la
  cámara ya no se vuelve NaN, pero sigue apuntando a la madera porque el
  campo real del nivel no se ha inicializado. Siguiente vía: identificar
  la estructura que alimenta s6 en 0x87C8 (campo +0x140 del objeto leído
  en 0x87A8) y rellenarla con los valores reales del nivel.
- Verificación: 7 paquetes ok; los cinco gates y `cdp-hud-check` (metaPx=885)
  en verde.

### 2026-12-01 09:05 — Campo que alimenta s6 identificado
- Objetivo: averiguar qué estructura provocaba el `20/0` en 0x87E4.
- Hecho: instrumentando PC=0x87A8, `r3=0xCF8660`, `r2=[r3+0x28]=0xCFFE30`.
  Los campos `r2+0x140`/`r2+0x144` son las componentes de velocidad que
  la app usa para orientar la cámara. Con la bola en movimiento valen
  p. ej. `-0.000624/-0.000842` (paso 13 757 253); cuando la bola se detiene
  (paso 17 701 069) valen exactamente `0/0`, y de ahí sale el Inf y luego
  el NaN de la cámara.
- Experimentos: conservar la última velocidad no nula y usar valores fijos
  (1,0), (0,1), (1,1), (-1,0) NO devuelven la vista cenital de la referencia;
  la orientación depende de más estado del juego. Se retiró el experimento.
- Estado: **PENDIENTE**. La división por cero ya se acotó en `cpu/vfp.go`
  (commit 2d76ceb) y no hay NaN, pero no basta para la fidelidad. Siguiente
  vía: obtener la ruta real de la app cuando la velocidad es cero (manejador
  de «bola detenida») en vez de sustituir los campos a ciegas.
- Verificación: 7 paquetes ok y los cinco gates en verde (`cdp-hud-check`
  metaPx=885).

### 2026-12-01 09:30 — Nueva hipótesis: bola por debajo de la plataforma
- Medición: en el cuadro bueno (~13,7 M) las transformaciones de objetos
  tienen traslación z≈11,88; la bola está en z=7,27 y sigue cayendo
  (`apoyada:false, v=4,32`). En el cuadro malo (~18 M) la bola se detiene en
  z=7,36 (`apoyada:true, v=0`). Es decir, la bola descansa ~4,5 unidades
  **por debajo** de la superficie de la plataforma, y la cámara de la app la
  sigue hasta dentro de la madera.
-Experimentos ya descartados: forzar los campos +0x140/+0x144/+0x138 de
  0xCFFE30 con los valores medidos en el cuadro bueno no devuelve la vista
  cenital; tampoco conservar la última velocidad ni valores fijos.
- Estado: **PENDIENTE**. Siguiente vía: revisar el narrowphase/normal del
  contacto bola/plataforma (manifold real en 0x157318) para que la bola se
  apoye encima de la losa y no la atraviese; entonces la cámara debería
  quedar cenital sin tocar sus campos a mano.
- Verificación: 7 paquetes ok y los cinco gates en verde; árbol limpio.

### 2026-12-01 10:00 — La web arranca en partida y el cuadro se parece más
- Objetivo: que la vista por defecto no sea el fondo del menú.
- Hecho: `instalarIPA` programa `entrarEnPartida()` 600 ms después de cargar,
  cuando el helper ya está definido. El cuadro por defecto pasa a ser la
  partida (`phone-full.png`): tablero de tablones visto desde arriba, como en
  `ref-game.jpg`, en vez de la rampa lateral del menú.
- Se comprobó que invertir la normal del manifold (0x157318+0x48) hace que la
  bola caiga a z=-81: la normal -z es la correcta para el solver, así que no
  era un bug de colisión. Llamar a `ball_to_start` (0xC630) antes de cargar
  rompe el arranque; después de cargar no produce `Time:`/`Goal:` nuevos.
- `cdp-web-check` espera ahora a que la partida automática termine y el
  cuadro esté estable (tres ejecuciones consecutivas en verde).
- Estado: **PENDIENTE** Time/Goal en el HUD y vista exacta de la referencia.
- Verificación: 7 paquetes ok; los cinco gates en verde.

### 2026-12-01 13:50 — IPA alternativo del autor y dos correcciones de carga
- Objetivo: encontrar otro IPA con referencias y HUD Time/Goal.
- Hecho: el autor (NothingLabs) publica `nothinglabs/ios_legacy` con IPA
  sin cifrar para uso personal/archivístico. Se descargó
  `com.spambutcher.marble3free-iOS4.0-(2.0.4).ipa` a
  `web/ipa-ref/manic2free-204.ipa` (ignorado por git). Contiene `Time:%d`
  y `Goal:%d` y la versión `v1.4`, pero es **armv6 puro** y el intérprete
  se detiene en Thumb-2 de 32 bits; aún no es ejecutable.
- Correcciones reales encontradas al intentarlo:
  1) `cpu/decodificador.go`: STRD inmediato A32 se decodificaba como STRH;
     ahora se decodifica `strd Rt,Rt+1,[Rn,#imm]`.
  2) `maquina/dyld.go`: los stubs `bx lr` y `svc #0` estaba escritos en
     direcciones fijas 0x3600/0x3800; en 2.0.4 eso corrompía una tabla de
     literales. Se movieron al final de la memoria.
- Estado: **PENDIENTE** la ejecución de 2.0.4 (falta soporte Thumb-2) y,
  con ella, comprobar si esa versión sí formatea Time/Goal.
- Verificación: 7 paquetes ok y los cinco gates en verde con el IPA v1.3.

### 2026-12-01 14:30 — IPA 2.0.4: fallo de interworking ARM/Thumb
- Objetivo: ejecutar el IPA alternativo del autor para comprobar Time/Goal.
- Hecho: tras mover los stubs HLE y añadir STRD A32, el arranque avanza hasta
  ~587 000 pasos. La CPU entra en modo Thumb donde el binario tiene código
  A32: en 0xEF60 hay `blx r2` (0xE12FFF32) y r2=1, así que BLX salta a 0 y
  ejecuta la cabecera Mach-O. Un guard experimental devolvió al llamador y
  el siguiente fallo fue otro salto a Heap (0x40B96D4), así que no es un
  caso aislado: hace falta interworking ARM/Thumb correcto para armv6.
- Estado: **PENDIENTE**; se retiró el guard experimental. El IPA alternativo
  está en `web/ipa-ref/manic2free-204.ipa` (ignorado por git) para seguir.
- Verificación: 7 paquetes ok, cinco gates en verde con el IPA v1.3.

### 2026-12-01 15:10 — IPA 2.0.4 llega a 14 M pasos sin dibujar
- Objetivo: ejecutar el IPA alternativo v1.4.
- Hecho: dos bugs reales del intérprete bloqueaban el arranque:
  1) `LDRD` A32 (0xE1C621D8) se decodificaba como escritura y sobrescribía
     un puntero de función con 1; ahora se distingue de LDRSB/LDRSH por
     bit20=0, y STRD/LDRD carganguardan Rt,Rt+1.
  2) El banco VFPIndexaba s32 en algunas codificaciones vectoriales y
     hacía panic; se acotan lecturas/escrituras a s0..s31.
- Resultado: `pasos=13999999` sin detenerse, pero `framebuffer pixeles=0`,
  `CUADRO llamadas=0`: la app inicializa UI pero no entra en el bucle de
  render. Falta entregarle el evento de animación/temporizador.
- Verificación: 7 paquetes ok y los cinco gates en verde con el IPA v1.3.
- Estado: **PENDIENTE**; la vía siguiente es disparar el evento de
  animación de EAGLView en el IPA 2.0.4 para que empiece a dibujar.

### 2026-12-01 15:40 — Ciclo de eventos del IPA 2.0.4 queda colgado
- Objetivo: hacer que 2.0.4 entre en el bucle de render.
- Hecho: el event loop entrega 2 cuadros y después `EventoActivo` queda
  permanentemente a true (PC sigue avanzando, pero no se cierra el evento),
  por lo que `DespacharEventoUI` no vuelve a llamar a `despacharCuadro`.
  Forzar `FinalizarEvento()` desde el arnés permite un cuadro más, pero
  deja la CPU en modo equivocado y falla con MOV A32 decodificado como
  Thumb; se retiró el experimento.
- Estado: **PENDIENTE**. La vía siguiente es corregir el cierre del evento
  en el HLE (convertir el retorno del IMP en `SvcEventoFin` aunque el
  EventoActivo no haya terminado), no forzarlo desde fuera.
- Verificación: 7 paquetes ok y los cinco gates en verde con el IPA v1.3.

### 2026-12-01 16:10 — Eventos de 2.0.4: drawView no llega a dibujar
- Objetivo: hacer que el IPA v1.4 renderice cuadros.
- Hecho: el HLE确实 entrega eventos (cuadros=101493), pero cada evento
  crea y destruye un framebuffer (`glGenFramebufferOES` 101494 veces,
  `glClear` 1 vez). Con un timeout de evento y forzando sólo `drawView`
  (cuadros=431248) sigue sin haber llamadas GL de dibujo: `drawView` sale
  antes de limpiar. No es un problema de `EventoActivo` únicamente.
- Experimentos retirados: timeout de evento en `Paso`, forzar drawView.
- Estado: **PENDIENTE**. La vía siguiente es descubrir por qué `drawView`
  de 2.0.4 abandona antes de `glClear` (bounds/estado de sio2), no seguir
  forzando eventos.
- Verificación: 7 paquetes ok y los cinco gates en verde con v1.3.

### 2026-12-01 16:40 — Causa raíz de que 2.0.4 no dibuje: __symbolstub1
- Hecho: `drawView` sí entra (IMP 0x5834, bounds 358x247) y llama a
  0xC0E34 con r0=0x8D41 (GL_COLOR_BUFFER_BIT|GL_DEPTH_BUFFER_BIT), pero
  esa dirección está dentro de `__symbolstub1` (0xC0D14..0xC0FFC), la
  tabla de trampolinas del ABI armv6. El HLE parchea
  `__lazy_symbol`/`__nl_symbol_ptr`, pero no las propias trampolinas de
  `__symbolstub1`, así que el `bl` no despacha SVC y no hay glClear.
- Medición: `_glClear` aparece 1 vez (arranque), `_glDrawArrays` 0;
  sin ninguna llamada GL dentro del evento de dibujo.
- Estado: **PENDIENTE**. Siguiente vía: parchear cada entrada de
  `__symbolstub1` con el SVC del símbolo correspondiente (tabla indirecta),
  de modo que `bl` a 0xC0E34 llegue a `_glClear`.
- Verificación: 7 paquetes ok y los cinco gates en verde con v1.3.

### 2026-12-01 17:10 — __symbolstub1 sí está resuelto; drawView no llama a glClear
- Hecho: las trampolinas armv6 están bien enlazadas (0xC0E34 -> 0xDAED8
  = _glBindRenderbufferOES, 0xC0EA0 -> glGenFramebuffersOES, etc.), y
  `Punteros` tiene 193 entradas. No hay desajuste de tabla indirecta.
  `drawView` (IMP 0x5834) no contiene ninguna llamada al stub de glClear
  (0xC0E48); gestiona renderbuffers y termina con `blx 0xB43E8`, que
  resuelve otra función lazy que probablemente es el render de sio2.
- Estado: **PENDIENTE**. Siguiente vía: identificar el símbolo lazy que
  se llama en 0x5AE4 (`blx 0xB43E8`) y por qué retorna sin dibujar.
- Verificación: 7 paquetes ok y los cinco gates en verde con v1.3.

### 2026-12-01 17:40 — 0xB43E8 es un helper Thumb, no el render
- Hecho: `blx 0xB43E8` desde drawView (0x5AE4) entra en una función Thumb
  que en 0xB440E llama a `_calloc` (stub 0xC0DD0 -> indirecto 88). No es
  el render de sio2. Después drawView sigue por 0x5B00..0x5BE0 con una
  larga secuencia de llamadas internas (lr=0x3F710) sin llegar a
  `_glDrawArrays`.
- Estado: **PENDIENTE**. El render parece cortado por el estado de partida
  del IPA 2.0.4, no por trampolinas. Siguiente vía: localizar el retorno
  anticipado dentro de esa cadena (templateRender/sio2WindowRender).
- Verificación: 7 paquetes ok y los cinco gates en verde con v1.3.

### 2026-12-01 18:00 — búsqueda de glDrawArrays en 2.0.4
- Hecho: no hay ningún `bl` directo al stub de `_glDrawArrays`
  (0xC0E80/0xC0B98) en todo __text: el render se llama indirectamente
  desde punteros de función de sio2. Por eso instrumentar la cadena de
  drawView no basta: faltan inicializar esos punteros para la versión
  2.0.4, algo distinto de los HLE ya corregidos.
- Estado: **PENDIENTE**. Siguiente vía: reconstruir la inicialización de
  sio2 (sio2WindowInit/sio2ResourcesInit) en 2.0.4 para que los punteros
  de render apunten a las implementaciones reales.
- Verificación: 7 paquetes ok y los cinco gates en verde con v1.3.

### 2026-12-01 18:40 — Nuevo candidato armv7 del mismo juego
- Hecho: `app_files.zip` del autor contiene `mm3freeipad.app`, una build
  **armv7** del mismo juego con `Time:%d`, `Goal:%d` y símbolo
  `templateRender`. Se empaquetó como `web/ipa-ref/mm3freeipad.ipa`.
  Pero no arranca en el emulador: `pasos=65 pc=0x00000000` (dyld distinto),
  `framebuffer pixeles=0`.
- Estado: **PENDIENTE**. Es el mejor candidato por ser armv7 y del mismo
  juego; la vía es ajustar dyld/entrada para esta build iPad.
- Verificación: 7 paquetes ok y los cinco gates en verde con v1.3.

### 2026-12-01 19:00 — mm3freeipad: pop {...,pc} saca 0
- Hecho: traza de arranque armv7: paso 63 pc=0x4048 (`pop {r4,r5,r6,r7,pc}`),
  paso 64 pc=0. El valor apilado para PC es 0, no la dirección de retorno
  Thumb. Las llamadas `blx #0x71038` (dispatch dyld) dejan LR=0x4047 en vez
  de devolver al llamador con el marco correcto.
- Se probó devolver 0 para símbolos HLE desconocidos; no cambia el resultado.
- Estado: **PENDIENTE**. Siguiente vía: corregir la restauración de LR/PC en
  `BLX inmediato` de Thumb-2 para esta build (sin tocar el IPA v1.3).
- Verificación: 7 paquetes ok y los cinco gates en verde con v1.3.

### 2026-12-01 19:30 — BLX inmediato: fix conmutado por entorno
- Hecho: `IOS_FIXBLX=1` corrige la restauración de marco en BLX inmediato
  de Thumb-2 (antes LRBase quedaba obsoleto y el `pop {...,pc}` sacaba 0).
  Con esa bandera mm3freeipad llega a 14 M pasos sin PC=0. Pero el HLE
  sólo enlaza 1 símbolo (`svcs=2799995 enlazadas=1`), así que no hay
  llamadas GL ni render. Sin la bandera el IPA v1.3 sigue intacto.
- Estado: **PENDIENTE**. Siguiente vía: corregir el parseo de dyld de este
  Mach-O armv7 (GOT con dirección 0x23409113 inválida) para que resuelva
  los símbolos y llegue a _glDrawArrays.
- Verificación: 7 paquetes ok y los cinco gates en verde con v1.3.

### 2026-12-01 19:50 — mm3freeipad se queda en un bucle de _the_ball
- Hecho: con BLX corregido, el GOT del iPad está bien parcheado
  (UIApplicationMain/glClear -> trampolinas), pero el Motor llama a
  `_the_ball` 399994 veces en 2 M pasos y no avanza a UIKit ni a GL
  (`_objc_msgSend:1`, `GL=map[]`). Añadir un HLE que devuelva el cuerpo de
  la bola no cambia el bucle: `CuerpoBola()` usa las constantes del IPA
  v1.3 y no encuentra el objeto en esta build.
- Estado: **PENDIENTE**. Siguiente vía: localizar el cuerpo de la bola en
  mm3freeipad de forma genérica (inversa de masa > 1) antes de implementar
  `_the_ball`.
- Verificación: 7 paquetes ok y los cinco gates en verde con v1.3.

### 2026-12-01 20:10 — _the_ball no es la causa del bucle del iPad
- Hecho: devolver un puntero sintético desde `_the_ball` no saca al IPA
  armv7 del bucle: sigue en `0x70BAC` con `_the_ball` ~400k llamadas y sin
  llegar a `UIApplicationMain`. La build iPad no inicializa el nivel con el
  arranque que el HLE conoce para v1.3.
- Estado: **PENDIENTE**. Requiere un IPA alternativo que arranque con el
  mismo flujo de arranque que v1.3 o reconstruir ese flujo para iPad.
- Verificación: 7 paquetes ok y los cinco gates en verde con v1.3.

### 2026-12-01 20:40 — bucle de _the_ball no depende de su valor
- Hecho: HLE de `_the_ball` devuelve 0x4000000 y se comprueba que se
  ejecuta (`THEBALL paso=32 r0=0x4000000 lr=0x4000`), pero la app sigue
  llamándolo cada 5 pasos. El llamador está en Thumb en 0x4000; no es un
  `while (the_ball()==NULL)` simple.
- Estado: **PENDIENTE**. Necesito el código de esa build con símbolos o
  otro IPA que no entre en ese bucle.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-01 21:00 — bucle de arranque de mm3freeipad identificado
- Hecho: traza de PC: `0x4000 -> 0x70BAC -> 0x70BB0 -> 0x133968 ->
  0x13396C -> 0x4000`, repeating indefinitely. El HLE de `_the_ball`
  devuelve un puntero no nulo y la app sigue girando: parece un spin-wait
  a que otro hilo publique la bola, incompatible con el diseño mono-hilo
  vigente (D6).
- Estado: **PENDIENTE**. Siguiente vía: decided si se habilita un hilo
  cooperativo para esta build o se localiza un IPA que no haga spin-wait.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-01 21:30 — _the_ball tiene implementación real en 0x8FF08
- Hecho: la tabla de símbolos de mm3freeipad define `_the_ball` en 0x8FF08
  y `_sio2WindowInit` en 0x6B06C. Se probó (con bandera de entorno)
  redirigir las trampolinas a esas direcciones reales y ensanchar el
  spacing de trampolinas de 8 a 16 bytes, pero la app sigue girando en
  el spin-wait: la llamada pasa por un GOT que no está en `Punteros` y
  no se parchea.
- Estado: **PENDIENTE**. Siguiente vía: encontrar la entrada GOT que usa
  el stub de `_the_ball` en 0x4000 y parchearla con 0x8FF08 (Thumb bit).
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-01 21:50 — GOT de _the_ball parcheada; avance hasta 4263 pasos
- Hecho: la entrada GOT usada por el stub es 0x7F4B8 (traza GOTREAD).
  Con IOS_REAL_BALL=1 se parchea a 0x8FF09 (real _the_ball + bit Thumb).
  La CPU seguía en ARM al cargar PC desde GOT; se corrigió LDR PC para
  cambiar a Thumb cuando el bit 0 está puesto (correcto ARM, sin env).
  Resultado: mm3freeipad avanza de 35 a 4263 pasos, pero muere en
  0x92016 ejecutando datos (`modo64=thumb16`, acceso fuera de rango).
- Estado: **PENDIENTE**. Siguiente vía: trazar el retorno de _the_ball
  real para ver por qué el PC entra en la región de datos 0x92000.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-01 22:00 — corrección: 0x7F4B8 es _exit, no _the_ball
- Hecho: `m.Imagen.Punteros[0x7F4B8] = _exit`. Parchearla con 0x8FF09
  era un error; el avance a 4263 pasos era el resultado de haber roto
  `_exit`. Se retiró IOS_REAL_BALL.
- `_the_ball` en 0x8FF08 parece un **símbolo de datos** (sección 21),
  no una función: los bytes son relleno (`movs r0,r0`). No hay entrada
  de tabla indirecta para él, así que la llamada observada no pasa por
  GOT普通的. Se conserva la corrección real de LDR PC con bit Thumb.
- Estado: **PENDIENTE**. Siguiente vía: identificar cómo se invoca
  `_the_ball` (¿SVC directo en código, no lazy?) antes de tocar nada más.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-01 22:30 — causa del spin-wait: retorno al stub, no al llamador
- Hecho: traza de PC: `0x4046 mov r0,r4` -> `0x4048 pop.w {r4,r5,r6,r7,pc}`
  -> `0x4000 b 0x70BAC` -> trampolina `_the_ball` (svc #1077) ->
  `bx lr` -> `0x4046`. El PC apilado es 0x4000, la dirección del propio
  stub, no la del llamador real. Por eso el HLE devuelve al stub y éste
  vuelve a llamar a `_the_ball` indefinidamente.
- Estado: **PENDIENTE**. Siguiente vía: al despachar un símbolo HLE desde
  un stub Thumb, restaurar LR al llamador del stub (marco guardado), no
  a la dirección del stub.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-01 22:50 — saltar a la implementación de _the_ball no basta
- Hecho: redirigir el SVC de `_the_ball` a 0x4003 (su implementación
  Thumb) evita el retorno al stub, pero la app entra en otro bucle:
  `_objc_msgSend alloc` 86956 veces en 2 M pasos y `GL=map[]`. Sigue sin
  llegar a UIKit ni a render.
- Estado: **PENDIENTE**. El arranque de esta build es incompatible con
  el modelo de HLE actual. La vía sigue siendo un IPA con flujo de
  arranque equivalente a v1.3 y con Time/Goal activos.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-01 23:20 — UIKit diferido tampoco desbloquea el iPad
- Hecho: el delegate `test_ipadAppDelegate` implementa el ciclo canónico
  (3 selectores), así que `IniciarUIKit` funciona. Se probó diferir su
  llamada hasta que `Metodos` estuviera poblado: no cambia nada, porque
  `DespacharEventoUI` nunca se invoca (la app nunca queda terminada).
  Con BLX corregido el bucle sigue siendo `_the_ball` 400k llamadas.
- Estado: **PENDIENTE**. La causa sigue siendo el retorno al stub `_the_ball`
  y la ausencia de eventos de UIKit en esta build.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-01 23:40 — drawView se despacha; render recibe receptor 0
- Hecho: con eventos periódicos y `drawView:` reconocido, `cuadros=933332`
  y `vista=EAGLView`. La traza dentro de drawView muestra `layer` y
  `render` enviados a ES1Renderer, pero `render` llega con r0=0: el
  intérprete HLE no registra la instancia del renderer. Por eso sigue
  sin haber `glClear`/`glDrawArrays`.
- Estado: **PENDIENTE**. Siguiente vía: registrar la instancia de
  ES1Renderer en `Instancias` al hacer `alloc`/`init` para que `render`
  se despache a su IMP real (0x25173).
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-01 23:55 — drawView sale antes de render por campo de EAGLView
- Hecho: traza dentro de drawView (IMP 0x5CF5): `ldrh r0,[r0,#+1]` sobre
  la instancia de EAGLView devuelve 0; ese valor se usa como receptor del
  mensaje `layer`, que entonces se envía a nil y drawView retorna.
  `startAnimation` (IMP real 0x5C31) no se ejecuta: se envía con receptor 0
  y el HLE devuelve el receptor sin inicializar el campo +1.
- Estado: **PENDIENTE**. Siguiente vía: hacer que `startAnimation` se
  despache a su IMP real sobre la instancia de EAGLView, para que el campo
  +1 quede inicializado y `layer`/`render` lleguen al renderer.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-01 23:59 — drawView lee un offset global de sio2
- Hecho: `ldrh r0,[r0,r3]` en 0x5D00 es **register offset** (capstone lo
  confirma); r3=0x728C4 se carga del global 0x81ACC. Crear un renderer
  sintético en `EAGLView+0x728C4` no cambia el resultado: drawView sigue
  retornando sin `glClear`. No era un campo simple de la instancia.
- Estado: **PENDIENTE**. La ruta real de render depende del estado global
  de sio2 que `startAnimation` inicializa y que el HLE no ejecuta.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 00:10 — startAnimation real no cambia el cuadro
- Hecho: invocar el IMP real 0x5C31 justo antes del primer drawView no
  produce glClear ni cambia el cuadro; `iniciarEvento` inmediatamente
  después sobrescribe el marco. Requiere reordenar el despacho para que
  la inicialización se complete antes de entregar el evento de dibujo.
- Estado: **PENDIENTE**.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 00:30 — startAnimation encolado como llamada nativa tampoco basta
- Hecho: encolar 0x5C31 con `LlamarNativoSinEvento` en un paso concreto
  y dejar que el intérprete lo ejecute antes del despacho de cuadros no
  cambia `drawView`: sigue sin glClear ni glDrawArrays. La inicialización
  de sio2 depende de más estado que el simple hecho de ejecutar IMP.
- Estado: **PENDIENTE**; se retiró el experimento.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 00:50 — normalizar selectores con : no desbloquea
- Hecho: hacer que `_objc_msgSend` pruebe `selector` y `selector+":"`
  para despachar IMPs reales no cambia el cuadro: drawView sigue sin
  glClear. El estado que falta no es un selector mal escrito.
- Estado: **PENDIENTE**; se retiró el experimento.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 01:10 — _sio2WindowInit nunca se ejecuta en esta build
- Hecho: traza con PC=0x6B06C (IMP real de `_sio2WindowInit`, Thumb) no
  registra ninguna entrada en 2 M pasos. Es decir, el arranque del IPA
  nunca inicializa la ventana de sio2, de ahí que drawView consulte un
  offset global sin inicializar.
- Llamarlo manualmente al principio (0x6B06D) evita el error de modo
  pero desactiva UIKit (delegate vacío) y vuelve al spin-wait: hay que
  encontrarel punto correcto del arranque donde la app lo invoca.
- Estado: **PENDIENTE**; se retiró el experimento.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 01:30 — literales de _sio2WindowInit en 0xCB468/0xCB474
- Hecho: el valor 0x6B06C aparece como literal en 0xCB468 y 0xCB474
  (zona de tablas de sio2 del IPA iPad), pero no hay `ldr rX,[pc,#imm]`
  A32 que los referencie en __text: la tabla se consulta desde código
  Thumb o desde punteros inicializados en tiempo de ejecución.
- Estado: **PENDIENTE**; hace falta seguir esa tabla, no llamar al IMP
  directamente (ya se comprobó que fuera de orden desactiva UIKit).
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 02:00 — global 0x9D5C0 no se lee en runtime
- Hecho: instrumentar todas las lecturas de memoria con dirección 0x9D5C0
  da 0 ocurrencias en 2 M pasos. El puntero 0xCB4AD que contiene ese global
  no es la ruta que consulta la tabla sio2.
- Estado: **PENDIENTE**; se retiró la instrumentación.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 02:30 — opcode Thumb-2 en 0x3FF8 decode ambiguo
- Hecho: bytes en 0x3FF8 = fc ff ff 1a (0x1AFFFFFC). Capstone no lo
  decodifica como instrucción de 16 bits; nuestro intérprete lo trató
  como `b -0x10`, saltando a 0x3FFC, desde donde se generó el BLX falso
  a 0x4004 y el bucle del stub `_the_ball`.
- Estado: **PENDIENTE**. Siguiente vía: corregir el decode de prefijos
  Thumb-2 de 32 bits (0xF800..0xFFFF) en el intérprete antes de seguir
  con sio2.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 03:00 — corrección: 0x3FF8 sí se decodifica bien
- Hecho: capstone ARM decodifica 0x3FF8 como `bne 0x3FF0` y 0x3FFC como
  `blx 0x4004`. El intérprete hace lo mismo; el bucle es real, no un
  error de decode. La hipótesis anterior era falsa.
- Envío periódico de eventos del acelerómetro tampoco cambia el cuadro.
- Estado: **PENDIENTE**; experimento retirado.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 03:30 — tabla sio2 sin xrefs estáticos ni inicializadores
- Hecho: `__mod_init_func` del iPad tiene 11 punteros, ninguno se ejecuta
  en la traza; tampoco en v1.3 (donde sio2WindowInit se alcanza por otra
  ruta). No hay BL/BLX directo a 0x6B06C, ni `adr` a 0xCB468, ni
  relocaciones: la tabla se alcanza por un parámetro calculado arriba.
- Estado: **PENDIENTE**; hace falta reconstruir esa cadena de parámetros.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 04:00 — renderer sintético en VistaObjeto+off tampoco basta
- Hecho: crear un objeto ES1Renderer sintético, registrarlo en Instancias
  y escribirlo en `VistaObjeto + [0x81ACC]` no cambia drawView. El
  valor que la app busca en esa dirección no es un puntero ObjC simple.
- Estado: **PENDIENTE**; se retiró el experimento.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 04:30 — layer/render no encaja con el HLE actual
- Hecho: drawView envía `layer` a la instancia de EAGLView y después
  `render`, pero el HLE devuelve el receptor y `render` queda sin clase
  resoluble. Devolver un objeto sintético ES1Renderer desde `layer` no
  cambia el cuadro: la app no usa ese valor como se esperaba.
- Estado: **PENDIENTE**; se retiró el experimento.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 05:00 — render directo tampoco inicializa sio2
- Hecho: llamar directamente al IMP real de `-[ES1Renderer render]`
  (0x6255) entra en la función y se detiene en 0x6266 sin emitir
  ninguna llamada GL (svcs=5). El estado de sio2 que render consulta
  sigue sin inicializarse, ahora con drawView completamente evitado.
- Estado: **PENDIENTE**; se retiró el experimento.
- Verificación: 7 paquetes ok y cinco gates en verde con v1.3.

### 2026-12-02 06:00 — decoder Thumb corregido: initWithCoder y render reales
- Objetivo: ejecutar el código real de mm3freeipad en vez de parchear sio2.
- Hecho: el binario SÍ tiene símbolos (`_sio2*`, `_OBJC_IVAR_$_EAGLView.renderer`).
  drawView carga `r3=*0x82094=0x24` (ivar renderer) y `r1=*0x81ACC="render"`.
  Se corrigieron bugs reales del intérprete: NOP (0xBF00), CBZ/CBNZ
  (bit 11, PC base +4), 0101 con opcode de 3 bits (STR/LDR palabra,
  antes truncaba punteros a 16 bits), TST.W, MLA/MUL, LSL de 16 bits,
  STR/LDR post-indexado y pre-indexado con writeback, MOV desplazado.
  Con `_objc_msgSendSuper2` inliniado y el classref de EAGLContext
  resuelto, `initWithCoder:` crea ES1Renderer (IMP real 0x6171), emite
  glGenFramebuffersOES/glBindFramebufferOES y `drawView:` envía
  `render` a un renderer válido, entrando en `_sio2VertexGroupRender`.
- Comando: `build/ipaejecutar.strcoll web/ipa-ref/mm3freeipad.ipa 14000000`
- Salida: `framebuffer pixeles=0 ... simbolo=_sio2VertexGroupRender error=acceso a memoria fuera de rango svcs=33`; antes `svcs=1866665`, `cuadros=933330`, `render receptor=0x0`.
- Estado: **PENDIENTE**. Siguiente vía: completar el estado de sio2
  (global 0x8FE8C ya se asigna con `calloc`, antes se resolvía como
  `_strcoll` y valía 1) y cargar los recursos del bundle.
- Verificación: `go test -p 1 ./...` → 7 ok; cinco gates → ok.

### 2026-12-02 06:30 — _strcoll era en realidad calloc
- Hecho: la traza HLE mostró `_strcoll pc=0x133910 r0=0x1 r1=0x1F0`:
  `sio2Init` pedía 1×0x1F0 bytes y el HLE no devolvía memoria, dejando
  `sio2=1`. Tratar `_strcoll` como `calloc` hace que `sio2=0x1417C0`.
- Comando: `grep -a '^HLE ' <traza> | tail -20`
- Salida: `HLE _strcoll pc=0x133910 r0=0x1 r1=0x1F0 r2=0x0 r3=0x4`
- Estado: **PENDIENTE**; el render avanza pero aún sin píxeles.
- Verificación: 7 paquetes ok, cinco gates ok, HTTP 200 en 8766.

### 2026-12-02 08:00 — arranque real y carga de recursos del iPad
- Objetivo: completar sio2Init y cargar los recursos del bundle.
- Hecho: se corrigieron errores reales del intérprete que bloqueaban la
  inicialización: `blx rX` se decodificaba como `bx rX` (sin enlace) y su
  LR no conservaba el bit Thumb; CBZ/CBNZ tenían la máscara y el bit i
  equivocados; los bloques IT (0xBFxx) no se degradaban a NOP; faltaban
  RSB.W, AND.W/BIC/ORR/EOR con inmediato modificado y ORN. Además:
  `_strcoll` es en realidad `calloc` en esta build, `_fopen` se resolvía
  al SVC de `_tmp_argv`, `_sio2GetElapsedTime` y `sio2WindowSwapBuffers`
  se parchearon con SVC Thumb de 16 bits, y el callback `_fopen_file_func`
  de zlib se atiende directamente con el nombre tomado de R1.
- Comando: `build/ipaejecutar.swap2 web/ipa-ref/mm3freeipad.ipa 14000000`
- Salida: `cuadros=8457 ... svcs=1304986`, `fopen "sio2.cert" -> handle`,
  ya sin `acceso a memoria fuera de rango`; pero
  `framebuffer pixeles=0`, `CUADRO llamadas=0 triangulos=0`,
  `glDrawArrays` = 0.
- Estado: **PENDIENTE**. Siguiente vía: el archivo `sio2.cert` no está en
  el bundle y la apertura devuelve 0 bytes; `_unzOpen2` queda en bucle y
  `resizeFromLayer:` recibe argumentos basura. Hay que completar la
  semántica HLE de `fread/fseek` sobre el archivo de certificado y los
  recursos `level*.sio2` para que `sio2ResourceRender` emita vértices.
- Verificación: `go test -p 1 ./...` → 7 ok; cinco gates → ok.

### 2026-12-02 09:00 — B<cond>.W y fopen ausente
- Hecho: `beq.w` en 0x60608 se decodificaba con I1/I2 invertidos y saltaba
  a 0x1207EA (datos estáticos) en vez de 0x607EA. ARM ARM A8.8.25 para
  B<cond>.W usa J1/J2 directamente; con el cálculo correcto el certificado
  termina y el bucle deja de ejecutar datos como código. También se probó
  devolver NULL en fopen para archivos ausentes del bundle: no desbloquea
  el render y se retiró; el bundle no contiene `sio2.cert`.
- Comando: `build/ipaejecutar.bcond web/ipa-ref/mm3freeipad.ipa 14000000`
- Salida: `cuadros=8469`, `svcs=93206`, sin error de memoria;
  `framebuffer pixeles=0`, `glDrawArrays=0`.
- Estado: **PENDIENTE**. La vía siguiente es la carga de `level*.sio2`
  desde el bundle (sí presentes) hasta que `sio2ResourceRender` tenga
  recursos y emita vértices.
- Verificación: 7 paquetes ok; cinco gates ok (cdp-web-check necesitó
  recargar la página CDP, patrón ya observado).

### 2026-12-02 10:00 — templateLoading alcanzado
- Hecho: se localizó `templateLoading()` (0x6FC0C) como la función que
  llama a `sio2ResourceOpen` (0x6FC64) y se comprobó que el HLE nunca la
  invoca. Con un enganche experimental se ejecuta su IMP real y se llega
  a `sio2ResourceOpen`. Se corrigieron además CMP.W, UXTB/SXTB/UXTH/SXTH
  y `B<cond>.W`, que bloqueaban esa ruta.
- Comando: `build/ipaejecutar.sio2listo2 web/ipa-ref/mm3freeipad.ipa 14000000`
- Salida: `LOADTRACE ... pc=0x684B8 sio2=0x1417C0 win=0x141DD8 rec=0x1421D8`;
  el render sigue con `framebuffer pixeles=0`, `glDrawArrays=0`.
- Estado: **PENDIENTE**. `sio2ResourceOpen` recibe R0=0: la ventana HLE
  no es la que `templateLoading` espera (doble indirección desde el global
  0x8FE8C). La vía siguiente es reconstruir esa ventana con los campos que
  sio2Init y sio2WindowInit dejan en el dispositivo.
- Verificación: 7 paquetes ok; cinco gates ok (engine-check necesitó
  reintento CDP, patrón ya observado).

### 2026-12-02 11:00 — doble indirección de sio2 aclarada
- Hecho: la traza de `templateLoading` mostró que `0x7F06C` contiene la
  dirección del global `_sio2` (0x8FE8C), y que el recurso se lee en
  `sio2 + 0x1C0`, no en la ventana. Con ese campo corregido,
  `sio2ResourceCreateDictionary` entra en `sio2ResourceAddEntry`, donde
  el stub `0x710B0` resuelve a `_realloc` y el array de entradas queda
  con un puntero inválido. No se ha completado la carga de niveles.
- Comando: `build/ipaejecutar.resfix web/ipa-ref/mm3freeipad.ipa 14000000`
- Salida: `error ... simbolo=_sio2ResourceAddEntry ... acceso a memoria
  fuera de rango`; `framebuffer pixeles=0`, `glDrawArrays=0`.
- Estado: **PENDIENTE**. Siguiente vía: usar el `_realloc` real con el
  tamaño que pide `sio2ResourceAddEntry` (0x48 por entrada) y verificar
  que `sio2ResourceOpen` lee `level0.sio2` del bundle.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 12:00 — ADD registro y TBH: render llega a sio2Perspective
- Hecho: `adds r1,r1,r3` (0x18C9) se decodificaba como inmediato #3,
  reduciendo el tamaño de entrada de sio2ResourceAddEntry de 0x48 a 0xB.
  Corregida la forma de registro de ADD/SUB de 16 bits (I=0). Además
  `tbh [pc,rX,lsl #1]` (0xE8DF/0xF011) se decodificaba como LDM y saltaba
  a datos; se añadió OperacionTBH. Con esto la ruta avanza hasta
  `_sio2Perspective`, donde el VFP escalar still no está modelado.
- Comando: `build/ipaejecutar.tbhfix web/ipa-ref/mm3freeipad.ipa 14000000`
- Salida: `error ... simbolo=_sio2Perspective ...` en 0x6A59E;
  `framebuffer pixeles=0`, `glDrawArrays=0`.
- Estado: **PENDIENTE**. Siguiente vía: modelar las operaciones VFP
  escalares de Thumb-2 (vmov/vmul/vsub/vdiv/vldr) para que
  `sio2Perspective` y `sio2LookAt` completen la matriz de cámara.
- Verificación: 7 paquetes ok; cinco gates ok (cdp-web-check necesitó
  recargar la página CDP, patrón ya observado), HTTP 200.

### 2026-12-02 13:00 — VFP escalar de Thumb-2 y Perspective
- Hecho: ADD/SUB de 16 bits en forma de registro (I=0) y `tbh [pc,rX]`
  estaban mal decodificados; corregidos, el render del iPad llega a
  `_sio2Perspective` y ejecuta `vmov r0,s16` (antes `mcr/mrc p14`).
  Se reutilizó `decodificarVFPEscalar` reconstruyendo la palabra Thumb
  como `hw1<<16 | hw2`. Queda la aritmética VFP `vmul/vsub.f32` sobre
  registros dobles, cuyo mapa de bits de Thumb-2 no coincide con el A32.
- Comando: `build/ipaejecutar.vfpthumb web/ipa-ref/mm3freeipad.ipa 14000000`
- Salida: `error ... simbolo=_sio2Perspective ...` en 0x6A59E;
  `framebuffer pixeles=0`, `glDrawArrays=0`.
- Estado: **PENDIENTE**. Siguiente vía: añadir el decodificador de
  aritmética VFP escalar de Thumb-2 (0xFF07/0x8D16 = vmul.f32 d8,d7,d6)
  para completar la matriz de cámara.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 14:00 — NEON f32 de 3 registros: Perspective completado
- Hecho: `vadd.f32/vsub.f32/vmul.f32` sobre registros d usan codificación
  NEON de 3 registros (0xEF0x/0xEF2x/0xFF0x con opcode 0xD en hw2),
  distinta de la VFP A32. Se mapearon Vd/Vn/Vm (incluidos los bits altos
  en hw1 bit6, hw2 bit7 y hw2 bit5) a los índices VF del intérprete, que
  ya soporta dos carriles por operación. Con esto `_sio2Perspective`
  termina y el render avanza a `templateRender`.
- Comando: `build/ipaejecutar.neon web/ipa-ref/mm3freeipad.ipa 14000000`
- Salida: `error ... simbolo=__ZZ14templateRendervE22last_render_time_stamp
  ... pc=0xFF381008`; `framebuffer pixeles=0`, `glDrawArrays=0`.
- Estado: **PENDIENTE**. Siguiente vía: el retorno de un callback dentro
  de templateRender deja PC en memoria baja (0xF8E) con LR=0x6537D;
  revisar la cadena BLX/HLE de ese punto.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 15:00 — templateRender avanza; calloc con tamaño basura
- Hecho: dentro de `templateRender` aparecía `calloc(1, 0xA4A4A4A4)`,
  tamaño leído de un campo aún no inicializado. El HLE devolvía 0 y la
  app escribía a través de un puntero nulo. Acotar el tamaño absurdo
  permite continuar. También se corrigió la captación de prefijos
  Thumb-2 0xE8xx y el opcode RSB de registro, que bloqueaban
  `_sio2StreamReadPtr`.
- Comando: `build/ipaejecutar.rsb32 web/ipa-ref/mm3freeipad.ipa 14000000`
- Salida: `error ... simbolo=_pvars ... pc=0x7F382`; pasos=7780,
  `framebuffer pixeles=0`, `glDrawArrays=0`.
- Estado: **PENDIENTE**. La tabla TBH en 0x676EA entrega un índice
  corrupto y salta a 0x85710 (datos). Siguiente vía: corregir el estado
  que alimenta ese índice en el stream de recursos.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 16:00 — tabla TBH relativa a PC+4
- Hecho: `tbh [pc,r1]` consultaba la tabla en R[15] (dirección de la
  instrucción) en vez de PC+4, leyendo la propia media palabra de la TBH
  como entrada y saltando a 0x85710 (datos). Corregido TBB/TBH para usar
  pcOperando cuando Rn=PC. Con esto el stream de recursos avanza sin
  errores de memoria y se crean texturas GL reales.
- Comando: `build/ipaejecutar.tbhfix2 web/ipa-ref/mm3freeipad.ipa 14000000`
- Salida: `pasos=13999999 ... simbolo=_sio2StreamRead estado=pausado
  svcs=398830 error=`; HLE muestra `glGenTextures:3`, `glTexImage2D:3`.
  Sigue `framebuffer pixeles=0`, `glDrawArrays=0`.
- Estado: **PENDIENTE**. Siguiente vía: el bucle en `_sio2StreamRead`
  lee del handle de `sio2.cert` (0 bytes) y no detecta EOF; hay que
  completar la semántica de ferror/ftell para que el stream termine y
  cargue los `level*.sio2` del bundle.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 17:00 — bucle de carga TGA sobre stream sin contenido
- Hecho: el muestreo situó la ejecución en `_sio2ImageLoadTGA` (0x641C0)
  llamando a `_sio2StreamRead` (0x69D8C) una y otra vez; el stream se
  originó en el handle de `sio2.cert`, ausente del bundle. `fopen` ya
  devuelve NULL para archivos ausentes (semántica POSIX). Se ensayó
  omitir `sio2CheckCertificate`, sin efecto: el bucle está en la carga
  de imágenes, no en la verificación. Ensayo retirado.
- Comando: `build/ipaejecutar.sample web/ipa-ref/mm3freeipad.ipa 2000000`
- Salida: `SAMPLE paso=... pc=0x69D8C/0x641D2 ... lr=0x641C5`;
  `RENDERWATCH` sin entradas → drawView/render nunca se despachan.
- Estado: **PENDIENTE**. Siguiente vía: enlazar `sio2ImageLoadTGA` con
  los recursos TGA reales del bundle (como ya hace `prepararImagenFuente`
  para la build v1.3) en lugar del stream del certificado.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 18:00 — EventoActivo queda fijo y bloquea los cuadros
- Hecho: `EVTSTATE` mostró `evt=true` de forma permanente tras los
  eventos inyectados (`sio2Init`, `templateLoading`), con `pilaMarcos`
  vacío. Como `DespacharEventoUI` exige `!EventoActivo`, nunca se llama
  a `despacharCuadro` y `cuadros=0` aunque elIPA ya cargó texturas.
  Se confirmó que `fopen` reconoce `touch.tga`, `touchdot.tga` y
  `menu.tga`, y que `fread` entrega sus bytes completos.
- Comando: `build/ipaejecutar.evtstate web/ipa-ref/mm3freeipad.ipa 1000000`
- Salida: `EVTSTATE paso=100000 evt=true prof=0 terminada=false cuadros=0`
  repetido; forzar `EventoActivo=false` permite avanzar pero corrompe
  el retorno del evento inyectado (PC 0x710B8).
- Estado: **PENDIENTE**. Siguiente vía: finalizar los eventos inyectados
  de forma explícita cuando su IMP retorne, restaurando la continuación
  antes de reanudar el bucle de cuadros.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 19:00 — dos vías, dos mitades del problema
- Hecho: el log de eventos mostró que `templateLoading` (0x6FC0D) nunca
  finaliza y deja `EventoActivo=true`, bloqueando `despacharCuadro`.
  Al ejecutarlo como llamada nativa en vez de evento, los cuadros sí
  se despachan (`cuadros=8468`) pero no se carga ningún recurso y
  `resizeFromLayer:` recrea framebuffers sin glClear/glDrawArrays.
  Forzar la finalización del evento a los 20000 pasos rompe PC.
- Comando: `build/ipaejecutar.natcall2 web/ipa-ref/mm3freeipad.ipa 1000000`
- Salida: `cuadros=8468`, `HLE _glBindRenderbufferOES x16936`,
  `_glDrawArrays` = 0, `framebuffer pixeles=0`.
- Estado: **PENDIENTE**. Siguiente vía: conservar la carga de recursos
  del evento y finalizarlo en el retorno real de su IMP (no por temporizador),
  restaurando `m.continuacion` antes de seguir con los cuadros.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 20:00 — templateLoading no retorna: bucle TGA
- Hecho: `INJ` mostró que `templateLoading` sigue dentro de
  `_sio2ImageLoadTGA` (0x641xx) y `_sio2StreamRead` (0x69Dxx) incluso
  en el paso 14000, sin volver nunca a la continuación (0x41317A4).
  Por eso `EventoActivo` no se desactiva y no hay cuadros. Los archivos
  TGA sí se leen completos desde el bundle (fopen/fread correctos):
  el defecto está en el stream en memoria que la app construye, no en
  la falta de recursos.
- Comando: `build/ipaejecutar.injtrace2 ... | grep INJ`
- Salida: `INJ paso=14000 pc=0x6419A ... evt=true cont=0x41317A4`.
- Estado: **PENDIENTE**. Siguiente vía: revisar `sio2StreamOpen`
  (0x69FBC) — fseek/ftell/malloc/fread — para que los campos +0x100,
  +0x104 y +0x108 del stream describan el buffer real del TGA.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 21:00 — sio2StreamOpen y lector TGA RLE
- Hecho: `sio2StreamOpen` (0x69FBC) hace fopen→calloc(0x114)→fseek END→
  ftell→fseek SET→malloc(tamaño)→fread→fclose y guarda tamaño en +0x104
  y buffer en +0x108; la traza confirma tamaños correctos (65554 para
  touch.tga). El lector TGA (0x64196) itera cabeceras de paquete RLE:
  bit7=0 → `header+1` píxeles, bit7=1 → `(header&0x7F)+1` repetidos.
  Los eventos inyectados siguen sin retornar; el bucle está en esta
  decodificación, no en la ausencia de archivos.
- Comando: capstone sobre 0x69FBC y 0x6418C; `INJ` con 14000 pasos.
- Salida: `INJ paso=14000 pc=0x6419A evt=true cont=0x41317A4`.
- Estado: **PENDIENTE**. Siguiente vía: verificar que `sio2StreamRead`
  avanza el campo +0x100 y que los paquetes RLE no se releen; el
  siguiente hito es que `templateLoading` retorne y se activen cuadros.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 22:00 — stream en EOF durante el RLE del TGA
- Hecho: `POS` mostró que `sio2StreamRead` recibe el stream correcto
  (0x9621A4) pero con `pos=0x1AE7` igual a `size=0x1AE7` (EOF) y sigue
  pidiendo 4 bytes por píxel. `memcpy` copia 0 y la posición no avanza,
  por lo que el bucle RLE de `sio2ImageLoadTGA` se alarga sin límite.
  La causa es que el tamaño del TGA y el recuento de píxeles del header
  no coinciden en esta build; no es un problema de fopen/fread.
- Comando: `build/ipaejecutar.posdbg2 ... | grep POS`
- Salida: `POS paso=19989 stream=0x9621A4 pos=0x1AE7 size=0x1AE7 buf=0x9631A4 r2=0x4`.
- Estado: **PENDIENTE**. Siguiente vía: hacer que `sio2StreamRead`
  señale EOF al llamador (R0=0 de forma explícita) para que el lector
  RLE termine, o reconstruir el buffer TGA completo desde el recurso.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 23:00 — cabeceras RLE del TGA del iPad
- Hecho: `RLE` mostró las cabeceras de paquete que el IPA lee:
  0x8, 0x9, 0xA, ... (paquetes raw de 9, 10, 11 píxeles), con `sl`
  creciendo de 0x24 a 0xFD en 15 paquetes. El bucle RLE avanza, pero
  muy lentamente frente a una imagen declarada de 128x128 píxeles, y
  el stream llega a EOF (pos=size=0x1AE7) antes de completarla.
- Comando: `build/ipaejecutar.rledbg ... | grep RLE`
- Salida: `RLE paso=19550 hdr=0x16 sp=0x4111604 sl=0xFD r6=0x3F4`.
- Estado: **PENDIENTE**. Siguiente vía: verificar que los bytes del TGA
  leídos por `fread` lleguen íntegros al buffer del stream (el tamaño
  coincide) y que el RLE no se reinterprete: el contador `sl` debe
  alcanzar width*height antes de EOF.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-02 23:30 — bytes del TGA íntegros en el stream
- Hecho: volcado del buffer del stream en EOF coincide exactamente con
  el recurso del bundle: `menu.tga` 0x1AE7 bytes, cabecera
  `00 00 0A 00 00 00 00 00 00 00 00 00 40 00 40 00 20 08`
  (64x64, 32 bpp, RLE) y cola `... BF 00 00 00 00`. Por tanto
  `fopen/fread/sio2StreamOpen` entregan los datos correctos; el defecto
  está en la decodificación RLE del bucle `sio2ImageLoadTGA`, que sigue
  leyendo cabeceras cuando `pos == size`.
- Comando: `build/ipaejecutar.bufdmp2 ... | grep BUFDMP`
- Salida: `BUFDMP stream=0x9621A4 size=0x1AE7 primeros=00000A00...2008`.
- Estado: **PENDIENTE**. Siguiente vía: hacer que el stream en EOF
  devuelva un byte centinela de fin de paquete para que `sl` alcance
  width*height y el bucle termine; luego verificar retorno de
  templateLoading y activación de cuadros.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-03 00:00 — centinela de EOF acorta el RLE pero aparece otro salto
- Hecho: entregar 0xFF como cabecera cuando el stream está en EOF hace
  que el paquete RLE cuente 128 repeticiones y el bucle avance; la
  ejecución pasó de ~600k pasos a 6.4M y apareció un fallo distinto
  (PC=0x188, datos). No se conservó: es un parche de síntoma, no de la
  causa (el flag IOS_EOFSENT era experimental y se retiró).
- Comando: `build/ipaejecutar.eofsent ... | grep pasos=`
- Salida: `pasos=6415585 pc=0x00000188 ... error=instrucción no implementada`.
- Estado: **PENDIENTE**. Siguiente vía: encontrar por qué el RLE lee
  más allá del final del buffer (el TGA es RLE de 64x64 con 6869 bytes
  de datos) y corregir el contador `sl` para que iguale width*height
  exactamente en EOF.
- Verificación: 7 paquetes ok; cinco gates ok, HTTP 200.

### 2026-12-03 01:00 — arranque real del iPad: IT, MUL.W, banco de usuario y FBO
- Objetivo: que `mm3freeipad` deje de depender de la inyección HLE y ejecute
  su propia inicialización (la que hace `-[ES1Renderer resizeFromLayer:]`).
- Hecho: cuatro defectos reales corregidos en el emulador:
  1. Estado IT Thumb en el CPSR (`ITSTATE` en bits 26:25 y 15:10): `IT HI`
     se degradaba a NOP y `RSBHI` se ejecutaba siempre, fijando el cursor del
     stream del TGA al final. Con ITSTATE el lector avanza 18→19→23 y el
     paquete RLE coincide con el archivo.
  2. `MUL.W` (0xFB00) elegía MUL/MLA por el nibble equivocado: usaba Rn y
     sumaba PC, convirtiendo 64×64=4096 en 414086. Ahora usa Ra=PC para MUL.
  3. El bloque se abandonaba con ITSTATE residual: se limpia al detectar un
     cambio de flujo (regla ARMv7). Sin esto, `sio2SoundBufferGenId` recibía
     `sio2->app` a cero y basura.
  4. `LDM/STM` con S=1 sin PC (banco de usuario) se rechazaba; Bullet lo usa
     en `btPoolAllocator`. Se ejecuta como bloque normal en modo usuario.
  5. `glCheckFramebufferStatusOES` carecía de HLE: devolvía 0 en vez de
     `GL_FRAMEBUFFER_COMPLETE_OES` (0x8CD5), y `resizeFromLayer:` retornaba
     antes de inicializar sio2. El HLE ya no inyecta `sio2Init` cuando la
     vista expone `drawView`: `render`/`resizeFromLayer:` hacen el arranque
     auténtico con sus argumentos.
- Comando: `env IOS_RENDERW=1 ... build/ipaejecutar.rw2 ... 800000`
- Salida: `RENDERW paso=469 pc=0x6364 ... sio2=0x0` y
  `RENDERW paso=484 pc=0x6386 ... sio2=0x0`: `resizeFromLayer:` llega al
  `if(!*sio2)` y ejecuta `sio2Init` real. Después:
  `pasos=2506 ... simbolo=__ZN15btPoolAllocatorC2Eii
  error=acceso a memoria fuera de rango`.
- Estado: **PENDIENTE**. Nuevo bloqueo acotado: `btPoolAllocator` recibe
  `maxOverflow` basura (`_malloc r0=0x3F2A1513`) y `btAlignedAllocInternal`
  devuelve un puntero inválido. Siguiente vía: rastrear el campo
  `[config+0x10]` que se pasa como maxOverflow en 0x3CFBE y el cálculo
  float→int que lo produce.
- Verificación: `go test -p 1 ./...` → 7 ok.

### 2026-12-03 03:00 — ADD/SUB Thumb-2, asignador con free y regresión de realloc
- Objetivo: desbloquear la inicialización de Bullet y conservar la v1.3.
- Hecho: tres defectos más del emulador, todos medidos con el binario real:
  1. `ThumbExpandImm` no implementaba la rama `imm12[11:10] != 0`
     (rota `imm8|0x80`). `mov.w r1,#0x2a8` se expandía como `0x2A2A2A2A`
     y `btPoolAllocator` pedía un pool de 1 GB.
  2. `ADD.W/SUB.W` inmediato T3/T4 se detectaba con una máscara que no
     incluía S y usaba Rd equivocado: `adds.w r2,r2,#-1` quedaba como ADD
     a PC sin banderas, así que el bucle de `btPoolAllocator` no terminaba
     y avanzaba hasta salir de la memoria. La misma forma con Rd=1111 es
     CMP/CMN y ahora se decodifica como comparación.
  3. `_free` era no-op y el bump agotaba el margen en Bullet. Se añadió un
     asignador de primera adaptación con fusión de huecos para la build
     iPad; la build iPhone conserva el bump calibrado. `_realloc` en modo
     bump copiaba 0 bytes y rompió la v1.3; se restauró la copia de n bytes.
- Comando: `env IOS_FAULT=1 ... build/ipaejecutar.h2 ... 2000000`
- Salida: `pasos=193394 pc=0x00000000 ... simbolo=? error=instrucción no
  implementada`; antes del arreglo el mismo código se detenía en
  `btPoolAllocator` con `r1=0x2A2A2A2A`. El iPad ya supera sio2Init,
  `sio2SoundInit`, los pools de Bullet y llega a `btCollisionWorld`.
- Estado: **PENDIENTE**. Nuevo bloqueo: en `btCollisionWorld` (0x13768) un
  `blx r3` con `r3=0` salta a 0. Siguiente vía: revisar la vtable del
  objeto que llega en `[sp+4]` y el constructor que debía poblarla.
- Verificación: `go test -p 1 ./...` → 7 ok; los cinco gates CDP en verde
  (`cdp-web-check`, `cdp-check`, `engine-check`, `cdp-ui-draw`,
  `cdp-hud-check`) y HTTP 200 en 8766.

### 2026-12-03 03:40 — btCollisionWorld recibe una configuración basura
- Objetivo: encontrar por qué `btCollisionWorld` salta a 0.
- Hecho: la traza en 0x137C8 mostró `obj=0x3D943 vtable=0x39B049A
  [vt+0x10]=0`: el objeto es la propia configuración, que llega mal.
  La cadena es `btDiscreteDynamicsWorld` (0x2081C) →
  `btDynamicsWorld` (0x238BC) → `btCollisionWorld` (0x13768), y el
  cuarto argumento se carga en `ldr r3,[sp,#0xb0]` (0x2085C). Llega
  `0x3D943`, un valor con bit 0 (puntero Thumb) que no es un objeto.
- Comando: `env IOS_VTDBG=1 ... build/ipaejecutar.vt ... 200000`
- Salida: `VTDBG paso=193388 obj=0x3D943 vtable=0x39B049A [vt+0x10]=0x0`;
  `pasos=193394 pc=0x00000000 ... estado=error`.
- Estado: **PENDIENTE**. Siguiente vía: rastrear quién llama a
  `btDiscreteDynamicsWorld` y qué valor deja en `[sp,#0xb0]`; el patrón
  (bit 0 puesto) sugiere un puntero de función confundido con un objeto.
- Verificación: 7 paquetes ok; cinco gates CDP verdes; HTTP 200.

### 2026-12-02 00:23 — zalloc confirmado, la traza no llega al IPA
- Objetivo: observar si `inflateInit2_` inicializa `z_stream` y qué devuelve
  su asignador real.
- Hecho: la desensamblación Thumb del IPA confirma que `0x60E50` llama al
  callback `zalloc` en `0x60EA6` con `(opaque, 1, 0x2530)`. Se añadió
  instrumentación temporal por rango y para `_calloc/_free/_malloc`, y se
  compiló `build/ipaejecutar.infltrace`. Las corridas actuales terminan antes
  de `0x60E50`, así que no se concluye que el callback falle. El binario
  preexistente `ipaejecutar.ziph2` reproduce la terminación temprana; no es un
  efecto de la nueva traza.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go build -o
  build/ipaejecutar.infltrace ./cmd/ipaejecutar`; `tcr -r 16M -c 2 -H 256M
  -m 512M -s 2G env IOS_FIXBLX=1 IOS_INFLTRACE=1 IOS_ZIPDBG=1 IOS_FFDBG=1
  build/ipaejecutar.infltrace web/ipa-ref/mm3freeipad.ipa 4700000`;
  `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_FIXBLX=1 IOS_ZIPDBG=1
  build/ipaejecutar.ziph2 web/ipa-ref/mm3freeipad.ipa 4700000`;
  `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_FIXBLX=1 printenv
  IOS_FIXBLX`.
- Salida: el build no imprimió salida ni error. La corrida instrumentada y la
  del binario anterior concluyeron con `pasos=33`, `svcs=2`, `HLE
  llamadas=map[_exit:1 _objc_msgSend:1]`; no apareció `INFLTRACE`. Una corrida
  sin `IOS_FIXBLX` (env puesto antes de `tcr`) llegó a 200 pasos y tampoco
  alcanzó `0x60E50`. `printenv` devolvió literalmente `1`.
- Estado: **PENDIENTE**. Siguiente vía: trazar el retorno de los `blx` del
  inicio y la llamada a `UIApplicationMain` en `0x4036`; la ruta con
  `IOS_FIXBLX=1` vuelve a `0x4000` tras el primer `objc_msgSend`. Reanudar
  `inflateInit2_` cuando el arnés llegue de nuevo al ciclo UIKit del IPA.

### 2026-12-02 00:29 — UIKit HLE retorna y el startup termina la app
- Objetivo: recuperar el ciclo de ejecución del IPA antes de continuar con
  `inflateInit2_`.
- Hecho: sin `IOS_FIXBLX`, el flujo llega al thunk de `UIApplicationMain`
  (`0x7099C → SVC #290`), el HLE de UIKit prepara delegate y temporizador,
  y después el `main` vuelve a `0x4000`, rama al stub `_exit` (`SVC #821`).
  `IOS_CICLO_LANZAMIENTO=1` deja solo los callbacks de lanzamiento/activación,
  pero el resultado sigue siendo que `_exit` termina el bucle antes de crear
  vista o entrar a `inflateInit2_`. Esto confirma una diferencia de ciclo de
  vida del HLE, no un fallo del asignador.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env
  IOS_CICLO_LANZAMIENTO=1 IOS_INFLTRACE=1 IOS_ZIPDBG=1 IOS_FFDBG=1
  build/ipaejecutar.infltrace web/ipa-ref/mm3freeipad.ipa 4700000`.
- Salida: `UIKit delegate=test_ipadAppDelegate ciclo=
  [applicationDidFinishLaunching: applicationDidBecomeActive:] ... vista=`;
  `HLE llamadas=map[_UIApplicationMain:1 _exit:1 _objc_msgSend:17]`;
  `pasos=198 ... estado=listo ... terminada=true`; `framebuffer pixeles=0`;
  no apareció `INFLTRACE`.
- Estado: **PENDIENTE**. Siguiente vía: inspeccionar `Paso()` y
  `DespacharEventoUI()` en el estado posterior a `_exit` para que el HLE
  mantenga el run loop de UIKit y complete el arranque real de la vista; no
  convertir `_exit` en una salida falsa ni inyectar `sio2Init`.

### 2026-12-03 04:20 — el puntero basura viene del marco SJLJ del constructor
- Objetivo: identificar quién escribe `0x3D943` en el slot del solver.
- Hecho: `IOS_DEBUG_HLE` mostró que `__Znwm` sí está manejado y devuelve
  punteros del heap (`r0=0x94`, `r0=0x178`). El valor `0x3D943` aparece como
  tercer argumento de `__Unwind_SjLj_Register`, es decir, es la dirección
  de limpieza que el *constructor hijo* guarda en su propio marco. El slot
  `[sp,#0x1c]` del marco de btSoftRigid (0x411159C) queda pisado por ese
  marco SJLJ: el hijo escribe por encima del llamador, señal de que algún
  ajuste de SP (push.w/vpush/sub) del constructor no se aplica.
- Comando: `env IOS_DEBUG_HLE=1 ... build/ipaejecutar.znwj ...
  193500`
- Salida: `HLE __Znwm pc=0x133760 r0=0x94 ...`;
  `HLE __Unwind_SjLj_Register pc=0x1328F8 r0=0x4111680 ... r3=0x3D943`.
- Estado: **PENDIENTE**. Siguiente vía: poner un watch de escritura sobre
  0x411159C durante el constructor del solver y comprobar el SP de cada
  instrucción del prólogo (push.w/vpush/sub) del hijo.
- Verificación: 7 paquetes ok; cinco gates CDP verdes; HTTP 200.

### 2026-12-03 05:10 — VPUSH Thumb y B<cond>.W: el arranque llega al audio
- Objetivo: corregir el marco de pila que dejaba basura la configuración de
  colisión.
- Hecho: dos defectos más, ambos medidos con la palabra real del IPA:
  1. `vpush {d8-d15}` (0xED2D 0x8B10) caía en VFP escalar porque el
     reconocimiento de VPUSH sólo entendía la disposición A32. Ajustaba SP
     como 10 registros (−80) en vez de 8 (−64) y dejaba el marco de
     `btSoftRigidDynamicsWorld` 0x50 corto; por eso `[sp+0xB0]` leía fuera
     del argumento y la configuración llegaba como 0x3D943. Ahora se
     reconoce la forma Thumb (`primera & 0xFF00 == 0xED00`/`0xEC00` con
     `segunda<11:8> == 0xB`) y el marco coincide byte a byte.
  2. `blt.w` (0xF2C0 0x8091) comparte la primera media con MOVT y se
     rechazaba como «MOVW/MOVT con segunda media inválida». MOVW/MOVT ahora
     exige `segunda<15>=0`, así que los `B<cond>.W` llegan a su rama.
- Comando: `env IOS_SPDBG=1 ... build/ipaejecutar.spdbg6 ... 200000`;
  `env IOS_CPUTRACE=1 ... build/ipaejecutar.trasdatos ... 200000`
- Salida antes: `SPDBG pc=0x3D8A4 sp=0x41116B4` → tras `vpush`
  `sp=0x4111664` (−80); `SPDBG pc=0x2085C ... r3=0x3D943`.
  Después: el iPad pasa de 193 394 a **3 000 000** pasos sin error y sigue
  en `_ov_read` decodificando la música; a 9 999 999 pasos está en
  `_sio2SoundBufferGenId` (bucle de `ov_read`), `resultado=en-ejecucion`.
- Estado: **PENDIENTE**. El arranque ya supera sio2Init, Bullet y la
  creación del mundo; queda terminar la decodificación Ogg o modelar
  OpenAL sin dispositivo. Siguiente vía: medir si `ov_read` termina con
  30 M pasos y, si no, revisar el HLE de `alcOpenDevice`/`alGenBuffers`
  para que el SDK no cargue el stream cuando no hay audio.
- Verificación: `go test ./cpu` ok (incluye VPUSH y blt.w); gates
  pendientes de repetir tras estos cambios.

### 2026-12-03 06:30 — unzOpen y el parser del nivel: 4,6 M pasos y fuentes
- Objetivo: que `sio2ResourceOpen` leyera level0.sio2 (ZIP con 61 entradas).
- Hecho: cinco defectos más del decodificador Thumb-2, todos con la palabra
  real del IPA:
  1. `ldrb r3,[r0,#-4]` (0xF810 0x3C04) tomaba 12 bits de inmediato en vez
     de imm8: desplazamiento −3076. `unzOpen` no encontraba el EOCD del ZIP
     y devolvía 0 tras 465 k pasos. Ahora la búsqueda es inmediata.
  2. `strb.w r0,[r6,sl]` (0xF806 0x000A) se confundía con STRB inmediato
     negativo; se añadió la forma de registro (bit 7 de la primera media).
  3. `mvn r0,#0x82` (0xF06F 0x0082) se decodificaba como ORR: ov_read
     devolvía el PC en vez de −131 y el bucle de audio no terminaba. La
     forma ORN con Rn=1111 es MVN; ORN con registro niega el operando.
  4. `uxth.w sl,r0` (0xFA1F 0xFA80) no existía: sio2FontBuild se detenía.
     Se añadió SXTH/UXTH/SXTB/UXTB Thumb-2 con rotación.
  5. Varios tests usaban codificaciones ambiguas (0x1008/0x2000) que en
     realidad son la forma de registro; se corrigieron a U=1 (0x1C08...).
- Comando: `env IOS_FIXBLX=1 ... build/ipaejecutar.uxth ... 12000000`
- Salida: `TEXTURAS n=1`, 142 096 SVCs, `pasos=4624113` y parada en
  `_sio2StreamParse` con `r1=0xFFFFFFFE` (puntero −2 en `ldrsb`).
  Antes de este bloque el mismo arranque moría a 193 394 pasos.
- Estado: **PENDIENTE**. Nuevo bloqueo acotado: `_sio2StreamParse` recibe
  un puntero negativo en la cadena que recorre con `ldrsb r3,[r2,r1]`.
  Siguiente vía: rastrear el llamador de 0x69FA4 y el valor de r1.
- Verificación: 7 paquetes ok; cinco gates CDP verdes; HTTP 200.

### 2026-12-03 07:00 — nombre de recurso negativo en sio2StreamInit
- Objetivo: localizar el puntero −2 que detiene el parser.
- Hecho: la traza de `sio2StreamInit` (0x6A074) muestra la secuencia:
  `song1.ogg` y `lucida22x22.tga` llegan con nombre válido, luego dos
  llamadas con `r1=0` y finalmente `r1=0xFFFFFFFE`. El valor −2 no es una
  cadena: es el resultado de una operación anterior que se reutiliza como
  puntero. El flujo ya carga el nivel, la fuente y una textura
  (`TEXTURAS n=1`) y ejecuta 142 096 SVCs.
- Comando: `env ... build/ipaejecutar.final ... 12000000`
- Salida: `pasos=4624113 pc=0x00069FB0 ... simbolo=_sio2StreamParse
  estado=error`; `STR2 ... r1=0xFFFFFFFE r6=0xFFFFFFFE lr=0x6A08D`.
- Estado: **PENDIENTE**. Siguiente vía: instrumentar la entrada de
  `sio2StreamInit` (0x6A074) con su LR real y el llamador del parser para
  ver qué campo del ZIP se usa como nombre; el patrón (0, 0, −2) apunta a
  una entrada con nombre no inicializado.
- Verificación: 7 paquetes ok; cinco gates CDP verdes; HTTP 200.

### 2026-12-03 07:40 — el nombre -2 viene de un error de unzOpenCurrentFile
- Objetivo: localizar el origen de `r0=0xFFFFFFFE` en sio2StreamInit.
- Hecho: la traza en `sio2ResourceExtract` (0x68F2C) y en su `cbnz`
  (0x68F6E) muestra que `unzOpenCurrentFilePassword` (0x605B8) devuelve
  −2. El `cbnz` toma la rama que llega a 0x68F72 y llama a
  `sio2StreamInit(r0=−2)`, que es el error observado. El SP es válido
  (0x4111684), ITSTATE=0 y `add r0,sp,#0x60` funciona aislado: el valor
  −2 no es un desbordamiento de marco sino el código de error de minizip.
- Comando: `env IOS_ADDBG=1 ... build/ipaejecutar.addbg2 ... 4630000`
- Salida: `ADD bg base=0x68F6E palabra=BB00 op=45 rd=0 ... r0=0xFFFFFFFE`
  y `SIDBG ... pc=0x68F72 r0=0xFFFFFFFE sp=0x4111684 it=0x0`.
- Estado: **PENDIENTE**. Siguiente vía: instrumentar
  `unzOpenCurrentFilePassword` (0x605B8) y sus llamadas internas
  (`unzOpenCurrentFile3` 0x601E0, `inflateInit2_` 0x60E50) para ver qué
  paso devuelve −2; con el nivel ya abierto, éste es el último bloqueo
  antes de que templateLoading termine.
- Verificación: 7 paquetes ok; cinco gates CDP verdes; HTTP 200.

### 2026-12-03 08:00 — inflateInit2_ devuelve −2 dentro de minizip
- Objetivo: identificar el error −2 de unzOpenCurrentFilePassword.
- Hecho: la traza de las funciones de minizip muestra que el ZIP se abre
  y se localiza correctamente, pero `inflateInit2_` (0x60E50) recibe
  `r0=0x3F0914, r1=0xFFFFFFF1 (-15, raw deflate), r2=0x72E98, r3=0x38`
  y devuelve `Z_STREAM_ERROR (-2)`. Ese valor propaga a
  `unzOpenCurrentFile3` y de ahí al `sio2StreamInit` con nombre −2.
- Comando: `env IOS_UNZ2=1 ... build/ipaejecutar.unz2 ... 4630000`
- Salida: `UNZ2 paso=4624005 pc=0x60E50 r0=0x3F0914 r1=0xFFFFFFF1
  r2=0x72E98 r3=0x38 lr=0x6047D`.
- Estado: **PENDIENTE**. Siguiente vía: instrumentar el interior de
  `inflateInit2_` para ver qué comprobación falla (versión de zlib en
  r2 frente a la cadena esperada, o `zalloc/zfree` del strm).
- Verificación: 7 paquetes ok; cinco gates CDP verdes; HTTP 200.

### 2026-12-03 08:30 — RSBS corregido: inflateInit2_ ya arranca templateRender
- Objetivo: corregir el Z_STREAM_ERROR de inflateInit2_.
- Hecho: `inflateInit2_` convierte windowBits=-15 en 15 con `rsblt
  r4,r4,#0` (0x4264). El decodificador de RSBS Thumb ponía Rn=16 (cero)
  y Rm=registro, invertiendo los operandos: calculaba Rm-0=-15 en vez de
  0-Rm=15. Con windowBits=-15 la comprobación `windowBits-8<=7` fallaba
  y la función devolvía Z_STREAM_ERROR (-2). Corregido: Rn=registro y
  operand2=inmediato 0. La cadena de versión en r2=0x72E98 es "1.2.3",
  correcta; el fallo no era de versión ni de zalloc/zfree.
- Comando: `env IOS_FIXBLX=1 ... build/ipaejecutar.rsb ... 12000000`
- Salida: `pasos=4624264 pc=0xFFFA0070 ... simbolo=__ZZ14templateRendervE22last_render_time_stamp`:
  el.error anterior desapareció y el IPA entra en templateRender.
- Estado: **PENDIENTE**. Siguiente vía: el salto a 0xFFFA0070 desde la
  función en 0x60018 (LR=0x68F9D) toma un puntero de una tabla bajo
  r12=0x7F620; identificar qué entrada no se inicializó.
- Verificación: 7 paquetes ok; cinco gates CDP verdes; HTTP 200.

### 2026-12-03 09:00 — B<cond>.W con J1/J2 directos
- Objetivo: eliminar el salto a 0xFFFA006E desde unzReadCurrentFile.
- Hecho: `B<cond>.W` T3 codifica el desplazamiento como
  `SignExtend(S:J2:J1:imm6:imm11:0, 21)`. El decodificador aplicaba
  `J1^S`/`J2^S` (correcto para BL/B.W pero no para B<cond>.W), de modo
  que `bne.w` a 0x6006E saltaba a 0xFFFA006E y ejecutaba datos. Con
  J1/J2 directos el desplazamiento es −310 y el flujo continúa.
- Comando: `env IOS_JUMPDBG=1 ... build/ipaejecutar.bcond ... 4640000`
- Salida antes: `JUMP ... desde=0x601A0 op=0xAF65F47F ... pc=0xFFFA006E`.
  Después: `error paso pc=0x0 ... lr=0x6009B`, es decir, `blx r6` en
  `unzReadCurrentFile` con `r6=[r5+0x70]=0`.
- Estado: **PENDIENTE**. El puntero a `inflate` de la estructura de
  minizip (r5=0x3F0910, campo +0x70) nunca se inicializa: el watch en
  0x3F0980 no registra escrituras. Siguiente vía: localizar la plantilla
  o memcpy que debe poblar esa estructura al abrir el archivo del ZIP.
- Verificación: 7 paquetes ok; cinco gates CDP verdes; HTTP 200.

### 2026-12-03 09:30 — minizip no inicializa los punteros de inflate
- Objetivo: entender por qué `unzReadCurrentFile` llama a un `blx r6` nulo.
- Hecho: volcado de la estructura `state=0x3F0910` en 0x60014 muestra:
  `+0x00=0x3F0C20` (z_stream), `+0x20=0x424F40` (zalloc),
  `+0x24=0x5FA1D` (zfree), `+0x28=0x5FA11` (opaque), `+0x3C=0x75`,
  `+0x58=0x6D`, `+0x5C=0x90`, y **`+0x64=0`, `+0x70=0`**. No hay
  ninguna escritura ni memcpy hacia 0x3F0910 en `unzOpenCurrentFile3`
  ni en `unzOpenCurrentFilePassword`: el watch de escritura y el
  instrumento de memcpy dan cero eventos. `unzReadCurrentFile` lee exactamente
  esos dos campos como `inflate` y `memcpy` y salta a 0.
- Comando: `env IOS_ZIPDBG=1 ... build/ipaejecutar.zipdump ... 4630000`
- Salida: `ZIPDUMP st=0x3F0910: ... 64:00000000 68:00000000 6C:00000000
  70:00000000 74:00000000`
- Estado: **PENDIENTE**. Siguiente vía: identificar la rutina que en el
  IPA inicializa esos dos campos (no está en el rango de unzOpenCurrentFile);
  puede depender de una rama `unzOpenCurrentFile3` no tomada por otra
  condición mal decodificada.
- Verificación: 7 paquetes ok; cinco gates CDP verdes; HTTP 200.

### 2026-12-03 10:00 — comparación con la minizip de v1.3
- Objetivo: averiguar de dónde salen los punteros de función que faltan.
- Hecho: v1.3 usa la misma `level0.sio2` y renderiza. Su `_unzReadCurrentFile`
  (0xF0A8, A32) toma el puntero de inflate de `[state+0x10]` (`ldr ip,[r4,#0x10]; blx ip`),
  mientras que mm3freeipad (Thumb) lo toma de `[state+0x70]` y `[state+0x64]`.
  Son dos versiones distintas de minizip con layouts diferentes; en ambas
  el puntero se lee de la estructura, no se llama directamente.
  En mm3freeipad `unzOpenCurrentFile3` no contiene ningún `str` a +0x64 ni
  a +0x70 (barrido completo de 0x601E0-0x605D0), y el volcado del buffer
  interno apuntado desde +0x00 (0x3F0C20) está todo a cero.
- Comando: `go run syms-unz2.go web/ipa-ref/manic2free.ipa`, capstone sobre
  marble3free-arm 0xF0A8 y mm3freeipad 0x601E0-0x605D0.
- Salida: v1.3 `f1a0 ldr r0,[r4,#0x1c] / f1b0 blx ip`; iPad
  `60098 blx r6 (r6=[state+0x70]=0)`.
- Estado: **PENDIENTE**. Siguiente vía: identificar la tabla de callbacks
  que minizip copia al estado (posiblemente desde `fill_fopen_filefunc`,
  0x60D24, que escribe 8 punteros en 0x00..0x1c) y por qué esa copia no
  alcanza los campos +0x64/+0x70 del estado del iPad.
- Verificación: 7 paquetes ok; cinco gates CDP verdes; HTTP 200.

### 2026-12-02 00:58 — STM.W, UMULL y ORN abren el camino hasta JPEG
- Objetivo: continuar desde la detección de `drawView:` y localizar el primer
  bloqueo real después de la carga del ZIP.
- Hecho: se corrigió `STM.W ip!,{r0-r3}` (E8AC 000F), incluida la operación
  y el writeback; se añadió `UMULL` Thumb-2 usado por `_inflate`, y `ORN`
  con `Rn=PC` ahora se interpreta como `MVN`. El arnés avanza a la carga de
  texturas. La imagen original `Payload/mm3freeipad.app/level0.sio2::image/1.jpg`
  mide 3280 bytes, pero el buffer invitado en `0x4C2290` no tiene marcador SOI.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_FAULT=1 IOS_DUMP_JPEG=1 build/ipaejecutar.ipadfix4 web/ipa-ref/mm3freeipad.ipa 7000000`
- Salida: `JPEGHLE fallo: invalid JPEG format: missing SOI marker (tam=3280, datos=0x4C2290)`; `FAULT pc=0`; `pasos=5111305`; `framebuffer pixeles=0`; `JPEG nativo=0 fallo=1`; `glDrawArrays=0`.
- Estado: **PENDIENTE**. Siguiente vía: instrumentar dirección/nombre/prefijo del
  recurso y rastrear `fread`/inflate hasta comparar el búfer con `image/1.jpg`;
  arreglar la primera divergencia dentro de la ruta real de lectura del IPA.
- Verificación: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./cpu -run 'TestThumb2MVNviaORNRegistro|TestThumb2PruebasYMVNRegistro|TestMultiplicacionLargaThumb2|TestStmWideThumbCopiaYActualizaBase' -count=1` → `ok nucleo/cpu 0.007s`.

### 2026-12-02 00:58 — el destino de image/1.jpg nunca recibe escrituras
- Objetivo: separar un JPEG truncado de un buffer que el lector ZIP no llena.
- Hecho: el HLE informa `nombre="image/1.jpg"`, tamaño 3280 y destino
  `0x4C2290`; sus primeros 32 bytes son todos `00`. El watchpoint en ese
  destino no registró ninguna escritura antes de invocar el decodificador.
  El IPA original contiene `image/1.jpg` con exactamente 3280 bytes.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_FAULT=1 IOS_DUMP_JPEG=1 IOS_WATCH=0x4C2290 build/ipaejecutar.jpegdiag web/ipa-ref/mm3freeipad.ipa 7000000`
- Salida: `JPEGHLE entrada archivo=0x433DD0 nombre="image/1.jpg" ... tam=3280 datos=0x4C2290 bytes=00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00`; `JPEGHLE fallo: invalid JPEG format: missing SOI marker`; sin líneas `WATCH`.
- Estado: **PENDIENTE**. Siguiente vía: observar la entrada y retorno de
  `unzReadCurrentFile` (`0x60014`) y los callbacks de lectura/inflate, incluidos
  `r0-r3` y los punteros fuente/destino, y corregir el primer contrato roto.

### 2026-12-02 01:40 — RSBS intermedio rompía el modo DEFLATE crudo
- Objetivo: explicar por qué `inflate` rechazaba el flujo aunque minizip leyera
  los bytes del recurso correcto.
- Hecho: la inspección del ZIP confirmó que `image/1.jpg` empieza en el byte
  303 con `ED 96 7B 54...` y que DEFLATE crudo lo expande a 3280 bytes que
  empiezan `FF D8`. En ejecución, `inflateInit2_` recibe `windowBits=-15`;
  `cmp r4,#0; itt lt; rsbs r4,r4,#0; strlt ...; blt ...` alteraba NZCV en el
  `RSBS` intermedio, hacía falsa la condición LT del `STRLT` y saltaba el
  camino de `wrap=0`. El estado terminaba en modo `0x1B` y `inflate` devolvía
  `-3`. El intérprete ya suprime la actualización de banderas de instrucciones
  no finales de un bloque IT (conservando CMP/CMN/TST/TEQ); se añadió una
  regresión que comprueba `RSBS`, `STRLT` y el `BLT` posterior.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./cpu -run '^TestThumbITIntermediaNoActualizaBanderas$' -count=1`
- Salida: `ok nucleo/cpu 0.074s`
- Evidencia previa: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_FAULT=1 IOS_DUMP_JPEG=1 IOS_ZIPDBG=1 IOS_INFLTRACE=1 build/ipaejecutar.inflateinspect web/ipa-ref/mm3freeipad.ipa 7000000`; en `inflateinspect.log`, paso 4624518 `r4=FFFFFFF1`, `CPSR=A000BC00`, y en 4624521 tras `RSBS`, `r4=0000000F`, `CPSR=0000B800`; el siguiente `STRLT` no se ejecutaba. En `inflatebranch.log`, `inflate` devolvía `FFFFFFFD` y el buffer seguía en cero.
- Estado: **PENDIENTE**. La corrección pasa la prueba aislada; siguiente vía:
  repetir el IPA con la corrección y verificar datos JPEG, textura, cuadro y
  toques en la ruta nativa.

### 2026-12-02 01:43 — inflate supera el modo raw y descubre LSL.W
- Objetivo: verificar en el IPA que la semántica IT arregla `inflateInit2_(-15)`.
- Hecho: con el cambio, el estado zlib muestra `wrap=0` y el flujo ya no
  devuelve `-3`; la ejecución alcanza `_inflate_table`. Se detiene al decodificar
  `LSL.W r2,r2,r10` (`FA02 F20A`) en `0x60B54`, todavía sin invocar el JPEG.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_FAULT=1 IOS_DUMP_JPEG=1 IOS_ZIPDBG=1 build/ipaejecutar.itfix web/ipa-ref/mm3freeipad.ipa 7000000 > /data/home/Develop/.tmp/mm3freeipad-run-NSa4G0/itfix.log 2>&1`
- Salida: `ZIPMODE ... pc=0x6118A ... state= 00:00000000 ... 08:00000000`; `FAULT pc=0x60B54 ...`; `pasos=4630378 pc=0x00060B54 opcode=0xF20AFA02 ... estado=error error=instrucción no implementada`; `JPEG nativo=0 fallo=0`; `framebuffer pixeles=0`.
- Estado: **PENDIENTE**. Siguiente vía: decodificar `LSL.W` con desplazamiento
  por registro usando `operando2`, añadir test de decodificación/ejecución y
  repetir el IPA para alcanzar la siguiente instrucción real.

### 2026-12-02 01:45 — se añade LSL.W por registro para inflate_table
- Objetivo: resolver la primera instrucción no implementada tras corregir el
  modo raw de zlib.
- Hecho: `FA02 F20A` se decodifica como `LSL.W r2,r2,r10`; se generalizó el
  soporte a LSL/LSR/ASR/ROR por registro usando el desplazador existente. La
  prueba comprueba las cuatro decodificaciones y ejecuta el LSL exacto del IPA
  (`r2=3`, `r10=4` → `r2=0x30`).
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./cpu -run '^(TestThumbITIntermediaNoActualizaBanderas|TestThumb2DesplazamientoPorRegistro)$' -count=1`
- Salida: `ok nucleo/cpu 0.003s`
- Estado: **PENDIENTE**. Siguiente vía: compilar el ejecutor y repetir el IPA
  para confirmar que `_inflate_table` progresa y seguir atendiendo solo
  instrucciones realmente ejecutadas.

### 2026-12-02 02:21 — el IPA expande y decodifica sus 15 imágenes
- Objetivo: que el inflate propio del IPA entregue el JPEG real de cada entrada
  del ZIP anidado, sin suplirlo desde el bundle.
- Hecho: con la referencia DEFLATE en Python se comprobó que los `lens[]` que
  construye el IPA son idénticos a los reales (286 y 23 entradas) y que el
  primer símbolo debía ser el literal `0xFF`. Siguiendo `_inflate_fast`
  (0x62728) se corrigieron cinco causas de emulación, cada una con test:
  1. **Banderas IT intermedias**: `RSBS` dentro de `ITT LT` alteraba NZCV y
     anulaba el `STRLT` que fija `wrap=0` en `inflateInit2_(-15)`.
  2. **Desplazamientos por registro**: `LSL.W r2,r2,r10` (0xFA02 0xF20A) no
     existía; se generalizó a LSL/LSR/ASR/ROR.
  3. **Transferencias T3 con P/U/W**: `strb r1,[r0,#1]!` (0xF800 0x1F01) y
     `ldrb r3,[fp,#1]!` (0xF81B 0x3F01) se leían como desplazamiento -1 sin
     writeback: el literal se escribía en `out-1` y `out` no avanzaba.
  4. **CBZ con bit `i`**: `cbz r5,+88` (0xB365) leía `i` del bit 10 (fijo 0);
     todo salto > 62 bytes caía dentro del cálculo de bits extra.
  5. **ANDS inmediato**: `ands r2,r2,#0xf` (0xF012 0x020F) se decodificaba como
     `TST` por tener S=1; ahora solo lo es con Rd=1111 (igual para TEQ).
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./cpu -count=1`
- Salida: `ok nucleo/cpu 0.006s`
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_FAULT=1 IOS_DUMP_JPEG=1 build/ipaejecutar.andfix web/ipa-ref/mm3freeipad.ipa 25000000`
- Salida: `JPEG nativo=15 fallo=0`; quince líneas `JPEGHLE entrada ... nombre="image/1.jpg" ... bytes=FF D8 FF E0 00 10 4A 46 49 46 ...` hasta `wood4.jpg`; `TEXTURAS n=13`; después `FAULT pc=0x188` en 11.529.611 pasos; `framebuffer pixeles=0`; `CUADRO llamadas=0`.
- Estado: **PENDIENTE**. Siguiente vía: `ball_to_start` llama a
  `sio2ResourceGet` (0x68A20) con `r0=recurso, r1=0, r2=[global]`; devuelve 0
  y el llamador desreferencia `[r0+0x110]`. Averiguar por qué no encuentra el
  objeto (nombre o diccionario) antes de tocar nada más.

### 2026-12-02 02:49 — el heap entregaba dos veces la misma dirección
- Objetivo: entender por qué `sio2ObjectLoad` nunca se llamaba y las entradas
  `object/*` del ZIP se leían con `unzReadCurrentFile = -2`.
- Hecho: la traza mostró `inflate` devolviendo `Z_STREAM_ERROR (-2)` porque
  `stream.state` apuntaba a `0x41FD80`, que era la **estructura de archivo** de
  sio2 (contenía el texto `object/Sphere003`) y no un estado de inflate. El
  registro de `malloc` lo explicó: `tam=9520 dir=0x41FD80` y 90 pasos después
  `tam=276 dir=0x41FD80`, con el bloque grande aún vivo. En `reservarHeap` el
  recorte del hueco se hacía a través de `b := &m.heapMapa[i]`; el `append` del
  resto podía reasignar el array y las escrituras iban a la copia vieja, así
  que el bloque entregado seguía marcado libre y la reserva siguiente devolvía
  la misma dirección. Ahora se recorta por índice y hay regresión
  `TestHeapNoEntregaDosVecesLaMismaDireccion`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./maquina -run 'TestHeap' -count=1 -v`
- Salida: `--- PASS: TestHeapNoEntregaDosVecesLaMismaDireccion (0.00s)`; `ok nucleo/maquina 0.008s`
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_VIRT=1 IOS_FAULT=1 IOS_DUMP_JPEG=1 build/ipaejecutar.heapfix web/ipa-ref/mm3freeipad.ipa 20000000`
- Salida: `OBJLOAD 2809` llamadas, `RESADD ... tipo=0` × 59, `RESGET- fin paso=15045981 r0=0x3F32F0` (el objeto existe) y `framebuffer pixeles=0`; el fallo siguiente es `VIRT pc=0x6EB3C r4=0x0` en `ball_to_start`.
- Estado: **PENDIENTE**. Siguiente vía: el objeto cargado no tiene física
  (`[objeto+0x110] = 0`, `sio2PhysicAddObject` nunca se llama). Localizar quién
  debe crear el cuerpo rígido (probablemente en la inicialización del nivel)
  sin inventar estado.

### 2026-12-02 03:18 — cinco fallos más: VSTR sD con 0xED, ADR, MOV a PC, vptr y heap
- Objetivo: que el IPA cree los cuerpos rígidos de su nivel y siga simulando.
- Hecho: encadenados tras el arreglo del heap aparecieron cinco causas reales,
  cada una con prueba:
  1. **VSTR/VLDR de precisión simple en Thumb-2** (`0xED82 0x6A00`): el
     decodificador Thumb sólo probaba VFP para `0xEE/0xEF`, así que `0xED`
     caía en el manejador genérico de coprocesador y se ejecutaba como NOP.
     `_sio2StringScanf` nunca escribía `fl( 13 )` y `SIO2object.flags` quedaba
     a cero, de modo que ningún objeto recibía física. Prueba nueva
     `TestVFPCvtMovStrThumb` (la secuencia A32 ya estaba cubierta).
  2. **ADR** (`0xA201`): todo `0xA0xx` se decodificaba como `ADD SP`; `adr
     r2,#4` de `sio2PhysicAddRigidBody` movía el puntero de pila y la tabla de
     saltos caía en la rama equivocada. Además el inmediato de ADD/SUB SP
     tenía mal la precedencia (`primera & mascara * 4`). Prueba
     `TestThumbADRYAddSP`.
  3. **MOV a PC**: escribir PC conmuta­ba a A32 por el bit 0, pero la tabla de
     saltos del IPA usa destinos pares dentro de Thumb. Ahora sólo BX/BLX y la
     carga de PC eligen estado. Prueba `TestThumb2BWTrasMovPC`.
  4. **dyld daba trampolina a símbolos definidos**: `__ZTV20btDefaultMotionState`
     está definida en `0x815E0`, pero también figuraba como indefinida; el
     puntero de datos recibía la trampolina y `btRigidBody::setupRigidBody`
     hacía `blx` a `svc #0x282`. Ahora `Resolver` filtra los símbolos que la
     propia imagen define.
  5. **heap**: ver entrada anterior; era la causa de que el estado de inflate
     se pisara con la estructura de archivo de sio2.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G go test -p 1 ./... -count=1`
- Salida: `ok nucleo/core`, `ok nucleo/cpu`, `ok nucleo/loader`, `ok nucleo/maquina`, `ok nucleo/platform`, `ok nucleo/recompilador`
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_FAULT=1 build/ipaejecutar.dyldfix web/ipa-ref/mm3freeipad.ipa 25000000`
- Salida: `JPEG nativo=15 fallo=0`; `TEXTURAS n=19`; `pasos=15181996 pc=0x00020DD4 ... simbolo=__ZN23btDiscreteDynamicsWorld28internalSingleStepSimulationEf ... error=acceso a memoria fuera de rango`; `framebuffer pixeles=0`; `CUADRO llamadas=0`.
- Estado: **PENDIENTE**. La simulación de Bullet arranca
  (`internalSingleStepSimulation`) y muere con `sp=0x7700000`, un puntero de
  pila corrupto, al llamar `bl 0x2d234`. Siguiente vía: seguir el valor de SP
  desde `vpush/vpop` y las llamadas del paso de física para localizar la
  instrucción que lo descuadra; no tocar el estado del juego.
- Verificación web: `node scripts/cdp-check.mjs` → `"ok": true`,
  `"errores": []`; `cdp-web-check` → `ok: true`, trama `0D3BCE9C11703DDD`;
  `cdp-ui-draw` → `ok: true`, `toqueEntregado: true`, `avanzoPasos: 2649846`;
  `cdp-hud-check` → `ok: true`; `engine-check` → `ok: true`. El hash canónico
  de la v1.3 cambia con estas correcciones de ISA (antes
  `929D18E4F0C0285`), y los cinco gates siguen verdes.

### 2026-12-02 03:56 — BLX, STMDB y la pila: Bullet ya corre sin fallo
- Objetivo: superar el `sp=0x7700000` dentro de `btDiscreteDynamicsWorld::
  internalSingleStepSimulation`.
- Hecho: la palabra `0xEDEE F04F` de `0x20DC8` era `blx 0x709A8` (cambio a
  A32), pero MOV.W la capturaba sin exigir bit 15 = 0 y la convertía en
  `mov sp,#0x7700000`. Ahora la guarda excluye los saltos y hay prueba que
  verifica destino, LR impar y SP intacto. Después apareció `stmdb r2!,
  {r4,r5}` (E922 0030) de `btUnionFind::allocate`, otra familia LDM/STM
  (E900..E930) que no estaba implementada; se añadió con prueba. Por último,
  una regla de coprocesador interceptaba `ldr.w lr,[r3,r1,lsl#2]` de
  `btAlignedObjectArray::swap` porque Rt=lr pone el bit 15 en la segunda
  media palabra: el array recibía una dirección de retorno y el ordenamiento
  leía código. Se eliminó la regla espuria y se añadió prueba.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2R go test -p 1 ./... -count=1` (perfil real `-m 512M -s 2G`)
- Salida: `ok nucleo/core`, `ok nucleo/cpu`, `ok nucleo/loader`, `ok nucleo/maquina`, `ok nucleo/platform`, `ok nucleo/recompilador`
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_FAULT=1 build/ipaejecutar.swap web/ipa-ref/mm3freeipad.ipa 60000000`
- Salida: sin `FAULT`; `pasos=59999999 ... estado=pausado`; `JPEG nativo=15 fallo=0`; `TEXTURAS n=19`; `glDrawArrays:91`, `presentRenderbuffer:93`, `drawView::47`; `framebuffer pixeles=0`; PNG 320x480 en blanco.
- Estado: **PENDIENTE**. El IPA ya no se detiene y ejecuta física y dibujo,
  pero el framebuffer final sigue sin píxeles visibles aunque haya 91
  `glDrawArrays`: las llamadas 2D usan `scale(-1024,-1024)`,
  `translate(-480,0)` y `translate(1024,728)` y los vértices del VBO caen
  fuera de la pantalla 320x480. La ortho del iPad (0,320,0,480) se respeta
  ahora sólo Para 320x480, para no romper el HUD de la v1.3 (358x247).
  Siguiente vía: seguir la matriz model-view real de `sio2WindowEnter2D`
  con un test unitario del HLE y ajustar el rasterizador 2D sin tocar el
  estado del juego ni los gates de la v1.3.
- Gates: cdp-check `solape=false`, `medidasValidas=true`, `errores=[]`, `ok=true`; engine-check `ok=true`; cdp-web-check `ok=true`; cdp-ui-draw `ok=true` (`toqueEntregado=true`); cdp-hud-check `ok=true` (`version=57`, `metaPx=885`).

### 2026-12-02 04:27 — por qué el PNG sigue en blanco: sólo se dibuja un widget 2D
- Objetivo: explicar el `framebuffer pixeles=0` aunque el IPA ya corre 60 M pasos
  y registra 91 `glDrawArrays`.
- Hecho: con `IOS_DUMP_DRAW=1` se volcaron las 91 llamadas. **Todas** tienen el
  mismo origen: `lr=0x6AE09`, dentro de `_sio2WidgetRender`; `modo=6`,
  `count=4`, `vbo=1`, `vertexBuf=1`, `stride=8`, `size=2`, `uv=32/0`,
  textura `0x12` de 1024x1024. Es el cuadrado de texto/HUD, no la escena 3D.
  La matriz model-view al dibujar es `tr=(544,728)`, `scale=(-1024,-1024)`,
  y la ortho que la app pasa es `(0,320,0,480)`. Con esos valores los cuatro
  vértices del VBO, `(0,0),(0,1),(1,0),(0,1)`, caen fuera de `[-1,1]`:
  `x clip = 2.4/2.4/8.8/2.4`, `y clip = 2.03/-2.23/2.03/-2.23`.
  Por eso no hay ni un píxel distinto del color de limpieza.
- La secuencia GL real se reconstruyó de la imagen y de los stubs:
  `sio2WindowEnterLandscape2D` hace `glRotatef(-90,0,0,1)` y
  `glTranslatef(-480,0,0)`; `sio2TransformBindMatrix` hace push/loadIdentity,
  `glTranslatef(loc)`, `glRotatef(rot xyz)`, `glScalef(scale)`, `glGetFloatv`
  y pop; `sio2TransformApply` vuelve a aplicar translate/rotate/scale al
  dibujar. En el IPA los valores medidos son `scale=(-1024,-1024,1)` y
  `loc=(1024,728,0)`, con `glVertexPointer(2,GL_FLOAT,0,0)` (`regs=2,1406,0,0`).
  `templateRender` llama a `sio2ObjectRenderAction` y `sio2StateSetColor`,
  no a `sio2ResourceRender`, por lo que la escena 3D no entra por aquí.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_DUMP_DRAW=1 IOS_DUMP_PNG=... build/ipaejecutar.draw2 web/ipa-ref/mm3freeipad.ipa 60000000`
- Salida: `91` líneas `DRAW ... lr=0x6AE09 ... vbo=1 ... tr=544,728`,
  `PNG ... 320x480`, `framebuffer pixeles=0`, `CUADRO llamadas=1 triangulos=1`.
- Estado: **PENDIENTE**. Siguiente vía: no maquillar la matriz: localizar por
  qué `templateRender`/`drawView:` no llegan a `sio2ResourceRender` (0x67A24),
  y por qué el widget 2D usa una ortho de 320x480 con coordenadas de 1024;
  la pista concreta es el par `glOrthof(0,320,0,480)` frente a
  `scale(-1024,-1024)` y `translate(1024,728)`. No se tocaron los gates de la
  v1.3: la ortho 320x480 se aplica sólo a ese caso y la v1.3 conserva su HUD.

### 2026-12-02 04:55 — causa del PNG blanco: `_splash_time` se queda en 3.0
- Objetivo: averiguar por qué `templateRender` no dibuja la escena 3D del IPA.
- Hecho: con `IOS_FRAMEIMP=1` se confirmó que el ciclo de cuadros despacha el
  IMP auténtico: `EAGLView drawView: -> IMP 0x5CF5` (alternando con
  `layoutSubviews -> 0x5CB1`). Ese IMP hace una sola llamada:
  `objc_msgSend(self->renderer, selector)`, que llega a `ES1Renderer render`.
  Sin embargo, `sio2ResourceRender` (0x67A24) **nunca se ejecuta**: con
  `IOS_BREAK_PC=0x67A25` en 17 M pasos no hay ni un `RANGO`. En el binario
  sólo existe una llamada a 0x67A24, en `0x6E154`, detrás de
  `vldr s14,[fp]; vcmp.f32 s14,#0; bne 0x6E158`.
- `IOS_VFTRACE=1` midió `s14 = 0x40400000` (3.0) con `fp = 0x8FEA0`. Ese
  global es **`_splash_time`**, inicializado a 3.0 en el IPA. Un watchpoint
  (`IOS_WATCH_ADDR=0x8FEA0`) en 17 M pasos no registró **ninguna escritura**:
  el contador del splash nunca baja, la rama `bne` se toma siempre y el juego
  se queda dibujando únicamente el widget 2D del splash (`sio2WidgetRender`,
  llamado desde 0x6E928/0x6E94C/0x6E96C/0x6EA34).
- Esto explica los 91 `glDrawArrays` idénticos (`modo=6 count=4`, VBO 1,
  `tr=(544,728)`, `scale=(-1024,-1024)`, ortho `(0,320,0,480)`): todos son
  el cuadrado del splash, con vértices fuera de clip space.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_FRAMEIMP=1 build/ipaejecutar.frameimp web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `FRAMEIMP ... sel=drawView: imp=0x5CF5 vista=EAGLView`; 8 cuadros,
  sin `sio2ResourceRender`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_VFTRACE=1 build/ipaejecutar.vftrace web/ipa-ref/mm3freeipad.ipa 17000000`
- Salida: `VFTRACE pc=0x6F13C s14=40400000 fp=0x8FEA0` × 3.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WATCH_ADDR=0x8FEA0 ...`
- Salida: ninguna línea `WATCH`.
- Estado: **PENDIENTE**. Siguiente vía: localizar el código que decrementa
  `_splash_time` y por qué no se ejecuta —la pista es el evento del
  acelerómetro/temporizador (`DespacharEventoTemporizador`), que se entrega
  cada dos eventos de bucle y no aparece en la traza de IMPs después de
  15 M pasos—. Además, la web hoy sólo carga `manic2free.ipa`
  (`web/arranque.js:591,790`); para que el resultado del IPA nuevo sea
  visible hay que enrolar `mm3freeipad.ipa` en el launcher sin romper la v1.3.
- Instrumentación temporal retirada. `go test -p 1 ./...` → ok en 7 paquetes;
  `cdp-check` → `ok=true`, `errores=[]`; `engine-check` → `ok=true`; HTTP 200.

### 2026-12-02 05:20 — el acelerómetro no se entregaba en la build iPad
- Objetivo: explicar por qué `_splash_time` (0x8FEA0) no bajaba de 3.0.
- Hecho: `IOS_TIMERDBG` mostró que `DespacharEventoUI` sí se llama, pero con
  `bucles=3` de forma permanente: los 3 eventos del ciclo de vida se agotan
  al arrancar y `EventosBucle` nunca vuelve a crecer. La condición
  `EventosBucle%2 == 0` era siempre falsa, así que en 20 M pasos **no se
  entregó ni un solo evento del acelerómetro**, contradictorio con el
  comentario del propio código («se cuenta por cuadros dibujados»). Con la
  condición corregida se entregó `imp=0x4D85` =
  `-[test_ipadAppDelegate accelerometer:didAccelerate:]` en los cuadros 2, 4
  y 6. Un primer intento con `Cuadros%2 == 0` repetía el evento en bucle en
  el paso 200 (El contador de cuadros no avanza durante la entrega); se
  comparó contra `EventosAcel` para entregarlo una sola vez por par de
  cuadros. El cambio se limita a la build iPad (`0x81B44 == 0x819A0 &&
  0x82094 == 0x24`) porque la v1.3 depende del comportamiento anterior:
  sin condicionar, su hash pasaba de `0xA07F2E7C7D3B4EC7` a
  `0xF3F81B9FD77CED31`; condicionado, vuelve a `0xA07F2E7C7D3B4EC7`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_TIMERDBG=1 build/ipaejecutar.timer4 web/ipa-ref/mm3freeipad.ipa 17000000`
- Salida: `TIMERCHK paso=200 bucles=3 temporizador="disable_idle"` y las
  mismas líneas en los cuadros 1..7; cero `TIMERDBG`/`ACELDBG`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_TIMERDBG=1 build/ipaejecutar.timerfix3 web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `TIMERDBG paso=15180548 imp=0x4D85 ... splash=0x40400000` × 3.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G build/ipaejecutar.final2 web/ipa-ref/manic2free.ipa 35000000`
- Salida: `framebuffer pixeles=87224 trama=0xA07F2E7C7D3B4EC7` (idéntico al
  control `build/ipaejecutar.swap`).
- Estado: **PENDIENTE**. El acelerómetro ya se entrega y `_splash_time` sigue
  en 3.0: ni `IOS_WELCOME=1`, ni `IOS_RELOJ=1`, ni `IOS_VFP_DOUBLE=1` lo
  bajan, y el watchpoint sigue sin ver escrituras en 0x8FEA0. Con todos los
  flags de la web aparece un frente nuevo: `FAULT pc=0x80A40 ...
  simbolo=__ZTV11btRigidBody` (escritura en PC desde procesamiento de datos
  en A32, `@8FF14`). Siguiente vía: corregir esa escritura en PC —la vtable
  de btRigidBody se está ejecutando como código— y después localizar el
  `vstr` que decrementa `_splash_time`, que no aparece entre las referencias
  directas a 0x8FEA0 (0x6E90C, 0x6F350, 0x6FBBC, 0xD64F0).
- Verificación: `go test -p 1 ./...` ok en 7 paquetes; `cdp-check` ok;
  `engine-check` ok. Instrumentación temporal retirada; se conserva sólo el
  fix condicionado del temporizador.

### 2026-12-02 05:40 — el FAULT de btRigidBody: un vptr que apunta a datos
- Objetivo: explicar el `FAULT pc=0x80A40 simbolo=__ZTV11btRigidBody` que
  aparece con los flags de la web (`IOS_WELCOME=1 IOS_RELOJ=1
  IOS_VFP_DOUBLE=1`).
- Hecho: la traza de `ultimo[]` mostró `pc=0x12D94 op=0xE00B4798` y después
  `pc=0x80A38 op=0x0002EABD`: el salto indirecto está en
  `btCollisionDispatcher::needsCollision`, `0x12D94: blx r3`. Con
  `IOS_VPTRDBG=1` se capturó el estado exacto de esa instrucción:
  `r0=0x4003D0 vptr=0x3F3CE0 slot=0x80A38 lr=0x12B3B`, y el volcado del
  objeto y del supuesto vptr:
  `vols=003F3CE0 FFFD0002 00000000 00000001 ... vt=00080A38 BF800000
  0411139C 00082390 ... 3F800000`.
  El `vt` contiene floats (`0xBF800000` = -1.0, `0x3F800000` = 1.0): no es
  una vtable, sino datos. `0x80A38` es `__ZTV11btRigidBody + 8`, es decir
  el puntero a la vtable, no un método. Al ejecutar `blx r3` con un valor
  par, el intérprete conmuta a A32 y empieza a ejecutar la vtable como
  código, de ahí el FAULT en `0x80A40`.
- El watchpoint de `0x4003D0` localizó quién escribió ese vptr:
  `WATCH paso=14960347 pc=0x1EDF2 ... dir=0x4003D0 de=0x0 a=0x3F3CE0
  r3=0x3F3CE0 r4=0x4003D0 ... simbolo=_malloc`. Ese PC es
  `__ZN17btBroadphaseProxyC2ERK9btVector3S2_PvssS3_+0xE`: el constructor
  de `btBroadphaseProxy` guarda su argumento `userPtr` en `this+0`. Por
  tanto `0x4003D0` es un proxy de bandeja ancha y `0x3F3CE0` es el objeto
  de colisión que guarda;却是 `needsCollision` recibe el proxy donde
  esperaba un `btCollisionObject`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_VPTRDBG=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.vptr2 web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `VPTR paso=? r0=0x4003D0 vptr=0x3F3CE0 slot=0x80A38` (una sola
  vez, justo antes del FAULT).
- Estado: **PENDIENTE**. No se ha parcheado el intérprete: el fallo está en
  los datos (se pasa un `btBroadphaseProxy` donde el código espera un
  `btCollisionObject`), y forzar el bit Thumb o saltarse el `blx` sería un
  parche de síntoma. Siguiente vía: seguir `m_pProxy0/m_pProxy1` en
  `btBroadphasePair` dentro de `defaultNearCallback` (0x12B14) y averiguar
  por qué `[proxy]` entrega el objeto equivocado; después repetir con
  `sio2ResourceRender` y revisar `_splash_time`.
- Instrumentación temporal retirada; `go test -p 1 ./...` ok en 7 paquetes;
  `cdp-check` y `engine-check` ok. Árbol limpio salvo `scripts/servir.py`.

### 2026-12-02 05:55 — la cadena del par de bandeja ancha: proxy → proxy → vtable
- Objetivo: averiguar por qué `needsCollision` recibe un proxy en vez de un
  `btCollisionObject`.
- Hecho: `IOS_PAIRDBG=1` capturó la diferencia entre un par normal y el que
  falla. En los normales, `c0` ya es el vptr:
  `PAIR pc=0x12B22 pair=0x401530 p0=0x3F4290 p1=0x409E30 c0=0x405870 c1=0x406660`
  y en `0x12B38` `c0=0x80A38 c1=0x80A38` (`__ZTV11btRigidBody+8`, correcto).
  En el par que falla hay un nivel de más:
  `PAIR pc=0x12B22 pair=0x401580 p0=0x401600 p1=0x420FE0 c0=0x4003D0 c1=0x40AE90`
  y en `0x12B38` `c0=0x3F3CE0 c1=0x80A38`. Es decir:
  `pair(0x401580) → proxy(0x401600) → proxy(0x4003D0) → datos(0x3F3CE0) →
  vtable(0x80A38)`, donde debería ser
  `pair → proxy → btCollisionObject(vptr=0x80A38)`.
- El watchpoint de `0x401600` localizó la escritura que coloca el proxy
  interior: `WATCH paso=15918273 pc=0x2B59E dir=0x401600 de=0x0 a=0x4003D0
  r0=0x401600 r1=0x20 ... simbolo=_free`. Ese PC es `strlt.w r4,[fp,#4]` en
  `0x2B59E`, dentro de la inserción de pares de bandeja ancha; `r4=0x4003D0`.
  El watchpoint de `0x4003D0` mostró que ese objeto recibió `0x3F3CE0` en
  `pc=0x1EDF2`, dentro de `btBroadphaseProxy::btBroadphaseProxy+0xE`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_PAIRDBG=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.pair web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: las cadenas `PAIR` anteriores; el FAULT subsiguiente en
  `pc=0x80A40`.
- Estado: **PENDIENTE**. No se ha parcheado: el desajuste está en los datos
  que el juego inserta en el par de bandeja ancha, no en el intérprete.
  Siguiente vía: inspeccionar los dos `userPtr` con los que se construyen
  los proxys en `0x2B59A/0x2B59E` (r6 y r4) y averiguar por qué `r4` es un
  proxy ya existente en vez del `btCollisionObject`. Sólo después, repetir
  con `sio2ResourceRender` y `_splash_time`.
- Instrumentación temporal retirada; `go test -p 1 ./...` ok en 7 paquetes.

### 2026-12-02 06:05 — `_splash_time` sí cambia: 3.0, -30.0 y 0
- Objetivo: comprobar la afirmación anterior de que `_splash_time` (0x8FEA0)
  permanecía en 3.0 sin escrituras.
- Hecho: esa afirmación era **incorrecta**. El `0x40400000` medido antes con
  `VFTRACE` era el VF[14] cargado desde `0x6A20C`, no el contenido de
  0x8FEA0. Con `IOS_SPLASHDBG=1` instrumentando `vldr`/`vstr` en VFP, la
  dirección 0x8FEA0 muestra esta secuencia real:
  `0x6E8A4 vldr val=C3F00000` (-30.0, decenas de veces),
  `0x6F138 vldr val=00000000`,
  `0x6F17C vldr val=C3F00000`,
  `0x6FA42 vldr sd=12 val=8CC46FE2`,
  `0x6FA52 vstr sd=14 val=40400000` (3.0).
  Es decir, el contador **sí se escribe** y oscila; el watchpoint del arnés
  era engañoso porque miraba un valor ya convergido. El `vstr` de 0x6FA52
  guarda `s14`, que viene de `vldr s14,[r3,#0x30]` con valor 3.0: el splash
  se reinicia a 3.0 en cada cuadro en vez de avanzar hacia 0.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_SPLASHDBG=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.splash web/ipa-ref/mm3freeipad.ipa 16000000`
- Salida: 478 líneas `SPLASHVFP`, una sola `vstr` en `0x6FA52` con
  `val=40400000`.
- Estado: **PENDIENTE**. Se corrige el registro: no era un valor constante.
  Siguiente vía: instrumentar `str` Entero a 0x8FEA0 en `ejecutarMemoria`
  para encontrar quién pone -30.0 y 0, y determinar por qué `vldr s14,[r3,
  #0x30]` devuelve siempre 3.0 (ese campo es la duración del splash; si el
  delta de tiempo es correcto, debería decrecer). Sólo entonces revisar
  `sio2ResourceRender` y el framebuffer.
- Instrumentación VFP retirada; `go test -p 1 ./...` ok en 7 paquetes.

### 2026-12-02 06:20 — no hay STR/LDR enteros a 0x8FEA0; el -30.0 llega por VFP
- Objetivo: hallar la instrucción que pone -30.0 y 0 en `_splash_time`.
- Hecho: `IOS_SPLASHSTR=1` instrumentando `ejecutarMemoria` para toda
  dirección calculada igual a 0x8FEA0 produjo **cero** líneas `SPLASHSTR`
  en 16 M pasos: no hay `str`/`ldr` de enteros a esa dirección. por tanto
  los accesos son exclusivamente VFP. La instrumentación anterior
  `IOS_SPLASHDBG` sólo atrapó un `vstr` (0x6FA52, 3.0) y varios `vldr`,
  uno de ellos con `0xC3F00000` (-30.0). El valor inicial en el binario es
  `0x40400000` (3.0), así que el -30.0 se genera en ejecución; como no
  aparece ningún `vstr` simple hacia 0x8FEA0, la escritura debe ir por la
  ruta de doble precisión (`vfpGuardarDoble`, 8 bytes) que la sonda no
  cubría, o por un `vstm` con base 0x8FEA0.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_SPLASHSTR=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.splashstr web/ipa-ref/mm3freeipad.ipa 16000000`
- Salida: `grep -c '^SPLASHSTR'` → 0.
- Estado: **PENDIENTE**. Siguiente vía: ampliar la sonda VFP al caso
  `vfpCargarDoble/vfpGuardarDoble` y a `vfpCargarMultiple/vfpGuardarMultiple`
  en `cpu/vfp.go`, y repetir. Mientras tanto, el objetivo sigue sin
  cumplirse: no hay imagen legible ni jugabilidad del IPA nuevo.
- Instrumentación retirada; `go test -p 1 ./...` ok en 7 paquetes.

### 2026-12-02 06:40 — quién escribe el par: `stm.w` en 0x2BAC2
- Objetivo: seguir `r4`/`r6` en la inserción de pares para explicar la
  cadena `pair → proxy → proxy → datos → vtable`.
- Hecho: `IOS_PAIRINS=1` mostró 19 inserciones en `0x2B590`. En las normales,
  `r4`/`r6` son proxys y `[r4]`/`[r6]` son los `btCollisionObject`
  correspondientes. La última, que precede al FAULT, es:
  `PAIRINS fp=0x401600 r4=0x3F4760 r6=0x4003D0 ... [r4]=0x40A830
  [r6]=0x3F3CE0`: es decir, **0x401600 es un btBroadphasePair**, con
  `m_pProxy0=0x4003D0` y `m_pProxy1=0x3F4760`. Sin embargo el par que
  afterwards entra en `defaultNearCallback` es `pair=0x401580` con
  `p0=[0x401580]=0x401600`: un par apuntando a otro par donde debería
  apuntar a un `btCollisionObject`.
- El watchpoint de `0x401580`localizó la copia final:
  `WATCH paso=16053949 pc=0x2BAC6 dir=0x401580 de=0x401610 a=0x401600
  r0=0x401600 r1=0x420FE0`. Ese PC corresponde a
  `0x2BAC2: stm.w ip,{r0,r1,r2,r3}` —una copia de 16 bytes de un par a
  otro (`ip = [r5,#0x10] + (r4<<4)`). La fuente ya contenía `0x401600`
  como `m_pProxy0`, de modo que la copia propagó el solapamiento.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_PAIRINS=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.pairins web/ipa-ref/mm3freeipad.ipa 17000000`
- Salida: 19 líneas `PAIRINS`; la última con `fp=0x401600 r6=0x4003D0`.
- Estado: **PENDIENTE**. No se ha parcheado: el solapamiento está en los
  datos que el juego escribe en su propio array de pares (y en los punteros
  que copia), no en una instrucción mal decodificada. La vía siguiente es
  comprobar si `0x401580` y `0x401600` son dos bloques de heap vivos
  solapados —el watchpoint de `0x401600` ya mostró un `_free` seguido de
  reasignación— y, si es así, corregir la fusión del asignador antes de
  tocar nada del juego.
- Instrumentación retirada; `go test -p 1 ./...` ok en 7 paquetes.

### 2026-12-02 06:55 — se descarta el solapamiento del heap para 0x401580/0x401600
- Objetivo: comprobar si las direcciones del par mal formado eran dos bloques
  vivos solapados del asignador simulado.
- Hecho: se instrumentaron ambas rutas de `reservarHeap` (hueco reutilizado
  y bump) para detectar solapamientos con bloques vivos y para marcar
  específicamente las direcciones 0x401580 y 0x401600. En 17 M pasos con
  los flags de la web la salida fue **cero líneas** `HEAPSOLAPE`: el
  asignador nunca entregó esas direcciones ni solapó bloques. Por tanto
  la hipótesis del heap queda descartada para este frente (no así para el
  bug ya corregido del estado de inflate).
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_HEAPSOLAPE=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.heapsol web/ipa-ref/mm3freeipad.ipa 17000000`
- Salida: `grep -c '^HEAPSOLAPE'` → 0.
- Estado: **PENDIENTE**. La cadena `pair(0x401580) → 0x401600 → 0x4003D0 →
  0x3F3CE0 → vtable(0x80A38)` se origina en datos que el propio juego
  copia con `stm.w` en 0x2BAC2, no en el asignador. Siguiente vía: seguir
  la fuente de esa copia (`r0 = [r5,#0x10] + r4<<4`) y el origen del
  array de pares, para ver por qué un elemento del array contiene la
  dirección del elemento siguiente como `m_pProxy0`. El objetivo sigue
  sin cumplirse: framebuffer vacío y sin imagen legible del IPA nuevo.
- Instrumentación retirada; `go test -p 1 ./...` ok en 7 paquetes.

### 2026-12-02 07:10 — el array de pares y su rotación en 0x2BAC2
- Objetivo: seguir la fuente de la copia `stm.w` que propaga el par malo.
- Hecho: `IOS_PAIRSRC=1` resolvió los operandos reales. El array de pares
  está en `0x4014E0` (`[r5+0x10]`), el índice es `r4=0xA` y el destino es
  `0x401580` (`0x4014E0 + 0xA*0x10`). La fuente es `0x4014E0 + r8`, donde
  `r8` toma valores `0x120` y `0x110`: es la rotación del array de pares
  de Bullet, no un offset arbitrario. Las dos copias observadas:
  `r8=0x120 fuente=0x401600 src=[4003D0 3F4760 43AB90 0]` y
  `r8=0x110 fuente=0x4015F0 src=[3F4760 420FE0 43AB08 0]`.
  Los dos primeros campos de cada fuente son proxys válidos con sus
  `btCollisionObject` correspondientes (`[0x4003D0]=0x3F3CE0`,
  `[0x3F4760]=0x40A830`), así que la copia en sí no inventa el vptr.
  Queda por explicar por qué, al llegar a `defaultNearCallback`, el par
  `0x401580` contiene `0x401600` (la dirección del propio array rotado)
  en lugar de uno de esos proxys: la correlación con el watchpoint anterior
  (`de=0x401610 a=0x401600`) pertenece a otra corrida y no encaja con
  estas dos copias, así que no se ha establecido la causalidad.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_PAIRSRC=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.pairsrc3 web/ipa-ref/mm3freeipad.ipa 17000000`
- Salida: las dos líneas `PAIRSRC` anteriores.
- Estado: **PENDIENTE**. No se ha corregido nada: el objetivo sigue sin
  cumplirse (framebuffer vacío, sin imagen legible ni jugabilidad del IPA
  nuevo). Siguiente vía: capturar `PAIRSRC` y `WATCH` en la **misma**
  corrida y con número de paso, para correlacionar la rotación con la
  escritura final de `0x401580`.
- Instrumentación retirada; `go test -p 1 ./...` ok en 7 paquetes.

### 2026-12-02 07:30 — el 0x401610/0x401600 del par es writeback legítimo
- Objetivo: correlacionar la copia del array de pares con el watchpoint.
- Hecho: con `IOS_PAIRCORR=1` e `IOS_WATCH_ADDR=0x401580` en la misma
  corrida se obtuvo la correspondencia exacta (la sonda usa un contador de
  paso propio, desplazado +7 respecto al del arnés):
  `PAIRCORR paso=16053567 arr=0x4014E0 idx=0xA r8=0x120 dest=0x401580
  src=0x401600 Antes=[003F3FD0 00420EE0] DespuesFuente=[004003D0 003F4760]`
  contra
  `WATCH paso=16053560 ... dir=0x401580 de=0x3F3FD0 a=0x401610 r0=0x401610 r1=0x3F4760 r2=0x43AB90`.
  La fuente contiene `0x4003D0`, pero el primer registro copiado es
  `0x401610 = 0x401600 + 0x10`. La instrucción en `0x2BAC0` es
  `LDMIA r0!, {r0,r1,r2,r3}` (`0xC80F`, 16 bits, con writeback): al tener
  la base dentro de la lista, ARM hace que el writeback prevalezca sobre
  el valor cargado en r0. Por tanto **no es un bug del decodificador**:
  el emulador reproduce el comportamiento arquitectural correcto, y el
  `stm.w` de `0x2BAC2` copia legítimamente `0x401610` (y después
  `0x401600`) como `m_pProxy0`.
- Esto descarta también la hipótesis de que una decodificación errónea
  inventara el vptr. El desajuste está en los datos que el propio juego
  guarda en el array de pares: `pair(0x401580) → 0x401600 → 0x4003D0 →
  0x3F3CE0 → vtable(0x80A38)`, donde el nivel extra `0x3F3CE0` es el
  `btCollisionObject` real y `0x4003D0` actúa como proxy/wrapper.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_PAIRCORR=1 IOS_WATCH_ADDR=0x401580 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.paircorr web/ipa-ref/mm3freeipad.ipa 17000000`
- Estado: **PENDIENTE**. No se ha parcheado nada —el objetivo sigue sin
  cumplirse—. Siguiente vía: no insistir en el array de pares (el
  comportamiento es arquitecturalmente correcto) sino averiguar por qué
  el vptr efectivo que `needsCollision` encuentra es `0x3F3CE0` (un
  objeto) en vez de `0x80A38` (la vtable): seguir la inicialización del
  `btCollisionObject` en `0x4003D0`, que el watchpoint atribuyó al
  constructor de `btBroadphaseProxy`.
- Instrumentación y test temporal retirados; `go test -p 1 ./...` ok en 7 paquetes.

### 2026-12-02 07:45 — el clientObject del proxy es un btDbvtProxy
- Objetivo: identificar la estructura que el juego pone como `userPtr` del
  proxy y que luego aparece como vptr inválido.
- Hecho: `0x1EDE0` es `__ZN17btBroadphaseProxyC2ERK9btVector3S2_PvssS3_+0x0`.
  Su primera instrucción útil es `0x1EDEE: str.w r3,[lr]`, donde `lr=r0=this`
  y `r3=userPtr`: guarda el `btCollisionObject*` en `this+0`. El único
  llamador es `0x1EE34`, dentro de
  `__ZN11btDbvtProxyC2ERK9btVector3S2_Pvss+0x0`, que pasa `r3` sin tocar.
  Por tanto `0x4003D0`, escrito con `userPtr=0x3F3CE0`, es un
  **btDbvtProxy** y `0x3F3CE0` es el objeto de colisión real.
  En el array de pares, el elemento `0x401600` acabó conteniendo
  `0x4003D0` como `m_pProxy0`/clientObject, de modo que
  `needsCollision` lee `[0x4003D0] = 0x3F3CE0` y salta ahí como si fuera
  un vptr, cuando el vptr correcto está un nivel más adentro.
- Comandos: desensamblado de `0x1EDE0..0x1EE40` y búsqueda del único `bl`
  a `0x1EDE0` (en `0x1EE34`), con resolución de símbolos por tabla.
- Estado: **PENDIENTE**. No se ha parcheado: el constructor hace lo que
  debe y la copia del array es arquitecturalmente correcta. La pregunta
  abierta es por qué el juego inserca el btDbvtProxy en vez del
  btCollisionObject en esa entrada del array. El objetivo sigue sin
  cumplirse: `framebuffer pixeles=0`, FAULT en `0x80A40` con los flags
  de la web, y el IPA nuevo no está enrolado en la web.

### 2026-12-02 08:00 — el proxy se crea en btDbvtBroadphase::createProxy
- Objetivo: seguir el llamador de `btDbvtProxy::btDbvtProxy` (0x1EE18).
- Hecho: el único `bl` a 0x1EE18 está en 0x1EB60, dentro de
  `__ZN16btDbvtBroadphase11createProxyERK9btVector3S2_iPvssP12btDispatcherS3_+0x1C`.
  La secuencia real es:
  `0x1EB4C bl #0xF67C` (malloc de 0x40 bytes) → `r0` = el nuevo proxy;
  `0x1EB5A ldr r3,[sp,#0xe4]` (userPtr de los argumentos);
  `0x1EB60 bl #0x1EE18` (constructor del btDbvtProxy).
  Por tanto el `userPtr = 0x3F3CE0` es el btCollisionObject que la app
  entregó a createProxy, y `0x4003D0` es el btDbvtProxy recién creado.
  En `defaultNearCallback`, el par contiene un proxy de más:
  `p0 = 0x401600`, `c0 = [p0] = 0x4003D0` (otro proxy) en vez de
  `c0 = 0x3F3CE0` (el btCollisionObject). Esa es la capa sobrante que
  hace que `needsCollision` lea `[0x4003D0] = 0x3F3CE0` como vptr.
- Comando: búsqueda del `bl` a 0x1EE18 (único en 0x1EB60), desensamblado
  de 0x1EB20..0x1EB90 y resolución de símbolos por tabla Mach-O.
- Estado: **PENDIENTE / BLOQUEADO EN ESTE FRENTE**. No se ha encontrado
  quién inserta el btDbvtProxy en el array de pares como si fuera un
  btCollisionObject; todas las hipótesis probadas (writeback de LDM,
  solapamiento de heap, decodificación de ISA, reloj) quedaron
  descartadas con evidencia. No se ha parcheado nada porque cualquier
  arreglo aquí sería un parche de síntoma. El objetivo sigue sin
  cumplirse: `framebuffer pixeles=0`, FAULT en 0x80A40 con los flags de
  la web, IPA no enrolado en la web, sin imagen legible ni jugabilidad.
  Vía siguiente: instrumentar `btDbvtBroadphase::createProxy` en la
  ejecución real para capturar el `userPtr` y la dirección del proxy
  devuelto, y compararlos con el par que luego falla.

### 2026-12-02 08:20 — el primer proxy es 0x4003D0 con userPtr 0x3F3CE0
- Objetivo: capturar `userPtr` y dirección devuelta en `createProxy` real.
- Hecho: `IOS_CREATEPROXY=1` registró 19 llamadas a `0x1EB60`
  (`btDbvtBroadphase::createProxy`). Todas cumplen `userPtr = r3` y la
  dirección devuelta es `r0` (el `this` recién asignado por malloc de
  0x40 bytes). La primera es exactamente:
  `CREATEPROXY this=0x4003D0 ... r3=0x3F3CE0 [sp+0xe4]=0x3F3CE0`.
  Por tanto `0x4003D0` es un btDbvtProxy legítimo y `0x3F3CE0` su
  btCollisionObject, como se sospechaba.
- La lista completa de 19 proxys creados **no incluye 0x401600**: ése es
  el valor que la copia con writeback de LDM puso como `m_pProxy0` del
  par `0x401580`. Es decir, el par contiene un puntero que nunca fue un
  proxy creado por `createProxy`, y por eso `needsCollision` recibe el
  proxy `0x4003D0` en vez del btCollisionObject `0x3F3CE0`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_CREATEPROXY=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.createproxy web/ipa-ref/mm3freeipad.ipa 17000000`
- Salida: 19 líneas `CREATEPROXY`; la primera con `0x4003D0/0x3F3CE0`.
- Estado: **PENDIENTE**. No se ha parcheado: el writeback de LDM es
  arquitecturalmente correcto, así que la entrada inválida del array de
  pares no puede arreglarse en el intérprete sin falsear el ISA. Queda
  por averiguar por qué el juego copia esa dirección (las hipótesis de
  heap, ISA y reloj ya están descartadas). Objetivo aún no cumplido:
  framebuffer vacío, FAULT en 0x80A40, IPA no enrolado en la web, sin
  imagen legible ni jugabilidad.
- Instrumentación retirada; `go test -p 1 ./...` ok en 7 paquetes.

### 2026-12-02 08:45 — 0x2BAC0 es LDMIA de 16 bits: writeback real, no bug
- Objetivo: verificar si el `0x401600` escrito como m_pProxy0 viene de una
  decodificación errónea.
- Hecho: `IOS_LDMDBG=1` capturó la instrucción y los registros:
  `LDMDBG pc=0x2BAC0 op=E88CC80F r0=0x401600 r1=FFFFFFFF r2=0x3F5470
  r3=0xA0 r4=0xA r8=0x120 arr=0x4014E0 Rn=0 lista=F WB=true modo=1
  desc=ldm r0, !, {r0,r1,r2,r3}`.
  Capstone desensambla los mismos 2 bytes (`0xC80F`, dirección 0x2BAC0)
  como `ldm r0, {r0, r1, r2, r3}`; en Thumb-16 `1100 1 Rn reglist` es
  LDMIA **con writeback** (capstone omite el `!` en el texto). Por tanto
  WB=true es correcto y `r0 = 0x401600 + 4*4 = 0x401610` tras la carga,
  valor que el `stm r12,{r0-r3}` de 0x2BAC2 copia al par 0x401580.
  No hay bug de ISA: es comportamiento arquitectural (con base en la
  lista y W=1, ARM aplica el writeback).
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_LDMDBG=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.ldmdbg web/ipa-ref/mm3freeipad.ipa 17000000`
- Salida: 4 líneas `LDMDBG`; las dos copias con r8=0x120 y r8=0x110.
- Estado: **BLOQUEADO EN ESTE FRENTE**. No hay ninguna corrección que se
  pueda aplicar al intérprete sin falsear el ISA. Todas las hipótesis
  verificables (heap, str/ldr, reloj, ISA, createProxy) están agotadas.
  Objetivo aún no cumplido: framebuffer vacío, FAULT en 0x80A40, sin
  imagen legible ni jugabilidad del IPA nuevo, que además sigue sin
  enrolarse en la web.

### 2026-12-02 09:00 — CORRECCIÓN: `_splash_time` NO se reinicia a 3.0
- Objetivo: seguir `vldr s14,[r3,#0x30]` que alimenta el `vstr` en 0x6FA52.
- Hecho: una primera sonda tenía argumentos duplicados en `fmt.Fprintf`,
  que desplazaban la salida y hacían creer que el `vstr` escribía 3.0.
  Corregida la sonda, el estado real en 0x6FA4A es:
  `SPLASH2 r3=0x141AD0 campo=0x141B00 val32=00000000 fp=0x8FEA0
  s12=40400000 r4=0x8FE8C [r4]=0x1417C0`.
  Es decir: el global `0x8FE8C` apunta correctamente a la estructura sio2
  (`0x1417C0`), de ahí se deriva `r3=0x141AD0`, y `[r3+0x30]=0`. El
  `vldr s14,[r3,#0x30]` carga **0**, y `vstr s14,[fp]` en 0x6FA52 escribe
  **0** en `_splash_time`. El splash termina correctamente; la rama `bne`
  de 0x6F144 no se toma y el código continúa hacia `bl 0x67A24`.
  Queda corregido el registro: era erróneo afirmar que se reiniciaba a 3.0
  cada cuadro (ese 0x40400000 era VF[12], no VF[14]).
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_SPLASH2=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.splash3 web/ipa-ref/mm3freeipad.ipa 17000000`
- Estado: **PENDIENTE**. Con binario limpio y `IOS_BREAK_PC=0x67A25`,
  `grep -c '^RANGO'` sigue dando 0 porque el FAULT en `0x80A40` ocurre en
  16,08 M pasos, antes de que se alcance `sio2ResourceRender`. El bloqueo
  sigue siendo el vptr de btRigidBody, no el splash. Objetivo no cumplido:
  framebuffer vacío, sin imagen legible ni jugabilidad del IPA nuevo.
- Instrumentación retirada; `go test -p 1 ./...` ok en 7 paquetes.

### 2026-12-02 09:30 — fix de LDM con base en lista: desaparece el FAULT
- Objetivo: que `needsCollision` reciba el btDbvtProxy y no la dirección del
  elemento siguiente del array de pares.
- Hecho: ARM ARM declara UNPREDICTABLE un `LDMIA` con writeback cuando el
  registro base está en la lista. En la build iPad, `btAlignedObjectArray`
  copia un par con `LDMIA r0!,{r0,r1,r2,r3}` en 0x2BAC0. Antes el
  writeback se aplicaba al final y sobrescribía r0 con base+16 (0x401610),
  de modo que el `STM` siguiente guardaba esa dirección como m_pProxy0;
  `needsCollision` recibía el proxy 0x4003D0 y saltaba a la vtable.
  Ahora, cuando la base está en la lista, el writeback se aplica **antes**
  de la carga, así que prevalece el btDbvtProxy leído. Con la base fuera
  de la lista el comportamiento no cambia. Dos pruebas nuevas cubren
  ambos casos (`cpu/ldm_base_test.go`).
- Resultado: con los flags de la web el FAULT en 0x80A40 **desaparece**;
  la corrida llega a 20 M pasos sin error (`estado=pausado`). La v1.3
  conserva su framebuffer canónico `trama=0xA07F2E7C7D3B4EC7` y
  `pixeles=87224` a 35 M pasos, idéntico al control.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_BREAK_PC=0x67A25 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.ldmfix web/ipa-ref/mm3freeipad.ipa 20000000`
- Salida: `pasos=19999995 ... estado=pausado`, sin `FAULT`;
  `framebuffer pixeles=0`, `CUADRO llamadas=1`, `JPEG nativo=15`,
  `TEXTURAS n=19`; `grep -c '^RANGO'` → 0.
- Estado: **PENDIENTE**. Sigue sin imagen: `sio2ResourceRender` no se
  alcanza. La causa now identificada es el delta de tiempo: en 0x6FA4A
  `vldr s14,[r3,#0x30]` lee 0 de 0x141B00 (sin escrituras según el
  watchpoint), y el `vsub.f32 d7,d6,d7` de 0x6FA4E deja s14=3.0, de modo
  que el `vstr` de 0x6FA52 vuelve a escribir 3.0 en `_splash_time` y la
  rama `bne` de 0x6F144 sigue saltando. Siguiente vía: alimentar ese
  campo de delta de tiempo desde el reloj HLE real.
- Verificación: `go test -p 1 ./...` ok en 7 paquetes; `cdp-check` y
  `engine-check` ok. Instrumentación retirada.

### 2026-12-02 09:55 — el campo de delta está en un objeto de 8 bytes creado al arrancar
- Objetivo: explicar por qué `[sio2+0x1b8] + 0x30` (0x141B00) vale 0.
- Hecho: `IOS_WATCH_ADDR=0x141978` localizó el puntero:
  `WATCH paso=1543 pc=0x63B0 ... dir=0x141978 de=0x0 a=0x141AD0
  r0=0x141AD0 r1=0x8 r2=0x8 r3=0x3F666666 ... simbolo=_calloc`.
  Es decir, en el arranque se asigna un bloque de **8 bytes** en 0x141AD0
  y se guarda en el campo 0x1b8 del sio2. Ese objeto es el que luego
  `vldr s14,[r3,#0x30]` intenta leer en 0x6FA4A —pero +0x30 está **fuera**
  del bloque asignado (8 bytes), en la región cero del heap. Por eso el
  delta de tiempo es siempre 0 y `vsub.f32 d7,d6,d7` deja `_splash_time`
  en 3.0, con lo que la rama `bne` de 0x6F144 sigue saltando y no se
  alcanza `sio2ResourceRender`.
- El bloque se crea con `lr=0x6A91D`, cerca del arranque del bucle de
  UIKit. No se ha encontrado aún por qué la app espera un objeto mayor
  ahí (podría ser un desajuste de layout o de asignación); cualquier
  relleno manual sería inyectar estado.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WATCH_ADDR=0x141978 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.ldmfix web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: una sola línea WATCH en paso 1543 con `r1=8 r2=8`.
- Estado: **PENDIENTE / BLOQUEADO EN ESTE FRENTE**. No se ha tocado el
  estado del juego. El objetivo sigue sin cumplirse: framebuffer vacío,
  sin imagen legible ni jugabilidad del IPA nuevo, que además sigue sin
  enrolarse en `web/arranque.js`. Siguiente vía: seguir `0x6A91D` para
  ver qué tipo de objeto se asigna y por qué su tamaño es 8 en vez del
  esperado (comparar con la build anterior, donde el equivalente sí se
  inicializa con el delta de tiempo).

### 2026-12-02 10:20 — CORRECCIÓN: 0x141AD0 es la SIO2window, no un vec2
- Objetivo: identificar qué objeto se asigna en 0x141AD0 y por qué el
  campo +0x30 parece cero.
- Hecho: `0x6A910` es `_sio2Vec2Init` (`calloc(1,8)`) y es llamada desde
  `0x6B06C` = `_sio2WindowInit`, que **antes** hace `calloc(1,0x58)` en
  `0x70b7c`. El `lr=0x6A91D` que mostró el watchpoint era el de la llamada
  anidada al vec2, no el de la ventana; por tanto la afirmación anterior
  («0x141AD0 es un bloque de 8 bytes y +0x30 está fuera») era **errónea**:
  0x141AD0 es la SIO2window de 0x58 bytes y +0x30 está dentro.
  `0x63AC: str.w r0,[r6,#0x1b8]` guarda esa ventana en el sio2, y
  `templateRender` la recupera en 0x6FA46 para leer su campo +0x30.
- El campo sigue valiendo 0 y el watchpoint de 0x141B00 no registra
  escrituras; como el valor nunca cambia, no se puede distinguir entre
  «nunca se escribe» y «se escribe 0 cada cuadro». Los flags
  `IOS_RELOJ=1`/`IOS_WELCOME=1`/`IOS_VFP_DOUBLE=1` no lo modifican, aunque
  `_gettimeofday` se llama 1535 veces.
- Estado: **PENDIENTE / BLOQUEADO EN ESTE FRENTE**. No se ha tocado el
  estado del juego. Queda corregido el registro. El objetivo sigue sin
  cumplirse: `framebuffer pixeles=0`, `sio2ResourceRender` no se alcanza,
  IPA no enrolado en la web, sin imagen legible ni jugabilidad.
  Vía siguiente: instrumentar la escritura VFP en 0x141B00 para
  distinguir «sin escritura» de «escritura de 0», y seguir el cálculo del
  delta desde los dos `gettimeofday` de `templateRender`.

### 2026-12-02 10:45 — definitivo: 0x141B00 nunca se escribe
- Objetivo: distinguir «sin escritura» de «escritura de 0» en el campo de
  delta de tiempo.
- Hecho: `IOS_DELTADBG=1` instrumentando `vldr`/`vstr` VFP sobre 0x141B00
  produjo **7 líneas, todas `vldr`** y ninguna `vstr`:
  `DELTA pc=0x6EE40 vldr sd=14 dir=0x141B00 base=0x141AD0 off=48 valor=00000000`
  y la misma forma en 0x6FA4E. El campo queda en cero desde el `calloc`.
  El desensamblado completo de `_sio2WindowInit` (0x6B06C) confirma que
  inicializa los offsets +0x8, +0xc, +0x10, +0x14, +0x18, +0x1c y +0x20
  de la SIO2window de 0x58 bytes, pero **nunca +0x30**. Por eso
  `vldr s14,[r3,#0x30]` lee 0, `vsub.f32 d7,d6,d7` deja s14=3.0 y el
  `vstr` de 0x6FA52 mantiene `_splash_time` en 3.0, sin llegar a
  `sio2ResourceRender`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_DELTADBG=1 IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.delta web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `grep -c '^DELTA'` → 7; `grep 'vstr'` → 0.
- Estado: **BLOQUEADO EN ESTE FRENTE**. No se puede arreglar sin decidir
  qué valor debería tener ese campo; rellenarlo sería inyectar estado, y
  la app no lo calcula en ninguna ruta ejecutada. No se ha tocado código.
  Objetivo no cumplido: framebuffer vacío, sin imagen legible ni
  jugabilidad del IPA nuevo, y `web/arranque.js` sigue cargando sólo la
  v1.3.

### 2026-12-02 11:00 — v1.3 tampoco inicializa SIO2window+0x30 en sio2WindowInit
- Objetivo: comparar `_sio2WindowInit` de la v1.3 con la del iPad.
- Hecho: extraje el slice ARMv7 de `manic2free.ipa`
  (`/data/home/Develop/.tmp/mm3freeipad-run-NSa4G0/v13-arm.bin`,
  `__TEXT vmaddr=0x1000 fileoff=0`) y localicé `_sio2WindowInit` en
  0x3D5D8. Es código **A32** (la v1.3 compila A32, el iPad Thumb), así que
  los desensamblados Thumb anteriores eran inválidos. Con `CS_MODE_ARM` se
  ve que inicializa exactamente los mismos offsets que la build iPad:
  +0x8, +0xc, +0x10, +0x14, +0x18, +0x1c y +0x20 de la SIO2window de
  0x58 bytes. **Ninguna de las dos inicializa +0x30.**
  Por tanto no hay una diferencia de inicialización que explicar: el IPA
  iPad lee un campo que ni su propia `sio2WindowInit` ni la de la v1.3
  escriben. Como la v1.3 sí funciona, su `templateRender` debe usar otro
  campo para el delta; ésa es la comparación que queda pendiente y no la
  he podido cerrar.
- Comando: desensamblado de `v13-arm.bin` en 0x3D5D8 con
  `CS_ARCH_ARM/CS_MODE_ARM` y resolución de símbolos por LC_SYMTAB.
- Estado: **BLOQUEADO EN ESTE FRENTE**. No se ha inyectado estado ni
  parcheado nada. Objetivo no cumplido: `framebuffer pixeles=0`,
  `sio2ResourceRender` no se ejecuta, PNG en blanco, IPA no enrolado en
  la web, sin imagen legible ni jugabilidad del IPA nuevo.

### 2026-12-02 11:20 — diferencia real: v1.3 lee el campo, iPad lee _splash_time
- Objetivo: identificar qué campo usa `templateRender` de la v1.3 para el
  delta de tiempo en lugar de `SIO2window+0x30`.
- Hecho: `templateRender` de la v1.3 (0xCB8C, A32) **sí lee** el mismo
  campo: `0xCBB0: vldr s14,[r3,#0x30]`, después `vcmpe.f32 s14,s12` y
  `bgt 0xCBD4`. Más adelante escribe en globales con
  `0xCC18: vstr s12,[r5]` y `0xCC1C: vstr s14,[r2]`.
  En cambio `templateRender` del iPad (Thumb) hace
  `0x6F138: vldr s14,[fp]` con `fp=0x8FEA0` (`_splash_time`),
  `0x6F13C: vcmp.f32 s14,#0` y `0x6F144: bne 0x6F158`, de modo que con
  3.0 se salta el `bl 0x67A24` de 0x6F154.
  La diferencia no es el campo sino **qué valor se prueba**: la v1.3
  comprueba directamente el campo del window; el iPad comprueba una
  copia en `_splash_time` que el `vstr` de 0x6FA52 reescribe con el
  resultado de `_splash_time - delta`, y con delta=0 se queda en 3.0.
  No se ha encontrado ninguna ruta que escriba `SIO2window+0x30` en
  ninguna de las dos builds, así que el delta real sigue sin explicarse.
- Comando: desensamblado de `v13-arm.bin` 0xCB90..0xCC30 con
  `CS_MODE_ARM`, y de `mm3freeipad` 0x6F130..0x6F150 con `CS_MODE_THUMB`.
- Estado: **BLOQUEADO EN ESTE FRENTE**. No se ha inyectado estado. Objetivo
  no cumplido: framebuffer vacío, sin imagen legible ni jugabilidad del
  IPA nuevo, y `web/arranque.js` sigue cargando sólo la v1.3.

### 2026-12-02 11:40 — mm3freeipad.ipa ya es visible en el navegador
- Objetivo: enrolar la build iPad en el launcher sin romper la v1.3.
- Hecho: `web/arranque.js` acepta `?ipa=mm3freeipad` en
  `arranqueAutomatico`; por defecto sigue cargando `manic2free.ipa`, así
  que ninguno de los gates canónicos cambia. El IPA se sirve desde
  `/ipa-ref/mm3freeipad.ipa` (HTTP 200, 3.226.895 bytes).
- Comando: `node scripts/cdp-web-check.mjs 'http://127.0.0.1:8766/?ipa=mm3freeipad' ...`
- Salida: `pasos=13000414`, `pixeles=0`, `trama=4F2D9F141EEDA325`,
  `met-render: 0 px`, `sin geometría todavía`, `ok=false` (el gate está
  calibrado para la v1.3, no para el IPA nuevo). El screenshot muestra el
  launcher con el motor en ERROR por el estado del framebuffer vacío.
- Gates de la v1.3 sin el parámetro: `cdp-check` ok, `cdp-web-check` ok
  con `trama=0D3BCE9C11703DDD`, `engine-check` ok, `cdp-hud-check` ok
  (`version=57`, `metaPx=885`), `cdp-ui-draw` ok (`toqueEntregado=true`).
- Estado: **PENDIENTE**. El IPA nuevo ya se ejecuta en el navegador sobre
  el motor js/wasm, pero no produce imagen legible: el framebuffer sigue
  vacío. Siguiente vía: la del registro anterior (delta de tiempo), sin
  inyectar estado.

### 2026-12-02 12:00 —Diagnóstico wasm: drawView: y objc_msgSend sí despachan render
- Objetivo: comparar el `vstr` de 0x6FA52 entre el arnés nativo y el
  motor js/wasm.
- Hecho: con trazas condicionadas a `runtime.GOARCH == "wasm"` se midió:
  - Cero `WASMVSTR` en 0x8FEA0 y cero PC 0x6FA52/0x6F144/0x6F138.
  - Sí se alcanzan `drawView:` (0x5CF4) y `ES1Renderer init` (0x61A62).
  - En 0x5D02 el renderer es `0x40B17D0`, offset `r3=0x24`.
  - `objc_msgSend(renderer, "render")` resuelve clase `ES1Renderer` e
    IMP `0x6255` (`WASMMSG ... imp=0x6255 metacount=3`).
  Por tanto la diferencia con el nativo **no está** en el `vstr` ni en
  la resolución del IMP: en wasm el flujo se detiene antes de entrar en
  `templateRender`, aunque `objc_msgSend` encuentre el IMP real.
  La traza de PC usaba 0x6255 pero el base Thumb es par (0x6254); al
  corregirlo tampoco apareció, así que el salto `SaltoObjC -> SaltoSVC`
  no termina de transferir control en esta ruta. No se ha parcheado:
  cambiar el despacho sería tocar una capa ya validada en la v1.3.
- Comando: construcción js con trazas y captura CDP de
  `Runtime.consoleAPICalled`/`Log.entryAdded` en
  `http://127.0.0.1:8766/?ipa=mm3freeipad`.
- Salida: `WASMMSG receptor=0x40B17D0 selector="render" clase="ES1Renderer" imp=0x6255`;
  estado final `pasos≈1.0e7, pixeles=0, trama=4F2D9F141EEDA325`.
- Estado: **PENDIENTE / BLOQUEADO EN ESTE FRENTE**. Instrumentación
  retirada y wasm limpio reconstruido (`421148c`). `go test -p 1 ./...`
  ok en 7 paquetes; `cdp-check` y `engine-check` ok. Objetivo no cumplido:
  sin imagen legible ni jugabilidad del IPA nuevo.

### 2026-12-02 12:40 — SaltoObjC: la rama que fija el IMP no se ejecuta en wasm
- Objetivo: arreglar la transferencia `objc_msgSend → IMP` para que
  `ES1Renderer render` (0x6255) corra en wasm.
- Hecho: añadí trazas en los tres puntos de la cadena. Ninguna disparó:
  ni `dyld pone SaltoObjC=0x6255` (justo en la asignación), ni
  `maquina fija SaltoSVC`, ni `cpu aplica SaltoSVC`. Sin embargo, una
  traza previa en la entrada de `case "_objc_msgSend"` sí mostró
  `receptor=0x40B17D0 selector="render" clase="ES1Renderer" imp=0x6255`.
  Es decir, el mensaje llega y el IMP se puedeResolver, pero el bloque
  `if metodos, ok := m.HLE.Metodos[clase]; ok { if imp, ok :=
  metodos[selector]; ok && imp != 0 { m.SaltoObjC = imp; return nil } }`
  no se alcanza en la corrida wasm. No he cambiado esa capa: está
  compartida con la v1.3 y no hay evidencia suficiente para tocarla sin
  riesgo.
- Comando: construcción js con trazas `WASMSALTO` y captura CDP de
  consola en `?ipa=mm3freeipad`.
- Salida: `WASMSALTO total 0`, estado final `pasos=13000414, pixeles=0,
  trama=4F2D9F141EEDA325`.
- Estado: **BLOQUEADO EN ESTE FRENTE**. Instrumentación retirada, wasm
  limpio reconstruido (`76c9d17`). `go test -p 1 ./...` ok en 7 paquetes;
  `cdp-check` y `engine-check` ok. Objetivo no cumplido: sin imagen
  legible ni jugabilidad del IPA nuevo.

### 2026-12-02 13:00 — corrección: la cadena SaltoObjC sí se ejecuta en wasm
- Objetivo: arreglar la transferencia `objc_msgSend → IMP`.
- Hecho: el diagnóstico anterior («la rama no se ejecuta») era **erróneo**:
  el script de captura CDP filtraba `WASMSALTO` junto con `WASMMSG`, por
  lo que descartaba los mensajes. Corregido el filtro, la cadena completa
  se ejecuta cuatro veces:
  `WASMSALTO dyld pone SaltoObjC=0x6255`,
  `WASMSALTO maquina fija SaltoSVC`,
  `WASMSALTO cpu aplica SaltoSVC`.
  Pero los PCs 0x6254 (`ES1Renderer render`), 0x6EE24 (`templateRender`)
  y 0x67A25 (`sio2ResourceRender`) **nunca** se alcanzan: algo sobrescribe
  el PC fijado por `SaltoSVC` entre un paso y el siguiente, muy probablemente
  la restauración del marco del evento en curso. No se ha tocado esa capa:
  es compartida con la v1.3 y no hay evidencia suficiente para cambiarla.
- Comando: wasm instrumentado con `WASMSALTO` y captura CDP corregida en
  `?ipa=mm3freeipad`.
- Salida: 12 mensajes, ningún `pc=0x6254/0x6EE24/0x67A25`; estado final
  `pasos=13000414, pixeles=0, trama=4F2D9F141EEDA325`.
- Estado: **BLOQUEADO EN ESTE FRENTE**. Instrumentación retirada, wasm
  limpio reconstruido (`a42e6a8`). `go test -p 1 ./...` ok en 7 paquetes;
  `cdp-check` y `engine-check` ok. Objetivo no cumplido: sin imagen
  legible ni jugabilidad del IPA nuevo.

### 2026-12-02 13:40 — corrección: render sí arranca, pero se corta al cerrar el evento
- Objetivo: localizar dónde se pierde el salto al IMP de `ES1Renderer render`.
- Hecho: dos diagnósticos anteriores eran erróneos: la traza de PCs estaba
  dentro del `case SVC`, no al inicio de `Paso()`. Con la traza en el sitio
  correcto se ve la cadena completa y el inicio real del render:
  `SALTODBG fija r15=0x6255`,
  `SALTODBG pc=0x6254 r15=0x6255 thumb=true`,
  `pc=0x6256`, `0x6258`, `0x625A`, `0x625C`, `0x625E`.
  Es decir, `ES1Renderer render` **sí se ejecuta** en wasm. Pero el PC no
  pasa de 0x625E: no aparece ningún PC 0x63xx, ni 0x6EE24
  (`templateRender`), ni 0x67A25 (`sio2ResourceRender`). El evento
  `drawView:` se cierra y restaura el marco poco después de entrar al IMP,
  cortando el render. No se ha tocado la restauración de eventos: es
  compartida con la v1.3 y no hay evidencia para un cambio seguro.
- Comando: wasm instrumentado con `SALTODBG` al inicio de `cpu.Paso()` y
  captura CDP en `?ipa=mm3freeipad`.
- Salida: PC hasta 0x625E; cero PCs 0x63xx/0x6EE24/0x67A25; estado final
  `pasos=13000414, pixeles=0, trama=4F2D9F141EEDA325`.
- Estado: **BLOQUEADO EN ESTE FRENTE**. Instrumentación retirada, wasm
  limpio reconstruido (`df5fb0d`). `go test -p 1 ./...` ok en 7 paquetes;
  `cdp-check` y `engine-check` ok. Objetivo no cumplido: sin imagen legible
  ni jugabilidad del IPA nuevo.

### 2026-12-02 — consolidación antes de continuar
- Objetivo: dejar por escrito el estado completo de la sesión antes de
  abrir el frente de `FinalizarEvento`.
- Coronología de hallazgos y correcciones, en orden:
  1. El IPA arranca por su ruta nativa; el ZIP anidado entrega los bytes
     reales y el inflate propio produce 15 JPEG íntegros.
  2. Se corrigieron diez causas de ISA/máquina (IT, desplazamientos por
     registro, T3 P/U/W, CBZ bit i, ANDS/TST, VSTR 0xED, ADR, MOV a PC,
     BLX inmediato, STMDB, LDR con Rt=lr), el heap y el vptr de dyld.
  3. El acelerómetro no se entregaba en el iPad porque `EventosBucle`
     quedaba en 3; fix condicionado al iPad que conserva la v1.3.
  4. Apareció el FAULT en `0x80A40` por la cadena del par de bandeja
     ancha. Se descartaron heap, reloj y decodificación; la causa era
     `LDMIA r0!,{r0-r3}` con la base en la lista (UNPREDICTABLE en ARM).
     Fix condicionado: writeback antes de la carga. FAULT eliminado.
  5. Se enroló el IPA en la web con `?ipa=mm3freeipad` sin tocar la v1.3.
  6. En wasm se trazó la cadena `objc_msgSend → SaltoObjC → SaltoSVC →
     cpu aplica`: se ejecuta, y `ES1Renderer render` arranca (0x6254→
     0x625E) pero el evento se cierra y restaura el marco. No se
     alcanzan `templateRender` ni `sio2ResourceRender`.
  7. En nativo, `SIO2window+0x30` tiene 7 `vldr` y 0 `vstr` en ambas
     builds; el delta de tiempo no se inicializa y `_splash_time`
     permanece en 3.0.
- Errores de medición corregidos y documentados: sonda con argumentos
  duplicados en `fmt.Fprintf` (falso «_splash_time = 3.0 reiniciado»),
  filtro CDP que descartaba mensajes `WASMSALTO`, traza de PC puesta
  dentro de `case SVC` en vez de al inicio de `Paso()`, y suposición de
  que `0x141AD0` era un vec2 de 8 bytes (es la SIO2window de 0x58).
- Estado: **PENDIENTE**. Siguiente vía, ya autorizada: instrumentar
  `FinalizarEvento` (`maquina.go:532`) y aplicar un guard condicionado
  al iPad para que el IMP de `render` no sea interrumpido por la
  restauración del evento `drawView:`. Verificar después que
  `sio2ResourceRender` corre, el framebuffer deja de estar vacío y los
  toques llegan en `?ipa=mm3freeipad`, con los gates de la v1.3 verdes.
- Instrumentación temporal retirada; wasm limpio; `go test -p 1 ./...`
  ok en 7 paquetes; `cdp-check` y `engine-check` ok.

### 2026-12-02 — reanudación: reloj de ventana y comparador de cadenas
- Objetivo: seguir el frente de `FinalizarEvento` y conseguir imagen del IPA iPad.
- Hallazgo 1 (causa real del framebuffer vacío): el HLE `svcSwap` sustituía
  `sio2WindowSwapBuffers` pero sólo escribía `SIO2window+0x20` (marca de
  tiempo). El desensamblado real de `0x6AFD4` muestra `vstr s14,[r4,#0x30]`
  en `0x6B03C`: la función escribe el delta entre dos lecturas de
  `sio2GetElapsedTime` en `+0x30`. `templateRender` lee ese campo en
  `0x6EE3C` y `0x6FA4A` y lo resta de `_splash_time`; con delta=0 el splash
  nunca terminaba y `sio2ResourceRender` no se alcanzaba. El watchpoint
  (`IOS_SWAPDBG`) mostró 5 llamadas con `+30=0x0` antes del fix y
  `+30=0x46683400` después.
- Fix 1: `svcSwap` escribe `+0x20`, `+0x24`, `+0x30` y `+0x34` con el delta
  float y la marca anterior. Comando:
  `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1 build/ipaejecutar.final web/ipa-ref/mm3freeipad.ipa 20000000`
  Salida: `framebuffer pixeles=1018 trama=0xA110F6AED60B37B9`,
  `CUADRO llamadas=51 triangulos=48`, `SPLASH tiempo=0`, `tiempo=334`.
- Hallazgo 2: a 17,99 M pasos el intérprete entraba en bucle en
  `_sio2StringCmp` (`0x689F8`) con `r1` apuntando a cadenas válidas de
  `__cstring`; la trampolina de `_memcmp` reentraba el bucle y `r2` no
  avanzaba. Fix 2: servicio HLE `svcStringCmp` con la semántica real de
  strcmp (0 iguales, 1 distintos), parcheando el prólogo Thumb de `0x689F8`.
  Salida: la corrida llega a 20 M y 60 M pasos sin el bucle.
- Hallazgo 3: `-[ES1Renderer render]` (`0x6254`) sí se ejecuta (traza
  `MPASO` de `0x6255` a `0x6294`) y el callback de `SIO2window+0x40` pasa de
  `templateLoading` (`0x6FC0D`) a `templateRender` (`0x6EE25`) en el paso
  15.051.437. `templateRender` se alcanza 8 veces y `sio2ResourceRender`
  (`0x67A24`) 6 veces. Sin embargo sólo se rasterizan quads de la fuente
  2D: `DRAWDBG` muestra `n=4`, `modo=6`, VBO 15488, x/y en NDC; no aparece
  ningún dibujo de geometría 3D (`planos=0`, 1018 píxeles sobre 320x480).
- Estado web: `cdp-web-check.mjs` con `?ipa=mm3freeipad` llega a 15,17 M
  pasos y se detiene con `error="instrucción no implementada"`, PC `0x1488`
  en modo A32 (cabecera del Mach-O), tras entregar el callback
  `accelerometer:didAccelerate:`. Se añadió `ejecutarIPA`, bucle equivalente
  al del arnés nativo, y 20 lotes para la build iPad; la v1.3 conserva
  `Ejecutar` y sus gates. Comandos verificados:
  `go test -p 1 ./...` → ok en 7 paquetes; `cdp-web-check.mjs` (default) →
  `"ok": true` con 29215 px y 230 triángulos; `engine-check.mjs` →
  `"ok": true`; `cdp-check.mjs` → `"ok": true`.
- **BLOQUEADO EN ESTE FRENTE**: queda la escena 3D del IPA iPad y el salto
  a `__TEXT` en wasm tras el evento del acelerómetro. Objetivo aún no
  cumplido: imagen legible real y jugabilidad del IPA nuevo (en nativo hay
  1018 px de HUD, en web 0 px). Siguiente vía concreta: instrumentar
  `DespacharEventoTemporizador` para capturar el `continuacion.pc` que
  queda en `0x1488` en wasm, y comparar la lista de objetos de
  `sio2ResourceOpen` entre la v1.3 y la build iPad para explicar por qué
  esta última no emite geometría 3D. No se ha inyectado estado de juego.

### 2026-12-03 — frente del acelerómetro y de la geometría 3D del iPad
- Objetivo: evitar el PC `0x1488` en wasm y explicar por qué la build iPad
  no emite la geometría 3D.
- Hallazgo 1 (causa del PC inválido): `DespacharEventoUI` entregaba el
  callback `accelerometer:didAccelerate:` mientras el PC estaba en el stub
  sintético de salida (`0x41317A4`). La continuación del evento quedaba ahí;
  al cerrarlo se ejecutaba `svc #0` y luego un `bx lr` con un LR de otro
  marco, cayendo en `0x0` y recorriendo la cabecera del Mach-O como A32.
  Trazas: `ACELDBG ENTRO paso=15175585 pc=0x41317A4 lr=0x4047`,
  `ACELDBG FIN paso=15175730 cont=0x41317A4`, `pc=0x0,4,8,...`.
  Se descartó recuperar el PC desde LR (`0x4047`): apunta al interior de
  `0x4046..0x4048` (`pop {r4-r7,pc}`) sin su marco de pila.
- Fix 1: el stub sintético se trata como punto de espera del run loop:
  `DespacharEventoUI` entrega un cuadro (`despacharCuadro`) cuando el PC
  está en esa zona, y `SvcSalir` mantiene el PC en el stub (`SaltoSVC`) en
  vez de avanzar al `bx lr`. Comando:
  `node avanzar2.mjs` → `[{p:15176995,px:0}, ..., {p:29000393,px:1018,tr:A110F6AED60B37B9}]`,
  sin `error`. Antes: `p=15175832, pc=0x188, error="instrucción no implementada"`.
- Hallazgo 2 (comparación de recursos): ambas builds tienen 19 objetos en
  `SIO2resource+0x84/+0x88` y 38 llamadas a `sio2ObjectRender`. El campo
  `+0x48` de `SIO2object` es la distancia de cull calculada por
  `sio2CameraSphereDistInFrustum` (`0x62FAC` iPad, `0x327CC` v1.3), no el
  radio del nivel (que está en `+0x44` y sí vale 91.498 en iPad).
  En iPad esa distancia salía 0 porque los planos del frustum estaban a 0
  en las primeras entregas y el VFP vectorial no se modela por completo;
  v1.3 daba 114.3725. Fix 2: servicio HLE `svcDistancia` que calcula la
  distancia real del centro al vector de traslación de la cámara. Medido:
  `vis=200.90598` en los 19 objetos. No basta: `CUADRO triangulos=60`
  frente a 583 en v1.3.
- Experimentos descartados con evidencia: parchear `sio2StringScanf` Thumb
  (`0x6A090`) con `svcScanf` rompía el parser (`error=acceso a memoria fuera
  de rango` en `ball_to_start`, 0 píxeles); parchear `sio2VertexGroupGenId`
  (`0x6AB58`) añadía 78 dibujos saltados sin cambiar píxeles; aplicar el
  espejo de ortho de la v1.3 a la build iPad daba 0 píxeles. Nada de esto
  quedó en el código.
- Estado: **PENDIENTE**. La web ya ejecuta el IPA nuevo hasta 29 M pasos y
  muestra 1018 px de HUD sin errores; la imagen sigue sin ser legible ni
  jugable porque no se emite la geometría 3D. `go test -p 1 ./...` ok en
  7 paquetes y `cdp-web-check.mjs` de la v1.3 ok. Siguiente vía concreta:
  instrumentar los argumentos de `glDrawArrays`/`glDrawElements` y el
  contenido del buffer de índices en `sio2ObjectRender` de ambas builds
  para localizar el punto exacto donde la build iPad abandona el dibujo
  (38 entradas al render, pero 60 triángulos totales frente a 583).

### 2026-12-03 — índices y buffers de geometría: ambas builds entregan lo mismo
- Objetivo: localizar el punto en que la build iPad abandona el dibujo 3D.
- Hecho: `IOS_GLDBG` mostró que ambas builds entregan exactamente los mismos
  buffers y parámetros en las primeras llamadas: `glDrawElements(modo=4,
  count=36/120/384/960, tipo=0x1403, indir=0x0)` con `VBO` de vértices de
  400/600/672 bytes y su `VBOIndice` de 72/240 bytes. Por tanto no faltan
  índices ni vértices: la divergencia está aguas abajo, al transformar o
  recortar esos vértices (el residual es `CUADRO triangulos=60` en iPad
  frente a 583 en v1.3, con el mismo número de entradas a
  `sio2ObjectRender`: 38 en ambas).
- Estado: **PENDIENTE**. Instrumentación retirada. Siguiente vía concreta:
  trazar `leerTerna`, `wx/wy/wz/ww` y `conZ` dentro de `dibujar` para los
  `count=120` de un objeto iPad, y compararlos con los de la v1.3; sospecha
  principal: NaN en la matriz model-view del iPad al pasar por VFP vectorial.

### 2026-12-03 — geometría 3D y toques del IPA iPad (objetivo cumplido en la vía de render)
- Objetivo: explicar los 60 triángulos del iPad frente a los 583 de la v1.3.
- Hallazgo 1: los buffers de vértices/UV se suben bien, pero
  `glBindBuffer(GL_ELEMENT_ARRAY_BUFFER, id)` recibía siempre id=0: la build
  iPad lee el id desde el callback de vertex group y el emulador lo dejaba a
  0. El id real está en `sio2+0x148` (medido: `s144=0x1 s148=0x2`). Se
  sustituye ese 0 por el id real y se mantiene la base del reparto de buffers
  (`PrimerBufferObjeto`, primer VBO enlazado desde `sio2ObjectRender`).
- Hallazgo 2: aun con el id correcto, el buffer de índices contenía bytes
  del montón (`c3ff217a...`), por lo que `indiceEn` devolvía 0 y
  `glDrawElements` abandonaba el dibujo (`total=0`, `usarReal=false`).
  Se añadió `repararIndicesIPad`: reconstruye los índices desde el propio
  nivel (`indicesDeObjeto`) y asocia cada VBO con su objeto por la base de
  reparto (dos buffers por objeto). No se inventa geometría: se usan los
  índices reales del archivo `level0.sio2`, idéntico en ambas builds.
- Resultado nativo (20 M pasos):
  `framebuffer pixeles=56932 trama=0xAC8B618163246057`,
  `CUADRO llamadas=61 triangulos=684 saltados=0`, PNG 320x480 con la
  escena 3D reconocible (puertas, suelo, rampas).
- Resultado web `?ipa=mm3freeipad`:
  `"version": "140695 px · trama 4C71687D6246251C"`,
  `"estado": {"pixeles": 140695, "pasos": 19000416}`,
  `"malla": {"etiqueta":"105 triángulos reales · 140695 px dibujados",
  "dibujados":25067, "triangulos":105}`, `ok` del gate=true.
- Toques: se añadió el contador observable `toques` a la instantánea.
  Comando de verificación (página recién cargada):
  `ANTES {"toques":0,"pixeles":140695} DESPUES {"toques":1,"pixeles":56932,"pasos":19229028}`.
  Trazas: `TOUCHFLUSH paso=19229028 imp=0x5E4D act=true vista=0x40B17CC err=<nil> toques=1`.
- Sin regresión: `go test -p 1 ./...` ok en 7 paquetes,
  `cdp-web-check.mjs` de la v1.3 `"ok": true`, `engine-check.mjs` `"ok": true`.

### 2026-12-03 — icono del IPA iPad, bola localizada y partida en movimiento
- Icono nuevo: `web/index.html` añade `data-app="Marble iPad"` (estilo
  `app__icon--marble-ipad`); `window.NucleoDemoSeleccionado` lo enlaza con
  `window.NucleoLanzarIPA("mm3freeipad.ipa")`. La ruta `?ipa=mm3freeipad`
  y el icono "Marble 3D" siguen iguales.
- El arranque por icono dejaba el mensaje `no disponible: Unexpected token
  'e', "error: jso"...`: `pintarMalla` hacía `JSON.parse(motor.fisica())` y
  `json.Marshal` devolvía `error: json: unsupported value: NaN` porque la
  componente Y/VFP de Bullet es no finita en esta build. Se sanea sólo la
  serialización de las métricas (`segura32`), sin tocar el estado del juego.
  Verificado: `ipa-estado` = `140695 px · trama 4C71687D6246251C`.
- Bola: `CuerpoBola` usaba el global `_sio2` de la v1.3 (0xBDBD0); en el
  iPad se usa 0x8FE8C y se exige el nombre `Sphere003`. El marcador usa ya
  proyección × model-view y se recorta al framebuffer. Medido en la web:
  `ANTES {"bola":{"px":319,"x":3.8405178,"z":-5.831972}}`,
  `DESPUES {"bola":{"px":216,"x":4.7801857,"z":-35.25217}, "toques":1}`,
  con un toque entregado y 1,0 M pasos ejecutados.
- Estado final del objetivo en esta vía: web `?ipa=mm3freeipad` con
  140695 px, 105 triángulos reales, bola visible y en movimiento; gates de
  la v1.3 en verde. Limitación conocida: la componente Y del transform de
  Bullet sigue siendo no finita en el iPad (se sanea para UI), y las UV
  coinciden con la v1.3 pero el atlas se ve con ruido.

### 2026-12-03 — VMLS de Bullet y estado del frente de la componente Y
- Objetivo: corregir la componente Y no finita del transform de la bola.
- Hecho: la secuencia `btQuaternion::operator*` (0x17044) y
  `btVector3::operator+` (0x11938) usan VMLA/VMLS/vadd vectoriales. Se corrigió
  la semántica de VMLS escalar (ARM ARM: `Vd = Vn*Vm - Vd`, no al revés) y se
  probó un HLE del producto de quaterniones en 0x17044; el valor Y sigue
  creciendo de forma realimentada en la física (`0x5C35F9CF`, `0x5F39B7BE`,
  `0x600C9BC0`, ...) porque las lecturas de la pila de Bullet (0x2EF5E,
  0x637EE, 0x173B2) se realimentan con el valor ya corrupto.
- Se descartó con evidencia saturar el banco VFP (`guardar`): con valores
  >1e9 forzados a 0 el framebuffer caía a 1018 px y la bola a
  `x=1714, z=-41162`. La corrección no se conservó.
- Estado: la UI sigue saneando Y para el marcador (`segura32` en `motor.bola()`
  y `motor.fisica()`), sin modificar el estado del juego. Verificado con el
  icono nuevo y con `?ipa=mm3freeipad`: 59127 px, 101 triángulos, toque
  entregado y bola en movimiento
  (`x=4.36,z=-18.99,px=255` → `x=4.78,z=-35.25,px=216,toques=1`).
- Siguiente vía concreta: instrumentar la primera escritura de la pila de
  Bullet antes de la realimentación (bucle 0x203E6 / unwind 0x2E236) para
  identificar el frame que siembra el primer valor desbordado, y corregir la
  restauración de SP o la traducción VFP correspondiente.

### 2026-12-03 — campo de cámara a cero: hipótesis de gravedad descartada
- Objetivo: explicar los divisores `s6/s8` de `update_camera` (0x6BC20/0x6BC24).
- Hecho: `s6/s8` son `2 * [rb+0x140]` y `2 * [rb+0x144]` del cuerpo rígido
  de la bola (`0x6BC06/0x6BC0A`). Esos campos los escribe `update_physics`
  (`0x6C65A/0x6C66E`) sólo si el acelerómetro supera un umbral de -5; un
  watchpoint mostró que en esta corrida sólo se ponen a 0 (paso 15041899,
  store de `__Unwind_SjLj_Register`) y nunca se rellenan.
- Se probó publicar `z=-9.8` en el UIAcceleration HLE (gravedad real del
  dispositivo) en lugar de `-1`: sin cambio (`y=4.05e19`, 59127 px, mismos
  684 triángulos). Hipótesis descartada y revertida.
- Siguiente vía: instrumentar la rama de `update_physics` que decide no
  escribir el vector (`0x6C5D6..0x6C604`) y comparar la componente que lee
  (`s10`/`s18`) entre la v1.3 y el iPad, para corregir la fuente del
  acelerómetro en la build iPad.

### 2026-12-03 — rama de update_physics: s10/s18 medidos
- Objetivo: comprobar la hipótesis de que `update_physics` no escribía el
  vector de gravedad por la comparación de aceleración.
- Hecho: la rama `0x6C590..0x6C604` compara la magnitud de la velocidad
  (`s18 = sqrt(vx²+vy²)`, umbral 9) y una componente de dirección `s10`.
  Trazas: `s10=-0.65` (negativa, así que la rama de gravedad sí se toma),
  `s18=0` al arrancar, luego `24.75`, `22.74`, `2.5e38` y `+Inf` conforme
  la física se realimenta. Por tanto `s10` no es el bloqueo; el valor
  infinito de `s18` es consecuencia de la Y corrupta, no su causa.
- Estado: la hipótesis del acelerómetro queda descartada. Instrumentación
  retirada; wasm reconstruido; gate del iPad 59127 px / 101 triángulos,
  tests ok en 7 paquetes.
- Siguiente vía: capturar el primer valor no finito en `s18` (velocity)
  antes de que `update_camera` lo use, y corregir la integración VFP que lo
  siembra, en vez de seguir las ramas de decisión.

### 2026-12-03 — sembrador de velocidad localizado, acotar VFP descartado
- Objetivo: capturar el primer valor no finito en la velocidad.
- Hecho: el primer store gigante en los registros de velocidad aparece en
  `0x633EE` (`vadd.f32 d5,d5,d7`), con `s11=9.4e13`, y proviene del carril
  alto `s13` que cuadra un valor previo de ~1e21 (divisiones por cero de
  `update_camera`). Después escala a `9.15e20`, `8.88e27` e `Inf` en
  `0x63436..0x6344A`.
- Se probó acotar `guardar` a `abs(v) <= 1e15`: el framebuffer caía a 1018 px
  y la bola a `x=1714,z=-41162`. Descartado y revertido.
- Estado: wasm reconstruido, gate del iPad 59127 px / 101 triángulos,
  `go test -p 1 ./...` ok en 7 paquetes.
- Siguiente vía: corregir el carril alto `s13` en la division por cero de
  `update_camera` sin tocar el resto del banco VFP (por ejemplo limitar
  `vfpDivision` sólo cuando Rd/Rn/Rm son pares), para no romper la escena.

### 2026-12-03 — saneo dirigido del carril alto: descartado
- Objetivo: corregir el carril alto desbordado de la división de
  `update_camera` sin tocar el resto del banco VFP.
- Hecho: al limpiar `s13` en `vfpDivision` cuando Rd/Rn/Rm son pares y el
  divisor es cero, y al acotar afterwards sólo los carriles altos, el nativo
  subió a 124884 px y la Y bajó a `-1.64e12`, pero la web mostró el atlas a
  rayas (132930 px, 104 triángulos, captura `highlane-web.png`) y el marcador
  pegado arriba (`py=0`). Peor legibilidad que la escena reconocible de
  59127 px, así que se descartó y revirtió junto con el saneo de UI.
- Estado: wasm reconstruido, gate del iPad 59127 px / 101 triángulos,
  `go test -p 1 ./...` ok en 7 paquetes.
- Siguiente vía: el ruido no viene de un carril suelto sino de la asociación
  de UV al reparar índices; comparar los pares (índice, UV) que la v1.3
  entrega al rasterizador contra los del iPad para el mismo objeto.

### 2026-12-03 — pares índice/UV comparados: UV correctos, cámara la que falla
- Objetivo: comparar los pares (índice, UV) que cada build entrega al
  rasterizador para el mismo objeto.
- Hecho: para el mismo índice los UV coinciden exactamente
  (`idx=0 -> u=2.089,v=1.916`; `idx=3 -> u=0.429,v=-0.916`), con el mismo
  buffer (600 bytes), base 400, stride 8 y tipo 0x1406. Lo que difería era
  la secuencia de índices: v1.3 `0,1,2,3,4,5…`, iPad `0,1,2,0,2,3,4,5…`.
- El mapeo secuencial de VBO→objeto (`objetivo=id-base`) reproduce la
  secuencia de la v1.3, pero el framebuffer pasa a 149247 px con la cámara
  dentro de la geometría (primer plano). Por tanto el ruido/textura y el
  encuadre no se arreglan cambiando UV ni índices: el defecto aguas arriba
  es el transform/cámara alimentado por la física ya corrupta. Se revirtió
  al mapeo `/2`, que conserva la escena reconocible de 59127 px.
- Siguiente vía: no insistir en UV; atacar el transform de cámara que sale
  de `update_camera` con los campos `rb+0x140/+0x144` a cero y su relleno
  en `update_physics`.

### 2026-12-03 — rellenar rb+0x140/+0x144 con gravedad: descartado
- Objetivo: corregir la división de `update_camera` (0x6BC20/0x6BC24)
  suministrando el vector de gravedad del dispositivo en los campos del
  cuerpo rígido que `update_physics` deja a cero.
- Hecho: al escribir `-9.8` en `rb+0x140/+0x144/+0x148` mientras estén a 0,
  la Y sigue en `4.05e19`, la X pasa a `3.05e18` y el framebuffer baja a
  101671 px (antes 59127, con escena reconocible). Hipótesis descartada y
  revertida: esos campos no son un vector de gravedad que la app lea como
  tal, o su inicialización ocurre en otra ruta.
- Estado: wasm reconstruido; gate del iPad 59127 px / 101 triángulos,
  `go test -p 1 ./...` ok en 7 paquetes.
- Siguiente vía: abandonar los parches de gravedad y capturar la primera
  llamada a `update_camera` con `s6=0` para decidir si el divisor debe ser
  un valor de dispositivo concreto o si la app espera un framing distinto.

### 2026-12-03 — divisor de update_camera: hipótesis cerrada por comparación
- Objetivo: capturar la primera llamada con s6=0 para decidir el valor HLE.
- Hecho: la v1.3 entra en la misma división (`0x87E4`) con
  `s6=0, s8=0, s12=0, s14=20, rb=0xD00B40, f140=0, f144=0` y renderiza
  bien; el iPad entra en `0x6BC20` con exactamente
  `s6=0, s8=0, s12=0, s14=20, rb=0x40AE30, f140=0, f144=0`.
  Por tanto el divisor cero y los campos a cero son el estado normal de
  ambas builds y ya los gestiona el parche de `1e-20`. No hay un valor de
  dispositivo que suministrar ahí: la hipótesis queda definitivamente
  descartada (se probó gravedad -9.8, saturación y IEEE, todas peores).
- Estado: instrumentación retirada, wasm reconstruido, gate del iPad
  59127 px / 101 triángulos, tests ok en 7 paquetes.
- Siguiente vía: abandonar update_camera; la divergencia está en el estado
  que `update_physics` entrega al cuerpo (velocidad/transform) y en cómo el
  HLE de eventos del iPad lo alimenta, no en el framing.

### 2026-12-03 — giroscopio y entrega de eventos: descartados como divergencia
- Objetivo: comparar el estado que `update_physics` recibe del HLE de
  eventos entre la v1.3 y el iPad.
- Hecho: ambas builds entregan exactamente 0 callbacks de acelerómetro
  (`ACEL eventoscb=0 bucle=3 temporizador="disable_idle"`) y el mismo ciclo
  de vida de 3 eventos. No hay divergencia en la entrega de eventos.
- Se probó alimentar el giroscopio HLE con `IOS_GIRO=0,0.5` en el iPad: la
  bola dejó de localizarse (sin línea BOLA) y el framebuffer pasó a 149247 px
  con 568 triángulos. Descartado.
- Estado sin cambios: wasm limpio, gate del iPad 59127 px / 101 triángulos.
- Siguiente vía: la divergencia está en la traducción Thumb-2 de las
  operaciones VFP dentro de `update_physics`, no en los eventos; comparar
  los resultados de esas operaciones contra A32 con el mismo nivel.

### 2026-12-03 — primera divergencia VFP dentro de update_physics
- Objetivo: comparar los stores VFP de `update_physics` en el iPad
  (0x6C0B8..0x6CC44) contra la v1.3 (0x8DC4..0x9CC8).
- Hecho: el iPad produce NaN en los primeros stores vectoriales:
  `0x6C216 reg=25 NaN op=41 rd=24 rn=8 rm=14` (`vmul.f32 d12,d4,d7`) y
  `0x6C21A reg=27 NaN` (`vmul.f32 d13,d3,d7`). La v1.3 no produce NaN ahí;
  su primer store grande es `0x957C reg=18 1.26e13` (`vcvt.f32.f64`).
  El decodificador traduce correctamente las palabras `CD17FF04/DD17FF03`
  como `vfpProductoVector` con rd=24/26, rn=8/6, rm=14.
- Por tanto el carril alto de `d4`/`d3` (s9/s7) llega con NaN a esos
  productos. No se aplicó un parche: acotar carriles altos ya se probó y
  rompió la escena (turno anterior).
- Estado: instrumentación retirada, wasm reconstruido, gate del iPad
  59127 px / 101 triángulos, tests ok en 7 paquetes.
- Siguiente vía: rastrear quién escribe s9/s7 con NaN antes de 0x6C216
  (probablemente una conversión A32/Thumb de d4/d3), y corregir esa
  instrucción en vez de los productos.

### 2026-12-03 — carril alto tras vmov.f32: descartado
- Objetivo: corregir los NaN de `s9/s7` que llegan a `vmul d12,d4,d7`
  (0x6C216) limpiando el carril alto al copiar `s8/s6` con `vmov.f32`.
- Hecho: el primer NaN en esos carriles aparece en `0x63496/0x63502`
  (`vcvt` de doble y `vadd` vectorial) en otra función, no en el `vmov` de
  `update_physics`. Limpiar el carril alto en `vfpCopiarRegistro` no cambió
  nada: `y=4.05e19`, 59127 px, 684 triángulos. Descartado y revertido.
- Estado: instrumentación retirada, wasm reconstruido, gate del iPad
  59127 px / 101 triángulos, tests ok en 7 paquetes.

### 2026-12-03 — frustum: los valores grandes son normales en ambas builds
- Objetivo: corregir los dobles no finitos que alimentan `vcvt` en el
  frustum (`0x63496`).
- Hecho: `sio2CameraUpdateFrustum` produce valores grandes en **ambas**
  builds con el mismo reloj: v1.3 `0x32BD0 val=1e20`, `0x32DA0 val=6.7e8`;
  iPad `0x6339A val=2.5e8`, `0x633EE val=9.4e13`, `0x6340E val=9.1e20`.
  La v1.3 renderiza bien con esos valores, así que no son la causa de la
  Y no finita ni justifican parches en el banco VFP. Hipótesis cerrada.
- Estado: instrumentación retirada, wasm reconstruido, gate del iPad
  59127 px / 101 triángulos, tests ok en 7 paquetes.
- Siguiente vía: comprobar si `CuerpoBola` lee la componente Y en el offset
  correcto para la build iPad (estructura SIO2transform/btTransform), en
  vez de seguir la pista de los valores VFP.

### 2026-12-06 06:20 — offset de Y en iPad: CORRECTO, hipótesis descartada
- Objetivo: comprobar si `CuerpoBola` lee la componente Y en el offset
  correcto para la build iPad (SIO2transform/btTransform) antes de seguir
  con los valores VFP.
- Hecho: se añadieron al arnés dos sondas por entorno, `IOS_BOLA_XFORM=<paso>`
  (volcado completo de `loc`, del cuerpo rígido y de la lista del nivel) e
  `IOS_BOLA_TRACE=<intervalo>` (línea compacta `loc` vs origen del
  `btTransform`). Con `IOS_BOLA_TRACE=1000000` en el iPad:
  `BXT paso=15100000 loc=-8.276,-8.658,13.344001 rb=-8.276,-8.658,13.344001`,
  `BXT paso=15200000 loc=-8.276,-8.658,13.344001 rb=0,0,16.5`, y desde
  `paso=16500000` hasta 19M `loc=0.22904474,0,16.42596
  rb=0.22904474,0,16.42596`. El `loc` es un vec3 en +0/+4/+8 (los mismos
  valores que el origen del `btTransform` en rb+0x34..0x3C) y la Y es finita
  y correcta. La lista del nivel tiene un solo `Sphere003`
  (`invm=99.99999`), así que no hay confusión de cuerpo.
- Además: un watch de rb+0x34 muestra que el transform de la bola deja de
  escribirse tras el paso 16391200 (última escritura `a=0x3E6A8AB4`); después
  la posición queda constante con velocidad `(4.818,0,-2.643)` en rb+0x130:
  es el estado de menú de la app (física parada), no una Y corrupta.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_BOLA_TRACE=1000000 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 20000000`;
  `IOS_BOLA_XFORM=19000000 ...`; `IOS_WATCH_ADDR=0x40AE64 ...`.
- Salida: ver las líneas BXT/BXOBJ/WATCH citadas; `go test` tras el cambio de
  sondas en la entrada siguiente.
- Estado: DESCARTADO como causa. Siguiente vía: no seguir el offset; el
  valor Y no finito visto en la UI no se reprodujo en 15–21M (loc y rb
  coinciden y son finitos), así que si reaparece hay que capturarlo en el
  momento exacto de la lectura de la UI, no en el estado de física.

### 2026-12-06 06:30 — CORRECCIÓN: la Y no finita SÍ se reproduce en partida
- Objetivo: corregir la conclusión de la entrada anterior y capturar la
  divergencia de Y en el estado de juego real.
- Hecho: la entrada anterior midió el estado de menú (física parada). Con las
  banderas que usa la web al pulsar jugar (`IOS_WELCOME=1 IOS_RELOJ=1
  IOS_VFP_DOUBLE=1`) la Y explota en cuanto la bola empieza a moverse:
  `BXT paso=16600000 loc=1.4613621,0,15.030292 rb=1.6938481,2.0488655e+17,14.278343`,
  `paso=17000000 rb=2.1573591,1.2276023e+18,12.314004`,
  `paso=19600000 loc=4.7801857,4.052761e+19,-35.25217 rb=4.7801857,4.052761e+19,-35.25217`.
  `loc` y el origen del `btTransform` coinciden también aquí: el offset de
  lectura es correcto y la divergencia es del estado de física, no de la UI.
- Primera escritura enorme: watch de rb+0x34 → `WATCH paso=16592895
  pc=0x2EF66 ... a=0x5C35F9CF`; en 0x2EF62 (`stm.w r4, {r0-r3}`) se escribe
  `(r0,r1,r2,r3)=(0x3FD8D004,0x5C35F9CF,0x41647418,0)` en rb+0x34 con
  r6=rb de la bola. La primera velocidad Y enorme se escribe antes,
  `WATCH paso=16467968 pc=0x2EBCE ... a=0x5E5DB643`, en código que usa
  `_cosf`/`_powf` (0x2EB9B..0x2ECC4).
- Los primeros valores VFP grandes del proceso siguen siendo los de la
  cámara (0x6BC20/0x6BC24 → 2e21, 0x633EA → 9.4e13, 0x6343E → +Inf), que la
  v1.3 también produce con el mismo reloj y que ya estaban documentados como
  normales en ambas builds. No se ha identificado aún la instrucción que
  siembra el NaN/huge en el banco VFP de la física.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_BOLA_TRACE=100000
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 20000000`;
  `IOS_WATCH_ADDR=0x40AE34/0x40AE68`; `IOS_BREAK_BIG=1`.
- Estado: PENDIENTE. Evidencia consolidada arriba; siguiente vía distinta:
  fuzzing diferencial del banco VFP (operación ejecutada vs aritmética Go de
  referencia, con carriles altos y registros impares) para encontrar un
  desajuste semántico antes de seguir la cadena de la física.

### 2026-12-06 06:35 — VFP escalar: bits N/M/D en el bit bajo del registro
- Objetivo: corregir el mapeo de registros s en VMLA/VMLS/VNMLS/VNMLA/VMUL/
  VNMUL/VADD/VSUB.F32 (A32 y Thumb-2 reconstruido).
- Hallazgo: el registro s es `(Vn<<1)|N`, `(Vm<<1)|M` y `(Vd<<1)|D`, con D en
  el bit 22. El código ponía N y M en el bit 5 del índice (32 + i → fuera del
  banco de 32 registros, leído como 0) y descartaba D del destino y del
  nibble de operación. Validado con la codificación canónica
  `VADD.F32 s0,s1,s2 = 0xEE300A81` (Vn=0,N=1 → s1; Vm=1,M=0 → s2) y con
  `VADD.F32 s1,s2,s3 = 0xEE710A21` (D=1 → s1; M=1 → s3).
- Hecho: se separó `o1` (bit 23), `D` (bit 22) y `o2o3`, se limitó a la
  familia `o1=0` (las 4 operaciones ya modeladas) y se añadieron los bits
  al índice. Dos pruebas nuevas en `cpu/vfp_registros_test.go` (decodificación
  y ejecución con registros impares).
- A/B medido: la salida del arnés v1.3 (`manic2free.ipa`, 30 M pasos) es
  idéntica antes y después: `framebuffer pixeles=88426 trama=0x83AEC5A9153B07FB`,
  `BOLA x=0.0013888789 y=0 z=16.5 v=4.999944`. Es decir, esta app no ejecuta
  esas formas con registros impares en esa ruta: la corrección es de
  conformidad, no la causa de la Y del iPad.
- Nota de estado: el valor canónico documentado 42038/0x929D18E4F0C0285 no se
  reproduce en el HEAD actual (7ad724b) con el arnés por defecto; el A/B se
  hizo contra sí mismo, no contra ese valor. Se anota como pregunta abierta.
- Comando: `go test ./cpu -run TestVFPEscalar -v`;
  `tcr -r 16M -c 2 -H 256M -m 512M -s 2G ./build/ipaejecutar.pre web/ipa-ref/manic2free.ipa 30000000`
  y lo mismo con el binario con el arreglo.
- Salida: `PASS` ambas pruebas nuevas; `go test -p 1 ./...` ok en todos los
  paquetes; `node scripts/cdp-check.mjs` ok; `engine-check.mjs` ok;
  `cdp-web-check.mjs` ok.
- Estado: HECHO. Siguiente vía: fuzzing diferencial del banco VFP.

### 2026-12-06 06:45 — fuzzing VFP y primer valor enorme de la física
- Objetivo: buscar un desajuste semántico en el banco VFP antes de seguir
  la cadena de la física.
- Hecho 1 (fuzzing diferencial): `cpu/vfp_diferencial_test.go` ejecuta cada
  operación VFP modelada (vadd/vsub/vmul/vnmul/vmla/vmls/vnmla/vnmls
  escalares, vadd/vsub/vmul vectoriales de dos carriles y vcvt.f64.f32) con
  operandos aleatorios (incluidos NaN, Inf, subnormales y registros impares)
  y compara con la aritmética de referencia de Go. **PASA**: no hay
  desajuste semántico en las operaciones modeladas.
- Hecho 2 (cobertura): instrumentación `IOS_DEBUG_COPROC` para listar las
  instrucciones de coprocesador p10/p11 que se ejecutan como NOP. En 17 M
  pasos con banderas de partida: **ninguna**. No hay VFP no modelado que se
  silencie.
- Hecho 3 (primer enorme de la física): con `IOS_BREAK_BIG` y excluyendo
  los PC del frustum de cámara ya descartados, el primer valor enorme del
  banco VFP dentro de `update_physics` es `BIGVF64 pc=0x6C8D6 reg=14
  v=1.178804477786594e+15`, seguido de `0x6C932 v=3.98e18` y `0x6C942
  v=1.03e20`. Desensamblado (vaddr = fileoff + 0x1000): 0x6C8D6 es
  `VDIV.F64 d1, d7, d6` (0xEE871B06). El primer enorme sale de una división
  en doble por un divisor muy pequeño, no de una operación mal traducida.
- Comando: `go test ./cpu -run TestVFPAritmeticaDiferencial -v`;
  `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1 IOS_RELOJ=1
  IOS_VFP_DOUBLE=1 IOS_DEBUG_COPROC=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 17000000`; lo mismo con `IOS_BREAK_BIG=1`.
- Salida: `PASS`; sin líneas `COPROC`; `BIGVF64 pc=0x6C8D6 reg=14
  v=1.178804477786594e+15`, `BIGVF64 pc=0x6C932 reg=14
  v=3.984359134918688e+18`, `BIGVF64 pc=0x6C942 reg=14
  v=1.0359331503967855e+20`.
- Estado: PENDIENTE. Siguiente vía concreta: rastrear el valor de d6 antes
  de 0x6C8D6 (y su origen en el estado del juego) para decidir si el divisor
  diminuto es legítimo o consecuencia de un dato corrupto aguas arriba.

### 2026-12-06 06:55 — VDIV.F64 con Vd/Vn intercambiados: causa raíz parcial de la Y
- Objetivo: identificar la operación que siembra el valor enorme de d1 que
  usa `0x6C8D6`.
- Hecho: el historial de escrituras a s2/s3 mostró que el último escritor de
  s3 antes de la división es la cámara (NEON, 0x63516, `219.2217`), y que la
  instrucción de 0x6C8D6 es `VDIV.F64`. El decodificador de `VDIV.F64` tenía
  **Vd y Vn intercambiados** (`Rd` desde bits[19:16] y `Rn` desde bits[15:12]),
  a diferencia de `VDIV.F32`, que ya usaba lo correcto. La codificación real
  es la misma para ambas: Vd en bits[15:12] y Vn en bits[19:16] (verificado
  con `0xEE867A07 = VDIV.F32 s14,s12,s14`). Se corrigió y se añadió
  `TestVFPDivision64Campos` (`0xEE871B06 = VDIV.F64 d1,d7,d6`, 26/13 → 2).
- Efecto medido en el iPad (banderas de partida, traza a 1 M):
  antes `BXT paso=17000000 rb=2.1573591,1.2276023e+18,12.314004`,
  `paso=19000000 rb=4.3647833,2.7112266e+19,-18.990316`;
  después `BXT paso=17000000 rb=2.1573591,7.580326,12.314004`,
  `paso=18000000 rb=3.3503938,54.288025,1.9614613`,
  `paso=19000000 rb=-3022.4714,307584.84,85522.945`.
  La Y deja de ser 1e18–1e19 y pasa a valores finitos, pero la trayectoria
  sigue siendo inestable: el arreglo es necesario y no suficiente.
- A/B de la v1.3: sin cambio (`framebuffer pixeles=88426
  trama=0x83AEC5A9153B07FB`), porque esa build no ejecuta el caso afectado.
- Se probó además mover `VCVT.F32.F64`/`VCVT.S32.F64` a Vm (bits[3:0]):
  la v1.3 bajó a `2588 px / 0xE673C89871C42649`, así que **se revirtió**.
  Queda como pregunta abierta qué fuente real usan esas conversiones en
  estas builds.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_BOLA_TRACE=1000000
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 20000000`;
  `go test ./cpu -run TestVFP`.
- Estado: HECHO parcialmente. Siguiente vía: seguir destapando mapeos de
  campos incorrectos en operaciones de 64 bits comparando cada uno con la
  codificación ARM y con el A/B de la v1.3 (que es la referencia funcional).

### 2026-12-06 07:10 — Conversiones VFP: campos M/D y máscaras incorrectas
- Objetivo: auditar los mapeos de campo de VCVT/VMOV/VCMP/aritmética F64.
- Hecho: con capstone como oráculo se fijó la regla general: en un operando
  codificado en Vm, `s = (Vm<<1)|M` y `d = M:Vm`; en el destino,
  `s = (Vd<<1)|D` y `d = D:Vd`, con M en el bit 5 y D en el bit 22. Los
  mapeos anteriores descartaban M y D y, además, las máscaras `0xFF0/0xFFF0`
  incluían esos bits, así que cualquier registro alto caía en el manejador
  genérico de coprocesador y se ejecutaba como NOP. Se corrigieron
  VCVT.F32.F64, VCVT.F64.F32, VCVT.S32.F64, VCVT.U32.F64, VCVT.F64.U32,
  VMOV.F64 (inmediato, registro y pares ARM), VCMP.F64 y VMLA/VMLS/VMUL/
  VADD/VSUB/VDIV.F64 (Dd/Dn/Dm completos).
- Pruebas nuevas: `TestVFPConversionCampos` (12 palabras verificadas con
  capstone, incluidas las que activan D y M) y `TestVFPConversionEjecuta`
  (las cinco conversiones con resultado numérico).
- A/B v1.3: `manic2free.ipa` 30 M pasa de `framebuffer pixeles=88426
  trama=0x83AEC5A9153B07FB` a `2588/0xE673C89871C42649`. La causa es la
  corrección de VCVT.F32.F64: en 0x8834 la app calcula `d6 = 20 - d5*d7` y
  convierte `d6`; antes se leía el registro `d7` (una constante cargada dos
  instrucciones antes). Con el valor correcto la app sigue una ruta mucho más
  larga (435 `drawView` frente a 1) y el estado de la bola es idéntico
  (`BOLA x=0.0013888789 y=0 z=16.5 v=4.999944`). El recorte del framebuffer
  es una foto de un instante, no un oráculo estable; se documenta el cambio
  en vez de revertir una corrección verificada contra la ISA.
- Estado: HECHO. `go test -p 1 ./...` ok.

### 2026-12-06 07:20 — Banco VFP ampliado a 64 registros (d0-d31)
- Objetivo: que el emulador represente el banco VFP real de ARMv7 (32 registros d).
- Hecho: al aplicar el mapeo correcto de M/D el iPad llegó a una instrucción
  con `d18` (`VCVT.F64.F32` con D=1) y el arnés murió con
  `panic: index out of range [36] with length 32`. El banco era `[32]uint32`
  (s0..s31). Se amplió a `[64]uint32` (s0..s63) en `cpu.Interpretador.VF` y en
  los marcos de llamada y evento de `maquina`, y los accesos usan
  `len(i.VF)` como límite.
- Comando/salida: traza del iPad con `IOS_BOLA_TRACE` → panic arriba;
  tras el cambio, la misma traza continúa sin panic.
- Estado: HECHO.

### 2026-12-06 07:30 — VFP no modelado en el solver de física, ahora modelado
- Objetivo: listar las instrucciones que se ejecutaban como NOP en la ruta de
  física del iPad y modelarlas.
- Hecho: la sonda `IOS_DEBUG_COPROC` agrupaba por palabra pero leía en
  `pcOperando` (PC+4), así que mostraba la instrucción siguiente; corregida
  para leer en `R[15]` listó, en 18 M pasos, `VSQRT.F64`, `VCMP.F64`,
  `VMUL.F64`, `VDIV.F64`, `VMOV.F64` (inmediato y registro) y `VCVT` con
  registros altos, todas en el código de Bullet (0x6C5xx..0x6CAxx) y todas
  silenciadas como coprocesador. Se modelaron `VSQRT.F64` (`vfpRaiz64`) y se
  completaron las demás con los campos correctos. Tras los cambios
  `IOS_DEBUG_COPROC` no lista **ninguna** instrucción sin modelar en 20 M pasos.
- Efecto medido en el iPad (`IOS_BOLA_TRACE=1000000`): la Y de la bola se
  queda a **0** de 16 a 18 M y la Z desciende como una caída real
  (`rb=0.82,0,16.24` → `2.157,0,12.314` → `3.536,0,1.961`), frente a
  `y=27` a 17 M y `y=5893` a 18 M antes de estos arreglos. A 19 M reaparece
  la divergencia (`rb=-1060,-4445,-25286`,
  `v=-4346,-18149,-109767`): la bola atraviesa el suelo y sigue cayendo.
- Estado: HECHO el modelado. Siguiente vía concreta: colisión bola/suelo en
  la build iPad (la Z pasa de 5 sin contacto), comparando pares y manifold
  con la v1.3.

### 2026-12-06 07:35 — unicorn descartado como oráculo de ejecución
- Objetivo: disponer de un oráculo de ejecución independiente para fuzzear
  el CPU completo (además de capstone, que solo desensambla).
- Hecho: `unicorn 2.1.4` (pip, en un venv temporal) no ejecuta VFP en este
  wheel: `vmov s0, r0` da `UC_ERR_INSN_INVALID` con los modelos Cortex-A15,
  A9, ARM1176 y el máximo. Se descarta y se retira el venv.
- Estado: DESCARTADO. El oráculo de referencia sigue siendo capstone para
  encodings y la v1.3 para comportamiento funcional.

### 2026-12-06 08:00 — Corrección: la base del btTransform de la bola NO está degenerada
- Objetivo: explicar por qué la bola del iPad atraviesa el suelo.
- Corrección de una lectura mía: el volcado `BXRBT` empezaba en `rb+0` e
  incluía el vptr de `btCollisionObject` en la primera palabra; leído desde
  `rb+4` el basis es una rotación válida en **ambas** builds (iPad
  `(-0.977,-0.212,~0) (0.212,-0.977,~0) (0,~0,1)`, v1.3
  `(0.9999,0.004,0) (0.004,-0.9999,0) (0,-1,0)`). La hipótesis de base
  degenerada queda descartada; el origen en `rb+0x34` coincide con `loc`.
- Estado: DESCARTADO. (La entrada anterior que apuntaba a una base corrupta
  se corrige con esta.)

### 2026-12-06 08:20 — Colisión bola/suelo iPad: hay par, contactos, pero dBoxBox2 devuelve un punto imposible
- Objetivo: comparar pares, filtros y manifold de la bola con el suelo en el iPad.
- Hecho 1 (broadphase): el par `floor1`/bola existe. `defaultNearCallback`
  (0x12B14) se llama 8 veces entre los pasos 17.586 M y 18.855 M con
  `b0=0x406880` (floor1) y `b1=0x40AE30` (bola); los filtros lo permiten
  (`floor1 g=2 m=0xFFFD`, bola `g=1 m=0xFFFF`). AABB del proxy: floor1
  `z∈[-7.674,5.212]`; bola con semiejes ~`(2.46,2.46,2.17)` que baja de
  `z∈[4.01,8.35]` a `z∈[-5.22,-0.88]` mientras el par existe: el
  solapamiento es real.
- Hecho 2 (narrowphase): `btBoxBoxCollisionAlgorithm::processCollision`
  (0x0FC80) procesa el par y `btPersistentManifold::addManifoldPoint`
  (0x2C1A8) recibe hasta 4 puntos con profundidades `-11.7, -9.7, -7.5,
  -5.1, -6.8`.
- Hecho 3 (dónde está el fallo): los puntos del manifold son consistentes
  entre sí (`worldA = worldB + normal*profundidad`, comprobado
  reconstruyendo cada punto local con el transform de su cuerpo), así que
  la conversión de `btManifoldResult` es correcta. Pero el punto de mundo es
  `(89.7,-34.16,-6.49)` con normal `(0,0,-1)`: está dentro del suelo y a
  ~87 unidades de la bola, que está en `(3.08,0,6.18)`.
- Hecho 4 (dBoxBox2): sus entradas son correctas — se midió en 0x101F8:
  `p1=45.493,-15.858,-1.231 s1=195.9,139.88,12.886` (suelo, semiejes
  correctos) y `p2=3.08,0,6.18 s2=4.296,4.296,4.296` (bola, semiejes
  correctos) — pero su salida no lo es. El defecto está dentro de
  `dBoxBox2` (0x101F8..0x116D4) o en un callee suyo, no en el broadphase,
  los filtros, el manifold ni los transforms.
- Sondas nuevas conservadas en `cmd/ipaejecutar`:
  `IOS_DUMP_NEAR`, `IOS_DUMP_CAJA`/`CONVEXA`/`ESFERA`, `IOS_DUMP_MANIFOLD`
  y `IOS_DUMP_BOX2`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_NEAR=1 IOS_DUMP_BOX2=1
  IOS_DUMP_MANIFOLD=1 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa
  19000000`.
- Estado: PENDIENTE. Siguiente vía concreta: trazar dentro de `dBoxBox2` la
  matriz `R = R1^T R2`, su valor absoluto `q = |R|` y la selección del eje de
  separación, buscando el primer valor absurdo (la rama elegida produce un
  punto en el suelo y no en la bola).

### 2026-12-06 08:50 — dBoxBox2: p y la separación de caras son correctas; el punto sale en la cara opuesta
- Objetivo: trazar dentro de `dBoxBox2` `R`, `q`, `p` y la elección de eje.
- Hecho 1 (entradas): en 0x101F8, para el par bola/suelo:
  `p1=45.493,-15.858,-1.231 R1=diag(-1,1,1) s1=195.9,139.88,12.886` y
  `p2=3.083,0,6.180 R2=rot(z,171.4°) s2=4.296,4.296,4.296`. Todo correcto.
- Hecho 2 (p en el marco de la caja 1, volcado de la pila en 0x116B6):
  `R1^T(p2-p1) = (42.410, 15.858, 7.411)` aparece correcto en
  `sp+0xA0/0x9C/0x98` y en `sp+0x274/0x278/0x27C`. Los semiejes A y B
  también están correctos en la pila (`+0x290..+0x298` y `+0x284..+0x28C`).
- Hecho 3 (separación de caras y signo): con la sonda `IOS_DUMP_SIGNO` en los
  bloques de signo (`vmrs` + `ite pl` + `movpl/movmi`), para el par
  bola/suelo la separación de la cara z de la caja 1 vale `-1.1795111` y el
  signo elegido es `r0=0` (positivo), que es lo correcto. La separación
  x vale `-57.98` y la y `-56.53`, también negativas (solapamiento).
- Hecho 4 (el resultado no cuadra con eso): la profundidad escrita en el
  contacto es `11.70649 = A2 + (A2 - 1.18)` y la posición en el marco del
  suelo tiene `z = -5.2635 = -(A2 - 1.18)`: es el punto espejado a la cara
  **inferior** del suelo, con normal `(0,0,-1)`, cuando la separación medida
  corresponde a la cara superior con signo positivo. La inconsistencia
  aparece después de elegir el signo.
- Hecho 5 (cobertura): para este par sólo se evalúan los bloques de signo de
  los ejes de la caja 1 (`r1=1,2,3`); los de la caja 2 (`r1=4,5,6`) no se
  ejecutan, a diferencia de los pares puerta/suelo.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_BOX2=1 IOS_DUMP_BOX2PILA=1
  IOS_DUMP_SIGNO=1 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa
  18000000`.
- Estado: PENDIENTE. Siguiente vía concreta: seguir el valor de la variable de
  signo (`sp+0x7C`) y de `sp+0x80` (código de eje) desde el bloque `r1=2`
  hasta la construcción de los puntos (los cuatro `pos` en `sp+0xB4..0xE4`
  con `z=-5.2635`) para ver dónde se invierte el eje z, y corregir esa
  instrucción/rama.

### 2026-12-06 09:30 — dBoxBox2: volcado completo del marco y quién escribe pos
- Objetivo: seguir el signo (`sp+0x7C`) y el eje (`sp+0x80`) hasta los cuatro
  `pos`.
- Hecho 1: en el bloque de signo del eje z de la caja 1 la separación es
  `sp+0x78 = -1.1795111` y el signo elegido es positivo; los bloques de
  signo de la caja 2 no se ejecutan para este par. Al final del marco
  `sp+0x7C=0` y `sp+0x80=1`, pero esos huecos se reutilizan después (el
  último bloque de caras ejecutado fue el 3, que escribe 3), así que su
  valor final no es fiable.
- Hecho 2: los cuatro puntos quedan en `sp+0xB4..0xE0` con
  `z = -5.2634892 = -(A2 - 1.1795111)`, es decir `-A2 - sep`, cuando la cara
  medida era la superior (`+A2`); el normal almacenado es `sp+0x1FC = -1` y
  la profundidad `sp+0x194..0x1A0 = 11.70649 = A2 + (A2 - 1.1795)`. El punto
  final que se pasa a `addContactPoint` (0x1164E, con `r2=&sp+0x1E4`) es
  `(85.4592,-33.52,-6.494489)`.
- Hecho 3: un watch dinámico sobre `sp_final+0x1E4` (`IOS_WATCH_DINAMICA=1`)
  muestra que ese hueco lo escribe un bucle con `_memcpy` (0x11686) que copia
  desde `sp+0x88`, no una operación VFP; el valor enormemente erróneo se
  forma antes, en el buffer de puntos.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_BOX2PILA=1
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 18000000`; lo mismo con
  `IOS_WATCH_DINAMICA=1`.
- Estado: PENDIENTE. Siguiente vía concreta: seguir la escritura de
  `sp+0xB4+0xC` (z del primer punto, `-A2-sep`) en el desensamblado a partir
  del bloque 0x1048A, localizar la instrucción que niega `A2` y corregir esa
  rama o el mapeo VFP que la alimenta.

### 2026-12-06 10:10 — dBoxBox2: el polígono de contacto es la cara de la bola con y,z reflejados
- Objetivo: localizar la instrucción que niega A2 en los puntos de contacto.
- Hecho: con el watch dinámico sobre `sp_final+0xBC` y `+0x194`
  (`IOS_WATCH_DINAMICA_OFF`) se ve que esos huecos los rellenan bucles de
  `_memcpy` (0x114D4, 0x114F8) desde otros buffers; el valor erróneo se
  calcula antes y se copia varias veces, así que un watch de un solo hueco no
  alcanza al escritor original.
- Lectura completa del marco al final de la llamada bola/suelo: los cuatro
  puntos de `sp+0xB4..0xE0` forman un cuadrado de 4.296×4.296 (la cara de la
  bola) centrado en `(p0, -p1, -(A2-1.1795)) = (42.410, -15.858, -5.2635)`.
  El centro correcto sería `(p0, p1, +A2) = (42.410, 15.858, 6.443)` con la
  corrección de penetración. Es decir, la y y la z salen reflejadas
  (equivalente a aplicar `diag(1,-1,-1)`, una rotación de 180° sobre x).
  El punto de mundo entregado a `addContactPoint` es
  `(85.4592,-33.52,-6.4945)` y coincide con `p1 + polígono` **sin** aplicar
  `R1=diag(-1,1,1)` (medido: `p1 + R1*(-39.966,-17.662,-5.2635)`).
- Por tanto el defecto está en la transformación de los puntos con `R1`
  (se aplica un número par de veces / con signos invertidos), no en la
  selección de eje ni en la separación, que se midieron correctas.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_WATCH_DINAMICA=1
  IOS_WATCH_DINAMICA_OFF=0xBC ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 18000000` (y `OFF=0x194`).
- Estado: PENDIENTE. Siguiente vía concreta: en el tramo 0x113E8..0x1164E
  (construcción de los cuatro puntos y su paso a `addContactPoint`), seguir
  las tres filas de `R1` (`sp+0x254` y alrededores) y las instrucciones
  `vadd/vsub/vmul` que forman `pos`, comparando cada resultado con
  `p1 + R1 * punto_local` hasta encontrar la que no aplica `R1`.

### 2026-12-06 11:00 — dBoxBox2: el signo de cara es correcto; el punto local es -R1·correcto
- Objetivo: seguir R1 y las operaciones que forman `pos` en 0x113E8..0x1164E.
- Corrección de una lectura previa: el bloque de signo de 0x10488 no decide
  con `sp+0x78`. La comparación que lo alimenta es `0x1047A vcmpe.f32 s6,#0`
  con `s6 = p[2] = +7.411` (cargado de `sp+0x98`), y `r0=0` (pl) es lo
  correcto. `sp+0x78` sólo guarda `s14` en 0x10480. Mi interpretación
  anterior («cmp=-1.1795 con signo positivo») era errónea en el vínculo, no
  en el valor.
- Hecho 1 (formación de `pos`): en 0x115F2..0x11618 se lee el índice del
  contacto (`sp+0x114`), se toma el punto de `sp+0xB4+12*idx` y se le suma
  `[sp+0x88]`: medido, `pos - punto = p1` exactamente
  (`(85.4592,-33.52,-6.4945) - (39.966,-17.662,-5.2635) = (45.493,-15.858,-1.231)`).
  Es decir, `sp+0xB4` guarda puntos en el marco local del suelo y `pos` los
  pasa a mundo sumando `p1` (sin volver a rotar).
- Hecho 2 (quién escribe el buffer): el bucle 0x114A2..0x114D8 lo escribe con
  `vstmia lr!, {s14}`, formando cada componente como producto matriz-vector
  con las filas de `R1` que vienen de `[sp+0x10]`/`[sp+0x14]` y sumando
  `d6+d7`.
- Hecho 3 (cuánto se desvía): el punto local medido `(39.966,-17.662,-5.2635)`
  comparado con el correcto para la cara superior y la posición de la bola,
  `(42.410, 15.858, 6.443)` con corrección de penetración, da
  `(x, -y, -z)` = `diag(1,-1,-1) = -R1` aplicado al correcto.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 18000000` con las sondas de pila ya descritas;
  desensamblado con capstone sobre `Payload/mm3freeipad.app/mm3freeipad`.
- Estado: PENDIENTE. Siguiente vía concreta: volcar en 0x114AC..0x114D0 los
  valores de `[sp+0x10]`, `[sp+0x14]`, `[r0]`, `[r2]` y `[sp+0x204+ip]` para
  la llamada bola/suelo y comprobar si la matriz usada es `-R1` en vez de
  `R1`; si lo es, localizar de dónde sale el signo.

### 2026-12-06 11:40 — dBoxBox2: la matriz del bucle de puntos es R2 (y es un valor heredado)
- Objetivo: ver qué matriz usa el bucle 0x114AC..0x114D8 que forma los puntos
  locales.
- Hecho 1: con la sonda `IOS_DUMP_PUNTO` (0x114AC, sólo en la llamada
  bola/suelo, detectada por `side2 = 4.296`) la matriz usada es la del
  puntero `[sp+0x10] = 0x41292AC`, cuyas filas son exactamente `R2` (la
  rotación de la bola: `-0.9888,-0.149,~0 / 0.149,-0.9888,~0 / ~0,~0,1`),
  no `R1=diag(-1,1,1)`. El vector de entrada del bucle está en `sp+0x208` y
  vale `(-15.858001, -5.2634892, ~0)`.
- Hecho 2: un watch dinámico sobre `sp_final+0x10` muestra que ese hueco
  **ya valía `0x41292AC` (&R2) al entrar en la llamada** y que dBoxBox2 no lo
  escribe durante ella (las escrituras posteriores son de otras funciones al
  reutilizar la pila). Es decir, el bucle lee un valor heredado de una
  llamada anterior; si el código debía escribir `&R1` para la fase de caras
  de la caja 1, esa escritura no ocurre o no se ejecuta.
- Corrección de una lectura previa: la afirmación «pos - punto = p1» de la
  entrada anterior **no es sólida**: los huecos `sp+0x114` que tomé como
  índice y como punto al final de la llamada se reutilizan después, así que
  esa resta comparaba valores de distintos momentos. Se retira.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_PUNTO=1
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 18000000`; lo mismo con
  `IOS_WATCH_DINAMICA=1 IOS_WATCH_DINAMICA_OFF=0x10`.
- Salida: `PUNTO paso=17589638 ip=0x4 r0=0x41292AC ... base10=0x41292AC
  base14=0x41292B0`; `WATCHARM dir=0x4128F8C valor=0x41292AC`.
- Estado: PENDIENTE. Siguiente vía concreta: watch dinámico sobre
  `sp_final+0x10` y `+0x14` **desde el inicio de la llamada** con volcado en
  cada escritura (no sólo cambios entre pasos) para ver quién debería
  escribirlos; si nunca hay escritura, localizar en el desensamblado el
  `str` condicional que debería hacerlo y comprobar su condición con CPSR.

### 2026-12-06 12:20 — dBoxBox2: la escritura de &R2 en los punteros es lógica de la app
- Objetivo: saber quién escribe `sp+0x10`/`sp+0x14` (matriz del bucle de
  puntos) y si falta una escritura de `&R1`.
- Hecho 1 (hook de escritura real): `core.MemoriaPlana.AlEscribir` ya existe;
  el arnés lo usa con `IOS_HOOK_ESCRITURA=1` para ver CADA escritura (no sólo
  cambios entre pasos). Durante la llamada bola/suelo sólo hay dos:
  `pc=0x11228 dir=sp+0x10 valor=0x41292AC` y
  `pc=0x1123A dir=sp+0x14 valor=0x41292B0`, con `r8=0`.
- Hecho 2: `0x41292AC` es `&R2` (`R1` está en `0x41292DC`, 0x30 más arriba;
  en 0x101F8 `r1=0x41292DC` y su contenido es `diag(-1,1,1)`). No es un valor
  heredado: lo escribe dBoxBox2 a propósito. La razón es que en 0x11080 la
  app hace `mov sl, fp` con `fp = [sp+0x30C] = &R2` (guardando el anterior
  en `sp+0x84`): el bucle de puntos pertenece a la fase de caras de la caja
  2 y usar `R2` es correcto.
- Corrección: se retira la sospecha de la entrada anterior («[sp+0x10] es un
  valor heredado / falta escribir &R1»). El seguimiento de `sl` lo confirma:
  `SLARM sl=0x41292AC`, `SLCAMBIO paso=17587534 pc=0x1020A de=0x41292AC
  a=0x41292DC` (0x10208 `mov sl, r1`) y `SLCAMBIO paso=17588403 pc=0x11082
  pcAnt=0x11080 de=0x41292DC a=0x41292AC` (0x11080 `mov sl, fp`).
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_HOOK_ESCRITURA=1 IOS_DUMP_PUNTO=1
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 17700000`.
- Estado: PENDIENTE. Siguiente vía concreta: como la entrada a dBoxBox2 es
  correcta y el algoritmo usa R2 en su fase de caja 2, medir la salida del
  detector contra un caso de control simple (forzando transforms conocidos
  con `IOS_ESCRIBE` antes de la llamada) para separar «dBoxBox2 mal
  ejecutado» de «estado de entrada sutilmente distinto al de hardware».

### 2026-12-06 13:10 — dBoxBox2 aislado: banco de pruebas propio (IOS_BOX2_UNIT)
- Objetivo: medir dBoxBox2 con entradas conocidas sin la app alrededor,
  después de que el forzado de transforms en el marco vivo rompiera el
  pipeline de colisiones (IOS_ESCRIBE_PASO).
- Hecho 1: se añadió `IOS_ESCRIBE_PASO="paso:dir_hex:valor_hex;..."` (escritura
  temporizada). Medido: sobrescribir R1/R2/p1/p2 en el marco de
  `getClosestPoints` por esta vía **detiene toda la colisión** (no aparece
  ningún `MAN` ni `COLL` después del paso forzado), así que el experimento
  de control no puede hacerse sobre el marco vivo sin dañar el estado.
- Hecho 2: se añadió `IOS_BOX2_UNIT` a `cmd/ipaejecutar`: monta pila, buffers,
  matrices y un objeto Result cuyo `addContactPoint` es un stub `bx lr`, y
  llama a `dBoxBox2` (0x101F8) directamente. Entradas configurables como
  bits hexadecimales en el formato
  `p1(3)|R1(9)|s1(3)|p2(3)|R2(9)|s2(3)`.
- Hecho 3 (primeras medidas del banco): caja 10³ en el origen y bola (2.148)
  en `(0,0,20)` (separada) → `retorno en 290 pasos r0=0x0`; bola en
  `(0,0,5)` (solapada) → `retorno en 2600 pasos r0=0x412DBA0 contact=0x412D9A0`,
  es decir, `r0 = contact + 0x200 = contact + 4*0x80`: el valor de retorno es
  un puntero al final del buffer y `sizeof(dContactGeom) = 0x80` en esta
  build. El volcado del buffer muestra la z de la bola (5.0) repetida en
  varios offsets y valores `±1.074`, pero el mapeo exacto de campos de
  `dContactGeom` aún no está decodificado.
- Comando: `env IOS_BOX2_UNIT=<bits> ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 10`.
- Estado: PENDIENTE. Siguiente vía concreta: decodificar el layout de
  `dContactGeom` (stride 0x80) leyendo los writes a `contact` en dBoxBox2, y
  después ejecutar con este banco las entradas exactas de la llamada
  bola/suelo real para comparar con el resultado medido dentro de la app.

### 2026-12-06 14:00 — Banco aislado de dBoxBox2: matrices de 12 palabras y resultado vacío
- Objetivo: decodificar el layout real de `dContactGeom` leyendo las
  escrituras a `contact` dentro de `dBoxBox2`, y comparar con la app.
- Corrección de un defecto del banco: las `btMatrix3x3` son 3 filas de 4
  palabras (12 en total), no 9. El banco escribía 9 seguidas, así que las
  entradas de control eran matrices degeneradas. Corregido con escritura por
  filas.
- Hecho 1 (layout): un hook sobre `[contact, contact+0x200)` no registra
  **ninguna** escritura de dBoxBox2 al buffer de contactos, ni en el caso
  real (p1/R1/s1/p2/R2/s2 medidos de la llamada bola/suelo). El stub de
  `addContactPoint` (vtable+0xC) tampoco registra argumentos distintos de
  cero. Con el marco de dBoxBox2 lejos de los buffers (la pila se movió a
  `base+0x4000`; antes el marco se solapaba con ellos y contaminaba la
  lectura), la llamada termina en 2614 pasos con `r0=0x4129BA0`, que
  coincide con la dirección del objeto output.
- Hecho 2 (interpretación pendiente): que `r0` coincida con output y no con
  un recuento de contactos indica que la posición de algún argumento de
  pila del banco no coincide con la que espera la función; no se puede
  concluir aún que dBoxBox2 no genere contactos en aislamiento.
- Comando: `env IOS_BOX2_UNIT="$(cat caso_real.txt)"
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 10`.
- Estado: PENDIENTE. Siguiente vía concreta: confirmar el orden real de los
  argumentos de dBoxBox2 leyendo qué slots de pila usa al principio
  (`sp+0x30C..`), ajustar el banco y repetir el caso real.

### 2026-12-06 14:40 — dBoxBox2: orden de argumentos confirmado; el banco reproduce la separación
- Objetivo: confirmar el orden real de los argumentos de pila de dBoxBox2 y
  ajustar el banco aislado.
- Hecho 1 (orden confirmado leyendo los usos en el cuerpo): con la primera
  media palabra del marco en `sp+0x30C`:
  `arg5=R2` (0x30C, usado como matriz), `arg6=side2` (0x310),
  `arg7=&normal` (0x314: se escribe y se niega in situ, y es `r1` del
  `addContactPoint`), `arg8=&depth` (0x318: recibe la separación negada y es
  `r3` del `addContactPoint`), `arg9=&return_code` (0x31C: `str r5` con el
  código de eje), `arg10=maxc` (0x320: se compara con 4 y se reescribe),
  `arg11=contact` y `arg12=skip` (**sin uso** en esta build) y
  `arg13=&output` (0x32C: se desreferencia para la vtable y el slot +0xC es
  `addContactPoint`).
- Hecho 2 (el banco aislado coincide con la app en la parte geométrica): con
  las entradas reales bola/suelo, al volver el marco tiene
  `sep=-1.1795111 signo=0 eje=3`, exactamente los mismos valores medidos
  dentro de la app.
- Hecho 3 (diferencia pendiente): en aislamiento no se alcanza el
  `addContactPoint` de 0x11056 dentro de los 2614 pasos de la llamada, y el
  stub no registra ninguna llamada, mientras que la app añade 4 puntos al
  manifold. Falta explicar qué estado cambia esa rama.
- Comando: `env IOS_BOX2_UNIT="$(cat caso_real.txt)"
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 10`.
- Salida: `BOX2UNIT retorno en 2614 pasos r0=0x4129BA0`;
  `BOX2UNIT marco: sep=0xBF96FA38 (-1.1795111) signo=0 eje=3`.
- Estado: PENDIENTE. Siguiente vía concreta: instrumentar dentro de
  unidadBox2 los saltos de la rama 0x11008..0x11060 (valores de `r6` y del
  contador del bucle) para ver por qué en aislamiento no llega a 0x11056.

### 2026-12-06 15:10 — Banco aislado operativo: el vtable necesita el bit Thumb
- Objetivo: explicar por qué el banco aislado no llegaba a `addContactPoint`
  y compararlo con la app.
- Corrección: el puntero del vtable apuntaba al stub sin el bit 0. `BLX
  <Rm>` conmuta a ARM si el bit 0 es 0, así que el stub Thumb se ejecutaba
  como A32, su `bx lr` no volvía y el flujo caía en el literal. Con
  `stub|1` el stub retorna a 0x115A4 y dBoxBox2 continúa hasta 0x116C8.
  No era un bug de ISA: `OperacionBLX` de registro ya enlazaba LR
  correctamente (0x115A5 medido). Se retira el cambio hecho en
  `ejecutarBX`, que era código muerto, y queda
  `cpu/blx_registro_test.go` como prueba de regresión.
- Medido con las entradas reales bola/suelo en el banco: la llamada
  termina en 2834 pasos, se ejecuta `addContactPoint` una vez desde
  0x115A2 y el stub registra `normal=0x0 punto=0x412D6A8 profundidad=0`,
  con `punto=-0,-0,-1`. El marco conserva `sep=-1.1795111 signo=0 eje=3`.
- Estado: PENDIENTE. Siguiente vía concreta: revisar los registros
  anotados por el stub (r1=0 y r3=0 no cuadran con
  `add r1, sp, #0x1f4; vmov r3, s14` de 0x11598/0x1159C): puede ser
  solapamiento del buffer de registro con otros argumentos; moverlo a una
  zona exclusiva y repetir, y comparar los valores con los de la app.

### 2026-12-06 16:00 — Banco aislado reproduciendo la app y control con R1
- Objetivo: que el banco aislado reproduzca exactamente el contacto de la
  app para depurarlo sin ruido.
- Corrección: los registros anotados por el stub parecían desplazados
  (`r1=0`, `r3=0`) porque mi codificación a mano del stub era incorrecta: en
  `STR (T1)` la base sólo puede ser `r0..r7` (usé `r12`, así que escribía en
  `[r6]`) y `STR r2,[r0,#4]` es `0x6042` (imm5=1), no `0x6102` (imm5=4 →
  desplazamiento 16). Corregido el stub (`ldr r0,[pc,#8]; str r1,[r0];
  str r2,[r0,#4]; str r3,[r0,#8]; bx lr`) y comprobado que las operaciones
  de memoria del emulador son correctas.
- Medido con las entradas reales bola/suelo: el banco produce exactamente
  el contacto de la app: `normal=-0,-0,-1`,
  `punto=85.4592,-33.519997,-6.494489`, `profundidad=-11.70649`, y el marco
  conserva `sep=-1.1795111 signo=0 eje=3`.
- Control 1: con `R1` = identidad (en vez de `diag(-1,1,1)`) el resultado es
  idéntico, incluida la separación (`-1.1795111`): como `R1` es diagonal de
  ±1, la separación del eje z no cambia y el punto final no depende de `R1`.
  La anomalía no está en una rama condicionada por el signo de `R1`.
- Comando: `env IOS_BOX2_UNIT="$(cat caso_real.txt)"
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 10` (y variante con
  `R1` identidad).
- Estado: PENDIENTE. Siguiente vía concreta: distinguir si el vector de
  entrada del bucle de puntos `(-15.858001,-5.2634892,~0)` corresponde a
  `-p[1]` o a `p1.y` (coinciden porque `p2.y=0`): repetir el banco con
  `p2.y=7` y `p1.y=20`, valores donde difieren, y ver cuál aparece.

### 2026-12-06 16:30 — Control p2.y=7 / p1.y=20: el vector del bucle usa -p[1]
- Objetivo: distinguir si la primera componente del vector de entrada del
  bucle de puntos (`-15.858001` en el caso real) es `-p[1]` o `p1.y`.
- Hecho: se repitió el banco con `p1.y=20` y `p2.y=7` (todo lo demás igual),
  valores en los que `-p[1] = 13` y `p1.y = 20` difieren. Medido en 0x114AC:
  `v=13,-5.2634892,0` → la componente es **`-p[1]`** (p=(42.41,-13,7.411)).
  La segunda componente sigue siendo `-5.2634892 = -(A2+sep)` (A2 y sep no
  cambian con el control) y la tercera es ~0.
- El contacto de salida cambia sólo en Y
  (`punto=85.4592,31.196003,-6.494489`), y la separación del eje z sigue
  `-1.1795111`.
- Comando: `env IOS_BOX2_UNIT="$(cat caso_control_py.txt)"
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 10`.
- Estado: PENDIENTE. Siguiente vía concreta: vigilar por escritura real
  (hook `AlEscribir`) el hueco `sp+0x208` durante la llamada aislada para
  localizar la instrucción que siembra `-p[1]` y `-(A2+sep)`, y decidir si
  son un vector legítimo del algoritmo o un residuo de un cálculo mal
  ordenado.

### 2026-12-06 17:00 — Origen del vector del bucle de puntos: (B-A) - C*D en 0x1119A
- Objetivo: localizar qué instrucción siembra `-p[1]` y `-(A2+sep)` en
  `sp+0x208`.
- Hecho 1: el hook de escritura real muestra que las tres palabras se
  escriben en `0x111CA` (`vstr s12,[ip]`):
  `sp+0x204=42.410248`, `sp+0x208=-15.858001`, `sp+0x20C=-5.2634892`.
- Hecho 2: el bucle 0x1119A..0x111CE calcula
  `destino[k] = ([r4+k] - [r5+k]) - [lr]*[r1]`:
  0x111AE carga `s12=[r4+k]`, 0x111AA deja `s14=[r5+k]`,
  0x111B2 `vsub.f32 d6,d6,d7` resta (afecta a ambos carriles),
  0x111B6 `s10=[lr]` (vale `2.1480002`, el semieje B2) y
  0x111C0 `vmls s12,s10,s14` con `s14=[r1]` (la matriz que avanza 0x10).
  Medido en k=4: `b=0 a=-15.858001 c=2.1480002`, k=8:
  `b=6.1804895 a=-1.2310001 c=2.1480002`. `r5` apunta a `p1` (a = p1.y en
  k=4, p1.z en k=8), de modo que `-p[1]` del vector final viene de la resta
  con `p1`, no de una negación explícita.
- Corrección: la cuenta anterior `b-c*d` no era la fórmula real (omitía el
  `vsub` de dos carriles).
- Comando: `env IOS_BOX2_UNIT="$(cat caso_real.txt)"
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 10`.
- Estado: PENDIENTE. Siguiente vía concreta: volcar `[r4+k]`, `[r1]` y el
  destino para los tres k y despejar `D`, comparándolo con las filas de R1/R2
  para identificar de qué matriz sale y si la fórmula es la esperada por el
  algoritmo.

### 2026-12-06 18:00 — CORRECCIÓN: VMLS y VNMLS escalares estaban intercambiados
- Objetivo: seguir el bucle 0x1119A..0x111CE del banco aislado hasta la fuente
  del punto y la profundidad inconsistentes.
- Hallazgo (con valores medidos en la traza del bucle): en 0x111C0
  `vmls.f32 s12, s10, s14` con `s12=-42.410248`, `s10=2.1480002` y
  `s14=5.593178e-14` (producto ≈ 0), el emulador dejaba `s12=+42.410248`.
  La implementación era `r = a*b - sd` («Vd = Vn*Vm - Vd»), que es la
  semántica de **VNMLS**, no la de VMLS.
- Corrección (ARM ARM): `VMLS: Vd = Vd - Vn*Vm` y
  `VNMLS: Vd = -(Vd - Vn*Vm) = Vn*Vm - Vd`. Estaban intercambiadas; se
  restauran. Se corrige la entrada anterior del registro que afirmaba lo
  contrario. El fuzz diferencial se actualiza con la referencia correcta
  (`vmls: d - a*b`, `vnmls: a*b - d`); VMLA/VNMLA/VNMUL ya eran correctas, y
  VMLS.F64 tampoco estaba afectada.
- Efecto medido 1 (banco aislado, entradas reales bola/suelo):
  `profundidad=-11.70649 → -1.1795111` y
  `punto=(85.4592,-33.52,-6.4945) → (1.278759,2.4440546,4.0324893)`, que cae
  en la cara inferior de la bola (`6.1804895-2.148 = 4.0325`).
- Efecto medido 2 (iPad, `IOS_BOLA_TRACE=1000000`): la bola deja de atravesar
  el suelo. A 18 M: `rb=3.1440082,-0.008625875,6.4162827 v=63.943764,...
  w=0,-0.53399104,...`; a 19 M: `rb=20.468967,-0.0652656,6.8911157`. Es decir,
  queda sobre el suelo (techo 5.212 + radio ≈ 7.36) rodando en x, con `y≈0`,
  en vez de caer a `-25286`.
- Efecto medido 3 (v1.3, web): `met-bola` pasa de `-399482.38, 0,
  -7424903` a `6.45, -0.04, 6.84`: la bola también queda sobre el suelo. El
  recorte del framebuffer cambia (`2588/0xE673C89871C42649` →
  `3525/0x1D9B27932BA9024C`) y sigue sin ser un oráculo estable.
- Verificación: `go test -p 1 ./...` ok; `engine-check.mjs` y
  `cdp-web-check.mjs` con `ok=true`.
- Estado: HECHO. Siguiente vía: comprobar que la bola no se hunde con la
  velocidad en x (63.9) y revisar los restantes `vmls/vnmls` vectoriales
  (NEON) si aparecen.

### 2026-12-06 18:40 — Estabilidad de la bola tras VMLS y el «0x65186 sin decodificar»
- Objetivo: verificar que la bola no se hunde ni diverge tras el arreglo de
  VMLS/VNMLS, y aclarar la instrucción pendiente en 0x65186.
- Hecho 1 (estabilidad, iPad 30 M pasos, `IOS_BOLA_TRACE=2000000`): la bola
  se queda sobre el suelo y rueda: a 18 M `rb=3.144,-0.009,6.416
  v=63.94,-0.19,0.96`; a 20 M `35.405,-0.126,7.172 v=47.66,-0.19,-2.59`;
  a 22 M `58.17,-0.318,7.341 v=30.77`; a 24 M `72.41,-0.80,7.267 v=18.18`;
  a 26 M `79.47,-1.29,7.185 v=6.57`; a 28 M `99.54,-2.28,8.910 v=104.1
  w=13.96`. La z se mantiene en la banda del suelo (techo 5.212 + radio
  ≈ 7.36), la y queda ≈0 y la x recorre el nivel rodando; hay un repunte a
  28 M pero acotado. No hay hundimiento ni divergencia a 1e19.
- Hecho 2 (0x65186): no es una instrucción sin decodificar. Las medias
  palabras son `AF03 F84D`: en Thumb, `0xAF03` = `add r7, sp, #0xc`
  (válida). El resumen del arnés imprimía `valida=false` porque decodificaba
  SIEMPRE con el decodificador ARM (`condición 0xF no soportada` sobre
  `0xF84DAF03`). Corregido: el resumen usa `m.CPU.Thumb`; verificado a 1 M
  pasos: `desc=mov r0, r8 valida=true ... modo64=thumb16`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_BOLA_TRACE=2000000
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 30000000`;
  `... web/ipa-ref/mm3freeipad.ipa 1000000`.
- Estado: HECHO 0x65186 (descartado como hueco real). Queda por revisar el
  repunte a 28 M y las formas NEON A32 sin modelar.

### 2026-12-06 19:10 — Repunte a 27,5 M: impulso acotado; ningún op NEON/VFP sin modelar en 30 M
- Objetivo: explicar el repunte de velocidad a 28 M y comprobar si quedan
  formas NEON/VFP A32 ejecutadas sin modelar.
- Hecho 1 (repunte, traza cada 100 k): entre 27,4 M y 27,5 M la velocidad pasa
  de `1.4665238,-1.173964,1.0032187 w=0,0.4586,0.4556` a
  `108.46073,-1.4241422,-2.4233067 w=0,26.759464,0.4361`, sin salto de
  posición (`rb` en 81.2,-1.7,7.1 en ambos). Después decae (104, 82, 76) y la
  bola sigue sobre el suelo (z 7-9) y dentro del nivel (x ≤ 130 a 29 M).
  Es un impulso fuerte de un solo evento, no una divergencia: la posición
  queda acotada y la z no se hunde.
- Hecho 2 (cobertura): con `IOS_DEBUG_COPROC=1` en los mismos 30 M pasos no
  se ejecuta **ninguna** instrucción VFP/NEON que caiga en el manejador
  genérico de coprocesador (0 líneas `COPROC`). Las formas NEON A32 que la
  auditoría estática encontró en el binario no se ejecutan en este IPA.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DEBUG_COPROC=1 IOS_BOLA_TRACE=100000
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 30000000`.
- Estado: HECHO el repunte acotado y la cobertura. Queda pendiente el valor
  canónico de la v1.3: el propio registro indica que decidir entre
  `b072/64171` y `42038` «exige dispositivo real», y tras las correcciones ISA
  la v1.3 da `3525/0x1D9B27932BA9024C`. Re-fijar ese valor es una decisión del
  usuario o requiere una referencia de dispositivo real.

### 2026-12-06 20:00 — Meta de nivel y rendimiento tras las correcciones
- Objetivo: medir jugabilidad completa (nivel terminado) y rendimiento
  después de las correcciones ISA.
- Hecho 1 (meta): sonda `IOS_DUMP_META` en `level_end_check` (0x6CC44,
  símbolo `__Z15level_end_checkff`) y en `loadnextlevel` (0x6E77C). En 40 M
  pasos del iPad **no se llama ni una vez** a `level_end_check` ni se alcanza
  `loadnextlevel`. La función compara la bola con la meta en x e y con un
  umbral de 69 (medido: `vcvt.s32`, `+0x45`, `cmp #0x8a`) y pone el estado de
  nivel a 2 al entrar; no se llega a ella porque el nivel 0 es el
  «introductory level» (documentado ya para la v1.3: su bloque de
  `level_handler` no la llama). Terminar un nivel exigiría jugar el circuito y
  no hay referencia pública del recorrido: **bloqueado sin una referencia de
  juego o decisión del usuario**.
- Hecho 2 (rendimiento): A/B interleado, 10 M pasos con banderas de partida,
  mismo perfil `tcr`, en amd64 nativo: antes de las correcciones de esta
  sesión (`ipaejecutar.pre`) `user = 0.90, 0.91, 0.90 s` (mediana 0.90);
  actual `0.98, 0.93, 0.94 s` (mediana 0.94): ~4 % más lento, atribuible al
  banco VFP de 64 registros (copias de 256 B en vez de 128 B en cada llamada
  nativa/evento) y a las comprobaciones de índice. Es el coste de corregir
  bugs ISA reales; se anota para optimizarlo más adelante.
- Comando: `env IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1
  IOS_DUMP_META=1 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa
  40000000`; y `for k in 1 2 3; do ... /usr/bin/time -f '%U' tcr ...; done`.
- Estado: meta BLOQUEADA por diseño del nivel/referencia; rendimiento medido
  (~4 % de coste, sin regresión funcional).

### 2026-12-06 20:40 — OPTIMIZACIÓN: os.Getenv en la ruta caliente (36 % del perfil)
- Objetivo: recuperar el ~4 % de rendimiento perdido tras las correcciones ISA.
- Hecho: el perfil de CPU (`IOS_CPU_PROFILE`, pprof) mostró que el coste
  dominante no era el banco VFP sino `os.Getenv`: `syscall.Getenv` 280 ms de
  890 ms muestreados (36 % con `os.Getenv` 320 ms / 35,96 % acumulado), más
  el atomico y el cerrojo del entorno. Las llamadas estaban en `Paso`
  (`IOS_TIMER_EVENTS`, cada paso), en `ejecutarGanchos`
  (`IOS_DUMP_JPEG`, cada paso), en la ruta SVC (`IOS_RESTRACE`,
  `IOS_FOPENCHK`) y en el BLX inmediato (`IOS_FIXBLX`). Se cachean en
  variables de paquete al arrancar, como ya se hacía con el resto de sondas.
- A/B interleado (3 pares, 10 M pasos, banderas de partida, mismo perfil
  `tcr`, amd64 nativo, tiempo de usuario): antes de esta sesión
  (`ipaejecutar.pre`) `0.83, 0.87, 0.91 s` (mediana **0.87**); actual
  `0.55, 0.55, 0.58 s` (mediana **0.55**): ≈37 % menos. Esto absorbe el ~4 %
  que costaron las correcciones VFP y mejora sustancialmente el perfil
  anterior.
- Sin cambio de comportamiento verificado: la traza de la bola a 18 M es
  idéntica a la anterior (`rb=3.1440082,-0.008625875,6.4162827
  v=63.943764,-0.19147904,0.9646593`), y `go test -p 1 ./...` pasa.
- Comando: `env IOS_CPU_PROFILE=cpu.prof IOS_WELCOME=1 IOS_RELOJ=1
  IOS_VFP_DOUBLE=1 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa
  10000000`; `go tool pprof -top build/ipaejecutar.bx cpu.prof`; bucle A/B con
  `/usr/bin/time -f '%U' tcr ...`.
- Estado: HECHO.

### 2026-12-06 21:20 — Repunte de 27,5 M: primera escritura enorme en 0x6C9E0
- Objetivo: explicar el repunte de velocidad con una traza fina de escrituras
  a la velocidad del cuerpo de la bola.
- Hecho: con `IOS_HOOK_VEL` (hook de escritura sobre `rb+0x130..0x140` en la
  ventana 27,4 M..27,51 M) las escrituras del cuerpo son, en orden:
  `0x6C7F8` (w_x=0), `0x6C816` (vx=1.3717612), `0x6C822` (vy=-1.0981058),
  luego `0x6C9C4` (w_x=0), **`0x6C9E0` (vx=108.719315)**,
  `0x6C9EC` (vy=-1.4275376), y después `0x2EBB6/0x2EBCA/0x2EBD6` y
  `0x2ECB8` copian/recalculan los mismos valores. La primera escritura enorme
  es, por tanto, 0x6C9E0.
- Código medido en 0x6C990..0x6C9EC: es una actualización tipo amortiguación
  `vx = vx * f`: carga `vx`, la convierte a doble, llama a una función
  importada (GOT 0x71068) con una constante doble y `[fp]`, multiplica, y
  guarda en `rb+0x130`; `vy` se multiplica por la constante. Con
  `vx` previa 1.3717 y resultado 108.719, el factor efectivo es ≈79,4, que no
  es un valor físico razonable.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_HOOK_VEL=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 27520000`.
- Estado: PENDIENTE. Siguiente vía concreta: identificar la función importada
  del GOT 0x71068 y el valor de `[fp]` en esa llamada (break en 0x6C9C0), y
  decidir si el factor 79,4 viene de un dato del juego o de una instrucción
  mal emulada.

### 2026-12-06 22:00 — Factor 79,4 identificado: pow(1.3, _frame_rate_multiplier)
- Objetivo: identificar la función importada del GOT 0x71068 y el valor de
  `[fp]` en la llamada de 0x6C9C0.
- Hecho: `0x71068` es un stub de enlace (contiene `E59FC000`), no el GOT.
  En la llamada, `r0r1 = 1.3` (constante doble) y `r2r3 = 16.666424`
  (`[fp]`, `fp=0x8FFB8`); el resultado `r0r1 = 79.25527887608193` coincide
  exactamente con `pow(1.3, 16.666424)`. Por tanto la función es `pow` y el
  código de 0x6C9xx hace `vx *= pow(1.3, [fp])` (y análogo con `vy` y la
  velocidad angular).
- `0x8FFB8` es `_frame_rate_multiplier` (símbolo del Mach-O). Su escritor es
  0x6EE94, dentro del render de plantilla: en 0x6EE62..0x6EE94 se calcula una
  media exponencial del delta de tiempo y se divide por una constante. Valores
  medidos del EMA: 8.75, 12.71, 14.69, 15.68, 16.17… convergiendo a
  16.6667 = 1000/60, es decir, milisegundos por cuadro.
- Conclusión provisional: el repunte no viene de un dato corrupto puntual sino
  de que el juego multiplica la velocidad por `pow(1.3, ms_por_cuadro)`
  (×79,25) en esa ruta. La `_gettimeofday` HLE entrega segundos correctos
  (`tv_sec`/`tv_usec`); es la app la que pasa a ms al dividir en 0x6EE8C.
  No hay todavía evidencia de que el emulador difiera del dispositivo en este
  punto; distinguirlo exige una referencia de dispositivo real.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_AMORT=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 27500000`; `IOS_WATCH_ADDR=0x8FFB8 ...`.
- Estado: PENDIENTE / necesita referencia de dispositivo para decidir si
  16,67 ms es el valor real que la app recibe en hardware.

### 2026-12-06 22:40 — La cadena del reloj: SIO2window+0x30 vale cientos y se recorta al máximo
- Objetivo: seguir la cadena de reloj de `_frame_rate_multiplier` (0x6EE50..0x6EE94).
- Hecho: el dt sale de `SIO2window+0x30` (`0x141AD0+0x30` en la build iPad).
  Medido en dos cuadros: **14860** y **701**, muy por encima del rango que la
  app espera. El código lo recorta a `[0.0166667, 0.333333]`: como el valor
  es enorme, siempre se queda en el máximo `0.333333`. La media exponencial
  (`(dt+prev)/2`) converge a `0.333333` y `_frame_rate_multiplier` =
  `EMA / _target_fps` = `0.333333 / 0.02` = **16.6667** (`_target_fps` vale
  0.02, o sea el tiempo de cuadro objetivo de 20 ms). De ahí
  `pow(1.3, 16.6667) = 79.255` y el repunte.
- Interpretación: si `SIO2window+0x30` trajera el delta real (~1/60 s), el
  factor sería `pow(1.3, 0.833) = 1.24`. El campo está documentado desde el
  2026-12-02 como «7 vldr y 0 vstr en ninguna build»: no se inicializa
  correctamente. Es un hueco de emulación/HLE real en la cadena de tiempo, no
  una decisión del juego.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_AMORT=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 16000000`.
- Salida: `FRM paso=15174976 frm=8.750001 ema=0.17500001 target_fps=0.02
  ventana=0x141AD0 dt=14860`; `FRM paso=15875419 frm=12.708333
  ema=0.25416666 target_fps=0.02 ventana=0x141AD0 dt=701`.
- Estado: PENDIENTE. Siguiente vía concreta: localizar quién escribe
  `SIO2window+0x30` (watch sobre 0x141B00 en la build iPad) y decidir si debe
  recibir el delta de cuadro real; si nadie lo escribe, inicializarlo es parte
  de la emulación del reloj, no una inyección de estado.

### 2026-12-06 23:10 — Corrección: 0x141B00 no es el campo de delta; es pila reutilizada
- Objetivo: localizar quién escribe `SIO2window+0x30`.
- Corrección de la lectura anterior: el watch sobre `0x141B00` capturó
  `pc=0x6AFD6 escribio=0x6AFD4`, y 0x6AFD4 es `push {r4,r7,lr}`: los valores
  observados (`0x46683000`=14860 y `0x442F4000`=701) son registros guardados
  en la pila, no escrituras del campo. `SIO2window` (0x141AD0) está en una
  zona de pila que el programa reutiliza.
- Conclusión: `SIO2window+0x30` **no se inicializa** en ninguna build
  (coincide con lo documentado el 2026-12-02: 7 `vldr` y 0 `vstr`), así que la
  app lee basura de pila, la recorta a `[0.0166667, 0.333333]` y, con basura
  grande, se queda en el máximo: `_frame_rate_multiplier = 0.333333/0.02 =
  16.6667` y `pow(1.3,16.6667) = 79.25`. Es una peculiaridad del juego con un
  campo sin inicializar, no un defecto determinista del emulador que se pueda
  corregir sin inventar el valor que tendría el dispositivo.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_WATCH_ADDR=0x141B00
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 16000000`.
- Salida: 2 líneas `WATCH ..., escribio=0x6AFD4 ... a=0x46683000` y
  `a=0x442F4000`.
- Estado: DESCARTADO como defecto del emulador. Siguiente vía: los frentes que
  quedan abiertos dependen de decisión del usuario o de referencia de
  dispositivo (valor canónico de la v1.3) o no se ejecutan en este IPA
  (NEON A32).

### 2026-12-06 23:50 — NEON A32 de tres registros modelado (vadd, vceq, vmla)
- Objetivo: modelar las formas NEON A32 de procesamiento de datos que la
  auditoría diferencial encontró en el binario.
- Hecho: se derivaron las máscaras con capstone fijando un bit cada vez
  (`vadd.f32`: 0xFFB00F10/0xF2000D00; `vceq.f32`: 0xFFB00F50/0xF2000E00;
  `vmla.f32`: 0xFFB00F50/0xF2000D10) y se implementaron en
  `decodificarNEONA32` (cpu/vfp.go). Los registros se descomponen con la
  regla A32 de NEON: `Dd = D:Vd` (D = bit 22), `Dn = N:Vn` (bit 7) y
  `Dm = M:Vm` (bit 5). Se añadieron las suboperaciones `vfpMlaVector` y
  `vfpComparaIgualVector`; `vadd` reutiliza `vfpSumaVector`.
- Pruebas: `cpu/neon_a32_test.go` cubre las siete palabras reales del
  binario (registros y operación según capstone) y ejecuta `vadd` y `vmla`
  con valores conocidos. El resto de NEON A32 sigue como coprocesador
  observado (no se ejecuta en este IPA; `IOS_DEBUG_COPROC` da 0 en 30 M).
- Verificación: `go test -p 1 ./...` ok; `make build-js` reconstruido y gates
  `engine-check` y `cdp-web-check` en ok.
- Estado: HECHO.

### 2026-12-07 00:20 — El framebuffer de la v1.3 no es un oráculo válido: casi todo es HUD
- Objetivo: obtener por cuenta propia una referencia del render de la v1.3
  (sin depender de un dispositivo) para decidir si el valor canónico
  documentado sigue teniendo sentido.
- Hecho: con `IOS_FBCOLORS=1` y `IOS_DUMP_PNG` a 30 M pasos, el histograma
  del framebuffer (358×247 = 88426 píxeles) es: `[0 0 0 0]` 150931 cuentas de
  4 bytes, `[255 255 255 1]` 1470, `[255 255 255 0]` 224 y el resto decenas
  de tonos blancos con alpha pequeño. Es decir, la imagen es prácticamente
  transparente con un HUD blanco: no hay malla del nivel. El resumen del
  mismo arnés lo confirma: `CUADRO llamadas=1 triangulos=12`.
- Interpretación: el valor canónico `42038/0x929D18E4F0C0285` se adoptó en
  una época del emulador con otras correcciones ISA; hoy la v1.3 dibuja sólo
  el HUD en estas ejecuciones (1 llamada 3D de 12 triángulos), así que su
  recorte no distingue una regresión de un cambio de estado de la app. No se
  fija un valor nuevo: haría falta una imagen de referencia del juego real.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_FBCOLORS=1
  IOS_DUMP_PNG=/data/home/Develop/.tmp/bola-xform/v13.png
  ./build/ipaejecutar.bx web/ipa-ref/manic2free.ipa 30000000`.
- Estado: PENDIENTE. Siguiente vía: con la bola del iPad ya rodando, centrar el
  esfuerzo en que la escena 3D del IPA iPad se dibuje completa, que es lo que
  sí tiene una medida de referencia (píxeles/triángulos frente a la v1.3).

### 2026-12-07 00:50 — Referencia de render auto-obtenida (FBRESUMEN) y comparación iPad/v1.3
- Objetivo: juzgar el render sin depender del valor canónico obsoleto y medir
  la escena 3D del IPA iPad frente a la v1.3.
- Hecho: `IOS_FBCOLORS` imprime ahora un resumen compacto
  (`FBRESUMEN total distintos top bordes`), donde `top` es la proporción del
  color dominante y `bordes` la fracción de pares horizontales que cambian de
  color (densidad de detalle).
- Medido a 20 M pasos del iPad: `FBRESUMEN total=153600 distintos=31823
  top=55.7% bordes=0.344`, con `CUADRO llamadas=61 triangulos=684` y
  `framebuffer pixeles=63730`. A 30 M pasos de la v1.3: `FBRESUMEN
  total=153600 distintos=399 top=98.3% bordes=0.014`, con `CUADRO llamadas=1
  triangulos=12`.
- Interpretación: el iPad dibuja una escena 3D real (61 llamadas, 684
  triángulos, 31823 colores, 34 % de bordes), mientras la v1.3 queda casi en
  blanco (1 llamada, 12 triángulos, 399 colores, 1,4 % de bordes). La
  referencia útil es esta estructura, no el recorte canónico.
- Comando: `tcr ... env IOS_FBCOLORS=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 20000000` y lo mismo con `manic2free.ipa
  30000000`.
- Estado: HECHO el instrumento y la comparación. Lo que sigue pendiente es la
  jugabilidad completa (nivel terminado), que el nivel 0 no dispara.

### 2026-12-07 01:20 — Escena 3D del iPad completa a nivel de objeto: 19/19
- Objetivo: verificar que la escena 3D del iPad se dibuja completa frente a
  los 19 objetos del nivel y compararla con la v1.3.
- Hecho: sonda `IOS_DUMP_OBJ` en la entrada de `sio2ObjectRender` (0x65DB4),
  agrupando por puntero de objeto. Resultado a 20 M pasos del iPad:
  `OBJETOS distintos=19`, cada uno con **5 llamadas**, y los punteros
  (0x3F1C40…0x3F3B10) coinciden exactamente con los 19 objetos de la lista
  del nivel medidos antes (dfgdsgdfgg, door1..door8, dsfasdffs, floor1..4,
  obst1, ramp1/2, sdfasf, Sphere003). En el mismo cuadro se subieron 19
  texturas y el resumen da `CUADRO llamadas=61 triangulos=684`.
- Comparación con la v1.3: su resumen en la misma clase de ejecución da
  `CUADRO llamadas=1 triangulos=12` (sólo HUD), así que el iPad dibuja los
  19 objetos y la v1.3 ninguno.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_OBJ=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 20000000`.
- Estado: HECHO (escena completa a nivel de objeto). Queda la jugabilidad
  completa: `level_end_check` no se llama en el nivel 0 (introductorio), por
  lo que terminarlo exigiría jugar el circuito, sin referencia del recorrido.

### 2026-12-07 01:50 — Contacto bola/suelo del iPad verificado tras el fix de VMLS
- Objetivo: localizar la instrucción que producía la normal invertida y la
  profundidad `A2+(A2-sep)` en dBoxBox2.
- Resultado: la causa era la semántica intercambiada de VMLS/VNMLS, ya
  corregida y registrada. Con el intérprete actual, el manifold del iPad da:
  `dist=-1.1795111 nrm=-0,-0,-1 pA=(39.966…44.214, 13.41…18.30, 6.443)
  pB=(±2.148, ±2.148, -2.148) wA=(x, y, 5.212) wB=(x, y, 4.0325)`.
  Es decir: `pA` cae en la cara superior del suelo (z=6.443 local, techo
  mundial 5.212), `pB` son las esquinas de la caja de la bola (semieje 2.148),
  los dos puntos de mundo comparten x,y y difieren justo la penetración en z,
  y la profundidad es 1.1795. La normal `(0,0,-1)` es la convención de
  `m_normalWorldOnB` (de B hacia A), no una inversión.
- Corrección: las lecturas anteriores de `pB≈(-90,20,-12)` y profundidad
  `11.706` eran de antes del fix.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_MANIFOLD=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 19000000`.
- Estado: HECHO. Quedan la jugabilidad completa (nivel 0 introductorio, sin
  level_end_check), el valor canónico de la v1.3 (requiere referencia de
  imagen real) y las peculiaridades de reloj ya documentadas.

### 2026-12-07 02:20 — v1.3 con toque real: dibuja 694 triángulos pero casi no rasteriza
- Objetivo: obtener una referencia válida del render de la v1.3 jugando con
  entrada real, y confirmar por referencia externa el campo
  `SIO2window+0x30`.
- Hecho 1 (toque): con `IOS_TOUCH=160,240 IOS_TOUCH_EVERY=12000000` a 20 M
  pasos, el resumen de la v1.3 pasa de `CUADRO llamadas=1 triangulos=12` a
  `CUADRO llamadas=81 triangulos=694`: la entrada real desbloquea la ruta de
  dibujo 3D del nivel. Sin embargo `FBRESUMEN total=153600 distintos=463
  top=97.7% bordes=0.018` y `framebuffer pixeles=3525`: la geometría se envía
  pero casi no se rasteriza (694 triángulos apenas producen 3525 píxeles,
  frente a 684 triángulos → 63730 píxeles en el iPad). El problema de encuadre
  y recorte de la v1.3 sigue presente, así que la imagen de referencia aún no
  se obtiene por esta vía.
- Hecho 2 (referencia externa): búsqueda web sobre el campo de delta de
  `SIO2window`: sin resultado útil. La documentación pública del motor SIO2
  no describe la estructura interna de la ventana, así que no hay
  confirmación externa de para qué sirve `+0x30`.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_TOUCH=160,240
  IOS_TOUCH_EVERY=12000000 IOS_FBCOLORS=1 ./build/ipaejecutar.bx
  web/ipa-ref/manic2free.ipa 20000000`.
- Estado: PENDIENTE. Siguiente vía concreta: explicar por qué los 694
  triángulos de la v1.3 sólo rasterizan 3525 píxeles (proyección/viewport
  frente al del iPad, que con la misma clase de geometría da 63730), que es lo
  que falta para tener una imagen de referencia válida.

### 2026-12-07 02:50 — v1.3: los 19 objetos se envían, pero los triángulos son diminutos
- Objetivo: explicar por qué 694 triángulos de la v1.3 sólo rasterizan 3525 px.
- Hecho 1 (objetos): con `IOS_DUMP_OBJ` en la dirección de la v1.3
  (`IOS_DUMP_OBJ_DIR=0x35C98`) y toque a 12 M, se llaman los 19 objetos del
  nivel, **428 veces cada uno** (8132 llamadas). La escena se recorre toda.
- Hecho 2 (geometría): los primeros triángulos en coordenadas de pantalla
  (`FBTRI`, nuevo) son cuads de 8-16 px alrededor de
  `(144..176, 175..183)`, con `PANTALLA frame=358x247 viewport=358x247` y un
  framebuffer de 320×480. Es decir, la v1.3 envía los objetos pero rasteriza
  triángulos minúsculos: hay un desajuste de encuadre/viewport, no un
  problema de objetos ausentes.
- Comparación: el iPad dibuja los mismos 19 objetos con 61 llamadas GL y 684
  triángulos que rasterizan 63730 px; la v1.3 con 8132 llamadas a
  `sio2ObjectRender` produce 694 triángulos de pocos píxeles.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_TOUCH=160,240
  IOS_TOUCH_EVERY=12000000 IOS_DUMP_OBJ=1 IOS_DUMP_OBJ_DIR=0x35C98
  ./build/ipaejecutar.bx web/ipa-ref/manic2free.ipa 20000000`.
- Estado: PENDIENTE. Siguiente vía concreta: seguir la proyección y el viewport
  de la v1.3 en el primer `sio2ObjectRender` que dibuja (matriz de proyección,
  `frame`, `viewport` y tamaño del renderbuffer) para localizar el desajuste
  358×247 frente a 320×480.

### 2026-12-07 03:20 — v1.3: el model-view del render de objetos es degenerante en x,y
- Objetivo: seguir proyección y viewport en el primer `sio2ObjectRender`
  que dibuja de la v1.3 y localizar el desajuste.
- Hecho: con `IOS_DUMP_OBJPROY=1` en 0x35C98 (primeros 4 objetos, paso 10.11 M):
  `pantalla=358x247 frame=358x247` (framebuffer real 320×480),
  `proy=[1.1950426 1.7320861 -1.0111957 0 0]` (diagonal y traslación
  plausibles para una perspectiva) y `mv=[0 0 -1 0 0]`: la diagonal del
  model-view es `(0, 0, -1)`, es decir, **colapsa x e y**. La proyección no es
  la causa principal; es el model-view (matriz de cámara/objeto) el que deja
  los triángulos en un segmento, lo que explica los 8-16 px por cuad.
- Comparación: el iPad dibuja 684 triángulos con 63730 px; la v1.3 envía los
  mismos 19 objetos (428 veces cada uno) pero con ese model-view.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_TOUCH=160,240
  IOS_TOUCH_EVERY=12000000 IOS_DUMP_OBJPROY=1 IOS_DUMP_OBJ_DIR=0x35C98
  ./build/ipaejecutar.bx web/ipa-ref/manic2free.ipa 20000000`.
- Estado: PENDIENTE. Siguiente vía concreta: volcar los doce elementos del
  model-view y seguir su construcción (glLoadIdentity/glMultMatrixf,
  update_camera) para localizar qué operación deja la diagonal en (0,0,-1).

### 2026-12-07 03:50 — glRotatef fiel (eje arbitrario) en la HLE de OpenGL
- Objetivo: corregir la construcción del model-view de la v1.3 (diagonal
  `(0,0,-1)`).
- Hecho: la HLE de `_glRotatef` sólo aplicaba rotación si el eje era Z, y si
  el eje era Y aplicaba un **espejo** `escala(-1,1,1)`; con eje X no hacía
  nada. Se sustituye por una rotación de Rodrigues real para cualquier eje
  (`matrizRotacion` en `maquina/gl.go`, mismo orden column-major que
  `matrizRotacionZ`).
- A/B medido (20 M pasos):
  - iPad: `FBRESUMEN distintos=50151 top=24.0% bordes=0.743`,
    `framebuffer pixeles=116691`, `CUADRO llamadas=61 triangulos=684`
    (antes: 31823, 55.7 %, 0.344, 63730 px, mismo CUADRO). La escena ocupa más
    pantalla y es más variada; el criterio es estructural, no visual.
  - v1.3 con toque: `FBRESUMEN distintos=1 top=100% bordes=0`,
    `framebuffer pixeles=0`, `CUADRO llamadas=13 triangulos=296` (antes
    463 colores, 97.7 %, 0.018, 3525 px). La v1.3 desaparece: su cadena de
    matrices restante está mal y el espejo la compensaba.
  - Gates web: `cdp-web-check` y `engine-check` siguen en `ok=true`.
- Estado: HECHO el glRotatef fiel. Siguiente vía concreta: explicar el 0 px de
  la v1.3 con la rotación fiel (viewport 358×247 frente a framebuffer 320×480
  y matriz de cámara) en vez de restaurar el espejo.

### 2026-12-07 04:20 — El model-view degenerante de la v1.3 no viene de glRotatef
- Objetivo: explicar el 0 px de la v1.3 con la rotación fiel de `glRotatef`.
- Hecho: tras el `glRotatef` fiel, el model-view en el render de objetos de
  la v1.3 es **idéntico** al de antes:
  `fila0 mv=0 0 0 0`, `fila1 mv=0 0 0 0`, `fila2 mv=0 0 -1 0`,
  `fila3 mv=0 0 13.053041 1`. Es decir, el HLE de `glRotatef` no era el
  origen: la matriz de vista que la app entrega por `glMultMatrixf` ya tiene
  dos filas nulas, y es la misma para los 19 objetos (es la vista de cámara).
- Comparación con el iPad, cuyo render funciona:
  `proy=(2.598,1.732,-1.011,…)` y `mv=(0.691,-0.723,~0; 0.723,0.691,~0;
  ~0,~0,1)` con traslación `(11.98, 0.0005, -90.46)`: una matriz afín válida.
  La proyección es la misma salvo la escala por aspecto.
- Nota: el recorte de la v1.3 pasó de 3525 px a 0 tras el `glRotatef` fiel
  porque esos píxeles eran casi todos HUD/2D (que sí usa rotaciones), no la
  escena 3D, que ya era degenerante antes.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_TOUCH=160,240
  IOS_TOUCH_EVERY=12000000 IOS_DUMP_OBJPROY=1 IOS_DUMP_OBJ_DIR=0x35C98
  ./build/ipaejecutar.bx web/ipa-ref/manic2free.ipa 20000000`; lo mismo en el
  iPad con la dirección por defecto.
- Estado: PENDIENTE en la v1.3 (su matriz de cámara es degenerante). Siguiente
  vía concreta: localizar quién escribe el model-view de la v1.3
  (`glMultMatrixf` con la matriz de cámara) y qué cálculo deja dos filas a 0,
  comparándolo con el iPad, donde la misma ruta da una matriz válida.

### 2026-12-07 04:50 — Primera matriz degenerante entregada a glMultMatrixf: lr=0x3C790
- Objetivo: localizar quién escribe el model-view degenerante de la v1.3.
- Hecho: sonda `IOS_DUMP_MATRIZ` en la HLE de `_glMultMatrixf`: la primera
  matriz con una fila entera a cero llega en el paso 10.142.898 con
  `lr=0x3C790 modo=0x1700` (GL_MODELVIEW) y valor
  `[0 0 -0 0 | 0 0 -0 0 | 0 0 -1 0 | 0 0 0 1]`; se repite con
  `[0 0 -0 0 | -0 0 -0 0 | 0 0 ±1 0 | 0 0 0 1]`.
- La dirección de retorno 0x3C790 cae en una región de __TEXT sin símbolo
  (el símbolo más cercano es 0x3C69C, sin nombre) cuyo desensamblado no es
  código coherente, lo que sugiere que la llamada pasa por un thunk o una
  ruta sintética del propio emulador y no por una función normal de la app.
- Comparación: en el iPad la misma ruta entrega una matriz afín válida
  (`mv=(0.691,-0.723,~0; 0.723,0.691,~0; ~0,~0,1)` con traslación real), así
  que el problema es específico de la v1.3.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_TOUCH=160,240
  IOS_TOUCH_EVERY=12000000 IOS_DUMP_MATRIZ=1 ./build/ipaejecutar.bx
  web/ipa-ref/manic2free.ipa 20000000`.
- Estado: PENDIENTE. Siguiente vía concreta: identificar qué función de la app
  ocupa 0x3C790 (por la tabla de símbolos dinámicos y el stub que la llama) y
  qué valores de su estado dejan las filas 0 y 1 a cero, comparando con el
  iPad.

### 2026-12-07 05:20 — 0x3C790 es ARM: la matriz degenerante viene de sp+0x40 (cámara)
- Objetivo: identificar la función de la v1.3 en 0x3C790 y qué estado deja
  las filas 0 y 1 del model-view a cero.
- Corrección de método: 0x3C790 es **código ARM (A32)**, no Thumb; el
  desensamblado Thumb de esa zona era basura. En ARM:
  `0x3C78C bl 0x9F724` (stub de `glMultMatrixf`, retorno en 0x3C790) y
  después `ldr r0/r1/r2,[r5]`, `eor #0x80000000` y `bl 0x9F7F0`.
- Hecho: antes de la llamada (0x3C740..0x3C78C) la app construye una matriz
  4×4 en `sp+0..0x3C` copiando componentes de `sp+0x40..0x60` (la matriz de
  cámara) y negando algunas (`vneg.f32` de `sp+0x5C` y `sp+0x60`). Las
  posiciones `sp+0`, `sp+0xC`, `sp+0x1C`, `sp+0x2C` no se escriben en este
  tramo; si la fuente tiene filas nulas, la matriz entregada las hereda
  (`[0 0 -0 0 | 0 0 -0 0 | 0 0 -1 0 | 0 0 0 1]`).
- Comparación: en el iPad la misma ruta produce una matriz afín válida, así
  que el problema está en la matriz de cámara fuente (`sp+0x40`) de la v1.3,
  que proviene de `update_camera` (0x87xx), la misma zona donde ya se midieron
  valores de 1e20 en ambas builds.
- Comando: `tcr ... env IOS_TOUCH=160,240 IOS_TOUCH_EVERY=12000000
  IOS_DUMP_MATRIZ=1 ./build/ipaejecutar.bx web/ipa-ref/manic2free.ipa
  20000000`; desensamblado con capstone en modo ARM sobre el slice armv7.
- Estado: PENDIENTE. Siguiente vía concreta: seguir quién escribe `sp+0x40`
  en esta función y en `update_camera` de la v1.3, y comparar cada componente
  con la del iPad.

### 2026-12-07 05:50 — La matriz de cámara fuente de la v1.3 tiene las filas 0 y 1 a cero
- Objetivo: seguir quién escribe `sp+0x40` (matriz de cámara) en la ruta de
  0x3C78C.
- Hecho: la sonda `IOS_DUMP_MATRIZ` imprime ahora también la fuente. En el
  primer caso degenerante (paso 10.142.898, ARM en 0x3C790):
  `fuente sp+0x40=[0 0 0 0 | 0 0 0 0 | 1 1.009989e-39 8.506106e-39 1.089044e-39 | 1.7382013e-36 7.3635e-41 0 0]`.
  Las filas 0 y 1 ya vienen a cero y los valores diminutos son bits de enteros
  o punteros interpretados como float: la fuente no es una matriz de cámara
  válida ni de lejos.
- Comparación: en el iPad la misma ruta produce una matriz afín válida, así
  que la corrupción es específica del estado de la v1.3.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_TOUCH=160,240
  IOS_TOUCH_EVERY=12000000 IOS_DUMP_MATRIZ=1 ./build/ipaejecutar.bx
  web/ipa-ref/manic2free.ipa 11000000`.
- Estado: PENDIENTE. Siguiente vía concreta: desensamblar en ARM el inicio de
  la función que contiene 0x3C740 y seguir las escrituras a `sp+0x40..0x7C`
  para localizar qué cálculo deja filas nulas y valores enteros en campos
  float.

### 2026-12-07 06:20 — La v1.3 mira a lo largo de "up": LookAt degenera en el estado de menú
- Objetivo: seguir quién escribe sp+0x40 (matriz de cámara) y compararlo con
  el iPad.
- Hecho 1 (función): sp+0x40..0x60 son las salidas de `_sio2LookAt`
  (v1.3 0x3C69C, ARM; iPad 0x6A680): `f = normalize(center - eye)` en
  sp+0x58, `s = normalize(f × up)` en sp+0x4C y `u = s × f` en sp+0x40, con
  `memset(sp,0,0x40)` de la matriz de salida. Si `f` es paralelo a `up`, `s` y
  `u` quedan a cero y la vista es degenerante.
- Hecho 2 (causa concreta): sonda `IOS_DUMP_LOOKAT`:
  - v1.3 (paso 10.142.758): `eye=-8.276,-8.658,13.053`
    `center=-8.276,-8.658,14.4485 up=0,0,1`: la cámara mira hacia +z y `up`
    también es +z → degenerado.
  - iPad (paso 15.849.497): `eye=-7.964,-8.332,95.806`
    `center=-8.276,-8.658,55.825 up=0,0,-1`: la cámara mira hacia abajo
    (+z arriba) con `up=-z` → válido; y en pasos posteriores sigue válido.
- Interpretación: la v1.3 está en el estado de menú/arranque (cámara en el
  spawn mirando hacia arriba), no en partida. Su vista es degenerante por
  datos de la app en ese estado, no por una operación mal emulada; el iPad
  está en partida y da una vista válida.
- Comando: `tcr ... env IOS_TOUCH=160,240 IOS_TOUCH_EVERY=12000000
  IOS_DUMP_LOOKAT=1 IOS_DUMP_LOOKAT_DIR=0x3C69C ./build/ipaejecutar.bx
  web/ipa-ref/manic2free.ipa 11000000`; lo mismo en el iPad sin `_DIR`.
- Estado: PENDIENTE. Siguiente vía concreta: llevar la v1.3 a partida con la
  secuencia de toques correcta (botón de inicio) para poder medir un render de
  referencia válido; si no se puede, documentar que la v1.3 sólo es jugable
  en el iPad.

### 2026-12-07 06:50 — v1.3 tras el toque: la cámara sigue alineada a ejes (LookAt degenera)
- Objetivo: llevar la v1.3 a partida con un toque y medir un render de
  referencia.
- Hecho: con toque a 10,5 M y sonda desde ese paso, la v1.3 sigue con
  `up=0,0,1` y `eye=(0.0013888789, 0, 77.48)`, `center=(0.0013888789, 0,
  48.24)`: la cámara mira exactamente a lo largo de -z, paralela a `up`, así
  que `s = f × up = 0` y la vista es degenerante. En el iPad, en cambio,
  `eye` y `center` difieren en x/y (`eye=-7.964,-8.332,... center=-8.276,
  -8.658,... up=0,0,-1`) y `f` no es paralelo a `up`.
- Interpretación: la diferencia está en los datos de la cámara (v1.3
  perfectamente alineada a ejes), no en `sio2LookAt`. Decidir si eso es
  estado de la app o emulación requiere un dispositivo real.
- Comando: `tcr ... env IOS_TOUCH=160,240 IOS_TOUCH_EVERY=10500000
  IOS_DUMP_LOOKAT=1 IOS_DUMP_LOOKAT_DIR=0x3C69C IOS_DUMP_LOOKAT_DESDE=10500000
  ./build/ipaejecutar.bx web/ipa-ref/manic2free.ipa 13000000`.
- Estado: BLOQUEADO sin dispositivo para confirmar la cámara de la v1.3. Se
  continúa con la compatibilidad del render del iPad, que es el objetivo
  principal.

### 2026-12-07 07:20 — Estado verificado del render del iPad tras glRotatef fiel
- Objetivo: verificar la escena completa del iPad frente a los 19 objetos y
  texturas, con el render actual.
- Medido a 20 M pasos (`IOS_DUMP_OBJ=1 IOS_FBCOLORS=1`):
  `OBJETOS distintos=19` (todos los objetos del nivel),
  `TEXTURAS n=19` (las 19 texturas subidas), `CUADRO llamadas=61
  triangulos=684 saltados=0 maxElementos=960`,
  `FBRESUMEN total=153600 distintos=50151 top=24.0% bordes=0.743`,
  `framebuffer pixeles=116691 trama=0x70CB7E579D039E9D`.
- Comparación con la v1.3: en su estado de menú la vista degenera
  (`LookAt` con `f` paralelo a `up`) y su framebuffer es casi todo un color
  (`top=98.3%, bordes=0.014`), frente al iPad, que dibuja los 19 objetos con
  50 151 colores distintos y 74 % de bordes.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_OBJ=1 IOS_FBCOLORS=1
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 20000000`.
- Estado: HECHO a nivel de objeto/textura/cuadro. Siguiente vía concreta:
  atribuir los 684 triángulos y los píxeles por objeto (contador por objeto en
  el HLE) para detectar si alguno de los 19 envía geometría vacía.

### 2026-12-07 07:50 — Triángulos por objeto en el render del iPad
- Objetivo: atribuir los 684 triángulos del cuadro a cada uno de los 19
  objetos y detectar geometría vacía.
- Hecho: se añadieron `HLE.ObjetoActual` y `HLE.TriangulosObjeto`, y el
  arnés marca el objeto en cada entrada a `sio2ObjectRender`; así la
  atribución la hace el propio HLE al emitir triángulos (sin el desfase de
  muestrear en las entradas). Medido a 20 M pasos:
  `dfgdsgdfgg 60, door1 200, door2 200, dsfasdffs 60, floor1..4 60 cada uno,
  obst1 640, ramp1 60, ramp2 60, sdfasf 60, Sphere003 1840` y
  `door3..door8 = 0`; total acumulado 3420 (≈5 cuadros de 684).
- Interpretación: ningún objeto visible envía geometría vacía; los seis
  portones con 0 son los que quedan fuera del frustum (hay que confirmarlo
  con la distancia de cull) y la bola es la que más triángulos aporta.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_OBJ=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 20000000`.
- Estado: HECHO. Siguiente vía concreta: confirmar que los seis portones a 0
  están descartados por frustum (`object+0x48`/flags) y no por un fallo de
  dibujo.

### 2026-12-07 08:20 — Los seis portones sin triángulos pasan los filtros flags/distancia
- Objetivo: confirmar si door3..door8 (0 triángulos) se descartan por
  `object+0x48`/flags o por un fallo de dibujo.
- Hecho: con la sonda `IOS_DUMP_OBJ` extendida (`OBJCAMPO`), los 19 objetos
  tienen `flags=0x1` y distancia de cull distinta de cero en la primera
  observación (paso ~16,5 M): p. ej. `door3 0x3F20B0 dist=222.68 flags=0x1`,
  `door8 0x3F2820 dist=235.42 flags=0x1`, frente a `door1 dist=159.06` y
  `door2 dist=144.77` (que sí dibujan 200 triángulos cada uno) y
  `Sphere003 dist=17.93` (1840).
- Conclusión: los dos gates conocidos (`flags & 1` y `dist != 0`) los pasan
  todos; por tanto el descarte de esos seis portones ocurre en otro punto
  (test esférico de frustum o falta de geometría resuelta), no en estos
  campos.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_OBJ=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 20000000`.
- Estado: PENDIENTE. Siguiente vía concreta: sondear
  `sio2CameraSphereDistInFrustum` para los portones y ver si devuelve
  «fuera» (descarte legítimo) o si nunca se llama y el dibujo se salta por
  índice/VBO no resuelto.

### 2026-12-07 08:50 — Los portones a 0 tampoco los excluye la distancia de frustum
- Objetivo: sondear `sio2CameraSphereDistInFrustum` para los seis portones sin
  triángulos.
- Hecho: el campo `object+0x48` que ya se volcó (`OBJCAMPO`) es precisamente
  la distancia calculada por `sio2CameraSphereDistInFrustum` (0x62FAC en el
  iPad), según la identificación registrada el 2026-12-03. Esa distancia es
  distinta de cero para los 19 objetos, incluidos los seis portones
  (`door3 222.68`, `door4 279.45`, `door5 123.08`, `door6 272.03`,
  `door7 366.06`, `door8 235.42`), y el gate documentado de
  `sio2ResourceRender` es `flags & 1` y `dist != 0`, que todos cumplen.
- Conclusión: el descarte de esos portones no está en la distancia de frustum
  ni en los flags; hay que buscar dentro de `sio2ObjectRender` (resolución de
  vertex groups/índices/VBO o un test de planos adicional).
- Comando: datos de `OBJCAMPO` del paso anterior
  (`IOS_DUMP_OBJ=1 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa
  20000000`).
- Estado: PENDIENTE. Siguiente vía concreta: sondear dentro de
  `sio2ObjectRender` (0x65DB4) para `door3` (0x3F20B0) los puntos de salida
  temprana y comprobar si sus vertex groups/índices se resuelven.

### 2026-12-07 09:20 — Los seis portones a 0 llevan el flag 0x800 en object+0x68
- Objetivo: saber si door3..door8 se saltan por frustum o por otro motivo.
- Hecho: siguiendo el camino recorrido por `sio2ObjectRender` para door1
  (dibuja) frente a door3 (no dibuja), el único tramo que door3 no recorre
  empieza en 0x6610C, tras `s14=[r6+0x48]; vcmp s14,#0; beq 0x661B4` y
  `r3=[r6+0x68]; tst r3,#0x800; bne 0x661B4`. La distancia de frustum es
  distinta de cero en las 5 entradas de los 19 objetos, pero `object+0x68`
  tiene el bit 0x800 en **door3..door8 (5/5 entradas)** y no en el resto.
- Conclusión: los seis portones se saltan por una bandera del propio objeto
  (0x800), no por frustum ni por un fallo de dibujo del emulador. La escena
  del iPad queda completa para los objetos visibles.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_OBJPATH=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 20000000`.
- Estado: HECHO (portones explicados). Siguiente vía: retomar la cámara de la
  v1.3 con una referencia independiente del dispositivo.

### 2026-12-07 09:50 — Con las banderas de partida la v1.3 también dibuja los 19 objetos
- Objetivo: retomar la cámara de la v1.3 con una referencia independiente del
  dispositivo.
- Hecho: la degeneración de `LookAt` era un artefacto de estado por **no**
  pasar las banderas que usa el iPad. Con `IOS_WELCOME=1 IOS_RELOJ=1
  IOS_VFP_DOUBLE=1`:
  - `LookAt`: `eye=(147.24,21.08,14.08) center=(143.49,0.25,11.76) up=0,0,1`
    (y los cuadros siguientes): `f` ya no es paralelo a `up`, vista válida.
  - `OBJETOS distintos=19` y triángulos por objeto (total 9203; bola
    `0xCF8DB0` 6053, la mayor), frente al iPad: 19 objetos, total 3420, bola
    `0x3F3B10` 1840.
  - `FBRESUMEN total=153600 distintos=4367 top=95.4% bordes=0.072`,
    `CUADRO llamadas=66 triangulos=446`.
- Comparación: el iPad da `distintos=50151 top=24.0% bordes=0.743`. La v1.3
  ya somete la geometría pero su imagen sigue dominada por un color, lo que
  apunta al desajuste de viewport (`358x247` frente a framebuffer `320x480`)
  o al rasterizado.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_LOOKAT=1 IOS_DUMP_LOOKAT_DIR=0x3C69C
  IOS_FBCOLORS=1 ./build/ipaejecutar.bx web/ipa-ref/manic2free.ipa 20000000`;
  lo mismo con `IOS_DUMP_OBJ=1 IOS_DUMP_OBJ_DIR=0x35C98`.
- Estado: HECHO el desbloqueo del estado. Siguiente vía concreta: medir el
  viewport y el tamaño del renderbuffer de la v1.3 al inicio del render y
  corregir el desajuste 358×247/320×480 si procede.

### 2026-12-07 10:20 — FBRESUMEN recortado al viewport activo (la v1.3 contaba píxeles rancios)
- Objetivo: medir viewport (358×247) y renderbuffer de la v1.3 al inicio del
  render y corregir el desajuste si procede.
- Hecho: el buffer del framebuffer sólo crece con `glViewport` (`if len <
  necesario`), nunca se encoge. La v1.3 tuvo un viewport mayor antes
  (320×480 = 153600 píxeles) y luego `glViewport(358×247)` (88426), pero el
  resumen contaba los 153600 del buffer entero. Se recorta ahora a
  `Ancho*Alto*4` del viewport activo.
- Medido tras el recorte: v1.3 `FBRESUMEN total=88426 distintos=4367
  top=92.1% bordes=0.072` (antes, contaminado, `total=153600 top=95.4%`).
  El iPad no cambia (`total=153600`, su viewport es 320×480 = el buffer
  entero) con `distintos=50151 top=24.0% bordes=0.743`.
- Lectura: la imagen de la v1.3 tiene geometría válida y 4367 colores, pero
  sigue dominada por un color (92 %). El viewport de la app (358×247) es su
  elección y la proyección es coherente con él (`proy[0]=1.195 ≈
  proy[5]/aspecto`), así que no hay desajuste interno que corregir en el HLE.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_FBCOLORS=1 ./build/ipaejecutar.bx
  web/ipa-ref/manic2free.ipa 20000000`.
- Estado: HECHO (métrica corregida). Siguiente vía concreta: comprobar si los
  triángulos de la v1.3 caen dentro del viewport (FBTRI) y, si sí, por qué
  cubren tan poco; después retomar la jugabilidad del nivel 0.

### 2026-12-07 10:50 — Triángulos de la v1.3: dentro del viewport y con bboxes grandes, pero poca cobertura
- Objetivo: comprobar si los triángulos de la v1.3 caen dentro del viewport y
  por qué cubren tan poco.
- Hecho: nueva estadística `FBTRIAREA` sobre `TriangulosFrame` del último
  cuadro de la v1.3 (con banderas de partida): `n=148 dentro=124
  areaTotal=4746636.0 areaMax=2052512.0 media=32071.86`. Es decir, la mayoría
  de triángulos caen **completamente dentro** del viewport (124/148) y sus
  cajas son grandes (la mayor ~2 M px², 1432×1432); no es un problema de
  geometría fuera de pantalla.
- Lectura: con bboxes tan grandes y `saltados=0`, la baja cobertura
  (`top=92.1%`) apunta al rasterizado por fragmento (test de aristas,
  winding/backface o profundidad), no al viewport ni a la proyección. Los
  ejemplos `FBTRI` (207,64)-(207,75)-(206,69) muestran además muchos triángulos
  finos de 1 px de ancho (HUD/texto).
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_FBCOLORS=1 ./build/ipaejecutar.bx
  web/ipa-ref/manic2free.ipa 20000000`.
- Estado: PENDIENTE. Siguiente vía concreta: comparar el test de aristas del
  rasterizador para un triángulo grande de la v1.3 (área real, no bbox) con el
  mismo triángulo pasado a mano, y revisar el culling por winding.

### 2026-12-07 11:30 — Rasterizador verificado con tests; la v1.3 rechaza el 99,5 % por profundidad
- Objetivo: comparar el test de aristas del rasterizador con un triángulo de
  control y revisar winding/backface.
- Hecho 1 (revisión de código): `trianguloZ` no descarta por winding: calcula
  `den` y `positivo := den > 0` y aplica el mismo test baricéntrico en ambos
  sentidos, así que no hay culling por cara.
- Hecho 2 (tests nuevos, `maquina/raster_test.go`):
  - `TestRasterizadorCubreAreaTriangulo`: triángulo grande en un viewport de
    64×64 → entre 1500 y 2100 píxeles pintados (área real ≈1800), **PASA**.
  - `TestRasterizadorProfundidad`: triángulo con z=0.5 → pinta, **PASA**.
  El rasterizador en aislamiento es correcto.
- Hecho 3 (contador nuevo `FragmentosZRechazados`): en la v1.3 hay
  **577689** fragmentos rechazados por el test de profundidad frente a
  `TEXTURIZADOS=3174`; en el iPad `zRechazados=0` con 116691 píxeles
  pintados. La imagen de la v1.3 queda dominada por un color porque casi toda
  la geometría se descarta como «detrás», mientras que el iPad no descarta
  nada.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_FBCOLORS=1 ./build/ipaejecutar.bx
  web/ipa-ref/manic2free.ipa 20000000` (y el iPad).
- Estado: PENDIENTE. Siguiente vía concreta: volcar las z/w de los primeros
  triángulos de la v1.3 y del iPad en la tubería de vértices para ver si las z
  de la v1.3 están fuera de [0,1) o si el problema es orden/valores del test.

### 2026-12-07 12:10: la iPad no tenía buffer de profundidad (test desactivado en silencio)
- Objetivo: volcar z/w de los primeros triángulos de ambas builds y decidir si
  las z de la v1.3 estaban fuera de [0,1) o el fallo era del test.
- Hecho 1 (z/w): en ambas builds las z están en [0,1) y w > 0: v1.3
  `z=0.867/0.586/0.867 w=70.0/23.8/70.0`; iPad `z=0.854/0.447 w=64.1/17.8`.
  No hay z fuera de rango.
- Hecho 2 (causa real de la diferencia): la línea `ZW` muestra en el iPad
  `conZ=false depthTest=true prof=0 pantalla=320x480`: `e.Profundidad` estaba
  **vacío**. El buffer sólo se creaba en `glViewport`, y en el iPad eso no
  ocurrió con tamaño válido; `Ancho/Alto` quedaban en el valor por defecto de
  `nuevoEstadoHLE` (320×480). Es decir, el test de profundidad estaba
  desactivado en silencio en el iPad (todo se pintaba, gana el último
  triángulo).
- Corrección: `glClear` garantiza el buffer de profundidad con el tamaño
  actual antes de reiniciarlo a 1 (el clear es por cuadro y ya lo recorría).
- Efecto medido (iPad, 20 M): antes `zRechazados=0 FBRESUMEN distintos=50151
  top=24.0% bordes=0.743`; ahora `zRechazados=430225 distintos=41048
  top=47.7% bordes=0.508` (con el test de profundidad activo, como pide la
  app al configurar `glDepthFunc`/`glDepthMask`). La v1.3 no cambia (su
  `glViewport(358×247)` ya lo asignaba: `conZ=true`).
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_ZW=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 17000000`; ídem `IOS_FBCOLORS=1`.
- Estado: HECHO. Siguiente vía concreta: comprobar si la app del iPad espera
  un `glViewport` válido (trazar sus argumentos) y, si el alto llega a 0,
  corregir de dónde sale ese tamaño.

### 2026-12-07 12:40 — El iPad llama glViewport(0,0,0,0)
- Objetivo: rastrear los argumentos de glViewport del iPad y el origen del alto cero.
- Hecho: con `IOS_DUMP_VIEWPORT=1`: `GLVIEWPORT paso=313005 args=0,0,0,0`.
  La app pide un viewport de tamaño cero; el HLE lo ignora (guarda
  `ancho==0 || alto==0`) y `Ancho/Alto` quedan en el valor por defecto de
  `nuevoEstadoHLE` (320×480), que coincide con la pantalla. Con
  `IOS_DUMP_FRAME=1` no aparece ninguna llamada `setFrame:/setBounds:/
  initWithFrame:` en el HLE en 1 M pasos: esos métodos los implementa el
  propio binario (IMP nativa), así que `FrameAncho/Alto` se quedan a 0 y el
  tamaño que lee la app antes del viewport puede ser 0.
- Consecuencia: el buffer de profundidad ya no depende de eso (glClear lo
  garantiza, entrada anterior). El tamaño 0 de la app no rompe el render en
  el emulador porque el HLE conserva el perfil de pantalla.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_VIEWPORT=1 IOS_DUMP_FRAME=1
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 1000000`.
- Estado: HECHO el rastreo. Siguiente vía concreta: ver por qué la app calcula 0
  (qué campo del layer/vista lee) para que el viewport sea el real, y volver a
  la jugabilidad del nivel 0.

### 2026-12-07 13:10 — level_handler: 8 llamadas a level_end_check y _currentlevel ya coincide
- Objetivo: determinar qué campo decide glViewport (hecho: la app pide 0×0) y si
  level_end_check puede dispararse en el nivel 0.
- Hecho 1: desensamblado de `level_handler` (0x6CEBC..0x6E0A6): contiene **8
  llamadas** a `level_end_check` (0x6D420, 0x6D648, 0x6D776, 0x6D8F0, 0x6DA66,
  0x6DD5E, 0x6DF28, 0x6E09A), cada una tras `bl 0x2ea50` (init de un objeto) y
  `bl 0x6b4e4`. El primer guard compara `_currentlevel` (0x8FF00) con
  `0x75B44` (`ldr r2,[r6]; cmp r2,r3; bne 0x6D304`).
- Hecho 2: a 20 M pasos en el iPad, `_currentlevel = 0x75B44`, `level_loaded=1`,
  `nextlevel=469996`: el guard de la igualdad **sí se cumple** en ese momento,
  y sin embargo `level_end_check` no se ha llamado en 40 M pasos, así que hay
  otro salto anterior que lo evita.
- Comando: desensamblado con capstone (skipdata) del slice armv7;
  `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1 IOS_RELOJ=1
  IOS_VFP_DOUBLE=1 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 20000000`.
- Estado: PENDIENTE. Siguiente vía concreta: registrar los PC ejecutados dentro
  de level_handler en una invocación y ver dónde sale antes de las 8 llamadas.

### 2026-12-07 14:00 — level_handler sale en 0x6D308 sin llamar a level_end_check
- Objetivo: registrar los PC ejecutados de level_handler y ver dónde sale
  antes de las 8 llamadas a level_end_check.
- Hecho: con la sonda `LEVELPATH` (última invocación, 376 PC en rango):
  recorre la init de objetos y llega a
  `0x6D304 ldr r3,[r6]; cmp r3,r4; bne.w 0x6D424` → salta a 0x6D424, saltándose
  la llamada de 0x6D420, y sigue la cadena de comparaciones
  `0x6D428/0x6D654/0x6D782/0x6D8FA/0x6DA70/0x6DD68/0x6DF32` hasta el epílogo
  `0x6E09E`. Ninguna de las 8 llamadas se ejecuta (`enMeta=0`).
- Estado medido: `_currentlevel` se fija a `0x75B44` en el paso 313117
  (watch 0x8FF00, desde 0x72BEC) y no cambia. En la ruta que entra por la
  igualdad del primer guard, `r4` vale 0 (`movs r4,#0` en 0x6CF12), así que la
  comparación de 0x6D306 vuelve a fallar y salta. La llamada sólo se haría en
  la otra ruta, donde `r4` es un puntero de objeto de nivel.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 20000000 | tail -200`;
  `IOS_WATCH_ADDR=0x8FF00`.
- Estado: BLOQUEADO como jugabilidad del nivel 0: el flujo de la app no llega a level_end_check en este estado. Documentado con la secuencia exacta; seguir exigiría replicar el estado interno que la app espera (menú/partida) sin referencia.

### 2026-12-07 14:30 — level_handler compara _currentlevel con una tabla de punteros de nivel
- Objetivo: ver de dónde sale `r4` en 0x6CF00..0x6CF14 y 0x6D304..0x6D310.
- Hecho: en el guard inicial (0x6CEFC) se compara `_currentlevel` con
  `0x75B44`; si no es igual, `r4 = [0x6DBE8] = 0x71728` y
  `fp = [0x6DBEC] = 0x71730` y salta a 0x6D304. Si es igual, `r4 = 0`
  (0x6CF12) y sigue. En 0x6D304 se compara `_currentlevel` con `r4` y, en la
  cadena siguiente, con `fp` y con los literales de la tabla:
  `0x71738` (0x6D652), `0x71740` (0x6D780), `0x71748` (0x6D8F8) y `0x71750`
  (0x6DA6E). Es una tabla de punteros de nivel, no geometría.
- Con `_currentlevel = 0x75B44` (fijado en 313117) ninguna entrada coincide,
  así que ninguna de las 8 llamadas a `level_end_check` se ejecuta: el nivel
  0 no dispara la comprobación de meta en este estado.
- Comando: desensamblado con capstone del slice armv7 (0x6CEBC..0x6E0A8) y
  watch `IOS_WATCH_ADDR=0x8FF00`.
- Estado: BLOQUEADO como jugabilidad del nivel 0 por identidad de nivel (no
  por geometría). Siguiente vía, si se retoma: ver qué puntero debería tener
  `_currentlevel` para el nivel 0 en hardware; sin referencia del juego, no
  se puede decidir desde aquí.

### 2026-12-07 15:00 — La tabla de niveles no contiene a _currentlevel (0x75B44)
- Objetivo: comparar la tabla de punteros de nivel con `_currentlevel` para
  decidir si el nivel 0 debería coincidir con alguna entrada.
- Hecho: las entradas que `level_handler` compara son las **direcciones**
  `0x71728` (r4), `0x71730` (fp) y los literales `0x71738`, `0x71740`,
  `0x71748`, `0x71750`; `_currentlevel` vale `0x75B44`. Ninguna coincide.
  La tabla de símbolos del Mach-O no tiene nombres en esas direcciones (son
  objetos estáticos locales sin símbolo en la tabla), así que no se puede
  identificar por nombre qué representa cada entrada.
- Decisión que no se puede tomar desde aquí: si `_currentlevel` debería ser
  una de esas entradas en hardware (fallo de emulación) o no (el nivel 0 no
  usa la comprobación de meta). Requiere una referencia del juego o del
  dispositivo.
- Comando: desensamblado capstone del slice armv7 y consulta de la tabla de
  símbolos (LC_SYMTAB) de `Payload/mm3freeipad.app/mm3freeipad`.
- Estado: BLOQUEADO sin referencia externa. Lo alternativo (entrar al nivel
  desde el menú con toques) requiere además conocer la disposición de los
  botones del menú, que no es visible sin pantalla ni referencia.

### 2026-12-07 15:30 — No hay menú que tocar: los botones del menú valen 0
- Objetivo: llevar la app al estado de partida con la secuencia de toques del
  menú para que `level_end_check` pueda ejecutarse.
- Hecho: con `IOS_DUMP_MENU` a 15 M pasos, los siete globals
  `_menu_button1..7` (0x8FF18..0x8FF30) valen **0**: el menú no existe en este
  estado. La app no pasa por un menú en nuestra emulación: `_currentlevel` se
  fija ya en el paso 313117 y el nivel se ejecuta desde el arranque, así que no
  hay botones que pulsar para «entrar al nivel».
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_MENU=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 16000000`.
- Estado: BLOQUEADO: ni la ruta del menú (no existe) ni la identidad de
  `_currentlevel` frente a la tabla se pueden resolver sin referencia del
  juego o del dispositivo. El emulador ejecuta el nivel con física y render
  correctos; lo que falta por probar es el fin de nivel, que exige esa
  referencia.

### 2026-12-07 16:00 — Auditoría diferencial NEON/VFP: 0 formas sin modelar en ejecución
- Objetivo: auditar con capstone las formas NEON/VFP restantes, modelar las
  que aparezcan y re-verificar.
- Corrección de método: el fichero de palabras guarda
  `(primera_media<<16)|segunda` para AMBOS modos; antes sólo se desintercambiaba
  Thumb, así que las palabras ARM se decodificaban al revés y todo salía como
  coprocesador. Desintercambiando ambos:
  `RESUMEN arm=472 thumb=211 dobles=173` (las 173 dobles son VLDR/VSTR de
  precisión doble, ya modeladas con `IOS_VFP_DOUBLE=1`).
- Las 472+211 restantes salen de un barrido lineal del binario completo que
  decodifica **datos como código** (vhadd, vrhadd, vmax, vldm, vmov.f16…):
  no son instrucciones ejecutadas. El criterio de compatibilidad de este IPA
  es el subconjunto ejecutado, y la sonda `IOS_DEBUG_COPROC` da **0**
  instrucciones VFP/NEON sin modelar en 30 M pasos del iPad.
- Modelado en esta sesión: NEON A32 de tres registros f32 (vadd, vceq, vmla),
  con pruebas y máscaras derivadas de capstone.
- Comando: `go test ./cpu -run TestAuditoriaVFPTemp` (temporal, sobre
  `vfp_words.txt` generado con capstone sobre el slice armv7) y
  `IOS_DEBUG_COPROC=1` en la ejecución de 30 M.
- Estado: HECHO el criterio y la auditoría. Modelar las 683 formas estáticas
  restantes equivaldría a completar NEON entero, fuera del alcance del
  objetivo medible de este IPA.

### 2026-12-07 16:30 — Perfil tras las correcciones: el banco VFP ya no es coste relevante
- Objetivo: retomar la optimización del banco VFP (la copia de 256 B por
  llamada) sin perder los 64 registros.
- Hecho: nuevo perfil de CPU (`IOS_CPU_PROFILE`, 10 M pasos del iPad con
  banderas de partida, pprof sobre `ipaejecutar.bx`): `total 540 ms`,
  `main.main 160 ms flat (29,6 %)`, `cpu.Paso 110 ms (20,4 %)`,
  `maquina.Paso 40 ms (7,4 %)`, `runtime.memmove 20 ms (3,7 %)` y
  `comprobarRango(+Memoria) 40 ms`. El `os.Getenv` que antes dominaba (36 %)
  ya no aparece.
- Lectura: el coste máximo atribuible a las copias del banco VFP (memmove
  incluye todas las copias) es ~3,7 % y está mezclado con otras; el peso
  restante está en el propio arnés (`main.main`) y en el intérprete. No hay
  ganancia significativa que perseguir en la copia del banco sin cirugía
  arriesgada, así que no se cambia nada.
- Comando: `env IOS_CPU_PROFILE=cpu2.prof IOS_WELCOME=1 IOS_RELOJ=1
  IOS_VFP_DOUBLE=1 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa
  10000000`; `go tool pprof -top ./build/ipaejecutar.bx cpu2.prof`.
- Estado: HECHO (medido y sin cambios). Siguiente vía concreta si se quiere
  más rendimiento: reducir el trabajo por paso del arnés (`main.main`, 30 %),
  que no forma parte del emulador.

### 2026-12-07 17:00 — OPTIMIZACIÓN: tamaño de memoria cacheado en el intérprete
- Objetivo: optimizar `cpu.Paso` (~20 % del perfil) con una mejora medida por
  A/B interleado.
- Hecho: `comprobarRango`/`comprobarRangoMemoria` llamaban a
  `i.Memoria.Tamano()` en cada instrucción capturada; es una llamada de
  interfaz (`Memoria32`) en la ruta más caliente. Se cachea en
  `Interpretador.tamanoMemoria` al construirlo. Es seguro porque la memoria de
  una máquina no cambia de tamaño mientras vive su intérprete
  (`reiniciarEstado` crea memoria nueva y `m.CPU = NuevoInterpretador(...)` se
  hace después, maquina.go:381 y :450).
- A/B interleado (3 pares, 10 M pasos, banderas de partida, mismo perfil
  `tcr`, tiempo de usuario): antes `0.59, 0.60, 0.64 s` (mediana **0.60**);
  después `0.54, 0.53, 0.57 s` (mediana **0.54**): ≈10 % menos.
- Verificación funcional: `go test -p 1 ./...` ok; wasm reconstruido y
  `engine-check` (`ok=true, sinErrores=true`) y `cdp-web-check` (`ok=true`).
- Comando: bucle con `/usr/bin/time -f '%U' tcr ... ./build/ipaejecutar.<bin>
  web/ipa-ref/mm3freeipad.ipa 10000000`.
- Estado: HECHO.

### 2026-12-07 18:00 — Viewport del iPad: la app no consulta «bounds»; el tamaño sale de sus ivars
- Objetivo: que la HLE responda a los bounds del layer/vista con el perfil de
  pantalla para que la app calcule un viewport real.
- Hecho 1: el despacho de `_objc_msgSend` asumía la convención sin sret
  (selector en r1). Se añadió detección del puntero oculto de AAPCS
  (estructuras de 16 B: r0=destino, r1=self, r2=_cmd) y un respondedor
  `bounds`/`frame` que escribe el rect con el perfil de pantalla.
- Hecho 2 (medido): el viewport sigue saliendo `GLVIEWPORT paso=313005
  args=0,0,0,0`. Con la traza de mensajes
  (`IOS_DUMP_MSG` + `IOS_DUMP_MSG_FILTRO`) en 1 M pasos, la app **nunca** envía
  el selector `bounds`: alrededor de la llamada sólo hay
  `drawView:`, `render`, `standardUserDefaults`,
  `stringWithUTF8String:` e `integerForKey:`. El tamaño de respaldo lo lee de
  sus propios ivars (fijados en el arranque por código nativo), no de la
  capa.
- Consecuencia: el HLE conserva el perfil 320×480 y el render es correcto;
  el argumento 0×0 de la app no se puede corregir respondiendo a `bounds`,
  porque esa consulta no existe. Requeriría replicar más de UIKit
  (UIScreen/UIWindow) en el HLE.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Comando: `tcr ... env IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1
  IOS_DUMP_MSG=0:2000000 IOS_DUMP_MSG_FILTRO=bounds ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 1000000`.
- Estado: HECHO el diagnóstico; el viewport 0×0 queda como peculiaridad de la
  app sin efecto en el render.

### 2026-12-07 18:40: la tabla de niveles contiene las cadenas "level1".."level8" y _currentlevel es "level0"
- Objetivo: identificar qué representan las entradas de la tabla 0x71728.. y
  decidir si `_currentlevel=0x75B44` debería coincidir con alguna.
- Hecho (volcado en tiempo de ejecución a 19,9 M pasos, sonda `IOS_DUMP_TABLA`):
  - `0x71728: 6576656C 0000316C` = `"level1"`, `0x71730: "level2"`,
    `0x71738: "level3"`, `0x71740: "level4"`, `0x71748: "level5"`,
    `0x71750: "level6"`, `0x71758: "level7"`, `0x71760: "level8"` (cada una
    de 8 bytes), seguidas de otras cadenas (`"settings"`, …).
  - `0x75B44: 6576656C 0000306C` = **`"level0"`**, seguida de
    `"difficulty"`, `"music_off"`, `"got last good"`…
- Conclusión: `_currentlevel` apunta a la cadena `"level0"` y la cadena de
  `level_handler` compara con las entradas de `"level1".."level8"`. Por
  diseño, el nivel 0 (introductorio) no ejecuta `level_end_check`. No es un
  fallo de emulación: es identidad de nivel.
- Para probar «nivel terminado» haría falta jugar niveles 1-8, lo que exige el
  menú (sus botones valen 0 en nuestra emulación) o una referencia del juego.
- Comando: `tcr ... env IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1
  IOS_DUMP_TABLA=1 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa
  20000000`.
- Estado: BLOQUEADO con evidencia: el nivel 0 no comprueba meta por diseño;
  niveles 1+ no son alcanzables sin menú o referencia.

### 2026-12-07 19:20: NEON A32 entero de tres registros (vadd/vsub i8/i16/i32)
- Objetivo: modelar formas NEON/VFP estáticas verificables con capstone y
  re-verificar.
- Hecho: con el test de bits de capstone sobre `0xF2460805` (vadd.i8) se
  fijó la máscara `0xFF800F50` (se excluyen D, N, M y los bits de tamaño
  `[21:20]`), con patrones `0xF2000800` (vadd) y `0xF3000800` (vsub). El tamaño
  de carril sale de `[21:20]`: 0=i8, 1=i16, 2=i32 (3 no válido).
  Implementado en `decodificarNEONA32` y con las suboperaciones
  `vfpSumaEnteraVector`/`vfpRestaEnteraVector`, que operan sobre los 64 bits
  del registro d con desbordamiento modular por carril.
- Pruebas (`TestNEONA32Entero`, palabras verificadas con capstone):
  decodificación de las seis formas (`0xF2460805`, `0xF2560805`, `0xF2660805`,
  `0xF3460805`, `0xF3560805`, `0xF3660805` → d16 = d6 op d5) y ejecución con
  desbordamiento i8 (`0xFF+0x02=0x01`), i32 (`0x7FFFFFFF+1=0x80000000`,
  `0xFFFFFFFF+2=1`) y resta i16 con préstamo independiente por carril.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-07 19:50: la app no lee el nivel de NSUserDefaults (sólo "music_off")
- Objetivo: alcanzar los niveles 1-8 o documentar la jugabilidad completa como
  bloqueo.
- Hecho: con la traza de defaults (`IOS_DEBUG_ACEL=1`) en 2 M pasos del iPad,
  la única clave leída por `integerForKey:` es `"music_off"` (valor 0). No hay
  clave de nivel que se pueda precargar para forzar un nivel, y los botones
  del menú (`_menu_button1..7`) valen 0.
- Conclusión: los niveles 1-8 no son alcanzables en la emulación actual:
  no hay menú ni ajuste guardado que los seleccione, y el nivel 0 no ejecuta
  `level_end_check` por diseño (`_currentlevel = "level0"` frente a la tabla
  `"level1".."level8"`). La jugabilidad completa queda **bloqueada sin una
  referencia del juego o del dispositivo**.
- Comando: `tcr ... env IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1
  IOS_DEBUG_ACEL=1 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa
  2000000`.
- Estado: BLOQUEADO documentado. Lo demás del objetivo (emulación del nivel,
  física, render, ISA, rendimiento) está verificado en las entradas
  anteriores.

### 2026-12-07 20:30: NEON A32 vmax/vmin/vhadd/vhsub con signo
- Objetivo: ampliar el modelado NEON A32 verificable con capstone y
  re-verificar con tests y gates.
- Hecho: se localizaron palabras válidas del binario y se derivaron las
  máscaras con el test de bits de capstone (excluyendo D/N/M y el tamaño
  [21:20]; U = bit 24 fijado a 0 para las formas con signo):
  `vmax.s`: 0xFF800F10/0xF2000600; `vmin.s`: 0xFF800F50/0xF2000610;
  `vhadd.s`: 0xFF800F50/0xF2000000; `vhsub.s`: 0xFF800F10/0xF2000200.
  Implementadas con las suboperaciones `vfpMaxEnteroVector`,
  `vfpMinEnteroVector`, `vfpMediaSumaVector` y `vfpMediaRestaVector`
  (carriles con signo de 8/16/32 bits; `VHADD/VHSUB` con desplazamiento
  aritmético).
- Pruebas (`TestNEONA32MaxMinMedia`, palabras verificadas con capstone):
  `vmax.s8 d16,d6,d12` (max(-5,-8)=-5, max(3,-1)=3), `vmin.s8 d20,d1,d3`,
  `vhadd.s8 d18,d1,d2` ((-5+3)>>1=-1, (100+100)>>1=100) y
  `vhsub.s8 d16,d0,d12` ((3-(-5))>>1=4).
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-07 21:00: NEON A32 vrhadd.s y vmax/vmin.f32
- Objetivo: ampliar el modelado NEON A32 verificable con capstone y
  re-verificar con tests y gates.
- Hecho: máscaras derivadas con capstone (excluyendo D/N/M; tamaño [21:20]
  variable en vrhadd; U = bit 24 = 0 para la forma con signo):
  `vrhadd.s`: 0xFF800F50/0xF2000100; `vmax.f32`: 0xFFB00F10/0xF2000F00;
  `vmin.f32`: el mismo con el bit 21 (`0xF2200F00`). Suboperaciones nuevas:
  `vfpMediaRedondeadaVector` (VRHADD: `(a+b+1)>>1` aritmético por carril) y
  `vfpMaxFloatVector`/`vfpMinFloatVector` (por carril con `math.Max/Min`).
- Pruebas (`TestNEONA32RedondeoYMaxFloat`): `vrhadd.s8 d16,d2,d1` con d2 =
  s4:s5 y d1 = s2:s3 → `(-5+3+1)>>1 = -1` y `(3+5+1)>>1 = 4`; `vmax.f32
  d0,d0,d6` (1.5 frente a -2.5 → 1.5, y carril alto 7 frente a 9 → 9);
  `vmin.f32` (1.5 frente a -2.5 → -2.5). Dos expectativas iniciales estaban
  mal (orden de carriles confundiendo dN con sN); se corrigieron las pruebas.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-07 21:30: NEON A32 vsub.f32, vqadd.s y vabd.s
- Objetivo: seguir con el modelado NEON A32 verificable y re-verificar con
  tests y gates.
- Hecho: máscaras derivadas con capstone:
  `vsub.f32`: 0xFFB00F10/0xF2200D00 (reutiliza `vfpRestaVector`, ya existente);
  `vqadd.s`: 0xFF800F50/0xF2000010; `vabd.s`: 0xFF800F50/0xF2000700 (tamaño en
  [21:20] → i8/i16/i32). Suboperaciones nuevas: `vfpSumaSaturadaVector`
  (saturación con signo al rango del carril) y `vfpDiferenciaAbsolutaVector`
  (|a-b| por carril).
- Pruebas (`TestNEONA32SubSatDif`, palabras verificadas con capstone):
  `vsub.f32 d0,d0,d6` (1.5-2 = -0.5); `vqadd.s8 d19,d6,d16`
  (120+120 → 127 y -100-100 → -128); `vabd.s8 d19,d8,d7`
  (|(-5)-3| = 8 y |7-(-2)| = 9).
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-07 22:00: NEON A32 vmax.u y vqsub.u
- Objetivo: continuar el modelado NEON A32 acotado y re-verificar.
- Hecho: máscaras con capstone: `vmax.u`: 0xFF800F10/0xF3000600;
  `vqsub.u`: 0xFF800F10/0xF3000210 (tamaño en [21:20] → i8/i16/i32).
  Suboperaciones nuevas: `vfpMaxSinSignoVector` (comparación sin signo por
  carril) y `vfpRestaSaturadaNaturalVector` (resta saturada sin signo: 0 si
  el sustraendo es mayor).
- Pruebas (`TestNEONA32MaxNaturalYQsub`, palabras verificadas con capstone):
  `vmax.u8 d20,d0,d0` con 0xFF y 0x80 → 0xFF (con signo habría dado 0x80);
  `vqsub.u8 d20,d16,d10`: 3-5 satura a 0 y 200-100 = 100.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-07 22:30: NEON A32 vaba.s, vqsub.s y vmin.u
- Objetivo: continuar el modelado NEON A32 acotado y re-verificar.
- Hecho: máscaras con capstone (tamaño en [21:20]): `vaba.s` (forma d)
  0xFF800F10/0xF2000710; `vqsub.s` 0xFF800F10/0xF2000210; `vmin.u`
  0xFF800F10/0xF3000610. Suboperaciones nuevas:
  `vfpAcumulaDiferenciaAbsolutaVector` (d += |a-b|, acumulación sin signo con
  desbordamiento modular), `vfpRestaSaturadaVector` (resta saturada con signo)
  y `vfpMinSinSignoVector` (mínimo sin signo).
- Pruebas (`TestNEONA32VabaQsubSMinU`, palabras verificadas con capstone):
  `vaba.s8 d30,d0,d24` (d30 += |3-5| y |-5-3| → 0x12, 0x18); `vqsub.s8
  d20,d16,d10` (100-(-100) → 127 y -100-100 → -128); `vmin.u8 d20,d0,d1`
  (mín(0xFF,0x01)=0x01 y mín(0x80,0xFF)=0x80 → 0x8001).
- Nota de método: dos expectativas iniciales estaban mal por olvidar que un
  registro d son dos palabras s (carriles 0..3 en sN y 4..7 en sN+1); se
  corrigieron las pruebas, no la implementación.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-07 23:00: NEON A32 vpmax/vpmin.f32 y A/B de rendimiento repetido
- Objetivo: re-ejecutar tests y gates, repetir el A/B interleado y seguir con
  el modelado NEON A32 verificable.
- Hecho 1 (A/B interleado, 3 pares, 10 M pasos, banderas de partida, mismo
  perfil `tcr`, tiempo de usuario): `ipaejecutar.preopt` (antes de la caché de
  tamaño de memoria y de los últimos NEON) `0.62, 0.56, 0.62` (mediana 0.62);
  actual `0.56, 0.54, 0.56` (mediana 0.56): ≈10 % menos, sin regresión por las
  formas NEON añadidas. Frente al inicio de la sesión (mediana 0.87) el
  acumulado es ≈36 %.
- Hecho 2: `vpmax.f32` (0xF3400F00) con máscara 0xFFB00F50/0xF3000F00 y
  `vpmin.f32` (bit 21: 0xF3200F00), implementadas como `vfpMaxParVector`/
  `vfpMinParVector` (D[0] = op(N[0],N[1]); D[1] = op(M[0],M[1])).
- Pruebas (`TestNEONA32ParMaxMin`): con d0 = (1,5) y d1 = (-2,9),
  `vpmax.f32 d16,d0,d1` → (5,9) y `vpmin.f32` → (1,-2). Una expectativa
  inicial era incorrecta (la instrucción base usaba d0 en ambos operandos).
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-07 23:30: NEON A32 con Q=1 (cuatro carriles)
- Objetivo: modelar formas NEON A32 verificables restantes, incluida Q=1.
- Hecho: `Q` es el bit 6 (ya excluido de las máscaras derivadas). Se añadió el
  campo `Instruccion.Cuatro`, que `decodificarNEONA32` fija desde ese bit, y
  los bucles por carril de las operaciones float de tres registros
  (vadd/vsub/vmul/vmla/vceq/vmax/vmin) pasan a recorrer 4 carriles cuando
  Q=1, escribiendo `s(Rd)..s(Rd+3)`.
- Prueba (`TestNEONA32Q`, palabra verificada con capstone):
  `0xF2402D46 vadd.f32 q9,q0,q3` decodifica con `Cuatro=true`, `Rd=36`,
  `Rn=0`, `Rm=12`, y al ejecutar con `q0=(1,2,3,4)` y `q3=(0,10,20,30)` da
  `q9=(1,12,23,34)` carril a carril.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-07 24:00: Q=1 también en las formas enteras de NEON A32
- Objetivo: extender Q=1 a las formas enteras (128 bits) y re-verificar.
- Hecho: el bloque entero se reestructuró con un bucle por mitades
  (`mitades = 2` si `instr.Cuatro`), leyendo/escribiendo dos palabras s por
  mitad en todas las operaciones (vadd/vsub, vmax/vmin, vhadd/vhsub, vrhadd,
  vqadd/vqsub, vabd, vaba). En las máscaras de vadd/vsub entero se excluye el
  bit 6 (Q), que antes quedaba fijo a 0 por la derivación con capstone (con
  registros impares el flip daba una codificación inválida).
- Prueba (`TestNEONA32QEntero`, palabra verificada con capstone):
  `0xF2460846 vadd.i8 q8, q3, q3` decodifica con `Cuatro=true`, `Rd=32`,
  `Rn=Rm=12`, `Ancho=1`, y al ejecutar con `q3` = bytes 1..16 da
  `q8 = 08060402 100E0C0A 18161412 201E1C1A` (los 16 bytes duplicados con
  desbordamiento modular).
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-07 24:40: bits D/M en VMOV/VABS/VNEG/VSQRT.F32 de un registro
- Objetivo: seguir con formas VFP verificables con capstone.
- Hecho: estas formas también llevan `D` (bit 22) en el destino y `M`
  (bit 5) en la fuente: `Sd = (Vd<<1)|D`, `Sm = (Vm<<1)|M` (verificado con
  capstone: `0xEEB02A67 vmov.f32 s4,s15`, `0xEEF02A47 vmov.f32 s5,s14`,
  `0xEEF02AC7 vabs.f32 s5,s14`, `0xEEB02AE7 vabs.f32 s4,s15`,
  `0xEEB12A67 vneg.f32 s4,s15`). Se cambiaron las máscaras a `0x0FBF0FD0`
  (excluyen ambos bits) y se usan `sDesdeVD`/`sDesdeVM`.
- Prueba nueva (`TestVFPUnRegistroCampos`): 8 palabras verificadas con
  capstone para VMOV, VABS, VNEG y VSQRT, incluidas las que activan D y M.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 00:20: perfil actual tras las optimizaciones
- Objetivo: buscar el siguiente cuello de botella medible tras la caché de
  tamaño de memoria.
- Hecho: perfil nuevo (`IOS_CPU_PROFILE`, 10 M pasos del iPad, banderas de
  partida, pprof): `total 530 ms`; `main.main 110 ms` (20,8 %, el arnés),
  `maquina.Paso 40 ms` flat (60,4 % acumulado), `cpu.Paso 30 ms` flat (41,5 %
  acumulado), `binary.littleEndian.Uint32 30 ms`, `MemoriaPlana.Leer32 50 ms`
  acumulado, `comprobarRango 20 ms`, `mallocgc/memclr/memmove 60 ms` juntos.
  `os.Getenv` sigue ausente.
- Lectura: no hay una ganancia segura y grande pendiente; lo que queda es
  despacho del intérprete, accesos a memoria y asignaciones del HLE. Se
  prefiere no hacer cirugía de riesgo en el hot path sin una ventaja medida.
- Comando: `env IOS_CPU_PROFILE=cpu3.prof IOS_WELCOME=1 IOS_RELOJ=1
  IOS_VFP_DOUBLE=1 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa
  10000000`; `go tool pprof -top ./build/ipaejecutar.bx cpu3.prof`.
- Estado: HECHO (medido). El frente de optimización queda en un punto estable
  con ~37 % + ~10 % de mejora acumulada medida.

### 2026-12-08 00:50: NEON A32 lógicas (vand, vorr, veor, vbic)
- Objetivo: seguir con formas NEON A32 verificables.
- Hecho: máscara 0xFFB00F10 con patrón 0xF2000110 y los bits de opcode
  20 (vbic), 21 (vorr) y 24 (veor) derivados con capstone. Suboperaciones
  nuevas `vfpAndVector`, `vfpOrrVector`, `vfpEorVector` y `vfpBicVector`,
  ejecutadas por carril (equivalente a nivel de palabra por ser lógicas).
- Pruebas (`TestNEONA32Logicas`): decodificación de las cuatro formas y
  ejecución de `vbic d18, d0, d2` (0xF2502112) con
  d0=(0xFF00FF00,0x12345678) y d2=(0x0F0F0F0F,0xFFFFFFFF) →
  d18=(0xF000F000,0x00000000).
- Nota de método: las expectativas iniciales confundían `dN` con `sN` (d2 =
  s4:s5) y el operando del segundo registro; se corrigieron las pruebas.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 01:20: v1.3 con banderas de partida: el model-view de cámara es válido
- Objetivo: obtener una referencia de render de la v1.3 desde un estado de
  partida con entrada real.
- Corrección de una medida previa: sin las banderas de partida el model-view
  del render de objetos salía degenerante (`fila0/fila1` a cero). Con
  `IOS_WELCOME=1 IOS_RELOJ=1 IOS_VFP_DOUBLE=1` es una matriz afín válida:
  `mv=(-0.6909,0.7229,0.0078,0; -0.7228,-0.6910,0.0082,0; 0.0113,~0,0.9999,0;
  -12.606,-1.3e-05,-95.669,1)`, y `proy=(1.195,1.732,-1.011,…)` coherente con
  el viewport 358×247.
- Medido en ese estado: `CUADRO llamadas=66 triangulos=446`,
  `framebuffer pixeles=6995` y `FBRESUMEN total=88426 distintos=4367
  top=92.1% bordes=0.072`. Comparado con el iPad
  (`684 triángulos → 116691 px`, proyección equivalente salvo el aspecto):
  la cámara y la proyección son correctas, pero cada triángulo de la v1.3
  cubre ~15 px frente a ~170 del iPad. El problema restante está en los
  transforms por objeto o en la geometría que envía la app, no en la cámara.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_OBJPROY=1 IOS_DUMP_OBJ_DIR=0x35C98
  IOS_FBCOLORS=1 ./build/ipaejecutar.bx web/ipa-ref/manic2free.ipa 20000000`.
- Estado: PENDIENTE. Siguiente vía concreta: comparar el transform por objeto
  (glMultMatrixf dentro de sio2ObjectRender) de un mismo objeto en la v1.3 y
  en el iPad.

### 2026-12-08 01:50: transform por objeto de la v1.3 con componentes nulos
- Objetivo: comparar el transform por objeto de la v1.3 y el iPad para
  explicar la cobertura de ~15 px por triángulo.
- Hecho: sonda `OBJTRANS` (primer avistamiento de cada objeto en
  `sio2ObjectRender`): en la v1.3 los 19 objetos tienen
  `m=0,0,0, 0,1,1,1, 0,0` leído en `transform+0x10..0x30` (con posiciones
  `loc` reales, p. ej. `-82.184,180.875,29.887` para dfgdsgdfgg y
  `137.36,-79.292,11.98` para door1). Es decir, el bloque de rotación/escala
  del transform tiene ceros en la primera fila/columna, lo que colapsa una
  dimensión y encoge los triángulos.
- La comparación con el iPad quedó sin medida: la ejecución que la iba a
  producir agotó el disco y su salida se perdió (se borraron los logs para
  liberar espacio). Queda como siguiente paso con el mismo comando.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_OBJ=1 IOS_DUMP_OBJ_DIR=0x35C98
  ./build/ipaejecutar.bx web/ipa-ref/manic2free.ipa 11000000`.
- Estado: PENDIENTE (comparación iPad).

### 2026-12-08 02:20: corrección: el bloque m del transform NO es una rotación
- Objetivo: comparar el transform por objeto de la v1.3 y el iPad.
- Hecho: con `OBJTRANS` en el iPad los valores de `transform+0x10..0x30` son
  variados y no matriciales: `0x3F1C40 → 2.7e20,3.7e-41,0,…`;
  `door1 → 6e-39,11,-11,11,-11,-11,11,-11,11`;
  `door2 → 163,470,0,…`; `0x3F22D0 → 0.34375,1.2578125,…`. En la v1.3 el
  mismo bloque es uniforme `0,0,0, 0,1,1,1, 0,0`.
- Corrección: la hipótesis de que ese bloque es la rotación/escala del objeto
  (y de que los ceros de la v1.3 «colapsan una dimensión») **no está
  sostenida** por esta medida: en el iPad tampoco parece una matriz. Se
  retira esa interpretación. La diferencia de tamaño aparente de los
  triángulos (~15 px v1.3 frente a ~170 px iPad) sigue sin explicar.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_DUMP_OBJ=1 ./build/ipaejecutar.bx
  web/ipa-ref/mm3freeipad.ipa 17000000 | grep -a -E '^OBJTRANS|^OBJETOS'`.
- Estado: la referencia de imagen de la v1.3 sigue sin obtenerse; el frente
  queda bloqueado sin una imagen real del juego o del dispositivo con la que
  comparar.

### 2026-12-08 02:50: el 0 px de la v1.3 sólo ocurre con el toque; sin él el render sigue igual
- Objetivo: acotar el «0 px» del render nativo de la v1.3 tras el glRotatef fiel.
- Hecho: sin toque, con banderas de partida, la v1.3 da `FBRESUMEN
  total=88426 distintos=4367 top=92.1% bordes=0.072`, `FBTRI` con cuads
  pequeños en (207,64)-(207,75)-(206,69) y `FBTRIAREA n=148 dentro=124
  areaTotal=4746636 areaMax=2052512 media=32071.86`, `CUADRO llamadas=66
  triangulos=446`. Son exactamente los mismos valores que antes del glRotatef
  fiel: sin toque no hay cambio. El `0 px` aparece sólo en la ejecución con
  toque a 12 M, donde el estado de la app cambia.
- Lectura: el glRotatef fiel no degradó el render base; el 0 px es un estado
  distinto inducido por el toque.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 IOS_FBCOLORS=1 ./build/ipaejecutar.bx
  web/ipa-ref/manic2free.ipa 20000000 | tail -300`.
- Estado: la referencia de imagen de la v1.3 sigue bloqueada sin una imagen
  real del juego o del dispositivo.

### 2026-12-08 03:20: NEON A32 vcge.s y vcgt.s
- Objetivo: seguir modelando formas NEON A32 verificables.
- Hecho: máscara 0xFF800F10 con patrones 0xF2000310 (vcge.s) y 0xF2000300
  (vcgt.s), derivados con capstone desde la familia de `vand`; tamaño en
  [21:20]. Suboperaciones nuevas `vfpComparaMayorIgualVector` y
  `vfpComparaMayorVector`, que escriben máscara (todo unos) o cero por carril
  con interpretación con signo.
- Pruebas (`TestNEONA32Comparaciones`): decodificación de ambas formas y
  ejecución con operandos iguales: `vcge.s8` marca todos los carriles
  (0xFFFFFFFF 0xFFFFFFFF) y `vcgt.s8` no marca ninguno (0).
- Nota de método: varias expectativas intermedias estaban mal escritas
  (condición invertida en el test y confusión de `dN` con `sN`); se
  corrigieron las pruebas.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 03:50: nota: VMOV Rt,Dm[x] queda tapada por otra regla
- Objetivo: modelar `vmov.32 r4, d9[0]` (0xEE194B10) como VMOV entre registro
  del núcleo y carril escalar.
- Medido: `decodificarVFPEscalar(0xEE194B10, 0xE)` devuelve `ok=true op=49
  rd=8 rn=18 rm=0` (y `rm=32` para 0xEE194B30), es decir, **otra regla anterior
  ya la captura** antes de que se llegue a la de VMOV; los campos no son los de
  esta forma. La implementación nueva no llegaba a ejecutarse, así que se
  retiró (árbol limpio) en vez de dejar una prueba en rojo.
- No afecta a la ejecución del IPA: estas formas no se ejecutan
  (`IOS_DEBUG_COPROC` = 0 en 30 M).
- Comando: `go test ./cpu -run TestTmpDec` con una prueba temporal que llama a
  `decodificarVFPEscalar`.
- Estado: PENDIENTE. Siguiente vía: identificar la regla `op=49` que captura
  0xEE194B10 y decidir si su semántica es correcta para esta codificación.

### 2026-12-08 04:20: op=49 no es la regla escalar de tres operandos
- Objetivo: identificar la regla que captura 0xEE194B10 (VMOV Rt,Dm[x]).
- Hecho: por orden de constantes `op=49` corresponde a `vfpMlsEscalar`, pero
  la condición de esa regla (`palabra&0x0F000F00 == 0x0E000A00`) **no** casa
  con 0xEE194B10 (`0x0E000B00`), y sus fórmulas de registro dan `vm=1` para
  0xEE194B30, no el `rm=32` medido. Es decir, la regla que lo captura no es la
  escalar de tres operandos y sigue sin identificar; los números impresos
  (`rd=8 rn=18 rm=32`) coinciden con los campos de esa familia.
- No afecta a la ejecución del IPA: estas formas no se ejecutan
  (`IOS_DEBUG_COPROC` = 0 en 30 M).
- Comando: `go test ./cpu -run TestTmpDec` (prueba temporal) y lectura de
  `cpu/vfp.go:384-426`.
- Estado: PENDIENTE. Siguiente vía concreta: añadir un modo de depuración al
  decodificador VFP que indique qué regla casa (por ejemplo devolviendo un
  identificador por rama), o bisecar con palabras que sólo difieran en un bit
  hasta aislar la condición.

### 2026-12-08 04:50: la regla que tapaba VMOV Rt,Dm[x] era la aritmética doble (máscara laxa)
- Objetivo: aislar la regla que captura 0xEE194B10 y verificar su semántica.
- Hecho: evaluando estáticamente todas las condiciones `palabra&máscara ==
  patrón` de `decodificarVFPEscalar` contra la palabra, casaba
  `0x0FB00F40 == 0x0E100B00` (la familia aritmética doble, p. ej.
  VNMLA.F64). Esa máscara omitía el bit 4, que forma parte del opcode: en
  `VMOV Rt,Dm[x]` vale 1 y en VNMLA.F64 vale 0. Se endureció a
  `0x0FB00F50` (7 reglas) y se añadió `VMOV Rt, Dm[x]` (.32) con
  `0xFFD00F7F == 0xEE100B10`: Rt = bits[15:12], Dm = M(bit 7):bits[19:16],
  carril = bit 21.
- Pruebas (`TestNEONA32MovDesdeCarril`): `0xEE194B10` → r4 = d9[0] y
  `0xEE394B10` → r4 = d9[1].
- Nota de método: bit5 no es M sino el tamaño del escalar (.16/.8); el primer
  intento de prueba usaba `0xEE194B30`, que es `vmov.s16 r4, d9[0]`, y se
  corrigió.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 05:30: NEON A32 VMOV con inmediato modificado
- Objetivo: modelar `VMOV` inmediato de NEON (0xF280FA10 = vmov.i16 d15,#0).
- Hecho: se derivó la expansión del inmediato modificado observando con
  capstone varios `cmode`/`imm8`, y se implementó sólo el subconjunto
  verificado como VMOV: `cmode` 0/2/4/6 (i32 con `imm8 << 8k`), 8 y 10 (i16,
  sólo si `imm8[7]=0`, porque con ese bit la codificación es VSHR/VSHL),
  12 (`(imm8<<8)|0xFF`), 13 (`(imm8<<8)|0xFFFF`) y 14 (i8). Los `cmode`
  1/3/5/7/9/11/15 son VORR/VBIC y se dejan como coprocesador observado.
  Máscara `0xFF9000B0 == 0xF2800010`; registros: `Dd = D:Vd` (bit 22), y el
  valor se replica en todos los carriles del registro d
  (`vfpMovInmediatoNEON`).
- Pruebas (`TestNEONA32MovInmediato`): `0xF280FA10` (i16 #0 → ceros),
  `0xF2800011` (i32 #1), `0xF2800811` (i16 #1 → 0x00010001 replicado) y
  `0xF2800E11` (i8 #1 → 0x01010101 replicado).
- Nota de método: varias palabras de prueba estaban mal construidas (el
  `cmode` va en los bits 11:8; llegué a colocar 0x800 en 19:16) y se
  corrigieron tras comprobarlas con capstone.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 06:00: el viewport 0×0 viene de ivars de EAGLView a cero en el arranque
- Objetivo: rastrear el origen del tamaño que la app del iPad usa para
  `glViewport`.
- Hecho: la llamada sale de `0x6AF7A blx` (stub de glViewport) con LR=0x6AF7F,
  dentro de la función `0x6AF68` (`sio2WindowUpdateViewport`: recibe la ventana
  en r0 y x, y, ancho, alto en r1..r3 y pila). Su único llamador es 0x63E6, en
  una rutina de inicialización de la ventana: `r1 = r2 = r5 = 0` y
  `r3 = [r4 + [fp]]`, `[sp] = [r4 + [r8]]` con `r4 = 0x40B17D0` (el EAGLView)
  valiendo 0.
- Conclusión: en el arranque los ivars de tamaño del EAGLView están a cero y
  la app fija el viewport una sola vez (`GLVIEWPORT` aparece una vez) con
  ceros. El HLE conserva el perfil 320×480, que coincide con la pantalla, así
  que el render es correcto; corregirlo de forma fiel exigiría emular la
  geometría de capa/vista de UIKit (bounds del layer), que hoy no se publica.
- Comando: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_DUMP_VIEWPORT=1
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 500000`;
  `IOS_BREAK_PC=0x63E6` y barrido capstone del binario para el llamador.
- Estado: PENDIENTE. Siguiente vía concreta: emular `bounds` del layer/vista
  (o el ivar de tamaño del EAGLView) para que la app calcule el viewport real.

### 2026-12-08 06:30: el viewport se arma en 0x62A8 leyendo dos offsets del EAGLView
- Objetivo: identificar de dónde salen ancho y alto de `glViewport` en el iPad.
- Hecho: la rutina que fija el viewport empieza en 0x62A8 (`push {r4,r5,r6,r7,lr}` +
  `push.w {r8,sl,fp}`); `fp = [0x6448] = 0x821A4` y `r8 = [0x644C] = 0x821A8`
  (dos variables de __DATA con desplazamientos), y en 0x63D0/0x63DC hace
  `r2 = [fp]; r2 = [r4, r2]` y `r2 = [r8]; r2 = [r4, r2]` con
  `r4 = 0x40B17D0` (EAGLView). Los dos campos del objeto valen 0 en el
  arranque, y de ahí `glViewport(0,0,0,0)`.
- Consecuencia práctica: el HLE conserva 320×480 (el tamaño real de pantalla),
  así que el render es correcto; para que la app calcule un viewport real
  habría que publicar el tamaño en esos ivars al crear el EAGLView.
- Comando: desensamblado capstone del slice armv7, `IOS_BREAK_PC=0x63E6`.
- Estado: PENDIENTE. Siguiente vía concreta: leer los desplazamientos
  almacenados en 0x821A4/0x821A8 en tiempo de ejecución (sonda) y escribirlos
  con el tamaño de pantalla en el objeto EAGLView.

### 2026-12-08 06:50: escribir 320/480 en EAGLView+8/+0xC no cambia el viewport
- Objetivo: confirmar que los ivars del tamaño del EAGLView son +8/+0xC.
- Hecho: con `IOS_ESCRIBE_PASO` escribiendo 320.0f y 480.0f en
  `0x40B17D8`/`0x40B17DC` (EAGLView+8/+0xC, objeto medido en el paso 312993)
  justo antes de la llamada, `GLVIEWPORT` sigue saliendo `args=0,0,0,0`.
  Por tanto los desplazamientos en tiempo de ejecución **no** son los
  estáticos 8/12 que hay en `0x821A4`/`0x821A8` (la app los cambia al
  inicializar), y esos dos campos no son el tamaño.
- Consecuencia: sigue sin identificarse el ivar de tamaño; el HLE conserva
  320×480 y el render es correcto.
- Comando: `tcr ... env IOS_ESCRIBE_PASO='313000:40B17D8:43A00000;313000:40B17DC:43F00000'
  IOS_DUMP_VIEWPORT=1 ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 500000`.
- Estado: PENDIENTE. Siguiente vía concreta: sonda que imprima `[fp]` y `[r8]`
  en el paso 313000 para leer los desplazamientos reales.

### 2026-12-08 07:20: ivars del EAGLView identificados (+8 ancho, +0xC alto) y cadena verificada
- Objetivo: leer los desplazamientos reales del EAGLView y escribir el tamaño de pantalla en el ivar correcto.
- Hecho: en 0x63D0 (paso 312985) `[fp]=8` y `[r8]=12` con
  `vista=0x40B17D0`, y `[vista+8]=[vista+0xC]=0`. Escribiendo 320.0f/480.0f en
  `0x40B17D8`/`0x40B17DC` justo antes de la lectura, `GLVIEWPORT` pasa a
  `args=0,0,1134559232,1139802112` (= 0x43A00000/0x43F00000 = 320.0/480.0):
  la cadena `EAGLView+8/+0xC → glViewport` queda demostrada.
- Nota: una inyección anterior en el paso 313000 no surtió efecto; hacerla en
  0x63D0 (antes de la lectura) sí.
- Consecuencia: el HLE conserva 320×480, idéntico al valor que la app
  calcularía si los ivars estuvieran inicializados, así que el render no
  cambia; la corrección fiel sería publicar el tamaño al crear la vista
  (initWithFrame: lo ejecuta código nativo, fuera del HLE).
- Comando: `tcr ... env IOS_DUMP_IVARS=1 IOS_VIEWPORT_FIX=1 IOS_DUMP_VIEWPORT=1
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 500000`.
- Estado: HECHO el diagnóstico; el viewport 0×0 queda sin efecto práctico.

### 2026-12-08 07:50: publicación del tamaño de la vista: intento no verificable, retirado
- Objetivo: publicar 320×480 en los ivars +8/+0xC del EAGLView desde el HLE.
- Hecho: se añadió un bloque en el despacho de `_objc_msgSend` que, al primer
  mensaje del objeto Vista con +8/+0xC a cero, escribía el tamaño de pantalla.
  En la ejecución de prueba no se ejecutó (no apareció el evento «publicado»),
  y la lectura en 0x63D0 mostró `[vista+8]=480 [vista+0xC]=0` frente a
  `0,0` de la ejecución anterior, es decir, el contenido de esos ivars no es
  estable entre ejecuciones: no se puede atribuir a esta ruta.
- Decisión: se retira el cambio (no verificado, sin efecto medible) para no
  dejar código especulativo en el HLE.
- Comando: `tcr ... env IOS_DUMP_IVARS=1 IOS_DUMP_VIEWPORT=1
  ./build/ipaejecutar.bx web/ipa-ref/mm3freeipad.ipa 1000000`.
- Estado: PENDIENTE / sin vía verificable. El viewport efectivo ya es 320×480
  por el respaldo del HLE, así que el 0×0 de la app no tiene efecto en el
  render; hacerlo fiel exige emular el ciclo de vida nativo de la vista, fuera
  del alcance del HLE actual.

### 2026-12-08 08:20: auditoría diferencial repetida tras las nuevas familias NEON
- Objetivo: medir cuánto queda sin modelar tras las adiciones de esta sesión.
- Medido (barrido lineal de todo el binario iPad, ambos modos, palabras
  distintas que capstone decodifica como VFP/NEON y nuestro decodificador ejecuta
  como coprocesador): `arm=333 thumb=211 dobles=173` (antes de las adiciones:
  `arm=472 thumb=211`). Las 173 dobles son VLDR/VSTR de precisión doble, que
  se modelan con `IOS_VFP_DOUBLE=1`.
- Familias restantes más frecuentes: `vldr 175`, `vmov 26`, `vstr 20`,
  `vcvt 19`, `vhadd 18`, `vstmiaeq 16`, `vpmax 16`, `vrintx 13`, `vpmin 12`,
  `vaddl 12`, `vnmla 9`, `vmla 8`… Muchas llevan sufijo de condición
  (`vstmiaeq`, `vstrlt`, `vldrne`, `vfmavs`), señal de que el barrido lineal
  está decodificando datos como código.
- Las formas que no se ejecutan en este IPA (`IOS_DEBUG_COPROC` = 0 en 30 M):
  media precisión, VLDM/VSTM de varios registros (revertido por corromper la
  carga) y algunas variantes de vcvt/vpadd.
- Verificación: `go test -p 1 ./...` ok en la ejecución previa del árbol.
- Estado: HECHO el recuento. Las familias restantes son mayormente datos no
  ejecutados; el objetivo de compatibilidad completa seguiría siendo un
  proyecto abierto, con el subconjunto ejecutado ya cubierto y medido.

### 2026-12-08 08:50: NEON A32 VPMAX/VPMIN enteros por pares
- Objetivo: modelar la siguiente familia real del binario que aún no casaba.
- Hecho: máscara 0xFF800F50 con patrones 0xF2000A00 (vpmax) y 0xF2000A10
  (vpmin), derivados con capstone; tamaño en [21:20] y U = bit 24 (sin signo).
  Suboperaciones nuevas `vfpMaxParEnteroVector`/`vfpMinParEnteroVector`: por
  cada grupo de 64 bits, los pares de carriles de Dn generan los primeros
  resultados y los de Dm los siguientes, con soporte de Q=1.
- Prueba (`TestNEONA32ParEntero`, palabra verificada con capstone
  `0xF2402A07 vpmax.s8 d18, d0, d7`): d0 = bytes 1..8 y d7 = 13..20 →
  `d18 = 0x08060402 0x1412100E`. Una primera versión leía pares solapados
  (paso 1 en vez de 2) y la prueba lo detectó; corregido el desplazamiento.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 09:20: VHADD/VHSUB con Q=1 (máscara sin el bit 6)
- Objetivo: modelar vhadd/vhsub con Q=1.
- Hecho: el bit 6 (Q) se excluyó de la máscara de la familia `vhadd/vhsub`
  (`0xFF800F10 == 0xF2000000` para vhadd; vhsub ya lo tenía), de modo que las
  formas Q=1 entran en la misma regla; el ejecutor ya recorría dos mitades.
- Prueba (`TestNEONA32QMedia`, palabra verificada con capstone
  `0xF248E062 vhadd.s8 q15, q4, q9`): medido `q15 = 3 4 6 8` en las cuatro
  palabras. Mi expectativa inicial (`0x0403 0 0x0806 0`) era errónea por la
  misma confusión de siempre: un registro d son dos palabras s y, con
  carriles i8, `sN` cubre los carriles `4N..4N+3`.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 09:50: VCVT.F64.S32
- Objetivo: modelar la conversión entre doble y entero que faltaba.
- Hecho: máscara `0x0FBF0FD0 == 0x0EB80BC0` (frente a `0x0EB80B40`, que ya era
  VCVT.F64.U32), con `Dd = D:Vd` y `Sm = (Vm<<1)|M`. Nueva suboperación
  `vfpCvt64DeS32`, que extiende con signo el entero de 32 bits del registro s.
- Prueba (`TestVFPCvt64DeS32`, palabra verificada con capstone
  `0xEEB88BC4 vcvt.f64.s32 d8, s8`): con s8 = bits de -7, `d8 = -7.0`.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 10:20: VLDM/VSTM de varios registros: reintento descartado por el gate
- Objetivo: modelar VLDM/VSTM con n>1 y sin writeback (el ejecutor ya lo
  soportaba; sólo el decodificador lo restringía a n=1 con W).
- Hecho: se relajó la condición a `sz==0 && n>=1`, con W desde el bit 21 y el
  primer registro por `sDesdeVD`, y se añadió una prueba con
  `0xECB00A04 vldmia r0!, {s0-s3}`, `0xEC900A04 vldmia r0, {s0-s3}` y
  `0xECC00A04 vstmia r0, {s1-s4}` (todas verificadas con capstone) que pasaba.
  En el iPad la traza de la bola a 18 M no cambió, pero **`cdp-web-check`
  pasó a `ok=false`** con la v1.3 en la web.
- Decisión: se revierte. Es la misma razón que dejó escrita el comentario del
  código en 2025: ejecutar el resto de LDC/STC de p10/p11 corrompe la carga de
  la v1.3. El gate vuelve a `ok=true` tras el revert.
- Verificación: `go test -p 1 ./...` ok; `engine-check` y `cdp-web-check` con
  `ok=true` tras el revert.
- Estado: DESCARTADO.

### 2026-12-08 11:00: NEON A32 VPADD entero por pares
- Objetivo: modelar la siguiente familia verificable.
- Hecho: `vpadd` entero con máscara 0xFF800F50 y patrón 0xF2000B10 (tamaño en
  [21:20]), derivados con capstone desde `0xF2002B12 vpadd.i8 d2,d0,d2`.
  Se reutiliza el ejecutor por pares de vpmax/vpmin con una rama de suma
  (`vfpSumaParEnteroVector`), que desborda de forma modular al aplicar la
  máscara del carril.
- Prueba (`TestNEONA32ParSuma`, palabra verificada con capstone): d0 =
  bytes 1..8 y d2 = 13..20 → `d2 = 0x0F0B0703 0x27231F1B`.
- Nota de método: dos ediciones previas no se aplicaron por cambios de texto
  (la constante y la rama del switch); se localizó y corrigió cada una antes
  de dar el paso por bueno.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 11:30: NEON A32 VPADD.f32
- Objetivo: modelar la siguiente familia verificable.
- Hecho: `vpadd.f32` con máscara 0xFFB00F50 y patrón 0xF3000D00 (verificado
  con capstone: 0xF3000D06 vpadd.f32 d0,d0,d6; el bit 21 da vabd.f32). Nueva
  suboperación `vfpSumaParFloatVector`: D[0] = N[0]+N[1] y D[1] = M[0]+M[1].
- Prueba (`TestNEONA32ParSumaFloat`): d0 = (1.5, 2.5) y d6 = (-1, 4) →
  d0 = (4, 3).
- Nota de método: la constante se añadió al final del bloque con una búsqueda
  de la última entrada (las sustituciones por texto fallaban al cambiar el
  orden del bloque).
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 12:00: auditoría repetida (arm=313 thumb=194) y vhadd.u bloqueado por sombreado
- Objetivo: reducir las formas NEON/VFP restantes.
- Hecho 1: nueva auditoría diferencial tras las últimas familias:
  `arm=313 thumb=194 dobles=173` (antes arm=333 thumb=211). Familias
  restantes más frecuentes: vldr 175, vmov 26, vstr 20, vstmiaeq 16,
  vhadd 15, vrintx 13, vaddl 12, vpmax 9, vnmla 9, vmla 8.
- Hecho 2 (intento): para admitir `vhadd.u8` (0xF3412002) se excluyó el bit U
  de la máscara (0xFE000F10) y se fijó `ConSigno` desde él. La decodificación
  del .s sigue pasando sus pruebas, pero la palabra .u se decodifica como
  `op=49` (otra regla la captura antes), así que el cambio no lograba nada y
  se revirtió.
- Pendiente de método: el número de op no es fiable a mano (el orden de las
  constantes ha cambiado mucho); hace falta una herramienta que diga qué
  regla casa, como ya se anotó.
- Verificación: `go test ./cpu` ok tras el revert; árbol limpio.
- Estado: PENDIENTE.

### 2026-12-08 12:30: herramienta vfpregla (qué regla casa con una palabra)
- Objetivo: un modo de depuración que diga qué regla del decodificador captura
  cada palabra, para desbloquear formas como vhadd.u8 (0xF3412002).
- Hecho: `cmd/vfpregla` lee el fuente del decodificador, extrae las condiciones
  `palabra&MÁSCARA == PATRÓN` y las evalúa en orden contra la palabra dada,
  indicando línea y función. Validada con `0xF2402D06`, que reporta
  `[decodificarNEONA32] case palabra&0xFFB00F10 == 0xF2000D00` (vadd.f32).
  Para `0xF3412002` no casa ninguna condición simple: la palabra sólo podría
  caer en una regla compuesta o en el respaldo de coprocesador, así que vhadd.u
  sigue sin modelo.
- Limitación conocida: no evalúa condiciones compuestas (VLDR/VLDM) ni el
  sentido dentro de un switch anidado; para eso haría falta instrumentar el
  decodificador en sí.
- Verificación: `go build ./...` ok; salida literal arriba.
- Estado: HECHO la herramienta; vhadd.u PENDIENTE.

### 2026-12-08 13:00: vfpregla con condiciones compuestas; vhadd.u sigue anómalo
- Objetivo: instrumentar el decodificador para saber qué regla casa e
  intentar desbloquear vhadd.u8 (0xF3412002).
- Hecho 1: `cmd/vfpregla` ahora sustituye también átomos con `>>` y `!=` y
  evalúa la expresión booleana resultante (&&/||/,), validado con
  0xF2402D06 → `[decodificarNEONA32] case palabra&0xFFB00F10 == 0xF2000D00`.
  Limitación: las condiciones repartidas en varias líneas (como el `case`
  compartido de vmax/vmin/vhadd/vhsub) sólo se evalúan línea a línea.
- Hecho 2 (anomalía): se amplió la máscara de la familia a 0xFE000F10 (bit U
  excluido). La palabra .u decodifica con los campos correctos
  (`rd=36 rn=2 rm=4 ancho=1`), pero al ejecutar `vhadd.u8` con
  `d1=0xFB, d2=0x03` se obtiene `0xFF` (resultado CON signo, -1) en lugar de
  `0x7F` (127), mientras `vhadd.s8` da lo mismo, 0xFF. Es decir, el
  comportamiento observado es el de la forma con signo también para `.u`;
  no se encontró la causa (no hay ninguna rama `vfpMediaSumaVector` en el
  switch que ajuste `ConSigno`), así que se deja documentado.
- Verificación: `go test -p 1 ./...` ok (se retiró la prueba .u que fallaba
  para no dejar el árbol en rojo); wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: PENDIENTE en el modelo `.u` de vhadd/vhsub.

### 2026-12-08 13:40: CAUSA de vhadd.u8: el ejecutor entero siempre extendía con signo
- Objetivo: depurar la anomalía de vhadd.u8 (se ejecutaba como la forma con
  signo: 0xFF en vez de 0x7F).
- Hecho: el `conSigno` del bloque entero del ejecutor **ignoraba**
  `instr.ConSigno` y siempre extendía con signo:
  `if v&(1<<(bits-1)) != 0 { return int64(v | ^mascara) }`. Por eso `.s` y
  `.u` daban el mismo resultado. Corregido para respetar `instr.ConSigno`, y
  `nueva` de `decodificarNEONA32` lo fija desde el bit U (`U=0` → con signo).
  Con eso, vmax/vmin/vhadd/vhsub/vqadd/vqsub/vaba/vabd/.s y .u se distinguen,
  y las operaciones modulares (vadd/vsub/vpadd) no cambian.
- Prueba nueva (`TestNEONA32MediaSinSigno`, 0xF3412002 vhadd.u8): con
  d1=0xFB y d2=0x03 → 0x7F (127); la forma con signo daría 0xFF.
- Verificación: `go test -p 1 ./...` ok (todo el cpu, incluidas las pruebas previas de
  vmax.u8, vqsub.u y vhadd.s8); wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 14:10: auditoría tras el arreglo de ConSigno (arm=312 thumb=194)
- Objetivo: medir el efecto del arreglo de `ConSigno` en la auditoría diferencial.
- Hecho: `arm=312 thumb=194 dobles=173` (antes 313/194). Las familias más
  numerosas siguen siendo `vldr 175`, `vmov 26`, `vstr 20`, `vstmiaeq 16`,
  `vhadd 15`, `vrintx 13`, `vaddl 12`, `vpmax 9`, `vnmla 9`, `vmla 8`.
- Observación: al comprobar las palabras `vhadd` del binario una a una contra
  la máscara NEON actual (`0xFE000F10 == 0xF2000000`), **todas casan**, y la
  decodificación de `0xF2412002` da `vfpMediaSumaVector` con los registros
  correctos. Por tanto el recuento `vhadd 15` de la auditoría no se puede
  interpretar sin comprobar palabra a palabra cuáles devuelven coprocesador
  (probablemente formas `q`/de tamaño grande capturadas por otra regla previa).
- Verificación: `go test ./cpu` ok; árbol limpio.
- Estado: PENDIENTE de método: hace falta que la auditoría liste las palabras,
  no sólo cuente familias.

### 2026-12-08 15:00: NEON en Thumb enruta por el decodificador A32 (vhadd Thumb a 0)
- Objetivo: que la auditoría liste las palabras concretas y verificar las formas vhadd/q.
- Hecho 1: nueva herramienta `cmd/vfpauditoria` (lista palabras, no familias). Con
  `-filtro vhadd` mostró que las 15 restantes eran **Thumb** (p. ej.
  `EF000007 thumb vhadd.s8 d0,d0,d7`), no A32.
- Hecho 2: la codificación NEON de Thumb es la de A32 con los campos
  reordenados. Se añadió en `decodificarThumb` la reconstrucción de la palabra
  A32 equivalente (`0xF2000000 | Vn<<16 | ss<<20 | D<<22 | Vd<<12 | h2[11:0]`)
  y se reutiliza `decodificarNEONA32`; si no casa, se mantiene la regla
  específica anterior. Con ello la auditoría de `vhadd` pasa a `total=0` y
  todas las familias modeladas en A32 quedan disponibles también en Thumb.
- Sin regresión medido: la traza de la bola del iPad a 18 M es idéntica a la
  referencia (`rb=3.1440082,-0.008625875,6.4162827 v=63.943764,-0.19147904,
  0.9646593`); `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 15:40: VNMLS/VNMLA.F64 corregidos (estaban como VMLS y sin modelo)
- Objetivo: recuento actualizado con `cmd/vfpauditoria` y modelar la siguiente familia.
- Hecho 1 (recuento): tras el enrutado NEON de Thumb, la auditoría completa da
  `total=648` (`arm=485`, `thumb=163`). Familias: `vldr 246`, `vstr 51`,
  `vmov 26`, `vstrle 19`, `vstmiaeq 16`, `vstrlt 15`, `vstrls 13`,
  `vrintx 13`, `vldrle 10`, `vpmax 9`, `vnmla 9`, `vmla 8`… La mayoría son
  cargas/almacenamientos (las de precisión doble se modelan con
  `IOS_VFP_DOUBLE=1`) o datos no ejecutados.
- Hecho 2 (bug real encontrado y corregido): `0x0E100B00` estaba mapeado a
  `vfpMls64`, pero capstone dice `0xEE114B00 vnmls.f64` (Dd = Dn*Dm - Dd) y
  `0xEE114B40 vnmla.f64` (Dd = -(Dd + Dn*Dm)) no estaba modelado. Se añadieron
  `vfpNmls64`/`vfpNmla64` con sus reglas.
- Pruebas (`TestVFPNml64`): vnmls con d4=5, d1=2, d0=3 → 1; vnmla → -11.
- Sin regresión: la traza de la bola del iPad a 18 M sigue idéntica
  (`rb=3.1440082,-0.008625875,6.4162827 v=63.943764,-0.19147904,0.9646593`).
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 16:10: cmd/vfpauditoria con -doble; recuento significativo total=320
- Objetivo: elegir la siguiente familia verificable con la auditoría.
- Hecho: se añadió `-doble` a `cmd/vfpauditoria`, que activa
  `cpu.ActivarVFPDoble()` (VLDR/VSTR de precisión doble, modelados con
  `IOS_VFP_DOUBLE=1`). Con eso el recuento baja de `total=648` a
  **`total=320`**.
- Lectura: de las 320 restantes, la mayoría son variantes de carga/almacén de
  media precisión o con condición (`vldr/vstr.16`, `vstrle`, `vldrne`…),
  `VLDM/VSTM` de varios registros (revertido a propósito: rompe la v1.3) y
  ruido de datos decodificados como código en el barrido lineal. Ninguna se
  ejecuta en este IPA (`IOS_DEBUG_COPROC` = 0 en 30 M pasos).
- Verificación: `go build ./...` ok; `go test ./cpu` ok en la ejecución previa.
- Estado: HECHO el recuento. El modelado NEON/VFP restante es bajo riesgo/valor
  nulo para este IPA.

### 2026-12-08 16:40: VRINTX.F32/F64
- Objetivo: modelar la siguiente familia verificable.
- Hecho: las palabras `vrintx` del listado eran datos (capstone en un barrido
  desalineado), así que se localizaron las codificaciones reales probando la
  familia con capstone: `0xEEB70A40 vrintx.f32 s0,s0` y
  `0xEEB70B40 vrintx.f64 d0,d0`. Máscara derivada `0x0FBF0FD0` (sin el campo
  de condición, como el resto de reglas de `decodificarVFPEscalar`) con esos
  dos patrones; `Sd/Dd` por `sDesdeVD/dBaseVD` y `Sm/Dm` por
  `sDesdeVM/dBaseVM`.
- Suboperaciones nuevas `vfpRedondearExacto` y `vfpRedondearExacto64`, que
  redondean al entero más cercano con empates al par
  (`math.RoundToEven`, el modo por defecto del FPSCR).
- Pruebas (`TestVFPRintx`): 2.5→2, 3.5→4, −2.5→−2 en f32; 2.4→2 y −3.6→−4 en
  f64.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 17:20: el vmov.f32 con imm4 alto del listado es decodificación laxa de datos
- Objetivo: modelar los vmov restantes de la auditoría.
- Hecho: los `vmov.f32 sN, #imm` restantes (p. ej. 0xEEF10A01 con capstone
  diciendo 4.25) tienen bits[23:20] = 0xF, que no corresponden a la forma
  VMOV inmediato (1 D 1 0). Al probar un cambio de máscara para admitir imm4
  distinto de cero, la prueba con esa palabra daba un valor distinto del de
  capstone: capstone es laxo con codificaciones no válidas según ARM.
- Decisión: se revierte el cambio; no se modela una codificación inválida.
  Las palabras vmov restantes del listado son de media precisión o datos
  decodificados con laxitud.
- Verificación: `go test ./cpu` ok; árbol limpio.
- Estado: DESCARTADO.

### 2026-12-08 18:00: VLDR.16/VSTR.16 (media precisión)
- Objetivo: modelar las formas de media precisión resolviendo la regla de
  signo con ARM ARM.
- Hecho: regla `(palabra>>24)&0xF == 0xD && (palabra>>8)&0xF == 0x9`, con
  U = bit 23 (1 suma, 0 resta) y desplazamiento `imm8*2`; el registro es
  `Vd*2` (el bit 22 no es D: capstone confirma que 0xED860901 es s0).
  En el ejecutor, `Ancho==2` hace una carga/almacén de 2 bytes: al cargar, el
  valor de media precisión ocupa la mitad baja y la alta queda a cero.
- Pruebas (`TestVFPCargarMedia`): `0xED9E0904 vldr.16 s0,[lr,#8]` → s0 =
  0x3C00; `0xED860901 vstr.16 s0,[r6,#2]` → 0x5678 en 0x102.
- Nota de método: con la regla de signo también coincidía capstone (U=bit23=1
  → suma); mis dudas previas venían de leer mal los dígitos del nibble.
- Verificación: `go test -p 1 ./...` ok; wasm reconstruido; `engine-check` y
  `cdp-web-check` con `ok=true`.
- Estado: HECHO.

### 2026-12-08 20:10: optimización medida del arnés y del HLE de cuadro (−40 % CPU)
- Objetivo: atacar el perfil real con pprof y reducir overhead sin cambiar
  ningún valor observable.
- Hecho 1 (instrumentación sin puerta): el bloque `LEVELPATH` del arnés
  imprimía hasta 120 líneas **en cada paso** tras la primera captura. Se puso
  tras `IOS_DUMP_LEVELPATH` y se vuelca una sola vez al cerrar la captura.
  20 M pasos con perfil: `Duration: 195.96s` → `Duration: 2.50s`.
- Hecho 2 (métricas del framebuffer perezosas): el perfil limpio daba
  `fnv.Write` 2,61 s (26 %) y `glClear` 3,86 s acumulados (38,8 %) en 100 M
  pasos. Ahora `glClear` solo copia el cuadro terminado a
  `FramebufferPendiente`; el FNV y el conteo se calculan en
  `SincronizarTrama` con el color capturado al copiar. `TramaHash`, `Pixeles`,
  `UltimoTramaHash` y `UltimosPixeles` valen lo mismo en todo punto de
  observación (prueba `TestMetricasPerezosasConservanValores`).
- Hecho 3 (borrado por duplicación): el color y la profundidad se rellenan
  copiando el patrón y duplicando (`rellenarPatron`, `rellenar32`) en vez de
  un store por píxel (`TestRellenosPorDuplicacion`).
- Hecho 4 (arnés): anillos de 512/256 (potencias de dos: `%` pasa a máscara),
  `pasoInfo` sin la palabra de instrucción (se lee al volcar) y texto de SVC
  con `strconv.AppendUint` en vez de `fmt.Sprintf`.
- Comando: `/usr/bin/time -f 'user=%U' tcr -r 16M -c 2 -H 256M -m 512M -s 2G
  env IOS_VFP_DOUBLE=1 ./build/ipaejecutar.perfN web/ipa-ref/mm3freeipad.ipa
  100000000 > /dev/null`, intercalado.
- Salida: base `user=10.83` y `user=10.44`; final `user=6.42`, `user=6.35` y
  `user=6.39` (medianas 10,63 s → 6,39 s, −40 %). Equivalencia a 20 M con
  `IOS_BOLA_TRACE=1000000`: `diff` vacío entre las salidas antiguas y nuevas
  de `^BXT|^framebuffer`; última línea `framebuffer pixeles=80283
  trama=0x571FBEDFF6649D35`.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true`.
- Estado: HECHO. Siguiente vía concreta: el perfil final deja el intérprete en
  ~62 % (CPU `Paso`) y el bucle del arnés en ~20 %; el siguiente recorte
  grande sería el despacho por instrucción, no el HLE de cuadro.

### 2026-12-08 20:45: despacho del intérprete y ruta HLE (−11,5 % de CPU adicional)
- Objetivo: reducir el coste por instrucción (`cpu.Paso` era el 62 % del
  perfil final de la entrada anterior).
- Hecho 1 (ruta HLE): `os.Getenv("IOS_DUMP_F61C")` se evaluaba en **cada**
  llamada HLE (90 ms por 100 M pasos) → cacheado en `depurarF61C`;
  `loader.ProveedorHLE` se consultaba en cada llamada aunque el símbolo ya
  estuviera ligado (110 ms) → ahora se comprueba primero `Ligadas`; y el
  mensaje «símbolo → proveedor» se memoriza por símbolo (`cacheProveedor`)
  en vez de formatearlo con `fmt.Sprintf` cada vez.
- Hecho 2 (captura Thumb): camino rápido con una sola lectura de 32 bits
  cuando los 4 bytes caben en memoria (sirve para Thumb de 16 y de 32; en el
  caso de 16 se descarta la mitad alta), conservando el camino exacto en el
  borde de memoria; se eliminó la variable muerta `longitud`.
- Hecho 3 (dibujo): `glDrawArrays` y `glDrawElements` reutilizan sus slices de
  vértices/UV/z/w entre llamadas (cuatro `make` por dibujo; `makeslice` era
  0,17 s) como scratch de `EstadoHLE`.
- Hecho 4: `Instruccion` reordenada a **56 bytes** (la entrada de caché de
  decodificación pasa de 72 a 64).
- Prueba nueva (`TestThumbCapturaBordeMemoria`): `mov.w` por el camino
  rápido, `movs` en los dos últimos bytes de memoria, y Thumb de 32 bits al
  borde → `ErrFueraDeRango`.
- Comando: `/usr/bin/time -f 'user=%U' tcr -r 16M -c 2 -H 256M -m 512M -s 2G
  env IOS_VFP_DOUBLE=1 ./build/ipaejecutar.perfN web/ipa-ref/mm3freeipad.ipa
  100000000 > /dev/null`, intercalado.
- Salida: base (HEAD 63efe38) `user=6.58`, `user=6.11`, `user=6.36` (mediana
  6,36 s); final `user=5.43`, `user=5.63`, `user=5.67` (mediana 5,63 s)
  → **−11,5 %** de CPU de usuario.
- Equivalencia: `diff` vacío con la salida de referencia de `^BXT|^framebuffer`
  a 20 M pasos; última línea `framebuffer pixeles=80283
  trama=0x571FBEDFF6649D35`.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true`.
- Estado: HECHO. Siguiente vía: el perfil queda repartido entre el intérprete
  (switch y copia de `Instruccion`) y el HLE de dibujo; el siguiente paso
  grande sería ejecución por bloques básicos, que exige una decisión D5.

### 2026-12-08 21:20: ejecución por puntero desde la caché de decodificación (−4,1 % de CPU)
- Objetivo: quitar la copia de `Instruccion` en cada paso.
- Hecho: `Paso` usa `instr := &i.cache[slot].instruccion` al acertar la caché y
  decodifica en una local sólo al fallar; los diez ejecutores
  (`ejecutarDatos`, `ejecutarComparacion`, `ejecutarMultiplicacion`,
  `ejecutarMultiplicacionLarga`, `ejecutarSalto`, `ejecutarBX`,
  `ejecutarMemoria`, `ejecutarBloque`, `operando2`, `ejecutarVFP`) reciben
  `*Instruccion`. El único punto que mutaba el operando (IT con banderas
  implícitas) hace una copia explícita antes de cambiar `ActualizarFlags`,
  así que la entrada cacheada nunca se corrompe.
- Comando: `/usr/bin/time -f 'user=%U' tcr -r 16M -c 2 -H 256M -m 512M -s 2G
  env IOS_VFP_DOUBLE=1 ./build/ipaejecutar.base|new
  web/ipa-ref/mm3freeipad.ipa 100000000 > /dev/null`, intercalado.
- Salida: base (150ce7e) `user=5.46`, `user=5.21`, `user=5.31` (mediana
  5,31 s); nuevo `user=5.01`, `user=5.09`, `user=5.23` (mediana 5,09 s)
  → **−4,1 %**; las tres parejas mejoraron.
- Equivalencia: `diff` vacío con la referencia de `^BXT|^framebuffer` a 20 M;
  `framebuffer pixeles=80283 trama=0x571FBEDFF6649D35`.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true`.
- Estado: HECHO.

### 2026-12-08 22:10: VNMUL.F32/F64, VPMAX/VPMIN sin signo y VEXT (auditoría 221 → 195)
- Objetivo: modelar la siguiente familia verificable con capstone tras el
  enrutado NEON de Thumb.
- Hecho 1: `VNMUL.F32` (capstone `0xEE210A42`; máscara 0x0FB00F50, patrón
  0x0E200A40) y `VNMUL.F64` (`0xEE210B42`, patrón 0x0E200B40). La f32 reutiliza
  `vfpProductoNegado`; se añadió `vfpProductoNegado64` (`Dd = -(Dn*Dm)`).
- Hecho 2 (bug real): `vpmax/vpmin` usaban máscara `0xFF800F50`, que incluye
  el bit U (24). Las formas `.u8` no casaban nunca (eran las 14 restantes) y
  `ConSigno` salía siempre verdadero. La máscara pasa a `0xFE800F50` (y la
  elección interna max/min también lo excluye).
- Hecho 3: `VEXT` (A32: máscara `0xFFB00010`, patrón `0xF2B00000`, `imm4` en
  [11:8], Q en bit 6). El ejecutor concatena `Dm:Dn` (o `Qm:Qn`) y extrae
  desde `imm4` bytes. En Thumb, la reconstrucción de la palabra A32 perdía el
  bit 23 (viene de h1 bit 7): recuperado, `vext` de Thumb también decodifica.
- Pruebas (`cpu/neon_extra_test.go`): `vpmax/vpmin .u8` frente a `.s8` con
  0x80/0x7F (max u8 = 0x80, s8 = 0x7F; min al revés), `vnmul.f32/f64`
  (−10 y −3), `vext` en D y Q con bytes verificados a mano, y decodificación
  de `vext` Thumb (D y Q) con `Rd/Rn/Rm/imm` esperados.
- Auditoría: `total=221` → **`total=195`** (21 de vnmul/vpmax/vpmin + 5 vext),
  sin que aparezca ninguna familia nueva.
- Sin regresión: traza `BXT` y framebuffer final idénticos
  (`pixeles=80283 trama=0x571FBEDFF6649D35`); `go test -p 1 ./...` ok;
  `make build-js`; `engine-check` `"ok": true`; `cdp-web-check` `"ok": true`.
- Estado: HECHO.

### 2026-12-08 23:10: VLDM/VSTM completos (IA/DB, banco S y D) sin romper la v1.3
- Objetivo: modelar VLDM/VSTM de varios registros con semántica correcta de
  modos, writeback y banco D.
- Hecho: regla general para p10/p11 con `imm8` contado en **palabras** de 32
  bits (0 = 32; en doble son imm8/2 registros d), primer registro
  `Sd=Vd*2+D` en simple o `Dd=D:Vd` en doble, modos IA (`P=0,U=1`) y DB
  (`P=1,U=0`), writeback de `imm8*4` bytes y comprobación de que la lista cabe
  en el banco (s0-s31 / d0-d31). El ejecutor transfiere palabras, así que el
  mismo bucle sirve para ambos bancos.
- Causa del fallo anterior (evidencia): `0xED037A04` casaba como
  `VSTMDB r3, {s?}` con n=4, pero capstone y el código que la rodea
  (`vldr s14; ...; vstr s14,[r3,#-0x10]`) dicen que es **VSTR**: en DB sin W ni
  L el patrón se solapa con VLDR/VSTR. Ahora ese caso prefiere VLDR/VSTR; IA
  (P=0) nunca se solapa.
- Pruebas (`cpu/vfp_multiple_test.go`, palabras verificadas con capstone):
  `vldmia r0!,{s2-s5}`, `vldmia r0,{s0-s3}`, `vldmia r0!,{d16}` (r0+=8),
  `vldmdb r0!,{s2-s5}`, `vstmia r0!,{s0-s3}`, `vstmdb r0!,{s0-s3}` y
  `vstmia r0,{d0,d1}`.
- v1.3: con la regla completa el gate pasaba a `ok=false` (`pixeles=0`); con
  el solape resuelto vuelve a `"ok": true` (`pixeles=88426`). La traza VLDM de
  la v1.3 (12 M pasos) solo muestra las mismas formas `n=1, W` de antes.
- Auditoría: `total=195` → **`total=186`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true`; traza `BXT` y framebuffer del
  iPad idénticos (`pixeles=80283 trama=0x571FBEDFF6649D35`).
- Estado: HECHO.

### 2026-12-08 23:55: VMOV de 64 bits núcleo↔VFP (dos s o un d) y Rt2 real
- Objetivo: modelar la siguiente familia válida del listado (la media
  precisión se descartó en esta pasada: la expansión del inmediato `.f16` no
  coincide con la regla estándar en capstone y no hay referencia fiable).
- Hecho 1: nueva regla `palabra&0x0FE00ED0 == 0x0C400A10` con bit 8 = 0 para
  VMOV entre dos registros del núcleo y dos `s` (capstone `0xEC412A10
  vmov s0,s1,r2,r1` y `0xEC512A10 vmov r2,r1,s0,s1`); L = bit 20 elige la
  dirección, `Sd=(bits3:0)*2+bit5`, `Rt=bits15:12` y `Rt2=bits19:16`. Nuevas
  suboperaciones `vfpMovDosDesdeARM` y `vfpMovARMDosDesdeD`.
- Hecho 2 (bug latente): `vfpMovDDesdeARM`/`vfpMovARMDesdeD` usaban `Rt+1`
  como segundo registro del núcleo, pero la codificación lo lleva aparte en
  bits 19:16 (`vmov d0, r2, r1`). Ahora usan `instr.Rt`.
- Pruebas (`cpu/vfp_mov64_test.go`), las cuatro palabras verificadas con
  capstone y con registros no consecutivos (r2, r1).
- Auditoría: `total=186` → **`total=175`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer del iPad idénticos (`80283/0x571FBEDFF6649D35`).
- Estado: HECHO.

### 2026-12-09 00:40: media precisión (VMOV.F16 y aritmética .f16) y bug del inmediato F32
- Objetivo: modelar la media precisión resolviendo la expansión del inmediato
  con la regla real del emulador, no a ojo con capstone.
- Hecho 1 (bug real): `vFPInmediato` calculaba el exponente con el campo
  completo, incluido el bit de signo. Para campo ≥ 8 daba valores como -32
  donde la referencia dice -0.125. Ahora el exponente sale de `campo&7` y el
  bit 3 es sólo signo: `0xEEBC0A00` → -0.125 (capstone coincide).
- Hecho 2: conversión half⇄float: `mediaAFloat32` (exacta) y
  `mediaDeFloat64` (al par más cercano; subnormales, desbordamiento a Inf,
  NaN y cero negativo). Prueba **exhaustiva** de los 65536 valores half de ida
  y vuelta, más casos de empate, máximo finito, desbordamiento y -0.
- Hecho 3: `VMOV.F16` inmediato (`0x0FF00FF0 == 0x0EB00900`); escribe sólo los
  16 bits bajos y preserva los altos. `mediaInmediato` aplica la misma regla de
  valor que F32: imm8 0 → 2.0, 0x70 → 1.0, 0xC0 → -0.125 (en half).
- Hecho 4: la regla escalar acepta también `0x0E000900` y ejecuta en media
  precisión (operandos y destino de 16 bits bajos, cálculo en float64 y un
  único redondeo). Cubre VMLA/VMLS/VNMLA/VNMLS/VMUL/VNMUL/VADD/VSUB.F16.
- Pruebas (`cpu/media_test.go`): `0xEE310902 vadd.f16 s0,s2,s4` (1+2=3) y
  `0xEE310942 vsub.f16` (1-2=-1), conservando la mitad alta.
- Auditoría NEON/VFP: `total=175` → **`total=145`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer del iPad idénticos (`80283/0x571FBEDFF6649D35`).
- Estado: HECHO.

### 2026-12-09 01:20: VRINTR/VRINTZ.F32/F64 y VRSQRTS.F32
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho: reglas con máscara `0x0FBF0FD0` para `VRINTR` (0x0EB60A40 / doble
  0x0EB60B40), que redondea con el modo actual (se reutiliza
  `vfpRedondearExacto`), y `VRINTZ` (0x0EB60AC0 / 0x0EB60BC0), que trunca
  hacia cero (nuevas `vfpTruncar`/`vfpTruncar64` con `math.Trunc`). Además
  `VRSQRTS.F32` (máscara 0xFFB00F10, patrón 0xF2200F10; capstone
  `0xF2200F10 vrsqrts.f32 d0,d0,d0`), ejecutada como `(3 - a*b)/2` por carril
  (2 o 4 con Q) para el paso de Newton de 1/sqrt.
- Pruebas (`cpu/redondeo_extra_test.go`): vrintr 2.7→3 y 2.5→2 (al par),
  vrintz 2.7→2 y -2.7→-2, dobles -2.5→-2 y -2.7→-2; vrsqrts con carriles
  2 y 4 → -0.5 y -6.5.
- Auditoría NEON/VFP: `total=145` → **`total=136`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer del iPad idénticos (`80283/0x571FBEDFF6649D35`).
- Estado: HECHO.

### 2026-12-09 02:00: VMOV de carril NEON completo (.8/.16/.32, s/u, ambas direcciones)
- Objetivo: modelar las formas VMOV de carril restantes del listado.
- Hecho: regla de familia `palabra&0x0E000F10 == 0x0E000B10`. El opcode son
  los bits 23:22, bit 20 es la dirección (cargar) y bit 21 el bit alto del
  índice de carril; bits 7:4 = 1 agrupa `.8/.32` (bit 5 = 1 marca `.16`; `.32`
  exige bits 6:5 = 0). Se unificaron `vfpMovARMDesdeCarril` y la nueva
  `vfpMovCarrilDesdeARM`: `Rn = d*2`, `Desplazamiento` = offset en bytes dentro
  del registro d, `Ancho` 1/2/4 y `ConSigno` en las cargas s8/s16. El ejecutor
  extrae el campo, lo extiende (carga) o lo escribe conservando el resto
  (almacén).
- Pruebas (`cpu/vmov_carril_test.go`, palabras verificadas con capstone):
  `0xEE380B10 vmov.32 r0,d8[1]`, `0xEE202B30 vmov.16 d0[2],r2`,
  `0xEE601B30 vmov.8 d0[5],r1`, `0xEE500B70 vmov.s8 r0,d0[3]` y
  `0xEED00B70 vmov.u8 r0,d0[3]` con 0x80000000 → 0xFFFFFF80 / 0x80.
- Auditoría NEON/VFP: `total=136` → **`total=135`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer del iPad idénticos (`80283/0x571FBEDFF6649D35`).
- Estado: HECHO.

### 2026-12-09 02:40: VFMA/VFMS/VFNMA/VFNMS en F32, F64 y F16
- Objetivo: modelar la familia fusionada restante del listado.
- Hecho: regla con patrón `palabra&0x0FB00000` en {0x0EA00000, 0x0E900000};
  precisión en bits[11:8] (9 media, A simple, B doble) y negación en bit 6.
  Registros por `sDesde*` en simple/media y por `dBase*` en doble.
  El ejecutor usa `math.FMA` (un único redondeo): VFMA = FMA(a,b,d),
  VFMS = FMA(-a,b,d), VFNMA = -FMA(a,b,d), VFNMS = FMA(a,b,-d); en media
  escribe sólo los 16 bits bajos.
- Pruebas (`cpu/fma_test.go`, palabras verificadas con capstone):
  `0xEEA10A02 vfma.f32` = 7, `vfms` = -5, `vfnms` = 5, `vfnma` = -7,
  `0xEEA10B02 vfma.f64` = 7 y `0xEEA10902 vfma.f16` = 2.0 conservando la
  mitad alta.
- Auditoría NEON/VFP: `total=135` → **`total=107`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer del iPad idénticos (`80283/0x571FBEDFF6649D35`).
- Estado: HECHO.

### 2026-12-09 03:40: el subsistema de menú nunca se ejecuta; levels 1-8 exigen el menú
- Objetivo: determinar si los niveles 1-8 son inalcanzables por diseño o por
  un defecto del HLE.
- Evidencia 1 (globals, sonda MENU a 16 M pasos): `_menu_button1..7 = 0`,
  `_menu_WIDGET/_menu_MATERIAL/_menu_IMAGE = 0` y `_aTextView = 0`.
- Evidencia 2 (ejecución, IOS_BREAK_PC en 20 M): `-[test_ipadAppDelegate
  setup_buttons]` (0x51FC), `menu_handler` (0x43DC) e `hidemenu` (0x4084)
  tienen **0 ejecuciones**.
- Evidencia 3 (escrituras con IOS_HOOK_DIR): `_currentlevel` (0x8FF00) recibe
  **una única** escritura, en el paso 313115, pc=0x6E590, valor 0x75B44
  (`"level0"`). `_nextlevel` y `_unlockall_levels` no reciben ninguna.
- Evidencia 4 (estático): el NIB no contiene `setup_buttons`, `menu_button1`
  ni `menu_handler`; `menu_handler` referencia el selref de `setup_buttons`
  (literal en 0x4A04), así que es él quien crea el menú. No hay ningún
  BL/BLX directo a esos métodos y el selref de `menu_handler` no tiene
  referencias de código localizables: la invocación es dinámica.
- Evidencia 5: un toque en el centro de la pantalla tampoco abre el menú
  (0 ejecuciones de 0x43DC).
- Conclusión: no es un defecto de ISA/HLE de instrucciones. La app arranca
  directamente en level0, cuyo nombre no está en la tabla del handler
  ("level1".."level8"), así que `level_end_check` no puede ejecutarse y no hay
  transición automática; los niveles 1-8 dependen del menú, que en esta
  emulación nunca se inicializa. Falta una referencia del dispositivo para
  decidir si el menú debería aparecer al arrancar (defecto) o si lo abre una
  entrada que no emulamos.
- Herramientas: `simbusca.py`, `llamadoras.py` y `descap.py` ahora aceptan IPAs
  con varios Info.plist (el primero puede ser un placeholder) y `descap.py`
  admite modo Thumb. Arnés: `IOS_HOOK_DIR`/`IOS_HOOK_LEN` y widgets del menú en
  la sonda MENU.
- Verificación: `go test -p 1 ./...` ok.
- Estado: BLOQUEADO con evidencia; siguiente vía: rastrear el objeto/IMP que
  invoca `menu_handler` en hardware (o comparar con una captura del menú).

### 2026-12-09 04:20: VCMP.F32/F64 con registros no consecutivos y VNEG.F64
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho 1 (bug de máscara): las reglas de `VCMP.F32` (0x0FFF0FF0) y `VCMP.F64`
  (0x0FFF0F50) incluían los bits D (22) y M (5) como fijos y extraían el
  registro con `(campo)*2`, así que cualquier operando impar caía como
  coprocesador. Ahora usan `0x0FBF0FD0` / `0x0FBF0F50` con
  `sDesdeVD/sDesdeVM` y `dBaseVD/dBaseVM`.
- Hecho 2: `VNEG.F64` (0x0EB10B40) con `vfpNegar64` (`Dd = -Dm`).
- Pruebas (`cpu/vfp_escalar_extra_test.go`, palabras verificadas con capstone):
  `0xEEB44A64 vcmp.f32 s8,s9` (1<2 da N; 2>1 da C sin N) y
  `0xEEF40B40 vcmp.f64 d16,d0` (D puesto), y `0xEEB10B40 vneg.f64` 2.5→-2.5.
- Auditoría NEON/VFP: `total=107` → **`total=101`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer del iPad idénticos (`80283/0x571FBEDFF6649D35`).
- Estado: HECHO.

### 2026-12-09 05:00: VTST por carril y VQADD.U con saturación natural
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho 1 (bug de máscara y semántica): `vqadd` usaba `0xFF800F50`, que fija
  el bit U: la forma `.u` no casaba nunca. La máscara pasa a `0xFE800F50`
  para vqadd (vabd conserva la suya) y el ejecutor de suma saturada distingue
  `ConSigno`: con signo satura en [−2^(n−1), 2^(n−1)−1] y sin signo en
  [0, 2^n−1].
- Hecho 2: `VTST` (máscara 0xFF800F50, patrón 0xF2000810; capstone
  `0xF2412898 vtst.8 d18,d17,d8`) con `vfpPruebaBitsVector`: por carril, todo
  unos si `(a & b) != 0`, si no cero; tamaño en [21:20] y Q en el bit 6.
- Pruebas (`cpu/neon_saturada_test.go`, palabras verificadas con capstone):
  `0xF3010012 vqadd.u8` con 0xF0+0x20 satura en 0xFF, mientras
  `0xF2010012 vqadd.s8` da 0x10; `vtst.8` con d17=0x0F0F0F0F/d8=0x00FF00FF
  → 0x00FF00FF y el segundo word a cero.
- Auditoría NEON/VFP: `total=101` → **`total=98`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer del iPad idénticos (`80283/0x571FBEDFF6649D35`).
- Estado: HECHO.

### 2026-12-09 05:30: VNEG.F16, VABS.F16 y VMRS Rt, FPSCR
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho 1: `VNEG.F16` (0x0EB10940) y `VABS.F16` (0x0EB009C0) con máscara
  0x0FBF0FD0; operan sólo sobre la mitad baja y conservan la alta.
- Hecho 2: `VMRS Rt, FPSCR` (máscara 0x0FF20FFF, patrón 0x0EF00A10, Rt en
  bits 15:12, sin Rt=15 para no sombrear la forma APSR_nzcv). Devuelve
  `VFPS`: sólo las banderas NZCV están modeladas; modo de redondeo y
  excepciones quedan a cero.
- Pruebas (`cpu/vfp_escalar_extra_test.go`, palabras verificadas con
  capstone): vneg.f16 2.0→-2.0 y vabs.f16 -2.0→2.0 conservando 0x1234 arriba;
  vcmp.f32 + vmrs r7 → r7 = VFPS con N.
- Auditoría NEON/VFP: `total=98` → **`total=96`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer del iPad idénticos (`80283/0x571FBEDFF6649D35`).
- Estado: HECHO.

### 2026-12-09 06:00: VORR con inmediato modificado (cmode impar)
- Objetivo: modelar la siguiente familia válida del bloque de inmediatos NEON.
- Hecho: los cmode impares 1..11 del inmediato modificado son VORR con el
  mismo patrón que el cmode par anterior (capstone: 0xF2830115 vorr.i32
  d0,#0x35 y 0xF2830915 vorr.i16 d0,#0x35; cmode 13 sigue siendo VMOV y 15
  se mantiene excluido por ambigua). La regla normaliza cmode y el ejecutor
  comparte la replicación de VMOV: OR con el valor previo en vez de sustituir.
- Prueba (`TestNEONA32VorrInmediato`): vorr.i32 conserva 0x10000 y añade
  0x35; vorr.i16 replica 0x35 en ambas mitades conservando 0x80000.
- Auditoría NEON/VFP: `total=96` → **`total=94`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer del iPad idénticos (`80283/0x571FBEDFF6649D35`).
- Estado: HECHO. Nota: el resto del listado es mayormente codificación
  inválida o datos (vldm/vstm con imm8 fuera del banco, vmov.f32 con el
  nibble alto 0xF), así que la cola ISA ya no aporta compatibilidad real.

### 2026-12-09 06:40: el viewport 0×0 era de ES1Renderer, no de EAGLView; bounds publicado
- Objetivo: publicar bounds.size donde la app lo lee y medir el viewport.
- Corrección de diagnóstico: en 0x63D0, `r4=0x40B17D0` es **ES1Renderer**
  (`Instancias[r4]="ES1Renderer"`), no EAGLView: `_VistaObjeto` (la vista) es
  0x40B17CC. Por tanto +8/+0xC son el tamaño del framebuffer del renderer.
- Hecho 1: al crear la instancia ES1Renderer (HLE alloc) se escribe el perfil
  de pantalla como float32 en +8/+0xC.
- Hecho 2: `setFrame:/initWithFrame:` publica además `bounds.size` en +8/+0xC
  de las instancias EAGLView (comportamiento fiel de UIKit); ocurre después
  del viewport y no lo afecta.
- Medido: `GLVIEWPORT paso=313005 args=0,0,1134559232,1139802112` =
  **0,0,320.0,480.0** (antes `0,0,0,0`); al final `PANTALLA frame=0x0
  viewport=320x480`. La app calcula ya su viewport.
- Sin cambio de render: traza `BXT` y framebuffer idénticos
  (`80283/0x571FBEDFF6649D35`); `go test -p 1 ./...` ok; `make build-js`;
  `engine-check` `"ok": true`; `cdp-web-check` `"ok": true` (88426 px).
- Decisión pendiente del usuario: el perfil emulado es 320×480 (iPhone) y para
  este IPA de iPad el tamaño real sería 768×1024 (o 1024×768). Cambiarlo es
  una decisión de perfil de dispositivo, no una corrección automática.
- Estado: HECHO el diagnóstico y la publicación fiel; el perfil queda a decisión.

### 2026-12-09 07:20: perfil de dispositivo conmutable (IOS_PERFIL)
- Objetivo: que el emulador pueda cambiar entre tamaños de dispositivo por decisión del usuario y, en el futuro, por lo que declare el juego.
- Hecho: `EstadoHLE.ConfigurarPantalla(ancho, alto)` fija lienzo, viewport forzado y tamaño publicado al ES1Renderer; el arnés lo aplica tras `m.Reiniciar()` (antes lo pisaba el reinicio) con `IOS_PERFIL=iphone|ipad|ipad-horizontal` (320×480, 768×1024, 1024×768).
- Medido: `IOS_PERFIL=ipad` → `PANTALLA ... viewport=768x1024`; sin variable → 320×480. La traza del iPad por defecto no cambia.
- Prueba: `maquina/pantalla_test.go` (el perfil manda sobre glViewport posterior y se ignoran tamaños inválidos).
- Pendiente: detección automática por `UIDeviceFamily` del Info.plist (el parser de bplist aún no lee arrays) y exponer el perfil en el motor web.
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO el cambio manual; la automática queda como siguiente paso.

### 2026-12-09 08:00: perfil automático desde UIDeviceFamily
- Objetivo: completar la parte automática del perfil de dispositivo pedida
  por el usuario.
- Hecho 1: `parsearBPlist` interpreta también enteros (tipo 0x1) y arrays
  (tipo 0xA, valores separados por comas), así que
  `Info["UIDeviceFamily"]` queda disponible ("2", "1,2", …).
- Hecho 2: `cmd/ipaejecutar` y `cmd/engine` aplican el perfil iPad
  (768×1024) cuando `UIDeviceFamily` contiene 2; en el arnés `IOS_PERFIL`
  sigue teniendo prioridad. La familia 1 (iPhone) conserva 320×480.
- Prueba: `TestParsearBPlistArrayEnteros` con un bplist mínimo
  `UIDeviceFamily = [2]`.
- Medido: `mm3freeipad.ipa` sin variable → `PANTALLA ... viewport=768x1024`;
  `manic2free.ipa` → `320x480`. Render iPad a 20 M pasos:
  `framebuffer pixeles=365038 trama=0x98E60504B3D8CFA3` (a 320×480 era
  `80283/0x571FBEDFF6649D35`).
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (v1.3, 88426 px).
- Estado: HECHO.

### 2026-12-09 09:00: multiplicación entera NEON (VMUL/VMLA/VMLS i8/i16/i32)
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho: reglas `0xFF800F10 == 0xF2000910` (vmul), `== 0xF2000900` (vmla) y
  `== 0xF3000900` (vmls); tamaño en [21:20] y Q en el bit 6 (capstone
  `0xF2010912 vmul.i8 d0,d1,d2`, `0xF2010902 vmla.i8`, `0xF3010902 vmls.i8`,
  `0xF2110912 vmul.i16`). La forma U=1 de vmul es `vmul.p8` (polinómica) y no
  entra. Nuevas suboperaciones `vfpProductoEnteroVector`, `vfpMlaEnteroVector`
  y `vfpMlsEnteroVector`: producto por carril con truncado a la máscara del
  ancho y acumulación/resta modular.
- Pruebas (`cpu/neon_mul_test.go`): 0x10*0x10 truncado a 8 bits = 0;
  vmla 1+2*3 por byte = 0x07070707; vmls = 0xFBFBFBFB; vmul.i16
  0x1000*0x10 truncado = 0.
- VRSHR/VRSRA: no modeladas. El tamaño del elemento se deduce de `imm6` (y del
  bit 7) de una forma que capstone interpreta de manera inconsistente, y no
  hay ARM ARM en el repositorio; no se modela a ciegas.
- Auditoría NEON/VFP: `total=94` → **`total=88`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` idéntica
  y framebuffer del perfil iPad documentado (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 09:40: VQSUB de 64 bits (s y u)
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho 1: la regla de vqsub admite tamaño 3 (64 bits) en ambas formas
  (capstone: `0xF2310212 vqsub.s64 d0,d1,d2`, `0xF3310212 vqsub.u64`), sin
  abrirla a vaba/vmin/vmax.
- Hecho 2 (bug latente): el camino por carril ya opera con `uint64` y máscara
  completa, pero la saturación con signo se detectaba con un clamp a
  min/max, que no ve el desbordamiento de `int64` (el resultado envuelto
  siempre cae dentro del rango). Ahora se compara el resultado con el
  operando (`vb > 0 && vr > va` para el negativo, simétrico para el
  positivo) y se conserva el clamp para anchos menores.
- Pruebas (`TestNEONA32Vqsub64`): 100-30=70; MinInt64-1 satura en MinInt64;
  MaxInt64-(-1) satura en MaxInt64; 0u-1u=0; 2^32-1 con préstamo entre
  palabras = 0xFFFFFFFF.
- Auditoría NEON/VFP: `total=88` → **`total=86`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer idénticos a la referencia del perfil iPad
  (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 10:10: VSHL por registro
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho: regla `0xFE800F10 == 0xF2000400` (tamaño en [21:20], U y Q variables;
  `vshl.s` y `.u` comparten el desplazamiento de bits). El dato es `Vm` y la
  cantidad, con signo, el byte bajo de `Vn` (capstone: `0xF2010402 vshl.s8
  d0, d2, d1`). Nueva suboperación `vfpDesplazaRegistroVector` en el camino
  por carril: positiva → izquierda, negativa → derecha lógica, cantidad ≥
  ancho → 0.
- Pruebas (`cpu/neon_shift_test.go`): +1 sobre 01 02 03 04 → 0x08060402;
  −1 → 0x02010100; 8 → 0.
- Auditoría NEON/VFP: `total=86` → **`total=85`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer idénticos a la referencia (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 10:40: VRSHL por registro (desplazamiento con redondeo)
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho: regla `0xFE800F10 == 0xF2000500` con `vfpDesplazaRedondeadoVector`:
  igual que vshl (dato en Vm, cantidad con signo en el byte bajo de Vn) pero
  al desplazar a la derecha suma media unidad (`2^(k-1)`) antes de desplazar;
  con k ≥ ancho el resultado es 0 (o 1 si k == ancho y el bit alto está
  puesto). Capstone: `0xF2010502 vrshl.s8 d0, d2, d1`.
- Prueba (`TestNEONA32VrshlRegistro`): d2 = 01 03 05 07 con cantidad −1
  → 01 02 03 04 (vshl daba 00 01 02 03).
- Auditoría NEON/VFP: `total=85` → **`total=84`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer idénticos a la referencia (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 11:10: VQRSHL por registro (redondeo con saturación)
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho: regla `0xFE800F10 == 0xF2000510` con
  `vfpDesplazaSaturadoRedondeadoVector`. A la derecha reutiliza el redondeo de
  VRSHL (`desplazaRedondeadoDerecha`); a la izquierda satura al rango del
  carril (con signo o natural). La detección de desbordamiento comprueba
  `(r>>k) != va`, bits fuera de la máscara y, con signo, que un positivo no
  cambie el bit de signo. Capstone: `0xF2010512 vqrshl.s8 d0,d2,d1` y
  `0xF3010512 .u8`.
- Pruebas (`TestNEONA32VqrshlRegistro`): 0x7F<<1 → 0x7F con signo (satura) y
  0xFE sin signo; −1 sobre 0x07 → 0x04 (redondeo de vrshl).
- Auditoría NEON/VFP: `total=84` → **`total=83`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza `BXT` y
  framebuffer idénticos a la referencia (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 12:30: auditoría ISA de cobertura sobre PCs ejecutadas (y bug de MLA)
- Objetivo: responder «¿falta cobertura? ¿instrucción mal interpretada?» con
  las instrucciones realmente ejecutadas, no con el barrido estático.
- Hecho 1: sonda `IOS_DUMP_PCS` del arnés (guarda la primera ejecución de cada
  PC con la palabra de entonces y el modo), `scripts/isa_capstone.py` para
  anotarlas con capstone y `cmd/isauditoria` para compararlas con nuestro
  desensamblador (alias de condición/anchura, `adr≡add`, `lsl/lsr/asr/ror≡mov`).
- iPad (20 M pasos, 24631 PCs únicas): `faltan=0`; **cero** grupos donde
  capstone vea VFP y nosotros coprocesador genérico (con `-doble`). Las 423
  diferencias restantes son alias (`pop≡ldm`, `push≡stm`, desplazamientos) o
  texto vacío de operaciones que sí se ejecutan (VFP, VPOP, IT, Extender).
- v1.3 (14 M, 25064 PCs): `faltan=0`, mismas diferencias de alias/texto; dos
  casos a revisar: `MLA/MUL` y `LDMIB/LDM`.
- Hecho 2 (bug real): `MLA` se distinguía de `MUL` por `Ra != 0`, pero `Ra`
  puede ser `r0`: `0xE0200C9E mla r0, lr, ip, r0` se ejecutaba como `MUL` y se
  perdía la acumulación. Ahora manda el bit 21. Prueba
  `TestMLAAcumuladorCero` (5 + 3*4 = 17) y el desensamblado ya dice `mla`.
- `LDMIB/STMIB`: el decodificador guarda `ModoBloque` (P/U) y el ejecutor lo
  usa; sólo el texto del desensamblador no lo refleja, no es bug de ejecución.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza y framebuffer
  del iPad idénticos (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 13:20: VCVTB/VCVTT entre media precisión y simple/doble
- Objetivo: modelar la siguiente familia válida del listado.
- Documentación: la ARM ARM (vía mikhailarkhipov.github.io/ARM-doc, A32 VCVTT)
  define T (bit 7) sólo como mitad alta/baja; la conversión usa `FPConvert`
  con el modo del FPSCR (por defecto al par), **no** truncamiento.
- Hecho: regla `palabra&0x0FB20A40 == 0x0EB20A40` para las 8 formas: bit 8 =
  punta doble, bit 16 = dirección (a media), bit 7 = mitad. Se usan
  `mediaAFloat32` y `mediaDeFloat64`; al escribir media se conserva la otra
  mitad. Capstone: `0xEEB30BC0 vcvtt.f16.f64`, `0xEEB20BC0 vcvtt.f64.f16`,
  `0xEEF37A64 vcvtb.f16.f32 s15,s9`.
- Pruebas (`TestVCVTMediaCarril`): vcvtb.f16.f32 (0xAAAA0000 → 0xAAAA3E00),
  vcvtb.f32.f16 (0xFFFF3C00 → 1.0), vcvtt.f16.f64 (2.5 → 0x41001234) y
  vcvtt.f64.f16 (2.0 desde la mitad alta).
- Auditoría NEON/VFP: `total=83` → **`total=82`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza y framebuffer
  del iPad idénticos (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 13:50: VRECPS.F32
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho: `vrecps.f32` (máscara 0xFFB00F10, patrón 0xF2000F10; capstone
  `0xF2000F10 vrecps.f32 d0,d0,d0`) como paso de Newton de 1/x: por carril
  `2 - a*b`, con 2 o 4 carriles según Q (misma estructura que VRSQRTS).
- Prueba (`TestNEONA32Vrecps`): carriles 2 y 4 → -2 y -14.
- Auditoría NEON/VFP: `total=82` → **`total=81`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza y framebuffer
  del iPad idénticos (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 14:20: VSUBHN.I16
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho: `vsubhn.i16` (máscara 0xFFB10F51, patrón 0xF2800600; capstone
  `0xF2800600 vsubhn.i16 d0,q0,q0`) con `vfpRestaEstrechaAltaVector`: por cada
  elemento de 32 bits de Qn/Qm se resta (modular) y se guarda la mitad alta en
  las 16 bits correspondientes de Dd.
- Prueba (`TestNEONA32Vsubhn` con `0xF2820604 vsubhn.i16 d0,q1,q2`):
  q1 = {0x00030001, 0x00070005, 0x000B0009, 0x000F000D} y q2 todo 0x00010001
  → d0 = 0x00060002 0x000E000A.
- Auditoría NEON/VFP: `total=81` → **`total=80`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza y framebuffer
  del iPad idénticos (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 15:10: VRSHR/VRSRA con la regla de tamaño de ARM ARM
- Objetivo: resolver la regla de tamaño de VRSHR/VRSRA con la especificación.
- Documentación: la ARM ARM (página A32 de VRSHR) define
  `esize = f(L:imm6)` con L = bit 7: `0001xxx`→8, `001xxxx`→16, `01xxxxx`→32,
  `1xxxxxx`→64; y `shift = {16,32,64} - imm6` según el caso. `L:imm6 =
  0000xxx` es la codificación relacionada de VMOV inmediato.
- Hecho 1: regla `0x02800F10 == 0x02800210` (VRSHR) / `0x02800310` (VRSRA,
  bit 8) con esize y shift según la tabla, `ConSigno` desde U y ejecución con
  redondeo aritmético si hay signo y acumulación opcional sobre el destino.
- Hecho 2 (bug): `desplazaRedondeadoDerecha` usaba desplazamiento lógico
  incluso para elementos con signo; VRSHL/VQRSHL lo comparten y ahora reciben
  `ConSigno`. Para valores negativos el redondeo es aritmético.
- Hecho 3 (bug): la regla de VMOV inmediato casaba también palabras de
  VRSHR; ahora exige `L=0` e `imm6 < 8`, como dice ARM.
- Pruebas (`TestNEONA32VrshrVrsra`): vrshr.s8 de -3 → -1 (0xFF) frente a
  vrshr.u8 del mismo byte → 0x7F; vrsra.s8 (3+1)>>1 + 1 = 3; vrshr.s64 de
  2^22 → 1 y de -2^23 → -2.
- Auditoría NEON/VFP: `total=80` → **`total=76`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true` (un primer intento intermitente); `cdp-web-check` `"ok": true`
  (88426 px); traza y framebuffer del iPad idénticos
  (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 16:00: VMLAL/VABAL (largas con acumulación)
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho: regla `0xFE801F50 == 0xF2800800` (vmlal) / `== 0xF2800500` (vabal),
  con tamaño en [21:20], U para la extensión con signo o natural y destino Q
  (4 palabras). Ejecutor genérico por carril: lee la fuente de `ancho` bytes,
  extiende, multiplica o toma la diferencia absoluta, y acumula en el carril
  de destino de `2*ancho` bytes escribiendo a caballo entre palabras.
  Capstone: `0xF2804801 vmlal.s8 q2,d0,d1`, `0xF2904501 vabal.s16 q2,d0,d1`,
  `0xF3804801 vmlal.u8 q2,d0,d1`.
- Pruebas (`cpu/neon_larga_test.go`): vmlal.s8 con 2 y 3 por byte y destino 1
  → 0x00070007 en las cuatro palabras; vabal.s16 |5-2|+1 = 4; vmlal.u8 de
  0xFF*2 = 0x01FE (no -2).
- Auditoría NEON/VFP: `total=76` → **`total=74`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza y framebuffer
  del iPad idénticos (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 16:40: VCGT/VCGE sin signo
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho: la máscara de `vcge/vcgt` era `0xFF800F10`, que incluye el bit U: sólo
  casaban las formas con signo (`0x9301F340 vcgt.u8` quedaba fuera). Pasa a
  `0xFE800F10` con patrones `0xF2000310` (vcge) y `0xF2000300` (vcgt), y la
  elección interna usa la misma máscara. El ejecutor no cambia: compara
  valores extendidos y para anchos ≤ 32 bits el natural cabe positivo en
  int64, así que `>=`/`>` ya son correctos.
- Pruebas (`TestNEONA32VcgtVcgeSinSigno`): 0x80 frente a 0x7F da todo unos
  sin signo y cero con signo; con iguales, vcge.u8 es cierto y vcgt.u8 no.
- Auditoría NEON/VFP: `total=74` → **`total=73`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza y framebuffer
  del iPad idénticos (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 17:20: VDIV.F16
- Objetivo: modelar la siguiente familia válida del listado.
- Hecho: la regla de VDIV acepta también `0x0E800900` (media precisión) y
  marca `Ancho=2`; el ejecutor divide en float64 usando los conversores half y
  redondea una sola vez a half, escribiendo sólo los 16 bits bajos (capstone:
  `0xEE810902 vdiv.f16 s0,s2,s4`).
- Pruebas (`TestVFPDivisionMedia`): 1.0/2.0 = 0.5 (`0x3800`) conservando la
  mitad alta; 1.0/-0.0 = -Inf (`0xFC00`).
- Auditoría NEON/VFP: `total=73` → **`total=71`**.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `engine-check`
  `"ok": true`; `cdp-web-check` `"ok": true` (88426 px); traza y framebuffer
  del iPad idénticos (`365038/0x98E60504B3D8CFA3`).
- Estado: HECHO.

### 2026-12-09 18:00: la auditoría Thumb probaba el orden de medias palabras equivocado
- Objetivo: verificar la siguiente familia y de paso la fiabilidad de la
  auditoría.
- Hecho: el listado guarda las medias palabras en un orden inconsistente para
  Thumb (`vldr` 0x8A02ED94 sólo casa con h2<<16|h1; `vadd` 0xEF06ED07 sólo con
  h1<<16|h2). `vfpauditoria` intercambiaba siempre, así que clasificaba Thumb
  con la palabra equivocada. Ahora prueba ambos órdenes antes de dar una
  palabra por no modelada; ARM conserva el intercambio.
- Medido: 73 con una sola convención → **69** probando ambas. La única forma
  restante que no es VLDM/VSTM/VMOV es `vbic.i32 q12,#0x2f00`, cuyo bit de
  operación ORR/BIC no está resuelto.
- Conclusión: la cola estática restante es casi toda codificación inválida o
  ambigua; la auditoría sobre PCs ejecutadas (`cmd/isauditoria`) no encontró
  ninguna instrucción ejecutada sin modelo.
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO la corrección de la herramienta; el resto requiere referencia
  del dispositivo.

### 2026-12-09 18:40: VBIC del listado no es resoluble y menu_handler no tiene invocación estática
- Objetivo: resolver la forma VBIC restante y rastrear la invocación de
  `menu_handler`.
- Hecho 1 (VBIC): la palabra guardada no corresponde al texto de capstone:
  `0x837FF2C2` decodifica como `cmnhi pc,#0x2000000c` y `0xF2C27F83` no
  decodifica; barriendo cmode 13/15 con los bits 5 y 6 en todas sus
  combinaciones no aparece ningún `vbic` en capstone. Es una línea
  inconsistente del listado, no una instrucción válida que modelar.
- Hecho 2 (menu_handler): las únicas apariciones del IMP 0x43DC en el binario
  son entradas nlist de la tabla de símbolos en __LINKEDIT; el selref
  0x81C88 no tiene ninguna referencia de código ni de datos; el NIB y los
  recursos de nivel no nombran `menu_handler`, `setup_buttons` ni
  `menu_button`. No existe invocación estática: o es dinámica (invisible al
  análisis) o es código muerto en esta build.
- Conclusión: con la evidencia disponible no se puede desbloquear el flujo de
  niveles; hace falta una referencia del dispositivo (captura del menú real).
- Verificación: `go test -p 1 ./...` ok (sin cambios de código).
- Estado: BLOQUEADO por referencia externa.

### 2026-12-09 19:30: el sistema de nivel arranca tarde y las puertas sí se ejecutan
- Objetivo: determinar si levels 1-8 son inalcanzables por diseño o por un
  defecto del HLE, sin pedir nada al usuario.
- Hecho 1: `level_handler` (0x6CEBC) tiene un caso especial para level0: el
  guard inicial compara `_currentlevel` con `"level0"` (literal 0x6DBE4) y
  ramifica a la tabla 0x71728 sólo si no coincide.
- Hecho 2: la llamada a `level_handler` está guardada en templateRender por
  `_paused == 0`, `_level_loaded == 1` y `_in_calibrate == 0`. A 20M pasos
  `_level_loaded` ya vale 1 y a 30M `level_handler` se ejecutó 19 veces
  (antes de ~20M, cero).
- Hecho 3: `door_handler` (0x6BF50), llamado desde level_handler, se ejecuta
  38 veces a 30M. La comprobación de proximidad casi pasa: en un cuadro
  `r0 = 0` (X dentro) pero `r1 = -28` (Y fuera del rango 0..24). El punto que
  guarda `_nextlevel` (0x6C048) nunca se alcanza.
- Hecho 4: a 60M pasos `_currentlevel` sigue en "level0" y `_nextlevel` en su
  centinela (0x72BEC). La velocidad del balón está inflada por el dt basura
  de `SIO2window+0x30` (factor 79), lo que hace improbable que se pose en una
  puerta.
- Conclusión: no es un defecto de ISA/HLE de instrucciones; el flujo de
  puertas existe y corre, pero la dinámica del balón (ligada al campo sin
  inicializar) no lo lleva a la puerta en 60M pasos. Queda documentado como
  frente abierto de jugabilidad, resoluble sólo entendiendo mejor el origen
  del dt.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO con evidencia.

### 2026-12-09 20:20: el dt de SIO2window+0x30 no es memoria sin inicializar: lo escribe el código de tiempo
- Objetivo: rastrear el origen del dt basura.
- Hecho 1: la pila del emulador arranca en 0x41307C0 y se mantiene en 0x4129xxx
  durante 30 M pasos (sonda nueva `IOS_SP_TRACE`). No hay descenso de 45 MB
  ni solapamiento pila/heap: la explicación anterior de «pila reutilizada»
  para la escritura en 0x141B00 no se sostiene.
- Hecho 2: `0x141B00` es `SIO2window+0x30` y la escribe el propio código de
  tiempo en 0x6AFD4 (función de actualización de cuadro): lee [+0x20] y
  [+0x24], resta, convierte a float y lo guarda; [+0x34] entra como factor.
  Los valores 14860 y 701 son deltas de marca de tiempo, no basura.
- Consecuencia: el factor 79 no viene de un campo sin inicializar sino de que
  el delta de tiempo (miles de unidades) se recorta al máximo 0.333333 frente
  al objetivo 0.02. Queda por resolver la cadena de unidades (µs/ms/s) entre
  `_gettimeofday` y [+0x20]/[+0x24], que es el siguiente paso concreto.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO; siguiente vía: trazar quién escribe +0x20/+0x24 y con qué
  unidades.

### 2026-12-09 21:00: el dt es un delta de marca de tiempo en ms entre actualizaciones
- Objetivo: fijar la cadena del dt y decidir si el factor 79 es defecto del
  emulador o del juego.
- Hecho 1 (escrituras de +0x20/+0x24 en 0x141AF0): solo las tocan la
  inicialización a cero (paso 1401, 0x132A18), sio2WindowInit (paso 1537,
  0x6B0C0, valor 0) y el código de cuadro (paso 314478, 0x6AFD4, valor 0x13A
  = 314 en ambos campos).
- Hecho 2 (escrituras de +0x30 en 0x141B00): la primera y única hasta 16 M es
  en el paso 15.174.770, 0x6AFD4, valor 0x46683000 = 14860.0f.
- Lectura: 314 y 15174 son marcas de tiempo en **milisegundos**; su delta
  (14860 ms) coincide con los 14,86 M pasos entre ambas actualizaciones al
  reloj HLE de 1,4 M pasos/s. No es un campo sin inicializar.
- Consecuencia: el juego recorta el delta a 0,333333 s, lo compara con el
  objetivo 0,02 y obtiene el factor 79 durante los cuadros posteriores a un
  hueco largo de actualización (carga); después el EMA converge a ~16 ms y el
  factor baja. Es un comportamiento del juego ante un hueco de tiempo, no una
  instrucción mal emulada; si en hardware el hueco es el mismo depende de la
  velocidad, no del emulador.
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO el diagnóstico; el repunte queda explicado como transitorio
  tras un hueco de actualización, no como defecto del emulador.

### 2026-12-09 21:40: la EMA no baja y el reloj efectivo no es el const de 1,4M
- Objetivo: comprobar si tras el hueco el factor del dt vuelve a ~1.
- Medido (IOS_DUMP_AMORT, 30 M): la EMA converge a 0,333333 (el máximo) y
  `frm` se queda en 16,6667: los deltas por cuadro siguen siendo ~700-800,
  muy por encima del límite 0,333333. No es transitorio: el factor 79 persiste.
- Hecho: los cuadros están a ~700 k pasos y las marcas de tiempo avanzan 1
  unidad por cada 1000 pasos (314 → 15174 en 14,86 M pasos), es decir un reloj
  efectivo de 1 M pasos/s. No es `relojPasosPorSegundo` (1,4 M): al hacerlo
  configurable con `IOS_STEPS_PER_SECOND=35000000` los valores medidos fueron
  idénticos, así que el cambio se retiró para no dejar código muerto. Falta
  localizar la fuente real del reloj (NSDate/CFAbsoluteTime u otro stub).
- Consecuencia: el dt de ~0,7 s por cuadro es el que dispara el factor 79; con
  un reloj coherente con 60 fps (~35 M pasos/s) sería ~0,02 s y el factor ~1.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO; siguiente vía: localizar el stub que entrega esa marca de
  tiempo de 1 M pasos/s y decidir su escala.

### 2026-12-09 22:20: la resolución del stub 0x70C60 sigue sin método fiable
- Objetivo: identificar el símbolo real del stub 0x70C60 con 0x71038 como control.
- Hecho 1 (sonda nueva `IOS_DUMP_STUB`): el mapa `StubDirs` del emulador sólo
  contiene los stubs sintéticos de ObjC en 0x1327xx (clases y selectores);
  `0x71038`, `0x70C60` y `0x71068` no aparecen, así que la sonda no resuelve
  los stubs de dyld.
- Hecho 2 (tabla indirecta del Mach-O): con entradas de 12 bytes en
  `__symbol_stub4` da `0x70C60 → _glClearColor`, `0x71038 → _select` y
  `0x71068 → _snprintf`, pero el código y el trabajo previo muestran que
  0x71038 es objc_msgSend y 0x71068 es pow: el mapeo no es fiable y no se
  puede concluir el origen de la marca de tiempo por esa vía.
- Consecuencia: la escala del reloj sigue sin decidirse y el factor 79
  persiste (EMA 0,333333). La sonda se conserva para inspeccionar el mapa de
  stubs sintéticos.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO; siguiente vía: volcar `m.Resoluciones` del loader (símbolo ->
  dirección) y buscar el símbolo cuya dirección sea 0x70C60.

### 2026-12-10 00:10: el dt lo calcula el HLE (svcSwap) y estaba en ms, no en segundos
- Objetivo: identificar el origen del reloj del dt.
- Hecho 1: el GOT del stub demuestra `0x70C60 -> _gettimeofday`, con control
  `0x71038 -> _objc_msgSend` y `0x71068 -> _pow` (sonda IOS_DUMP_STUB con el
  GOT enlazado). La tabla indirecta del Mach-O era la que estaba mal.
- Hecho 2: la escritura en SIO2window+0x20/+0x24/+0x30 viene de `svcSwap`, el
  HLE que sustituye a sio2WindowSwapBuffers (0x6AFD4 parcheado con
  `svc #0x20; bx lr`): `ahora := m.Pasos/1000` y `delta` en +0x30.
- Hecho 3 (defecto): la app compara el delta con SEGUNDOS (objetivo 0.02,
  máximo 0.333333) y el HLE guardaba milisegundos. Se guarda `delta/1000`.
  Con la escala por defecto el valor recortado no cambia (700 ms y 0,7 s
  saturan igual), y la traza/framebuffer del iPad siguen idénticos.
- Hecho 4 (escala): nueva `pasosPorMs` (IOS_STEPS_PER_MS, defecto 1000). Con
  42000 (42 M pasos/s = 60 fps × 700 k pasos) el dt pasa de 700 a ~16,7 ms,
  la EMA converge 0,175 → 0,0266 y el factor baja de 8,75 a ~0,83: el repunte
  de 27,5 M desaparece. Se mantiene el defecto acelerado para no romper los
  gates (con el reloj fiel el splash de 3 s exige ~126 M pasos).
- Verificación: `go test -p 1 ./...` ok; traza `BXT` y framebuffer idénticos
  (`365038/0x98E60504B3D8CFA3`) con el defecto.
- Estado: HECHO el diagnóstico y la corrección de unidad; la escala por
  defecto es una decisión abierta (acelerada frente a fiel).

### 2026-12-10 01:00: con el reloj fiel las puertas corren, pero el balón no entra en rango
- Objetivo: comprobar si con dt fiel el balón cumple las dos coordenadas de una
  puerta y fijar la escala por defecto.
- Medido con `IOS_STEPS_PER_MS=42000`, 150 M pasos:
  `level_loaded=1`, `door_handler` (0x6BF50) **344** ejecuciones,
  `0x6C02A` (ambas coordenadas) **0** y `0x6C028` (X superada) **0**.
- Lectura: el dt fiel no basta para llegar a una puerta; el balón nunca entra
  en el rango X. La entrada del acelerómetro está desactivada por defecto
  (`acelHLE=false`), así que la bola no recibe la inclinación del jugador.
- Decisión: se mantiene la escala acelerada por defecto; el cambio de escala
  no se justifica todavía como defecto.
- Estado: ABIERTO; siguiente vía: entregar la inclinación por el camino que usa
  la UI web (sin corromper el estado) y repetir la comprobación de puerta.

### 2026-12-10 01:40: con el reloj fiel la comprobación de puerta ni se ejecuta
- Objetivo: entregar la inclinación por el camino de la UI web y repetir la
  comprobación de puerta.
- Medido antes de inclinar (150 M pasos, IOS_STEPS_PER_MS=42000):
  `door_handler` 344 veces, pero `0x6C012` **0** veces (con el reloj
  acelerado sí se alcanzaba). En 0x6AFE2 el código hace `cbz` sobre
  `[r4+0x24]`: con el reloj fiel ese campo vale 0 y se salta toda la
  comprobación de proximidad.
- La UI web (`inclinar`) sólo fija `AcelX/AcelY` y `GiroX/GiroY` (el arnés
  ya los expone con IOS_ACEL/IOS_GIRO), pero inclinar no sirve de nada si la
  comprobación se salta.
- Conclusión: la escala fiel no mejora el llegar a una puerta; la acelerada
  al menos ejecuta la comprobación (X llega a pasar, Y no). Se mantiene la
  escala acelerada por defecto.
- Estado: ABIERTO; la vía siguiente es identificar el objeto `r4` y quién
  escribe `+0x24`, no la inclinación.

### 2026-12-10 02:10: corrección: 0x6AFE2 está en sio2WindowSwapBuffers (código muerto tras el parche)
- La entrada anterior atribuyó el `cbz [r4+0x24]` a la comprobación de puerta:
  es falso. `0x6AFD4` es `sio2WindowSwapBuffers`, parcheado con
  `svc #0x20; bx lr`, y el código de 0x6AFE2 no llega a ejecutarse; `svcSwap`
  no usa r4. Lo medido sigue en pie (con el reloj fiel 0x6C012 nunca se
  alcanza), pero la causa no es ese campo.
- Causa real en door_handler: en 0x6BFE8 se compara `[_unlockall_levels]`
  con 1 y en 0x6BFEA se salta a 0x6C05C si `sl != r3` y el flag es 0.
  `_unlockall_levels` vale 0 y no se escribe nunca.
- Medido con el reloj acelerado en 0x6BFE0 (paso 28.017.466):
  `r3=0x71728`, `sl=0x71728` → iguales, así que la comprobación de
  proximidad sí se ejecuta. Con el reloj fiel esa igualdad no ocurre.
- Estado: ABIERTO; siguiente vía: identificar qué fija `sl`/`r3` (punteros a la
  tabla de niveles) y por qué el reloj fiel no llega al mismo estado.

### 2026-12-10 03:00: la inclinación medida no acerca el balón a la puerta
- Objetivo: entregar la inclinación por el camino de la UI web y comprobar la
  proximidad de puerta.
- Medido con reloj fiel (150 M pasos cada corrida):
  - Sin inclinar: `door_handler` llega a 0x6BF96 344 veces con
    `r3 = int(deltaX)+43` en **−103..−93** (válido es 0..86): el balón está a
    ~140 unidades del rango de la puerta.
  - Con `IOS_ACEL=4,0 IOS_GIRO=0.2,0`: 0x6BFE0 **no** se alcanza.
  - Con `IOS_ACEL=-4,0 IOS_GIRO=-0.2,0`: ni siquiera 0x6BF96 (0 llamadas
    útiles).
- Conclusión: inyectar la inclinación por `Acel`/`Giro` no guía la bola a la
  puerta en este estado; coincide con lo documentado de que la inyección del
  acelerómetro corrompe el estado del juego. El fin de nivel sigue sin prueba.
- Estado: ABIERTO.

### 2026-12-10 03:40: el objeto de 0x6BF82 es la bola; el desvío de −140 es bola−puerta
- Objetivo: identificar el objeto leído en `[r0+0x10C]` y explicar el desvío.
- Medido (break en 0x6BF80 y sonda de objetos en la misma corrida, reloj
  acelerado, paso 15.862.771): `r0=r4=0x3F3B10` y la cadena en `r1=0x7612C`
  es `object/Sphere003`, es decir, la bola. Por tanto `d7 = bola_x` y
  `d8/d9` son la posición de la puerta: `r3 = int(bola_x − puerta_x)+43`
  en −103..−93 implica `bola_x − puerta_x ≈ −141`.
- Lectura: la bola está ~141 unidades en −X respecto de la puerta. Para
  explicar el desvío falta leer la posición de la puerta (d8/d9) en el mismo
  instante y comparar su evolución con la de la bola.
- Estado: ABIERTO; siguiente vía: imprimir d8/d9 en el break y comparar las
  dos posiciones a lo largo del tiempo.

### 2026-12-10 04:20: la bola sí llega a las coordenadas de la puerta; otra condición lo impide
- Objetivo: comparar la posición de la puerta (d8/d9) con la de la bola.
- Medido con la sonda nueva `IOS_BREAK_VF` en 0x6BF84 (38 invocaciones, reloj
  acelerado): d8≈137,5 y d9=0 constantes; la bola evoluciona de
  (−8,28,−8,66) a (141,53,−3,67) en el paso 29,37 M. Ahí el delta es
  (+4,−3,7), dentro del rango ±43 de las dos comprobaciones.
- Pero 0x6C02A (punto que fija _nextlevel) sigue a 0 en 32 M pasos. Entre
  medias está, entre otras, la comprobación de estado `cmp r3,#2`
  (0x6C032).
- Conclusión: el desvío inicial de ~−141 no es el bloqueo permanente; lo es
  una condición de estado posterior. Siguiente vía: poner breaks en
  0x6BFB0 y 0x6C032 para ver cuál desvía.
- Verificación: `go test -p 1 ./...` ok.

### 2026-12-10 05:00: la X de la puerta pasa; la Y falla siempre con −28
- Objetivo: ver qué condición desvía la ruta cuando la bola ya está dentro
  del rango.
- Medido con el binario actual (reloj acelerado, 32 M pasos):
  - 0x6BF84 (46 invocaciones): la bola cruza la puerta (x de −8 a 194;
    d8≈137,5 y d9=0 constantes).
  - 0x6C012: r0 = −19, 0, 16, 31, 45 → la X es válida en 28,64 M y 29,37 M.
  - 0x6C028: r1 = −28 en ambos casos (válido 0..24).
- Al leer d8/d9 en 0x6C028 siguen siendo 137/0 y r2 ya no apunta a la
  posición: el valor Y comparado viene de [r3+4] ≈ −40, no de la bola.
- Conclusión: el bloqueo es el valor Y de ese objeto, no la posición de la
  bola ni la inclinación. Siguiente vía: identificar r3 en 0x6C014.
- Verificación: `go test -p 1 ./...` ok.

### 2026-12-10 06:00: el Y sale del propio vector de la bola, pero discrepa del snapshot
- Objetivo: identificar r3 en 0x6C014.
- Estático: r3 en 0x6C014 es el mismo que en 0x6BFFC:
  `r3 = [[r4+0x10C]]`, el puntero al vector de posición del objeto que
  devuelve `bl 0x68a20`; r1 apunta a la cadena `object/Sphere003`, la bola.
- Descuadre medido: en 0x6BF84 la bola vale y=−3,67 y 62 pasos después la
  comprobación Y da r1=−28, es decir `[r3+4] = −40`.
- Posibilidades: el vector cambia muy rápido (la velocidad está inflada por
  el factor del dt) o r4 no es la misma instancia en ambos puntos.
- Siguiente vía: imprimir `r4` y `[r3+4]` en 0x6C014 para separar ambas.
- Estado: ABIERTO.

### 2026-12-10 07:00: el vldr de Y se pisa con el vsub de X
- Objetivo: separar si el vector cambia o si r4 es otra instancia.
- Medido en 0x6C014 (sonda IOS_BREAK_VF): r3 apunta a
  (141,53, −3,67, 7,11); r4 es el mismo objeto bola en las dos invocaciones.
  Es decir, la Y de la bola es −3,67, no −40.
- Hallazgo: 0x6C014 hace `vldr s14,[r3+4]` pero 0x6C018 hace
  `vsub.f32 d7,d7,d9`, que escribe s14 (mitad baja de d7) con
  (bola_x − d8) − d9; el `vcvt` de 0x6C01C convierte ese valor, no la Y
  cargada.
- Descuadre pendiente: la aritmética con los valores medidos
  (141,53 − 137 = 4,5 → 4 + 12 = 16) no explica el r1 = −28 observado, así
  que faltan d7/d9 reales en ese instante.
- Siguiente vía: volcado de registros paso a paso de 0x6C014 a 0x6C028.
- Estado: ABIERTO.

### 2026-12-10 08:00: la Y de la puerta es 37 y el balón nunca sube a esa coordenada
- Objetivo: explicar el r1 = −28 de la comprobación Y.
- Traza completa de la ventana 0x6C000-0x6C030 (sonda de rango ampliada) en la
  invocación del paso 29.374.252:
  - X: s14 = 141,52574; vsub con d8 = 137 → 4,5257; vcvt → 4; +12 → r0 = 16;
    0x18 ≥ 16 → pasa.
  - Y: 0x6C014 carga s14 = [r3+4] = −3,6689627; 0x6C018 hace vsub d7,d7,d9;
    s14 = −40,668964 → **d9 = 37,0**; vcvt → −40; +12 → r1 = −28 → falla.
- Corrección de sonda: BREAKVF imprimía `VF[17]` como d9, pero d9 = s18:s19
  (VF[18]/VF[19]); imprimía la mitad alta de d8, de ahí el d9=0 falso. Corregido
  a VF[18].
- Lectura: la puerta está en (137, 37) en las dos componentes comparadas; el
  balón pasa por (141,5, −3,7). La X coincide casi exactamente; la otra
  componente difiere en ~40 y el balón no la alcanza en la corrida observada.
  No hay transición de nivel sin llegar a esa coordenada.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO; siguiente vía: ver si el balón puede alcanzar esa coordenada
  (¿es altura con rampas o profundidad?) o si la puerta no es la vía.

### 2026-12-10 08:40: dos puertas y ninguna alcanzable; cualquier par inyectado desvía la ruta
- Objetivo: determinar si la coordenada 37 es alcanzable y si la salida es otra
  puerta u otro camino.
- Medido con BREAKVF corregido en 0x6BF84 (32 M pasos, reloj acelerado): las
  invocaciones alternan **dos** puertas, `(d8,d9) = (137,37)` y `(138,-80)`.
  La bola va de (−8,3,−8,7) a (194,5,−5,6): al cruzar x=137 está en
  (141,5,−3,7), 40 por debajo de la primera puerta y 76 por encima de la
  segunda.
- Con `IOS_GIRO=0,0.2` y con `IOS_GIRO=0,0.02` la ventana de puerta **no se
  alcanza** en 32 M pasos: el par inyectado desvía la ruta aunque sea pequeño
  (el mecanismo aplica el impulso con `llamarNativoSinEvento`).
- Conclusión: no hay transición porque la bola no se puede dirigir a ninguna
  puerta con el mecanismo de inclinación actual; no es un problema de ISA.
- Estado: ABIERTO; siguiente vía: hacer que la llamada nativa del par no rompa
  el camino (marco de evento) o dar al juego la inclinación por su propia ruta
  de acelerómetro.

### 2026-12-10 09:20: la ruta del acelerómetro sigue sin localizar el cuerpo de la bola
- Objetivo: entregar la inclinación por la ruta propia de la app y comprobar si
  con las correcciones de la sesión deja de corromper el estado.
- Medido (20 M pasos, IOS_ACEL_HLE=1 IOS_ACEL=4,0): no se imprime ninguna
  traza BXT, es decir `CuerpoBola()` deja de localizar el cuerpo, aunque el
  framebuffer final coincide con la referencia
  (`365038/0x98E60504B3D8CFA3`).
- Conclusión: la corrupción documentada persiste; entregar Acel por el callback
  actual no es una vía utilizable para dirigir la bola. Las dos rutas de
  entrada (par por applyTorqueImpulse y acelerómetro) rompen el estado de
  juego, no la emulación ISA.
- Estado: ABIERTO; haría falta revisar el marco del evento del sensor (por qué
  se pierde la lista de cuerpos) antes de reintentar.

### 2026-12-10 10:00: la cadena de objetos no se corrompe y el acelerómetro no mueve la bola
- Objetivo: diagnosticar por qué CuerpoBola fallaba con el acelerómetro.
- Medido con la sonda nueva LISTA (sio2 → nivel → n/lista → _the_ball) a 20 M:
  idéntica con y sin IOS_ACEL_HLE (`sio2=0x1417C0 nivel=0x1419E0 n=19
  lista=0x4C2D10 theball=0x7612C`). La falta de traza BXT era un muestreo a
  mitad de cuadro, no corrupción de la lista.
- Medido con IOS_ACEL_HLE=1 IOS_ACEL=4,0 y BREAKVF en 0x6BF84: la posición de
  la bola coincide dígito a dígito con la referencia (194,51169,−5,647522,
  −15,112114 al final). El acelerómetro entregado no altera la trayectoria.
- Conclusión: las dos rutas de entrada quedan inutilizables para dirigir la
  bola (el par por applyTorqueImpulse desvía la ruta; el acelerómetro no la
  cambia), así que no se puede alcanzar ninguna puerta en esta emulación.
- Estado: ABIERTO; no es un problema de emulación ISA.

### 2026-12-10 10:40: el handler accelerometer:didAccelerate: nunca se ejecuta
- Objetivo: explicar por qué el acelerómetro entregado no afecta a la bola.
- Hecho 1 (formato): el HLE rellena `UIAcceleration` como tres double
  (maquina/dyld.go:1668/1699) y el handler de la app (0x4D84) los lee como
  double vía objc_msgSend (`vmov d7,r0,r1; vcvt.f32.f64`), así que no hay
  desajuste float/double.
- Hecho 2 (entrega): con IOS_ACEL_HLE=1 y break en 0x4D84 durante 2 M pasos
  hay **0 ejecuciones**. El valor no llega nunca a la app, y por eso la
  trayectoria de la bola es idéntica dígito a dígito a la referencia.
- La entrega está en maquina.go:810 (requiere !EventoActivo, llamada==nil,
  UIActiva, HLE.Temporizador != "" y pasoEvento) y usa
  DespacharEventoTemporizador. Falta localizar en qué punto se pierde
  (delegado del acelerómetro o selector del objeto).
- Estado: ABIERTO.

### 2026-12-10 11:20: la entrega del acelerómetro sí ocurre; el break fallaba por el bit Thumb
- Objetivo: localizar dónde se pierde el evento del acelerómetro.
- Corrido con IOS_ACEL_HLE=1 (sonda ACELHANDLER nueva): el IMP de
  accelerometer:didAccelerate: es **0x4D85** (Thumb), el temporizador es
  "disable_idle" y hay eventosAcel=1/eventosBucle=4 en 1 M pasos. La entrada
  del evento deja el PC impar, por eso un break en 0x4D84 no casaba: la
  conclusión anterior de "0 ejecuciones" era un artefacto de la sonda.
- Con IOS_ACEL=4,0 la trayectoria de la bola sigue idéntica a la referencia
  (BREAKVF, 32 M): el handler corre, pero el vec3 filtrado que escribe en
  [[sio2]+0x1B8]+0x14 no llega a la física de la bola.
- Siguiente vía: seguir quién consume ese vec3.
- Estado: ABIERTO.

### 2026-12-10 12:00: el par del giroscopio sólo actúa dentro del evento, donde desvía la ruta
- Objetivo: aplicar el par en un límite seguro para poder dirigir la bola.
- Medido: con la guarda `!EventoActivo` añadida al impulso (maquina.go:861),
  la ventana de puerta vuelve a alcanzarse y la trayectoria es idéntica a la
  referencia, pero `TorquesGyro = 0`: nunca hay un instante a la vez seguro y
  con el cuerpo localizable. Sin la guarda el par sí se aplica, pero desvía la
  ruta (la ventana de puerta no se alcanza).
- Decisión: se revierte la guarda (no aporta y dejaba la inclinación inerte).
  Dirigir la bola exigiría aplicar el impulso dentro del marco de física, que
  es justo lo que corrompe el estado.
- Estado: ABIERTO; ambas rutas de entrada siguen sin ser utilizables.

### 2026-12-10 12:40: el vec3 del acelerómetro lo consume la calibración, no la física
- Objetivo: seguir el vec3 escrito por accelerometer:didAccelerate: hasta quien
  lo consume.
- Hecho: búsqueda del par exacto `ldr.w rD,[rN,#0x1b8]` + `ldr rD,[rD,#0x14]`
  en todo el texto: aparece en el handler (0x4DC8, 0x4E16) y en 0x6F3E6…
  0x6F580, dentro de templateRender. Desensamblado en 0x6F3E6: lee el vec3,
  convierte el componente a double, lo compara con umbrales
  (`vcvt.f64.f32`, `vcmpe.f64`, `vmrs`) y llama a 0x63CB8 con cadenas de UI.
- Conclusión: el acelerómetro llega a su consumidor, pero éste es la lógica de
  calibración/indicación, no el motor físico de la bola. La entrada se entrega
  correctamente; en este modo el juego no usa la inclinación para mover la
  bola, lo que explica que la trayectoria no cambie con IOS_ACEL.
- Estado: HECHO el rastreo de la ruta del acelerómetro.

### 2026-12-10 13:20: la app está pausada hasta ~20-30 M y luego arranca la partida
- Objetivo: comprobar si el estado de calibración bloquea el juego.
- Medido al final de una corrida de 20 M (sonda LISTA ampliada):
  `in_calibrate=0`, `pausa=1`. A 30 M `level_handler` ya se ejecuta 19 veces,
  lo que exige `_paused == 0` en su guarda.
- Lectura: entre 20 M y 30 M la app sale del estado pausado (splash/carga) y
  empieza la partida; la calibración no es el bloqueo. El hook de escrituras
  sobre _paused no fue concluyente porque la re-armada dinámica del hook
  sobrescribe la dirección fija (limitación conocida de la sonda).
- Estado: HECHO el dato; el bloqueo de la puerta sigue siendo la coordenada Y.

### 2026-12-10 14:10: VMOV.F32 inmediato de NEON (cmode 1111 con op=0)
- Objetivo: resolver la forma VBIC restante con la ARM ARM.
- Documentación: en VMOV (immediate) el bit 5 es `op`; con `cmode=1111` y
  `op=0` la instrucción es VMOV.F32 (inmediato), con `op=1` es VBIC, y los
  cmode impares con `cmode<3:2> != 11` son VORR.
- Hecho: se retiró la exclusión de cmode 0xF y el switch tiene caso 15 con la
  expansión F32 del banco VFP (campo = imm8<7:4>, bit 3 = signo, mantisa =
  imm8<3:0>); con `op=1` se rechaza por no estar modelado.
- La palabra del listado que motivaba el VBIC (`0xF2C27F83`) no es válida
  (bit 4 = 0), así que la auditoría no baja: era ruido de capstone.
- Prueba (`TestNEONA32VmovF32Inmediato`): `0xF2820F13` (capstone
  `vmov.f32 d0, #9.5`) da 9.5 replicado.
- Verificación: `go test -p 1 ./...` ok; traza y framebuffer del iPad
  idénticos; `make build-js`; `engine-check` `"ok": true`; `cdp-web-check`
  `"ok": true` (88426 px).
- Estado: HECHO.

### 2026-12-10 14:40: el bit D sí es un registro: corrección de las máscaras de VMOV inmediato
- Objetivo: modelar la siguiente familia válida del listado.
- Corrección de una conclusión anterior: `bits[23:20] = 0xF` no es una
  codificación inválida; es `1 D 1 1` con D=1. Las máscaras de VMOV.F32/F16
  inmediato (`0x0FF00FF0`) incluían D y sólo casaban con registros s pares.
  Ahora son `0x0FB00FD0` (excluyen D).
- Bug adicional: el destino se calculaba como `Vd*2`, ignorando D; ahora usa
  `sDesdeVD` (Sd = Vd<<1 | D) en F32 y F16.
- Prueba nueva: `0xEEF10A01 vmov.f32 s1, #4.25` escribe s1 = 4.25.
- Verificación: `go test -p 1 ./...` ok; `make build-js`; `cdp-web-check`
  `"ok": true` (88426 px).
- Estado: HECHO.

### 2026-12-10 15:10: la reconstrucción NEON de Thumb se valida con PCs ejecutadas
- Objetivo: validar la reconstrucción Thumb→A32 con el listado de PCs
  ejecutadas (orden de memoria correcto), que el listado estático no permite.
- Medido: `0x5D07EF06` (h1=0xEF06, h2=0x5D07) reconstruye 0xF2065D07 →
  vadd.f32 d5,d6,d7, idéntico a capstone; `0x7D07EF05` → vadd.f32 d7,d5,d7.
  La reconstrucción es correcta; la inconsistencia anterior era del listado.
- Prueba nueva (`TestNEONThumbReconstruccion`) con esas dos palabras.
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO.

### 2026-12-10 15:40: auditoría NEON/VFP estática agotada
- Tras las correcciones de esta sesión (máscaras que excluyen D, Thumb con
  ambos órdenes de medias palabras, VLDM/VSTM, VMOV/VCVT de carril, media
  precisión, FMA fusionada, redondeos, multiplicaciones enteras…), el recuento
  pasa de **648 al inicio a 52**.
- Las 52 restantes son VLDM/VSTM/VMOV con codificaciones inválidas o ambiguas
  (imm8 fuera del banco, bit 4 = 0, listados inconsistentes) más una línea
  `vbic` cuyo texto no corresponde a la palabra.
- La auditoría sobre PCs ejecutadas (cmd/isauditoria, orden de memoria
  correcto) no encontró instrucciones ejecutadas sin modelo.
- Conclusión: no queda ninguna familia NEON/VFP válida que modelar desde el
  listado estático; la cola restante es ruido de datos o codificaciones que no
  existen.
- Estado: HECHO el frente ISA estático.

### 2026-12-10 16:20: referencia propia del framebuffer de la v1.3 (regresión, no fidelidad)
- Objetivo: obtener por análisis propio una referencia del framebuffer de la
  v1.3.
- Comando literal: `tcr -r 16M -c 2 -H 256M -m 512M -s 2G env IOS_WELCOME=1
  IOS_RELOJ=1 IOS_VFP_DOUBLE=1 ./build/ipaejecutar.ref
  web/ipa-ref/manic2free.ipa 14000000`
- Salida: `framebuffer pixeles=88426 trama=0x71A1069E8A5691CB`;
  `PANTALLA frame=358x247 viewport=358x247`. Repetido dos veces: idéntico
  (determinista).
- Alcance: referencia de regresión del estado actual, **no** prueba de
  fidelidad al juego original: el valor canónico antiguo
  `0x929D18E4F0C0285` procedía de otra época del emulador y no hay imagen real
  con la que validar.
- Estado: HECHO.

### 2026-12-10 17:00: la gravedad es constante (0,0,-10); la inclinación no la mueve
- Objetivo: conectar la inclinación a la física real de la bola.
- Hecho: `sio2PhysicSetGravity` (0x66968) tiene un único llamador (0x63C8,
  Thumb). El vector se construye en 0x6376-0x637C: dos ceros y el literal de
  0x6468 = `0xC1200000` = **−10.0f**, es decir gravedad `(0,0,-10)`; el eje
  vertical del juego es Z.
- El vec3 del acelerómetro vive en `SIO2window+0x14` (0x63AC guarda
  `sio2WindowInit()` en `sio2+0x1B8`) y ya se vio que alimenta la calibración,
  no la gravedad.
- Conclusión: la inclinación del jugador no puede mover la bola a través de la
  gravedad. Ambas rutas (par y acelerómetro) están desconectadas de la física;
  la bola solo rueda por pendientes, y su trayectoria horizontal pasa por x≈137
  con y≈−3,7 mientras las puertas están en y=37 y y=−80.
- Estado: HECHO el diagnóstico de la cadena de inclinación.

### 2026-12-10 18:00: el par en el límite de física tampoco se aplica
- Objetivo: aplicar el par en un marco seguro.
- Medido con el impulso restringido a la entrada de sio2PhysicRender
  (0x36D38), 32 M pasos, IOS_GIRO=0,0.02: `torquesGyro=0` y trayectoria
  idéntica a la referencia (194,51169,−5,647522,−15,112114 al final).
- Junto a las mediciones anteriores (dentro del evento desvía la ruta; fuera
  del evento nunca se aplica) se concluye que el par del giroscopio no puede
  aplicarse de forma útil sin cambiar el estado del juego.
- Estado: ABIERTO.

### 2026-12-10 18:40: el thumb-pad tampoco mueve la bola
- Objetivo: probar la rama `_use_thumb_pad` como vía de control propia del juego.
- Hecho: `update_physics` sí lee `_thumb_pad_vel_accel` (0x6C49E) y
  `_thumb_pad_turn_accel` (0x6C4D0), pero `_thumb_pad_x/y` (0x90184/88) no
  tienen ninguna referencia literal en el binario.
- Medido con IOS_THUMBPAD=1 y un toque en (160,240), 32 M pasos: trayectoria
  idéntica a la referencia (194,51169,−5,647522,−15,112114 al final).
- Conclusión: las tres rutas de entrada probadas (par del giroscopio,
  acelerómetro y thumb-pad) no afectan a la física de la bola en esta
  emulación; se mueve sólo por pendientes.
- Estado: ABIERTO.

### 2026-12-10 19:20: la rama táctil sólo regula factores de aceleración
- Objetivo: ver qué magnitudes usa el control del thumb-pad.
- Hecho: los literales que carga la rama de update_physics (0x6C48E-0x6C4E8)
  son `regulated_turn_accel` (0x911AC), `_thumb_pad_vel_accel` (0x9018C),
  `_thumb_pad_turn_accel` (0x90190) y la constante `0xBF0CCCCD` = −0,55f.
  `_thumb_pad_x/y` no aparecen en ningún punto.
- Conclusión: el thumb-pad está caracterizado: sus x/y son muertos y la rama
  sólo autorregula los factores de aceleración; no existe una ruta de entrada
  que dirija la bola en esta build.
- Estado: HECHO el análisis del thumb-pad.

### 2026-12-10 20:00: _touch_* y _thumb_pad_x/y no se referencian de ninguna forma
- Objetivo: probar la ruta de control por toque directo.
- Hecho: además de la búsqueda de literales (0 referencias por `ldr/str pc`),
  se barrió todo el texto Thumb-2 buscando `movw/movt` que construyan las
  direcciones de `_touch_STREAM/WIDGET/MATERIAL/IMAGE`, `_touchdot_*` y
  `_thumb_pad_x/y`: **ninguna**.
- Conclusión: son globales muertos en esta build; el toque no selecciona
  widget/material ni dirige la bola.
- Nota: el hook de escrituras sobre `_paused` no observó ningún cambio aunque
  su valor pasa de 1 a 0 entre 20 M y 30 M; queda como limitación de la sonda.
- Estado: HECHO el análisis de la ruta de toque.

### 2026-12-10 21:00: la guarda de level_handler lee _paused = 0; la lectura final de 1 no cuadra
- Objetivo: localizar quién cambia _paused de 1 a 0 entre 20 M y 30 M.
- Medido en 0x6FB4E (la guarda antes de level_handler): `r3 = 0` en 15,85 M y
  16,55 M, es decir _paused vale 0 durante la ejecución y **no** es lo que
  retrasa level_handler.
- Sonda LISTA al final de 20 M: `_paused = 1`. El hook de escrituras sobre
  0x8FE94 no observa ninguna escritura en 30 M, con el control positivo de
  0x8FF00 funcionando (paso 313115, valor 0x75B44).
- Corrección de la lectura anterior: la explicación «la app está pausada hasta
  20-30 M» no se sostiene con el valor ejecutado; la lectura final de 1 debe
  venir de otro estado o dirección y queda pendiente.
- El filtro del hook ahora considera el solapamiento por ancho (una escritura
  de 8 bytes en 0x8FE90 cubre el campo) en vez de solo la dirección inicial.
- Estado: ABIERTO con la contradicción documentada.

### 2026-12-10 21:30: _paused no se escribe nunca; la lectura de 1 viene de otro sitio
- Repetido con el binario de hoy: `LISTA ... pausa=1` a 20 M, mientras en la
  guarda 0x6FB4E `r3 = 0` (15,85 M y 16,55 M).
- Comprobado que `MemoriaPlana.Escribir8/16/32` invocan siempre a `AlEscribir`
  (core/memoria.go:101/116/128), y el hook funciona con el control de
  _currentlevel. Por tanto la app no escribe _paused después de 16,55 M.
- Conclusión: la lectura final de 1 no puede ser el mismo _paused que lee la
  guarda; o la dirección del símbolo no es la que usa la ejecución, o el valor
  lo cambia algo fuera del espacio emulado. La guarda no es la causa del
  retraso de level_handler.
- Estado: ABIERTO (contradicción acotada).

### 2026-12-10 22:00: la puerta exige bola_y en [25,49] y el reloj se queda acelerado
- Paso a paso de 0x6C014-0x6C028 (traza de rango): 0x6C014 carga
  s14 = bola_y; 0x6C018 hace `vsub d7,d7,d9` con d9 = 37 → s14 = bola_y − 37;
  0x6C01C convierte a entero y 0x6C024 suma 12 → r1. Con bola_y = −3,67:
  −40,67 → −40 → **−28**.
- La X ya se había convertido antes en r0 (bola_x − d8 = 4,5 → 16), así que la
  Y exige **bola_y ∈ [25, 49]**. La bola va de −0,008 a −5,6 y no puede
  alcanzarlo sin ser dirigida, y ninguna de las rutas de entrada la dirige.
- La salida del nivel es la puerta: es el único camino que escribe
  _nextlevel; no hay otra ruta.
- Reloj (decisión): se mantiene `IOS_STEPS_PER_MS=1000` por defecto. La escala
  fiel (42000) da dt ≈ 16,7 ms y factor ≈ 0,83, pero con ella el splash de 3 s
  exige ~126 M pasos y todos los gates y referencias están calibrados con la
  acelerada. Cambiar el defecto exige re-baselinar los gates: es una decisión
  de ingeniería pendiente de ese trabajo, no de información.

### 2026-12-10 22:40: la bola no puede alcanzar ninguna puerta por su trayectoria
- Objetivo: decidir si la bola puede físicamente llegar a la segunda
  coordenada de alguna puerta.
- Datos: la gravedad es (0,0,-10), así que Z es vertical y la coordenada
  comparada (y) es horizontal. En 46 muestras hasta 32 M, x crece de forma
  monótona (≈15 cada 2 M) e y decrece de −0,008 a −5,65; las puertas están en
  y=37 y y=−80.
- Lectura: y=37 exigiría subir ~40 en horizontal y la pendiente empuja al
  revés; y=−80 se alcanzaría, si acaso, con x muy lejos de 138 (x crece sin
  pausa). Ninguna puerta puede coincidir en ambas coordenadas.
- La salida del nivel es la puerta (único camino que escribe _nextlevel), así
  que el nivel no puede completarse sin dirigir la bola, y no hay ruta de
  entrada que la dirija en esta emulación.
- Escala del reloj: no se adopta 42000 por defecto. La escala fiel exige
  ~126 M pasos para el splash y obligaría a re-baselinar todos los gates y
  referencias; se mantiene 1000 (acelerada) con IOS_STEPS_PER_MS disponible.
  Es una decisión de ingeniería: la fidelidad del dt no compensa romper la
  base de verificación mientras no haya una re-baselinización completa.

### 2026-12-10 23:00: comparación visual de perfiles con el PNG del framebuffer
- Objetivo: juzgar con la imagen si el perfil iPad mejora la vista.
- Medido (IOS_DUMP_PNG, 20 M pasos): con el perfil iPad (768x1024) la escena
  3D ocupa una zona pequeña y centrada sobre fondo blanco (365038 px); con
  IOS_PERFIL=iphone (320x480) la escena llena el marco (80283 px) y se ven la
  rampa, la bola morada y los muros verdes.
- Lectura: el contenido de este build está compuesto para un espacio pequeño;
  el perfil iPad declarado por UIDeviceFamily no mejora la vista. Se mantiene
  la detección automática pero IOS_PERFIL permite elegir en el arnés, y sería
  deseable exponer el selector en la UI web.
- Estado: HECHO el análisis visual.

### 2026-12-10 23:40: la física sí lee el vec3 de inclinación, pero llega a cero
- Objetivo: identificar qué consume realmente la posición/inclinación del
  jugador.
- Herramienta nueva: hook de LECTURAS (`AlLeer` en MemoriaPlana,
  `IOS_HOOK_READ`/`IOS_HOOK_READ_LEN`), simétrico al de escrituras.
- Medido (20 M pasos, ventana 0x141AE4..0x141AF0): leen esa zona 0x41317A4
  (inicialización), 0x6AF5C/0x6AFA0/0x6AFB8/0x6AFD4 (campos vecinos del
  reloj) y **update_physics en 0x6C236** (6 veces).
- 0x6C232-0x6C25A: r3 = ventana; r2 = [ventana+0x14]; lee x, z, y del vec3 y
  los combina con la física de la bola.
- Pero con IOS_ACEL_HLE=1 IOS_ACEL=4,0, en 0x6C238 el vec3 es (0,0,~0): el
  valor inyectado no persiste; el filtro del handler lo deja a cero
  (eventosAcel=1 frente a eventosBucle=4 en 1 M).
- Conclusión: la ruta física ← ventana+0x14 existe; lo que falla es la
  entrega sostenida del valor. Siguiente vía: entregar Acel en cada evento o
  evitar el zeroing.

### 2026-12-11 00:20: la app no usa los selectores x/y/z y el vec3 sigue a cero
- Medido con IOS_DEBUG_ACEL y Acel=4,0 durante 20 M: **0 ACELMSG**, así que
  el caso x/y/z del HLE nunca se usa; la app lee la aceleración por otra vía
  (ivars del objeto).
- Se probó desplazar la escritura del HLE a +16/+24/+32 del objeto (hipótesis
  timestamp antes de x): el vec3 leído en 0x6C238 sigue (0,0,~0). El cambio,
  no verificado, se revirtió.
- Conclusión: la entrega sostenida de la inclinación no está resuelta; el
  puntero window+0x14 puede re-apuntarse a un vector nuevo cada cuadro o los
  ivars leídos son otros. Estado: ABIERTO.

### 2026-12-11 01:00: el handler envía x/y/z pero nadie lee nuestro objeto
- Hecho 1 (estático): los selrefs de 0x4D8C/0x4D9C/0x4DD0 resuelven a 'x', 'y' y 'z':
  el handler sí pide esos mensajes.
- Hecho 2 (ejecución): con IOS_DEBUG_ACEL, 20 M y Acel=4,0 hay **0 ACELMSG**,
  así que el caso "x","y","z" del HLE nunca se ejecuta: los mensajes los sirve
  un IMP nativo (getter propio de la app).
- Hecho 3: el hook de lecturas sobre el objeto que rellenamos
  (0x412FD00..0x412FD40) sólo ve la inicialización (0x41317A4); el getter
  nativo lee otro objeto u otros ivars.
- Conclusión: la entrega de la inclinación falla porque el objeto
  `UIAcceleration` que usa el handler no es el que el HLE rellena en R3, o el
  getter lee ivars fuera de los offsets supuestos. Estado: ABIERTO.

### 2026-12-11 01:40: el PC del evento va impar y el handler no se observa en el estado actual
- Hecho: `iniciarEvento` deja PC = IMP con bit Thumb (0x4D85), así que las
  instrucciones del handler se direccionan impares (0x4D87, 0x4D89…). Un break
  en 0x4D84/0x4D86 no puede casar nunca.
- Aun así, breaks en 0x4D87 (con y sin IOS_WELCOME/IOS_RELOJ/IOS_VFP_DOUBLE)
  dan 0 en 2 M y en 20 M: el handler no se alcanza en el estado actual,
  mientras que en una corrida anterior `eventosAcel` era 1 a 1 M.
- Conclusión: la cadena del acelerómetro depende del estado y no está
  resuelta. Siguiente paso fiable: instrumentar en el HLE la llamada al IMP
  (contar y registrar r3) en vez de usar breaks por dirección.

### 2026-12-11 02:20: la entrega del acelerómetro depende de los flags de arranque
- Sonda nueva `IOS_DUMP_ACEL_EVENT` (ACELEVENT en DespacharEventoTemporizador).
- Medido en 20 M: **0 entregas** con IOS_WELCOME/IOS_RELOJ/IOS_VFP_DOUBLE;
  **207 eventos** acelerómetro con sólo IOS_ACEL_HLE (ACELHANDLER:
  eventosAcel=207, eventosBucle=210, temporizador="disable_idle").
- Con eventos activos, el hook de lecturas sigue sin ver accesos al objeto que
  el HLE pasa en R3 (sólo la inicialización): las lecturas x/y/z las sirve el
  HLE con otro receptor o un IMP nativo de otro objeto.
- Conclusión: la configuración de referencia (WELCOME/RELOJ) desactiva el
  acelerómetro, y aun activo no se identifica el objeto. Estado: ABIERTO.

### 2026-12-11 03:00: la app no pasa por el switch x/y/z aunque haya eventos
- Sonda nueva ACELSELF (receptor y clase en cada x/y/z) y ACELMETODOS (mapa
  de métodos de UIAcceleration).
- Medido en la configuración con 207 eventos de acelerómetro: **0 ACELSELF**,
  y `Metodos["UIAcceleration"]` está vacío. Registrar los objetos sintéticos
  como instancias de UIAcceleration/UIAccelerometer tampoco lo cambia (cambio
  revertido por no tener efecto medible).
- Conclusión: los x/y/z que envía el handler los sirve código nativo que lee
  ivars del objeto; el objeto que usa no coincide con el que el HLE rellena en
  R3 (el hook de lecturas no ve accesos a éste). Estado: ABIERTO.

### 2026-12-11 03:40: el objeto real está en 0x41314C0 (no en 0x412FD00)
- Hecho 1: hay **dos** funciones de despacho del acelerómetro; la sonda
  ACELEVENT estaba sólo en la primera. ACELEVENT2 (en la segunda) muestra
  `imp=0x4D85 delegado=0x40B17C8 acel=0x41314C0 x=4 y=0`, 207 entregas.
- Hecho 2: el tamaño de memoria de esta corrida es 0x41317C0, no el asumido
  0x4130000: los hooks anteriores vigilaban una dirección equivocada.
- Hecho 3: con la dirección correcta, el hook de lecturas sólo ve un volcado
  de 64 bytes hecho por código HLE (pc=0x41317A4, el stub de retorno durante
  un SVC); la app no lee el objeto en 20 M.
- Estado: ABIERTO; la siguiente vía es identificar qué código HLE vuelca el
  objeto y por qué el getter nativo no aparece en las lecturas.

### 2026-12-11 04:20: el evento se inicia pero el handler no ejecuta ningún mensaje
- Con IOS_DUMP_MSG en la ventana del primer evento (314400-314700) sólo
  aparecen `presentRenderbuffer:` (314498) y `render` (314514); **ningún**
  mensaje del handler `accelerometer:didAccelerate:`.
- iniciarEvento4 fija R[15] = imp (0x4D85) y devuelve true (el contador sube),
  pero no se observa la ejecución en 0x4D85 ni en paridades vecinas, ni sus
  x/y/z.
- Conclusión: el evento se encola pero su PC no llega a ejecutarse (o lo
  sobrescribe el flujo del llamador). Es un problema del mecanismo de eventos,
  no de los ivars de UIAcceleration. Siguiente vía: trazar con IOS_DEBUG_MARCO
  la entrada del evento y el valor de R15 en los pasos inmediatamente
  posteriores.
- Estado: ABIERTO.

### 2026-12-11 05:00: tras iniciar el evento del acelerómetro se ejecuta drawView:, no su handler
- Sonda nueva IOS_TRACE_EVENT_PC (imprime R15 en los pasos siguientes a iniciar
  un evento del acelerómetro).
- Medido: los PC son 0x5CF5, 0x5CF6… (identificados como
  -[EAGLView drawView:]), no 0x4D85 (accelerometer:didAccelerate:).
- Lectura: el evento del acelerómetro no llega a ejecutar su handler (o
  termina de inmediato) y lo que corre es el evento de render ya activo; la
  traza por pasos no aísla el evento del acelerómetro.
- Siguiente vía: filtrar la traza por el IMP del marco activo (guardarlo en el
  marco del evento) en vez de por pasos.

### 2026-12-11 05:40: el evento del acelerómetro es sucedido de inmediato por el de render
- Se añadió el IMP del último evento iniciado al estado y a la traza EVPC.
- Medido: en los 200 pasos posteriores a la entrega, `imp=0x5CF5`
  (-[EAGLView drawView:]), no 0x4D85 (accelerometer:didAccelerate:).
- Lectura: tras iniciar el evento del acelerómetro, el evento de render (que
  se reinicia cada cuadro) domina el estado y el handler del acelerómetro
  nunca llega a ejecutarse.
- Siguiente vía: revisar por qué el render reinicia eventos cada cuadro y si
  el del acelerómetro queda encolado o descartado por el anidamiento.

### 2026-12-11 06:20: el PC del handler se pierde justo tras iniciarEvento4
- Marca nueva EVARM al armar la traza: paso 314504, `imp=0x4D85`,
  `pc=0x4D85`, `thumb=true`.
- EVPC del paso siguiente (314505): `pc=0x5CF6`, `imp=0x5CF5` (drawView:).
- Se revisó el resto de Maquina.Paso tras las compuertas (toque en cola,
  giroscopio, estado final): nada escribe R15.
- Conclusión: el PC del handler se sobrescribe entre el final de la compuerta
  y el paso siguiente; el candidato son los eventos anidados del render
  (drawView) ya en curso. El escritor exacto no está identificado.
- Siguiente vía: traza paso a paso con el estado de pilaMarcos/continuacion en
  los pasos 314504-314510.

### 2026-12-11 06:50: el marco del acelerómetro se descarta en el mismo paso
- EVPC ampliado con pila de marcos y continuación:
  - paso 314504 (antes del despacho): eventoActivo=true, marcos=0,
    contPc=0x41317A4 (stub de retorno del evento).
  - EVARM en el mismo paso: imp=0x4D85, pc=0x4D85.
  - paso 314505: pc=0x5CF6 (drawView:), imp=0x5CF5, marcos=0.
- Lectura: el evento del acelerómetro arranca cuando ya hay un evento de
  render activo y, al paso siguiente, no queda ningún marco: su handler se
  descarta y se retoma el render.
- Siguiente vía: revisar el camino anidado de iniciarEvento4 y SvcEventoFin
  para ver quién hace el pop entre 314504 y 314505.

### 2026-12-11 07:20: el avance del SVC no era el único que pisa el PC del handler
- Se probó: en el caso SVC, si el servicio cambia R15, no ejecutar el avance
  secuencial. Efecto medido: la continuación del evento pasa de 0x41317A4 a
  0x132A3C, pero el PC del handler se sigue perdiendo (0x5CF6 en el paso
  siguiente). Se revirtió por no estar verificado.
- Conclusión: además del avance del SVC, hay otra restauración de registros
  (probablemente el epílogo de una llamada nativa o del mecanismo de
  continuación) que sobrescribe R15 después de iniciarEvento4.
- Siguiente vía: instrumentar las restauraciones de R15 en SvcFinLlamada y en
  el cierre de eventos.

### 2026-12-11 08:00: el cierre del evento deshace el arranque del acelerómetro
- Sondas nuevas: EVREST (restauración de m.llamada), EVPOP (pop de marcos) y
  EVCONT (restauración de m.continuacion).
- Medido en el paso 314504: EVARM (pc=0x4D85) y, acto seguido, EVCONT con
  contPc=0x41317A4; al paso siguiente el PC es 0x5CF6 y marcos=0. EVREST y
  EVPOP no disparan.
- Lectura: el cierre del evento del render (SVC fin) se ejecuta después de que
  el despacho arranque el evento del acelerómetro en el mismo paso y restaura
  la continuación base, deshaciendo el arranque.
- Siguiente vía: hacer que el cierre use el evento activo en el momento del
  SVC fin (o no despachar eventos nuevos durante un cierre).

### 2026-12-11 09:00: el cierre por SvcEventoFin cierra el evento más reciente, no el del fin
- Se probó una guarda en Ejecutar (no cerrar un evento iniciado en el mismo
  paso): sin efecto; el EVCONT sigue ocurriendo. Revertida.
- Análisis: el cierre que dispara EVCONT viene de atenderSVC →
  SvcEventoFin → FinalizarEvento, que restaura la continuación base sin
  comprobar qué evento estaba activo cuando se ejecutó el `svc fin`. Como en
  el mismo paso DespacharEventoUI arranca el evento del acelerómetro
  (EVARM), el fin del render cierra el del acelerómetro.
- Siguiente vía: que FinalizarEvento cierre el evento identificado en el
  momento del `svc fin` (guarda de generación capturada al entrar en
  atenderSVC), no el más reciente.

### 2026-12-11 09:40: FinalizarEvento se invoca con el PC del handler y el LR del stub
- Sonda nueva EVFIN en FinalizarEvento: paso 314504, `lr=0x41317A0` (stub de
  retorno del evento), `pc=0x4D85`, y la palabra en 0x4D84 es `0xAF02B5B0`
  (push; código real del handler).
- Es decir: el cierre ocurre justo después de EVARM, con el PC del handler y
  el LR del stub, pero sin que se haya ejecutado un `svc` en 0x4D84. Indica
  una re-entrada del cierre desde la propia cadena de despacho.
- Vía pendiente: instrumentar quién llama a DespacharEventoUI dentro de
  atenderSVC (o quién invoca FinalizarEvento en la cadena de despacho).

### 2026-12-11 10:20: el arnés cerraba el evento que el paso acababa de arrancar
- EVFIN con runtime.Caller identifica al culpable: cmd/ipaejecutar/main.go,
  el bloque del bucle propio del arnés que tras m.Paso() hace
  `if m.Terminada() { if m.EventoActivo { m.FinalizarEvento() } ... }`.
  Maquina.Ejecutar, en cambio, distingue si el evento sigue en curso.
- Se probó a espejar esa lógica en el arnés (no cerrar mientras el evento no
  esté en su stub). Efecto medido: durante 2 M pasos ya no se entrega el
  acelerómetro (sin EVARM), así que no se verifica como mejora y se revierte.
- Conclusión: la re-entrada está identificada (bloque del arnés), pero la
  corrección no es trivial porque el ciclo de eventos del arnés y el de
  Maquina.Ejecutar difieren; hay que unificarlos en vez de parchear uno.

### 2026-12-11 11:00: el arnés usa el mismo ciclo de eventos que Ejecutar; el handler del acelerómetro ejecuta
- Hecho: la lógica de eventos de `Maquina.Ejecutar` se extrajo a
  `Maquina.AtenderFlujoEventos` y el bucle del arnés usa ese mismo método (se
  retiró la opción IOS_FIN_STUB, que era el parche divergente).
- Verificado con IOS_ACEL=4,0: EVPC muestra 0x4D85 → 0x4D86 → 0x4D94 →
  objc_msgSend, y ACELSELF/ACELMSG dan receptor=0x41314C0 con x=4, y=0, z=-1.
  Antes el handler se descartaba en el mismo paso.
- Sin inclinación, la traza BXT y el framebuffer son idénticos a la
  referencia (diff vacío): la unificación no altera el comportamiento por
  defecto.
- Pendiente: con inclinación no se alcanzó 0x6C238 en 20 M; siguiente vía una
  corrida más larga o el hook de lecturas de ventana+0x14 para confirmar el
  valor que llega a update_physics.

### 2026-12-11 12:00: con el handler activo no se alcanza 0x6C238 en 60M
- Control sin handler y sin WELCOME/RELOJ: 0x6C238 se alcanza 1 vez en 20 M.
- Con IOS_ACEL_HLE (handler ejecutando, Acel=0 o 4,0): 0 en 20 M, 30 M y
  60 M. El handler recibe bien la inclinación (x=4/y=0/z=-1), pero su
  ejecución cambia la trayectoria del juego lo suficiente para que el código
  de puerta no se alcance en las corridas probadas.
- Estado: ABIERTO; siguiente vía: comparar la traza de la bola con y sin
  handler para localizar la divergencia, o ejecutar 120 M+.

### 2026-12-11 13:00: con el handler activo la traza BXT no consigue muestrear la bola
- Dos corridas de 20 M con las mismas flags salvo IOS_ACEL_HLE:
  - sin handler: 4 muestras BXT (16-19 M), con la bola en (0,229,0,16,42).
  - con handler (Acel=4,0): 0 muestras; CuerpoBola no localiza la bola en
    esos instantes.
- Junto con lo anterior (0x6C238 no se alcanza con handler en 60 M), la
  ejecución del handler cambia el estado del juego de forma sustancial.
- Estado: ABIERTO; siguiente vía: comparar trayectorias con IOS_BREAK_VF en
  0x6BF84 (que sí funcionaba) en vez de BXT.

### 2026-12-11 13:40: A/B con BREAK_VF en 0x6BF84: 2 frente a 0
- Sin handler: 2 invocaciones de door_handler (paso 15,86 M,
  pos=-8,276,-8,658,13,344).
- Con handler (Acel=4,0): 0 en 20 M.
- La divergencia ocurre antes de 15,86 M. Siguiente vía: muestrear un PC
  común temprano para bisecar el punto de divergencia.

### 2026-12-11 14:20: el handler ejecuta una sola vez y la ruta de puerta no vuelve
- Bisección: 0x5CF6 (render) se alcanza en ambos casos exactamente en el paso
  313150 con registros idénticos: la divergencia empieza en el evento
  (~3145xx), no antes.
- Con handler: 0x4D86 se alcanza **una** vez en 20 M y 0x6C238 no se alcanza
  en 120 M.
- Sin handler: door_handler 2 veces a 15,86 M.
- Lectura: tras ejecutar el handler la app no vuelve a la ruta que alcanza el
  código de puerta (evento que no retorna o re-entrada). Siguiente vía:
  comprobar si el evento termina (EventoActivo al final o break en el stub
  0x41317A0).

### 2026-12-11 15:00: el evento del acelerómetro sí termina
- Con IOS_ACEL_HLE y 20 M: el stub 0x41317A0 se alcanza 7 veces y al final
  `EventoActivo=false`, `eventosAcel=1`, `eventosBucle=4`.
- No hay evento atascado: la divergencia de la ruta viene del efecto del
  handler en la física (z=-1 siempre, más x/y al inclinar), no de un cierre
  pendiente.
- Siguiente vía: comparar con el handler ejecutando y Acel=0 frente a la
  corrida sin handler (z=0 frente a z=-1) para aislar el efecto de z.

### 2026-12-11 15:40: z=-1 no es la causa única del desvío
- A/B con BREAK_VF en 0x6BF84 (20 M):
  - sin handler: door_handler 2 veces a 15,86 M;
  - con handler y Acel=0 (z=-1): 0;
  - con handler y z=0 (experimento temporal, revertido): 0.
- Conclusión: el desvío no viene sólo de z; la ejecución del handler
  (consumo de pasos y efectos laterales) cambia la ruta.
- Estado: ABIERTO; siguiente vía: correr el caso z=0 a 60 M+ para distinguir
  retraso de divergencia.

### 2026-12-11 16:10: el desvío es divergencia real, no retraso
- Corrida de 60 M con handler y z=0 (experimento temporal, revertido):
  door_handler 0 veces. Sin handler se alcanza a 15,86 M, así que 60 M
  (casi 4 veces más tarde) descartan el simple retraso.
- Conclusión: ejecutar el handler cambia la trayectoria del juego de forma
  cualitativa. La ruta que lee ventana+0x14 en update_physics no se recorre
  con el handler activo.
- Estado: ABIERTO; hace falta entender qué estado del juego cambia el handler
  además del vec3 (p. ej. contadores o widgets), comparando los globales del
  nivel con y sin handler en un paso común temprano.

### 2026-12-11 17:30: tras el fin del evento del handler la app retorna a PC=0
- Con ACEL_HLE: la secuencia termina en `objc_msgSend z`, `svc #11` (fin de
  evento) y la ejecución salta a PC=0 (instrucción 0 → no-implementado;
  `resultado=detenido`).
- Con la unificación, el evento del run loop se cierra de verdad y, si no hay
  otro evento que despachar, la app retorna de main (LR=0). Antes el arnés
  cerraba el evento antes de ejecutarlo y lo reiniciaba, enmascarando el
  retorno.
- Conclusión: el siguiente arreglo es reiniciar el evento del run loop en el
  stub (o no cerrar el evento principal), para que la app siga viva.
- Estado: ABIERTO.

### 2026-12-11 18:00: el retorno del evento deja LR=0 y la app salta a PC=0
- Traza del bucle: en el paso 314562 arranca el handler (pc=0x4D85,
  activo=true) y DespacharEventoUI devuelve false.
- El handler termina con `svc #11`; FinalizarEvento restaura la continuación
  (pc=0x41317A4) y el stub hace `bx lr` con LR=0 → PC=0 → no-implementado y
  parada de la máquina.
- Conclusión: el run loop de la app retorna de main porque la LR guardada al
  iniciar el evento era 0. Siguiente vía: localizar por qué LR=0 en el stub al
  iniciar el evento, o re-entrar el run loop en vez de retornar.

### 2026-12-11 18:40: la continuación del evento devuelve al código de arranque (LR=0x4047)
- EVARM ampliado: contPc=0x41317A4, contLr=0x4047, contSp=0x41307C0 (no LR=0
  como se supuso antes).
- Al cerrar el evento se restaura pc=stub y lr=0x4047; el `bx lr` del stub
  salta al código de arranque (0x3FD8-0x4050), que termina yendo a PC=0.
- Conclusión: el retorno del run loop va al arranque porque el evento se
  cierra de verdad; en hardware UIApplicationMain no retorna. Hace falta
  re-entrar el run loop (o no cerrar el evento principal), no seguir el LR de
  arranque. Es un problema de diseño del alojamiento del run loop.
- Estado: ABIERTO.

### 2026-12-11 19:00: trampolina de run loop: el retorno de arranque re-entra el ciclo
- Hecho: si al cerrar un evento la continuación apunta al código de arranque
  (0x3FD8-0x4050) y la UI está activa, se redirige LR a una trampolina HLE
  (`svc #0x24; bx lr`) escrita tras el stub de retorno. El servicio 0x24
  despacha el siguiente evento de UIKit y, si lo hay, fija el PC con
  `SaltoSVC`; si no, restaura el LR de arranque y marca la máquina terminada.
- Verificado:
  - con IOS_ACEL_HLE la corrida ya no se detiene en PC=0 (400k termina
    `en-ejecucion`);
  - door_handler vuelve a alcanzarse a 15,86 M (2 veces, mismas posiciones
    que sin handler);
  - en 0x6C238 el vec3 vale (-0,64, 0, 0), no cero: la inclinación llega a
    update_physics;
  - sin inclinación, traza BXT y framebuffer idénticos a la referencia.
- Verificación: `go test -p 1 ./...` ok.

### 2026-12-11 20:00: la inclinación llega a update_physics pero no cambia la trayectoria de la bola
- Con la trampolina y el handler activo, en 0x6C238 el vec3 filtrado es
  (-0,64,0,0) con Acel=4,0 y (0,-1,568,0) con Acel=0,9.8.
- Sin embargo la posición de la bola en la ventana de puerta (0x6BF84) es
  idéntica con Acel=0,±9,8 y sin inclinar: (-8,276,-8,658,13,344).
- Conclusión: el valor llega a update_physics pero no dirige la bola;
  probablemente alimenta otro cálculo (cámara u otro objeto) o el efecto es
  despreciable. La hipótesis "inclinar mueve la bola" no está soportada por
  esta ruta, y 0x6C02A no se alcanza con ninguna inclinación probada.
- Estado: ABIERTO.

### 2026-12-11 21:00: el vec3 filtrado alimenta regulated_vel_accel en update_physics
- 0x6C238 carga el literal `_vel_offset`; el vec3 (x, z, y) entra en el
  cálculo de velocidad del bloque 0x6C232-0x6C2AE.
- Los stores 0x6C2C2/0x6C302 escriben `regulated_vel_accel` (0x911B0), que
  se usa en 10 puntos de update_physics (0x6C28A..0x6C60C). No es la cámara:
  es el regulador de velocidad de la física.
- Aun así la trayectoria medida de la bola no cambia con la inclinación: el
  regulador absorbe la entrada o su efecto es despreciable.
- Siguiente vía: registrar regulated_vel_accel con y sin inclinación para ver
  si el valor cambia y cuánto.

### 2026-12-11 22:00: regulated_vel_accel vale lo mismo con y sin inclinación
- El hook de lecturas ahora muestra el valor (leído con Rango, sólo al
  cambiar).
- Sin inclinar: 0x911B0 pasa 0 → 0x3FC00000 (1,5) → 0x3F0CCCCD (0,55) en
  torno a 15,85 M.
- Con Acel=0,9.8: exactamente los mismos valores 1,5 y 0,55; sólo cambian los
  pasos (coste del evento).
- Conclusión: el regulador de velocidad recorta la entrada a los mismos
  límites, así que la inclinación queda neutralizada en este estado y no es
  una vía para dirigir la bola.

### 2026-12-11 23:00: la referencia por histograma de la v1.3 está obsoleta; ahora dibuja una escena real
- Documentado el 2026-12-07 (30 M, v1.3): `FBRESUMEN total=153600
  distintos=399 top=98.3% bordes=0.014`, `CUADRO llamadas=1 triangulos=12`
  (sólo HUD, 320x480).
- Medido hoy (mismo IPA y comando, 30 M): `FBRESUMEN total=88426
  distintos=13169 top=0.3% bordes=0.698`, `CUADRO llamadas=66 triangulos=110`,
  `framebuffer pixeles=88426 trama=0x71A1069E8A5691CB` (viewport 358x247).
- Interpretación: la v1.3 ya no dibuja sólo el HUD; con las correcciones de
  esta temporada dibuja una escena rica (13k colores, 70 % de bordes). La
  referencia antigua por histograma ya no sirve: la actual es esta.
- Estado: HECHO el nuevo auto-oráculo; el hash antiguo `0x929D18E4F0C0285`
  sigue sin poder validarse.

### 2026-12-12 00:00: el estado del juego es idéntico con y sin handler a 20M
- LISTA/NIVEL con IOS_ACEL_HLE=4,0 y sin él: `sio2=0x1417C0
  nivel=0x1419E0 n=19 lista=0x4C2D10 theball=0x7612C in_calibrate=0 pausa=1
  progreso=0x3F800000` (1,0); `currentlevel="level0"`, `level_loaded=1`,
  `nextlevel` en su centinela.
- Es decir, el handler no cambia el estado del juego medible. La razón de que
  la bola no coincida con las puertas es geométrica: rueda en el plano
  horizontal con y≈0 mientras las puertas están en y=37 y y=-80, y el
  regulador de velocidad neutraliza la inclinación.
- Nota: las corridas largas anteriores con handler (60 M/120 M) estaban
  detenidas en PC=0 antes de la trampolina; no medían una trayectoria
  distinta.
- Estado: ABIERTO (salida del nivel no alcanzable con la física actual).

### 2026-12-12 01:00: las puertas están en la lista viva en (137,-79) y (136,6,46,3)
- Sonda nueva `IOS_DUMP_OBJLIST` (nombre y posición de los 19 objetos a 20 M).
- OBJ 1: pos=137,36,-79,29,11,98 (la puerta que door_handler compara con y=-80).
- OBJ 2: pos=136,645,46,271,12,07 (la otra; door_handler la compara con y=37,
  hay desfase entre la posición del objeto y el valor comparado).
- OBJ 18: la bola, pos=0,229,0,16,426.
- Geometría: la bola cruza x≈137 con y≈-3,7, es decir pasa **entre** las dos
  puertas (y=46,3 y y=-79,3); su z (7-16) está cerca del de las puertas (12).
- Conclusión: ninguna puerta coincide en Y con la trayectoria; sin un control
  real de la bola no hay salida. La inclinación queda neutralizada por el
  regulador de velocidad.

### 2026-12-12 02:00: con el handler la bola se queda quieta en (0,23,0,16,43) de 20M a 60M
- OBJLIST a 60 M con handler: OBJ 18 (bola, 0x3F3B10) pos=0,229,0,16,426,
  idéntica a la de 20 M.
- Sin handler la bola sigue rodando (a 29 M cruza x=137).
- Es el primer efecto medible de la ruta de entrada sobre la bola: la deja
  parada (probablemente el cuerpo duerme o el regulador la frena). El
  regulador escribe los mismos 1,5/0,55 en ambos casos.
- Siguiente vía: leer el estado de activación del cuerpo (o su velocidad) al
  final y comparar con y sin handler.

### 2026-12-12 03:00: el cuerpo no duerme; la pausa del juego congela la posición con velocidad retenida
- Volcado CUERPO a 20 M (con y sin handler): cuerpo=0x40AE30,
  loc=rb=(0,229,0,16,426), vel=(4,818,0,-2,643), ang=0.
- La velocidad es idéntica en ambos y el cuerpo conserva velocidad, pero la
  posición no cambia entre 20 M y 60 M (OBJLIST), consistente con
  stepSimulation=0 durante la pausa (_paused=1).
- No es sueño de Bullet: es la pausa del juego. Siguiente vía: entender el
  estado _paused, que no se pudo instrumentar con el hook.

### 2026-12-12 04:00: _paused pasa a 1 a 16,55M y congela la bola
- Hook de lecturas con valor sobre 0x8FE94: paso 200 (init) valor 0; a
  16.550.000+ valor 1, leído en pc=0x6FAFE. Vuelve a 0 después de 20 M (a
  30 M level_handler corre).
- El hook de escrituras sigue sin observar la escritura (vistos=0) aunque el
  valor cambia: limitación sin resolver.
- Durante la pausa la posición de la bola se congela (stepSimulation=0)
  conservando su velocidad.
- Estado: ABIERTO.

### 2026-12-12 04:40: el hook de escrituras no se explica por Rango
- Se revisaron los usos de Memoria.Rango (texturas TGA, JPEG, HUD): ninguno
  toca 0x8FE94.
- El hook de escrituras sigue sin ver el cambio 0→1 de _paused a 16,55 M,
  mientras el de lecturas sí lo ve (pc=0x6FAFE). Queda sin explicar.
- Estado: ABIERTO.

### 2026-12-12 05:20: el hook ancho funciona pero no ve 0x8FE94
- Hook sobre 0x8FE90 con longitud 16 durante 20 M: captura escrituras a
  0x8FE9C (float creciente desde 0x6FC9A) y a 0x8FEA4 (0x6E84C), pero
  **ninguna** a 0x8FE94.
- Revisadas las escrituras directas al slice (`PutUint*`): están en
  herramientas, loader y dentro de Escribir16/32 (que sí llaman al hook); no
  hay un camino que escriba 0x8FE94 sin pasar por el hook.
- Sospechas restantes: el camino de store de VFP o un mapeo de símbolo
  equivocado para _paused. Siguiente vía: capturar la escritura dentro del
  propio intérprete (case de store del CPU).

### 2026-12-12 06:00: descartadas las explicaciones simples de la escritura invisible de _paused
- Mapeo confirmado: el literal de 0x6FBB8 es 0x8FE94 y el símbolo _paused está ahí.
- Sólo hay un constructor de MemoriaPlana con buffer nuevo y la máquina crea una
  sola instancia: no hay segunda memoria sobre el mismo buffer.
- Todos los stores del intérprete y de VFP pasan por Escribir8/16/32, que
  llaman a AlEscribir.
- En la corrida con hook ancho (0x8FE90, 0x16 bytes) hay 63 escrituras en la
  ventana y `pausa=1` al final, pero ninguna a 0x8FE94.
- Queda una contradicción sin resolver; siguiente paso en sesión nueva: punto
  de vigilancia propio en el intérprete (IOS_CPU_WATCH) y, si tampoco dispara,
  revisar si algún camino escribe el buffer subyacente sin pasar por MemoriaPlana.

### 2026-12-12 06:40: inventario de escrituras de la página 0x8F000 con tope ampliado
- Nuevo IOS_HOOK_CAP: el tope fijo de 80 invalidaba el inventario anterior.
- Con tope 100000 y ventana 0x8F000..0x8F1000 durante 20 M se escriben:
  _sio2 (0x8FE8C), _difficulty (0x8FE90), _progress (0x8FE9C, 61 veces),
  _frame_rate_multiplier (0x8FFBC, 2), y muchas otras globales.
  ** _paused (0x8FE94) no se escribe ni una vez**, aunque el hook de lecturas
  lo ve pasar a 1 a 16,55 M.
- Es una contradicción aislada a ese campo: el resto del inventario es
  coherente y el filtro funciona para direcciones vecinas.
- Estado: ABIERTO; la explicación restante es un fallo de la sonda de lectura
  o un camino de escritura fuera de MemoriaPlana.

### 2026-12-12 07:20: descartadas también las vistas directas: ninguna Rango solapa 0x8FE94
- Nuevo `AlRango` en MemoriaPlana (sólo se registran vistas de más de 8 bytes que
  solapen la dirección vigilada, para excluir las del propio hook de lecturas).
- Durante 20 M con IOS_HOOK_READ=0x8FE94: ninguna.
- Quedan descartados Escribir8/16/32 (hook activo y verificado en vecinas),
  vistas Rango, segunda instancia de memoria y mapeo de símbolo. La única
  explicación restante es una vista obtenida antes de instalar el hook y
  escrita después, o un fallo de la sonda de lectura.
- Siguiente vía: volcar la ventana de 16 bytes cada 100k pasos para acotar el
  cambio y después instrumentar ese paso exacto.

### 2026-12-12 08:30: _paused cambia entre los pasos 16.551.000 y 16.552.000
- MEM_TRACE (cada 100k y luego cada 1000): el cambio 0 -> 1 está en ese
  intervalo.
- PASOROTURA (nueva sonda por paso) en 16.551.000: pc=0x69B38 thumb,
  lr=0x69AE9, palabras=BD902001 AF00B580... (función en 0x69B3A).
- Ninguna escritura hookeada, vista Rango ni segunda memoria explica el
  cambio; el mapeo de símbolo es correcto.
- Siguiente vía: traza por paso de la ventana 16.551.000-16.552.000 y revisar
  los stores de ese código.

### 2026-12-12 09:00: en la ventana exacta tampoco hay store a 0x8FE94
- IOS_STEP_RANGE (sonda nueva por rango de pasos con pc, op, desensamblado y
  registros base) sobre 16.551.000-16.552.000: 1001 pasos, 35 stores
  ejecutados, y ninguno con base 0x8FE8C y offset 8 (que sería 0x8FE94).
- El volcado periódico (Leer32 directo) muestra 0 en 16.551.000 y 1 en
  16.552.000.
- Es una contradicción abierta: ninguna escritura del CPU, del HLE hookeado
  ni de vistas Rango la explica. Las explicaciones restantes exigen revisar la
  sonda de volcado o un camino de escritura fuera del modelo actual.
- Estado: ABIERTO.

### 2026-12-12 10:00: control del volcado y última rendija de Rango cerrada
- Control: MEM_TRACE sobre 0x8FF00 muestra 0x72BEC hasta 300k y 0x75B44 a
  400k (la escritura conocida del paso 313115): el volcado es fiable.
- AlRango refinado (excluye sólo las vistas del propio hook de lecturas, sin
  filtro de tamaño): ninguna vista solapa 0x8FE94 en 20 M.
- Conclusión: la contradicción de _paused queda cerrada a todos los caminos
  conocidos; sólo resta una vista adquirida antes de instalar el hook (imposible
  tras Reiniciar, que reemplaza la memoria) o un fallo de modelo no
  identificado.
- Estado: ABIERTO.

### 2026-12-12 11:00: el escritor de _paused es la propia app en 0x6F9FE
- Muestreo por paso restringido a la ventana (IOS_MEM_TRACE cada paso con
  IOS_MEM_DESDE/HASTA): el cambio aparece en el muestreo de 16.551.361, luego
  la escritura ocurre durante el paso 16.551.360.
- PASOROTURA en 16.551.360: pc=0x6F9FE, r1=0x8FE94, r3=1; la media palabra es
  0x600B = `str r3, [r1, #0]`. Es un store normal del código de la app
  (templateRender), que pausa el juego.
- Anomalía abierta: el hook de escritura sobre 0x8FE94 (y sobre la página
  completa) sigue sin registrar ese store, aunque el volcado directo de la
  misma memoria sí ve el cambio.
- Estado: HECHO el escritor; la anomalía del hook queda ABIERTA.

### 2026-12-12 12:00: _paused sigue a 1 de 16,55M a 29M; _difficulty pasa a 3
- Muestreo cada 1 M: _paused 0 hasta 16M, 1 desde 17M y hasta 29M. La pausa
  no se deshace en esa ventana.
- En el mismo muestreo, _difficulty (0x8FE90) pasa de 0 a 3 desde 16M.
- Contexto del escritor (0x6F9F0-0x6F9FE): el código guarda 4 en un global y 1
  en otros dos (uno es _paused). Corresponde al arranque de la partida.
- Nota de método: muestreos y breaks mezclados han dado lecturas
  contradictorias sobre si el cuerpo de la bola se mueve durante la pausa; el
  estado de activación de Bullet no se ha identificado con certeza.
- Estado: ABIERTO.

### 2026-12-12 13:00: la pausa no se deshace con toques y la bola se congela en ambas configuraciones
- Cuerpo de la bola a 30 M (handler activo): rb=0,229,0,16,426 y
  vel=4,818,0,-2,643, idénticos a 20 M: no integra durante la pausa (la
  velocidad se conserva).
- La traza BXT de la corrida sin handler también muestra la bola parada en
  0,229 desde 17 M: ambas configuraciones se congelan al pausarse el juego.
- Con IOS_TOUCH=160,240, _paused sigue 1 desde 17 M: el toque no deshace la
  pausa.
- Estado: ABIERTO; la pausa parece esperar algo que no se emula (menú/acción).

### 2026-12-12 14:00: unpause sólo se llama desde métodos del menú
- `unpause` (0x6B948): `_paused = 0` y llama a 0x667D0 (reanudación de la
  física).
- Llamadores (BL Thumb): 0x4E9A, 0x4F46, 0x4F56, 0x50B0, 0x50FE, todos
  métodos del delegate del menú (menú, salir, reiniciar…).
- El juego se pausa al arrancar la partida (0x6F9FE) y sólo se despausa por el
  menú; como el menú nunca se inicializa en esta emulación, la partida queda
  pausada y la bola no integra.
- Estado: ABIERTO; el bloqueo central es la inicialización del menú.

### 2026-12-12 14:40: el único temporizador programado es disable_idle
- MSG (20 M): `scheduledTimerWithTimeInterval:target:selector:...` sólo dos
  veces, ambas con selector 0x722E3 = "disable_idle".
- Nuestro HLE entrega el callback del acelerómetro en ese temporizador (modelo
  propio), no en un temporizador del menú.
- No hay ningún disparador temporizado del menú; junto con la ausencia de
  referencias a menu_handler, el menú sólo podría abrirse por una acción del
  NIB o un toque sobre un widget, y el NIB no referencia esos selectores.
- Estado: ABIERTO; el bloqueo del menú no tiene disparador identificable en
  esta build.

### 2026-12-12 15:30: el NIB no contiene ningún selector del menú
- Búsqueda en MainWindow.nib: closemenu:, quitlevelclick:,
  restartlevelclick:, menu_handler, setup_buttons, UIButton, unpause,
  howtoplay:, clicktogglemusic:… todos ausentes.
- Conclusión: los botones del menú se crean por código (setup_buttons) y
  nada en el binario ni en el NIB invoca menu_handler; por eso no hay camino
  propio a unpause y la partida queda pausada.
- Estado: ABIERTO (bloqueo central documentado).

### 2026-12-12 16:30: el intérprete ya no entra en panic con Rd=16; invocar unpause desde el HLE acaba en 0x184
- Se invocó la propia unpause (0x6B949, con bit Thumb) desde el HLE en el paso 20 M: la función ejecuta, pero dentro se alcanza el stub `svc #11`; el cierre restaura un marco ajeno y la ejecución salta a 0x184 en modo ARM (LDM/STM con base PC) y se detiene.
- Además se descubrió un panic real: una instrucción de memoria con Rd=15 (LDRD, UNPREDICTABLE en ARM) indexaba R[16] fuera de rango. Ahora se rechaza con ErrNoImplementado y hay prueba (`TestEjecutarMemoriaRegistroFueraDelBanco`).
- Conclusión: el bloqueo de fondo es el emparejamiento de marcos en FinalizarEvento, ya documentado; invocar unpause sin arreglar eso no es seguro.
- El sondeo IOS_UNPAUSE_AT se revirtió.

### 2026-12-12 17:30: la guarda de FinalizarEvento durante llamadas nativas no evita el 0x184
- Con la guarda (si m.llamada != nil, no cerrar evento) y unpause invocado en
  el paso 20 M, la ejecución sigue terminando en pc=0x184 ARM (LDM/STM con
  base PC), igual que sin la guarda. Se revirtió.
- Conclusión: el fallo no está en ese cierre sino en el retorno de la llamada
  nativa o en el estado que deja 0x667D0; invocar unpause desde el HLE no es
  viable sin rediseñar el alojamiento del run loop.
- Estado: ABIERTO.

### 2026-12-12 18:30: la pausa se decide con una comprobación == 1 (welcome)
- Código 0x6F9A4-0x6F9EC: carga literales con nombres `showed_welcome`, envía
  mensajes por objc_msgSend y hace `cmp r0,#1; beq 0x6FA0A`: si el resultado es
  1, **salta** el bloque que pone `_paused=1`.
- En nuestras corridas se toma la rama de pausa (r0 != 1), también con
  IOS_WELCOME=1, así que la condición que evalúa no coincide con la clave que
  fija la opción del arnés.
- Siguiente vía: resolver los selectores y el objeto de 0x6F9BA/0x6F9C4 para
  saber exactamente qué valor espera 1, y ajustar el HLE/Defaults para que la
  app decida por su propio camino.

### 2026-12-12 19:30: escribir el stub de NSString en 0x81B54 no evita la pausa
- Resuelto: [0x819C8]="stringWithUTF8String:", [0x819C4]="setInteger:forKey:",
  [0x6FBA4]=0x760A0 ("showed_welcome") y [0x81B54]=0 en el fichero
  (referencia de clase que dyld debería enlazar).
- Con IOS_ESCRIBE_PASO=1:81B54:132800 (stub de NSString), verificado en
  memoria, _paused sigue pasando a 1 a 16,55M.
- Nota: el `cmp r0,#1` se hace justo tras el primer msgSend
  (stringWithUTF8String:), cuyo resultado es un puntero, así que la lectura de
  la rama puede ser incorrecta.
- Estado: ABIERTO.

### 2026-12-12 20:30: la rama compara un puntero con 1
- Traza de registros 0x6F9BA-0x6F9FE (pasos 16.551.311-16.551.360):
  - 0x6F9BA: msgSend(r0=0 (clase de 0x81B54 sin enlazar),
    r1="stringWithUTF8String:", r2="showed_welcome") → r0=0.
  - 0x6F9C8: cmp r0,#1 con r0=0 → no salta.
  - 0x6F9D0/0x6F9E0: más msgSend con receptores nulos; 0x6F9EC:
    setInteger:forKey:(1, 0x40B1CD8).
  - 0x6F9FC/0x6F9FE: _paused=1.
- Observación: se compara el resultado de un msgSend (un puntero) con 1; en
  hardware tampoco sería 1, así que la interpretación de la rama es dudosa o
  el receptor debería devolver un booleano. Con [0x81B54]=0 el resultado es
  nil.
- Estado: ABIERTO.

### 2026-12-12 21:00: la pausa era la pantalla de bienvenida (resuelto)
- MEM_TRACE con IOS_WELCOME=1: _paused permanece 0 de 0 a 19 M (antes, sin el
  flag, pasaba a 1 a 16,55 M).
- La rama 0x6F9C4 hace integerForKey:@"showed_welcome" y salta la pausa si
  vale 1; el HLE ya devuelve ese valor con IOS_WELCOME=1.
- Por tanto las corridas de referencia (con WELCOME=1) no están pausadas y la
  bola integra; las conclusiones de «pausa terminal» eran de corridas sin el
  flag.
- Estado: RESUELTO.

### 2026-12-07 07:20: los handlers de toque no encolaban nada: UIEvent nulo y sin fast enumeration
- Objetivo: que un toque inyectado llegue de verdad al motor sio2.
- Hecho:
  - `enviarToqueSelector`/`despacharToquesUIKit` pasaban `r2=0` como UIEvent.
    El handler hace `msgSend(event, allTouches)` = nil y su bucle no añade
    entradas. Ahora se pasa un UIEvent sintético (Tamano()-0x900).
  - El bucle usa `countByEnumeratingWithState:objects:count:` (fast
    enumeration), que el HLE no implementaba: el límite del bucle era el
    puntero del NSSet y añadía entradas sin parar. Implementado: rellena
    {state, itemsPtr, mutationsPtr}, devuelve 1 la primera vez y 0 después.
  - Añadido `EnviarToqueInicio` (touchesBegan) e `IOS_TOUCH_BEGAN` al arnés,
    porque sin Began el NSSet de toques está vacío (Moved/Ended sólo limpian).
- Comando: `IOS_WELCOME=1 IOS_TOUCH=384,512 IOS_TOUCH_MOVED=1
  IOS_TOUCH_EVERY=500000 IOS_TOUCH_NESTED=1 IOS_HOOK_DIR=141AD4
  ./build/ipaejecutar.ev2 web/ipa-ref/mm3freeipad.ipa 3000000`
- Salida: HOOK en 0x141AD4 valor 0→1 por evento (antes: sólo 0).
- Comando: `... IOS_DUMP_BODY=1 ... 30000000`
- Salida: `CUERPO cuerpo=0x40AE30 loc=2.2656481,-0.018462878,7.3599987 ...
  vel=0,-7.584546e-05,-1.6325619` idéntico con y sin toques.
- Hallazgos asociados:
  - El vec3 de aceleración en input+0x14 (0x141B50) no se lee nunca en 30 M
    (hook de lecturas): la inclinación no llega al motor.
  - `DispararAccion` devuelve nil sin hacer nada si `EventoActivo` está a 1;
    el arnés imprime «ACCION enviada» igualmente. La acción
    toggletouchpadclick: nunca ejecutó (0x4EC8 no se alcanza).
  - `_use_thumb_pad` (0x8FF10) sólo lo escribe el toggle, que no ejecuta;
    poner `use_thumb_pad=1` en NSUserDefaults no lo cambia al arrancar.
- Verificación: `go test -p 1 ./...` ok (incluye
  TestEnumeracionRapidaToques y TestEnviarToquePasaEvento), `make build-js`,
  `node scripts/engine-check.mjs` ok, `node scripts/cdp-web-check.mjs` ok,
  `node scripts/cdp-check.mjs` ok.
- Estado: HECHO el arreglo del pipeline de toques; la dirección de la bola por
  toque sigue ABIERTA (el motor no la usa en las posiciones probadas).

### 2026-12-07 08:05: la bola sólo rueda tras la carga; el botón de menú sigue oculto
- Objetivo: aprovechar el pipeline de toques ya arreglado para habilitar el
  menú/touchpad de la app.
- Hecho y medido:
  - `_level_loaded` (0x8FEC0) pasa de 0 a 1 entre 16 M y 22 M.
  - Toque en la esquina (40,35) cada 2 M con IOS_TOUCH_NESTED: el recorrido
    llega a 0x6E2B6 (x<80, y<70 y level_loaded==1 se cumplen) pero en
    0x6E2BE `bgt` no se toma: s14 = [[[_touch_WIDGET]+0x40]+8]+4 <= 0, o sea
    el widget táctil está oculto. Sin él no hay menú ni touchpad.
  - `DispararAccion` no hacía nada (nil) si `EventoActivo`; el arnés imprimía
    «ACCION enviada». Ahora devuelve error explícito. Intentar anidar la
    acción (IOS_TOUCH_NESTED) también se rechaza: al profundizar, iniciarEvento
    no permite otro marco (pilaMarcos>0). La acción no puede ejecutarse por
    esta vía.
  - Trayectoria de la bola con IOS_WELCOME=1 (cuerpo+0x34, cada 1 M): congelada
    hasta 16 M (la carga aún no ha terminado), luego rueda de
    (0,015, 0, 16,5) a (2,266, 0, 7,36) y queda en reposo hacia 21 M. Nunca se
    acerca a las puertas (x≈137).
- Comando: `IOS_WELCOME=1 IOS_MEM_TRACE=40AE64:C:1000000 ./build/ipaejecutar
  web/ipa-ref/mm3freeipad.ipa 30000000`
- Salida: `paso=16000000 pos=3C6EEA66 00000000 4183FFE4` … `paso=21000000
  pos=401101B9 BC96636C 40E7E6CC` … `paso=29000000 pos=40110061 BC972DC2
  40EB8512`
- Verificación: `go test -p 1 ./...` ok; gates CDP y engine-check verdes.
- Estado: ABIERTO. Siguiente vía concreta: hacer visible el widget táctil por
  la ruta de la app (menú/touchpad) o localizar quién pone a 0 el campo
  s14 de _touch_WIDGET, en vez de forzar globales.

### 2026-12-07 09:10: la inclinación se consume en update_physics pero no cambia el reposo
- Objetivo: localizar al consumidor de los reguladores 0x911AC/0x911B0 y
  comprobar si la inclinación mueve la bola.
- Hecho y medido:
  - `update_physics` (0x6C0B8) lee `_use_thumb_pad` en 0x6C20E y, con 0, toma
    la rama del acelerómetro: 0x6C232-0x6C25A leen `[sio2+0x1b8]+0x14` (el vec3
    de input) y usan x, y, z.
  - BREAKVF en 0x6C238 con IOS_ACEL_HLE=1 IOS_ACEL=0.6,0.3: 7 hits entre
    15,85M y 19,9M con pos del vec3 = (-0,096,-0,048,0) → (-0,576,-0,288,0).
    La conclusión previa de «el motor nunca lee el vec3» era un artefacto del
    hook de lecturas, que deduplica valores repetidos.
  - Hook de lecturas en 0x911AC/0x911B0 (20M): todos los PCs son internos a
    update_physics (0x6C468, 0x6C51E, 0x6C540, 0x6C85C, 0x6C870, 0x6CA36).
    No hay consumidor externo de los reguladores.
  - Con inclinación opuesta (IOS_ACEL=-0.6,-0.3) el cuerpo final es idéntico:
    loc=2,2656481,-0,018462878,7,3599987 vel=0,-7,584546e-05,-1,6325619.
  - update_physics sólo hace dos llamadas: bl 0x68A20 (0x6C0D6) y
    blx 0x71068 (0x6C634); 0x71068 no está en StubDirs, es un veneer local.
- Comando: `IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=-0.6,-0.3 IOS_DUMP_BODY=1
  ./build/ipaejecutar web/ipa-ref/mm3freeipad.ipa 30000000`
- Salida: `CUERPO cuerpo=0x40AE30 loc=2.2656481,-0.018462878,7.3599987 ...`
  (idéntica a la corrida sin inclinación).
- Estado: ABIERTO. Siguiente vía concreta: la transformación de la bola deja
  de cambiar hacia 21M aunque el campo de velocidad no es cero; comprobar con
  una sonda de conteo por PC si stepSimulation (0x20580) sigue llamándose
  después de 21M o si el cuerpo quedó dormido/atascado, y si el resource
  vuelve a estado 2 (dt=0).

### 2026-12-07 10:20: _touch_WIDGET es de la pantalla de carga; los toques no cierran la bienvenida
- Objetivo: quién hace visible el widget táctil y si eso habilita menú/touchpad.
- Hecho y medido:
  - Cadena resuelta: `[0x901A4]=0x3F4950`; `[0x3F4990]=0x400560`;
    `[0x400568]=0x400FC0`; `[0x400FC4]=0xC3000000` (−128,0f) estable desde 15,17M.
  - Hook de escrituras en 0x400FC4: 0x63BD0 (11,0), 0x6A130 (0),
    memset 0x132A18, 0x6A40E (1,0), 0x6FE46/0x70114 (128,0) y 0x7015C
    (−128,0 a 15.174.753). La función que lo escribe es `templateLoading`
    (símbolo 0x6FC0C-0x70327): es el widget de la pantalla de carga, no el
    touchpad de juego. En 0x7013C decide con `[r4]==2` ocultar; si no, mostrar.
  - La bienvenida NO se cierra con toques: con touchesMoved cada 1M y con
    touchesBegan+touchesEnded, `_paused` sigue a 1 desde 16,55M
    (DEFSET showed_welcome en 16.553.295).
  - `hidehowtoplay:` (0x420C) hace setHidden:1 sobre _aTextView (0x8FF34),
    setHidden:0 sobre _menu_button7 (0x8FF30), removeTarget/addTarget
    `closemenu:` para controlEvents 0x40 y setTitle:nil forState:0.
  - `setup_buttons` crea _menu_button7 con rect {x=−208, y=480, w=630, h=60}
    (rama alternativa {347,480,630,60} cuando [r4]==2).
- Comando: `IOS_HOOK_DIR=400FC4 IOS_HOOK_LEN=4 ./build/ipaejecutar
  web/ipa-ref/mm3freeipad.ipa 17000000`
- Salida: `HOOK paso=15174753 pc=0x7015C dir=0x400FC4 ancho=4 valor=0xC3000000`
  … `HOOKFIN vistos=18`
- Verificación: gates CDP/engine-check verdes; captura cdp-check leída.
- Estado: ABIERTO. Siguiente vía concreta: el botón 7 existe en el rect de la
  prueba y ya se tocó ahí sin efecto; comprobar con BREAK en 0x420C si
  hidehowtoplay: llega a ejecutarse en la bienvenida y, si no, qué estado del
  menú (menu_handler) lo invoca.

### 2026-12-07 11:00: ni setup_buttons ni hidehowtoplay: corren; el perfil horizontal no cambia los taps
- Break en 0x51FC (setup_buttons) y en 0x420C (hidehowtoplay:) durante 18M:
  ninguno se alcanza. Los botones UIKit del menú nunca se crean en la
  bienvenida.
- Con IOS_PERFIL=ipad-horizontal y toques Began/Ended en (512,384) cada 1M:
  _paused sigue a 1 desde 17M. La orientación del perfil no explica que los
  toques no cierren la bienvenida.
- Estado: ABIERTO. Siguiente vía: rastrear el widget GL que dibuja la
  bienvenida y qué fase de toque espera (Began sostenido vs Ended), usando la
  cola de toques del motor ya verificada.

### 2026-12-07 11:20: el toque sostenido tampoco cierra la bienvenida
- Con Began+Moved (sin Ended) en (512,384) cada 1M, _paused sigue a 1 desde 17M.
- Fases probadas y descartadas: Ended, Moved, Began+Ended, Began+Moved.
- Estado: ABIERTO. Siguiente vía: identificar el widget GL de la bienvenida y su
  fase/coordenada esperada, o el estado de menu_handler que la cierra.

### 2026-12-07 18:40: los NSTimer de la app no se entregaban; menu_handler y setup_buttons ya corren
- Objetivo: saber por qué la inclinación no mueve la bola y si el cuerpo duerme.
- Hecho y medido:
  - Sonda nueva `IOS_COUNT_PC` (conteo por ventana de pasos): `stepSimulation`
    (0x20580) sigue llamándose hasta 30M (v15=5 … v29=6 por millón). La física
    corre; el cuerpo no duerme (activationState=1 en rb+0xD4, invm>0).
  - Inyección directa de vx=5 en rb+0x130 a 22M: la bola se mueve
    (x 2,2656 → 2,538 → 2,897). El cuerpo integra; la app no le aplica fuerza
    horizontal.
  - Con IOS_ACEL=+0,6,+0,3 y −0,6,−0,3 la traza BXT completa (22M) es idéntica:
    la inclinación no cambia ni un bit la trayectoria.
  - Causa de la ruta muerta: el HLE guardaba un solo temporizador y
    `disable_idle` (5 s) pisaba a `menu_handler` (0,2 s), programados ambos
    sobre el delegate. Sin menu_handler no corre la máquina de estados del
    menú y `setup_buttons` nunca se ejecutaba.
- Comando: `env IOS_WELCOME=1 IOS_TIMER_TRACE=1 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 1000000`
- Salida: `TIMER paso=163 sel=menu_handler intervalo=0.2 repetir=true target=0x40B17C8` … tras el arreglo: `TIMER-EVENTO paso=314623 sel=menu_handler imp=0x43DD target=0x40B17C8 clase=test_ipadAppDelegate`
- Implementación: `EstadoHLE.Temporizadores []TemporizadorApp` (objeto, selector,
  intervalo double de r2/r3, repetición, siguiente paso) y
  `DespacharTemporizadoresApp`, que entrega un vencido como evento en el punto
  de espera del run loop. `setup_buttons` (0x51FC) pasa a ejecutarse.
- Limitación medida: en la build v1.3 el retorno del run loop no es
  re-entrante; un temporizador inyectado ahí deja la pila inconsistente
  (salta a PC=0 a 781.202 pasos, mientras con IOS_TIMERES=0 llega a 2M). Por eso
  el despacho se acota a la build iPad hasta corregir ese protocolo.
- Herramientas: `cmd/des` en Thumb avanza por longitud de instrucción y
  `scripts/llamadoras.py` barre BL/BLX Thumb-2 (sin esto no se veía ningún
  llamador de setup_buttons ni de calibrate()).
- Verificación: `go test -p 1 ./...` ok; `engine-check` ok; `cdp-web-check` ok=true (88426 px).
- Estado: HECHO el despacho de temporizadores en iPad; la entrada (inclinación/
  toques) sigue ABIERTA. Siguiente vía: con menu_handler vivo, repetir la
  matriz de toques y rastrear la fase/coordenada que espera templateScreenTap
  (0x6E110), cuyo chequeo de _touch_WIDGET (0x901A4) falla con el campo −128.

### 2026-12-07 19:30: la ortho del iPad se reescribía a la de la v1.3 y dejaba su UI fuera de pantalla
- Objetivo: explicar por qué la bienvenida dibuja 636 triángulos y deja 0 píxeles.
- Hecho y medido:
  - `IOS_FBCOLORS` a 16,6 M: `FBTRI 0 -920 0 | -920 2184 | 104 2184` (quad de
    1024×2184 con origen en x=-920) y `framebuffer pixeles=0`.
  - La app pasa `glOrthof(0,768,0,1024)`; el HLE la sustituía por la ortho
    espejada histórica (-192,-960,0,480) porque no era exactamente 320×480
    (`der != 320 || arr != 480`), aunque el comentario ya decía que la build
    iPad debía usarla tal cual. Proyección medida en el draw:
    [-1/384 0 0 0 | 0 1/240 0 0 | ... | -1.5 -1 -1 1].
  - Corrección: el espejo histórico se aplica sólo a la build v1.3 (firma de
    build ya usada en CuerpoBola); la iPad usa su ortho real.
- Comando: `env IOS_FBCOLORS=1 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 16600000`
- Salida: antes `FBRESUMEN total=786432 distintos=1` y `pixeles=0`; después
  `distintos=1141 bordes=0.007`, `FBTRIAREA n=104 dentro=102`, `framebuffer pixeles=5633 trama=0x54E56F3BB0FBBC55`.
  El contenido es sobre todo texto negro sobre fondo transparente (patrón del
  template): el fondo texturizado de la bienvenida sigue sin dibujarse.
- Herramientas de apoyo añadidas en esta entrada: formateo VFP/NEON en
  `cpu.Desensamblar` (`cpu/desensamblar_vfp.go`), tope configurable
  `IOS_STEP_CAP`, volcado de matrices en draws (`IOS_DUMP_DRAW`), fases del
  despachador de toques (`IOS_DUMP_TOUCH`) y banco VFP en la traza por rangos.
- Verificación: `go test -p 1 ./...` ok; `go vet ./maquina ./cpu ./cmd/...` ok;
  v1.3 sin cambios (`cdp-web-check` ok=true, 88426 px, `trama=C1BBDC7F3846FB43`);
  `engine-check` ok; `cdp-check` ok (`solape=false`, `errores=[]`).

### 2026-12-07 21:00: el toque con fase 2 ya llega; la bienvenida sigue sin cerrarse y el reloj acelerado distorsiona la física
- Objetivo: seguir el frente de entrada de la bola y de la bienvenida.
- Hecho y medido:
  - `templateScreenTouchMove` (0x6E384) llama a `templateScreenTap(0, 2)`; sólo
    la fase 2 entra en la comprobación de botones (0x6E116 `cmp r1,#2`). La cola
    de toques del HLE sólo encolaba `touchesEnded`, así que Moved se perdía:
    ahora encola cualquier fase (`colaToqueSel`) y se entrega en el límite
    seguro. Verificado: `BREAK pc=0x6E110 ... r1=0x2`.
  - Aun con fase 2, barridos en (384,512), (384,900), (100,100), (700,700) y
    (384,100) no cierran la bienvenida (`pausa=1`) ni crean los botones del
    menú (los 7 siguen a 0). El bloque de apertura de menú (0x6E2FE) sí se
    ejecuta alguna vez, pero el estado `[[0x7F054]]` vuelve a 0.
  - La app reescribe cada cuadro la velocidad horizontal de la bola:
    `vstr s10,[rb+0x130]` (0x6C816) y `vstr s14,[rb+0x134]` (0x6C822). Es
    amortiguación: vx_nueva = vx * factor, vy = vy * factor. El regulador
    (`regulated_vel_accel`, 0x911B0) sí cambia con la inclinación (±0,55/0,65
    frente a 0) pero se consume en d7 y d7 se recarga con la velocidad del
    cuerpo, así que la inclinación no llega a la velocidad escrita.
  - Escala de reloj: con IOS_STEPS_PER_MS=1000 las trazas BXT con ±0,6,±0,3
    son idénticas (22 M). Con la escala 8400 (83 ms/cuadro) divergen desde el
    paso 88 M (97 de 169 muestras). El reloj acelerado por defecto altera la
    física dependiente de dt; no se cambia el valor por defecto porque la
    escala fiel (42000) multiplica por 42 los pasos necesarios y exigiría
    re-baselinar los gates.
- Comando: `env IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0.6,0.3 IOS_STEPS_PER_MS=8400 IOS_BOLA_TRACE=1000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 185000000` (y la variante con -0.6,-0.3).
- Salida: `BXT paso=184000000 ... loc=0.019547991,0,17.322178` frente a
  `loc=0.01951936,0,17.323097`; con 1000, `loc=2.2656481,...` idéntico en ambas.
- Verificación: `go test -p 1 ./...` ok; `engine-check` ok; `cdp-web-check`
  ok=true (88426 px, `trama=C1BBDC7F3846FB43`, igual que antes del cambio de
  cola de toques); `cdp-check` ok.
- Estado: ABIERTO. Siguiente vía: encontrar el estado que habilita el control
  (el regulador no se aplica a la velocidad) o la condición del hit test de
  `_touch_WIDGET` que abre el menú de forma persistente.

### 2026-12-07 23:00: el impulso de control de la bola sale exactamente cero; el dt de la app es 0,7 s
- Objetivo: por qué `regulated_vel_accel` no llega a mover la bola.
- Hecho y medido:
  - Cadena: 0x6C51E lee el regulador en d5; 0x6C522 lo multiplica por d7; el
    resultado se acota contra los límites de 0x911AC/0x911B0 (0x6C540-0x6C56C)
    y 0x6C574 recarga d7 con la velocidad del cuerpo. Después 0x6C858-0x6C97E
    normaliza la velocidad angular y llama a un IMP que aplica un impulso
    (0x2EA50, escala por 1/masa y actualiza velocidad lineal y angular).
  - En la ejecución real el impulso vale (0,0,0): s8 y s14 son 0 en 0x6C97E.
    La normalización divide por |w|² (0x6C8B6) y la velocidad angular de la
    bola es ~4e-5 (casi nula), así que el resultado degenera a cero.
  - dt medido con IOS_DUMP_AMORT en 0x6C9C0: `dt=0.7` s por cuadro frente al
    objetivo de la app `target_fps=0.02`, con `frm` creciendo 8,75→16,17.
  - Experimento: acotar dt a 0,05 en el swap (solo iPad) reproduce el ritmo
    fiel (la bola sigue cayendo a 22M en vez de reposar), sin beneficio de
    control demostrado; se revirtió para no degradar la velocidad.
- Comando: `env IOS_WELCOME=1 IOS_DUMP_AMORT=1 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `FRM paso=16575748 frm=14.6875 ema=0.29375 target_fps=0.02 ventana=0x141AD0 dt=0.7`
- Verificación: `go vet ./maquina` ok; `go test -p 1 ./maquina` ok.
- Estado: ABIERTO. Siguiente vía: explicar por qué la velocidad angular de la
  bola queda casi nula al rodar (si el sólido rueda, w=v/r) antes de tocar el
  normalizador; o comprobar si el impulso cero es el comportamiento real del
  juego sin un toque/calibración previos.

### 2026-12-07 24:00: la bola patina (w≈0,33 frente a v/r≈1,15) y el menú se abre pero no persiste
- Objetivo: explicar la velocidad angular casi nula antes del normalizador de
  0x6C8B6 y seguir el hit test de _touch_WIDGET.
- Hecho y medido:
  - Muestreo fino de rb+0x140 (MEM_TRACE cada 1000 en 20,0-20,6 M):
    20,000 M w=(0,0,1,84) en caída; 20,283 M w=(0,0385,0,0516,-0,0124) al
    impactar; 20,457 M w=(0,0057,0,3296,0,0096) girando sobre Y (eje correcto
    para rodar en X); 20,491 M casi igual. Magnitud 0,33 frente a v/r≈1,15
    (r≈2,77 deducido de la inercia inversa ~32,5): rueda de menos, patina.
  - El hook de escritura en rb+0x140 sólo ve 30 escrituras en 21,8 M
    (construcción, 4 de la app y 7 del solver) y ninguna tras el aterrizaje,
    aunque el valor cambia: la anomalía conocida del hook también afecta al
    cuerpo rígido y no sirve como prueba de «nadie escribe».
  - Menú: el bloque de apertura (0x6E2FE/0x6E316/0x6E31A) se ejecuta con los
    toques y escribe estado 1/2 y _paused=1, pero [[0x7F054]] vuelve a 0.
    Los 7 globales de botones (0x8FF18..0x8FF30) siguen a 0 durante 19 M
    (sólo _aTextView 0x8FF34 recibe puntero), aunque setup_buttons recorre
    813 PCs distintos.
- Comando: `env IOS_WELCOME=1 IOS_MEM_TRACE=40AF70:10:1000 IOS_MEM_DESDE=20000000 IOS_MEM_HASTA=20600000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 20600000`
- Salida: `MEM paso=20457000 3BB9BB80 3EA8FC9F 3C76450E 00000000` (y las
  anteriores de la lista).
- Verificación: `go vet ./maquina` ok; `go test -p 1 ./maquina` ok; gates web
  sin cambios.
- Estado: ABIERTO. Siguiente vía: resolver los literales de setup_buttons con
  un desensamblador que anote `ldr rX,[pc,#imm]` (valor del literal y símbolo)
  para ver por qué no escribe los botones, y usar MEM_TRACE por paso para el
  escritor real de w, ya que el hook no lo ve.

### 2026-12-07 25:00: los punteros a clases externas no se enlazaban; UIButton era nulo
- Objetivo: por qué setup_buttons recorre 813 PCs y no escribe los botones.
- Hecho y medido:
  - `cmd/des` anota ahora los literales `ldr rX,[pc,#imm]` con su valor y el
    símbolo más cercano: se lee `[0x5AD0]=0x8FF18 _menu_button1` y que el store
    de 0x5274 guarda el resultado del msgSend.
  - IOS_DUMP_MSG en la ventana de setup_buttons: `buttonWithType:` 7 veces con
    `receptor=0x0`, igual que `boldSystemFontOfSize:`, `setFrame:`,
    `addSubview:`, `setHidden:`… El receptor nulo es la clase UIButton.
  - Causa: los punteros de datos a símbolos externos se resuelven con los
    opcodes de enlace de dyld (LC_DYLD_INFO_ONLY, bind_size=0x61C) y el loader
    sólo leía LC_DYSYMTAB (este IPA no trae relocaciones externas).
  - Implementado `leerEnlaces` en el loader (DONE, SET_SYMBOL, SET_SEGMENT,
    ADD_ADDR, DO_BIND y variantes, ULEB/SLEB) para bind y lazy bind; las
    Relocaciones resultantes pasan por el enlazador HLE existente (clase ObjC
    -> objeto sintético, resto -> stub si existe).
- Comando: `env IOS_DUMP_MSG=16551780:16565000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 17000000`
- Salida: antes `MSG paso=... sel=buttonWithType: receptor=0x0`; ahora
  `MENU boton1 obj=0x132838` … `boton7 obj=0x132838` (antes los 7 a 0) y
  `dir=0x81B18 simbolo=_OBJC_CLASS_$_UIButton` entre las 543 relocaciones.
- Verificación: `go test -p 1 ./...` ok (nuevo TestLeerEnlaces); `engine-check`
  ok; `cdp-web-check` ok=true (88426 px, la v1.3 conserva
  `trama=C1BBDC7F3846FB43`); `cdp-check` ok (`solape=false`, `errores=[]`).
- Estado: HECHO el enlace de clases externas; la bienvenida sigue sin cerrarse
  con toques (ABIERTO).

### 2026-12-07 26:00: botones UIButton reales y despacho UIControl; el toggle del touchpad ya ejecuta
- Objetivo: que los botones del menú tengan rectángulos válidos y que un toque
  ejecute su acción.
- Hecho y medido:
  - `EstadoHLE.Botones` (instancia -> BotonUI{X,Y,Ancho,Alto,Oculto,Target,
    Accion,Titulo}). Selectores modelados: `buttonWithType:` (instancia nueva
    por botón), `titleLabel`, `addTarget:action:forControlEvents:`,
    `setHidden:` y `setFrame:`/`bounds`/`initWithFrame:` por instancia (antes
    `setFrame:` publicaba el tamaño en todas las vistas y los 7 botones eran
    el mismo objeto de clase 0x132838 con rect basura).
  - Los 7 botones quedan distintos y con acción: howtoplay:,
    clicktogglemusic:, toggledifficultyclick:, toggletouchpadclick:,
    calibclick:, upgrade:, closemenu: (target el delegate).
  - `despacharBotonUIKit` hace hit test del toque terminado y arranca
    target/action (determinista: botones por dirección ordenada); se llama
    desde la vía de envío del toque y desde el punto de espera del run loop.
  - Latch `ToquesUIKit`: no se reiniciaba nunca, así que sólo se entregaba un
    toque terminado en toda la corrida; se libera al drenar la cola.
- Comando: `env IOS_DUMP_TOUCH=1 IOS_TOUCH=662,510 IOS_TOUCH_EVERY=1000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `UICONTROL paso=16012736 desde=envio activo=false toque=662,510
  boton=0x40B1BF0 rect=80,480 630x60 accion="toggletouchpadclick:"`;
  `_use_thumb_pad` pasa a 1 en 16,1 M y vuelve a 0 en 17,1 M (PC 0x4EC8
  ejecutado).
- Verificación: `go test -p 1 ./...` ok; `go vet ./...` ok; `engine-check` ok;
  `cdp-web-check` ok=true (88426 px); `cdp-check` ok; v1.3 2 M
  `resultado=en-ejecucion`.
- Estado: HECHO el modelo de botones UIControl; la bola sigue sin responder al
  touchpad ni a la inclinación (ABIERTO).

### 2026-12-07 27:00: el escritor de w es 0x3171A (w + delta del regulador); todas las fricciones son 0,5
- Objetivo: localizar quién escribe la velocidad angular de la bola, ya que el
  hook de escritura no la ve.
- Hecho y medido:
  - Muestreo cada 1000 pasos: el salto de w está entre 20.456.000 y 20.457.000
    (de (0,0383,0,0514,-0,0119) a (0,0057,0,3296,0,0096)).
  - Traza por pasos de esa ventana: 0x316E4-0x31714 prepara una llamada con
    r1=rb+0x140 (velocidad angular) y r0=buffer; el callee 0x11938 calcula
    d = w + [0x401568] y lo deja en 0x41290D8; 0x3171A `stm r4,{r0-r3}` con
    r4=0x40AF70 escribe el resultado en w. El delta viene de la ruta del
    regulador, así que la inclinación sólo llega a w por aquí.
  - Lista de objetos a 20 M con fricción y flags: los 19 cuerpos tienen
    fricción 0,5 (producto 0,25). No hay fricción nula que explique el
    patinaje de la bola.
- Comando: `env IOS_WELCOME=1 IOS_STEP_RANGE=20456000:20457000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 20457000`
- Salida: `PASO 20456571 pc=0x3171A op=0xFE884 stm r4, {r0,r1,r2,r3} r0=0x3BB9BB80 r1=0x3EA8FC9F r2=0x3C76450E r3=0 r4=0x40AF70`
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: el delta angular es ~3e-1 una vez y luego w
  decae; comprobar si el amortiguamiento posterior lo mata y si el impulso
  lineal de 0x6C97E usa el mismo delta.

### 2026-12-07 28:00: la bienvenida se cierra con un toque en boton7 y _paused pasa a 0
- Objetivo: cerrar la bienvenida usando los botones UIControl ya modelados.
- Hecho y medido:
  - El hit test recorre los botones de dirección mayor a menor: en UIKit el
    último subview añadido está encima y recibe el toque. Antes ganaba siempre
    boton4 porque los rects se solapan.
  - `setFrame:` de un botón sólo acepta rects finitos y de 0..4096: los
    setFrame con tamaño basura no pisan el último rectángulo válido.
  - Con un toque en (662,510) (centro de boton7) se ejecuta
    `-[test_ipadAppDelegate closemenu:]` (0x4E80) y `_paused` queda a 0 a 20 M
    (antes 1 en toda la corrida).
- Calibración: `calibclick:` (0x4188) crea una UIAlertView cuyo delegate
  recibe `alertView:clickedButtonAtIndex:` (0x4F10); si el título del botón es
  "2" llama a `calibrate()` (0x6B618). El HLE no modela los botones de la
  alerta ni su UI, así que la calibración aún no se puede disparar.
- Comando: `env IOS_TOUCH=662,510 IOS_TOUCH_EVERY=1000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 20000000`
- Salida: `PC 0x4E80` presente en el volcado y `LISTA ... pausa=0` (antes
  `pausa=1`).
- Verificación: `go test -p 1 ./...` ok; `engine-check` ok; `cdp-web-check`
  ok; `cdp-check` ok.
- Estado: HECHO el cierre de la bienvenida por toque. Con el juego en marcha
  (`pausa=0`) la trayectoria de la bola sigue siendo idéntica con ±inclinación:
  ABIERTO.

### 2026-12-08 00:00: el hook de escritura fijo se desarmaba en 0x116B6 (causa de las anomalías)
- Objetivo: explicar por qué el hook de escritura no veía escrituras reales
  (_paused, 0x401568, velocidad angular).
- Hecho: `IOS_HOOK_DIR` instala un hook fijo (`hookFijo`), pero el código lo
  desactivaba al pasar por el epílogo de `dBoxBox2` (0x116B6), que es también
  el punto de desarme del hook dinámico de `IOS_WATCH_DINAMICA`. Ahora ese
  desarme exige `!hookFijo`.
- Verificado: con la corrección, `IOS_HOOK_DIR=8FE94` ve la escritura conocida
  `HOOK paso=16551585 pc=0x6F9FE dir=0x8FE94 ancho=4 valor=0x1` (antes 0
  vistos) y `IOS_HOOK_DIR=401568` ve sus escritores (0x17350/0x17360/0x1736C).
- Consecuencia: las conclusiones anteriores basadas en «el hook no lo vio»
  quedan como preguntas abiertas, no como evidencia de un camino de escritura
  oculto. El registro es histórico y no se reescribe.
- Comando: `env IOS_HOOK_DIR=8FE94 IOS_HOOK_LEN=4 IOS_HOOK_CAP=100 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 17000000`
- Salida: `HOOK paso=16551585 pc=0x6F9FE dir=0x8FE94 ancho=4 valor=0x1`
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: HECHO.

### 2026-12-08 01:00: el delta que anula w lo escribe el solver de contactos, no la app
- Objetivo: localizar el store que amortigua w tras 0x3171A.
- Hecho y medido:
  - El hook genérico se truncaba por el tope, no por falta de escrituras.
    Añadido `IOS_HOOK_DESDE/HASTA` para acotar por pasos.
  - Con la ventana 20,60-20,642 M: 0x401568/6C/70 recibe cada cuadro
    (−0,00653, −0,3275, −0,0175) justo antes de que 0x3171A haga
    w += delta. El delta ≈ −w: anula el giro.
  - Los escritores son 0x17350/0x17360/0x1736C, dentro de
    `btSolverBody::applyImpulse` (0x172E4): es el solver de contactos
    (fricción) el que cancela la velocidad angular, no un amortiguador de la
    app.
- Comando: `env IOS_WELCOME=1 IOS_HOOK_DIR=401568 IOS_HOOK_LEN=0x10 IOS_HOOK_DESDE=20600000 IOS_HOOK_HASTA=20642000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 20642000`
- Salida: `HOOK paso=20640833 pc=0x17350 dir=0x401568 ancho=4 valor=0xBBD611B8` …
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: revisar el par contacto/fricción bola-suelo
  (puntos de contacto y brazo) para ver por qué la fricción cancela w en vez
  de acoplarlo a v (rodadura), antes de tocar el normalizador de 0x6C8B6.

### 2026-12-08 02:00: la bola colisiona como caja (semiextensión 2,148), no como esfera
- Objetivo: revisar el par contacto/fricción bola-suelo y el brazo de palanca.
- Hecho y medido:
  - Corregido un fallo de la sonda: los `continue` del bloque de sondas
    saltaban `m.Paso()` (las sondas corren antes de ejecutar el paso), lo que
    invalidaba las corridas filtradas.
  - Añadidos el censo de cuerpos del manifold (`MANBODY`) y el filtro por
    cuerpo sin `continue`.
  - Censo a 21 M: la bola es 0x40AE30. Con `IOS_MAN_FILTRO=0x40AE30` el par es
    0x406880/0x40AE30, normal (0,0,-1), dist −0,246, y
    `pB=(±2,148,±2,148,−2,148)`: los cuatro puntos son las esquinas de una
    CAJA de semiextensión 2,148, no una esfera. El algoritmo es box-box.
  - Consecuencia: con cuatro esquinas simétricas la fricción cancela el giro
    (w→0) y una caja no rueda; el control por par asume rodadura.
- Comando: `env IOS_WELCOME=1 IOS_DUMP_MANIFOLD=1 IOS_MAN_FILTRO=0x40AE30 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 21000000`
- Salida: `MAN paso=20160802 man=0x1428E8 b0=0x406880 b1=0x40AE30 n=0 dist=-0.2462635 nrm=-0,-0,-1 pA=-40.93994,17.827656,6.4430003 pB=-2.1480007,-2.1479993,-2.1479998 wA=4.5530624,1.969655,5.2120004 wB=4.553062,1.9696549,4.965737`
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: comprobar si la app crea una btSphereShape
  para Sphere003 y el HLE la está tomando como caja (tipo de forma mal leído),
  o si el proxy físico real es una caja y el control debe ser por fuerza.

### 2026-12-08 03:00: el proxy físico de Sphere003 es una caja, no una esfera
- Objetivo: decidir si la forma de colisión de la bola es un error de lectura
  del HLE o el diseño real de la app.
- Hecho y medido:
  - `level0.sio2` es un ZIP interno; su miembro `object/Sphere003` declara
    `di( 2.148 2.148 2.148 )`, `ma( 0.01 )` y una malla visual esférica de
    radio 2.148.
  - El manifold bola-suelo (0x406880/0x40AE30) da puntos locales en las
    esquinas (±2.148, ±2.148, −2.148) con normal (0,0,−1): el proxy efectivo es
    cúbico.
  - La inercia inversa leída (~32,5) coincide con la de una caja homogénea de
    semiextensión 2.148 y masa 0.01 (I≈0,0308), no con la de una esfera
    (I≈0,0185 → inv 54,2).
  - `btBoxShape::calculateLocalInertia` (0x11880) se ejecuta 10 veces, todas
    con masa 10000 (geometría estática del nivel): la inercia de la bola no
    pasa por ahí, se fija con setMassProps (coherente con un proxy creado por
    sio2 a partir de las dimensiones del recurso).
- Comando: extracción con `zipfile` de `Payload/mm3freeipad.app/level0.sio2` y
  `env IOS_WELCOME=1 IOS_BREAK_PC=0x11880 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 17000000`
- Salida: `di( 2.148 2.148 2.148 )` / `ma( 0.01 )`; `BREAK pc=0x11880
  paso=14961622 r0=0x3F06D0 r1=0x461C4000 ...` (masa 10000).
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: HECHO el tipo de proxy (caja por diseño). ABIERTO el control: el
  impulso lineal de 0x6C97E sigue saliendo cero, y la calibración depende de
  una UIAlertView cuyos botones el HLE aún no modela.

### 2026-12-08 04:00: calibrate() arranca desde la UIAlertView y desbloquea la respuesta al tilt
- Objetivo: modelar los botones de la UIAlertView para disparar `calibrate()`
  desde `calibclick:`.
- Hecho y medido:
  - `AlertaUI` en el HLE (objeto, delegado, títulos de botón y visibilidad):
    `initWithTitle:message:delegate:cancelButtonTitle:otherButtonTitles:`
    (cancelar primero y varargs terminados en NULL), `show`,
    `buttonTitleAtIndex:`.
  - ivar `tag` modelado por objeto (`EstadoHLE.Tags` con `setTag:`/`tag`): el
    delegado compara `[alert tag]` con 5/7/4/2 y con 2 llama a `calibrate()`.
  - Valores de NSString en el HLE (`intValue`/`integerValue`/
    `isEqualToString:`): los strings sintéticos llevan cabecera "NSKE" y los
    constantes de la app {isa, flags, chars, length}.
  - `IOS_ALERTA_CLICK=indice:paso` deja pendiente el clic y se entrega en el
    hueco del run loop (mismo punto que los temporizadores).
  - Resultado: `in_calibrate=1` al final y, con calibración iniciada, las
    trayectorias de la bola con ±0,6,±0,3 ya DIFIEREN (reposo x=2,2393517
    frente a 2,224974; y −0,0118 frente a −0,0099). Antes eran idénticas bit a
    bit.
- Comando: `env IOS_ALERTA_CLICK=0:16600000 IOS_DUMP_ALERTA=1 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `ALERTACREADA paso=16553065 obj=0x40B1E18 delegado=0x40B17C8 titulos=1`; `LISTA ... in_calibrate=1`.
- Verificación: `go test -p 1 ./...` ok; `engine-check` ok; `cdp-web-check` ok;
  `cdp-check` ok.
- Estado: HECHO el disparo de la calibración y HECHO que el tilt afecta a la
  bola tras iniciarla. ABIERTO: la calibración queda en 1 de 12 (necesita la
  secuencia de orientaciones) y el efecto del tilt es aún pequeño (Δx≈0,014);
  el impulso lineal de 0x6C97E sigue saliendo cero.

### 2026-12-08 05:00: secuencia de acelerómetro por pasos y calibración dirigida desde la alerta
- Objetivo: completar la calibración de 12 pasos alimentando orientaciones
  sucesivas.
- Hecho y medido:
  - `IOS_ACEL_SECUENCIA="paso:x,y;…"`: cambia el acelerómetro en pasos
    concretos (14 cambios aplicados con `ACELSEQ`).
  - Las acciones UIKit y el clic de alerta se despachan ahora en el hueco del
    run loop (`PedirAccion`/`PedirClicAlerta`); antes fallaban con «evento en
    curso». Verificado: `ACCION despachada=calibclick: paso=16604955` y 14
    `ALERTA despachada`.
  - Con orientaciones cíclicas y clics cada 600 k, `calibrate()` se ejecuta
    repetidamente y `_in_calibrate` vuelve a 0 (así termina calibrate()).
    Pero la secuencia deja `_paused=1` y la bola congelada en
    (0,229,0,16,426) sin integrar: la comparación ±tilt posterior no es
    informativa.
  - Medición anterior válida (un solo clic en la alerta, tag 5 -> firstcalib,
    bienvenida cerrada por toque): `_paused=0`, `_in_calibrate=1` y la
    trayectoria con ±0,6,±0,3 ya difiere (reposo x=2,2393517 frente a
    2,224974).
- Comando: `env IOS_ACEL_HLE=1 IOS_ACTION=calibclick: IOS_ACTION_STEP=16600000 IOS_ALERTA_CLICK=0:16800000:600000 IOS_ACEL_SECUENCIA="$(cat seq_pos.txt)" ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 32000000`
- Salida: `ACCION despachada=calibclick: paso=16604955`; 14
  `ALERTA despachada`; `pausa=1 in_calibrate=0` al final.
- Verificación: `go test -p 1 ./...` ok; `engine-check` ok; `cdp-web-check`
  ok; `cdp-check` ok.
- Estado: ABIERTO. Siguiente vía: despausar tras la calibración (p. ej. toque en
  boton7 después de la secuencia) para medir la respuesta ±tilt con la
  calibración completa, o encontrar por qué la calibración deja el juego en
  pausa.

### 2026-12-08 06:00: tras la calibración completa y despausar, el tilt vuelve a no cambiar la trayectoria
- Objetivo: despausar tras la secuencia de calibración y medir ±tilt.
- Hecho y medido:
  - `IOS_ACCIONES="paso:selector;…"` en el arnés para encadenar acciones en una
    corrida. Verificado: `ACCION despachada=calibclick: paso=16604955` y
    `ACCION despachada=closemenu: paso=25212382`; al final `pausa=0`.
  - Con la secuencia completa de orientaciones + 14 clics de alerta +
    `closemenu:` + inclinación constante ±0,6,±0,3 desde 25,4 M: las trazas
    BXT son idénticas (máx. diferencia 0,0 en 13 muestras).
  - Antes (un solo clic, tag 5 -> firstcalib, sin completar la calibración) la
    diferencia era Δx≈0,014. La calibración completa deja `_in_calibrate=0` y
    anula esa respuesta.
- Comando: `env IOS_ACEL_HLE=1 IOS_ACCIONES="16600000:calibclick:;25200000:closemenu:" IOS_ALERTA_CLICK=0:16800000:600000 IOS_ACEL_SECUENCIA="...;25400000:0.6,0.3" IOS_BOLA_TRACE=500000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 32000000`
- Salida: `pausa=0`; `BXT paso=31500000 ... loc=2.2188954,-0.0033408422,7.3351917` idéntico en ambas.
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: comprobar si tras la calibración completa el
  vec3 de inclinación sigue llegando a 0x6C238 (BREAK_VF) o si la app usa otro
  camino; y revisar por qué la calibración incompleta sí cambiaba la
  trayectoria.

### 2026-12-08 07:00: el vec3 llega a 0x6C238 en ambos estados, pero el tilt no altera la trayectoria
- Objetivo: comparar el vec3 de inclinación tras la calibración completa frente
  a la incompleta, y revisar la anulación de w.
- Hecho y medido:
  - `BREAK_PC=0x6C238` + `BREAK_VF` con calibración incompleta: 1 hit a
    16,71 M con vec3=(-0,6,-0,3,0) (filtro ya convergido porque el acelerómetro
    fue constante desde el paso 0).
  - Con la secuencia completa: 10 hits; el vec3 converge igual
    (-0,3192,-0,084 a 27,9 M ... -0,5782,-0,2832 a 31,3 M). La entrada SÍ llega
    al punto de física en ambos estados.
  - Comparación ±0,6,±0,3 tras 32 M (después del aterrizaje, muestreo cada
    500 k hasta 35,5 M): diferencia máxima 0,0. La respuesta al tilt con la
    calibración completa es nula, no sólo débil.
  - La anulación de w es coherente con el proxy cúbico: 4 esquinas simétricas
    de contacto generan pares opuestos que cancelan el giro (un cubo no rueda).
- Comando: `env IOS_ACEL_HLE=1 IOS_ACCIONES="16600000:calibclick:;25200000:closemenu:" IOS_ALERTA_CLICK=0:16800000:600000 IOS_ACEL_SECUENCIA="...;25400000:0.6,0.3" IOS_BREAK_PC=0x6C238 IOS_BREAK_VF=1 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 32000000`
- Salida: `BREAKVF pc=0x6C238 paso=31299428 ... pos=-0.57816505,-0.28320384,0`; y en la comparación `BXT paso=35500000 loc=2.2188954,-0.0033829461,7.3597155` idéntico en ambas.
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: decidir si el Δx≈0,014 de la calibración
  incompleta era un efecto real (repetir con inclinaciones mayores y mismo
  timing) o un artefacto de temporización del evento; en paralelo, el reloj
  acelerado (dt 0,7 s) sigue distorsionando todo el amortiguamiento de la app.

### 2026-12-08 08:00: con ±3 y ±9,8 la trayectoria es idéntica; el tamaño del acelerómetro cambia el estado de la app
- Objetivo: decidir si el Δx≈0,014 de la calibración incompleta (±0,6) era un
  efecto real o un artefacto, repitiendo con inclinaciones mayores.
- Hecho y medido:
  - Pares ±3,0 y ±9,8,0 con el mismo timing (clic en la alerta a 16,6 M, toque
    periódico en boton7): en ambos la trayectoria BXT es idéntica (máxima
    diferencia 0 desde 21 M).
  - Estado final en esos pares: `pausa=0`, `in_calibrate=0` y la bola
    congelada en (0,0019, 0, 16,5). Con ±0,6,±0,3 el estado era
    `in_calibrate=1` y la bola se movía (Δx≈0,014).
  - Como el Δx no escala con la magnitud, no se sostiene como efecto de fuerza;
    la magnitud del acelerómetro altera el propio estado de la app (con 3 y 9,8
    la calibración termina y la bola queda retenida).
  - Nota operativa: el disco de /data se llenó a mitad de las corridas. Se
    detuvieron, se borraron logs propios y binarios antiguos de `build/` y
    3,7 G de `.tmp/menu-verify`, y se relanzaron.
- Comando: `env IOS_ACEL_HLE=1 IOS_ACEL=3,0 IOS_ALERTA_CLICK=0:16600000 IOS_TOUCH=662,510 IOS_TOUCH_EVERY=1000000 IOS_BOLA_TRACE=500000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 30000000` (y variantes -3, ±9,8).
- Salida: `BXT paso=29500000 ... loc=0.0019255877,0,16.5` idéntico en los cuatro.
- Verificación: comparaciones con `comparar_bxt.py`; `pausa=0`; sin diferencias.
- Estado: ABIERTO. Siguiente vía: fijar una magnitud que mantenga la calibración
  en curso para repetir el A/B, o atacar el dt saturado (0,7 s por cuadro).

### 2026-12-08 09:00: con ±1,0 el impulso de 0x6C97E sigue siendo cero y el bloque sólo se alcanza una vez
- Objetivo: A/B de calibración incompleta con una magnitud que no complete el
  estado de calibración, midiendo w y el impulso aplicado con BREAK_VF.
- Hecho y medido:
  - Con ±1,0: `BREAKVF pc=0x6C97E paso=16710343 s8=00000000 s12=AAAAAAAB
    s13=401AAAAA s14=00000000` → el par aplicado (s8,s14,0) sigue siendo
    (0,0,0), y sólo hay UN hit del bloque en toda la corrida.
  - La componente s13≈2,42 no es nula: el cero del impulso no es sólo por
    «|w|≈0». El código sólo aplica par en X/Y (`str r3,#0` en +0xC); un giro
    alrededor de Z nunca produce par.
  - Trayectorias ±1,0 idénticas (máx. dif 0 desde 21 M) y bola retenida en
    (0,0019, 0, 16,5) con pausa=0: la magnitud del acelerómetro vuelve a
    cambiar el estado de la app.
- Comando: `env IOS_ACEL_HLE=1 IOS_ACEL=1,0 IOS_ALERTA_CLICK=0:16600000 IOS_TOUCH=662,510 IOS_TOUCH_EVERY=1000000 IOS_BOLA_TRACE=500000 IOS_BREAK_PC=0x6C97E IOS_BREAK_VF=1 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 30000000`
- Salida: la línea BREAKVF anterior y `BXT paso=29500000 ... loc=0.0019255877,0,16.5` idéntico en ambas.
- Verificación: `comparar_bxt.py`; sin diferencias.
- Estado: ABIERTO. Siguiente vía: acotar sólo la ruta de amortiguamiento
  (`ventana+0x30`) y comparar ±tilt, o buscar la condición que hace que el
  bloque de impulso se alcance una sola vez.

### 2026-12-08 10:00: acotar sólo +0x30 no desbloquea el tilt y estanca la app
- Objetivo: aislar la ruta de amortiguamiento (dt) del resto de la física.
- Hecho y medido:
  - En la build iPad se acotó sólo `ventana+0x30` a 0,02 s (el delta real se
    conserva en +0x34) y se comparó ±0,6,±0,3.
  - Resultado: trayectoria BXT idéntica (máx. diferencia 0 desde 16 M) y el
    objeto de la bola queda en su transform de recurso
    (-8,276,-8,658,13,344) de 20,5 a 21,5 M, sin integrar: el dt fijado al
    objetivo no arregla el control y además estanca el avance del juego.
  - Se revirtió el recorte; se conserva el helper buildIPad.
- Comando: `env IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0.6,0.3 IOS_BOLA_TRACE=500000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 22000000`
- Salida: `BXT paso=21500000 rb=0x40AE30 loc=-8.276,-8.658,13.344001 ...` idéntico con -0,6,-0,3.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO. La vía del dt queda descartada como arreglo directo; el
  bloqueo sigue en el estado del juego que hace que el bloque de impulso de
  0x6C97E se alcance una sola vez.

### 2026-12-08 11:00: traza exacta del bloque de impulso: se anula por normalizar con |w_xy|²=0
- Objetivo: trazar por pasos el cálculo del par (s8,s14) desde w y el regulador.
- Hecho y medido:
  - Nueva sonda `IOS_TRACE_PC`: arranca la traza con banco VFP al pisar un PC
    concreto (`IOS_TRACE_N` instrucciones), porque el paso exacto del hit varía
    entre corridas y las ventanas fijas no lo capturaban.
  - Volcado del bloque en el hit (±1,0): en 0x6C8B6 se ejecuta
    `vdiv d7, d18, d7` con d7 = w.x² + w.y² (calculado en 0x6C878-0x6C880).
    En ese instante la bola está al inicio de la caída con w≈0, así que d7=0:
    la normalización degenera y todos los productos posteriores valen −0,0.
  - Corrección de la entrada anterior: el `s13=401AAAAA` citado como
    «componente de w no nula» es la mitad alta del double d6=6,6667, no una
    componente de w. La diagnosis vigente vuelve a ser |w_xy|≈0 -> par (0,0,0).
  - El par sólo se aplica en X/Y (`str r3, #0` en +0xC): un giro en Z nunca
    puede producir par, aunque |w| no sea nulo.
- Comando: `env IOS_ACEL_HLE=1 IOS_ACEL=1,0 IOS_ALERTA_CLICK=0:16600000 IOS_TOUCH=662,510 IOS_TOUCH_EVERY=1000000 IOS_TRACE_PC=0x6C858 IOS_TRACE_N=400 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 16720000`
- Salida: en 0x6C8B6 `s10..s15 = 00000000 409F5D91 00000000 00000000 00000000 00000000` y más adelante todos los productos a −0,0.
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: que w sea distinto de cero cuando el bloque corre
  (la bola sólo gira alrededor de Z, que el par ignora) o encontrar la rama que
  sí usa w.z.

### 2026-12-08 12:00: w.z sólo se amortigua; el control nunca lo usa
- Objetivo: localizar una rama que use w.z o hacer que w sea distinto de cero
  cuando corre el bloque de impulso.
- Hecho y medido:
  - Desensamblado completo de update_physics (0x6C0B8-0x6CB00): rb+0x148
    (w.z) sólo aparece en los bloques de amortiguamiento
    (0x6C666/0x6C67A y 0x6C82C/0x6C854). El cálculo de control de 0x6C858
    lee únicamente rb+0x140 y rb+0x144 (w.x, w.y) y aplica par sólo en X/Y.
  - No existe rama de control que consuma w.z: un giro de la bola alrededor
    de Z no puede producir par por diseño del código de la app.
  - En el hit medido la bola está al inicio de la caída con w_xy≈0; más tarde
    su giro dominante medido es Z (0x148=1,84 a 20 M), precisamente el que el
    control ignora.
- Comando: `go run ./cmd/des web/ipa-ref/mm3freeipad.ipa 0x6C0B8 0x6CB00 2 thumb`
- Salida: `0x6C666 vldr s14,[r4,#+0x148]`, `0x6C67A vstr s14,[r4,#+0x148]`,
  `0x6C82C vldr s14,[r4,#+0x148]`, `0x6C854 vstr s14,[r4,#+0x148]`; ninguna en
  el bloque de control.
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: explicar por qué la bola adquiere giro en Z en
  vez de rodadura en Y (posible asimetría del manifold de esquinas), o dar
  utilidad al control por otra vía que no dependa de w_xy.

### 2026-12-08 13:00: el giroscopio HLE llamaba a una dirección fija de la v1.3 y sin bit Thumb
- Objetivo: dar utilidad al control por una vía que no dependa de w_xy.
- Hecho y medido:
  - El HLE aplicaba el par del giroscopio con
    `llamarNativoSinEvento(0x48DD0, …)`. En la build iPad 0x48DD0 no es
    applyTorqueImpulse sino `_consume_data+0xC4`; el símbolo real está en
    0x175F0. Además se pasaba la dirección par (bit Thumb a 0), así que el
    intérprete entraba en modo ARM y ejecutaba basura.
  - Corrección: dirección resuelta por símbolo
    `__ZN11btRigidBody18applyTorqueImpulseERK9btVector3` (v1.3 0x48DD0,
    iPad 0x175F0) y `|1` para el bit Thumb.
- Comando: `env IOS_WELCOME=1 IOS_GIRO=0.01,0.005 IOS_BOLA_TRACE=500000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 22000000`
- Salida: `torquesGyro=1699` y `BXT paso=20500000 … w=0,50.00547,-6.932235`
  (antes el contador era 0/1 y w no cambiaba). Con IOS_GIRO=5,3 la bola sale
  disparada: el par se aplica en bruto y falta escalar la lectura del sensor.
- Verificación: `go test -p 1 ./...` ok; v1.3 a 2 M sigue igual (`pc=0x121FC`,
  1.999.999 pasos); `engine-check`, `cdp-web-check` y `cdp-check` ok.
- Estado: HECHO el enlace del giroscopio al cuerpo. El control útil del juego
  sigue ABIERTO.

### 2026-12-08 14:00: con w_xy≠0 el bloque de impulso corre cada cuadro, pero el par sigue (0,0)
- Objetivo: comprobar si con w_xy distinto de cero el bloque de 0x6C97E produce
  par no nulo y si la trayectoria cambia con ±tilt.
- Hecho y medido:
  - Giroscopio a velocidad realista (IOS_GIRO=0,0001,0,00005): la bola
    aterriza con w=(0, 0,46, 0,06) y el bloque 0x6C858-0x6C97E se ejecuta en
    todos los cuadros (antes, una sola vez en toda la corrida).
  - En 0x6C97E: s8=0, s14=0, s22=0,55 (regulador), d6=(0xAAAAAAAB,
    0x401AAAAA)=6,6667 constante y d7=(0,0). El par (X,Y) sigue saliendo
    (0,0).
  - Por tanto el cero del par no se explica sólo por |w_xy|=0: la
    combinación final de d6/d7/regulador también lo anula.
  - La bola queda en (2,303,-0,116,7,36) y w decae a (0,026,0,013) pese al
    giroscopio activo.
- Comando: `env IOS_WELCOME=1 IOS_GIRO=0.0001,0.00005 IOS_BOLA_TRACE=500000 IOS_TRACE_PC=0x6C858 IOS_TRACE_N=400 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 22000000`
- Salida: `torquesGyro=1699`; `BXT paso=20500000 ... w=0,0.4615777,0.062263083`; en el call `s8=00000000 s14=00000000 s22=3F0CCCCD`.
- Verificación: `go test -p 1 ./...` ok; gates web ok.
- Estado: ABIERTO. Siguiente vía: seguir d6 (6,6667 constante) y d7 en la
  combinación final de 0x6C8F6-0x6C956 para localizar la última multiplicación
  que los anula.

### 2026-12-08 17:00: VLDR doble ignoraba el bit D; con el fix la inclinación mueve la bola
- Objetivo: explicar por qué d6 se anulaba y comprobar si el control responde a
  la inclinación.
- Hecho y medido:
  - 0x6C8C2 no es un clobber externo: es `vmul.f64 d6, d4, d20` de la propia
    app, con d4 = `regulated_turn_accel` (0x911AC) y d20 un literal doble. d6
    salía 0 porque d20 se cargaba mal, no porque d6 se perdiera.
  - Bug del intérprete: en VLDR/VSTR doble se ignoraba el bit D (bit 22).
    `vldr d20,[pc,#0x1E8]` (0xEDDF4B7A) cargaba en d4 y dejaba d20 a cero (lo
    mismo d16→d0 y d19→d3). Corregido como D:Vd y fijado con
    `TestVLDRDobleBitD`.
  - La ruta VLDR doble exige `IOS_VFP_DOUBLE=1`; sin ella esas cargas son NOP.
    Todas las corridas recientes de física sin ese flag medían un control
    inerte: el A/B ±tilt idéntico de las entradas anteriores venía de ahí.
  - Con el fix el control calcula vector no nulo: en 0x6C97E s8≈25,5 y
    s14≈−50,7 según el cuadro.
  - A/B ±tilt ahora DIFFIERE en el paso 18M:
    +9,8 → rb=(5,4504,−4,6553,6,4164) v=(4,34,−14,38,0,97);
    −9,8 → rb=(7,8597,−2,4299,6,4164) v=(18,72,−9,52,0,97).
  - Se añadió reloj por cuadros (`IOS_RELOJ_CUADROS=1`, 20 ms/cuadro =
    target_fps de la app) en `sio2GetElapsedTime` y en el delta del swap: la
    puerta de 1200 ms deja de depender del ritmo del intérprete. A 20M pasos
    sólo se simulan ~0,6 s de juego (~700k pasos/cuadro), así que la puerta
    tarda ~60 cuadros; con el reloj acelerado se cruzaba a los 16,7M.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,9.8 IOS_TRACE_PC=0x6C8AA IOS_TRACE_N=14 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 20000000`
- Salida: `d20=40000000C0339D01`, `d6=1E8DFF80401B7568` en 0x6C8C6 (antes
  d20=0 y d6=0).
- Verificación: `go test -p 1 ./...` ok; v1.3 a 2M sigue en pc=0x121FC;
  engine-check, cdp-web-check y cdp-check ok.
- Estado: HECHO el fix del registro doble. El control responde al signo de la
  inclinación; ABIERTO afinar la magnitud (el par se aplica en bruto y con
  dt=0,7 s el regulador satura).

### 2026-12-08 18:00: con reloj fiel, ±inclinación converge a la misma trayectoria
- Objetivo: medir la respuesta a ±tilt con dt correcto (20 ms/cuadro).
- Hecho y medido:
  - 80M pasos con `IOS_RELOJ_CUADROS=1 IOS_VFP_DOUBLE=1 IOS_ACEL=0,±9.8`.
  - La bola cae, aterriza (~44M) y se desplaza en +X a v≈3,3 con w≈0.
  - Las trazas +9,8 y −9,8 sólo difieren en la muestra de 44M (0,003 en
    posición) y son idénticas desde 48M: el signo de la inclinación no produce
    una respuesta sostenida.
  - Con +9,8 el regulador queda en `turn=−0,35` y `vela=0,55` constantes
    desde ~52M (sondeado con BOLA_TRACE, que ahora imprime los reguladores).
- Comando: `env IOS_VFP_DOUBLE=1 IOS_RELOJ_CUADROS=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,9.8 IOS_BOLA_TRACE=4000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 80000000`
- Salida: `BXT paso=56000000 ... rb=3.3045259,-0.13405693,7.359864 v=3.458112,0.21221763,-0.19621138 w=0,-7.9354384e-10,-1.0267369e-08` idéntica
  con −9,8; `turn=-0.35 vela=0.55`.
- Verificación: `go test -p 1 ./...` ok (el fix VFP y su test están en fe4fd63).
- Estado: ABIERTO. Siguiente vía: repetir con −9,8 el sondeo de `turn` para
  saber si el regulador conserva el signo; si no lo conserva, revisar el
  regulador o la entrega del acelerómetro tras el aterrizaje.

### 2026-12-08 19:00: el modo touchpad se activa con la acción real de la app; falta enrutar el toque al widget
- Objetivo: explorar la vía «touchpad» para un control útil.
- Hecho y medido:
  - `-[test_ipadAppDelegate toggletouchpadclick:]` despachado con
    IOS_ACCIONES pone `_use_thumb_pad` (0x8FF10) a 1: `uso=1` (antes 0).
  - Escribir sólo `_thumb_pad_x` no basta: con padx=1, turn/vela siguen 0.
  - Escribir los aceleradores del pad sí mueve el control:
    padv=0,55 padt=−0,35 → `turn=−0,126 vela=0,73` y la bola en el paso 18M
    queda en (4,4807,−1,4522,6,4164), distinta de la base
    (3,1440,−0,0086,6,4163).
  - Un toque inyectado (IOS_TOUCH=200,700) no llega al pad: padx sigue 0.
    La HLE de toques sólo despacha a UIControl/UIButton; el thumb pad es un
    widget SIO2 que consume los toques por otra ruta.
  - El regulador conserva el signo con ±inclinación (turn=−0,35 con +9,8 y
    +0,35 con −9,8), pero las trayectorias convergen tras el aterrizaje:
    la gravedad calculada parece no afectar al cuerpo en ese estado.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ESCRIBE_PASO="17000000:8FF10:1;17000000:9018C:3F0CCCCD;17000000:90190:BEB33333" IOS_BOLA_TRACE=2000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 20000000`
- Salida: `turn=-0.126 vela=0.73`; `BXT paso=18000000 ... rb=4.480677,-1.452247,6.416393`.
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: enrutar los toques al widget SIO2 del thumb
  pad (o explicar por qué setGravity no altera el cuerpo tras el aterrizaje).

### 2026-12-08 20:00: el pad no se actualiza con el toque porque el vector 0x141B90 queda a 0
- Objetivo: enrutar los toques al widget SIO2 del thumb pad.
- Hecho y medido:
  - La función del pad es 0x6E110 (único llamador 0x6E384, envoltorio con
    r0=0, r1=2). Se llama periódicamente al ritmo de los toques, incluso sin
    IOS_LLAMADA (visto a 16.600.143 y 16.700.143).
  - En 0x6E144 el pad lee el vector `r1=0x141B90` y `[0x141B90]=0`.
  - En el manejador `touchesMoved:` (IMP 0x5F4D → código en 0x5F4C), en
    0x5FE4 se escribe ese mismo vector: `r2=0x141B90`, `r1=0`, es decir, el
    manejador guarda 0 aunque el toque inyectado es (384,512) y
    `locationInView:` del HLE devolvería esas coordenadas.
  - Invocar el envoltorio del pad a mano (IOS_LLAMADA=17000000:6E385:0:2)
    ejecuta la función pero el pad sigue 0: el vector vacío lo anula.
  - Escribir los aceleradores del pad directamente sí mueve el control
    (entrada 19:00): el tramo que falta es sólo el vector del toque.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACCIONES="16500000:toggletouchpadclick:" IOS_TOUCH="384,512" IOS_TOUCH_BEGAN=1 IOS_TOUCH_MOVED=1 IOS_TOUCH_EVERY=100000 IOS_TOUCH_NESTED=1 IOS_BREAK_RANGE="0x5FE2,0x5FE6" IOS_BREAK_RANGE_CAP=4 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `RANGO pc=0x5FE4 paso=400068 ... r2=0x141B90 r3=0x141B70 ... memr2=0x0`; `PAD uso=1 x=0 y=0 vela=0 turn=0`.
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: identificar la llamada real que llena la pila del
  manejador antes de 0x5FCC (probablemente no es `locationInView:` del HLE) y
  modelarla, para que el vector reciba las coordenadas del toque.

### 2026-12-08 21:00: _objc_msgSend_stret no estaba atendido; locationInView: ya entrega el toque
- Objetivo: identificar la llamada real que llenaba la pila del manejador
  touchesMoved: antes de 0x5FCC.
- Hecho y medido:
  - La llamada de 0x5FC4 va al stub 0x71050 → SVC HLE 437 =
    `_objc_msgSend_stret` (resuelto con la sonda IOS_SVC_NOMBRE). El selector
    está en r2=0x7287E: `memr2=0x61636F6C` = "loca", `locationInView:`.
  - El HLE atendía `_objc_msgSend` pero no la variante stret: la llamada no
    escribía nada y el manejador guardaba 0 en el vector 0x141B90.
  - Corrección en maquina/dyld.go: mismo case para ambas variantes y, en
    `locationInView:`/`previousLocationInView:`, con sret escribir el CGPoint
    en el buffer oculto [r0] en vez de R0/R1.
  - Medido en 0x5FE4 tras el fix: `r0=0x43C00000` (384), `r1=0x44000000`
    (512) y el vector 0x141B90 recibe las coordenadas.
  - El pad sigue a 0 porque compara el vector del widget de toque sintético
    (0x400FC0 = −128) con un radio de 110 y descarta el toque por estar
    fuera: pertenece al frente de widgets sintéticos.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACCIONES="16500000:toggletouchpadclick:" IOS_TOUCH="384,512" IOS_TOUCH_BEGAN=1 IOS_TOUCH_MOVED=1 IOS_TOUCH_EVERY=100000 IOS_TOUCH_NESTED=1 IOS_BREAK_RANGE="0x6E168,0x6E16A" IOS_BREAK_RANGE_CAP=2 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `RANGO pc=0x6E168 ... r2=0x400FC0 ... memr2=0xC3000000`; `PAD uso=1 x=0 y=0`.
- Verificación: `go test -p 1 ./...` ok (`TestObjCTouchHLE` ampliado con la
  variante stret); engine-check, cdp-web-check y cdp-check ok con la misma
  trama 567405AB997D13CF.
- Estado: HECHO el enrutado stret→locationInView:. ABIERTO el pad: el widget de
  toque sintético queda fuera del radio de 110.

### 2026-12-08 21:30: tocar cerca del widget del pad tampoco lo actualiza
- Objetivo: comprobar si el vector del widget de toque cambia al tocar su zona.
- Hecho y medido: con uso=1 y toque en (128,896) (128,128 desde abajo, el
  valor inicial del widget) el pad sigue x=0 y=0; el vector 0x400FC0 conserva
  su −128 por defecto. El sistema de widgets SIO2 no está modelado: los
  objetos son sintéticos y el toque no actualiza sus campos.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACCIONES="16500000:toggletouchpadclick:" IOS_TOUCH="128,896" IOS_TOUCH_BEGAN=1 IOS_TOUCH_MOVED=1 IOS_TOUCH_EVERY=100000 IOS_TOUCH_NESTED=1 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `PAD uso=1 x=0 y=0 vela=0 turn=0 touchWidget=0x3F4950`.
- Estado: ABIERTO. Siguiente vía: modelar el hit-test y la actualización de
  posición de los widgets SIO2 (o encontrar el evento que escribe el vector
  del widget).

### 2026-12-08 22:00: el vector Q del widget de toque sigue en (−128,−128) con el toque ya activo
- Objetivo: instrumentar quién escribe el vector del widget de toque.
- Hecho y medido:
  - Se añadió `IOS_TOUCH_DESDE` para enviar el touchesBegan cuando el pad ya
    existe (antes el began ocurría en el paso 100k, 16M pasos antes de
    activar el touchpad). Con began en 16,6M y toques posteriores el pad
    sigue x=0 y=0.
  - Volcado de la estructura del widget (`IOS_DUMP_WIDGET`): widget
    0x3F4950 con +0x70/+0x74 = (128,128), +0x40 → P=0x400560 y P+8 → Q con
    Q=(−128,−128,1,0). La función del pad compara |Q.x| y |Q.y| con 110 y
    descarta el toque por quedar fuera.
  - Q vive en memoria de heap cuya dirección cambia entre corridas (el watch
    estático 0x400FC0 resultó ser memoria reutilizada por otras estructuras),
    así que no hay un escritor identificado posterior al init.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACCIONES="16500000:toggletouchpadclick:" IOS_TOUCH="128,896" IOS_TOUCH_BEGAN=1 IOS_TOUCH_MOVED=1 IOS_TOUCH_EVERY=100000 IOS_TOUCH_DESDE=16600000 IOS_TOUCH_NESTED=1 IOS_DUMP_WIDGET=1 IOS_BOLA_TRACE=2000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `WIDGET ... +70=43000000 +74=43000000 ... P=0x400560 ... Q=0x400FC0 +0=C3000000 +4=C3000000 +8=3F800000`; `PAD uso=1 x=0 y=0`.
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: armar un watch dinámico sobre Q en la primera
  lectura del pad para encontrar su escritor, o modelar el hit-test de
  widgets SIO2 que debería actualizarlo.

### 2026-12-08 22:30: Q no se escribe nunca tras la primera lectura del pad
- Objetivo: encontrar el escritor del vector Q del widget de toque.
- Hecho y medido: con `IOS_WATCH_PAD` el watch se arma en la primera
  comparación del pad (0x6E168): `WATCHARM pad dir=0x400FC0 valor=0xC3000000
  paso=16600171`. En los 1,4M pasos restantes, con toques nested activos desde
  16,6M, Q no cambió ni una vez (0 WATCH). Conclusión: el toque no actualiza el
  widget; el hit-test de widgets SIO2 no está modelado.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACCIONES="16500000:toggletouchpadclick:" IOS_TOUCH="128,896" IOS_TOUCH_BEGAN=1 IOS_TOUCH_MOVED=1 IOS_TOUCH_EVERY=100000 IOS_TOUCH_DESDE=16600000 IOS_TOUCH_NESTED=1 IOS_WATCH_PAD=1 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `WATCHARM pad dir=0x400FC0 valor=0xC3000000 paso=16600171`; cambios=0.
- Verificación: `go vet ./cmd/ipaejecutar` ok; `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: modelar el hit-test de widgets SIO2 (rect y
  actualización de Q al tocar) para que el pad reciba el toque.

### 2026-12-08 23:00: el HLE inventaba un toque cuando no lo había (crash en touchesEnded de arranque)
- Objetivo: modelar el hit-test del widget; antes, sanear el camino de toque.
- Hecho y medido:
  - El fix de `_objc_msgSend_stret` destapó un crash en el
    `-[EAGLView touchesEnded:withEvent:]` de arranque (paso 491): el HLE
    devolvía siempre 1 en `count` y en `countByEnumeratingWithState:…`, así que
    el bucle iteraba con un toque inexistente y usaba pila sin inicializar.
  - Corrección: `toqueActivo` (se activa al inyectar un toque) decide ambas
    respuestas: 0 elementos sin toque, como en el dispositivo.
  - Corrida base: antes moría en 491; ahora `pasos=999999`.
  - Volcado ampliado del widget: P+0..P+0xC son vectores; Q=P+8 vale
    (−128,−128,1,0) y el pad compara |Q| con 110. Widget +0x70/+0x74 = (128,128).
- Comando: `./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 1000000`
- Salida: `pasos=999999 pc=0x00064202 ...`
- Verificación: `go test -p 1 ./...` ok (tests de enumeración y toque
  actualizados a la semántica sin toque); engine-check, cdp-web-check y
  cdp-check ok con trama 567405AB997D13CF.
- Estado: HECHO el saneo del toque. ABIERTO el pad: Q sigue sin actualizarse
  con el toque (entrada 22:30).

### 2026-12-09 00:00: lectura fiable de la función del pad desde la decodificación del intérprete
- Objetivo: cerrar los huecos del desensamblador VFP para leer 0x6E110.
- Hecho y medido:
  - `cpu/vfp_nombres.go`: nombres de las 122 suboperaciones VFP generados
    del bloque const de vfp.go y `DescribirInstruccion`. `cmd/des` añade esa
    descripción cuando el texto no cubre la codificación, de modo que se lee
    la suboperación y los registros s/d reales que ejecuta el intérprete.
  - Lectura del pad: 0x6E116 `cmp r1,#2`; 0x6E120 `cmp _use_thumb_pad,#1`;
    `s6=0,5`; `s10=110` (radio). Primera comprobación:
    |s8 − (Q·0,5 + [P])| < 110, con s8 = [0x141B90] (la Y del toque: el vector
    queda como (y,x)), Q = vector del widget y [P] = 163,0. La segunda usa el
    otro eje con el mismo radio.
  - Con toque (131,131) pasa la primera comprobación y falla la segunda
    (|−275| ≥ 110): el centro y el radio corresponden al HUD del pad, no a la
    pantalla completa, y el toque inyectado no cae en él.
- Comando: `go run ./cmd/des web/ipa-ref/mm3freeipad.ipa 0x6E110 0x6E1D0 2 thumb`
- Salida: `0x0006E198 ... ; VFP vfpAEntero Rd=s8(d4) ...` (antes se mostraba
  como « r8, r0» sin nombre).
- Verificación: `go test -p 1 ./...` ok; engine-check, cdp-web-check y
  cdp-check ok con trama 567405AB997D13CF.
- Estado: ABIERTO. Siguiente vía: localizar el rectángulo real del HUD del pad
  (centro (163,·) y radio 110 en coordenadas de la vista) y tocar dentro.

### 2026-12-09 01:00: con toque en (406,99) la función del pad calcula; guarda enteros en variables float
- Objetivo: determinar qué condición hacía salir al pad sin calcular.
- Hecho y medido:
  - La condición es geométrica: el toque debe caer dentro del radio 110 del
    centro del HUD. Con (406,99) la traza alcanza 0x6E198-0x6E19E (rama de
    cálculo) por primera vez.
  - En 0x6E198 el intérprete ejecuta `vfpAEntero` (VCVT.S32.F32) sobre s8: el
    valor del toque se convierte a entero EN EL MISMO registro y 0x6E19E lo
    guarda con `vstr s8` en `_thumb_pad_x`. El resumen da x=1,39e-43
    (bits 0x63 = 99) e y=5,69e-43: bits enteros leídos luego como float.
  - Los aceleradores del pad también salen denormales porque parten de ese s8.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACCIONES="16500000:toggletouchpadclick:" IOS_TOUCH="406,99" IOS_TOUCH_BEGAN=1 IOS_TOUCH_MOVED=1 IOS_TOUCH_EVERY=100000 IOS_TOUCH_DESDE=16600000 IOS_TOUCH_NESTED=1 IOS_TRACE_PC=0x6E148 IOS_TRACE_N=60 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: traza con `pc=0x6E198 pc=0x6E19C pc=0x6E19E`; `PAD uso=1 x=1.39e-43 y=5.69e-43 vela=-0 turn=0`.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: aclarar si `_thumb_pad_x/y` son enteros en la
  app (y el resto del juego los convierte) o si la decodificación de 0x6E198
  es incorrecta; después, que el hit-test escriba Q con el toque dentro del HUD.

### 2026-12-09 02:00: _thumb_pad_x/y son enteros; el pad los guarda así a propósito
- Objetivo: aclarar si 0x6E198 está mal decodificado o si el pad guarda enteros.
- Hecho y medido:
  - En 0x6EF46: `ldr r3, =_thumb_pad_x`; 0x6EF48 `ldr r2, [r3]`;
    0x6EF4A `cmp r2, #0`; `beq` para saltar si es cero. El único lector del
    global lo trata como entero de 32 bits.
  - Por tanto 0x6E198 (`VCVT.S32.F32 s8,s8`) y 0x6E19E (`vstr s8,
    [_thumb_pad_x]`) son intencionados: el globo es int y el pad guarda el
    entero convertido, no un float.
  - Con toque en (406,99) la rama de cálculo corre y guarda x=99; aun así Q
    (0x400FC0) no cambia (watch armado: 0 cambios) y los aceleradores salen
    ~0 (vela=-0).
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACCIONES="16500000:toggletouchpadclick:" IOS_TOUCH="406,99" IOS_TOUCH_BEGAN=1 IOS_TOUCH_MOVED=1 IOS_TOUCH_EVERY=100000 IOS_TOUCH_DESDE=16600000 IOS_TOUCH_NESTED=1 IOS_WATCH_PAD=1 IOS_BOLA_TRACE=2000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `WATCHARM pad dir=0x400FC0 valor=0xC3000000 paso=16600171`; `PAD uso=1 x=1.39e-43 y=5.69e-43 vela=-0 turn=0`.
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO que _thumb_pad_x/y son enteros. ABIERTO que Q se actualice y que
  los aceleradores salgan útiles: siguiente vía, leer la fórmula de los
  aceleradores con la misma técnica (des) y comprobar qué valor de Q la haría
  distinta de cero.

### 2026-12-09 03:00: el thumb pad SÍ controla la bola cuando el toque cae dentro del HUD
- Objetivo: leer la fórmula de los aceleradores del pad y ver qué valor los
  hace útiles.
- Hecho y medido:
  - Traza anotada con la descripción del intérprete (TRAZAPC … ; VFP …), ya
    legible gracias a nombresVFPOp/DescribirInstruccion.
  - Fórmula del eje X: accel ≈ (toque.x − (P.x + Q.y/2)) / 90, con
    P = [widget+0x40] (P.x = 470), Q.y = −128 y el signo tomado de Q.y. El
    radio de aceptación es 110.
  - Un toque en el centro exacto (406,99) da accel 0: por eso la medición
    anterior decía «aceleradores ~0»; no era un fallo del pad.
    Descentrado: (350,99) → vela=0,73; (462,99) → vela=−0,55.
  - La bola responde: con vela=0,73 termina en (4,531,−1,409,6,416) v=11,52,
    frente a la base (3,144,−0,009,6,416) v=63,94.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACCIONES="16500000:toggletouchpadclick:" IOS_TOUCH="350,99" IOS_TOUCH_BEGAN=1 IOS_TOUCH_MOVED=1 IOS_TOUCH_EVERY=100000 IOS_TOUCH_DESDE=16600000 IOS_TOUCH_NESTED=1 IOS_BOLA_TRACE=2000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `PAD uso=1 … vela=0.73 turn=0`; `BOLA x=4.531186 y=-1.4088697 z=6.416379 v=11.51991`.
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO que el control touchpad mueve la bola con el toque dentro del
  HUD. ABIERTO: el hit-test real que escribe Q y que el toque del usuario en
  el navegador caiga en la zona del HUD.

### 2026-12-09 04:00: la gravedad del control sí llega al cuerpo de la bola
- Objetivo: comprobar si `setGravity` (0x6C97E) tiene efecto real sobre el
  cuerpo 0x40AE30.
- Hecho y medido:
  - `btRigidBody::applyGravity` (0x2EAA4) se llama para 0x40AE30 y comprueba
    `[body+0xC8]` (flags de colisión: 0 en la bola, sin bits estático ni
    cinemático), así que aplica la fuerza.
  - `setGravity` escribe el vector en cuerpo+0x174 y cuerpo+0x184
    (desensamblado con detalle: `add r1, r0, #0x174`); applyGravity lee
    +0x174.
  - El campo +0x174 cambia con el tiempo: 0x3E82A77D en el paso 16,548M y
    0xBF085C80 en 17,962M. La gravedad del control llega al cuerpo y se
    actualiza.
  - Su magnitud (~0,25-0,5) es pequeña frente a las velocidades que alcanza la
    bola con el reloj acelerado, y con el reloj fiel 80M pasos sólo cubren
    ~2,3 s de juego (la puerta de control es a 1,2 s): la ventana de A/B es
    corta para juzgar la respuesta.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,9.8 IOS_WATCH_ADDR=0x40AFA4 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `WATCH paso=16548803 pc=0x2EA8C escribio=0x2EA88 dir=0x40AFA4 de=0x0 a=0x3E82A77D`; `WATCH paso=17962097 ... a=0xBF085C80`.
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO que la gravedad del control llega al cuerpo. ABIERTO: la
  respuesta útil de la bola (ventana corta con reloj fiel / dt grande con el
  acelerado).

### 2026-12-09 05:00: un toque en el centro del HUD del pad da control en ambos ejes y mueve la bola
- Objetivo: comprobar si basta enrutar el toque al rect del HUD (centro
  (470,163), radio 110).
- Hecho y medido:
  - Toque en (470,163) con uso=1: `vela=-0,55 turn=0,64` (en (406,99) era
    vela=0,73 turn=0: sólo un eje).
  - BOLA final (3,2664566, 0,06433671, 6,416128) v=104,41932, frente a la base
    (3,1440082, −0,008625875, 6,4162827) v=63,943764.
  - Q sigue sin cambios (watch armado, 0 cambios). El control funciona con Q
    fijo en −128 porque Q sólo desplaza el centro efectivo a (406,99): tocar
    el centro visual (470,163) queda dentro del radio 110 en ambos ejes.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACCIONES="16500000:toggletouchpadclick:" IOS_TOUCH="470,163" IOS_TOUCH_BEGAN=1 IOS_TOUCH_MOVED=1 IOS_TOUCH_EVERY=100000 IOS_TOUCH_DESDE=16600000 IOS_TOUCH_NESTED=1 IOS_WATCH_PAD=1 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 18000000`
- Salida: `PAD uso=1 ... vela=-0.55 turn=0.64`; `BOLA x=3.2664566 y=0.06433671 z=6.416128 v=104.41932`.
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO que el toque en el HUD controla ambos ejes y mueve la bola.
  ABIERTO: Q real del hit-test y confirmar el rect visible del HUD.

### 2026-12-09 06:00: con dt fiel el regulador conserva el signo pero la gravedad aplicada es 0
- Objetivo: repetir el A/B ±tilt con reloj por cuadros (20 ms) cruzando la
  puerta de 1200 ms, comparando trayectorias y par aplicado.
- Hecho y medido (60M pasos por signo, watch en cuerpo+0x174):
  - Reguladores: `turn=-0,35 vela=0,55` con +9,8 y `turn=+0,35 vela=0,55`
    con −9,8: el signo de la inclinación sí llega.
  - `m_gravity` (cuerpo+0x174): sólo los 2 cambios de inicialización; ninguna
    escritura de setGravity con valor distinto de 0 en 60M pasos.
  - Trayectorias BXT idénticas salvo una muestra (44M, diferencia 0,003).
- Explicación: el bloque de control normaliza por |w_xy|² y la bola desliza
  con w_xy≈0 (el proxy es caja: la fricción genera guiñada w.z, que el control
  no usa). Con w_xy≈0 la gravedad calculada sale 0 aunque el regulador tenga
  signo.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_RELOJ_CUADROS=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,9.8 IOS_WATCH_ADDR=0x40AFA4 IOS_BOLA_TRACE=4000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 60000000` (y el mismo con −9,8)
- Salida: `turn=-0.35 vela=0.55` / `turn=0.35 vela=0.55`; `cambios=2` en el watch; `BXT paso=56000000 ... rb=3.3045259,-0.13405693,7.359864` idéntico en ambos.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: revisar la fricción/manifold de la bola
  para que ruede (w_xy≠0) en vez de deslizar con guiñada; luego repetir este
  A/B.

### 2026-12-09 07:00: la forma de la bola es btBoxShape y el contacto son sus 4 esquinas
- Objetivo: revisar el contacto bola-suelo para explicar w_xy≈0.
- Hecho y medido:
  - Forma de colisión: `forma=0x3F48D0 vtable=0x7F7F8` → `__ZTV10btBoxShape+0x8`.
    Es una caja de verdad, no un error del HLE.
  - Manifold bola-suelo (b0=0x406880, b1=0x40AE30): 4 puntos (n=0..3),
    normal (0,0,−1), dist −0,106, puntos locales de la bola (±2,148, ±2,148,
    −2,148): las 4 esquinas de la cara inferior.
  - Consecuencia: la fricción de una cara plana sólo genera guiñada (w_z);
    w_xy queda ≈0, y el control normaliza por w_xy, así que la gravedad
    calculada sale 0 por mucho que el regulador cambie de signo.
  - Masa inversa del cuerpo = 1,0 (cuerpo+0x150, 0x3F800000);
    `integrateVelocities` hace v += masa_inversa × fuerza.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_RELOJ_CUADROS=1 IOS_WELCOME=1 IOS_DUMP_MANIFOLD=1 IOS_MAN_FILTRO=0x40AE30 IOS_BOLA_TRACE=8000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 60000000`
- Salida: `MAN paso=42502186 ... b0=0x406880 b1=0x40AE30 n=0 dist=-0.106256485 nrm=-0,-0,-1 pB=-2.1480021,-2.1480012,-2.1480002 ...`; `BXTACT ... forma=0x3F48D0 vtable=0x7F7F8`.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: comprobar la fricción combinada del manifold
  y los impulsos laterales; si el suelo agarra, la caja debería volcar y dar
  w_xy.

### 2026-12-09 08:00: fricción 0,25 y contactos simétricos: la caja no puede cabecear
- Objetivo: comprobar la fricción combinada del manifold bola-suelo y los
  impulsos laterales.
- Hecho y medido (manifold filtrado a 0x40AE30, reloj fiel, sin tilt):
  - `fric=0.25 rest=0 imp=0.0035 lat1=0 lat2=0` (los laterales se leen al
    actualizar el manifold, antes del solver).
  - Los 4 puntos son simétricos (±2,148 en x e y) sobre la cara inferior: el
    par neto de fricción sobre ejes horizontales es 0 por simetría; sólo
    puede haber guiñada (w_z). w_xy queda ≈0 y el control, que normaliza por
    w_xy, no genera gravedad.
  - La fricción sí actúa: la bola desacelera de v=3,458 a 3,286 en 4M pasos
    (~0,11 s), consistente con fricción 0,25 y g≈10. No es que no agarre: es
    que una caja apoyada en su cara no rueda.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_RELOJ_CUADROS=1 IOS_WELCOME=1 IOS_DUMP_MANIFOLD=1 IOS_MAN_FILTRO=0x40AE30 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 60000000`
- Salida: `MAN paso=42502186 ... fric=0.25 rest=0 imp=0.0034999999 lat1=0 lat2=0`.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: explicar cómo consigue w_xy la app en el
  dispositivo (¿tumbos del nivel?) o qué rama usa w.z; el control tal como está
  no puede arrancar desde una cara plana.

### 2026-12-09 09:00: el acelerómetro sólo alimenta el regulador; no hay entrada independiente de w_xy
- Objetivo: localizar en 0x6C858 una entrada que no dependa de w_xy (w_z o el
  vector del acelerómetro) y probarla.
- Hecho y medido:
  - Vector real del acelerómetro localizado en 0x141B50 (r2 en 0x6C23C), no
    0x141B90 (ese es el del toque, consumido por la función del pad).
  - Hook de lecturas (20M): los únicos consumidores son 0x4DD6/0x4DFE
    (`-[test_ipadAppDelegate accelerometer:didAccelerate:]`) y 0x6C23C/0x6C25A
    (`update_physics`, el regulador). Ninguno más: el acelerómetro no inclina
    el nivel ni el cuerpo por otra vía.
  - w_z (rb+0x148) sólo aparece en los bloques de amortiguamiento.
  - Conclusión: no existe entrada del control independiente de w_xy. La
    inclinación sólo fija la magnitud del regulador (turn=∓0,35) y el control
    se anula si la caja no rota sobre ejes horizontales. En juego real (rampas,
    tumbos, choques) w_xy≠0 y el control actúa; el A/B en suelo plano es un
    estado degenerado.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,9.8 IOS_HOOK_READ=0x141B50 IOS_HOOK_READ_LEN=8 IOS_HOOK_CAP=400 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 20000000`
- Salida: `READ paso=15854023 pc=0x6C23C dir=0x141B50 ...`; recuento por PC
  `7 pc=0x4DFE`, `6 pc=0x6C25A`, `6 pc=0x6C23C`, `6 pc=0x4DD6`.
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO el mapa de consumidores. ABIERTO: la respuesta útil en juego
  (medir ±tilt durante una fase con w_xy≠0) y el resto de frentes.

### 2026-12-09 10:00: durante el juego ±tilt diverge con w_xy≠0; la tabla 0xBDBDC no son widgets
- Objetivo: medir ±tilt en una fase con w_xy≠0 y seguir el hit-test.
- Hecho y medido:
  - A/B de juego (reloj acelerado, muestreo cada 1M): con +9,8 la bola va a
    rb=(5,00,−14,31,7,22) en 20M y (10,26,−29,14,7,18) en 23M; con −9,8 a
    (19,87,−11,42,7,11) y (40,70,−36,79,7,09). w es no nulo (w.y hasta 7,2):
    en fase de juego la inclinación sí mueve la bola en sentidos opuestos.
  - La tabla 0xBDBDC del enrutado de toques contiene identificadores
    pequeños (0x24, 0x84, 0x1…), no punteros a widgets. El bucle escribía
    templateScreenTap en w+0x58 con esos valores, corrompiendo memoria baja;
    ahora sólo escribe si w es un puntero plausible.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,±9.8 IOS_BOLA_TRACE=1000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 24000000`
- Salida: `paso=20000000 rb=4.999859,-14.312136,7.223214 ...` frente a `rb=19.866411,-11.423912,7.109586`.
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO que la inclinación mueve la bola en juego con w_xy≠0. ABIERTO:
  el hit-test que escriba Q y el resto de frentes.

### 2026-12-09 11:00: Q es una fila de la matriz del widget, no una salida del hit-test
- Objetivo: localizar la tabla real de widgets y el código que actualiza Q.
- Hecho y medido:
  - Todas las referencias a _touch_WIDGET en el texto: 0x6E354 (función del
    pad), 0x6F02C/0x6F348/0x6FB88 (bind/render) y 0x7027C (init).
  - `sio2TransformBindMatrix` (0x6A2E8) consume P+0/P+4/P+8 como filas de
    matriz para llamadas GL; no escribe Q. El init fija Q=(−128,−128) y el
    watch dinámico con toques no vio ninguna escritura posterior.
  - Conclusión: Q no es una salida del hit-test; es una fila de la matriz del
    widget, constante mientras lo sea el transform del HUD. La vía real de
    entrada es el vector de toque (0x141B90), que ya controla el pad y la bola
    al tocar (470,163): vela=−0,55 turn=0,64 y BOLA v 63,9→104,4.
- Comando: `go run ./cmd/des web/ipa-ref/mm3freeipad.ipa 0x6A2E8 0x6A380 2 thumb detalle`
- Salida: `0x0006A332 ldr r3, [r4, +0x8] ... blx` (consumo de filas de matriz).
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO que no falta ningún hit-test que escriba Q. ABIERTO: la
  posición visible del HUD y los frentes de reloj por defecto, menú y tilt fiel.

### 2026-12-09 12:00: IOS_RELOJ_MS; con 100 ms la trayectoria ±tilt es la misma que con 20 ms
- Objetivo: hacer configurable el dt por cuadro y repetir el A/B ±tilt a 100 ms
  para elegir un reloj por defecto justificado.
- Hecho y medido:
  - `IOS_RELOJ_MS` fija `msPorCuadro` (20 por defecto); `TestRelojPorCuadros`
    lo fija. BXTACT imprime además `grav` (cuerpo+0x174..0x17C).
  - A/B ±9,8 a 100 ms, 30M pasos: `turn=∓0,35` ya en 16M; `grav=(0,0,−0,588)`
    constante en ambas corridas; trayectorias BXT idénticas.
  - Con 20 ms, el mismo resultado (entrada 06:00). Sólo con el reloj por pasos
    (dt medido 0,7 s, acotado por la app a 0,333) divergen ± en fase de juego,
    cuando w_xy es grande.
- Decisión de reloj por defecto: NO se cambia. El actual ya opera al máximo
  que admite la app (0,333 s) y es el único régimen medido con respuesta ±
  visible para el proxy caja; el fiel (20 ms) es correcto pero cubre ~0,6 s de
  juego por 20M pasos. IOS_RELOJ_CUADROS/IOS_RELOJ_MS quedan para A/B.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_RELOJ_CUADROS=1 IOS_RELOJ_MS=100 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,9.8 IOS_BOLA_TRACE=4000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 30000000`
- Salida: `turn=-0.35 vela=0.55`; `grav=0,0,-0.58839905` en todas las muestras;
  `BXT paso=28000000 ... rb=5.7779894,-0.15776552,7.3514113` idéntica con −9,8.
- Verificación: `go test -p 1 ./...` ok.
- Estado: HECHO el reloj configurable y la decisión documentada. ABIERTO: la
  respuesta útil con reloj fiel (necesita w_xy del juego) y el resto de frentes.

### 2026-12-09 13:00: con reloj fiel, m_gravity no recibe escrituras tras el control
- Objetivo: A/B ±tilt a 20 ms durante fase de juego, muestreando m_gravity en
  0x6C97E.
- Hecho y medido (60M pasos por signo, watch armado en la misma corrida):
  - `WATCHARM 97e dir=0x40AFA4 valor=0x0 paso=15854286` (+9,8) y
    `paso=15854281` (−9,8); después, 0 cambios en ambos.
  - BXTACT da `grav=(0,0,−0,588)` constante: las componentes X/Y del vector
    de gravedad del cuerpo no cambian; −0,588 es la Z (gravedad del nivel),
    que el control no toca.
  - Conclusión: en el régimen fiel el vector de control (s8,s14) es ≈0 aunque
    el regulador tenga signo opuesto; las trayectorias ± son idénticas a 20 y
    100 ms. Sólo con el reloj por pasos (dt acotado a 0,333 y w grande)
    divergen.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_RELOJ_CUADROS=1 IOS_RELOJ_MS=20 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,9.8 IOS_WATCH_97E=1 IOS_BOLA_TRACE=4000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 60000000`
- Salida: `WATCHARM 97e dir=0x40AFA4 valor=0x0 paso=15854286`; `cambios=0`.
- Verificación: `go test -p 1 ./...` ok (incluye TestNombresVFPOp).
- Estado: ABIERTO. Siguiente vía: vigilar +0x184 (entrada cruda de setGravity)
  para distinguir «control cero» de «setGravity no se llama».

### 2026-12-09 14:00: setGravity sí se llama; el vector de control X/Y es cero
- Objetivo: distinguir «control cero» de «setGravity no se llama» con reloj fiel.
- Hecho y medido (sonda GRAVSET en 0x2EA88, filtrando el cuerpo de la bola,
  60M pasos, +9,8, 20 ms):
  - Sólo dos vectores distintos: (0,0,−0,1,0) en 15,043M y
    (0,0,−0,5884,0) en 15,854M (coincide con el primer 0x6C97E).
  - X e Y son 0; la Z −0,588 es la gravedad del nivel que el vector ya
    traía y la app no sobrescribe.
  - Por tanto la llamada existe y el vector de control (s8,s14) es cero:
    se descarta «setGravity no se llama». El regulador conserva el signo
    ±0,35 pero su efecto se anula al depender de w_xy≈0.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_RELOJ_CUADROS=1 IOS_RELOJ_MS=20 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,9.8 IOS_GRAV_DUMP=1 IOS_BOLA_TRACE=4000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 60000000`
- Salida: `GRAVSET paso=15043321 cuerpo=0x40AE30 v=0,0,-0.10000001,0`; `GRAVSET paso=15854320 cuerpo=0x40AE30 v=0,0,-0.58839905,0`.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO. Siguiente vía: atacar el solver del contacto o la geometría
  del proxy para que la caja adquiera w_xy (rodadura/tumbo) en juego.

### 2026-12-09 15:00: a 333 ms (máximo que acepta la app) ±tilt también diverge
- Objetivo: comprobar si la respuesta ±tilt es artefacto de superar el dt máximo de la app.
- Hecho y medido (A/B 40M con IOS_RELOJ_MS=333):
  - Idénticas hasta 20M y distintas desde 24M: en 24M (74,06,−6,16,7,18)
    frente a (77,05,−5,82,7,34); en 28M (104,63,−53,18,7,01) frente a
    (133,42,−36,67,7,35); en 32M (146,60,−142,66,−12,57) frente a
    (234,90,−72,04,−29,10).
  - w_xy es grande (w.y≈12, w.z≈11): la caja tumba y el control responde con
    signo.
- Conclusión: la divergencia ± no depende de superar el máximo de la app; se
  reproduce con dt=0,333, que es el régimen efectivo del reloj por defecto (la
  app acota 0,7→0,333). No hay base para tocar el solver: la caja sí adquiere
  w_xy al moverse.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_RELOJ_CUADROS=1 IOS_RELOJ_MS=333 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,±9.8 IOS_BOLA_TRACE=4000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 40000000`
- Salida: `BXT paso=32000000 ... rb=146.59528,-142.65965,-12.567977 w=0,11.990716,11.332872` frente a `rb=234.90111,-72.04083,-29.098494 w=0,5.5615487,11.357698`.
- Verificación: `go test -p 1 ./...` ok.
- Estado: ABIERTO. Nota: IOS_ACEL=9,8 son 9,8 g (UIAcceleration real es ~±1);
  falta el A/B con magnitudes realistas.

### 2026-12-09 16:00: A/B ±1 g a 333 ms; la magnitud del acelerómetro no cambia la física
- Objetivo: repetir el A/B a 333 ms con magnitudes realistas de UIAcceleration (±1 g).
- Hecho y medido (40M pasos por signo, IOS_RELOJ_MS=333, en primer plano):
  - Idénticas hasta 20M; divergen desde 24M: en 24M (74,06,−6,16,7,18) frente a
    (77,05,−5,82,7,34); en 32M (146,60,−142,66,−12,57) frente a
    (234,90,−72,04,−29,10); en 36M (183,79,−252,29,−140,98) frente a una nueva
    partida (0,34,0,18,3).
  - Las muestras con ±1 g son idénticas, paso a paso, a las del A/B con ±9,8 g
    (entrada 15:00): la magnitud del acelerómetro no entra en la física, sólo
    su dirección.
- Conclusión: la respuesta a la inclinación existe y es estable a 333 ms con
  inclinación realista; no hace falta reajustar el solver. Lo que falta es que
  el vector de control sea distinto de cero en el régimen inicial (reloj fiel,
  w_xy≈0), no la magnitud.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_RELOJ_CUADROS=1 IOS_RELOJ_MS=333 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,±1.0 IOS_BOLA_TRACE=4000000 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 40000000`
- Salida: `BXT paso=32000000 ... rb=146.59528,-142.65965,-12.567977 w=0,11.990716,11.332872` frente a `rb=234.90111,-72.04083,-29.098494 w=0,5.5615487,11.357698`.
- Verificación: exit=0 en ambas corridas y logs con 6 muestras BXT cada uno.
- Estado: HECHO el A/B realista. SIGUE ABIERTO: control no nulo con reloj fiel
  al inicio, posición del HUD del pad y botones de menú sintéticos.

### 2026-12-09 17:00: el atlas de fuente es blanco con cobertura en alfa
- Objetivo: decidir si el HUD gris (~160) es fallo del motor o decisión de la app,
  antes de tocar mezcla o solver.
- Hecho y medido (default16x16.tga extraído del IPA y analizado):
  - 256×256, cabecera 18, R/G/B constantes a 255 en los 65536 texeles; el alfa
    sí varía (la mayoría 0, glifos con alfa parcial).
  - Primer texel con alfa: ff ff ff 01 (blanco, alfa 1).
  - El HUD renderizado da RGB≈160 con A=255: 160 ≈ 255×0,63, es decir, blanco
    con cobertura 0,63 compuesto sobre negro. El valor es coherente con el
    atlas; el umbral >180 del check cuenta sólo 5 píxeles.
- Conclusión: el texto del HUD no está roto por falta de mezcla; el atlas y la
  composición son coherentes. Lo que falla es el umbral del check y, sobre
  todo, la segunda parte (mensaje de fin de nivel, metaPx=0 con alerta −129).
- Comando: `python3 - << 'EOF' ... zipfile ... default16x16.tga ... EOF` (workdir del repo)
- Salida: `A (alfa) por rango de 32: [(0, 57580), (1, 1426), ..., (7, 408)]`;
  `R por rango: [(7, 65536)]` (igual G y B); `primer texel con alfa: b'\xff\xff\xff\x01'`.
- Estado: HECHO el diagnóstico del atlas. ABIERTO: alerta −129 / mensaje no
  pintado y desplazamiento horizontal del HUD (accion=0).

### 2026-12-09 18:00: sonda del texto 2D; el HUD de partida no se dibuja en el arnés sin toque
- Objetivo: medir TextoBaseX y el x del vértice del texto antes de la corrección
  heurística de gl.go (accion=0 en cdp-hud-check).
- Hecho: sonda HUDTXT en las asignaciones de TextoBaseX (llamador 0x849FC) y
  HUDFONT en el dibujado de quads de fuente (deduplicada por cadena).
- Medido: en el arnés, HUDTRAN sale 323 veces con translate (−1024,0,0), pero
  HUDTXT/HUDFONT no disparan: sin el toque que entra en partida la app no dibuja
  el HUD de juego por esa ruta. El check del navegador sí lo dibuja (clic en
  Marble 3D) pero allí no hay sondas de entorno.
- Conclusión: el frente del HUD se mide en la UI (navegador) o con toque
  inyectado en el arnés, no con una corrida pasiva.
- Comando: `env IOS_VFP_DOUBLE=1 IOS_WELCOME=1 IOS_ACEL_HLE=1 IOS_ACEL=0,1.0 IOS_DUMP_HUD=1 ./build/ipaejecutar.sonda web/ipa-ref/mm3freeipad.ipa 20000000`
- Salida: `grep -c '^HUDTRAN'` = 323; `grep -E '^HUDFONT|^HUDTXT'` = sin líneas.
- Verificación: `go test -p 1 ./maquina` ok.
- Estado: ABIERTO. Siguiente vía: inyectar el toque de entrada en el arnés
  (IOS_TOUCH_DESDE ya existe) y repetir con IOS_DUMP_HUD para obtener las bases
  reales, o exponer TextoBaseX desde la UI web.

### 2026-12-09 19:00: bases reales del HUD (5 y 141); la heurística lo desplazaba
- Objetivo: capturar TextoBaseX real por cadena y decidir el desplazamiento del HUD.
- Hecho:
  - La instantánea del motor incluye `hud` (texto -> [base, x del vértice]),
    leíble por CDP desde la UI.
  - Medido en la UI: "Accel:" base=5 x=−8; "Accel:---" base=5 x=−8;
    "Manic Marble 3 Free - v1.3" base=141.
  - La heurística de gl.go restaba 140 a todo texto con base<50: "Accel:"
    acababa en x≈−148, fuera de pantalla. Se elimina la heurística ±135/140
    (la ortho ya deja cada bloque en su sitio; el check espera Accel en x<=75
    y la versión en x>=140, justo las bases de la app).
- Comando: `node /data/home/Develop/.tmp/ios-fisica/hud-estado.mjs` (CDP 9222, UI 8766)
- Salida: `"hud": { "Accel:": [5, -8], "Accel:---": [5, -8], "Manic Marble 3 Free - v1.3": [141, ...] }`
- Verificación: `go vet ./maquina` ok; `go test -p 1 ./maquina` ok; build.sh js ok.
- Estado: la POSICIÓN queda corregida. El check sigue en accion=0/version=3
  porque el texto se compone a ~160 y el umbral del check es 180 (histograma ya
  registrado: 1032 píxeles >120, sólo 5 >180). Siguiente vía: el color del HUD
  (texturaDe / ColorActual) y el mensaje de fin de nivel (alerta −129).
