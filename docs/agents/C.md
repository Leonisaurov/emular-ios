# Handoff C — Gráficos, GPU y multimedia

- Objetivo inicial (C1): separar en `maquina/gl.go` estado, validación,
  recursos, transformaciones, geometría, texturas, framebuffers, presentación
  y backend, con el rasterizador software como primer backend y referencia.
  Después C2: prototipo WebGL 2 con fallback y comparativa/mediación.
- Reserva: `maquina/gl.go` y módulos gráficos nuevos; puente web mínimo sin
  tocar los IDs estables `window.NucleoUI`. Worktree `IOS-wt/graphics`,
  puerto 8769.
- Ya leído: `docs/ESTADO.md` §5/§8, perfil heredado (rasterizador 57,8 % de la
  ventana tardía; texturas/heap crecientes sin fuga demostrada).
- Restricciones: salida software exacta se conserva (hash canónico
  `567405AB997D13CF` en la línea base); GPU↔software con tolerancias
  justificadas, no igualdad binaria ciega; WebGPU solo si demuestra ventaja.
- Done esperado: separación entregada con `cdp-web-check` en verde y trama
  idéntica, más `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`.
  CDP 9222 compartido: serializar checks de navegador.

## Entrega C1 — Interfaz de backend (agent/graphics)

Estado inicial verificado en el worktree: `pwd` =
`/data/home/Develop/Emular/IOS-wt/graphics`, rama `agent/graphics`, HEAD
`b98eb64` («H0: mandato integral 2026-12-10…»).

Qué se ha hecho (sin tocar `dyld.go`, `frameworks.go`, `BACKLOG.json`,
`REGISTRO.md` ni `RENDIMIENTO.md`; no `push`):

- Contrato de backend en `maquina/gl_backend.go`: `VerticeGL` (vértice NDC
  ya transformado, con Z/W/UV con la semántica exacta que consumía el
  software, `gl_backend.go:49`), `InstantaneaGL` (escalares por valor;
  `DatosTextura` comparte el array con `EstadoHLE` —contrato síncrono,
  ver correcciones abajo—, `gl_backend.go:68`, captura en
  `gl_backend.go:96`), interfaz `BackendGL` (`gl_backend.go:129`:
  `Punto`, `TrianguloPlano`, `TrianguloTexturizado`) y adaptador
  `BackendSoftware` (`gl_backend.go:147`) que delega en
  `punto`/`trianguloZ`/`trianguloTexturizadoZ` sin cambiar ni una
  operación; es la referencia y el fallback. Costura temporal:
  `nuevoBackendGL` (`gl_backend.go:173`), porque añadir un campo a
  `EstadoHLE` exige tocar `frameworks.go:11` (coordinación con D al
  integrar).
- El frontend usa el contrato en las dos rutas de dibujo:
  `glDrawArrays` obtiene el backend una vez (`gl.go:459`), emite
  `POINTS` vía `backend.Punto` (`gl.go:597`) y los triángulos vía
  `backend.Triangulo{Plano,Texturizado}` (`gl.go:652`, `gl.go:656`);
  `glDrawElements` igual (`gl.go:834`, `gl.go:857`, `gl.go:885`,
  `gl.go:888`). El frontend sigue haciendo despacho, validación,
  lectura de vértices/UV, transformaciones, decisión texturizado/plano y
  la decisión de profundidad por llamada —incluida la diferencia
  histórica (glDrawArrays consulta DepthTest, glDrawElements no), que
  viaja en `InstantaneaGL.ConZ` y se conserva tal cual—.
- Separación mecánica a ficheros propios (mismo paquete, sin cambio
  semántico): transformaciones a `maquina/gl_transformaciones.go`,
  lectura de índices/vértices/UV a `maquina/gl_geometria.go`, subida y
  muestreo diagnóstico de texturas a `maquina/gl_texturas.go`, mezcla
  por píxel a `maquina/gl_mezcla.go`. `maquina/gl.go` queda con estado/
  validación frontend, framebuffer/métricas perezosas y presentación.
- Tests nuevos en `maquina/gl_backend_test.go`: equivalencia byte a byte
  (framebuffer + profundidad) entre llamada directa histórica y ruta por
  el adaptador, en plano y texturizado; captura por valor de los escalares
  de la instantánea; y un backend registrador que recibe `POINTS` y
  `TRIANGLES` reales de `glDrawArrays` vía `m.Llamar` (prueba que el
  frontend entrega primitivas NDC sin pasar por el software).

Verificación literal (workdir `/data/home/Develop/Emular/IOS-wt/graphics`):

- Línea base sin cambios, antes de tocar código:
  `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
  → `ok  nucleo/maquina 0.053s`
- Tests del contrato:
  `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run 'Backend|InstantaneaGL|GlDrawArraysEntrega' -v ./maquina`
  → `--- PASS: TestBackendSoftwareEquivaleAlDirecto`,
  `--- PASS: TestBackendSoftwareTexturizadoEquivaleAlDirecto`,
  `--- PASS: TestInstantaneaGLCapturaYCopia`,
  `--- PASS: TestGlDrawArraysEntregaPrimitivasAlBackend`, `PASS`
- Suite completa tras el contrato y tras la separación a ficheros (mismo
  comando de línea base) → `ok  nucleo/maquina 0.046s` y
  `ok  nucleo/maquina 0.042s` respectivamente.
- Compilación al target del producto:
  `tcr -c 2 -H 512M -m 1G -s 1G -r 256M env GOOS=js GOARCH=wasm go build -o /data/home/Develop/.tmp/graphics-c1/maquina.wasm ./maquina`
  → sin salida (exit 0).
- **`node scripts/cdp-web-check.mjs http://127.0.0.1:8766/` NO ejecutado por C**:
  el CDP 9222 es compartido y lo ejecuta el orquestador al integrar, así
  que no se da por verde y la trama `567405AB997D13CF` queda sin verificar
  por navegador en esta entrega. La equivalencia exacta está probada en
  Go (bytes idénticos directo/adaptador), pero eso no sustituye al check CDP.

### Correcciones de la crítica modo B (sobre 6a6a84c/805ef9d/9f1dafd)

1. **Aliasing documentado, sin copia (vía elegida).** Los comentarios de
   `maquina/gl_backend.go` decían «copia por valor» y «backend desacoplado
   no necesita leer EstadoHLE», falso en dos puntos: `DatosTextura`
   comparte el array subyacente con `EstadoHLE.Texturas[id]`, y
   `BackendSoftware` ignora casi toda la instantánea salvo `ConZ` leyendo
   `EstadoHLE` vivo. Corregido en el código y aquí: el contrato es
   **síncrono** en esta etapa (captura y dibujo en el mismo stack, sin
   mutación intermedia en el frontend actual); la instantánea **no** es
   independiente en texturas. No se copian los bytes al capturar porque
   sería O(tamaño de textura) por primitiva en la ruta caliente (el
   rasterizador es el 57,8 % del coste tardío); un backend diferido de C2
   deberá copiar/subir en su punto de envío explícito. Lo documenta
   `TestInstantaneaGLDatosTexturaCompartidos`
   (`maquina/gl_backend_test.go:126`): mutar la textura tras capturar
   cambia `inst.DatosTextura` (comportamiento conocido; si se copia al
   capturar, ese test debe invertirse deliberadamente). Sin cambio de
   píxeles del software: la corrección es de comentarios/docs + tests.
