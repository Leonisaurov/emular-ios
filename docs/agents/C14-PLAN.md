# C14-PLAN — Plan para cerrar blend/cull, z-buffer real y readback en producto

Documento de **diseño**, no de implementación. No se ha tocado código, ejecutado
builds/tests, arrancado servidores ni lanzado el CDP. Estado verificado por
lectura de `maquina/`, `web/` y `docs/agents/C.md`; los números de C12 se citan
de `C.md:1001-1043` y **no** han sido re-medidos aquí.

Supuestos declarados (no inventados): (a) el mandato integral sigue vigente y
el orquestador prioriza fidelidad sobre rendimiento; (b) `cmd/c2escena` sigue
siendo el único vehículo de medición hasta que se decida lo contrario; (c) no
existe GPU real en esta VM (SwiftShader, `C.md:466`), así que toda afirmación
de ventaja queda prohibida; (d) el campo de selección por sesión ya existe
(`maquina/gl_backend.go:204-218`, C9), la promoción solo exige política.

## 0. Objetivo y criterio de «hecho»

Objetivo: convertir los cinco bloqueos declarados en `C.md:482-505` en pasos
implementables y verificables, sin cambiar el backend software por defecto ni
introducir WebGL en la vista principal sin decisión explícita.

«Hecho» = este documento escrito + tres decisiones del orquestador (§7) +
cada fase posterior con comando literal y salida literal, con la base C12
re-medida tras cada cambio que afecte a píxeles (`C.md:866-892`).

## 1. Estado real leído

### 1.1 Qué hace hoy `BackendWebGL2` con blend, cull y profundidad

**Verificado por lectura:**

- Blend: `disable(BLEND)` al construir (`maquina/gl_backend_webgl.go:134`). En
  todo el fichero no hay otro `enable/disable` de blending ni `blendFunc`.
- Cull: no hay ninguna llamada `enable(CULL_FACE)`, `frontFace` ni `cullFace`
  (`maquina/gl_backend_webgl.go:112-136`). Las caras traseras se rasterizan.
- Profundidad: `enable(DEPTH_TEST)` + `depthFunc(LESS)` (`:132-133`), clear de
  color+profundidad (`:393`). Pero el z que se envía **no es el z real**: cada
  primitiva recibe `z := zDeOrdenC2(b.orden)` (`:254`, `:262`, `:278`), escrito
  en el atributo `aPos.z` por `agregarVertice` (`:229-231`), y el vertex shader
  lo copia a `gl_Position` con w=1 (`:97`). `zDeOrdenC2` es
  `1-(o+1)·1e-6`, saturado a 0 en `o>=999999`
  (`maquina/gl_backend_webgl_comun.go:211-231`). Es un **orden de pintor**
  («el último enviado gana»), no un z-buffer geométrico. `VerticeGL.Z` y `.W`
  (`maquina/gl_backend.go:55-59`) se descartan en esta ruta.
- La instantánea trae `BlendActivo/BlendSrc/BlendDst`, `DepthTest`, `ConZ`,
  `ConProfundidad`, `CullActivo`, `CaraFrontal`, `CullModo` y `Proyeccion00`
  (`maquina/gl_backend.go:86-109`, captura `:114-136`), pero el backend WebGL
  solo consume `Ancho/Alto`, `ColorActual` y textura: no lee esos campos.
- `LeerPixeles` = `Sincronizar` (flush/`finish`) + `readPixels` + copia en bloque
  (`maquina/gl_backend_webgl.go:409-435`); `renderer` se expone en `:140-143`.

**Referencia software (verificada):** `mezclarPixel` aplica
`dst = clamp(src·fs + dst·fd, 0,255)` con redondeo `uint8(v+0.5)` y rutas
rápidas para `(SRC_ALPHA, ONE)` y `(SRC_ALPHA, ONE_MINUS_SRC_ALPHA)`
(`maquina/gl_mezcla.go:47-93`, enums `:13-43`). Cull: `esCaraTrasera` usa el
producto cruzado en NDC, con guarda `Proyeccion[0] > 0.05`, `CaraFrontal 0x900`
invierte el sentido, `CullModo 0x404=FRONT`, `0x408=FRONT_AND_BACK`
(`maquina/gl.go:1058-1076`). Z real: interpolación perspectiva-correcta y test
`if z >= Profundidad[di] { continue }` antes de escribir (`:357-370` y
`:1178-1189`), con `Profundidad` inicializado a 1 (`:163`). `ConZ` lo decide el
frontend: Arrays consulta `DepthTest` (`:646,652`), Elements no (`:876,886`).

