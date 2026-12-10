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

## Siguiente acción

C3: lote por cuadro (un único `bufferData` con toda la escena y una
sincronización por cuadro ya existente) y medición en GPU real además
de SwiftShader; con eso, selección coordinada del backend en el
producto (campo en `EstadoHLE` + despacho en `dyld.go`, con D) para
llevar la comparativa a una escena del IPA sin cambiar el defecto:
software por defecto y fallback intacto hasta demostrar ventaja.