2. **Cobertura añadida** (todo alcanzable sin tocar `dyld.go`, usando el
   despacho existente `_glDrawElements` y fijando estado como los tests
   ya existentes): equivalencia byte a byte de la ruta Elements en plano
   (`TestGlDrawElementsEquivaleAlDirecto`, `gl_backend_test.go:275`) y en
   `GL_POINTS` (`TestGlDrawElementsPuntoEquivaleAlDirecto`, `:289`);
   `Punto` del software vía contrato (`TestBackendSoftwarePuntoEquivaleAlDirecto`,
   `:142`, con conteo de 2 píxeles); y `ConZ=false` (directo vs adaptador,
   profundidad intacta y triángulo pintado,
   `TestBackendSoftwareConZFalseEquivaleAlDirecto`, `:166`).
   Gate tras la corrección:
   `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
   → `ok  nucleo/maquina 0.048s`. El check CDP (trama `567405AB997D13CF`)
   **no lo ejecuta C**: lo ejecuta el orquestador al integrar (9222
   compartido).

Commits en `agent/graphics` (sin push): contrato backend + tests, y
separación a ficheros propios (ver `git log --oneline agent/graphics`).

### Qué queda acoplado a `maquina/dyld.go` (para coordinar con D)

`dyld.go` despacha los símbolos GL escribiendo campos de `EstadoHLE`
(`maquina/frameworks.go:11`) directamente; nada de eso pasa por
`BackendGL` todavía:

- Registro de punteros/tamaños de todo `_gl*`/`_al*` y caso especial
  `*Pointer` (`dyld.go:1209`); pilas y mutación de matrices
  (`dyld.go:1221`-`dyld.go:1357`, LoadIdentity/Push/Pop/Translate/Rotate/
  Scale/MultMatrixf con validación y saneos propios); `glOrthof` con
  reescritura espejo del HUD y env `IOS_ORTHO*` (`dyld.go:1357`).
- Estado directo: ClearColor/Color4f/BlendFunc/Clear/Viewport/GetIntegerv/
  GetFloatv (`dyld.go:1441`); `glVertexPointer` + buffer al declarar
  (`dyld.go:1486`); GenBuffers/GenTextures (`dyld.go:1493`); BindBuffer
  (`dyld.go:1514`, con la lectura del id real desde `0x8FE8C` en iPad);
  BufferData copiando byte a byte y marcando `FuenteVBO` por tamaño
  (`dyld.go:1542`).
- Dibujo: `glDrawArrays`/`glDrawElements` llaman al frontend de `gl.go`
  (`dyld.go:1564`; Elements lleva antes `repararIndicesIPad`).
- Texturas y estado: BindTexture (`dyld.go:1584`);
  CheckFramebufferStatusOES con retorno fijo `0x8CD5` (`dyld.go:1591`);
  CullFace/FrontFace (`dyld.go:1599`); Enable/Disable de
  CULL/BLEND/DEPTH/TEXTURE_2D (`dyld.go:1603`); TexCoordPointer
  (`dyld.go:1623`); TexParameteri/f (`dyld.go:1629`); TexImage2D
  (`dyld.go:1648`, con relleno del atlas TGA desde el bundle si el buffer
  llega vacío y fijado de `FuenteTextura`); TexSubImage2D
  (`dyld.go:1734`).

Además, el backend software aún vive dentro de `EstadoHLE`: framebuffer,
profundidad, mapas de texturas/VBOs, cachés de spans/dedup y métricas
perezosas de presentación (en `gl.go`: `glClear`, `glViewport` con perfil
de dispositivo, `SincronizarTrama`, HUDTextos y el forzado de
`FuenteTextura` en `glDrawArrays`). Mover esa propiedad al backend exige
un campo en `EstadoHLE` y tocar el despacho de `dyld.go`: es el paso de
coordinación con D/integración, y el punto de partida natural de C2.

## Entrega C2 — Prototipo WebGL 2 tras `BackendGL` (agent/graphics)

Nota de integración: esta rama (`c8ebf50` + commits C2) no contiene los
commits posteriores de `main` (C1 integrada hasta `8484c7d`, con CDP
verificado por el orquestador: trama `567405AB997D13CF`). No se ha
reescrito historia: el orquestador integra los commits C2 sobre `main`
(cherry-pick; el contenido C1 de partida es el mismo que ya está en
`main`). Sin push; no se ha tocado `web/*` (ni sus IDs `NucleoUI`),
`dyld.go`, `BACKLOG.json`, `REGISTRO.md` ni `RENDIMIENTO.md`.

Qué se entrega:

- `maquina/gl_backend_webgl.go` (`js&&wasm`): `BackendWebGL2` implementa
  `BackendGL` (Punto/plano/texturizado) sobre un canvas, con dos
  programas (uniforme / sampler). **Copia en el envío**: `subirTextura`
  copia `inst.DatosTextura` (que comparte array con `EstadoHLE`, ver C1)
  a un `Uint8Array` nuevo en el momento de subirla; desde la subida,
  mutar el slice Go ya no afecta a lo dibujado. Caché por identidad
  (id/tamaño/puntero/longitud) como limitación de prototipo. Sin
  `FLIP_Y`: la fila 0 de datos va en v≈0 en ambos lados (con flip, la
  comparativa caía a 46 % discrepante; sin él, ver abajo). El readback
  no se voltea: `readPixels` (fila 0 = NDC −1) ya coincide con el
  indexado de `pixNDC` (voltear fue el primer bug de la medición:
  92,94 % discrepante).
- `maquina/gl_backend_webgl_comun.go`: escena propia determinista
  (`EscenaC2`, 1200 primitivas: triángulo plano grande + cuad
  texturizado + relleno plano/texturizado), `TexturaC2` 8×8,
  `CompararTramasC2`/`VoltearVerticalC2` y la superficie de selección
  (`NuevoBackendSoftware`, `NuevoEstadoBackend`, `LimpiarBackend`,
  `InstantaneaBackend`). Tests nativos en
  `maquina/gl_backend_webgl_test.go` (escena/textura/comparativa/volteo/
  estado). El defecto del producto no cambia: sin instanciar el WebGL
  explícitamente se sigue en el software (`nuevoBackendGL` intacto).
- Arnés reproducible sin tocar `web/`: `cmd/c2escena/main.go`
  (`js&&wasm`; crea su canvas, renderiza la escena con ambos backends,
  compara y mide, publica `window.__C2RESULTS`), `scripts/c2-webgl.html`
  (página anfitriona mínima, sin IDs NucleoUI) y `scripts/c2-medir.mjs`
  (CDP 9222: navega, espera `__C2RESULTS`, cierra el WS e imprime el
  JSON literal y los errores). Assets a `build/c2/` (gitignored) con:
  `mkdir -p build/c2`, `cp scripts/c2-webgl.html build/c2/`,
  `cp web/wasm_exec.js build/c2/` (copia de solo lectura),
  `tcr -c 2 -H 512M -m 1G -s 1G -r 256M env GOOS=js GOARCH=wasm go build -o build/c2/c2escena.wasm ./cmd/c2escena`
  (sin salida, exit 0). Servido en el puerto propio con
  `python3 -m http.server 8769 --directory build/c2` en segundo plano
  (curl: `200 1045` sobre `/c2-webgl.html`; servidor parado al acabar)
  y medición serializada con `node scripts/c2-medir.mjs http://127.0.0.1:8769/c2-webgl.html`
  sobre el CDP compartido ya vivo (Chrome/154 en 9222; no se lanzó otro).

Método de medición (equivalente en ambos lados): misma escena, lienzo
320×240 y `ConZ=false`; 3 cuadros de calentamiento no contados y 30
cuadros cronometrados por backend con la escena completa (1200
primitivas/cuadro). El software limpia y rasteriza síncrono en cada
cuadro; WebGL sube cada triángulo (`bufferData` por primitiva, diseño
del prototipo) y sincroniza con `finish()` dentro de cada cuadro
antes de cerrar el crono —no se compara enqueue contra cómputo—.

Comparativa (literal, última corrida): **no hay igualdad binaria entre
implementaciones** y no se afirma: exactos 53,34 % y, con tolerancia
justificada de ±16 por canal (filtrado bilineal/último bit y redondeo
a 8 bits), dentro de tolerancia 62,81 % y **discrepantes 37,19 %**
(media 12,37, máxima 248). Desglose que justifica la tolerancia: solo
planos exactos 78,26 % / discrepantes 21,73 % (la cobertura ya discrepa
sin textura: el software trunca los vértices a píxel entero en
`pixNDC` y GL rasteriza con precisión subpíxel; en triángulos de
10–26 px la banda de borde es gran parte del área), y solo
texturizados exactos 42,46 % / discrepantes 36,26 % (el mismo
desplazamiento de ≤1 px se amplifica por el gradiente UV). Salida
literal completa:

```
{"comparativa":{"dentroTolerancia":48241,"dentroToleranciaPct":62.81,"diferenciaMaxima":248,"diferenciaMedia":12.37,"discrepantes":28559,"discrepantesPct":37.19,"exactos":40968,"exactosPct":53.34,"pixeles":76800},"comparativaSoloPlanos":{"dentroTolerancia":60109,"dentroToleranciaPct":78.27,"diferenciaMaxima":238,"diferenciaMedia":9.42,"discrepantes":16691,"discrepantesPct":21.73,"exactos":60105,"exactosPct":78.26,"pixeles":76800},"comparativaSoloTexturizados":{"dentroTolerancia":48955,"dentroToleranciaPct":63.74,"diferenciaMaxima":223,"diferenciaMedia":10.56,"discrepantes":27845,"discrepantesPct":36.26,"exactos":32612,"exactosPct":42.46,"pixeles":76800},"escena":{"lienzo":"320x240","planos":799,"primitivasPorCuadro":1200,"texturizados":401,"tolerancia":16},"metodo":"misma escena y lienzo; 3 cuadros de calentamiento no contados; 30 cuadros medidos por backend; WebGL sincroniza (finish) dentro de cada cuadro","software":{"cuadrosMedidos":30,"fps":118.48,"hashFnv":"D9B13E1A3B345D1A","msPorCuadro":8.44},"webgl2":{"cuadrosMedidos":30,"disponible":true,"fps":33.09,"msPorCuadro":30.22,"renderer":"ANGLE (Google, Vulkan 1.3.0 (SwiftShader Device (Subzero) (0x0000C0DE)), SwiftShader driver)"}}
{"errores":[]}
```

Tiempos (misma corrida): software **8,44 ms/cuadro (118,48 FPS)**;
WebGL 2 **30,22 ms/cuadro (33,09 FPS)** sobre **SwiftShader**
(ANGLE/Vulkan, CPU: el Chrome headless de CDP no tiene GPU real).
Entre corridas el software fue estable (7,59–8,44 ms) y WebGL varió
(21,83–30,22 ms) con la carga de la VM. Conclusión honesta: el
prototipo es funcional en navegador, pero **no es más rápido** que el
software en este entorno; las causas identificadas son el renderer
SwiftShader por CPU, un `bufferData` por triángulo y el `finish()` por
cuadro. Hash FNV de la escena software (`D9B13E1A3B345D1A`) idéntico en
todas las corridas. Fallback: si `getContext("webgl2")` es nulo,
`NuevoBackendWebGL2` devuelve error y el arnés lo registra como
`webgl2.disponible=false, fallback=software (defecto)`; en el producto
el defecto no se ha tocado, así que la trama del IPA
(`567405AB997D13CF`, verificada por el orquestador al integrar C1) no
cambia por C2.

Gate Go: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  nucleo/maquina 0.041s`.

## Entrega C3 — Lote, invalidación de textura, gancho de vistas e histograma

Integración/cherry-picks (sin reescribir historia): los commits C2 de
`main` (`185223c`, `f4cc96e`, `62bfff6`) ya están en esta rama como los
originales `74edaea`, `38530cd`, `52ad1b0` —verificado:
`git diff HEAD 62bfff6 --stat -- <ficheros C2>` vacío—, así que no se
duplican. Del contrato de B (`a59c2a6`) se hizo cherry-pick **parcial**
como andamiaje local (commit `371ed01`): el cherry-pick íntegro
conflictuó (`cmd/genbin/*` y `testdata/bin/*` modify/delete en esta
base, contenido en `dyld.go`/`frameworks.go`) y se abortó; el andamiaje
trae `vistas.go`+`uiscreen.go` verbatim de `main` más los campos
mínimos en `frameworks.go` para compilar, y **debe descartarse al
integrar** (en `main` B1/B3 ya existen completos). Los commits nuevos
C3 son `c176521`, `7f06b4b`, `037b4a6` y este handoff. Sin push; sin
tocar `dyld.go` (el andamiaje tampoco lo toca), BACKLOG/REGISTRO/
RENDIMIENTO ni `web/*`.

1. **Lote por cuadro (1 subida).** `BackendWebGL2` acumula planos,
   texturizados y puntos en segmentos entrelazados `[x,y,z,u,v,r,g,b,a]`
   y `PresentarLote()` los descarga con **una sola `bufferData`** y
   como máximo tres `drawArrays`. El orden de pintor entre segmentos
   se preserva por profundidad (z decreciente por orden de envío,
   `DEPTH_TEST LESS`; límite documentado ~10⁶ primitivas/cuadro y una
   textura por flush: cambiar de identidad fuerza flush previo).
   Verificado por contador en la medición: `subidas=30,
   subidasPorCuadro=1, dibujos=60, dibujosPorCuadro=2` en 30 cuadros.
2. **Invalidación de caché de textura.** `CacheTexturaC2` (clave =
   id/tamaño/puntero/longitud) detecta buffer nuevo, pero **no** una
   mutación in-place; la vía elegida es `InvalidarTextura()` explícito
   (la resubida se copia en el envío, como en C2). Hash de contenido
   por primitiva descartado: releería la textura en cada envío (en el
   producto, texturas de MB × miles de triángulos); el emisor ya sabe
   cuándo muta, igual que un TexSubImage real. Test js en el arnés
   (literal): centro del cuad `[169,112,171,255]` → mutado in-place a
   rojo sólido sin invalidar `[169,112,171,255]` (patrón cacheado) →
   tras `InvalidarTextura()` `[255,0,0,255]`
   (`invalidacionTextura` en el JSON: `sinInvalidarConservaPatron:true,
   trasInvalidarEsRojo:true`).
3. **Gancho del presentador.** `presentarDatos` (gl.go) consume
   `InstantaneaVistas()` vía `consumirInstantaneaVistas()`
   (`maquina/gl_presentar_vistas.go`) y lo entrega a `pintarVistas2D`
   si B4 la asigna; en C3 es nil y no se pinta nada. Tests
   `TestPresentadorConsumeVistasSinPintar` (recibe jerarquía ordenada
   y el framebuffer queda byte a byte intacto) y
   `TestPresentadorSinVistasNoConsume`.
4. **Histograma y tiempos con dispersión.** La tolerancia ±16 se
   retira como umbral de paso: manda el histograma de la diferencia
   máxima por píxel (cubos 0, 1–4, 5–16, 17–32, 33–64, 65–128,
   129–255) y P50/P90/P99. Literal (escena completa):
   `histograma=[40968,1467,5806,7479,9172,8438,3470], p50=0, p90=89,
   p99=184` (exactos 53,34 %; el cubo 5–16 es solo descriptivo).
   Solo-planos: `[60105,0,4,1546,5460,6139,3546]` —sin diferencias
   pequeñas: o exacto o borde de otro triángulo, lo que confirma la
   lectura de cobertura de C2—; solo-texturizados:
   `[32612,6473,9870,10018,8887,6618,2322], p50=3, p90=72, p99=169`.
   Tiempos por cuadro (30 corridas, mediana y rango; `finish()` por
   cuadro en WebGL): software **mediana 4,0 ms (min 3,8, max 8,9,
   media 4,38; 250 FPS por mediana)**; WebGL **mediana 3,15 ms
   (min 2,9, max 33, media 5,39; 317,51 FPS por mediana)**. Sin
   afirmar ventaja: la mediana de esta corrida favorece a WebGL y la
   media al software (un pico de 33 ms en SwiftShader), el renderer
   sigue siendo SwiftShader por CPU, y el crítico midió antes del
   lote SW 7,01 vs WebGL 19,6 ms —hay variabilidad entre corridas y
   no hay GPU real en este entorno—.

Salida literal de la corrida (CDP serializado sobre 9222 ya vivo,
server 8769 parado al acabar; `node scripts/c2-medir.mjs http://127.0.0.1:8769/c2-webgl.html`):

```
{"comparativa":{"dentroTolerancia":48241,"dentroToleranciaPct":62.81,"diferenciaMaxima":248,"diferenciaMedia":12.37,"discrepantes":28559,"discrepantesPct":37.19,"exactos":40968,"exactosPct":53.34,"histograma":[40968,1467,5806,7479,9172,8438,3470],"p50":0,"p90":89,"p99":184,"pixeles":76800},"comparativaSoloPlanos":{"dentroTolerancia":60109,"dentroToleranciaPct":78.27,"diferenciaMaxima":238,"diferenciaMedia":9.42,"discrepantes":16691,"discrepantesPct":21.73,"exactos":60105,"exactosPct":78.26,"histograma":[60105,0,4,1546,5460,6139,3546],"p50":0,"p90":84,"p99":204,"pixeles":76800},"comparativaSoloTexturizados":{"dentroTolerancia":48955,"dentroToleranciaPct":63.74,"diferenciaMaxima":223,"diferenciaMedia":10.56,"discrepantes":27845,"discrepantesPct":36.26,"exactos":32612,"exactosPct":42.46,"histograma":[32612,6473,9870,10018,8887,6618,2322],"p50":3,"p90":72,"p99":169,"pixeles":76800},"escena":{"lienzo":"320x240","planos":799,"primitivasPorCuadro":1200,"texturizados":401,"tolerancia":16},"invalidacionTextura":{"centroOriginal":[169,112,171,255],"centroSinInvalidar":[169,112,171,255],"centroTrasInvalidar":[255,0,0,255],"sinInvalidarConservaPatron":true,"trasInvalidarEsRojo":true},"metodo":"misma escena y lienzo; 3 cuadros de calentamiento no contados; 30 cuadros medidos por backend con tiempos por cuadro (mediana/rango); WebGL en lote (1 subida por cuadro) y sincroniza (finish) dentro de cada cuadro; la comparativa manda por histograma (la tolerancia +-16 queda como cubo descriptivo, no umbral de paso)","software":{"cuadrosMedidos":30,"fpsMediana":250,"hashFnv":"D9B13E1A3B345D1A","msMax":8.9,"msMedia":4.38,"msMediana":4,"msMin":3.8},"webgl2":{"cuadrosMedidos":30,"dibujos":60,"dibujosPorCuadro":2,"disponible":true,"fpsMediana":317.51,"msMax":33,"msMedia":5.39,"msMediana":3.15,"msMin":2.9,"renderer":"ANGLE (Google, Vulkan 1.3.0 (SwiftShader Device (Subzero) (0x0000C0DE)), SwiftShader driver)","subidas":30,"subidasPorCuadro":1}}
{"errores":[]}
```

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  nucleo/maquina 0.052s`; build js del arnés con `tcr -c 2 ... env GOOS=js GOARCH=wasm go build -o build/c2/c2escena.wasm ./cmd/c2escena`
→ sin salida (exit 0). Hash software de la escena intacto
(`D9B13E1A3B345D1A`): el lote solo afecta al backend WebGL.

### Correcciones de la crítica C3 (contador separado y guarda nil)

1. **Contador de lote separado.** El antiguo `subidas` sumaba
   `bufferData` y `texImage2D`. Ahora hay dos contadores:
   `subidasLote` (solo `bufferData` del lote, la métrica de lote por
   cuadro) y `subidasTextura` (`texImage2D`), con
   `EstadisticasLote()` devolviendo los tres valores. **Renombre
   declarado:** la clave histórica `subidas=30` pasa a llamarse
   `subidasLote=30` y sigue siendo reproducible: al re-medir
   (CDP serializado, server 8769 parado al acabar) la ventana medida
   dio `"subidasLote":30,"subidasLotePorCuadro":1,"subidasTextura":0`
   (la textura ya estaba cacheada del calentamiento). Tiempos de esa
   re-medición, con dispersión: software mediana 3,9 ms (3,8–4,4),
   WebGL mediana 3,35 ms (2,9–26,2) —misma lectura honesta que en C3:
   sin ventaja afirmada sin GPU real—.
2. **Snapshot solo con pintor (vía (a)).** `consumirInstantaneaVistas`
   comprueba `pintarVistas2D != nil` **antes** de construir
   `InstantaneaVistas()` y devuelve si consumió: sin pintor (o sin
   jerarquía) no construye nada, coste cero. No hay evidencia de que
   B4 necesite la instantánea sin pintor asignado (el pintor es el
   consumidor). Tests: `TestPresentadorSinPintorNoConsume` fija el
   retorno false sin pintor pese a haber jerarquía y true con pintor;
   la suite del presentador queda en 3 PASS. Gate tras ambas
   correcciones: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
   → `ok  nucleo/maquina 0.056s` (build js del arnés también verde).

## Entrega C4 — Gancho activo: fondos de B en el presentador

Andamiaje (commit `53e8ca4`, a descartar al integrar igual que
`371ed01`): `vistas2d.go` y el `vistas.go` actual de `main` (ref.
`96f3670`, B5) traídos verbatim para compilar en esta rama, más el
campo `Subvistas` en la `VistaUI` de andamiaje. No se ha tocado
`vistas2d.go` (reserva de B) ni `dyld.go`/`web/*`.

Cableado (commit `7e0cb14`): `init()` asigna el pintor por defecto
(`PintarJerarquiaEn(datos, e.Ancho, e.Alto, j)`, fondos sin glifos de
B) y `presentarDatos` lo invoca **antes** de copiar `datos` a
`UltimoFramebuffer`, así lo presentado ya lleva los fondos. El hash
del juego se calcula antes del gancho en la ruta pendiente
(`SincronizarTrama` mide y luego presenta): las vistas componen tras
la presentación, no son parte del hash —documentado en
`gl_presentar_vistas.go`—.

1. **No-op estricto sin jerarquía (ruta IPA).** Con pintor activo,
   `consumirInstantaneaVistas` devuelve false sin construir snapshot
   ni tocar `datos` cuando no hay vistas ni botones modelados.
   `TestPresentarSinJerarquiaNoOpEstricto`: framebuffer y
   `UltimoFramebuffer` byte a byte idénticos tras presentar. Por
   construcción la trama del juego no cambia; el orquestador la
   re-verifica con cdp-web-check al integrar (misma
   `567405AB997D13CF` exigida; no lo he ejecutado yo).
2. **Coste por cuadro.** La guarda nil ya no ahorra en producto (el
   pintor viene asignado por `init`), pero la segunda guarda
   (jerarquía vacía) sí: medido con
   `TestCosteInstantaneaVistasVaciaLog` (solo log):
   `InstantaneaVistas vacia: 58 ns/op (20000 ops)` y
   `consumirInstantaneaVistas sin jerarquia (pintor activo): 1 ns/op (20000 ops)`
   —es decir, en la ruta vacía no se construye snapshot y el coste es
   el de dos `len()`. Con jerarquía, el coste es construir+ordenar la
   instantánea una vez por cuadro presentado (declarado en el código;
   cachear por generación queda para B6 si molesta).
3. **Jerarquía propia visible a píxeles.** Nativo:
   `TestPresentarPintaFondosVistas` (padre `UIView` 5 e hijo
   `UILabel` 7 con los colores `ColorVista2D` de B, juego intacto
   fuera de los rects). En navegador (arnés `c2escena`, CDP
   serializado en 8769, server parado al acabar; errores `[]`):

```
"vistas2d":{"fueraIntacto":true,"hijo":[190,250,175,255],"hijoEsperado":[190,250,175,255],"padre":[124,138,189,255],"padreEsperado":[124,138,189,255],"pintaHijo":true,"pintaPadre":true,"sinGlifosTodavia":true}
```

   (padre `UIView` ob. 41 en (20,20) e hijo `UILabel` ob. 42 en
   (40,35) de `UltimoFramebuffer`, píxeles exactos a `ColorVista2D`;
   fuera de los rects, trama intacta). Sin glifos todavía: solo
   fondos, como anuncia B5.

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  nucleo/maquina 0.054s`; build js del arnés verde (exit 0).
Hash software de la escena C2 intacto (`D9B13E1A3B345D1A` en la misma
corrida).

### C5 — Semántica de hash en `presentarCuadro` fijada por test (vía (a))

La condición 2 del crítico C4 quedaba `incierto` para la ruta
`presentarCuadro`: no remite y guarda `e.TramaHash` vigente. Se cierra
por la **vía (a)** (test viable sin tocar `dyld.go`), commit
`1005084` (solo comentario en `gl.go` + test nuevo; **sin cambio de
comportamiento** en la ruta del presentador):

- `TestPresentarCuadroHashEsDeGLSinVistas` fija la semántica real con
  aserciones: tras medir el cuadro GL (`calcularTrama`) y añadir una
  jerarquía, `presentarCuadro()` deja
  `UltimoTramaHash == hash GL previo (sin vistas)`, mientras
  `UltimoFramebuffer` sí lleva el fondo de B compuesto y su FNV
  **difiere** del hash almacenado. Es decir: en ambas rutas (pendiente
  vía `SincronizarTrama`, que mide antes de presentar, y
  `presentarCuadro`, que no remite) el hash almacenado describe el
  cuadro GL y las vistas son composición posterior de presentación.
- Quién la usa en producto: nadie en la ruta del IPA —la instantánea
  del motor pasa por `SincronizarTrama` (`maquina.go`); `presentarCuadro`
  solo lo alcanzan el wrapper exportado `PresentarCuadro` (arnés
  `cmd/c2escena`) y los tests—. Queda además comentado en la propia
  función (`gl.go`, `presentarCuadro`).

Salida literal:
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run 'Presentar|Presentador' -v ./maquina`
→ `--- PASS: TestPresentarCuadroHashEsDeGLSinVistas` (6/6 en el grupo
del presentador). Gate completo tras el cambio:
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  nucleo/maquina 0.084s`. Al ser el cambio en `gl.go` solo un
comentario, la trama no se ve afectada (el orquestador puede
re-verificarla igualmente al integrar).

## Entrega C6 — Ventana IPA real con WebGL2 seleccionado (arnés)

Método: `cmd/c2escena` en modo `?ipa=1` descarga `mm3freeipad.ipa`
(copia local en `build/c2/`, 3,1 MB desde el `ipa-ref` del checkout
principal; no commiteada), fija las banderas de partida como
`web/arranque.js` (`prepararPartida` antes de cargar y `jugar()` tras
cargar: sin ellas la app no dibuja geometría en la ventana — primera
corrida: `dibujos=0, pixeles=0`—) y avanza con el bucle `ejecutarIPA`
del engine en chunks de 1M pasos sincronizando la trama tras cada
chunk. Captura al primer chunk con ≥13,08M pasos y ≥4 cuadros
entregados (determinista e independiente del backend): ambas corridas
capturaron en **16.000.416 pasos, 17 chunks, 4 cuadros, 768×1024**.
La corrida B selecciona `BackendWebGL2` vía
`EstablecerFabricaBackend` (singleton para el lote; restaurada a nil
al acabar); el defecto software no se ha tocado.

Comparativa literal (CDP serializado, server 8769 parado; errores
`[]`): exactos **98,51 %**, discrepantes (±16) **0,90 %**,
histograma `[774706,3193,1493,1089,1706,4245,0]`, p99=9, media 0,48.
Ojo: es un frame mayormente fondo (píxeles de juego software:
57.941/786.432 = 7,4 %), así que el 98,51 % no extrapola a escenas
densas. Renderer: `ANGLE (Google, Vulkan 1.3.0 (SwiftShader Device
(Subzero) (0x0000C0DE)), SwiftShader driver)`. Lote en la corrida B:
`subidasLote=1, dibujos=1, subidasTextura=1` (la geometría solo llega
en el último frame presentado; los flushes vacíos no cuentan).
Tiempos por chunk de 1M pasos (mediana/rango): software
**110,1 ms (98,1–326,9; total 2307 ms)**; WebGL **113,8 ms
(96,2–869,7; total 2864 ms)**. Sin afirmar ventaja: medianas parejas
en SwiftShader y totales peores en WebGL por picos de sincronización;
el «ms por cuadro entregado» no es la unidad honesta aquí (4 cuadros
en 16M pasos: dominan los pasos en idle, no el rasterizado). JSON
completo:

```
{"comparativa":{"dentroTolerancia":779392,"dentroToleranciaPct":99.1,"diferenciaMaxima":127,"diferenciaMedia":0.48,"discrepantes":7040,"discrepantesPct":0.9,"exactos":774706,"exactosPct":98.51,"histograma":[774706,3193,1493,1089,1706,4245,0],"p50":0,"p90":0,"p99":9,"pixeles":786432},"comparativaNota":"WebGL2 dibuja al canvas; la trama comparada es readback GL del último flush vs framebuffer software presentado. Las vistas 2D componen solo sobre el software (presentarDatos), no sobre el canvas GL: esa diferencia va incluida en la discrepancia.","modo":"ipa","pasosObjetivo":13080000,"pasosPorChunk":1000000,"software":{"alto":1024,"ancho":768,"chunks":17,"cuadros":4,"hashFnv":"AAC203B22ECEFCC1","msChunkMax":326.9,"msChunkMedia":135.72,"msChunkMediana":110.1,"msChunkMin":98.1,"msTotal":2307.19,"pasos":16000416,"pixeles":57941},"tolerancia":16,"webgl2":{"chunks":17,"cuadros":4,"dibujos":1,"disponible":true,"hashFnv":"A8866AC70B02DEBD","msChunkMax":869.7,"msChunkMedia":168.47,"msChunkMediana":113.8,"msChunkMin":96.2,"msTotal":2863.99,"pasos":16000416,"renderer":"ANGLE (Google, Vulkan 1.3.0 (SwiftShader Device (Subzero) (0x0000C0DE)), SwiftShader driver)","subidasLote":1,"subidasTextura":1}}
{"errores":[]}
```

Bloqueos exactos para sustituir al software en la ruta real sin
arnés (sin cambiar el defecto, como se pidió):

- **Presentación:** el engine lee la trama de `EstadoHLE.Framebuffer/
  UltimoFramebuffer` (`trama()`/`InstantaneaJSON`); el canvas WebGL
  nunca impresiona el framebuffer del juego. La comparativa exigió
  `LeerPixeles` explícito del arnés tras el último flush. Sustituir en
  producto = readback por frame o superficie canvas en la UI
  (`web/*`, no tocado aquí).
- **Profundidad:** el lote preserva el orden con z decreciente por
  orden de envío (painter), no con el z-buffer real
  (`inst.ConZ`/`Profundidad`) que el software aplica en 3D: con envío
  fuera de orden, la oclusión diferirá (en esta ventana quedó dentro
  del 0,90 % discrepante).
- **Blend/cull:** el backend WebGL ignora `BlendActivo`/factores y
  cull de la instantánea (blend deshabilitado, sin cull): el HUD
  mezclado saldría sin componer; la instantánea lleva los campos,
  falta aplicarlos por segmento en el backend.
- **Vistas 2D:** componen solo sobre el software en `presentarDatos`;
  el canvas GL no las incluye (incluido en la discrepancia).
- **Selección:** hoy es un setter global de sesión opt-in del arnés.
  La vía limpia es un flag por sesión en `EstadoHLE` decidido con el
  orquestador (no tocado: tocar la selección por defecto estaba
  prohibido en esta tarea).

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  nucleo/maquina 0.125s`; build js del arnés exit 0. Hash FNV
del frame software capturado `AAC203B22ECEFCC1` (frame de esta
ventana; la trama canónica del check la re-verifica el orquestador).

## Entrega C7 — Medición simétrica, cota de z y diseño de selección por sesión

1. **Medición simétrica (corrige las medianas C6).** El `finish()` de
   WebGL salía del chunk medido en ambos modos (IPA: tras cerrar el
   tiempo del chunk tras `SincronizarTrama`, su coste se suma aparte
   en `msFinishFuera*`; escena: un único `finish()` tras el bucle
   cronometrado). El software no tiene cola diferida: su raster
   síncrono va completo dentro del chunk —equivalente declarado—.
   Las medianas C6 (110,1 / 113,8 ms) eran **asimétricas** y quedan
   sustituidas por esta re-medición (CDP serializado, 8769 parado):
   IPA — software **118,9 ms (95,3–290,2; media 141,06; total
   2398 ms)** por chunk de 1M pasos; WebGL **101,8 ms (90,5–200,7;
   media 115,09; total 1957 ms)** más `msFinishFueraTotal=606,9`
   (35,7/chunk). Escena propia: software mediana **3,95 ms
   (3,8–4,6)**; WebGL **3,3 ms (2,8–43,6; media 6,93)**.
   Sin afirmar ventaja: en el chunk medido (sin finish) la mediana
   favorece a WebGL en ambas corridas, pero el total IPA con finish
   (2564 ms) supera al software (2398 ms), SwiftShader no es GPU
   real y la dispersión entre corridas ya movía estas cifras en C6.
   Comparativa/histograma IPA idénticos a C6 (misma captura
   determinista: exactos 98,51 %, histograma
   `[774706,3193,1493,1089,1706,4245,0]`).
2. **`zDeOrden` acotado.** Nueva `zDeOrdenC2` en el núcleo común con
   **saturación en 0**: z=0 exacto desde la primitiva 1.000.000 del
   cuadro (índice 999999) y compartido después —nunca fuera de clip
   (sin saturar, o≥2.000.000 recortaría entero)—; degeneración exacta:
   a partir de ahí las profundidades empatan y `LESS` descarta lo
   posterior en solapes. `TestZDeOrdenC2Acotado` fija rango,
   monotonía y el punto exacto de saturación.
3. **Selección por sesión: diseño (no implementado).** Decisión:
   documentar, no implementar en C7, porque el campo viviría en
   `EstadoHLE` (`frameworks.go`, fichero de B en `main` y fuera de la
   reserva `gl*.go` de C) y la promoción a producto exige además
   decisión del orquestador. Diseño propuesto: campo no exportado
   `backendSesion BackendGL` en `EstadoHLE` + método
   `UsarBackendEnSesion(b BackendGL)`/`QuitarBackendEnSesion()` en
   `gl_backend.go`; precedencia en `backendGL()`: sesión > fábrica
   global > software; ciclo de vida ligado a la `Maquina` (se fija
   tras cargar, muere con ella, `reiniciar` lo limpia); el arnés
   seguiría optando igual, sin setter global. Coste estimado:
   8 bytes/estado + una rama por llamada a `backendGL()` (por llamada
   de dibujo y por hook de clear/present —despreciable frente al
   raster—); migración ~40 líneas (frameworks+gl_backend+2 tests de
   aislamiento entre dos `EstadoHLE`). Mientras tanto la fábrica
   global sigue confinada al arnés —grep verificado—: definición en
   `maquina/gl_backend.go:229`; usos solo en `cmd/c2escena/main.go`
   y en `maquina/gl_backend_test.go` (tests), más estas notas.

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  nucleo/maquina 0.085s`; build js del arnés exit 0.

### Corrección crítica C7 — desborde en `zDeOrdenC2`

Defecto confirmado: con `o=MaxUint32`, el `o+1` de la fórmula
envolvía a 0 y `z` salía 1,0, rompiendo saturación y monotonía
declaradas. Arreglo (commit `fbaffb1`): la saturación se comprueba
**antes** de cualquier aritmética —`if o >= 999999 { return 0 }`—,
manteniendo el punto exacto declarado (primitiva 1.000.000 → z=0) y
la monotonía. `TestZDeOrdenC2Acotado` ampliado con `4294967295`
(z=0 explícito y dentro de la secuencia monótona de muestras):
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run TestZDeOrdenC2Acotado -v ./maquina`
→ `--- PASS: TestZDeOrdenC2Acotado`, `ok nucleo/maquina 0.004s`.
Gate completo tras el fix: → `ok  nucleo/maquina 0.063s`.

## Entrega C8 — Finish agregado por modo, copia fuera de la medida y control de backpressure

1. **Finish agregado también en escena** (en IPA ya se publicaba
   aparte desde C7; ahora además los totales con/sin finish en ambos
   modos). Escena (30 cuadros + calentamiento, medianas sin finish):
   software **3,8 ms (3,8–4,2; media 3,85)**; WebGL **3,5 ms
   (2,8–26,9; media 5,49)**, `msFinishFueraTotal=0,1 ms` (el único
   finish tras el bucle llega con la cola ya drenada: totales
   sin/con finish 164,79 / 164,89 ms). IPA (chunks de 1M pasos):
   software **108,7 ms (94,6–303,7; total 2270 ms)**; WebGL
   **102,0 ms (92,8–203,3; total sin finish 1954,29 ms)** +
   `msFinishFueraTotal=533,4` (31,38/chunk) = **total con finish
   2487,69 ms**. Sin afirmar ventaja: la mediana sin finish favorece
   a WebGL en ambas corridas y el total con finish en IPA favorece
   al software; SwiftShader, sin GPU real. Ojo comparabilidad: en
   escena hay un único finish tras el bucle (cola pipelined, 0,1 ms)
   y en IPA se drena por chunk (31,38 ms/chunk): los totales-con-finish
   **no son comparables entre modos** aunque compartan el nombre
   `msTotalConFinish`.
2. **Copia de framebuffer del software fuera de la medida.** El
   render medido ya no copia (devuelve la referencia; las capturas
   copian fuera del crono) y su coste se cuantifica aparte con
   micro-bench propio en el arnés (1000 ops, 307200 B):
   **`copiaFramebufferMsPorOp=0,07`**. Neto publicado arriba (3,8 ms
   frente a 3,95 ms en C7 con la copia dentro: la diferencia es del
   orden de la propia copia y del ruido entre corridas). En IPA la
   copia solo existe al capturar (`tramaPresentada`, tras el bucle),
   nunca dentro de un chunk.
3. **Backpressure: incierto, con evidencia.** Control en escena con
   `finish()` por cuadro (30 cuadros, mismo método):
   **mediana 3,2 ms, media 5,16 ms, máx 22,8 ms**, frente a sin
   finish por cuadro mediana 3,5 ms, media 5,49 ms, máx 26,9 ms. El
   control **no** infló las colas en esta corrida (máx similar o
   menor), pero hay una sola corrida, en SwiftShader, con colas
   dominadas por ruido de la VM (máx ≈7× la mediana en ambos modos):
   **no se afirma ausencia de backpressure**; queda acotado solo
   para esta escena/carga.

Comparativa de píxeles intacta tras los cambios de medición: escena
exactos 40968 e histograma `[40968,1467,5806,7479,9172,8438,3470]`
idénticos a C7 (hash software `D9B13E1A3B345D1A`); IPA misma captura
(16.000.416 pasos, exactos 98,51 %). Gate:
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  nucleo/maquina 0.068s`; build js del arnés exit 0.

## Entrega C9 — Selección de backend por sesión (diseño C7 implementado)

Implementado (no solo diseño; commits `3ac563d` núcleo, `67483d3`
arnés):

- **Campo mínimo en `EstadoHLE`** (`maquina/frameworks.go`, un solo
  campo aditivo + comentario; `frameworks.go` es de B en `main`: en
  esta rama el campo va junto al bloque de andamiaje de vistas ya
  presente —al integrar en `main` el hunk aplicable es solo el campo
  `backendSesion BackendGL`, nil por defecto—).
- **`UsarBackendEnSesion(b)`** (`maquina/gl_backend.go`): fija/quita
  (nil) el backend de esa sesión, sin tocar otras instancias ni el
  defecto. Precedencia en el único choke point `backendGL()`:
  **sesión > fábrica global > software**. Los hooks opcionales de
  `glClear`/`presentarDatos` heredan la precedencia porque pasan por
  `backendGL()`.
- **Aislamiento probado** (`TestSeleccionSesionAislaEntreEstados`):
  dos `EstadoHLE` simultáneos —uno con registrador por sesión dibuja
  ahí; el otro sigue en software y no contamina al primero—; la
  sesión manda sobre la fábrica global puesta, y `nil` en sesión
  restaura la precedencia previa (fábrica, o defecto software sin
  fábrica). Sin selección ni fábrica, `backendGL()` sigue devolviendo
  el software (suite existente en verde).
- **Arnés migrado:** la corrida IPA de `cmd/c2escena` selecciona
  WebGL2 con `UsarBackendEnSesion` sobre su máquina; ya no usa la
  fábrica global. Confinamiento verificado por grep en `*.go`:
  `EstablecerFabricaBackend` aparece solo en su definición
  (`gl_backend.go:243`) y en tests (`gl_backend_test.go`); cero usos
  en `cmd/c2escena` ni en el resto del código.

Salida literal: `-run 'SeleccionSesion|SoftwareSinGanchos' -v` →
`--- PASS: TestSoftwareSinGanchosYSetterRestauraDefecto`,
`--- PASS: TestSeleccionSesionAislaEntreEstados`. Gate completo:
`tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  nucleo/maquina 0.275s`; build js del arnés exit 0. Sin CDP en
esta tarea (el orquestador serializa si re-mide).

## Entrega C10 — Readback del último cuadro por chunk en la ventana IPA

Método (arnés `?ipa=1`, misma ventana determinista de C6: captura a
los 16.000.416 pasos, 4 cuadros, 768×1024): tras cada chunk (1M
pasos) y su `SincronizarTrama`, fuera de la medición del chunk, el
arnés captura el **último frame presentado por chunk con avance de
contador (1 captura/chunk si Cuadros avanzó; frames intermedios no
capturados)** —software: copia con la selección del engine
(`tramaPresentada`); WebGL: `LeerPixeles` real del canvas tras el
flush del presentador, cronometrado aparte—. La lectura final de
reserva solo se ejecuta si no hubo captura por chunk y se cronometra
dentro de `readbackMs`, para que ningún readback quede fuera del
total declarado. Se comparan las últimas capturas por chunk de cada
lado y se publican los hashes por captura.

Resultado literal (última corrida; las tres corridas C10 dieron
pasos/hash/comparativa idénticos):

- Capturas por chunk (último frame presentado por chunk con avance
  de contador): **2 por lado**. Hashes software:
  `[3FE01B4ACFE22325, AAC203B22ECEFCC1]`; WebGL:
  `[3FE01B4ACFE22325, A8866AC70B02DEBD]` —el primer frame (solo
  clear) coincide byte a byte; el último difiere como en C6—.
  Comparativa del último par presentado = la final conocida:
  exactos **774706 (98,51 %)**, histograma
  `[774706,3193,1493,1089,1706,4245,0]`, p99=9, media 0,48.
- **Coste de readback separado** (no mezclado con el render):
  **132,7 ms por captura** (total 265,4 ms / 2 capturas por chunk;
  cada captura es el último frame presentado por chunk con avance
  de contador, no cada frame presentado), incluye el
  `Sincronizar` interno de `LeerPixeles` + `readPixels` 768×1024 +
  copia. **Sin A/B causal de `CopyBytesToGo`:** «564→133 ms/frame»
  no es un efecto causal medido: las magnitudes 563,95 ms/frame
  (primera corrida C10, bucle byte a byte) y 132,7 ms/captura
  (tras `CopyBytesToGo`, copia en bloque, commit `7916abe`) son
  corridas interferidas (~3×, ver abajo), no un A/B controlado;
  la dirección bloque>byte es verificable por código (copia en
  bloque frente a un `Index` por byte), la magnitud causal no.
  Como magnitud limpia de referencia —sin presentarla como
  ganancia medida— se cita la re-corrida limpia del crítico del
  mismo código final: **104,05 ms/frame**.
- **Interferencia declarada:** otras frentes usaban la VM en
  paralelo durante estas corridas. Los resultados no salieron
  interferidos (pasos 16.000.416 y hashes/comparativa idénticos a
  C6–C8 en las tres corridas; ninguna con pasos retrocedidos ni app
  equivocada), pero los tiempos sí están inflados (≈3×: medianas
  por chunk 415/301,5 ms frente a 108,7/102,0 en C8) y **no son
  comparables en absoluto** con C8; solo relativos dentro de la
  corrida y con cautela. Sin afirmar ventaja (SwiftShader).

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  nucleo/maquina 0.213s`; build js del arnés exit 0. Defecto de
producto intacto (software); la corrida WebGL entra por la selección
de sesión de C9.

## Entrega C11 — Readback tipo engine (modo engine del arnés IPA)

Implementado un modo tipo engine en el arnés existente
(`cmd/c2escena/main.go`, `?ipa=1&engine=1`; sin tocar `cmd/engine`,
`web/` ni `cmd/sonda`: esta es el ejecutable wasip1/nativo sin
canvas, y el backend WebGL2 es solo `js&&wasm`,
`cmd/sonda/main.go:1-11`):

- **Selección opt-in por sesión (C9):** la corrida WebGL fija
  `UsarBackendEnSesion(backendGL)` solo sobre su máquina del arnés
  (`ejecutarVentanaEngine`, `cmd/c2escena/main.go:877` con
  `NuevoBackendWebGL2` en `:863`); el defecto de producto sigue en
  software. Grep en `*.go` de `UsarBackendEnSesion`/
  `NuevoBackendWebGL2`: llamantes solo en `cmd/c2escena/main.go`
  (arnés ya existente en C9/C10) más definiciones y tests en
  `maquina/`; **ningún llamante nuevo en producto**.
- **Ventana nominal tipo engine (no espejo literal de
  `ejecutarIPA`):** 17 chunks nominales con break temprano en el
  1.º (como `ejecutarIPA`: retorna al primer `!DespacharEventoUI`)
  e inserción de `SincronizarTrama()` por chunk en el arnés; total
  16.000.416 pasos (no 17M literales). Divergencia confirmada por
  el crítico: el engine retorna al primer `!DespacharEventoUI()`
  mientras `ventanaEngine` continúa al chunk siguiente (sin tocar
  `cmd/engine`); el chunk 1 sale truncado (≈416 pasos; la captura
  del chunk 2 va a 1.000.416 pasos). La A/B sigue siendo válida
  —mismo bucle en ambos lados y hashes reproducidos también por
  el crítico—; solo cambia el rotulado. A igualdad de pasos
  verificada entre corridas, el render por chunk (Paso +
  `SincronizarTrama`) se cronometra sin `finish()` de WebGL por
  chunk y sin la captura.
- **Captura por chunk:** último frame presentado por chunk con
  avance de contador (1 captura/chunk si `Cuadros` avanzó; frames
  intermedios no capturados), fuera de la medida del chunk —
  software: copia de `tramaPresentada` (la selección del engine);
  WebGL: `PresentarLote()` explícito y después `LeerPixeles()`
  (que incluye su `Sincronizar`/`finish` interno + `readPixels` +
  copia), cronometrados aparte del render. Comparativa **por
  captura** a igualdad de chunk y de pasos (`pasosIguales`), con
  exactos, histograma y hash por captura en
  `engine.comparativasPorCaptura`; costes separados en
  `engine.costesSeparados` (render software, render WebGL,
  `PresentarLote` pre-readback, readback total y por captura).

**Interferencia declarada: corridas invalidadas como evidencia de
coste.** Dos corridas por CDP en serie (9222 ya vivo, Chrome/154;
servidor propio 8769 parado al acabar; `errores=[]` en ambas). La
VM iba cargada durante la medición (load average ≈3,5 en 4 vCPU) y
las medianas de render por chunk salen infladas frente a C8:
software 273,4/224,8 ms y WebGL 276,7/284,3 ms (corrida 1/2) frente
a 108,7/102,0 ms en C8 (≈2,1–2,8×), con el readback por captura
oscilando entre corridas (108,05/61,95 ms). **No se usan** como
evidencia de coste de render, de `PresentarLote` ni de readback, ni
se afirma magnitud ni ventaja alguna (SwiftShader, sin GPU real);
los valores de abajo quedan como registro literal de corridas
interferidas. **Reafirmado tras la crítica C11:** estos costes
(inflados ≈2–3× por carga paralela, también en la re-corrida del
crítico) quedan **fuera de toda comparativa con C8** —la mención a
las medianas de C8 de arriba es solo el criterio de detección de
la interferencia, no una comparativa— **y de toda afirmación de
ventaja**, hasta la corrida limpia C12 ya propuesta. Los pasos/hashes/histograma reproducen exactamente
los valores limpios ya establecidos en C6–C10, pero esa coincidencia
no limpia los tiempos de esta corrida.

Valores literales deterministas de ambas corridas (idénticos entre
sí y a C6–C10): pasos finales 16.000.416 en ambos lados
(`pasosFinalesIguales:true`), 17 chunks nominales, 4 cuadros, 768×1024;
lote WebGL `subidasLote=1, subidasTextura=1, dibujos=1`. Capturas:
chunk 2 (pasos 1.000.416, `Cuadros`=2), hash software=WebGL
`3FE01B4ACFE22325`, comparativa exactos 786432 (100 %),
histograma `[786432,0,0,0,0,0,0]` (solo clear); chunk 17 (pasos
16.000.416, `Cuadros`=4), hash software `AAC203B22ECEFCC1` y WebGL
`A8866AC70B02DEBD`, exactos 774706 (98,51 %), histograma
`[774706,3193,1493,1089,1706,4245,0]`, p99=9, media 0,48.
Costes literales **interferidos** (no evidencia y fuera de toda
comparativa con C8 y de toda afirmación de ventaja; corrida 1/2):
render software 5717,69/4597,99 ms, render WebGL 5522,5/4816,09 ms,
`PresentarLote` pre-readback 1477,1/1467,2 ms, readback total
216,1/123,9 ms (108,05/61,95 ms por captura).
Repetir la corrida sin carga paralela (o con GPU real) para tener
evidencia de costes: queda como siguiente vía expresa.

Comandos de la corrida: `python3 -m http.server 8769 --directory
build/c2` en segundo plano (curl `200 1866` sobre
`/c2-webgl.html`; parado al acabar, verificado `000`) y
`node scripts/c2-medir.mjs "http://127.0.0.1:8769/c2-webgl.html?ipa=1&engine=1"`
(×2, `{"errores":[]}`).

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  nucleo/maquina 0.407s`; build js del arnés
(`tcr -c 2 -H 512M -m 1G -s 1G -r 256M env GOOS=js GOARCH=wasm go build -o build/c2/c2escena.wasm ./cmd/c2escena`)
→ sin salida (exit 0).

## Preparación C12 — Corrida limpia engine (solo preparación, sin ejecutar)

Alcance de esta ronda: solo preparación. **No** se ha lanzado el
navegador ni el servidor ni se ha usado el CDP 9222. Registro de
carga en preparación (sin CDP, `read` de `/proc/loadavg`):
`6.73 4.27 3.86 4/2026 3420091` —load de 1 min 6,73 en 4 vCPU—:
con ese load la ventana no sería limpia, así que la corrida queda
para la ventana serializada del orquestador, con los criterios
predeclarados de abajo.

Desglose verificado y añadido (solo arnés, `ejecutarVentanaEngine`):

- **Render por chunk** (software y WebGL): `ponerTiemposChunk`
  publica `msChunkMedia/Mediana/Min/Max` (mediana y rango) y
  `msTotal`, con alias `msRenderTotal` en ambos lados —ya existía—.
- **Totales sin/con finish, sin mezclar:** el render WebGL de
  chunk no incluye `finish()` por chunk; nuevo
  `msRenderSinFinishTotal` (= `msRenderTotal`). No hay un total
  «con finish» tipo IPA (C7/C8) en este modo, declarado en el
  `metodo`: el único `finish()` va dentro del `LeerPixeles` de las
  capturas y no se aísla de `readPixels`+copia. En su lugar se
  publica aparte y declarada como suma explícita
  `msTotalPresentacionMasReadback` = render sin finish +
  `PresentarLote` pre-readback + readback.
- **`PresentarLote` pre-readback aparte:** `presentarLoteMsTotal`.
- **Readback aparte:** `readbackMsTotal`, `readbackMsPorCaptura`
  (por frame capturado: último frame presentado por chunk con
  avance de contador) y nuevo `readbackMsPorChunkNominal` (total /
  chunks nominales ejecutados).
- Espejo de todo ello en `engine.costesSeparados`
  (`renderSoftwareMsTotal`, `renderWebGLMsTotal`,
  `renderWebGLSinFinishMsTotal`, `presentarLotePreReadbackMsTotal`,
  `readbackWebGLMsTotal/PorCaptura/PorChunkNominal`,
  `presentacionMasReadbackWebGLMsTotal`), sin mezclar categorías.

Comparabilidad definicional con C8: el render por chunk engine es
Paso + `SincronizarTrama` cerrado antes de captura y sin finish
por chunk, la misma definición que el chunk sin finish de C8. Los
costes C11 siguen fuera de toda comparativa con C8 y de toda
afirmación de ventaja (condición intacta); solo una corrida C12
limpia podrá compararse definicionalmente, y aun así sin afirmar
ventaja sin GPU real (SwiftShader).

Ventana esperada (determinista, la misma de C6–C11): 16.000.416
pasos en ambos lados, 17 chunks nominales con break temprano en
el 1.º (como `ejecutarIPA`: retorna al primer
`!DespacharEventoUI`) e inserción de `SincronizarTrama()` por
chunk en el arnés; total 16.000.416 pasos (no 17M literales), 4
cuadros, 768×1024. Capturas esperadas: chunk 2 (1.000.416 pasos,
hash `3FE01B4ACFE22325` en ambos lados, 786432 exactos/100 %) y
chunk 17 (16.000.416 pasos, hashes `AAC203B22ECEFCC1` software /
`A8866AC70B02DEBD` WebGL, exactos 774706 (98,51 %), histograma
`[774706,3193,1493,1089,1706,4245,0]`).

Comando exacto de la corrida limpia (orquestador, en ventana
serializada; assets en `build/c2/`: `c2-webgl.html`,
`wasm_exec.js`, `mm3freeipad.ipa` y `c2escena.wasm` recién
compilado; CDP 9222 ya vivo vía `scripts/lanzar-cdp.sh` si hiciera
falta; servidor 8769 propio en segundo plano y parado al acabar,
verificado con curl `000`):

```
cat /proc/loadavg
python3 -m http.server 8769 --directory build/c2
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8769/c2-webgl.html
cat /proc/loadavg
node scripts/c2-medir.mjs "http://127.0.0.1:8769/c2-webgl.html?ipa=1&engine=1"
cat /proc/loadavg
```

Criterios predeclarados de interferencia/invalidez (fijados antes
de la corrida; si se cumple alguno, la corrida no es evidencia de
costes y solo se repite en una ventana serializada nueva):

1. **Load:** registrar `/proc/loadavg` antes y después (comandos
   arriba). Si el load de 1 min previo/posterior es > 2,0 (mitad
   de las 4 vCPU), ventana no limpia: no ejecutar o invalidar.
2. **Tiempos:** mediana de render por chunk software > 163 ms o
   WebGL > 153 ms (> 1,5× las referencias C8 de la misma
   definición, 108,7/102,0 ms) ⇒ interferida, inválida para
   costes. Readback por captura > 156 ms (> 1,5× la referencia
   limpia del crítico en C10, 104,05 ms) ⇒ interferencia también
   en readback.
3. **Determinismo:** pasos finales ≠ 16.000.416 en algún lado,
   capturas ≠ {2, 17}, hashes o histograma del chunk 17 ≠ los
   esperados, o `pasosIguales:false` ⇒ divergencia; inválida como
   confirmación.
4. **CDP:** `errores` ≠ `[]` o ausencia de `__C2RESULTS` ⇒ inválida.

listo para ventana serializada
`node scripts/c2-medir.mjs "http://127.0.0.1:8769/c2-webgl.html?ipa=1&engine=1"`

## Entrega C13 — Vistas 2D compuestas sobre el frame WebGL presentado (arnés)

Método (solo arnés; el presentador de producto queda intacto).
Tras el readback por chunk de C11/C12, sobre una **copia** del
último frame leído del canvas (chunk 17), el arnés compone
`PintarVistas2D` (el pintor de B en `maquina/vistas2d.go`, el
mismo núcleo que consume el gancho C4) con una jerarquía
sintética determinista —UIView 41, rect `[4,16,120,60]`, y UILabel
42, rect `[36,30,60,30]` con padre 41 (el patrón de la escena
propia C4)— sobre un `EstadoHLE` fresco (`NuevoEstadoBackend`).
La copia del frame va fuera del crono; la composición se
cronometra aparte del render y del readback
(`vistasWebGL.costeComposicionMs`, con espejo de control en
`engine.costesSeparados.composicionVistasWebGLMs`). Control
idéntico sobre una copia del último frame software capturado.
Verificación por píxel con la convención de índices de fila de la
comparativa sin volteo: muestras en (20,20) —padre fuera del
hijo—, (40,35) —hijo— y (700,900) —fuera de ambos rects—, conteos
exactos del color esperado (`ColorVista2D`) en los rects
completos, `fueraIntacto` frente al original e igualdad de zonas
frente al software compuesto. **No ha hecho falta tocar
`gl_presentar_vistas.go`** (cambio aditivo innecesario): se usa el
mismo pintor, con destino la copia del readback en el arnés. En
producto el bloqueo sigue tal cual: las vistas componen sobre el
framebuffer software en `presentarDatos` y el canvas GL no se
impresiona con ellas (C6, bloqueo 4); lo de aquí es composición
post-readback del arnés, no superficie de producto (declarado en
`comparativaNota` y en el `metodo` del JSON). Sin afirmar ventaja.

**Interferencia declarada: corrida inválida como evidencia de
costes.** `/proc/loadavg` antes/después: `4.84 4.40 3.96` al
preparar, `5.22 4.49 3.99` antes y `5.61 4.71 4.09` después (4
vCPU), muy por encima del criterio C12 (>2,0); medianas de render
por chunk 304,6 ms (software) / 277,5 ms (WebGL) frente a
108,7/102,0 ms de C8 (≈2,8×/2,7×; umbrales C12: 163/153 ms). Por
los criterios predeclarados de § Preparación C12, **ningún tiempo
de esta corrida** (render, `PresentarLote`, readback ni
composición) se usa como evidencia ni sostiene magnitud ni
ventaja alguna; los tiempos de abajo son solo registro literal
interferido y la corrida deberá repetirse en la ventana limpia
serializada de C12 (el mismo comando ya ejecuta esta
verificación). Lo determinista sí se reproduce (pasos/hashes como
en C6–C11 y conteos de zona forzados por construcción —el pintor
rellena los rects opacos completos y no toca fuera de ellos—),
pero, con la corrida declarada interferida, ni eso se presenta
como evidencia de ventana limpia.

Registro literal de la corrida (CDP serializado, 9222 ya vivo,
Chrome/154; servidor 8769 propio parado al acabar, verificado
`000`; `{"errores":[]}`): pasos 16.000.416 en ambos lados,
17 chunks nominales con break temprano en el 1.º (como
`ejecutarIPA`: retorna al primer `!DespacharEventoUI`) e
inserción de `SincronizarTrama()` por chunk en el arnés; total
16.000.416 pasos (no 17M literales), 4 cuadros, capturas en
chunks 2 y 17 con los hashes y la comparativa conocidos de
C6–C11 (chunk 17: exactos 774706 (98,51 %), histograma
`[774706,3193,1493,1089,1706,4245,0]`).

- **Zona de vista sobre WebGL** (`vistasWebGL`, origen = último
  frame leído, chunk 17, hash `A8866AC70B02DEBD`): muestra padre
  (20,20) = `[124,138,189,255]` = `ColorVista2D("UIView",41)`;
  muestra hijo (40,35) = `[190,250,175,255]` =
  `ColorVista2D("UILabel",42)`; conteos en rect completo: padre
  **5400/5400**, hijo **1800/1800**; fuera (700,900) compuesto =
  original = `[0,0,0,255]`, `fueraIntacto:true`;
  `zonasIgualesEnSoftwareCompuesto:true` (mismas muestras y
  conteos componiendo sobre el último frame software);
  hashes compuestos WebGL `795CA41DFC3FB2BD` / software
  `9541213112A26A01`.
- **Costes literales interferidos (no evidencia):** composición
  WebGL 0,6 ms / software 0,1 ms (control); render total software
  6800,59 ms, WebGL sin finish 5273,89 ms, `PresentarLote`
  pre-readback 1577,1 ms, readback total 198,8 ms (99,4 ms por
  captura, 11,69 ms por chunk nominal), suma
  render+presentación+readback 7049,79 ms.

Comando de la corrida: `python3 -m http.server 8769 --directory
build/c2` en segundo plano (curl `200 1866`; parado al acabar) y
`node scripts/c2-medir.mjs "http://127.0.0.1:8769/c2-webgl.html?ipa=1&engine=1"`.

Gate: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina`
→ `ok  nucleo/maquina 0.586s`; build js del arnés
(`tcr -c 2 -H 512M -m 1G -s 1G -r 256M env GOOS=js GOARCH=wasm go build -o build/c2/c2escena.wasm ./cmd/c2escena`)
→ sin salida (exit 0). Sin cambios en el presentador: con backend
software el comportamiento no varía (el arnés compone solo sobre
copias en su propio proceso; la suite `./maquina` queda en verde
sin tocar `gl_presentar_vistas.go`).

## Siguiente acción

Orquestador: ejecutar la corrida limpia C12/C13 en ventana
serializada con el comando exacto y los criterios de
§ Preparación C12 (el modo engine ya verifica también la zona de
vistas compuesta sobre WebGL); tras una corrida limpia (o con GPU
real), cerrar los bloqueos de producto que quedan —blend/cull y
z-buffer real por segmento en `BackendWebGL2`, superficie de
readback en producto (framebuffer o canvas en UI, incluidas las
vistas 2D sobre el canvas) decidida con el orquestador—,
repitiendo el control de backpressure con varias corridas. La
selección ya es por sesión (C9): promoverla en el engine solo
exige decidir la política (opt-in por parámetro de sesión), sin
tocar el defecto software. B6/C en paralelo: blitter de glifos
sobre el atlas ya subido.

## C12 aplicada (2026-12-14): corrida limpia en ventana serializada

Ejecutada por el orquestador en `main` (`45b0957b`) con la secuencia de § Preparación C12:

```
bash scripts/lanzar-cdp.sh                     # Chrome/154 headless en 9222
tcr -c 2 -H 512M -m 1G -s 1G -r 256M env GOOS=js GOARCH=wasm go build -o build/c2/c2escena.wasm ./cmd/c2escena
python3 -m http.server 8769 --directory build/c2
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8769/c2-webgl.html   # 200 1866
node scripts/c2-medir.mjs "http://127.0.0.1:8769/c2-webgl.html?ipa=1&engine=1"
```

Assets: `build/c2/` con `c2-webgl.html` (1866, de `scripts/`), `wasm_exec.js` (16992, de `web/`),
`mm3freeipad.ipa` (3226895, copia de solo lectura) y `c2escena.wasm` recién compilado
(7626627 bytes). Servidor parado al acabar y verificado: `puerto8769:000`.

**Tres pasadas; solo la tercera cumple los cuatro criterios predeclarados.**

| Pasada | load 1 min antes/después | software mediana | WebGL mediana | readback/captura | Veredicto |
|---|---|---|---|---|---|
| 1 | 0,55 / 0,48 | **163,2 ms** | 113,7 ms | 44,15 ms | **inválida** (software > 163) |
| 2 | 0,48 / 0,89 | 119,6 ms | **216,5 ms** | 51,9 ms | **inválida** (WebGL > 153) |
| 3 | 0,69 / 0,67 | **107,6 ms** | **118,3 ms** | **38,9 ms** | **VÁLIDA** |

Determinismo idéntico en las tres: 16.000.416 pasos en ambos lados, `pasosFinalesIguales:true`,
chunk 2 con hash `3FE01B4ACFE22325` en ambos y 786432 exactos (100 %), chunk 17 con hashes
`AAC203B22ECEFCC1` (software) / `A8866AC70B02DEBD` (WebGL), 774706 exactos (98,51 %) e histograma
`[774706,3193,1493,1089,1706,4245,0]`, y `errores: []`. Las pasadas 1 y 2 se declaran **inválidas
para costes** por sus criterios, no por divergencia: sus hashes y pasos fueron los mismos.

Costes de la pasada válida (engine `?ipa=1&engine=1`, SwiftShader/Subzero, sin GPU real):
software `msChunkMediana 107,6` / `media 129,77` / `min 94,6` / `max 312,5`; WebGL
`msChunkMediana 118,3` / `media 136,12` / `min 97,4` / `max 300,7`;
`readbackMsPorCaptura 38,9`, `readbackMsPorChunkNominal` 4,57, `presentarLoteMsTotal 589,1`,
`msTotalPresentacionMasReadback 2987,99`. **No se afirma ventaja**: con SwiftShader las medianas
son del mismo orden y la media WebGL es ligeramente mayor; el readback por captura (38,9 ms) es el
coste que la ruta WebGL añade sobre la presentación directa del software.

C13 (vistas 2D compuestas sobre copia del frame leído): `zonasIgualesEnSoftwareCompuesto:true`,
`fueraIntacto:true`, composición 0,1 ms WebGL frente a 0 ms software — sin afirmar ventaja.

Salida íntegra de la pasada válida: `~/Develop/.tmp/c12-run3.json` (las inválidas, `c12-run2.json`
y la primera en consola).

## C14 — ablación medida (2026-12-14): blend mejora fidelidad, cull es neutro

Ventana abierta al bajar el load a 1,02 (22:11 UTC), con `main` en `da309fd1`/`c0b84d4e`,
`build/c2/c2escena.wasm` recién compilado (7640985 B), CDP 9222 y servidor 8769 propio
(parado al acabar: `puerto8769:000`).

| Pasada (banderas) | exactos chunk 17 | histograma | hash WebGL | sw mediana | gl mediana |
|---|---|---|---|---|---|
| base (sin banderas) | 774706 (98,51 %) | `[774706,3193,1493,1089,1706,4245,0]` | `A8866AC70B02DEBD` | 196,0 ms | 184,2 ms |
| `?blend=1` (1.ª) | **785617 (99,90 %)** | `[785617,15,18,20,34,728,0]` | **`5E4D56E3AC064290`** | 250,7 ms | 230,6 ms |
| `?blend=1` (2.ª) | **785617 (99,90 %)** | `[785617,15,18,20,34,728,0]` | **`5E4D56E3AC064290`** | 183,6 ms | 207,2 ms |
| `?cull=1` | 774706 (98,51 %) | `[774706,3193,1493,1089,1706,4245,0]` | `A8866AC70B02DEBD` | 181,7 ms | 195,5 ms |

En las cuatro: 16.000.416 pasos en ambos lados, `pasosFinalesIguales:true`, chunk 2
`3FE01B4ACFE22325` con 786432 exactos y hash software `AAC203B22ECEFCC1` intacto;
`errores: []`.

**Lo que se puede afirmar**
- **Blend por segmento corrige la composición**: los exactos pasan de 98,51 % a **99,90 %**
  (774706 → 785617) y el histograma se desploma en los cubos de discrepancia
  (3193/1493/1089/1706/4245 → 15/18/20/34/728). Reproducido en dos pasadas con **hash e
  histograma idénticos**, así que la ganancia es de fidelidad y no de ruido.
- **Cull es neutro en esta escena**: mismos píxeles y mismo hash que la base. No hay
  evidencia ni de mejora ni de daño; su efecto dependerá de escenas con caras traseras.
- **El camino software no cambia** con ninguna bandera (mismo hash y mismas capturas),
  que es la prueba de que la ablación está bien construida.

**Lo que no se puede afirmar**
- **Ninguna conclusión de coste**: en esta ventana la base misma da 196/184 ms, muy por
  encima de las medianas de C12 (107,6/118,3), es decir la máquina está hoy ~1,8× más
  lenta que en su ventana de referencia; con ese suelo, los umbrales predeclarados
  (163/153 ms) invalidan las cuatro pasadas para costes. Las variaciones entre las dos
  pasadas de blend (250,7 vs 183,6) confirman que domina el ruido. No se publica cifra
  de coste ni ventaja.
- Por el mismo motivo **no se adopta formalmente una «base C14» de costes**; sí se deja
  registrada la **base de píxeles** de blend (`5E4D56E3AC064290`, 785617 exactos) como
  referencia de fidelidad, con C12 intacta como histórico.
- La fase 3 (z real) sigue pendiente: cambiará el hash WebGL por diseño y necesitará su
  propia medición con la misma vara.

## C14 fase 3 aplicada (2026-12-14): z real integrado; medición delata que ningún fixture declara profundidad

Tras re-criticar y corregir los dos defectos que el crítico encontró en la primera entrega
(doble división de perspectiva y mapeo de `LESS` con W variable), la fase 3 está en `main`
(`92e0cc64`) con los tres tests ejecutándose en nativo (`gl_backend_z_c14_test.go`, sin build
tag) y `./maquina` verde.

Medición de píxeles en ventana con load 2,8–5,9 (válida para píxeles, **no** para costes):

| Pasada | hash WebGL chunk 17 | exactos | histograma | pasos | `errores` |
|---|---|---|---|---|---|
| base (banderas off) | `A8866AC70B02DEBD` | 774706 (98,51 %) | `[774706,3193,1493,1089,1706,4245,0]` | 16.000.416 | `[]` |
| `?z=1` | `A8866AC70B02DEBD` | 774706 (98,51 %) | idéntico | 16.000.416 | `[]` |

**Lo que se confirma**: el cambio de layout a `vec4` con `w_clip=1` es **neutro en píxeles** —
la base con la fase 3 integrada reproduce C12 exactamente (hash, exactos, histograma y pasos),
así que la ablación se mantiene.

**Lo que la medición delata**: `?z=1` da **exactamente el mismo resultado que la base** porque
`cmd/c2escena/main.go:102,131` fija `inst.ConZ = false` **en las dos rutas** (escena y base). Es
decir, ningún fixture actual declara profundidad y la ruta de z real cae siempre al fallback de
pintor: está implementada y testeada en unidad, pero **no ejercitada de extremo a extremo**.

**Siguiente vía concreta (C15)**: añadir al arnés una escena que declare profundidad de verdad
(`DepthTest` activo y triángulos solapados a distinta `Z/W`), con su propio hash y su
comparativa software↔WebGL, para medir `?z=1` contra el software. Sin esa escena, cualquier
afirmación sobre z real sería sobre el fallback.

## C15 aplicada (2026-12-14): la escena de profundidad discrimina y valida `?z=1`

`?prof=1` (opt-in, `cmd/c2escena/main.go`) declara `DepthTest`/`ConZ=true` y dibuja dos
triángulos solapados con el orden de envío invertido respecto a su z: cerca (rojo, z=0.2)
primero, lejos (verde, z=0.6, W=2) último. Con el orden de pintor gana el último; con z real
gana el menor z. Medido con re-ejecución independiente del crítico (idéntica al byte):

| Modo | hash software | hash WebGL | centro del solape | exactos |
|---|---|---|---|---|
| `?prof=1` (pintor) | `9A33D2F771C820A5` | `BD0987B357B8FAB1` | verde (último gana) | 62091/76800 (80,85 %) |
| `?prof=1&z=1` (z real) | `9A33D2F771C820A5` | `2D25347FB01FB391` | **rojo (más cercano gana)** | **76274/76800 (99,32 %)** |

`errores: []` en ambas, renderer SwiftShader. El hash software **no cambia** entre modos, el
WebGL sí, y el cubo alto del histograma se vacía (`14183 → 0`): la oclusión por profundidad
funciona y la ruta de z real queda validada de extremo a extremo, no solo en unidad. Los 526
discrepantes residuales (0,68 %) son de borde (p99 = 0, máximo 104), no inversiones de oclusión.

Endurecimiento aplicado: `?prof=0` (o `?profile`) **ya no** activa la escena; solo `prof=1`.
Servidor 8769 parado y verificado `000`. **Sin afirmación de ventaja de rendimiento**: no hay
GPU real y la medición de costes sigue pendiente de ventana limpia.

## C14 — costes medidos en ventana con load < 2,0 (2026-12-21)

Batería completa con `scripts/c14-costes.py` (guarda de ventana: rechaza la pasada si el load
de 1 minuto es ≥ 2,0), `build/c2/c2escena.wasm` reconstruido desde `main` (7664786 B), CDP 9222
y servidor 8769 propio parado al acabar (`000`). Tres pasadas por variante; `errores: []` en
todas; hash software `AAC203B22ECEFCC1` y chunk 2 `3FE01B4ACFE22325` intactos en todas.

| Variante | sw mediana (ms) | gl mediana (ms) | readback/captura (ms) | exactos chunk 17 | hash WebGL |
|---|---|---|---|---|---|
| base | 105,9 | 140,7† | 8,6–18,8 | 98,51 % | `A8866AC70B02DEBD` |
| `?blend=1` | **102,1** | **127,2** | 11,0–15,4 | **99,90 %** | **`5E4D56E3AC064290`** |
| `?cull=1` | 101,6 | 119,4 | 2,6–14,7 | 98,51 % | `A8866AC70B02DEBD` |
| `?prof=1` (pintor) | — | — | — | 80,85 % | `BD0987B357B8FAB1` |
| `?prof=1&z=1` | — | — | — | **99,32 %** | **`2D25347FB01FB391`** |

† En `base` una de las tres pasadas dio mediana WebGL 156,4 ms (> 153): esa pasada concreta
queda **inválida para coste** por el criterio predeclarado; base tiene dos pasadas válidas
(119,4 y 140,7 ms) y se reporta así. `blend` y `cull` tienen las **tres** pasadas válidas
(sw ≤ 110,4 ms, gl ≤ 140,8 ms, readback ≤ 18,8 ms).

**Conclusiones honestas**
- **Fidelidad**: blend sube los exactos del 98,51 % al **99,90 %** (3/3 pasadas, mismo hash) y
  el z real en la escena de profundidad del 80,85 % al **99,32 %** (3/3). Cull sigue neutro.
- **Coste**: con la máquina en estado comparable al de C12 (sw ~102–106 ms), **blend no cuesta
  más**: mediana software 102,1 ms frente a 105,9 de la base, y WebGL 127,2 frente a 140,7;
  cull 101,6/119,4. El readback por captura queda en 2,6–18,8 ms (mejor que los 38,9 ms de
  C12). Las diferencias WebGL↔software están dentro del ruido (±15 %) y **no se afirma ventaja**:
  no hay GPU real (SwiftShader) y esta medición no la puede dar.
- La escena `?prof` no expone medianas por chunk en su bloque de resultados; su medición es solo
  de píxeles (hashes/exactos), como figura en la tabla.
- JSON por variante en `~/Develop/.tmp/c14-costes/{base,blend,cull,prof,profz}.json`.