### 1.2 Tipos de dibujo y orden de pintado

**Verificado:** el contrato `BackendGL` solo tiene tres métodos —`Punto`,
`TrianguloPlano`, `TrianguloTexturizado` (`maquina/gl_backend.go:147-155`)—.
Se acumulan en tres segmentos y `PresentarLote` descarga **una** `bufferData` y
como máximo tres `drawArrays` en orden **plano → textura → puntos**
(`maquina/gl_backend_webgl.go:291-338`, combinación en `:301-304`). El orden de
pintor se preserva con z decreciente, resuelto por el depth test y no por la
secuencia de draw (`:36-44`). Hay flush anticipado al cambiar de identidad de
textura (`:274-276`) y al superar 65536 vértices (`:76`, `:238-242`).

**Inferencia marcada:** no existe un tipo «glifo» en el contrato; los glifos, si
llegan, viajan como `TrianguloTexturizado` del atlas de fuente y caen en
`texLote`. Las vistas 2D hoy **no llegan al backend WebGL**: componen sobre el
framebuffer software en `presentarDatos` (`maquina/gl_presentar_vistas.go:8`,
`C.md:500-501`) y en C13 solo sobre una copia post-readback del arnés
(`C.md:900-924`). Escena propia: triángulo plano grande + cuad texturizado +
relleno con 1/3 texturizado (`maquina/gl_backend_webgl_comun.go:39-89`).

## 2. Qué cambia el z-buffer por segmento

- **Orden actual vs real:** hoy gana el último enviado por `zDeOrdenC2`; con z
  real debe ganar el de menor z, con la misma convención `LESS` y clear=1 que el
  software (`maquina/gl.go:366,163`; `gl_backend_webgl.go:133,393`). La
  alimentación correcta es `VerticeGL.Z/.W` (`:55-59`), hoy descartados.
- **Casos que cambia:** solapes de segmentos opacos (inversión de oclusión),
  glifos/textura cuando el orden de envío no coincide con la profundidad, y
  cualquier primitiva 3D del IPA con envío fuera de orden. El propio C.md ya lo
  declara: «con envío fuera de orden, la oclusión diferirá (en esta ventana
  quedó dentro del 0,90 % discrepante)» (`C.md:491-495`). Las vistas 2D no
  cambian hasta que se dibujen dentro del canvas GL.
- **Qué NO debe cambiar:** el lado software (hash de chunk 17
  `AAC203B22ECEFCC1`, chunk 2 `3FE01B4ACFE22325`, 16.000.416 pasos) y la ruta
  por defecto. Los 774706 exactos y el histograma
  `[774706,3193,1493,1089,1706,4245,0]` son la **base de comparación**, no un
  objetivo de igualdad: el hash WebGL `A8866AC70B02DEBD` puede cambiar
  legítimamente al usar z real. Mejora = exactos ↑ y cubos 4-6 ↓ con hash
  software intacto; regresión = lo contrario o hash software alterado; neutral
  = dentro del ruido, tras 3 pasadas limpias.
- **Cómo se demuestra:** misma secuencia de C12 (`C.md:1001-1015`) con sus
  cuatro criterios de invalidez (`:875-892`) y tres pasadas; publicar por
  captura hash, exactos, histograma de 7 cubos, P50/P90/P99, renderer
  (`maquina/gl_backend_webgl.go:140-143`) y load. Sin GPU real solo se puede
  decir «más cercano a la referencia software en SwiftShader», nunca «más
  rápido» ni «mejor en GPU». Si un cambio altera la base legítimamente, se
  añade una entrada nueva («base C14») con comando y salida, sin reescribir
  C12 (regla de registros históricos).

## 3. Blend y cull: estados, fórmula y atribución

- **Blend:** por lote (o por flush si el estado cambia a mitad), `enable(BLEND)`
  cuando `inst.BlendActivo`, y `blendFunc(factor(inst.BlendSrc),
  factor(inst.BlendDst))` mapeando los enums de `maquina/gl_mezcla.go:13-43`
  (`0x0` ZERO, `0x1` ONE, `0x302` SRC_ALPHA, `0x303` ONE_MINUS_SRC_ALPHA,
  `0x308` SRC_ALPHA_SATURATE, …). La ecuación es la misma que la del software
  (`gl_mezcla.go:79-92`); la diferencia esperada es de 1 LSB por redondeo
  UNORM8/GPU, que entra en el cubo 1–4. Los glifos con alfa son el caso que
  hoy sale sin componer (`C.md:496-499`).
- **Cull:** `enable(CULL_FACE)` solo si `CullActivo && Proyeccion00 > 0.05`
  (guarda del software, `gl.go:1061`); **mapeo medido en la fase 2**:
  `frontFace(0x900→CW, 0x901→CCW)` —invertido respecto a la etiqueta del motor,
  porque `cross<0` es frontal en `gl.go:1066-1068` una vez que `pixNDC`
  (`gl.go:186-189`) es afín con factor positivo— y
  `cullFace(0x404→FRONT, 0x405→BACK, 0x408→FRONT_AND_BACK)`, con BACK para
  modos no declarados.
  **Riesgo descartado por medición:** la sospecha de inversión por filas no se
  sostiene: `pixNDC` y `readPixels` comparten convención (fila 0 en NDC −1), el
  backend usa `filasInvertidas=false` (`gl_backend_webgl.go:228`) y el test
  nativo cubre además el caso hipotético de inversión para documentar el ajuste.
  que coincide. Es **inferencia** no resuelta.
- **Atribución de los discrepantes del chunk 17:** cubos 1–4: 3193, 5–16:
  1493, 17–32: 1089, 33–64: 1706, 65–128: 4245, 129–255: 0; p99=9, media
  0,48, máxima 127 (`C.md:462,478,1027-1028`). p99=9 indica que la mayoría es
  diferencia pequeña, compatible con rasterizado entero vs SwiftShader
  (ya documentado en `C.md:220-227,303-307`). Los 4245 del cubo 5–128 (≈0,54 %
  del frame) son el hueco donde pueden vivir blend/cull/orden. **No se puede
  atribuir sin ablación**: medir cuatro configuraciones en la misma ventana
  limpia (base; +blend; +cull; +z real; acumulativas), con hash software
  inmutable, mismos pasos y mismo renderer. Solo un delta reproducible en 3
  pasadas limpias, ausente en el control WebGL↔WebGL repetido, se declara
 	atribuible; si el control muestra dispersión parecida, es ruido de
  SwiftShader. Además el frame es mayormente fondo (píxeles de juego
  57.941/786.432 = 7,4 %, `C.md:463-464,477`): hace falta una escena densa con
  solapes y alfa para ejercitar realmente estos estados.

## 4. Readback en producto

- **Opciones:** (A) framebuffer propio: `readPixels` por cuadro presentado y
  alimentar la misma ruta `presentarDatos`/`UltimoFramebuffer`
  (`maquina/gl.go:916-932`); (B) canvas en UI: que el canvas GL sea la
  superficie visible, sin readback por cuadro. Hoy la UI pinta con `putImageData`
  sobre canvases 2D (`web/arranque.js:495-496,551`): `#phone-frame` 320×568 es
  el frame IPA y `#gl-frame` 32×48 la miniatura del debugger
  (`web/index.html:90,337`); `#malla-frame` también es 2D (`:357`) y las vistas
  2D componen sobre el framebuffer. La opción B exige rediseñar cómo conviven
  HUD, debugger y vistas 2D con la superficie GL.
- **Coste medido (C12 válida):** readback 38,9 ms/captura, 4,57 ms por chunk
  nominal, `presentarLoteMsTotal 589,1`, `msTotalPresentacionMasReadback
  2987,99`; medianas por chunk de 1M pasos: software 107,6 ms, WebGL 118,3 ms
  (medias 129,77 / 136,12) (`C.md:1023,1031-1037`).
- **Condición para que WebGL aporte algo:** (1) renderer con GPU real, no
  SwiftShader (`C.md:466`; `gl_backend_webgl.go:140-143`); (2) eliminar o
  reducir el readback por cuadro —si no, se paga 38,9 ms/captura encima de un
  render que ya no gana—; (3) suficiente carga de rasterizado: aquí solo 4
  cuadros en 16M pasos y 7,4 % de píxeles de juego (`C.md:477`), así que domina
  el tiempo de pasos, no el raster; (4) paridad de blend/cull/z verificada.
- **Conclusión con números:** **no hay ventaja demostrable**. En la corrida
  limpia WebGL es más lento en mediana (118,3 > 107,6 ms) y en media
  (136,12 > 129,77), y añade 38,9 ms por captura de readback. La aparente
  ventaja de C7/C8 venía de medir sin `finish` y ya fue declarada no-evidencia
  (`C.md:520-530,588-594`). El software sigue siendo el defecto.

## 5. Plan por pasos verificables

Gate común para todo cambio en `maquina`: `tcr -c 3 -m 2G -H 1536M -s 1G -r
512M go test -count=1 -p 1 ./maquina`. Medición de píxeles: secuencia exacta de
`C.md:1006-1010` con `build/c2/` actualizado mediante `tcr -c 2 -H 512M -m 1G
-s 1G -r 256M env GOOS=js GOARCH=wasm go build -o build/c2/c2escena.wasm
./cmd/c2escena`, servidor 8769 propio, CDP 9222 serializado y parado al acabar.
Ningún paso usa `background: true`.

| Fase | Cambio acotado | Prueba / medición | Aceptación medible | Riesgo C12 / actualización de base |
|---|---|---|---|---|
| 0. Base y arnés | Solo `cmd/c2escena/main.go` (banderas de ablación) y `docs/agents/C.md`. Sin tocar `maquina/`. | Secuencia C12; gate Go. | Reproducir 16.000.416 pasos, chunk 2 `3FE01B4ACFE22325`, chunk 17 hashes/histograma C12, `errores:[]`, load<2,0. | Ninguno: solo arnés. Si no reproduce, no medir costes; no reescribir base. |
| 1. Blend por segmento | `maquina/gl_backend_webgl.go` (leer `BlendActivo/Src/Dst`, fijar estado en cada draw; flush al cambiar de estado como en `:274-276`); helper de enums en `gl_backend_webgl_comun.go`; test nativo de mapeo. | Gate Go + ablación `?blend=1` en C12. | Hash software intacto; chunk 2 100 %; delta de exactos/histograma explicado en 3 pasadas; enums mapeados a `gl_mezcla.go:13-43`. | Puede subir `subidasLote` (métrica, no fidelidad): documentar. Solo se declara regresión si bajan exactos o cambia hash software. |
| 2. Cull por segmento | Mismo fichero: `CULL_FACE`/`frontFace`/`cullFace` con guarda `Proyeccion00`; prueba determinista de orientación frente a `gl.go:1060-1076`. | Gate Go (+test de triángulo) + ablación `?cull=1`. | Orientación verificada por test; exactos ≥ fase 1 en 3 pasadas limpias o causa documentada; hash software intacto. | Inversión frontFace por orientación de filas: si bajan exactos, revertir el mapeo, no relanzar «a ver si ahora». |
| 3. Z real por segmento | `maquina/gl_backend_webgl.go`: alimentar `VerticeGL.Z/.W` con `LESS` y clear=1; conservar `zDeOrdenC2` como fallback cuando `!ConZ || !ConProfundidad` (software ignora z, `gl_backend.go:84-85`); helper/test en común. | Gate Go + ablación `?z=1` + C12 completo. | Chunk 2 100 % ambos lados; hash software `AAC203B22ECEFCC1`; exactos ↑ o =; precisión del shader (`mediump`, `:102,107`) documentada. | Hash WebGL puede cambiar legítimamente: añadir «base C14» con comando/salida, sin borrar C12. Nunca tocar software para forzar igualdad. |
| 4. Decisión de readback | Solo después de la decisión del orquestador: `web/arranque.js`, `web/index.html`, y si hace falta `maquina/gl.go` (presentarDatos). | `node scripts/cdp-check.mjs` (`solape:false`, `medidasValidas:true`, `errores:[]`, `ok:true`, exit 0) + hash de trama. | Trama canónica software `567405AB997D13CF` intacta cuando el defecto esté seleccionado; si se elige GL, base nueva declarada. | Alto: toca ruta de presentación. Prohibido sin decisión explícita; si el hash canónico cambia, revertir. |
| 5. Promoción (opt-in) | Política de sesión ya implementada (`gl_backend.go:204-218`): parámetro opt-in, sin cambiar el defecto. | Gate Go + test de aislamiento `TestSeleccionSesionAislaEntreEstados`. | Sin selección, `backendGL()` sigue devolviendo software. | Cero si no se toca `nuevoBackendGL` (`:195-197`). |
| 6. Registro | `docs/REGISTRO.md` (entrada añadida por paso, §12), `docs/agents/C.md`, `docs/DECISIONES.md` si cambia la política. | Lectura de las entradas. | Cada entrada con comando y salida literales. | Histórico no se reescribe; solo se añade. |

## 6. Lo que NO se hará

- No tocar `BackendSoftware`, `nuevoBackendGL` ni la fábrica por defecto
  (`maquina/gl_backend.go:157-188,195-197`).
- No meter WebGL en la vista principal ni cambiar `web/index.html` /
  `web/arranque.js` sin decisión explícita del orquestador.
- No afirmar ventaja de rendimiento sin GPU real: en esta VM el renderer es
  SwiftShader (`C.md:466`) y la corrida limpia no favorece a WebGL
  (`C.md:1035-1037`).
- No comparar ni citar como evidencia los tiempos interferidos de C10/C11/C13
  (`C.md:699-706,756-774,926-942`).
- No exigir igualdad binaria ciega: manda histograma y percentiles
  (`maquina/gl_backend_webgl_comun.go:109-128`).
- No reintroducir hilos/`SharedArrayBuffer` (D6) ni recompilación (D5) sin
  benchmark que lo justifique; no tocar `dyld.go`/`frameworks.go` salvo
  coordinación explícita (el campo `backendSesion` ya está, `C.md:625-630`).

## 7. Decisiones que el orquestador debe tomar antes de implementar

1. **Política de selección:** ¿la promoción a WebGL sigue siendo opt-in por
   parámetro de sesión (recomendado, `C.md:996-998`) o se habilita por defecto?
   (Por defecto está prohibido sin decisión.)
2. **Superficie de readback:** ¿opción A (readback → `UltimoFramebuffer` y
   `putImageData`, conservando HUD/vistas 2D) u opción B (canvas GL visible,
   rediseñando debugger/vistas)? La A es incremental; la B es la única que
   elimina los 38,9 ms/captura, pero toca `web/*`.
3. **Criterio de cambio de base:** al usar z/blend/cull, ¿se adopta el nuevo
   hash WebGL como «base C14» (con la C12 intacta como histórico) o se exige
   conservar `A8866AC70B02DEBD` pese a la corrección? Recomendado: adoptar base
   nueva solo si exactos no bajan en 3 pasadas limpias.

## 8. Decisiones del orquestador (2026-12-14)

1. **Selección: opt-in por sesión, nunca por defecto.** Se mantiene la política ya
   implementada (`gl_backend.go:204-218`). El backend software sigue siendo el defecto de la
   vista principal y de `ejecutarIPA`; WebGL2 solo se elige con el parámetro de sesión en el
   arnés. Cualquier promoción futura exige evidencia de ventaja con GPU real, que hoy no
   existe (SwiftShader: 118,3 ms frente a 107,6 ms de mediana).
2. **Readback: opción A** (readback a `UltimoFramebuffer` + `putImageData`, conservando HUD y
   vistas 2D). Es incremental y no toca `web/*`. La opción B (canvas GL visible) queda
   explícitamente **no autorizada** hasta que exista GPU real o una medición que demuestre que
   sus 38,9 ms por captura son el cuello de botella de un caso de uso concreto.
3. **Base tras z/blend/cull: adoptar «base C14» solo con evidencia.** Si los cambios de
   profundidad/mezcla alteran legítimamente el hash WebGL, se adopta el nuevo hash como base
   C14 **únicamente** si el número de píxeles exactos no baja en tres pasadas limpias
   consecutivas (criterios de C12: load < 2,0, medianas bajo umbral, `errores: []`), dejando
   C12 (`A8866AC70B02DEBD`, 774706 exactos, 98,51 %) como histórico intacto. El hash software
   `AAC203B22ECEFCC1` no se toca nunca para forzar igualdad.

Orden de ejecución aprobado: fase 0 (banderas de ablación en el arnés) → fase 1 (blend) →
fase 2 (cull) → fase 3 (z real), cada una con su gate y su ablación medida; las fases 4 y 5
solo después de las tres primeras y con estas decisiones ya fijadas.
