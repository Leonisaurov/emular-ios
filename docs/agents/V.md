# Handoff V — V1-LAUNCHER-MANIFEST (agent/visual-launcher)

Directiva del usuario 2026-12-11 (desarrollo visible e interactivo desde el
navegador; tarea V1 en `docs/BACKLOG.json`, que este handoff no toca).
Worktree: `/data/home/.local/share/opencode/worktree/e123da/visual-launcher`.

## Qué se hizo (3 commits)

1. `be6c9c4` — **Manifiesto único** en `web/demos.js`: las 18 entradas
   conservan `id/nombre/bundle/archivo/binario` y ganan `tipo`, `iconoClase`,
   `iconoSvg` (sistema existente: `app__icon--<clase>` + SVG 32×32 inline,
   copiado del antiguo `index.html` para las 14 que ya tenían icono),
   `categoria`, `estado`/`estadoDetalle` (desde `docs/COMPATIBILIDAD.md`),
   `arquitectura`, `descripcion` (de las opciones del selector DEMO),
   `enLauncher/ordenLauncher/enDock/ordenDock` y `mejora` donde aplica.
   Se añaden las dos entradas IPA de referencia (`marble-3d` →
   `ipa.marble3`/`manic2free.ipa`, `marble-ipad` → `ipa.marble3.ipad`/
   `mm3freeipad.ipa`) con `tipo: "ipa-ref"`: no pasan por
   `NucleoDemos.cargar` (que ahora rechaza con error explícito para este
   tipo) sino por `window.NucleoLanzarIPA`/`arranqueAutomatico` de
   `arranque.js`, igual que antes. API `NucleoDemos {lista, porId, cargar}`
   intacta.
2. `5622d0f` — **Launcher generado**: eliminados los 14 botones `.app`
   manuales del home y los 4 del dock en `web/index.html`;
   `generarLauncher()` en `web/arranque.js` los crea desde el manifiesto
   con idénticos `data-app`/`data-bundle`/`aria-label` y clases
   (`app`, `app--dock`, `app__icon--*`, `app__label`). La generación corre
   al parsear `arranque.js` (tras `demos.js`, con el DOM ya construido),
   antes de `DOMContentLoaded`, así que el cableado existente de
   `web/app.js` (`initApps`/`selectApp`, líneas 195-219) no cambia.
   El selector de IPA externos (`btn-seguir-ipa` y resto del panel
   ARRANQUE) queda intacto. `window.NucleoUI` y sus IDs no se renombran.
3. `2dd8d4d` — **Centro de desarrollo**: nueva pestaña DESARROLLO
   (`#tab-desarrollo`/`#panel-desarrollo`) en el panel de instrumentación,
   con resumen del motor, tabla de compatibilidad y últimas mejoras,
   generados en `arranque.js` (`pintarDesarrollo`,
   `iniciarMedicionDesarrollo`, `construirTablasDesarrollo`).

## Mapeo NucleoMotor / NucleoUI (verificado en código, sin CDP)

- `window.NucleoMotor.estado()` devuelve la instantánea JSON de
  `maquina.Instantanea` (`maquina/maquina.go:451-488`): `estado`, `modo`,
  `pasos`, `cargas`, `pc`, `cpsr`, `banderas`, `registros`, `registros64`,
  `pc64`, `desensamblado`, `simbolos`, `eventos`, `marcos`, `hle`,
  `recursos`, `bytes_recursos`, `trama_hash(_hex)`, `pixeles`, `toques`,
  `icono`, etc. El centro pinta `modo`, `pasos`, `pixeles` y
  `trama_hash_hex` tal cual.
- `window.NucleoMotor.version()` devuelve la cadena declarativa
  `"nucleo/engine 1.0 · ARMv7 A32/Thumb · intérprete mono-hilo"`
  (`cmd/engine/main.go:47-49`): de ahí sale «intérprete» en EJECUCIÓN.
- `window.NucleoUI` (`web/app.js:232-261`): `ids`, `selectApp`,
  `setEngineState`, `setTarget`, `setText`, `setLayout`. El centro escribe
  con `setText` (vía el helper ya existente en `arranque.js`).

## Qué quedó «no expuesto todavía» y por qué

- **App actual (nombre/bundle)**: `estado()` no incluye bundle ni nombre
  de la aplicación. El centro lo lee de `#selected-app`/`#selected-bundle`,
  que `selectApp`/`cargarDemo`/`instalarIPA` ya escribían: es «la última
  que el launcher abrió», y la nota del panel lo dice expresamente.
- **Backend gráfico**: ningún campo de `estado()` lo nombra (solo
  `pixeles`/`trama_hash*`/`hle`). Se muestra «no expuesto todavía» en vez
  de un nombre fijo inventado; el código lee `backend_grafico`/`grafico`/
  `backend` si algún día existieran.
- **Recompilador activo**: existen `motor.recompilar()`/
  `recompilarThumb()` (`cmd/engine/main.go:122-155`) pero ninguna señal de
  «activo ahora». Se muestra «recompilador activo: no expuesto», junto al
  «intérprete» sí declarado por `version()`.
- **Memoria**: `estado()` no expone tamaño de memoria (la RAM se vuelca
  con `motor.memoria(dir, n)`). «no expuesto todavía».
- **FPS**: no hay señal real de frames en la página (arranque pinta bajo
  demanda); se omite FPS y se muestra la velocidad medida: Δpasos entre
  dos lecturas de `estado()` separadas ≥0,9 s (muestreo cada 1000 ms),
  en pasos/s con su ventana. Con el motor parado dará 0: es la medida
  honesta, no un defecto. Guarda (condición del crítico V1): si
  `snap.pasos < velBase.pasos` entre lecturas (app reiniciada o cambiada),
  la base se rehace con la instantánea actual y se muestra «sin medir
  (pasos no monótonos…)» hasta la siguiente ventana válida; además la
  base se resetea al cargar una demo/IPA y al reiniciar
  (`resetearVelocidad()` en `web/arranque.js`).
- **Últimas mejoras**: lista de entradas del manifiesto con `mejora: true`
  (Dyld, Launcher/IPA propio, Galería/frameworks, Ajustes/servicios,
  AArch64, JIT). Sin fechas: el manifiesto no declara ninguna y no se
  inventan.

## Decisiones que conviene saber al integrar

- **Tono y Brújula** no tenían demo propia: eran iconos del home/dock que
  ejecutaban `terminal` y `bucles-thumb` vía `DEMOS_POR_APP`
  (`arranque.js`). Para no perder esos botones ni inventar binarios, el
  manifiesto los declara como `aliasLauncher` de su entrada real
  (transparente, ejecutan el binario verdadero). Si se prefiere retirarlos,
  basta borrar esos dos alias.
- **Home/dock conservan la composición anterior** (14 iconos + 4 de dock,
  mismo orden): las demos técnicas sin icono previo (Dyld, Launcher,
  AArch64, A64-*, JIT, Pila) quedan `enLauncher: false` — siguen en el
  selector DEMO y en la tabla — para no alterar el layout que verifican
  los checks CDP. Su `iconoSvg` existe en el manifiesto por si se decide
  mostrarlas.
- Tabla de compatibilidad: fila resumen de demos propias + una fila por
  IPA de referencia (desde el manifiesto) + fila `manic2free-204.ipa`
  (solo inventariada, `docs/COMPATIBILIDAD.md:14`), que no es app del
  launcher. Fuente citada en la propia sección.
- `device-meta` («N DEMOS») ahora cuenta los iconos-demo del launcher
  (12, como antes de esta tarea) en vez de `lista.length` (20 con IPAs).

## Verificación ejecutada (sin CDP; el 9222 es de D17)

Comandos literales en este worktree (`node --check` sin salida = limpio):

```
node --check web/demos.js     → (sin salida)
node --check web/arranque.js  → (sin salida)
node --check web/app.js       → (sin salida)
python3 scripts/servir.py 8772   (segundo plano, workdir de este worktree)
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8772/index.html        → 200 28783
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8772/demos.js           → 200 16336
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8772/arranque.js        → 200 48308
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8772/styles.css         → 200 26809
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8772/demos/hud.json     → 200 425
curl -s http://127.0.0.1:8772/index.html | grep -c 'class="app'      → 5 (app-grid/app-readout: cero botones manuales)
curl -s http://127.0.0.1:8772/index.html | grep -c 'panel-desarrollo' → 2 (aria-controls + panel)
```

## Pendiente declarado (no simulado)

- `node scripts/cdp-check.mjs` contra la vista integrada (puerto 8766):
  CDP prohibido en esta entrega; debe ejecutarlo el orquestador al
  integrar. Los checks existentes pulsan `.app[data-app="Marble 3D"]` y
  `.app[data-app="Marble iPad"]`, que la generación reproduce.
- Sin push. `docs/BACKLOG.json`, `docs/REGISTRO.md` y `docs/DECISIONES.md`
  no se han tocado (los actualiza el orquestador).

## V2 — Mapa honesto de escenarios visibles (2026-12-11)

Método: handoffs `docs/agents/{A,B,C,D}.md`, tests citados, símbolos de los
18 JSON de `web/demos/` (volcado directo), `strings` del binario propio
`web/bin/demo_dyld.bin`, grep en `web/` y en `cmd/engine/`, y HTTP 200/404
en el servidor 8772 de este worktree. Sin afirmar cobertura por el nombre
de una demo. Corrección de etiquetas frente a la asignación V2: en
`docs/agents/B.md` **B23 = modal** (`TestModal*B23`, línea 1633) y
**B24 = `UINavigationController`** (`TestNav*B24`, línea 1754); la
persistencia/sandbox es de **B1–B3** (`maquina/sandbox.go`, B.md:96-297).

### Qué ejercita de verdad la demo «Galería» (`frameworks`)

- `web/demos/frameworks.json` (HTTP 200, 449 B): ARM A32 en `0x8000`,
  símbolos `entrada`/`mensaje`. Secuencia fijada por
  `TestDemoFrameworksHLE` (`maquina/maquina_test.go:126-144`):
  `[SvcMarco, SvcMarco, SvcMarco, SvcEscribir, SvcSalir]`,
  `Mensajes == ["UI"]`, `Marcos`: Foundation y AVFoundation `activo`,
  WebKit `pendiente`.
- Visible hoy en la web: DEMO→Galería→Ejecutar y la pestaña FRAMEWORKS
  pinta `snap.marcos` real (`pintarMarcos` en `web/arranque.js`). Eso es
  todo: tres registros de marco, un mensaje «UI» y salir.
- **No ejercita ningún control UIKit**: sin `alloc`/`init` de vistas ni
  `_objc_msgSend` a clases de control. Tampoco hay otra demo web que lo
  haga: los símbolos de los 18 JSON son de CPU/servicio
  (`resultado`, `bucle`, `tick`, `buffer`, `mensaje`…); `terminal`
  ejercita `SvcEscribir` a su buffer y `servicios` el tick HLE, ninguna
  crea vistas.
- El binario propio `demo_dyld.bin` (HTTP 200, 636 B; `strings`):
  enlaza UIKit/libobjc, importa `_objc_msgSend`/`UIApplicationMain`/
  `NSLog`, usa `UIView`+`layoutSubviews`. Ejercita dyld+ObjC básico;
  ninguna clase de control B25–B33 aparece en sus strings.
- IPA de referencia (Marble): visible el render GL software y
  toque/acelerómetro (`docs/COMPATIBILIDAD.md`); grep de
  `UICollectionView|UITextField|UITextView|UISlider|UIStepper|
  UISegmentedControl|UINavigationController|presentViewController` en
  `docs/agents/D.md` = 0 resultados → sin evidencia de que ejercite
  esos controles; no se afirma.

### Tabla por funcionalidad

| Funcionalidad | Visible hoy (demo real) | Solo-test-Go | Vía siguiente concreta |
| --- | --- | --- | --- |
| UICollectionView B25 (dispatch, scroll ancestro, pintado) | No: ninguna demo web/IPA con evidencia | Sí: `TestColeccionDispatchB25`, `TestColeccionEnScrollAncestroB25`, `TestPintarColeccionB25` (+condiciones `TestColeccionAnchoEstrechoB25` etc.), B.md:1839-1928 | Demo JSON/Mach-O nueva (frente B) que haga `alloc`/`init`/dataSource vía `_objc_msgSend` y pinte celdas; hasta entonces, sin entrada |
| UICollectionView por secciones B26 | No | Sí: `TestColeccionSecciones*26` (+C1/C2), B.md:1929-2003 | La misma demo anterior con 2 secciones |
| UITextView B28 (básico) + B29 (edición) | No | Sí: `TestTextView*B28/B29` (+multibyte/largo), B.md:2098-2223 | Demo nueva del frente B con `setText:`/`insertText:` sobre UITextView real |
| UITextField B31 (una línea, secure, edición) | No | Sí: `TestTextField*B31`, B.md:2298-2367 (integrado en `main` `6dd20dd`) | Demo nueva del frente B; secure visible exige capturar el framebuffer tras `setText:`+secure |
| UISlider B30 | No | Sí: `TestSlider*B30`, B.md:2231-2296 | Demo nueva del frente B (`setValue:` + gesto) |
| UIStepper B32 | No | Sí: `TestStepper*B32` (+defectos al nacer), B.md:2355-2434; integrado en `main` (`ec85d13`) | Demo nueva del frente B |
| UISegmentedControl B33 | **En curso en otra rama**: ausente en `main` (grep `UISegmentedControl` en `maquina/*.go` = 0; sin entrega B33 en B.md; `main` `ec85d13` dice «B33 en curso») | No (aún) | Al entregar B33, demo nueva del frente B como las demás |
| UIScrollView B13 + pan B27 | No como escenario de control (el toque en `phone-frame`→`motor.tocar/inclinar` existe para el IPA, pero no es el pan de B27) | Sí: `TestScrollViewDispatchB13`, `TestPintarScroll*13`, `TestScrollPan*B27`, B.md:949-1015 y 2011-2090 | Demo nueva del frente B con scroll + gesto pan; o gesto real sobre el IPA si este usara UIScrollView (sin evidencia hoy) |
| Modal B23 (`present/dismissViewController`) | No | Sí: `TestModal*B23`, B.md:1633-1687 | Demo nueva del frente B (presentar VC con una vista y botón) |
| Navegación B24 (`UINavigationController`) | No | Sí: `TestNav*B24` (+modal sobre nav), B.md:1754-1831 | Demo nueva del frente B (push/pop con títulos B19) |
| Persistencia/sandbox (B1–B3, `maquina/sandbox.go`) | No en la web: en js/wasm toda E/S del sandbox falla y queda solo en memoria de sesión (`maquina/sandbox.go:38`); recargar la página pierde los valores | Sí (nativo): tests de sandbox/doble-corrupción B3, B.md:96-297 | Persistencia web real exige backend del host (p. ej. `localStorage` en el engine js) — trabajo de motor, no de demo |
| Backend WebGL2 C2 (prototipo tras `BackendGL`) | Solo en arnés, **sin entrada en la vista principal**: página `scripts/c2-webgl.html` + `cmd/c2escena` servidas desde `build/c2` (puerto 8769, C.md:193-206); en 8772 `/scripts/c2-webgl.html` → 404. En `web/arranque.js` grep `webgl` = 0 y en `cmd/engine/main.go` no hay `BackendWebGL2`: la vista pinta la trama software | Tests nativos en `maquina/gl_backend_webgl_test.go` (C.md:189-192) | Promover la selección C9 al engine/vista (C.md:996: «promoverla en el engine solo…»); hasta entonces el defecto software no cambia |
| Selección de backend por sesión C9 | Solo en arnés (`cmd/c2escena` + ventana IPA C6 vía `scripts/hibrido-ipa.mjs`, C.md:444-478 y 621-656) | Sí: `TestSeleccionSesionAislaEntreEstados` | La misma promoción al engine; opt-in por sesión, defecto software |
| Recompilador (frente A) | Solo instrumento: `docs/agents/A.md` repite «sin enchufar» en todas las entregas; `motor.recompilar()` existe pero `engine-check` lo ejercita como instrumento. La demo «JIT» web corre por el **intérprete** vía `NucleoDemos.cargar` | Tests/instrumento A (`recompilador/*_test.go`) | Enchufe real al bucle de ejecución (gateado por benchmark, D5) — no es una demo nueva |
| Demos AArch64 (a64, a64b, a64c, a64d) + Thumb (thumb-pila) | **Sí**: `web/demos/a64*.json` con `"modo":"aarch64"` ejecutables desde el selector DEMO (no en el home); `a64.json` HTTP 200 (349 B) | Además `engine-check` fases aarch64 en verde | Ninguna: ya visibles; estados del manifiesto V1 correctos |
| Marco «JIT» (`jit-bucle.json`, `jit-thumb.json`) | Existen en `web/demos/` (HTTP vía engine-check) pero **no** en el manifiesto/launcher: son fixtures del instrumento de recompilación | `scripts/engine-check.mjs` (secciones recompilar) | Solo entrarían en el launcher si se decide exponer el instrumento; hoy no |

### Manifiesto (`web/demos.js`) tras V2

- «Galería» y «JIT» afinan `estadoDetalle` con la evidencia anterior
  (la primera deja explícito que no ejercita controles UIKit; la segunda,
  que en la web corre por intérprete y que el recompilador no está
  enchufado). Sin cambio de `estado`.
- Ninguna funcionalidad B reciente tiene demo web ejecutable: **no se
  crean entradas nuevas**. La vía siguiente es una demo nueva del frente
  B (dueño de los modelos) —JSON ARM en el formato de `web/demos/` o
  Mach-O propio generado como `demo_dyld`— que cree el control por
  `_objc_msgSend` como hacen los tests `*B2x/B3x` de `maquina/`, la sirva
  con HTTP 200 verificable y solo entonces entre en el manifiesto.

Verificación V2 (literal, 8772 de este worktree): `demos/frameworks.json`
→ `200 449`; `demos/a64.json` → `200 349`; `demos/jit.json` → `200 333`;
`bin/demo_dyld.bin` → `200 636`; `scripts/c2-webgl.html` → `404` (la
página C2 no se sirve desde la vista). `node --check web/demos.js` limpio.
El `cdp-check` sigue pendiente del orquestador (9222 reservado a D17).

## V3 — Registro de la demo UIKit de B34 en el manifiesto (2026-12-11)

Alineación previa: `git diff main...HEAD --stat -- web/` mostró solo mi
cambio V2 en `web/demos.js` (4+/2−) y `git diff HEAD main -- web/demos.js`
vacío (mi contenido ya vive en `main`); B34 llegó a `main` con
`web/demos/uikit.json` nuevo y `web/sonda.wasm` recompilado. Rama alineada
con `git reset --hard main` (HEAD `e5d936b`).

Registrado en `web/demos.js` (commit `44ce9ca`, diff acotado a la entrada
nueva; las 20 entradas previas intactas): `id: "uikit"`, nombre visible
«UIKit», `bundle: "demo.nucleo.uikit"`, `archivo: "demos/uikit.json"`,
`tipo: "demo"`, icono del sistema existente (`app__icon--galeria` + SVG
32×32 propio en el mismo estilo), `categoria: "Sistema"`,
`arquitectura: "ARMv7"`, `descripcion: "ventana, etiqueta, botón y slider
UIKit"`, `mejora: true`, `enLauncher: true` con `ordenLauncher: 15`, sin
dock.

Evidencia del estado `verificada` (solo motor Go, tal como pide el
encargo): `TestDemoUIKitB34` carga el JSON por el loader y ejecuta por la
misma vía que la web; volcado en `docs/agents/B.md:2604-2617`:
`UIWindow`, `UILabel` «Hola UIKit», `UIButton` «Pulsa», `UISlider` 0/25.
La ruta se sirve HTTP 200 (1931 B): medido por B34 en su 8773
(B.md:2615-2616) y por mí en el 8772 de este worktree. `estadoDetalle`
dice exactamente eso y añade que la interacción en el navegador queda
pendiente del cdp-check conjunto del orquestador tras D17: no se afirma
click-through todavía.

Conteos de botones generados (mismo cálculo que `generarLauncher()`,
evaluando el manifiesto con un shim de `window` en node): antes
home 14 / dock 4 / total 20; después home 15 / dock 4 / total 21. El
dock conserva sus 4 verificados (HUD/Bloc/Tono/Terminal): por eso UIKit
va solo al home.

Corrección del crítico V3 (defecto CONFIRMADO: el botón era decorativo):
el click ahora resuelve por nombre→id→`cargarDemo`: `"UIKit": "uikit"`
añadido a `DEMOS_POR_APP` (`web/arranque.js:689`, junto a las claves
existentes; sin ese mapeo el handler hacía `return` silencioso y el botón
solo marcaba `is-selected`) y `<option value="uikit">` en `#demo-select`
(`web/index.html`, junto a Galería). Nada más de cableado: `app.js` y la
generación del launcher intactos, alias previos sin cambios. El
click-through real en navegador lo prueba el cdp-check conjunto del
orquestador tras D17: sigue sin afirmarse, y `estadoDetalle` no cambia.

Verificación V3 (literal): `node --check web/demos.js` limpio;
`curl …/demos/uikit.json` → `200 1931`; `curl …/demos.js` → `200 18155`
(8772 de este worktree, vivo; no hizo falta relanzarlo).

## V4 — Dibujo de las demos con vistas en el teléfono (2026-12-11)

Síntoma (sonda del orquestador): click en «UIKit» cargaba y ejecutaba la
demo (pasos 140, eventos `_objc_msgSend` reales) pero el teléfono seguía
en el home (`pixeles=0`).

### Mapeo de la vía de dibujo

- **Home del launcher**: HTML estático (`#home-screen`); se ve siempre
  que `#phone-frame` está oculto. No usa el framebuffer.
- **IPA**: `arranque.js` pone `ipaRenderActiva=true` al cargar el IPA;
  tras cada lote, `pintarTrama` (con `pixeles>0`) llama a
  `pintarTramaTelefono()`, que copia `motor.tramaEn()`/`motor.trama()`
  (el `HLE.Framebuffer` GL, servido por `cmd/engine/main.go:279-328`)
  sobre `#phone-frame` y oculta el home.
- **Demo JSON**: `btn-ejecutar`→`motor.ejecutar()`→`aplicarEstado()`→
  `pintarTrama()`, pero la rama de teléfono exigía `ipaRenderActiva`, así
  que para demos nunca se pintaba el canvas. Y en el motor tampoco
  llegaba el raster: la composición de `VistaUI` vive en el gancho
  `consumirInstantaneaVistas` (`maquina/gl_presentar_vistas.go:54-64`),
  que solo corre dentro de `presentarDatos` —es decir, al presentar un
  cuadro GL (`tramaPendiente`) o vía el exportado `PresentarCuadro`—.
  Una demo sin GL nunca marca `tramaPendiente`/`tramaSucia`, luego
  `SincronizarTrama` sale pronto (`maquina/gl.go:993-995`) y nadie compone
  la jerarquía sobre el framebuffer; además `presentarDatos` solo copia a
  `UltimoFramebuffer` si `Pixeles>0` (conteo GL, `gl.go:926`), que en la
  demo vale 0. `RenderizarVistas` solo lo llamaban los tests.

### Arreglo (reutilizando los caminos existentes)

- Binding nuevo `motor.presentarDemo` en `cmd/engine/main.go` (tras
  `tramaEn`, API `NucleoMotor` compatible: solo añade): si no hay
  jerarquía (`Vistas`/`Botones` vacíos) devuelve `{"pixeles":0}` sin
  tocar nada; si la hay, llama al exportado `maq.HLE.PresentarCuadro()`
  (compone con el mismo gancho de la ruta GL sobre `HLE.Framebuffer`
  320×480) y mide el cuadro compuesto (píxeles ≠ `ColorLimpio`, FNV-1a),
  fijando `Pixeles`/`TramaHash` y su espejo `Ultimos*` para que
  `estado()`, `trama()` e `Icono()` sean coherentes.
- `web/arranque.js` (`pintarTrama`, rama no-IPA): tras cada instantánea
  de demo llama a `presentarDemo()`; si devuelve `pixeles>0` pinta el
  teléfono con el camino ya existente (`pintarTramaTelefono`) y actualiza
  el snapshot local; si devuelve 0 (sin jerarquía), restablece el home
  (canvas oculto) para que un cambio de demo no deje el frame anterior.
  La rama IPA (`ipaRenderActiva`) no se toca.
- `web/demos.js`: el `estadoDetalle` de UIKit deja de decir «pendiente»
  y cita la verificación por sonda (abajo). `web/sonda.wasm` reconstruido
  con `bash scripts/build.sh js`.

### Evidencia de navegador (CDP 9222 serializado, vista del worktree en 8772)

Sonda propia (`~/Develop/.tmp/v4probe/probe.mjs`, fuera del repo):
click en `.app[data-app="UIKit"]` → Ejecutar (lote de 2000 pasos; la demo
termina en 140) →

```json
{ "pixeles": 153600, "pasos": 140, "trama": "0BBB94453FB52815",
  "frameOculto": false, "homeOculto": true, "lienzo": [320, 480],
  "px90_156": [255,255,255,255], "px25_156": [23,209,40,255],
  "seleccionada": "UIKit", "bundle": "demo.nucleo.uikit", "errores": [] }
```

Los píxeles de muestra coinciden con los del test Go
(`TestDemoUIKitB34`: `(90,156)=#FFFFFFFF`, pista `(25,156)=#17D128FF`).
Captura: `~/Develop/.tmp/v4-uikit.png` (se ve la ventana con «Hola
UIKit», el botón «Pulsa» y el slider al 25% dentro del teléfono).
No-regresión HUD en la misma sonda (tras recargar): `pixeles=0`,
`frameOculto=true`, `homeOculto=false`, sin errores. Además
`node scripts/cdp-check.mjs http://127.0.0.1:8772/ …` →
`"ok": true, "solape": false, "medidasValidas": true, "errores": []`.
La ruta IPA no se sondeó en navegador (el worktree no tiene
`web/ipa-ref`: en 8772 da 404); su camino no cambia por construcción
(la rama nueva exige `!ipaRenderActiva` y `presentarDemo` sin jerarquía
es no-op), y el gate Go sigue verde.

Gate Go literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test
-count=1 -p 1 ./maquina ./loader` → `ok nucleo/maquina 0.224s`,
`ok nucleo/loader 0.003s`. `node --check web/arranque.js` y
`web/demos.js` limpios. Condición cosmética del crítico V4 (resuelta):
la etiqueta de `#gl-frame` usaba el hash de la instantánea previa a
`presentarDemo` (ceros en el primer frame); ahora tras componer se
refresca `estado.trama_hash_hex`/`trama_hash` releyendo `motor.estado()`
(solo JS, sin tocar Go ni la rama IPA). Re-sonda en 8772: etiqueta
`153600 px · 0BBB94453FB52815` (el hash real del cuadro compuesto),
`pixeles=153600` intactos, `errores=[]`, HUD sin cambios.

## V5 — Toque del puntero sobre el canvas en modo demo (2026-12-11)

### Mapeo pointer→motor en modo demo (antes del arreglo)

- `web/arranque.js` (`#phone-frame`): `pointerdown` exigía
  `ipaRenderActiva` en su primera guarda —en demo el toque se descartaba
  antes de `coordsPuntero`—; `pointermove` igual; `soltar`
  (`pointerup/cancel/blur`) es común pero sin `tocando` previo no hacía
  nada. Los handlers de inclinación (giroscopio) son de la ruta IPA.
- Motor: `motor.tocar` → `EnviarToque` →
  `enviarToqueSelector("touchesEnded:withEvent:")` (`maquina/dyld.go`).
  Dos puertas lo frenaban en la ruta demo JSON: (1) `!UIActiva ||
  VistaObjeto==0` devolvía `nil` en silencio —la vía demo (svc #7) nunca
  fija esos campos; los fija `UIApplicationMain`/`IniciarUIKit` en la
  ruta Mach-O/IPA, y los tests B2x/B3x los fijan a mano—; (2) el chequeo
  `imp==0` («sin touchesEnded en …») cortaba **antes** de la cadena de
  controles (botón, slider, …), y la demo no trae clase GL con IMP.
- Sonda previa al arreglo (CDP, `Input.dispatchMouseEvent` real sobre el
  centro del botón localizado escaneando el canvas x20–179/y80–123):
  `toques` 0→0 y eventos 37→37 tras ambos toques. Con solo el arreglo JS
  el toque llegaba a `motor.tocar` (log «toque demo … -> vista») pero el
  motor seguía sin emitir nada (puerta 1).

### Arreglo

- JS (`web/arranque.js`, `pointerdown`): sin `ipaRenderActiva` y con el
  canvas visible, el toque se entrega a la vista vía `motor.tocar`
  (mismo camino que la ruta IPA) + `aplicarEstado`, sin inclinación ni
  `entrarEnPartida` ni lote extra. La rama IPA queda intacta tras la
  nueva rama demo; `pointermove` sigue exigiendo IPA (el arrastre/
  inclinación de D17 no se toca) y el home no cambia (canvas oculto ⇒
  sin entrega).
- Go (`maquina/dyld.go`, `enviarToqueSelector`): si hay ventana clave
  visible con jerarquía, se promueve `UIActiva=true` y
  `VistaObjeto=Ventana` (la ventana visible es la UI activa a efectos de
  toque, como fijan los tests B2x/B3x a mano); sin ventana visible, el
  descarte/encolado de siempre. Y el chequeo `imp==0` pasa tras la
  cadena de controles: si ninguno consume y la vista no tiene handler,
  el toque se entrega sin handler (default de UIResponder) con
  `ToquesEntregados++` y evento Diag, en vez de error. Ningún test
  fijaba el error «sin touchesEnded» (grep en `*_test.go` vacío). El
  comportamiento con IMP presente es idéntico **solo bajo la
  precondición IPA** (`UIActiva && VistaObjeto!=0` ya fijados por la
  ruta `_UIApplicationMain`): la promoción es incondicional respecto a
  `imp` —con ventana visible + IMP pero sin esos campos fijados, antes
  el toque se descartaba en silencio y ahora se entrega; ese es
  justamente el arreglo—. Regresión fijada en Go por
  `maquina/toque_demo_v5_test.go` (promoción+fallback sin IMP y
  descarte sin ventana visible, por la vía real de la demo).
- El botón «Pulsa» de la demo **no dispara UIControl**: la demo lo crea
  con `buttonWithType:`+`setTitle:forState:` y sin
  `addTarget:action:` (sin target/acción el dispatcher de botón lo salta
  por diseño, `dyld.go:4146`). El tap llega a la ventana, no a una acción.

### Sonda posterior (misma sonda, 8772; coords cliente por la inversa de `coordsPuntero`)

- Antes: `toques=0`, eventos=37, `pixeles=153600`.
- Tap centro del botón «Pulsa» (framebuffer 100,101): `toques=1`,
  eventos=38, nuevo evento `toque UIKit touchesEnded:withEvent: en
  100,101 (sin handler en la vista)`; log JS `toque demo 100,101 ->
  vista`; `pixeles` intactos, sin errores.
- Tap fuera del botón (framebuffer 160,430, fondo de ventana):
  `toques=2`, eventos=39, evento análogo `en 160,430`. El toque despacha
  a la jerarquía en ambos casos; sin handler en ninguno (la demo no
  define IMP ni target/action para esas vistas).
- HUD sin regresión: `pixeles=0`, `toques=0`, canvas oculto y home
  visible (sin canvas no hay entrega posible). Captura:
  `~/Develop/.tmp/v5-uikit-tras-toque.png`. `errores=[]` en toda la sonda.
- Quirk declarado (preexistente, no se toca en V5): `coordsPuntero`
  supone el contenido con relación de aspecto centrada, pero el CSS de
  `#phone-frame` estira el canvas (292×518 CSS vs 320×480 backing); un
  toque exactamente en el centro visual del botón se entrega ~25 px de
  framebuffer por encima de su centro. Es el mismo mapeo que usa la ruta
  IPA (su inclinación es relativa y no se inmuta); corregirlo es trabajo
  aparte sobre el CSS/coords compartidos.

Gate Go literal: `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test
-count=1 -p 1 ./maquina ./loader` → `ok nucleo/maquina 2.026s`,
`ok nucleo/loader 0.003s`; wasm reconstruido con `bash scripts/build.sh
js`. `node --check web/arranque.js` y `web/demos.js` limpios.
`estadoDetalle` de UIKit actualizado solo con la interacción demostrada
arriba.

## V6 — Registro de la segunda demo UIKit de B37 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B37: `maquina/uikit2_demo_b37_test.go`,
`web/demos/uikit2.json`, wasm recompilado); nada de V1–V5 se perdió al
hacer `git reset --hard main` (punta `038c234`).

Registrado con cableado completo por nombre (lección V3):

- `web/demos.js`: entrada nueva `id "uikit2"`, nombre visible «UIKit 2»,
  `bundle "demo.nucleo.uikit2"`, `archivo "demos/uikit2.json"`, `tipo
  demo`, icono del sistema existente (`app__icon--galeria` reutilizada,
  SVG propio picker/alerta en el mismo estilo, sin CSS nuevo),
  `categoria "Sistema"` (la misma que UIKit), `arquitectura "ARMv7"`,
  `descripcion "picker y alerta UIKit"`, `mejora: true`,
  `enLauncher: true` (`ordenLauncher: 16`), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia:
  loader+Ejecutar crea `UIPickerView` 2×3 con selección `[-1 2]` y
  presenta `UIAlertController` «Aviso» con IMPs `0x7600`/`0x7610`
  (`TestDemoUIKit2B37`, `docs/agents/B.md:2766-2771`); ruta HTTP 200
  (3050 B); click-through verificado por sonda propia (abajo).
- `web/arranque.js:719`: `"UIKit 2": "uikit2"` en `DEMOS_POR_APP`, junto
  a `"UIKit": "uikit"` (nunca por bundle: `porId` cae a `DEMOS[0]` ante
  no-match).
- `web/index.html:168`: `<option value="uikit2">UIKit 2 · picker y
  alerta</option>` en `#demo-select`, tras la de UIKit.

Conteos replicando `generarLauncher()` (shim de `window` en node sobre
`web/demos.js`): antes home 15 / dock 4 / total 21; después **home 16 /
dock 4 / total 22**. El dock (HUD/Bloc/Tono/Terminal) no se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v6.mjs`): click en
`.app[data-app="UIKit 2"]` → Ejecutar (un lote; la demo termina en 217
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit2`, eventos
`UIAlertController setAlertTitle:/setAlertMessage:/setAlertButtonTitles:/
setAlertButtonActions:` + `presentViewController:` reales, `errores=[]`.
Captura `~/Develop/.tmp/v6-uikit2.png`: se ven el picker (Uno/Dos/Tres ·
Rojo/Verde/Azul, «Azul» seleccionado) y la alerta «Aviso / Elige una
opcion / Cancelar Aceptar» presentadas en el teléfono. El gate conjunto
en destino (8766, `cdp-check` + click «UIKit 2») lo ejecuta el
orquestador al integrar.

Verificación V6 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit2.json` → `200 3050`;
`curl …/demos.js` → `200 19979` (8772 de este worktree); grep de la
clave `"UIKit 2": "uikit2"` y de la opción `value="uikit2"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher.

## V7 — Registro de la tercera demo UIKit de B38 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B38: `maquina/dyld.go`, test B38,
`web/demos/uikit3.json`, wasm); nada de V1–V6 se perdió al hacer
`git reset --hard main` (punta `4a96bec`).

Registrado con el patrón probado de V3/V6 y cableado completo por nombre:

- `web/demos.js`: entrada nueva `id "uikit3"`, nombre visible «UIKit 3»,
  `bundle "demo.nucleo.uikit3"`, `archivo "demos/uikit3.json"`, `tipo
  demo`, icono del sistema existente (`app__icon--galeria` reutilizada,
  SVG propio tabla/scroll sin CSS nuevo), `categoria "Sistema"` (la
  misma que las demos UIKit V3/V6), `arquitectura "ARMv7"`,
  `descripcion "navegación, tabla y scroll UIKit"`, `mejora: true`,
  `enLauncher: true` (`ordenLauncher: 17`, siguiente al de «UIKit 2»),
  sin dock. `estado: "verificada"` con `estadoDetalle` literal a la
  evidencia Go: pila `[raíz, «Segundo»]` con título-top «Segundo» en
  barra, tabla de 2 secciones con selección (1,1) y `offsetY=66` en
  scroll ancestro (`TestDemoUIKit3B38`, `docs/agents/B.md:2842-2847`);
  ruta HTTP 200 (3944 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 3": "uikit3"` en `DEMOS_POR_APP`, junto a
  `"UIKit"`/`"UIKit 2"` (nunca por bundle).
- `web/index.html`: `<option value="uikit3">UIKit 3 · navegación, tabla
  y scroll</option>` en `#demo-select`, tras la de UIKit 2.

Conteos replicando `generarLauncher()` (shim de `window` en node):
antes home 16 / dock 4 / total 22; después **home 17 / dock 4 /
total 23**. El dock (HUD/Bloc/Tono/Terminal) no se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v7.mjs`): click en
`.app[data-app="UIKit 3"]` → Ejecutar (un lote; la demo termina en 328
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit3`, eventos `UIScrollView setContentOffset:` /
`UITableView setSections:` / `selectRow:atIndexPath:…:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v7-uikit3.png`: barra de
navegación y tabla desplazada por el scroll (filas Dos/Tres · Rojo/
Verde/Azul, «Verde» seleccionada = (1,1)) visibles en el teléfono. El
gate conjunto en destino (8766, `cdp-check` + click «UIKit 3») lo
ejecuta el orquestador al integrar.

Verificación V7 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit3.json` → `200 3944`;
`curl …/demos.js` → `200 21386` (8772 de este worktree); grep de la
clave `"UIKit 3": "uikit3"` y de la opción `value="uikit3"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher.

## V8 — Registro de la cuarta demo UIKit de B39 (2026-12-11)

Nota previa de higiene: el worktree traía `docs/BACKLOG.json` modificado
sin commitear (señalado por el crítico V7). Se verificó con
`git diff main -- docs/BACKLOG.json` que solo difiere de `main` en
flips de estado de tareas (B39/V7) y en la entrada V8/B40 ya resuelta en
`main`; no contenía trabajo de V8. Se descartó al alinear con
`git reset --hard main` (punta `687ff26`) y **no** se commiteó ni se
arrastró: el árbol quedó limpio incluido ese fichero.

Registrado con el patrón probado de V3/V6/V7 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit4"`, nombre visible «UIKit 4»,
  `bundle "demo.nucleo.uikit4"`, `archivo "demos/uikit4.json"`, `tipo
  demo`, icono del sistema existente (`app__icon--galeria` reutilizada,
  SVG propio colección/stepper sin CSS nuevo), `categoria "Sistema"`
  (la misma que las demos UIKit de V3/V6/V7), `arquitectura "ARMv7"`,
  `descripcion "colección, stepper y segmento UIKit"`, `mejora: true`,
  `enLauncher: true` (`ordenLauncher: 18`, siguiente al de «UIKit 3»),
  sin dock. `estado: "verificada"` con `estadoDetalle` literal a la
  evidencia Go: colección multi-sección con selección (1,1) fijada por
  mensaje, stepper en 42 y segmented en 2 (`TestDemoUIKit4B39` +
  `TestColeccionSelectItemPorMensajeB39`, `docs/agents/B.md:2890-2897`);
  ruta HTTP 200 (2727 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 4": "uikit4"` en `DEMOS_POR_APP`, junto a
  «UIKit 3» (nunca por bundle).
- `web/index.html`: `<option value="uikit4">UIKit 4 · colección,
  stepper y segmento</option>` en `#demo-select`, tras la de UIKit 3.

Conteos replicando `generarLauncher()` (shim de `window` en node):
antes home 17 / dock 4 / total 23; después **home 18 / dock 4 /
total 24**. El dock (HUD/Bloc/Tono/Terminal) no se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v8.mjs`): click en
`.app[data-app="UIKit 4"]` → Ejecutar (un lote; la demo termina en 211
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit4`, eventos `UICollectionView
selectItemAtIndexPath:…:` / `UIStepper setValue:` / `UISegmentedControl
setSelectedSegmentIndex:` reales, `errores=[]`. Captura
`~/Develop/.tmp/v8-uikit4.png`: rejilla de colección con celda
seleccionada, stepper «- 42 +» y segmented Uno/Dos/Tres con «Tres»
seleccionado, visibles en el teléfono. El gate conjunto en destino
(8766, `cdp-check` + click «UIKit 4») lo ejecuta el orquestador al
integrar.

Verificación V8 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit4.json` → `200 2727`;
`curl …/demos.js` → `200 22765` (8772 de este worktree); grep de la
clave `"UIKit 4": "uikit4"` y de la opción `value="uikit4"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio (descartado
sin commitear, contenido ya en `main`).

## V9 — Registro de la quinta demo UIKit de B40 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B40: test + `web/demos/uikit5.json`); nada de
V1–V8 se perdió al hacer `git reset --hard main` (punta `48a54c5`), y
el árbol quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6/V7/V8 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit5"`, nombre visible «UIKit 5»,
  `bundle "demo.nucleo.uikit5"`, `archivo "demos/uikit5.json"`, `tipo
  demo`, icono del sistema existente (`app__icon--galeria` reutilizada,
  SVG propio campo/texto sin CSS nuevo), `categoria "Sistema"` (la
  misma que las demos UIKit de V3/V6/V7/V8), `arquitectura "ARMv7"`,
  `descripcion "campo seguro, texto y switch UIKit"`, `mejora: true`,
  `enLauncher: true` (`ordenLauncher: 19`, siguiente al de «UIKit 4»),
  sin dock. `estado: "verificada"` con `estadoDetalle` literal a la
  evidencia Go: `UITextField` «Secreto» con `secure=true` y modelo
  intacto tras pintar (enmascara sin mutar), `UITextView` «Primera
  linea\nSegunda linea» y `UISwitch` encendido (`TestDemoUIKit5B40`,
  `docs/agents/B.md:2929-2935`); ruta HTTP 200 (1891 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 5": "uikit5"` en `DEMOS_POR_APP`, junto a
  «UIKit 4» (nunca por bundle).
- `web/index.html`: `<option value="uikit5">UIKit 5 · campo, texto y
  switch</option>` en `#demo-select`, tras la de UIKit 4.

Conteos replicando `generarLauncher()` (shim de `window` en node):
antes home 18 / dock 4 / total 24; después **home 19 / dock 4 /
total 25**. El dock (HUD/Bloc/Tono/Terminal) no se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v9.mjs`): click en
`.app[data-app="UIKit 5"]` → Ejecutar (un lote; la demo termina en 137
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit5`, eventos `UITextField setText:` +
`setSecureTextEntry:` / `UITextView setText:` / `UISwitch
setOn:animated:` reales, `errores=[]`. Captura
`~/Develop/.tmp/v9-uikit5.png`: campo superior enmascarado con •••, el
textview morado con «Primera linea / Segunda linea» y el switch
encendido visibles en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 5») lo ejecuta el orquestador al integrar.

Verificación V9 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit5.json` → `200 1891`;
`curl …/demos.js` → `200 24171` (8772 de este worktree); grep de la
clave `"UIKit 5": "uikit5"` y de la opción `value="uikit5"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V10 — Registro de la sexta demo UIKit de B41 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B41: test + `web/demos/uikit6.json`); nada de
V1–V9 se perdió al hacer `git reset --hard main` (punta `375722b`), y
el árbol quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6/V7/V8/V9 y cableado completo
por nombre:

- `web/demos.js`: entrada nueva `id "uikit6"`, nombre visible «UIKit 6»,
  `bundle "demo.nucleo.uikit6"`, `archivo "demos/uikit6.json"`, `tipo
  demo`, icono del sistema existente (`app__icon--galeria` reutilizada,
  SVG propio tab bar sin CSS nuevo), `categoria "Sistema"` (la misma
  que las demos UIKit de V3/V6/V7/V8/V9), `arquitectura "ARMv7"`,
  `descripcion "barra de pestañas UIKit"`, `mejora: true`,
  `enLauncher: true` (`ordenLauncher: 20`, siguiente al de «UIKit 5»),
  sin dock. `estado: "verificada"` con `estadoDetalle` literal a la
  evidencia Go: `UITabBar` con items [Inicio Medio Fin], badge «5» en
  Medio y selección fijada por mensaje en Fin (`TestDemoUIKit6B41`,
  `docs/agents/B.md:2966-2970`); ruta HTTP 200 (1887 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 6": "uikit6"` en `DEMOS_POR_APP`, junto a
  «UIKit 5» (nunca por bundle).
- `web/index.html`: `<option value="uikit6">UIKit 6 · barra de
  pestañas</option>` en `#demo-select`, tras la de UIKit 5.

Conteos replicando `generarLauncher()` (shim de `window` en node):
antes home 19 / dock 4 / total 25; después **home 20 / dock 4 /
total 26**. El dock (HUD/Bloc/Tono/Terminal) no se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v10.mjs`): click en
`.app[data-app="UIKit 6"]` → Ejecutar (un lote; la demo termina en 139
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit6`, eventos `UITabBarItem initWithTitle:image:tag:`
×3 / `setBadgeValue:` / `UITabBar setItems:` / `setSelectedItem:`
reales, `errores=[]`. Captura `~/Develop/.tmp/v10-uikit6.png`: tab bar
inferior Inicio/Medio/Fin con badge «5» en Medio y Fin seleccionada,
visible en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 6») lo ejecuta el orquestador al integrar.

Verificación V10 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit6.json` → `200 1887`;
`curl …/demos.js` → `200 25455` (8772 de este worktree); grep de la
clave `"UIKit 6": "uikit6"` y de la opción `value="uikit6"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V11 — Entrada visible al prototipo WebGL2 (C2) desde el centro (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/ cmd/`
vacío (mi contenido ya vive en `main`); `git reset --hard main` a
`8b71585`, árbol limpio incluido `docs/BACKLOG.json`.

### Cómo se sirve hoy la página C2 (mapeado)

- `scripts/servir.py` sirve **exclusivamente `web/`** (sin COOP/COEP no
  hay ruta a `scripts/`): la página del arnés no era alcanzable desde el
  8766/8772 (en V2, `/scripts/c2-webgl.html` → 404). Históricamente se
  sirvió copiando la página + `wasm_exec.js` + el wasm del arnés a un
  `build/c2/` propio en el puerto 8769 (`docs/agents/C.md` C2).
- `scripts/c2-webgl.html` (solo lectura, sin tocar) carga dos hermanos:
  `wasm_exec.js` (ya existe en `web/`) y `c2escena.wasm`
  (`cmd/c2escena`, `js&&wasm`). Sin parámetros corre la **escena
  propia** y publica `window.__C2RESULTS` (comparativa
  software/WebGL2). Con `?ipa=1` descarga además `mm3freeipad.ipa`
  hermano y, con `engine=1` (C11), corre la ventana IPA tipo engine —
  ese fichero no se sirve en este worktree (no hay `web/ipa-ref`), así
  que el enlace de esta tarea abre la escena propia, sin IPA.

### Entrada en la vista principal

- Servible mínimo añadido a `web/` (sin tocar el arnés): copia de
  `scripts/c2-webgl.html` → `web/c2-webgl.html` y el wasm del arnés
  compilado → `web/c2escena.wasm` (mismo precedente que
  `web/sonda.wasm` versionado). Rutas en 8772: `GET /c2-webgl.html` →
  `200 1866`; `GET /c2escena.wasm` → `200 7403722`.
- Sección nueva al final del panel DESARROLLO (`web/index.html`):
  «PROTOTIPO WEBGL2 (ARNÉS C2)» con texto honesto —prototipo opt-in en
  su propia página, la vista principal sigue en **software por
  defecto**, sin afirmar ventaja ni costes de WebGL2 (corrida limpia
  C12 pendiente), modo IPA no servido aquí— y enlace
  `Abrir prototipo WebGL2 (C2)` → `c2-webgl.html` (`target=_blank`).
- Fila nueva en la tabla de compatibilidad del centro (builder en
  `web/arranque.js`): «Backend WebGL2 (prototipo C2/C9) — Prototipo
  opt-in en página de arnés enlazada desde este centro; la vista
  principal sigue en software por defecto; costes C12 pendientes (sin
  afirmar ventaja)». Nada de «backend activo» en la vista principal:
  sigue en software, como declara el texto.

### Evidencia (8772 de este worktree; CDP 9222 serializado, ventana corta)

Sonda propia (`~/Develop/.tmp/v4probe/probe-v11.mjs`): en la vista
principal el enlace existe dentro de `#panel-desarrollo` y la tabla ya
incluye la fila WebGL2; navegando a `/c2-webgl.html` la página abre con
título «C2 — Prototipo WebGL 2 (escena propia)», estado «resultados C2
listos», `webgl2.disponible=true` en `__C2RESULTS` y **`errores=[]`**;
captura `~/Develop/.tmp/v11-c2.png` (resultados de la escena propios en
pantalla). Timeout declarado para `__C2RESULTS`: 90 s (SwiftShader puede
tardar); no hizo falta. No se citan costes de WebGL2 (C12 pendiente, no
ejecutado en esta tarea). `node scripts/cdp-check.mjs
http://127.0.0.1:8772/` → `"ok": true`, `"solape": false`,
`"medidasValidas": true`, `"errores": []` (geometría con el enlace
nuevo). `curl …/index.html` → `200 29947`; `node --check
web/arranque.js` limpio. El gate conjunto en destino (8766) lo ejecuta
el orquestador al integrar.

## V12 — Registro de la séptima demo UIKit de B44 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B42/B44: pan gesture, demo uikit7 y tests);
nada de V1–V11 se perdió al hacer `git reset --hard main` (punta
`884488f`).

Registrado con el patrón probado de V3/V6/V7/V8/V9/V10 y cableado
completo por nombre:

- `web/demos.js`: entrada nueva `id "uikit7"`, nombre visible «UIKit 7»,
  `bundle "demo.nucleo.uikit7"`, `archivo "demos/uikit7.json"`, `tipo
  demo`, icono del sistema existente (`app__icon--galeria` reutilizada,
  SVG propio de gesto pan sin CSS nuevo), `categoria "Sistema"` (la
  misma que las demos UIKit anteriores), `arquitectura "ARMv7"`,
  `descripcion "gesto pan UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 21`, siguiente al de «UIKit 6»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  `UIPanGestureRecognizer` adjunto con began/changed/ended y
  translations (0,0)/(30,20)/(20,40)/(−10,−40) leídas en el callback, y
  ended suelto sin dispatch (`TestDemoUIKit7B44`,
  `docs/agents/B.md:3229-3237`); ruta HTTP 200 (1447 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 7": "uikit7"` en `DEMOS_POR_APP`, junto a
  «UIKit 6» (nunca por bundle).
- `web/index.html`: `<option value="uikit7">UIKit 7 · gesto pan</option>`
  en `#demo-select`, tras la de UIKit 6.

Conteos replicando `generarLauncher()` (shim de `window` en node):
antes home 20 / dock 4 / total 26; después **home 21 / dock 4 /
total 27**. El dock (HUD/Bloc/Tono/Terminal) no se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v12.mjs`): click en
`.app[data-app="UIKit 7"]` → Ejecutar (un lote; la demo termina en 77
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit7`, eventos `UIPanGestureRecognizer alloc` /
`initWithTarget:action:` / `addGestureRecognizer:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v12-uikit7.png`: la vista objetivo
(20,20,280,280) del pan visible en el teléfono. El gate conjunto en
destino (8766, `cdp-check` + click «UIKit 7») lo ejecuta el orquestador
al integrar.

Verificación V12 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit7.json` → `200 1447`;
`curl …/demos.js` → `200 26855` (8772 de este worktree); grep de la
clave `"UIKit 7": "uikit7"` y de la opción `value="uikit7"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V13 — Registro de la octava demo UIKit de B46 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B45/B46: tap gesture, demo uikit8 y tests);
nada de V1–V12 se perdió al hacer `git reset --hard main` (punta tras
la integración B46), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V12 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit8"`, nombre visible «UIKit 8»,
  `bundle "demo.nucleo.uikit8"`, `archivo "demos/uikit8.json"`, `tipo
  demo`, icono del sistema existente (`app__icon--galeria` reutilizada,
  SVG propio de gesto tap sin CSS nuevo), `categoria "Sistema"` (la
  misma que las demos UIKit anteriores), `arquitectura "ARMv7"`,
  `descripcion "gesto tap UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 22`, siguiente al de «UIKit 7»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  `UITapGestureRecognizer` adjunto con tap limpio reconocido (estado 3
  leído en el callback) y arrastre a +35 sin dispatch
  (`TestDemoUIKit8B46`, `docs/agents/B.md:3399-3404`); ruta HTTP 200
  (1421 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 8": "uikit8"` en `DEMOS_POR_APP`, junto a
  «UIKit 7» (nunca por bundle).
- `web/index.html`: `<option value="uikit8">UIKit 8 · gesto tap</option>`
  en `#demo-select`, tras la de UIKit 7.

Conteos replicando `generarLauncher()` (shim de `window` en node):
antes home 21 / dock 4 / total 27; después **home 22 / dock 4 /
total 28**. El dock (HUD/Bloc/Tono/Terminal) no se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v13.mjs`): click en
`.app[data-app="UIKit 8"]` → Ejecutar (un lote; la demo termina en 77
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit8`, eventos `UITapGestureRecognizer alloc` /
`initWithTarget:action:` / `addGestureRecognizer:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v13-uikit8.png`: la vista objetivo
del tap visible en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 8») lo ejecuta el orquestador al integrar.

Verificación V13 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit8.json` → `200 1421`;
`curl …/demos.js` → `200 28155` (8772 de este worktree); grep de la
clave `"UIKit 8": "uikit8"` y de la opción `value="uikit8"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V14 — Registro de la novena demo UIKit de B48 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B47/B48: long-press, demo uikit9 y tests);
nada de V1–V13 se perdió al hacer `git reset --hard main` (punta tras
la integración B48), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V13 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit9"`, nombre visible «UIKit 9»,
  `bundle "demo.nucleo.uikit9"`, `archivo "demos/uikit9.json"`, `tipo
  demo`, icono del sistema existente (`app__icon--galeria` reutilizada,
  SVG propio de pulsación larga sin CSS nuevo), `categoria "Sistema"`
  (la misma que las demos UIKit anteriores), `arquitectura "ARMv7"`,
  `descripcion "pulsación larga UIKit"`, `mejora: true`,
  `enLauncher: true` (`ordenLauncher: 23`, siguiente al de «UIKit 8»),
  sin dock. `estado: "verificada"` con `estadoDetalle` literal a la
  evidencia Go: `UILongPressGestureRecognizer` adjunto con
  began/changed/ended y estados leídos en el callback tras 120≥100
  pasos, y soltado a 40 pasos sin dispatch (`TestDemoUIKit9B48`,
  `docs/agents/B.md:3531-3537`); ruta HTTP 200 (1437 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 9": "uikit9"` en `DEMOS_POR_APP`, junto a
  «UIKit 8» (nunca por bundle).
- `web/index.html`: `<option value="uikit9">UIKit 9 · pulsación
  larga</option>` en `#demo-select`, tras la de UIKit 8.

Conteos replicando `generarLauncher()` (shim de `window` en node):
antes home 22 / dock 4 / total 28; después **home 23 / dock 4 /
total 29**. El dock (HUD/Bloc/Tono/Terminal) no se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v14.mjs`): click en
`.app[data-app="UIKit 9"]` → Ejecutar (un lote; la demo termina en 77
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit9`, eventos `UILongPressGestureRecognizer alloc` /
`initWithTarget:action:` / `addGestureRecognizer:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v14-uikit9.png`: la vista objetivo
de la pulsación larga visible en el teléfono. El gate conjunto en
destino (8766, `cdp-check` + click «UIKit 9») lo ejecuta el orquestador
al integrar.

Verificación V14 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit9.json` → `200 1437`;
`curl …/demos.js` → `200 29521` (8772 de este worktree); grep de la
clave `"UIKit 9": "uikit9"` y de la opción `value="uikit9"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V15 — Registro de la décima demo UIKit de B50 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B49/B50: swipe gesture, demo uikit10 y
tests); nada de V1–V14 se perdió al hacer `git reset --hard main`
(punta tras la integración B50), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V14 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit10"`, nombre visible
  «UIKit 10», `bundle "demo.nucleo.uikit10"`, `archivo
  "demos/uikit10.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de swipe sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "deslizar UIKit"`,
  `mejora: true`, `enLauncher: true` (`ordenLauncher: 24`, siguiente
  al de «UIKit 9»), sin dock. `estado: "verificada"` con
  `estadoDetalle` literal a la evidencia Go:
  `UISwipeGestureRecognizer` adjunto con dirección Right, swipe
  +35/+2 reconocido con estado 3 leído en el callback, y +18 bajo
  umbral sin dispatch ni marca (`TestDemoUIKit10B50`,
  `docs/agents/B.md:3711-3716`); ruta HTTP 200 (1506 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 10": "uikit10"` en `DEMOS_POR_APP`, junto a
  «UIKit 9» (nunca por bundle).
- `web/index.html`: `<option value="uikit10">UIKit 10 · gesto
  swipe</option>` en `#demo-select`, tras la de UIKit 9.

Conteos replicando `generarLauncher()` (shim de `window` en node):
antes home 23 / dock 4 / total 29; después **home 24 / dock 4 /
total 30**. El dock (HUD/Bloc/Tono/Terminal) no se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v15.mjs`): click en
`.app[data-app="UIKit 10"]` → Ejecutar (un lote; la demo termina en 82
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit10`, eventos `UISwipeGestureRecognizer alloc` /
`initWithTarget:action:` / `setDirection:` / `addGestureRecognizer:`
reales, `errores=[]`. Captura `~/Develop/.tmp/v15-uikit10.png`: la
vista objetivo del swipe visible en el teléfono. El gate conjunto en
destino (8766, `cdp-check` + click «UIKit 10») lo ejecuta el orquestador
al integrar.

Verificación V15 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit10.json` → `200 1506`;
`curl …/demos.js` → `200 30834` (8772 de este worktree); grep de la
clave `"UIKit 10": "uikit10"` y de la opción `value="uikit10"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V16 — Registro de la undécima demo UIKit de B52 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B51/B52: progress view, demo uikit11 y
tests); nada de V1–V15 se perdió al hacer `git reset --hard main`
(punta tras la integración B52), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V15 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit11"`, nombre visible
  «UIKit 11», `bundle "demo.nucleo.uikit11"`, `archivo
  "demos/uikit11.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de barra de progreso
  sin CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "barra de
  progreso UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 25`, siguiente al de «UIKit 10»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  `UIProgressView` con progreso 0,37 fijado por la propia demo (bits
  `0x3EBD70A4` leídos por getter) y borde exacto del relleno en x=123
  (`TestDemoUIKit11B52`, `docs/agents/B.md:3828-3833`); ruta HTTP 200
  (1068 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 11": "uikit11"` en `DEMOS_POR_APP`, junto a
  «UIKit 10» (nunca por bundle).
- `web/index.html`: `<option value="uikit11">UIKit 11 · barra de
  progreso</option>` en `#demo-select`, tras la de UIKit 10.

Conteos replicando `generarLauncher()` (shim de `window` en node,
tres definiciones distintas): grid generado = **25 items** (21
enLauncher sin dock + las 4 del dock, que también aparecen duplicadas
en el grid), dock = **4**, lista del manifiesto = **31 entradas**.
Antes de esta entrada: grid 24 (20 sin dock + 4) / dock 4 / lista 30.
El dock (HUD/Bloc/Tono/Terminal) no se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v16.mjs`): click en
`.app[data-app="UIKit 11"]` → Ejecutar (un lote; la demo termina en 65
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit11`, eventos `UIProgressView alloc` /
`initWithFrame:` / `setProgress:animated:` reales, `errores=[]`.
Captura `~/Develop/.tmp/v16-uikit11.png`: barra de progreso con el
relleno al 37% visible en el teléfono. El gate conjunto en destino
(8766, `cdp-check` + click «UIKit 11») lo ejecuta el orquestador al
integrar.

Verificación V16 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit11.json` → `200 1068`;
`curl …/demos.js` → `200 32183` (8772 de este worktree); grep de la
clave `"UIKit 11": "uikit11"` y de la opción `value="uikit11"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V17 — Registro de la duodécima demo UIKit de B54 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B53/B54: activity indicator, demo uikit12 y
tests); nada de V1–V16 se perdió al hacer `git reset --hard main`
(punta tras la integración B54), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V16 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit12"`, nombre visible
  «UIKit 12», `bundle "demo.nucleo.uikit12"`, `archivo
  "demos/uikit12.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de spinner sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "indicador de
  actividad UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 26`, siguiente al de «UIKit 11»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  `UIActivityIndicatorView` arrancado por la propia demo
  (`isAnimating=true` por getter), fase estable sin avanzar pasos y
  cambiante tras +10 pasos (radio superior 159→143)
  (`TestDemoUIKit12B54`, `docs/agents/B.md:3928-3934`); ruta HTTP 200
  (1039 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 12": "uikit12"` en `DEMOS_POR_APP`, junto a
  «UIKit 11» (nunca por bundle).
- `web/index.html`: `<option value="uikit12">UIKit 12 · indicador de
  actividad</option>` en `#demo-select`, tras la de UIKit 11.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en la condición V16): antes grid
generado 25 items (21 sin dock + 4 del dock duplicadas en el grid) /
dock 4 / lista 31; después **grid generado 26 items (22 sin dock + 4
duplicadas) / dock 4 / lista 32**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v17.mjs`): click en
`.app[data-app="UIKit 12"]` → Ejecutar (un lote; la demo termina en 62
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit12`, eventos `UIActivityIndicatorView alloc` /
`initWithFrame:` / `startAnimating` reales, `errores=[]`. Captura
`~/Develop/.tmp/v17-uikit12.png`: el indicador animado visible en el
teléfono. El gate conjunto en destino (8766, `cdp-check` + click
«UIKit 12») lo ejecuta el orquestador al integrar.

Verificación V17 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit12.json` → `200 1039`;
`curl …/demos.js` → `200 33463` (8772 de este worktree); grep de la
clave `"UIKit 12": "uikit12"` y de la opción `value="uikit12"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V18 — Registro de la decimotercera demo UIKit de B55 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B55: escena de recognizers, demo uikit13 y
test); nada de V1–V17 se perdió al hacer `git reset --hard main`
(punta tras la integración B55), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V17 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit13"`, nombre visible
  «UIKit 13», `bundle "demo.nucleo.uikit13"`, `archivo
  "demos/uikit13.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de rejilla 2×2 sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "cuatro gestos
  UIKit"`, `mejora: true`, `enLauncher: true` (`ordenLauncher: 27`,
  siguiente al de «UIKit 12»), sin dock. `estado: "verificada"` con
  `estadoDetalle` literal a la evidencia Go: cuatro recognizers
  (pan/tap/long-press/swipe) en vistas disjuntas despachando solo al
  suyo con la secuencia de marcas exacta `[PAN PAN PAN TAP LP LP
  SWIPE]` y control negativo cruzado (`TestDemoUIKit13B55`,
  `docs/agents/B.md:3967-3994` (secuencia de marcas en 3967-3979; volcado del test en 3983-3994)); ruta HTTP 200 (3154 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 13": "uikit13"` en `DEMOS_POR_APP`, junto a
  «UIKit 12» (nunca por bundle).
- `web/index.html`: `<option value="uikit13">UIKit 13 · cuatro
  gestos</option>` en `#demo-select`, tras la de UIKit 12.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16/V17): antes grid generado 26
items (22 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 32; después **grid generado 27 items (23 sin dock + 4
duplicadas) / dock 4 / lista 33**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v18.mjs`): click en
`.app[data-app="UIKit 13"]` → Ejecutar (un lote; la demo termina en 219
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit13`, eventos de los cuatro recognizers reales
(`UILongPressGestureRecognizer`/`UISwipeGestureRecognizer` con
`initWithTarget:action:` y `addGestureRecognizer:` por vista),
`errores=[]`. Captura `~/Develop/.tmp/v18-uikit13.png`: las cuatro
vistas en rejilla 2×2 visibles en el teléfono. El gate conjunto en
destino (8766, `cdp-check` + click «UIKit 13») lo ejecuta el orquestador
al integrar.

Verificación V18 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit13.json` → `200 3154`;
`curl …/demos.js` → `200 34739` (8772 de este worktree); grep de la
clave `"UIKit 13": "uikit13"` y de la opción `value="uikit13"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V19 — Registro de la decimocuarta demo UIKit de B57 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B56/B57: search bar, demo uikit14 y tests);
nada de V1–V18 se perdió al hacer `git reset --hard main` (punta tras
la integración B57), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V18 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit14"`, nombre visible
  «UIKit 14», `bundle "demo.nucleo.uikit14"`, `archivo
  "demos/uikit14.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de search bar sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "barra de
  búsqueda UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 28`, siguiente al de «UIKit 13»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  `UISearchBar` con placeholder «Buscar» y texto «Hola» fijados por la
  demo, delegate vivo sin disparar al cargar, edición que despacha una
  vez con «Hola!» leído dentro del IMP y `setText:` programático sin
  dispatch (`TestDemoUIKit14B57`, `docs/agents/B.md:4139-4145`); ruta
  HTTP 200 (1552 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 14": "uikit14"` en `DEMOS_POR_APP`, junto a
  «UIKit 13» (nunca por bundle).
- `web/index.html`: `<option value="uikit14">UIKit 14 · barra de
  búsqueda</option>` en `#demo-select`, tras la de UIKit 13.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V18): antes grid generado 27
items (23 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 33; después **grid generado 28 items (24 sin dock + 4
duplicadas) / dock 4 / lista 34**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v19.mjs`): click en
`.app[data-app="UIKit 14"]` → Ejecutar (un lote; la demo termina en 81
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit14`, eventos `UISearchBar alloc` /
`initWithFrame:` / `setDelegate:` / `setPlaceholder:` / `setText:`
reales, `errores=[]`. Captura `~/Develop/.tmp/v19-uikit14.png`: la
search bar con «Hola» visible en el teléfono. El gate conjunto en
destino (8766, `cdp-check` + click «UIKit 14») lo ejecuta el orquestador
al integrar.

Verificación V19 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit14.json` → `200 1552`;
`curl …/demos.js` → `200 36115` (8772 de este worktree); grep de la
clave `"UIKit 14": "uikit14"` y de la opción `value="uikit14"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V20 — Registro de la decimoquinta demo UIKit de B59 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B58/B59: pinch gesture, demo uikit15 y
tests); nada de V1–V19 se perdió al hacer `git reset --hard main`
(punta tras la integración B59), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V19 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit15"`, nombre visible
  «UIKit 15», `bundle "demo.nucleo.uikit15"`, `archivo
  "demos/uikit15.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de pinch sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "pellizco UIKit"`,
  `mejora: true`, `enLauncher: true` (`ordenLauncher: 29`, siguiente al
  de «UIKit 14»), sin dock. `estado: "verificada"` con `estadoDetalle`
  literal a la evidencia Go: `UIPinchGestureRecognizer` adjunto con
  began (scale=1 leído en callback), changed (scale exacto 1,5) y
  ended liberando ambos dedos, un solo dedo sin dispatch
  (`TestDemoUIKit15B59`, `docs/agents/B.md:4267-4273`); ruta HTTP 200
  (1441 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 15": "uikit15"` en `DEMOS_POR_APP`, junto a
  «UIKit 14» (nunca por bundle).
- `web/index.html`: `<option value="uikit15">UIKit 15 · gesto
  pinch</option>` en `#demo-select`, tras la de UIKit 14.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V19): antes grid generado 28
items (24 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 34; después **grid generado 29 items (25 sin dock + 4
duplicadas) / dock 4 / lista 35**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v20.mjs`): click en
`.app[data-app="UIKit 15"]` → Ejecutar (un lote; la demo termina en 77
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit15`, eventos `UIPinchGestureRecognizer alloc` /
`initWithTarget:action:` / `addGestureRecognizer:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v20-uikit15.png`: la vista
objetivo del pinch visible en el teléfono. El gate conjunto en destino
(8766, `cdp-check` + click «UIKit 15») lo ejecuta el orquestador al
integrar.

Verificación V20 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit15.json` → `200 1441`;
`curl …/demos.js` → `200 37444` (8772 de este worktree); grep de la
clave `"UIKit 15": "uikit15"` y de la opción `value="uikit15"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V21 — Registro de la decimosexta demo UIKit de B61 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B60/B61: rotation gesture, demo uikit16 y
tests); nada de V1–V20 se perdió al hacer `git reset --hard main`
(punta tras la integración B61), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V20 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit16"`, nombre visible
  «UIKit 16», `bundle "demo.nucleo.uikit16"`, `archivo
  "demos/uikit16.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de rotación sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "rotación UIKit"`,
  `mejora: true`, `enLauncher: true` (`ordenLauncher: 30`, siguiente al
  de «UIKit 15»), sin dock. `estado: "verificada"` con `estadoDetalle`
  literal a la evidencia Go: `UIRotationGestureRecognizer` adjunto con
  began rotation=0 y changed +π/2 leídos en callback, ended liberando
  ambos dedos, un solo dedo sin dispatch (`TestDemoUIKit16B61`,
  `docs/agents/B.md:4421-4427`); ruta HTTP 200 (1444 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 16": "uikit16"` en `DEMOS_POR_APP`, junto a
  «UIKit 15» (nunca por bundle).
- `web/index.html`: `<option value="uikit16">UIKit 16 · gesto de
  rotación</option>` en `#demo-select`, tras la de UIKit 15.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V20): antes grid generado 29
items (25 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 35; después **grid generado 30 items (26 sin dock + 4
duplicadas) / dock 4 / lista 36**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v21.mjs`): click en
`.app[data-app="UIKit 16"]` → Ejecutar (un lote; la demo termina en 77
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit16`, eventos `UIRotationGestureRecognizer alloc` /
`initWithTarget:action:` / `addGestureRecognizer:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v21-uikit16.png`: la vista
objetivo de la rotación visible en el teléfono. El gate conjunto en
destino (8766, `cdp-check` + click «UIKit 16») lo ejecuta el orquestador
al integrar.

Verificación V21 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit16.json` → `200 1444`;
`curl …/demos.js` → `200 38871` (8772 de este worktree); grep de la
clave `"UIKit 16": "uikit16"` y de la opción `value="uikit16"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V22 — Registro de la decimoséptima demo UIKit de B63 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B62/B63: screen-edge pan, demo uikit17 y
tests); nada de V1–V21 se perdió al hacer `git reset --hard main`
(punta tras la integración B63), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V21 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit17"`, nombre visible
  «UIKit 17», `bundle "demo.nucleo.uikit17"`, `archivo
  "demos/uikit17.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de borde sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "deslizar desde el
  borde UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 31`, siguiente al de «UIKit 16»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  `UIScreenEdgePanGestureRecognizer` (edges=Left) adjunto con began
  dentro de banda y translation (40,20) leída en callback, y began
  fuera de banda sin captura ni dispatch (`TestDemoUIKit17B63`,
  `docs/agents/B.md:4578-4584`); ruta HTTP 200 (1521 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 17": "uikit17"` en `DEMOS_POR_APP`, junto a
  «UIKit 16» (nunca por bundle).
- `web/index.html`: `<option value="uikit17">UIKit 17 · deslizar desde
  el borde</option>` en `#demo-select`, tras la de UIKit 16.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V21): antes grid generado 30
items (26 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 36; después **grid generado 31 items (27 sin dock + 4
duplicadas) / dock 4 / lista 37**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v22.mjs`): click en
`.app[data-app="UIKit 17"]` → Ejecutar (un lote; la demo termina en 82
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit17`, eventos
`UIScreenEdgePanGestureRecognizer alloc` / `initWithTarget:action:` /
`setEdges:` / `addGestureRecognizer:` reales, `errores=[]`. Captura
`~/Develop/.tmp/v22-uikit17.png`: la vista objetivo pegada al borde
izquierdo visible en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 17») lo ejecuta el orquestador al integrar.

Verificación V22 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit17.json` → `200 1521`;
`curl …/demos.js` → `200 40271` (8772 de este worktree); grep de la
clave `"UIKit 17": "uikit17"` y de la opción `value="uikit17"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V23 — Registro de la decimoctava demo UIKit de B65 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B64/B65: press gesture, demo uikit18 y
tests); nada de V1–V22 se perdió al hacer `git reset --hard main`
(punta tras la integración B65), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V22 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit18"`, nombre visible
  «UIKit 18», `bundle "demo.nucleo.uikit18"`, `archivo
  "demos/uikit18.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de presión sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "presión UIKit"`,
  `mejora: true`, `enLauncher: true` (`ordenLauncher: 32`, siguiente al
  de «UIKit 17»), sin dock. `estado: "verificada"` con `estadoDetalle`
  literal a la evidencia Go: `UIPressGestureRecognizer` adjunto con
  began/changed/ended (estados 1/2/3 leídos dentro del IMP), y moved
  +20 que cancela sin ended ni marca nueva (`TestDemoUIKit18B65`,
  `docs/agents/B.md:4734-4740`); ruta HTTP 200 (1441 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 18": "uikit18"` en `DEMOS_POR_APP`, junto a
  «UIKit 17» (nunca por bundle).
- `web/index.html`: `<option value="uikit18">UIKit 18 · gesto de
  presión</option>` en `#demo-select`, tras la de UIKit 17.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V22): antes grid generado 31
items (27 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 37; después **grid generado 32 items (28 sin dock + 4
duplicadas) / dock 4 / lista 38**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v23.mjs`): click en
`.app[data-app="UIKit 18"]` → Ejecutar (un lote; la demo termina en 77
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit18`, eventos `UIPressGestureRecognizer alloc` /
`initWithTarget:action:` / `addGestureRecognizer:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v23-uikit18.png`: la vista
objetivo de la presión visible en el teléfono. El gate conjunto en
destino (8766, `cdp-check` + click «UIKit 18») lo ejecuta el orquestador
al integrar.

Verificación V23 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit18.json` → `200 1441`;
`curl …/demos.js` → `200 41664` (8772 de este worktree); grep de la
clave `"UIKit 18": "uikit18"` y de la opción `value="uikit18"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V24 — Registro de la decimonovena demo UIKit de B67 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B66/B67: page control, demo uikit19 y
tests); nada de V1–V23 se perdió al hacer `git reset --hard main`
(punta tras la integración B67), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V23 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit19"`, nombre visible
  «UIKit 19», `bundle "demo.nucleo.uikit19"`, `archivo
  "demos/uikit19.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de puntos de página sin
  CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "control de
  páginas UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 33`, siguiente al de «UIKit 18»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  `UIPageControl` suscrito a valueChanged antes de fijar 5 páginas/
  página 2 sin disparar al cargar, taps por mitades con currentPage
  3/2 leída dentro del IMP, extremo sin envolver y ended fuera en X sin
  mutación ni dispatch (`TestDemoUIKit19B67`,
  `docs/agents/B.md:4889-4896`); ruta HTTP 200 (1587 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 19": "uikit19"` en `DEMOS_POR_APP`, junto a
  «UIKit 18» (nunca por bundle).
- `web/index.html`: `<option value="uikit19">UIKit 19 · control de
  páginas</option>` en `#demo-select`, tras la de UIKit 18.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V23): antes grid generado 32
items (28 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 38; después **grid generado 33 items (29 sin dock + 4
duplicadas) / dock 4 / lista 39**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v24.mjs`): click en
`.app[data-app="UIKit 19"]` → Ejecutar (un lote; la demo termina en 86
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit19`, eventos `UIPageControl alloc` /
`initWithFrame:` / `addTarget:action:forControlEvents:` /
`setNumberOfPages:` / `setCurrentPage:` reales, `errores=[]`. Captura
`~/Develop/.tmp/v24-uikit19.png`: el page control con 5 puntos y la
página actual marcada visible en el teléfono. El gate conjunto en
destino (8766, `cdp-check` + click «UIKit 19») lo ejecuta el orquestador
al integrar.

Verificación V24 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit19.json` → `200 1587`;
`curl …/demos.js` → `200 43012` (8772 de este worktree); grep de la
clave `"UIKit 19": "uikit19"` y de la opción `value="uikit19"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V25 — Registro de la vigésima demo UIKit de B69 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B68/B69: toolbar, demo uikit20 y tests);
nada de V1–V24 se perdió al hacer `git reset --hard main` (punta tras
la integración B69), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V24 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit20"`, nombre visible
  «UIKit 20», `bundle "demo.nucleo.uikit20"`, `archivo
  "demos/uikit20.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de toolbar sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "barra de
  herramientas UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 34`, siguiente al de «UIKit 19»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  `UIToolbar` con cuatro `UIBarButtonItem` fijados por `setItems:`
  desde la demo, taps en segmentos 0 y 2 con títulos «Uno»/«Tres»
  leídos dentro del IMP, segmento sin acción y fuera del rect sin
  dispatch (`TestDemoUIKit20B69`, `docs/agents/B.md:5057-5064`); ruta
  HTTP 200 (2290 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 20": "uikit20"` en `DEMOS_POR_APP`, junto a
  «UIKit 19» (nunca por bundle).
- `web/index.html`: `<option value="uikit20">UIKit 20 · barra de
  herramientas</option>` en `#demo-select`, tras la de UIKit 19.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V24): antes grid generado 33
items (29 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 39; después **grid generado 34 items (30 sin dock + 4
duplicadas) / dock 4 / lista 40**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v25.mjs`): click en
`.app[data-app="UIKit 20"]` → Ejecutar (un lote; la demo termina en 132
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit20`, eventos `UIBarButtonItem alloc` /
`initWithTitle:action:` ×4 / `UIToolbar setItems:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v25-uikit20.png`: la toolbar con
sus cuatro segmentos Uno/Dos/Tres/Cuatro visible en el teléfono. El
gate conjunto en destino (8766, `cdp-check` + click «UIKit 20») lo
ejecuta el orquestador al integrar.

Verificación V25 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit20.json` → `200 2290`;
`curl …/demos.js` → `200 44317` (8772 de este worktree); grep de la
clave `"UIKit 20": "uikit20"` y de la opción `value="uikit20"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V26 — Registro de la vigesimoprimera demo UIKit de B71 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B70/B71: enabled de recognizers, demo
uikit21 y tests); nada de V1–V25 se perdió al hacer
`git reset --hard main` (punta tras la integración B71), y el árbol
quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V25 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit21"`, nombre visible
  «UIKit 21», `bundle "demo.nucleo.uikit21"`, `archivo
  "demos/uikit21.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de pan deshabilitado
  sin CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "pan
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 35`, siguiente al de «UIKit 20»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  `UIPanGestureRecognizer` creado y deshabilitado con `setEnabled:0`
  desde la demo sin captura ni dispatch, rehabilitado por dispatch con
  translation (0,0)→(40,20) leída dentro del IMP
  (`TestDemoUIKit21B71`, `docs/agents/B.md:5216-5221`); ruta HTTP 200
  (1513 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 21": "uikit21"` en `DEMOS_POR_APP`, junto a
  «UIKit 20» (nunca por bundle).
- `web/index.html`: `<option value="uikit21">UIKit 21 · pan
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 20.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V25): antes grid generado 34
items (30 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 40; después **grid generado 35 items (31 sin dock + 4
duplicadas) / dock 4 / lista 41**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v26.mjs`): click en
`.app[data-app="UIKit 21"]` → Ejecutar (un lote; la demo termina en 82
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit21`, eventos `UIPanGestureRecognizer alloc` /
`initWithTarget:action:` / `addGestureRecognizer:` / `setEnabled:`
reales, `errores=[]`. Captura `~/Develop/.tmp/v26-uikit21.png`: la
vista objetivo del pan visible en el teléfono. El gate conjunto en
destino (8766, `cdp-check` + click «UIKit 21») lo ejecuta el orquestador
al integrar.

Verificación V26 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit21.json` → `200 1513`;
`curl …/demos.js` → `200 45733` (8772 de este worktree); grep de la
clave `"UIKit 21": "uikit21"` y de la opción `value="uikit21"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V27 — Registro de la vigesimosegunda demo UIKit de B73 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B72/B73: recognizer-view, demo uikit22 y
tests); nada de V1–V26 se perdió al hacer `git reset --hard main`
(punta tras la integración B73), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V26 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit22"`, nombre visible
  «UIKit 22», `bundle "demo.nucleo.uikit22"`, `archivo
  "demos/uikit22.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de vista del recognizer
  sin CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "vista del
  recognizer UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 36`, siguiente al de «UIKit 21»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  el IMP lee `[recognizer view]` durante el callback y marca solo si
  coincide con la vista guardada por la demo, el recognizer sin
  adjuntar devuelve view=0 sin dispatch, y el mismatch dentro del IMP
  (view ajeno) no marca (`TestDemoUIKit22B73` +
  `TestDemoUIKit22MismatchB73`, `docs/agents/B.md:5317-5322` y
  `5353-5357`); ruta HTTP 200 (1609 B); click-through verificado por
  sonda propia.
- `web/arranque.js`: `"UIKit 22": "uikit22"` en `DEMOS_POR_APP`, junto a
  «UIKit 21» (nunca por bundle).
- `web/index.html`: `<option value="uikit22">UIKit 22 · vista del
  recognizer</option>` en `#demo-select`, tras la de UIKit 21.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V26): antes grid generado 35
items (31 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 41; después **grid generado 36 items (32 sin dock + 4
duplicadas) / dock 4 / lista 42**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v27.mjs`): click en
`.app[data-app="UIKit 22"]` → Ejecutar (un lote; la demo termina en 93
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit22`, eventos `UIPanGestureRecognizer alloc` /
`initWithTarget:action:` / `addGestureRecognizer:` (adjunto y sin
adjuntar) reales, `errores=[]`. Captura `~/Develop/.tmp/v27-uikit22.png`:
la vista objetivo visible en el teléfono. El gate conjunto en destino
(8766, `cdp-check` + click «UIKit 22») lo ejecuta el orquestador al
integrar.

Verificación V27 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit22.json` → `200 1609`;
`curl …/demos.js` → `200 47260` (8772 de este worktree); grep de la
clave `"UIKit 22": "uikit22"` y de la opción `value="uikit22"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V28 — Registro de la vigesimotercera demo UIKit de B75 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B74/B75: refresh control, demo uikit23 y
tests); nada de V1–V27 se perdió al hacer `git reset --hard main`
(punta tras la integración B75), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V27 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit23"`, nombre visible
  «UIKit 23», `bundle "demo.nucleo.uikit23"`, `archivo
  "demos/uikit23.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de actualización sin
  CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "actualización
  UIKit"`, `mejora: true`, `enLauncher: true` (`ordenLauncher: 37`,
  siguiente al de «UIKit 22»), sin dock. `estado: "verificada"` con
  `estadoDetalle` literal a la evidencia Go: título «Actualizando»
  creado por la demo con `stringWithUTF8String:` y fijado con
  `setAttributedTitle:`, `beginRefreshing` desde la demo con
  `isRefreshing=true` por getter y ciclo end→false/begin→true por
  dispatch con el título invariante (`TestDemoUIKit23B75`,
  `docs/agents/B.md:5455-5459`); ruta HTTP 200 (1282 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 23": "uikit23"` en `DEMOS_POR_APP`, junto a
  «UIKit 22» (nunca por bundle).
- `web/index.html`: `<option value="uikit23">UIKit 23 · actualizar
  </option>` en `#demo-select`, tras la de UIKit 22.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V27): antes grid generado 36
items (32 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 42; después **grid generado 37 items (33 sin dock + 4
duplicadas) / dock 4 / lista 43**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v28.mjs`): click en
`.app[data-app="UIKit 23"]` → Ejecutar (un lote; la demo termina en 75
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit23`, eventos `UIRefreshControl alloc` /
`initWithFrame:` / `NSString stringWithUTF8String:` /
`setAttributedTitle:` / `beginRefreshing` reales, `errores=[]`.
Captura `~/Develop/.tmp/v28-uikit23.png`: el refresh control con el
título «Actualizando» visible en el teléfono. El gate conjunto en
destino (8766, `cdp-check` + click «UIKit 23») lo ejecuta el orquestador
al integrar.

Verificación V28 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit23.json` → `200 1282`;
`curl …/demos.js` → `200 48791` (8772 de este worktree); grep de la
clave `"UIKit 23": "uikit23"` y de la opción `value="uikit23"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V29 — Registro de la vigesimocuarta demo UIKit de B77 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B76/B77: date picker, demo uikit24 y tests);
nada de V1–V28 se perdió al hacer `git reset --hard main` (punta tras
la integración B77), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V28 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit24"`, nombre visible
  «UIKit 24», `bundle "demo.nucleo.uikit24"`, `archivo
  "demos/uikit24.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de calendario sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "selector de
  fecha UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 38`, siguiente al de «UIKit 23»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer `UIDatePicker` fijado por la demo a modo 3/duración 3600 y
  segundo en defectos 0/0 sin ningún setter, leídos por getters, con
  el clamp −5→0 sin contagio al segundo ni al modo
  (`TestDemoUIKit24B77`, `docs/agents/B.md:5548-5552`); ruta HTTP 200
  (1368 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 24": "uikit24"` en `DEMOS_POR_APP`, junto a
  «UIKit 23» (nunca por bundle).
- `web/index.html`: `<option value="uikit24">UIKit 24 · selector de
  fecha</option>` en `#demo-select`, tras la de UIKit 23.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V28): antes grid generado 37
items (33 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 43; después **grid generado 38 items (34 sin dock + 4
duplicadas) / dock 4 / lista 44**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v29.mjs`): click en
`.app[data-app="UIKit 24"]` → Ejecutar (un lote; la demo termina en 98
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit24`, eventos `UIDatePicker alloc` /
`initWithFrame:` / `setDatePickerMode:` / `setCountDownDuration:`
reales, `errores=[]`. Captura `~/Develop/.tmp/v29-uikit24.png`: los dos
date pickers visibles en el teléfono. El gate conjunto en destino
(8766, `cdp-check` + click «UIKit 24») lo ejecuta el orquestador al
integrar.

Verificación V29 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit24.json` → `200 1368`;
`curl …/demos.js` → `200 50183` (8772 de este worktree); grep de la
clave `"UIKit 24": "uikit24"` y de la opción `value="uikit24"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V30 — Registro de la vigesimoquinta demo UIKit de B80 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B78/B80: cancelsTouchesInView, demo uikit25
y tests); nada de V1–V29 se perdió al hacer `git reset --hard main`
(punta tras la integración B80), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V29 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit25"`, nombre visible
  «UIKit 25», `bundle "demo.nucleo.uikit25"`, `archivo
  "demos/uikit25.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de pan sin cancelar
  toques sin CSS nuevo), `categoria "Sistema"` (la misma que las demos
  UIKit anteriores), `arquitectura "ARMv7"`, `descripcion "pan sin
  cancelar toques UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 39`, siguiente al de «UIKit 24»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  pan con `setCancelsTouchesInView:0` desde la demo despacha
  began/changed/ended y la vista propia recibe moved/ended tras el IMP
  en secuencia asertada, con el control true sin entregas
  (`TestDemoUIKit25B80`, verde también en `IOS_EVENT_SCOPES=1`;
  `docs/agents/B.md:5808-5822` y `5873-5883`); ruta HTTP 200 (1765 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 25": "uikit25"` en `DEMOS_POR_APP`, junto a
  «UIKit 24» (nunca por bundle).
- `web/index.html`: `<option value="uikit25">UIKit 25 · pan sin
  cancelar toques</option>` en `#demo-select`, tras la de UIKit 24.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V29): antes grid generado 38
items (34 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 44; después **grid generado 39 items (35 sin dock + 4
duplicadas) / dock 4 / lista 45**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v30.mjs`): click en
`.app[data-app="UIKit 25"]` → Ejecutar (un lote; la demo termina en 82
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit25`, eventos `UIPanGestureRecognizer alloc` /
`initWithTarget:action:` / `addGestureRecognizer:` /
`VistaDemo addGestureRecognizer:` / `setCancelsTouchesInView:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v30-uikit25.png`: la VistaDemo
objetivo visible en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 25») lo ejecuta el orquestador al integrar.

Verificación V30 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit25.json` → `200 1765`;
`curl …/demos.js` → `200 51673` (8772 de este worktree); grep de la
clave `"UIKit 25": "uikit25"` y de la opción `value="uikit25"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V31 — Registro de la vigesimosexta demo UIKit de B82 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B81/B82: stack view, demo uikit26 y tests);
nada de V1–V30 se perdió al hacer `git reset --hard main` (punta tras
la integración B82), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V30 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit26"`, nombre visible
  «UIKit 26», `bundle "demo.nucleo.uikit26"`, `archivo
  "demos/uikit26.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de pila vertical sin
  CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "vista en pila
  UIKit"`, `mejora: true`, `enLauncher: true` (`ordenLauncher: 40`,
  siguiente al de «UIKit 25»), sin dock. `estado: "verificada"` con
  `estadoDetalle` literal a la evidencia Go: stack fijado por la demo
  a eje 0/spacing 10 con tres arranged subviews en orden y frames
  exactos por getter —(20,20,300,100)/(20,130,300,100)/
  (20,240,300,100)— y la cuarta vista no-añadida con su frame intacto
  (10,420,100,40) (`TestDemoUIKit26B82`, `docs/agents/B.md:5993-5997`);
  ruta HTTP 200 (2071 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 26": "uikit26"` en `DEMOS_POR_APP`, junto a
  «UIKit 25» (nunca por bundle).
- `web/index.html`: `<option value="uikit26">UIKit 26 · vista en
  pila</option>` en `#demo-select`, tras la de UIKit 25.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V30): antes grid generado 39
items (35 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 45; después **grid generado 40 items (36 sin dock + 4
duplicadas) / dock 4 / lista 46**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v31.mjs`): click en
`.app[data-app="UIKit 26"]` → Ejecutar (un lote; la demo termina en 182
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit26`, eventos `UIStackView alloc` /
`initWithFrame:` / `setAxis:` / `setSpacing:` /
`addArrangedSubview:` ×3 reales, `errores=[]`. Captura
`~/Develop/.tmp/v31-uikit26.png`: las tres subvistas apiladas con
spacing y la vista control no-añadida visibles en el teléfono. El gate
conjunto en destino (8766, `cdp-check` + click «UIKit 26») lo ejecuta el
orquestador al integrar.

Verificación V31 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit26.json` → `200 2071`;
`curl …/demos.js` → `200 53018` (8772 de este worktree); grep de la
clave `"UIKit 26": "uikit26"` y de la opción `value="uikit26"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V32 — Registro de la vigesimoséptima demo UIKit de B84 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B83/B84: nav bar items, demo uikit27 y
tests); nada de V1–V31 se perdió al hacer `git reset --hard main`
(punta tras la integración B84), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V31 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit27"`, nombre visible
  «UIKit 27», `bundle "demo.nucleo.uikit27"`, `archivo
  "demos/uikit27.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de nav bar sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "barra de
  navegación UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 41`, siguiente al de «UIKit 26»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  items izquierdo/derecho fijados por la demo con
  `setLeft/RightBarButtonItem:` despachando solo en su zona (x=30 solo
  «IZQ», x=310 solo «DER») y centro/cruce sin dispatch
  (`TestDemoUIKit27B84`, `docs/agents/B.md:6158-6162`); ruta HTTP 200
  (1822 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 27": "uikit27"` en `DEMOS_POR_APP`, junto a
  «UIKit 26» (nunca por bundle).
- `web/index.html`: `<option value="uikit27">UIKit 27 · barra de
  navegación</option>` en `#demo-select`, tras la de UIKit 26.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V31): antes grid generado 40
items (36 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 46; después **grid generado 41 items (37 sin dock + 4
duplicadas) / dock 4 / lista 47**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v32.mjs`): click en
`.app[data-app="UIKit 27"]` → Ejecutar (un lote; la demo termina en 98
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit27`, eventos `UINavigationBar alloc` /
`initWithFrame:` / `UIBarButtonItem initWithTitle:action:` ×2 /
`setLeftBarButtonItem:` / `setRightBarButtonItem:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v32-uikit27.png`: la nav bar
visible en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 27») lo ejecuta el orquestador al integrar.

Verificación V32 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit27.json` → `200 1822`;
`curl …/demos.js` → `200 54304` (8772 de este worktree); grep de la
clave `"UIKit 27": "uikit27"` y de la opción `value="uikit27"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V33 — Registro de la vigesimoctava demo UIKit de B86 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B85/B86: tab bar controller, demo uikit28 y
tests); nada de V1–V32 se perdió al hacer `git reset --hard main`
(punta tras la integración B86), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V32 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit28"`, nombre visible
  «UIKit 28», `bundle "demo.nucleo.uikit28"`, `archivo
  "demos/uikit28.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de tab bar inferior
  sin CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "controlador de
  pestañas UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 42`, siguiente al de «UIKit 27»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  controller con 2 VCs fijados por la demo e índice 1 leídos por
  getters, tap en segmento 0 cambiando solo a 0 y re-tap sin cambio
  (`TestDemoUIKit28B86`, `docs/agents/B.md:6332-6336`); ruta HTTP 200
  (1239 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 28": "uikit28"` en `DEMOS_POR_APP`, junto a
  «UIKit 27» (nunca por bundle).
- `web/index.html`: `<option value="uikit28">UIKit 28 · controlador de
  pestañas</option>` en `#demo-select`, tras la de UIKit 27.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V32): antes grid generado 41
items (37 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 47; después **grid generado 42 items (38 sin dock + 4
duplicadas) / dock 4 / lista 48**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v33.mjs`): click en
`.app[data-app="UIKit 28"]` → Ejecutar (un lote; la demo termina en 71
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit28`, eventos `UITabBarController alloc` /
`setViewControllers:` / `setSelectedIndex:` reales, `errores=[]`.
Captura `~/Develop/.tmp/v33-uikit28.png`: la tab bar inferior con dos
segmentos y el índice 1 seleccionado visibles en el teléfono. El gate
conjunto en destino (8766, `cdp-check` + click «UIKit 28») lo ejecuta el
orquestador al integrar.

Verificación V33 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit28.json` → `200 1239`;
`curl …/demos.js` → `200 55606` (8772 de este worktree); grep de la
clave `"UIKit 28": "uikit28"` y de la opción `value="uikit28"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V34 — Registro de la vigesimonovena demo UIKit de B88 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B87/B88: tap cancela toques, demo uikit29 y
tests); nada de V1–V33 se perdió al hacer `git reset --hard main`
(punta tras la integración B88), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V33 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit29"`, nombre visible
  «UIKit 29», `bundle "demo.nucleo.uikit29"`, `archivo
  "demos/uikit29.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de tap sin cancelar
  toques sin CSS nuevo), `categoria "Sistema"` (la misma que las demos
  UIKit anteriores), `arquitectura "ARMv7"`, `descripcion "tap sin
  cancelar toques UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 43`, siguiente al de «UIKit 28»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  tap con `setCancelsTouchesInView:0` desde la demo despacha recognized
  una vez y la vista propia recibe moved/ended tras el IMP en secuencia
  asertada, con el control true solo «TAP» (`TestDemoUIKit29B88`,
  `docs/agents/B.md:6521-6526`); ruta HTTP 200 (1695 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 29": "uikit29"` en `DEMOS_POR_APP`, junto a
  «UIKit 28» (nunca por bundle).
- `web/index.html`: `<option value="uikit29">UIKit 29 · tap sin
  cancelar toques</option>` en `#demo-select`, tras la de UIKit 28.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V33): antes grid generado 42
items (38 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 48; después **grid generado 43 items (39 sin dock + 4
duplicadas) / dock 4 / lista 49**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v34.mjs`): click en
`.app[data-app="UIKit 29"]` → Ejecutar (un lote; la demo termina en 82
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit29`, eventos `UITapGestureRecognizer alloc` /
`initWithTarget:action:` / `addGestureRecognizer:` /
`VistaDemo addGestureRecognizer:` / `setCancelsTouchesInView:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v34-uikit29.png`: la VistaDemo
objetivo visible en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 29») lo ejecuta el orquestador al integrar.

Verificación V34 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit29.json` → `200 1695`;
`curl …/demos.js` → `200 56960` (8772 de este worktree); grep de la
clave `"UIKit 29": "uikit29"` y de la opción `value="uikit29"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V35 — Registro de la trigésima demo UIKit de B90 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B89/B90: item deshabilitado, demo uikit30 y
tests); nada de V1–V34 se perdió al hacer `git reset --hard main`
(punta tras la integración B90), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V34 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit30"`, nombre visible
  «UIKit 30», `bundle "demo.nucleo.uikit30"`, `archivo
  "demos/uikit30.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de item deshabilitado
  sin CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "item
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 44`, siguiente al de «UIKit 29»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer item deshabilitado por la demo con `setEnabled:0` sin captura
  ni marca y habilitado «DOS» exactamente una vez con su title «Dos»
  asertado dentro del IMP (`TestDemoUIKit30B90`,
  `docs/agents/B.md:6660-6664` y `6693-6697`); ruta HTTP 200 (1921 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 30": "uikit30"` en `DEMOS_POR_APP`, junto a
  «UIKit 29» (nunca por bundle).
- `web/index.html`: `<option value="uikit30">UIKit 30 · item
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 29.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V34): antes grid generado 43
items (39 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 49; después **grid generado 44 items (40 sin dock + 4
duplicadas) / dock 4 / lista 50**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v35.mjs`): click en
`.app[data-app="UIKit 30"]` → Ejecutar (un lote; la demo termina en 108
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit30`, eventos `UIToolbar alloc` /
`initWithFrame:` / `UIBarButtonItem initWithTitle:action:` ×2 /
`UIToolbar setItems:` / `setEnabled:` reales, `errores=[]`. Captura
`~/Develop/.tmp/v35-uikit30.png`: la toolbar con «Uno» deshabilitado y
«Dos» visible en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 30») lo ejecuta el orquestador al integrar.

Verificación V35 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit30.json` → `200 1921`;
`curl …/demos.js` → `200 58335` (8772 de este worktree); grep de la
clave `"UIKit 30": "uikit30"` y de la opción `value="uikit30"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V36 — Registro de la trigesimoprimera demo UIKit de B92 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B91/B92: botón deshabilitado, demo uikit31 y
tests); nada de V1–V35 se perdió al hacer `git reset --hard main`
(punta tras la integración B92), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V35 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit31"`, nombre visible
  «UIKit 31», `bundle "demo.nucleo.uikit31"`, `archivo
  "demos/uikit31.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de botón deshabilitado
  sin CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "botón
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 45`, siguiente al de «UIKit 30»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer botón deshabilitado por la demo con `setEnabled:0` sin captura
  ni marca y habilitado «DOS» exactamente una vez con delta de
  `EventosBucle` asertado (1) (`TestDemoUIKit31B92`,
  `docs/agents/B.md:6832-6836`); ruta HTTP 200 (1735 B);
  click-through verificado por sonda propia. Nota: el volcado B92
  aserta el delta del habilitado, no un title leído dentro del IMP
  (eso era el patrón de B90); el detalle no lo afirma.
- `web/arranque.js`: `"UIKit 31": "uikit31"` en `DEMOS_POR_APP`, junto a
  «UIKit 30» (nunca por bundle).
- `web/index.html`: `<option value="uikit31">UIKit 31 · botón
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 30.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V35): antes grid generado 44
items (40 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 50; después **grid generado 45 items (41 sin dock + 4
duplicadas) / dock 4 / lista 51**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v36.mjs`): click en
`.app[data-app="UIKit 31"]` → Ejecutar (un lote; la demo termina en 115
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit31`, eventos `UIButton buttonWithType:` /
`initWithFrame:` / `addTarget:action:forControlEvents:` ×2 /
`setEnabled:` reales, `errores=[]`. Captura
`~/Develop/.tmp/v36-uikit31.png`: los dos botones (deshabilitado y
habilitado) visibles en el teléfono. El gate conjunto en destino
(8766, `cdp-check` + click «UIKit 31») lo ejecuta el orquestador al
integrar.

Verificación V36 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit31.json` → `200 1735`;
`curl …/demos.js` → `200 59663` (8772 de este worktree); grep de la
clave `"UIKit 31": "uikit31"` y de la opción `value="uikit31"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V37 — Registro de la trigesimosegunda demo UIKit de B94 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B93/B94: switch deshabilitado, demo uikit32
y tests); nada de V1–V36 se perdió al hacer `git reset --hard main`
(punta tras la integración B94), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V36 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit32"`, nombre visible
  «UIKit 32», `bundle "demo.nucleo.uikit32"`, `archivo
  "demos/uikit32.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de switch sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "switch
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 46`, siguiente al de «UIKit 31»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer switch deshabilitado por la demo con `setEnabled:0` sin toggle
  ni marca; habilitado togglea una vez con delta asertado
  (`TestDemoUIKit32B94`, `docs/agents/B.md:6946-6950`); ruta HTTP 200
  (1703 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 32": "uikit32"` en `DEMOS_POR_APP`, junto a
  «UIKit 31» (nunca por bundle).
- `web/index.html`: `<option value="uikit32">UIKit 32 · switch
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 31.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V36): antes grid generado 45
items (41 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 51; después **grid generado 46 items (42 sin dock + 4
duplicadas) / dock 4 / lista 52**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v37.mjs`): click en
`.app[data-app="UIKit 32"]` → Ejecutar (un lote; la demo termina en 115
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit32`, eventos `UISwitch alloc` / `initWithFrame:` /
`addTarget:action:forControlEvents:` ×2 / `setEnabled:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v37-uikit32.png`: los dos switches
visibles en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 32») lo ejecuta el orquestador al integrar.

Verificación V37 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit32.json` → `200 1703`;
`curl …/demos.js` → `200 60974` (8772 de este worktree); grep de la
clave `"UIKit 32": "uikit32"` y de la opción `value="uikit32"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V38 — Registro de la trigesimotercera demo UIKit de B96 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B95/B96: slider deshabilitado, demo uikit33
y tests); nada de V1–V37 se perdió al hacer `git reset --hard main`
(punta tras la integración B96), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V37 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit33"`, nombre visible
  «UIKit 33», `bundle "demo.nucleo.uikit33"`, `archivo
  "demos/uikit33.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de slider sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "slider
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 47`, siguiente al de «UIKit 32»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer slider deshabilitado por la demo con `setEnabled:0` sin cambio
  de valor ni marca; habilitado cambia a 75 con «DOS» exactamente una
  vez y delta total del gesto == 1 (`TestDemoUIKit33B96`,
  `docs/agents/B.md:7061-7065`); ruta HTTP 200 (1949 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 33": "uikit33"` en `DEMOS_POR_APP`, junto a
  «UIKit 32» (nunca por bundle).
- `web/index.html`: `<option value="uikit33">UIKit 33 · slider
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 32.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V37): antes grid generado 46
items (42 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 52; después **grid generado 47 items (43 sin dock + 4
duplicadas) / dock 4 / lista 53**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v38.mjs`): click en
`.app[data-app="UIKit 33"]` → Ejecutar (un lote; la demo termina en 139
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit33`, eventos `UISlider alloc` / `initWithFrame:` /
`setMaximumValue:` / `setValue:` / `setEnabled:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v38-uikit33.png`: los dos sliders
visibles en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 33») lo ejecuta el orquestador al integrar.

Verificación V38 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit33.json` → `200 1949`;
`curl …/demos.js` → `200 62380` (8772 de este worktree); grep de la
clave `"UIKit 33": "uikit33"` y de la opción `value="uikit33"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V39 — Registro de la trigesimoctava demo UIKit de B98 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B97/B98: stepper deshabilitado, demo
uikit34 y tests); nada de V1–V38 se perdió al hacer
`git reset --hard main` (punta tras la integración B98), y el árbol
quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V38 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit34"`, nombre visible
  «UIKit 34», `bundle "demo.nucleo.uikit34"`, `archivo
  "demos/uikit34.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de stepper sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "stepper
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 48`, siguiente al de «UIKit 33»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer stepper deshabilitado por la demo con `setEnabled:0` sin
  captura ni cambio en ninguna mitad; habilitado incrementa a 51 con
  «DOS» exactamente una vez y delta asertado, con captura y valor
  asertados por mitad (`TestDemoUIKit34B98`,
  `docs/agents/B.md:7243-7247`); ruta HTTP 200 (1820 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 34": "uikit34"` en `DEMOS_POR_APP`, junto a
  «UIKit 33» (nunca por bundle).
- `web/index.html`: `<option value="uikit34">UIKit 34 · stepper
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 33.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V38): antes grid generado 47
items (43 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 53; después **grid generado 48 items (44 sin dock + 4
duplicadas) / dock 4 / lista 54**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v39.mjs`): click en
`.app[data-app="UIKit 34"]` → Ejecutar (un lote; la demo termina en 127
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit34`, eventos `UIStepper initWithFrame:` /
`addTarget:action:forControlEvents:` / `setValue:` ×2 /
`setEnabled:` reales, `errores=[]`. Captura
`~/Develop/.tmp/v39-uikit34.png`: los dos steppers (− 50 +) visibles en
el teléfono. El gate conjunto en destino (8766, `cdp-check` + click
«UIKit 34») lo ejecuta el orquestador al integrar.

Verificación V39 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit34.json` → `200 1820`;
`curl …/demos.js` → `200 63824` (8772 de este worktree); grep de la
clave `"UIKit 34": "uikit34"` y de la opción `value="uikit34"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V40 — Registro de la trigesimoquinta demo UIKit de B100 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B99/B100: segmentado deshabilitado, demo
uikit35 y tests); nada de V1–V39 se perdió al hacer
`git reset --hard main` (punta tras la integración B100), y el árbol
quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V39 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit35"`, nombre visible
  «UIKit 35», `bundle "demo.nucleo.uikit35"`, `archivo
  "demos/uikit35.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de segmentado sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "segmentado
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 49`, siguiente al de «UIKit 34»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer segmentado deshabilitado por la demo con `setEnabled:0` sin
  cambio de índice ni marca; habilitado selecciona el segmento 1 con
  «DOS» exactamente una vez y delta asertado (`TestDemoUIKit35B100`,
  `docs/agents/B.md:7369-7373`); ruta HTTP 200 (2586 B);
  click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 35": "uikit35"` en `DEMOS_POR_APP`, junto a
  «UIKit 34» (nunca por bundle).
- `web/index.html`: `<option value="uikit35">UIKit 35 · segmentado
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 34.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V39): antes grid generado 48
items (44 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 54; después **grid generado 49 items (45 sin dock + 4
duplicadas) / dock 4 / lista 55**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v40.mjs`): click en
`.app[data-app="UIKit 35"]` → Ejecutar (un lote; la demo termina en 193
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit35`, eventos `UISegmentedControl alloc` /
`initWithFrame:` / `setSegmentTitles:` /
`addTarget:action:forControlEvents:` / `setSelectedSegmentIndex:` /
`setEnabled:` reales, `errores=[]`. Captura
`~/Develop/.tmp/v40-uikit35.png`: los dos segmentados Uno/Dos visibles
en el teléfono. El gate conjunto en destino (8766, `cdp-check` + click
«UIKit 35») lo ejecuta el orquestador al integrar.

Verificación V40 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit35.json` → `200 2586`;
`curl …/demos.js` → `200 65181` (8772 de este worktree); grep de la
clave `"UIKit 35": "uikit35"` y de la opción `value="uikit35"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V41 — Registro de la trigesimosexta demo UIKit de B102 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B101/B102: page control deshabilitado, demo
uikit36 y tests); nada de V1–V40 se perdió al hacer
`git reset --hard main` (punta tras la integración B102), y el árbol
quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V40 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit36"`, nombre visible
  «UIKit 36», `bundle "demo.nucleo.uikit36"`, `archivo
  "demos/uikit36.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de puntos de página
  sin CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "páginas
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 50`, siguiente al de «UIKit 35»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer page control deshabilitado por la demo con `setEnabled:0` sin
  captura ni cambio en ninguna mitad (getter de página inalterado
  antes/después y también intermedio); habilitado incrementa
  exactamente a 3 con «DOS» exactamente una vez y delta asertado
  (`TestDemoUIKit36B102`, `docs/agents/B.md:7499-7503`); ruta HTTP 200
  (1968 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 36": "uikit36"` en `DEMOS_POR_APP`, junto a
  «UIKit 35» (nunca por bundle).
- `web/index.html`: `<option value="uikit36">UIKit 36 · páginas
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 35.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V40): antes grid generado 49
items (45 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 55; después **grid generado 50 items (46 sin dock + 4
duplicadas) / dock 4 / lista 56**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v41.mjs`): click en
`.app[data-app="UIKit 36"]` → Ejecutar (un lote; la demo termina en 139
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit36`, eventos `UIPageControl alloc` /
`initWithFrame:` / `setNumberOfPages:` / `setCurrentPage:` /
`addTarget:action:forControlEvents:` / `setEnabled:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v41-uikit36.png`: los dos page
controls visibles en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 36») lo ejecuta el orquestador al integrar.

Verificación V41 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit36.json` → `200 1968`;
`curl …/demos.js` → `200 66707` (8772 de este worktree); grep de la
clave `"UIKit 36": "uikit36"` y de la opción `value="uikit36"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V42 — Registro de la trigesimoseptima demo UIKit de B104 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B103–B105: search bar deshabilitada, demo
uikit37, picker y sonda); nada de V1–V41 se perdió al hacer
`git reset --hard main` (punta tras la integración B105), y el árbol
quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V41 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit37"`, nombre visible
  «UIKit 37», `bundle "demo.nucleo.uikit37"`, `archivo
  "demos/uikit37.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de buscador sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "buscador
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 51`, siguiente al de «UIKit 36»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primera search bar deshabilitada por la demo con `setEnabled:0` sin
  cambio de texto ni marca (getter inalterado tras tap+edición);
  habilitada edita a «Hola!» con su marca exactamente una vez y delta
  asertado (`TestDemoUIKit37B104`, `docs/agents/B.md:7628-7632`);
  ruta HTTP 200 (2084 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 37": "uikit37"` en `DEMOS_POR_APP`, junto a
  «UIKit 36» (nunca por bundle).
- `web/index.html`: `<option value="uikit37">UIKit 37 · buscador
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 36.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V41): antes grid generado 50
items (46 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 56; después **grid generado 51 items (47 sin dock + 4
duplicadas) / dock 4 / lista 57**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v42.mjs`): click en
`.app[data-app="UIKit 37"]` → Ejecutar (un lote; la demo termina en 139
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit37`, eventos `UISearchBar alloc` /
`initWithFrame:` / `setText:` ×2 / `setDelegate:` ×2 / `setEnabled:`
reales, `errores=[]`. Captura `~/Develop/.tmp/v42-uikit37.png`: las dos
search bars visibles en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 37») lo ejecuta el orquestador al integrar.

Verificación V42 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit37.json` → `200 2084`;
`curl …/demos.js` → `200 68143` (8772 de este worktree); grep de la
clave `"UIKit 37": "uikit37"` y de la opción `value="uikit37"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V43 — Registro de la trigesimooctava demo UIKit de B106 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B106: picker deshabilitado, demo uikit38 y
sonda); nada de V1–V42 se perdió al hacer `git reset --hard main`
(punta tras la integración B106), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V42 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit38"`, nombre visible
  «UIKit 38», `bundle "demo.nucleo.uikit38"`, `archivo
  "demos/uikit38.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de ruedas de picker
  sin CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "selector
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 52`, siguiente al de «UIKit 37»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer picker deshabilitado por la demo con `setEnabled:0` sin
  cambio de selección ni marca en ambas componentes (getter inalterado
  antes/después e intermedio); habilitado selecciona fila1/comp1 con
  su marca exactamente una vez y delta asertado
  (`TestDemoUIKit38B106`, `docs/agents/B.md:7774-7778`); ruta HTTP 200
  (3912 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 38": "uikit38"` en `DEMOS_POR_APP`, junto a
  «UIKit 37» (nunca por bundle).
- `web/index.html`: `<option value="uikit38">UIKit 38 · selector
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 37.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V42): antes grid generado 51
items (47 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 57; después **grid generado 52 items (48 sin dock + 4
duplicadas) / dock 4 / lista 58**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v43.mjs`): click en
`.app[data-app="UIKit 38"]` → Ejecutar (un lote; la demo termina en 339
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit38`, eventos `UIPickerView alloc` /
`initWithFrame:` / `setComponentTitles:` /
`selectRow:inComponent:animated:` ×2 / `setDelegate:` ×2 /
`setEnabled:` reales, `errores=[]`. Captura
`~/Develop/.tmp/v43-uikit38.png`: los dos pickers visibles en el
teléfono. Nota de entorno literal: la primera corrida murió al
escribir la captura con `ENOSPC: no space left on device, write`
(`/data` al 100 %); se re-lanzó imprimiendo la lectura antes de la
captura, y la segunda escritura sí cupo. El gate conjunto en destino
(8766, `cdp-check` + click «UIKit 38») lo ejecuta el orquestador al
integrar.

Verificación V43 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit38.json` → `200 3912`;
`curl …/demos.js` → `200 69574` (8772 de este worktree); grep de la
clave `"UIKit 38": "uikit38"` y de la opción `value="uikit38"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V44 — Registro de la trigesimonovena demo UIKit de B108 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B107/B108: campo deshabilitado, demo
uikit39 y sonda); nada de V1–V43 se perdió al hacer
`git reset --hard main` (punta tras la integración B108), y el árbol
quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V43 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit39"`, nombre visible
  «UIKit 39», `bundle "demo.nucleo.uikit39"`, `archivo
  "demos/uikit39.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de campo de texto sin
  CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "campo
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 53`, siguiente al de «UIKit 38»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer campo deshabilitado por la demo con `setEnabled:0` sin
  cambio de texto tras tap/insert/delete (getter inalterado tras cada
  operación); habilitado edita a «Hola!» y vuelve a «Hola» una vez
  por operación (`TestDemoUIKit39B108`, `docs/agents/B.md:7910-7914`);
  ruta HTTP 200 (1567 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 39": "uikit39"` en `DEMOS_POR_APP`, junto a
  «UIKit 38» (nunca por bundle).
- `web/index.html`: `<option value="uikit39">UIKit 39 · campo
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 38.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V43): antes grid generado 52
items (48 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 58; después **grid generado 53 items (49 sin dock + 4
duplicadas) / dock 4 / lista 59**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v44.mjs`): click en
`.app[data-app="UIKit 39"]` → Ejecutar (un lote; la demo termina en 117
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit39`, eventos `UITextField alloc` /
`initWithFrame:` / `setText:` ×2 / `setEnabled:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v44-uikit39.png`: los dos campos
con «Hola» visibles en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 39») lo ejecuta el orquestador al integrar.

Verificación V44 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit39.json` → `200 1567`;
`curl …/demos.js` → `200 70958` (8772 de este worktree); grep de la
clave `"UIKit 39": "uikit39"` y de la opción `value="uikit39"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V45 — Registro de la cuadragesima demo UIKit de B110 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B109/B110: vista deshabilitada, demo
uikit40 y sonda); nada de V1–V44 se perdió al hacer
`git reset --hard main` (punta tras la integración B110), y el árbol
quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V44 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit40"`, nombre visible
  «UIKit 40», `bundle "demo.nucleo.uikit40"`, `archivo
  "demos/uikit40.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de área de texto
  multilínea sin CSS nuevo), `categoria "Sistema"` (la misma que las
  demos UIKit anteriores), `arquitectura "ARMv7"`, `descripcion
  "vista deshabilitada UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 54`, siguiente al de «UIKit 39»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primera vista deshabilitada por la demo con `setEnabled:0` sin
  cambio de texto tras tap/insert/delete (getter inalterado tras cada
  operación); habilitada edita a «Hola!» y vuelve a «Hola» una vez
  por operación (`TestDemoUIKit40B110`, `docs/agents/B.md:8059-8063`);
  ruta HTTP 200 (1566 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 40": "uikit40"` en `DEMOS_POR_APP`, junto a
  «UIKit 39» (nunca por bundle).
- `web/index.html`: `<option value="uikit40">UIKit 40 · vista
  deshabilitada</option>` en `#demo-select`, tras la de UIKit 39.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V44): antes grid generado 53
items (49 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 59; después **grid generado 54 items (50 sin dock + 4
duplicadas) / dock 4 / lista 60**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v45.mjs`): click en
`.app[data-app="UIKit 40"]` → Ejecutar (un lote; la demo termina en 117
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit40`, eventos `UITextView alloc` /
`initWithFrame:` / `setText:` ×2 / `setEnabled:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v45-uikit40.png`: las dos vistas
con «Hola» visibles en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 40») lo ejecuta el orquestador al integrar.

Verificación V45 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit40.json` → `200 1566`;
`curl …/demos.js` → `200 72324` (8772 de este worktree); grep de la
clave `"UIKit 40": "uikit40"` y de la opción `value="uikit40"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V46 — Registro de la cuadragesimoprimera demo UIKit de B112 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B111/B112: date picker deshabilitado, demo
uikit41 y sonda); nada de V1–V45 se perdió al hacer
`git reset --hard main` (punta tras la integración B112), y el árbol
quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V45 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit41"`, nombre visible
  «UIKit 41», `bundle "demo.nucleo.uikit41"`, `archivo
  "demos/uikit41.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de reloj sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "fecha
  deshabilitada UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 55`, siguiente al de «UIKit 40»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer date picker deshabilitado por la demo con `setEnabled:0`
  tras fijar 3/3600, sin mutación tras tap/setters (getters
  inalterados 3/3600); habilitado fija 1/60 exactos una vez por
  setter (`TestDemoUIKit41B112`, `docs/agents/B.md:8215-8219`);
  ruta HTTP 200 (1528 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 41": "uikit41"` en `DEMOS_POR_APP`, junto a
  «UIKit 40» (nunca por bundle).
- `web/index.html`: `<option value="uikit41">UIKit 41 · fecha
  deshabilitada</option>` en `#demo-select`, tras la de UIKit 40.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V45): antes grid generado 54
items (50 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 60; después **grid generado 55 items (51 sin dock + 4
duplicadas) / dock 4 / lista 61**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v46.mjs`): click en
`.app[data-app="UIKit 41"]` → Ejecutar (un lote; la demo termina en 115
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit41`, eventos `UIDatePicker alloc` /
`initWithFrame:` / `setDatePickerMode:` ×2 /
`setCountDownDuration:` ×2 / `setEnabled:` reales, `errores=[]`.
Captura `~/Develop/.tmp/v46-uikit41.png`: los dos date pickers visibles
en el teléfono. El gate conjunto en destino (8766, `cdp-check` + click
«UIKit 41») lo ejecuta el orquestador al integrar.

Verificación V46 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit41.json` → `200 1528`;
`curl …/demos.js` → `200 73738` (8772 de este worktree); grep de la
clave `"UIKit 41": "uikit41"` y de la opción `value="uikit41"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V47 — Registro de la cuadragesimosegunda demo UIKit de B114 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B113/B114: refresh deshabilitado, demo
uikit42 y sonda); nada de V1–V46 se perdió al hacer
`git reset --hard main` (punta tras la integración B114), y el árbol
quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V46 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit42"`, nombre visible
  «UIKit 42», `bundle "demo.nucleo.uikit42"`, `archivo
  "demos/uikit42.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de flecha circular
  sin CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "actualizar
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 56`, siguiente al de «UIKit 41»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer refresh deshabilitado por la demo con `setEnabled:0` sin
  inicio tras tap/beginRefreshing (`isRefreshing` inalterado por
  getter); habilitado inicia exactamente true una vez con su título
  intacto (`TestDemoUIKit42B114`, `docs/agents/B.md:8365-8369`);
  ruta HTTP 200 (1610 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 42": "uikit42"` en `DEMOS_POR_APP`, junto a
  «UIKit 41» (nunca por bundle).
- `web/index.html`: `<option value="uikit42">UIKit 42 · actualizar
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 41.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V46): antes grid generado 55
items (51 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 61; después **grid generado 56 items (52 sin dock + 4
duplicadas) / dock 4 / lista 62**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v47.mjs`): click en
`.app[data-app="UIKit 42"]` → Ejecutar (un lote; la demo termina en 117
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit42`, eventos `UIRefreshControl alloc` /
`initWithFrame:` / `setAttributedTitle:` ×2 / `setEnabled:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v47-uikit42.png`: los dos
refresh controls con «Actualizando» visibles en el teléfono. El gate
conjunto en destino (8766, `cdp-check` + click «UIKit 42») lo ejecuta
el orquestador al integrar.

Verificación V47 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit42.json` → `200 1610`;
`curl …/demos.js` → `200 75245` (8772 de este worktree); grep de la
clave `"UIKit 42": "uikit42"` y de la opción `value="uikit42"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V48 — Registro de la cuadragesimotercera demo UIKit de B121 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B115–B121: indicador deshabilitado, demo
uikit43 y sonda); nada de V1–V47 se perdió al hacer
`git reset --hard main` (punta tras la integración B121), y el árbol
quedó limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V47 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit43"`, nombre visible
  «UIKit 43», `bundle "demo.nucleo.uikit43"`, `archivo
  "demos/uikit43.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de spinner sin CSS
  nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "indicador
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 57`, siguiente al de «UIKit 42»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer indicador deshabilitado por la demo con `setEnabled:0` sin
  animación tras tap/inicios (`isAnimating` inalterado por getter tras
  cada intento); habilitado anima exactamente true una vez
  (`TestDemoUIKit43B121`, `docs/agents/B.md:8869-8873`); ruta HTTP 200
  (1387 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 43": "uikit43"` en `DEMOS_POR_APP`, junto a
  «UIKit 42» (nunca por bundle).
- `web/index.html`: `<option value="uikit43">UIKit 43 · indicador
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 42.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V47): antes grid generado 56
items (52 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 62; después **grid generado 57 items (53 sin dock + 4
duplicadas) / dock 4 / lista 63**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v48.mjs`): click en
`.app[data-app="UIKit 43"]` → Ejecutar (un lote; la demo termina en 101
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit43`, eventos `UIActivityIndicatorView alloc` /
`initWithFrame:` / `setHidesWhenStopped:` ×2 / `setEnabled:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v48-uikit43.png`: los dos
indicadores visibles en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 43») lo ejecuta el orquestador al integrar.

Verificación V48 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit43.json` → `200 1387`;
`curl …/demos.js` → `200 76737` (8772 de este worktree); grep de la
clave `"UIKit 43": "uikit43"` y de la opción `value="uikit43"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V49 — Registro de la cuadragesimocuarta demo UIKit de B122 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B122: progress deshabilitado, demo uikit44
y test); nada de V1–V48 se perdió al hacer `git reset --hard main`
(punta tras la integración B122), y el árbol quedó limpio incluido
`docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V48 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit44"`, nombre visible
  «UIKit 44», `bundle "demo.nucleo.uikit44"`, `archivo
  "demos/uikit44.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de barras de progreso
  sin CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "progreso
  deshabilitado UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 58`, siguiente al de «UIKit 43»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  primer progress deshabilitado por la demo con `setEnabled:0` tras
  fijar 0,25, sin mutación tras tap/setters (getter inalterado 0,25);
  habilitado fija 1,0 por clamp y 0,5 exactos una vez
  (`TestDemoUIKit44B122`, `docs/agents/B.md:8932-8936`); ruta HTTP 200
  (1412 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 44": "uikit44"` en `DEMOS_POR_APP`, junto a
  «UIKit 43» (nunca por bundle).
- `web/index.html`: `<option value="uikit44">UIKit 44 · progreso
  deshabilitado</option>` en `#demo-select`, tras la de UIKit 43.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V48): antes grid generado 57
items (53 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 63; después **grid generado 58 items (54 sin dock + 4
duplicadas) / dock 4 / lista 64**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v49.mjs`): click en
`.app[data-app="UIKit 44"]` → Ejecutar (un lote; la demo termina en 105
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit44`, eventos `UIProgressView alloc` /
`initWithFrame:` / `setProgress:animated:` ×2 / `setEnabled:` reales,
`errores=[]`. Captura `~/Develop/.tmp/v49-uikit44.png`: las dos barras
de progreso visibles en el teléfono. El gate conjunto en destino (8766,
`cdp-check` + click «UIKit 44») lo ejecuta el orquestador al integrar.

Verificación V49 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit44.json` → `200 1412`;
`curl …/demos.js` → `200 78333` (8772 de este worktree); grep de la
clave `"UIKit 44": "uikit44"` y de la opción `value="uikit44"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V50 — Registro de la cuadragesimoquinta demo UIKit de B134 (2026-12-11)

Alineación previa: `git diff HEAD main --stat -- web/ maquina/` mostró
solo adiciones de `main` (B123–B134: pull-to-refresh, demo uikit45 y
sonda); nada de V1–V49 se perdió al hacer `git reset --hard main`
(punta tras la integración B134, con A95 encima), y el árbol quedó
limpio incluido `docs/BACKLOG.json`.

Registrado con el patrón probado de V3/V6–V49 y cableado completo por
nombre:

- `web/demos.js`: entrada nueva `id "uikit45"`, nombre visible
  «UIKit 45», `bundle "demo.nucleo.uikit45"`, `archivo
  "demos/uikit45.json"`, `tipo demo`, icono del sistema existente
  (`app__icon--galeria` reutilizada, SVG propio de pull-to-refresh
  sin CSS nuevo), `categoria "Sistema"` (la misma que las demos UIKit
  anteriores), `arquitectura "ARMv7"`, `descripcion "tirar para
  actualizar UIKit"`, `mejora: true`, `enLauncher: true`
  (`ordenLauncher: 59`, siguiente al de «UIKit 44»), sin dock.
  `estado: "verificada"` con `estadoDetalle` literal a la evidencia Go:
  el loader carga demos/uikit45.json y Ejecutar crea un UIScrollView
  con un UIRefreshControl adjunto y el pan desde el tope con dy=40/60
  sin inicio y dy=100 disparando el refresh adjunto exactamente una
  vez, y el mismo pan fuera del tope sin disparo
  (`TestDemoUIKit45B134`, `docs/agents/B.md:9789-9793`); ruta HTTP 200
  (1576 B); click-through verificado por sonda propia.
- `web/arranque.js`: `"UIKit 45": "uikit45"` en `DEMOS_POR_APP`, junto a
  «UIKit 44» (nunca por bundle).
- `web/index.html`: `<option value="uikit45">UIKit 45 · tirar para
  actualizar</option>` en `#demo-select`, tras la de UIKit 44.

Conteos replicando `generarLauncher()` (shim de `window` en node, tres
definiciones distinguidas como en V16–V49): antes grid generado 58
items (54 sin dock + 4 del dock duplicadas en el grid) / dock 4 /
lista 64; después **grid generado 59 items (55 sin dock + 4
duplicadas) / dock 4 / lista 65**. El dock (HUD/Bloc/Tono/Terminal) no
se toca.

Sonda CDP propia (9222 serializado, vista del worktree en 8772; sonda en
`~/Develop/.tmp/v4probe/probe-v50.mjs`): click en
`.app[data-app="UIKit 45"]` → Ejecutar (un lote; la demo termina en 107
pasos) → `pixeles=153600`, teléfono visible con home oculto, selector
sincronizado a `uikit45`, eventos `UIScrollView alloc` /
`initWithFrame:` / `setContentSize:` /
`UIRefreshControl alloc` / `initWithFrame:` /
`UIScrollView addSubview:` / `UIRefreshControl setAttributedTitle:`
reales, `errores=[]`. Captura `~/Develop/.tmp/v50-uikit45.png`: el
scroll con el refresh «Actualizando» adjunto visible en el teléfono.
El gate conjunto en destino (8766, `cdp-check` + click «UIKit 45») lo
ejecuta el orquestador al integrar.

Verificación V50 (literal): `node --check web/demos.js` y
`web/arranque.js` limpios; `curl …/demos/uikit45.json` → `200 1576`;
`curl …/demos.js` → `200 79805` (8772 de este worktree); grep de la
clave `"UIKit 45": "uikit45"` y de la opción `value="uikit45"`: 1 match
cada uno. Sin cambios en entradas previas, API `NucleoDemos`, `app.js`
ni la generación del launcher; `docs/BACKLOG.json` limpio.

## V51 — Bloque de estado real de C14 en el centro de desarrollo (2026-12-21)

Trabajo directo en `main` del repo principal, sin worktree. Alcance:
solo `web/index.html` (panel `#panel-desarrollo`) y este handoff.
`web/arranque.js` no necesitó cambios: el botón opt-in
`#btn-backend-webgl2` y `#backend-webgl2-estado` ya existían (fase 4 de
C14). No se tocaron `docs/BACKLOG.json`, `docs/REGISTRO.md`, `maquina/`,
`cmd/` ni `scripts/`. Sin push.

### Qué se añadió

- Al final de `#panel-desarrollo`, tras el bloque del prototipo WebGL2
  (readback, opt-in), sección nueva `ESTADO REAL DE C14 (MEDICIÓN FIJA ·
  2026-12-21)` con tabla `#desarrollo-c14`, reutilizando las clases del
  centro (`desarrollo-titulo`, `desarrollo-tabla`, `counter-note`;
  `web/styles.css:708-736`). Cuatro filas: base 98,51 % (hash WebGL
  `A8866AC70B02DEBD`), `?blend=1` 98,51 % → **99,90 %** (hash
  `5E4D56E3AC064290`, 3/3 pasadas con el mismo hash), `?cull=1` neutro
  (mismo hash y píxeles que la base) y `?prof=1` → `?prof=1&z=1`
  80,85 % → **99,32 %** (z real en la escena de profundidad, 3/3, hash
  software intacto).
- Nota `counter-note` con el coste medido (mediana software 102,1 ms
  frente a 105,9 de base; WebGL 127,2 frente a 140,7; readback por
  captura 2,6–18,8 ms), «dentro del ruido medido», «sin GPU real
  (SwiftShader), sin ventaja afirmada» y aviso explícito de que son
  cifras **fijas y fechadas**, no dinámicas: el coste en vivo no está
  expuesto («no expuesto todavía») y el backend de la sesión puede
  consultarse con `NucleoMotor.backendWebGL2()` (API ya existente en
  `cmd/engine/main.go:755`, no tocada).
- Corrección mínima de dos frases del bloque WebGL2 que decían «sin
  costes de WebGL2 (corrida limpia pendiente)» y «medición de costes
  pendiente de ventana limpia»: ahora remiten al bloque C14 y conservan
  «sin ventaja». Evita que un mismo panel diga a la vez «pendiente» y
  «medido».

### Procedencia de las cifras

Todas transcritas de `docs/agents/C.md`, sin recálculo ni inventario:
§«C14 — ablación medida» (`C.md:1045-1083`, 98,51 % → 99,90 % y hashes),
§«C14 fase 3 aplicada» (`C.md:1085-1111`), §«C15 aplicada»
(`C.md:1113-1132`, 80,85 % → 99,32 %) y §«C14 — costes medidos en
ventana con load < 2,0 (2026-12-21)» (`C.md:1134-1164`, medianas,
readback y la conclusión literal «no se afirma ventaja» con SwiftShader
sin GPU real).

### Gates literales (todos en verde)

- `node --check web/arranque.js` → (sin salida).
- `curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8766/index.html` → `200 35879` (servidor 8766 vivo; no se mató).
- `curl -s http://127.0.0.1:9222/json/version` → `"Browser": "Chrome/154.0.8037.57"` (CDP 9222 vivo; no hizo falta `bash scripts/lanzar-cdp.sh`).
- `node scripts/cdp-check.mjs` → `"solape": false`, `"areaSolape": 0`, `"medidasValidas": true`, `"errores": []`, `"ok": true`, exit 0; captura `/data/home/Develop/.tmp/ui-tools/cdp-check.png`.
- `node scripts/cdp-web-check.mjs http://127.0.0.1:8766/` → `"ok": true`, `"version": "20451 px · trama 567405AB997D13CF"`, `"pixeles": 20451` (defecto software inalterado).
- `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader` → `ok  	nucleo/maquina	0.694s`, `ok  	nucleo/loader	0.002s`.
- Extra: `curl -s http://127.0.0.1:8766/index.html | grep -o 'id="desarrollo-c14"\|99,90 %\|99,32 %\|no expuesto todavía' | sort | uniq -c` → `1 id="desarrollo-c14"`, `2 99,90 %`, `2 99,32 %`, `5 no expuesto todavía`.

Sin deuda pendiente de esta entrega.

## V52 — Reproducibilidad del build WASM `js/wasm` (2026-12-21)

Trabajo directo en `main` del repo principal, sin worktree, sin push y sin
tocar código Go. Alcance: medir si `./cmd/engine` compilado a `js/wasm` es
byte a byte reproducible y si `web/sonda.wasm` corresponde al código actual.
Por restricción del encargo no se actualizaron `docs/BACKLOG.json` ni
`docs/REGISTRO.md`. HEAD medido: `dbf07818749141207c2ffdb23ab8a0502bc0351d`.

### Medición (comandos literales y hashes)

`df -h /data` → `/dev/vdb 20G 19G 664M 97% /data` al inicio y
`/dev/vdb 20G 19G 552M 98% /data` al final. Sin ENOSPC.

1. Dos builds normales, mismo comando, dos rutas en `~/Develop/.tmp/v52-{a,b}/`:

   ```
   tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=js GOARCH=wasm go build -o /data/home/Develop/.tmp/v52-a/sonda.wasm ./cmd/engine
   tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=js GOARCH=wasm go build -o /data/home/Develop/.tmp/v52-b/sonda.wasm ./cmd/engine
   sha256sum /data/home/Develop/.tmp/v52-a/sonda.wasm /data/home/Develop/.tmp/v52-b/sonda.wasm
   ```

   Salida: `8372ec338fe7e1b523dd0b91ad2bc5ec16e734291f1e4c68cd7ade9b8e401618`
   para ambos. Un tercer build limpio de recheck
   (`.../v52-a/sonda-limpio-recheck.wasm`) repitió el mismo hash.
   **Sí: byte a byte idénticos** en estado limpio.

2. Dos builds con `-trimpath -buildvcs=false` (mismas rutas, sufijo
   `sonda-trim.wasm`):

   ```
   tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false -o /data/home/Develop/.tmp/v52-a/sonda-trim.wasm ./cmd/engine
   tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false -o /data/home/Develop/.tmp/v52-b/sonda-trim.wasm ./cmd/engine
   sha256sum /data/home/Develop/.tmp/v52-a/sonda-trim.wasm /data/home/Develop/.tmp/v52-b/sonda-trim.wasm
   ```

   Salida: `eb11e2e22fcc4623edbf181e6b98c8ed929caff085aa4b0ed8774fca38271903`
   para ambos: idénticos entre sí, **distintos del build normal**.

3. Aislamiento de cada flag en estado limpio: `-buildvcs=false` sin trimpath
   → `8bcc8b320cb8fb16a24b21f6581e6e09f6e29bca8ca7bb8436ec92a3dd8ce70b`;
   `-trimpath` con VCS por defecto →
   `174749865e2a342005f5c8b34553014d37084637d9b40ced4e9a1e4b66804437`;
   ambos juntos → `eb11e2e2…`. `-buildvcs=false` quita el stamp VCS y
   `-trimpath` quita las rutas absolutas del módulo: cada flag aporta su
   parte del cambio de hash.

4. Estado sucio sin tocar el repo versionado: fichero no rastreado
   `v52-sucio.tmp` en la raíz (`git status -sb` → `?? v52-sucio.tmp`),
   eliminado con `rm -f /data/home/Develop/Emular/IOS/v52-sucio.tmp`;
   `git status -sb` volvió a `## main...origin/main [ahead 2429]`.

   ```
   tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=js GOARCH=wasm go build -buildvcs=auto -o /data/home/Develop/.tmp/v52-a/sonda-sucio-auto.wasm ./cmd/engine
   tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=js GOARCH=wasm go build -buildvcs=false -o /data/home/Develop/.tmp/v52-a/sonda-sucio-false.wasm ./cmd/engine
   sha256sum /data/home/Develop/.tmp/v52-a/sonda-sucio-auto.wasm /data/home/Develop/.tmp/v52-a/sonda-sucio-false.wasm
   ```

   Salida: `-buildvcs=auto` →
   `ad66701c018ba3dd1c490db3299feb2ffbaf9f57f3fd22dfe2a94653675de4b9`
   (≠ `8372ec33…` limpio: el stamp pasa a `vcs.modified=true` y cambia el
   binario); `-buildvcs=false` → `8bcc8b32…`, idéntico al `-buildvcs=false`
   limpio medido en el punto 3: **inmune al estado VCS**.

### Comparación con `web/sonda.wasm`

`sha256sum web/sonda.wasm` →
`eb607d339c9be3bb6dfa82962305f411e6bec3c2ee1cf5761ad9b6ad48b27ef8`.
No coincide con el build normal (`8372ec33…`) ni con el de flags
(`eb11e2e2…`): **`web/sonda.wasm` está desactualizado** respecto al código
actual (`maquina/`, `loader/` y otros cambiaron desde el 2026-12-14). No se
sobrescribió en esta tarea. Siguiente vía concreta: reconstruir con
`scripts/build.sh js` y pasar los gates CDP con el servidor 8766 y el
navegador 9222 ya vivos (sin lanzar un segundo servidor ni navegador).

### Decisión sobre `scripts/build.sh`

Se añadieron `-trimpath -buildvcs=false` a la rama `js`
(`scripts/build.sh:18`) porque aportan reproducibilidad real medida: quitan
la variación por VCS sucio (`8bcc8b32…` en ambos estados) y la dependencia
de la ruta absoluta (`17474986…` frente a `8372ec33…`). No cambian el
comportamiento funcional: son metadatos de compilación y rutas de
depuración, con el mismo código fuente y el mismo target. La rama `wasi`
(`scripts/build.sh:23`) no se tocó: no fue medida en V52. `web/sonda.wasm`
no se reconstruye aquí: el script cambia **para el próximo build**.

Gates: `sh -n scripts/build.sh` → sin salida; `git status -sb` →
`## main...origin/main [ahead 2429]` tras borrar el temporal. Sin suite Go
porque no se tocó código Go. Sin deuda pendiente de esta entrega; la
reconstrucción del wasm queda como siguiente vía señalada arriba.

## V53 — Reconstrucción de `web/sonda.wasm` y gates CDP (2026-12-21)

Objetivo: cerrar las tres condiciones que la crítica de V52 dejó para V53:
(1) reconstruir el wasm servido con el propio `scripts/build.sh js` y confirmar
el hash reproducible `eb11e2e2…`; (2) pasar el gate CDP en los servidores
compartidos 8766/9222; (3) documentarlo. El orquestador registra
BACKLOG/REGISTRO; aquí se documenta la ejecución y se commitea el wasm.

### 1. Rebuild con el script y hash (condición 1)

Antes: `sha256sum web/sonda.wasm` →
`eb607d339c9be3bb6dfa82962305f411e6bec3c2ee1cf5761ad9b6ad48b27ef8  web/sonda.wasm`
(desactualizado, como diagnosticó V52).

Comando literal (workdir `/data/home/Develop/Emular/IOS`, sin editar el script;
usa su `TCR` por defecto `tcr -c 2 -H 512M -m 1G -s 1G -r 256M`):

```
sh scripts/build.sh js
```

Salida: **sin salida** (éxito; el script compila `build/sonda.wasm` y lo copia
a `web/sonda.wasm`). `build/` está ignorado (`.gitignore:2`), así que el
artefacto intermedio no ensucia el árbol.

Después: `sha256sum web/sonda.wasm` →
`eb11e2e22fcc4623edbf181e6b98c8ed929caff085aa4b0ed8774fca38271903  web/sonda.wasm`
— coincide byte a byte con el valor reproducible de V52. No se commiteó un
wasm inesperado.

### 2. Servidores compartidos (no se lanzó nada nuevo)

```
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8766/index.html
```

Salida: `200 35879`.

```
curl -s http://127.0.0.1:9222/json/version
```

Salida:

```
{
   "Browser": "Chrome/154.0.8037.57",
   "Protocol-Version": "1.3",
   "User-Agent": "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/154.0.0.0 Safari/537.36",
   "V8-Version": "15.4.80.11",
   "WebKit-Version": "537.36 (@73c14f6228d7cd537c855007e8f88678969cc0eb)",
   "webSocketDebuggerUrl": "ws://127.0.0.1:9222/devtools/browser/e031c8f7-5a83-48ab-a48a-a769f22608af"
}
```

Ambos ya estaban vivos: no se arrancó `scripts/servir.py` ni
`scripts/lanzar-cdp.sh`, no se mató ni se duplicó ningún proceso.

### 3. Gate CDP (condición 2)

```
node scripts/cdp-check.mjs
```

Salida literal (campos clave): `"solape": false`, `"areaSolape": 0`,
`"medidasValidas": true`, `"errores": []`, `"ok": true`,
`"url": "http://127.0.0.1:8766/"`,
`"captura": "/data/home/Develop/.tmp/ui-tools/cdp-check.png"`. Rects:
`#device-shell` 320×537 en (223,194); `.instrument` 703×599 en (31,827);
`#panel-registers` 665×294; `#panel-tabs` 701×48; viewport 780×437 con
scrollHeight 1482. Sin solape. Confirmación de exit: `node scripts/cdp-check.mjs
>/dev/null; echo "exit=$?"` → `exit=0`.

Complemento (criterio V53 «trama canónica si hay dudas/vista tocada»): como el
rebuild cambia el motor servido, se ejecutó además:

```
node scripts/cdp-web-check.mjs http://127.0.0.1:8766/
```

Salida literal (campos clave): `"inicioVisible": true`,
`"version": "20451 px · trama 567405AB997D13CF"`,
`"estado": {"pixeles": 20451, "trama": "567405AB997D13CF", "pasos": 13080362}`,
`"malla": {"etiqueta": "166 triángulos reales · 20451 px dibujados",
"dibujados": 10486, "triangulos": 166, ...}`, `"marcadorTrasClics": true`,
`"ok": true`. La trama canónica sigue intacta con el wasm nuevo: no hay
regresión funcional del motor.

### 4. Estado, alcance y deuda

Disco: `df -h /data` antes del build `20G 19G 642M 97% /data`; después
`20G 19G 637M 97% /data`. Sin ENOSPC en ningún momento; no hizo falta
`go clean -cache`.

Nota de concurrencia: mientras el rebuild se ejecutaba, otros agentes
integraron en `main` cinco commits de A221 (`552925d2`..`516e6fa7`) que tocan
`recompilador/perfil/main.go` (herramienta aparte) y documentación; no afectan
a `cmd/engine`, por lo que el hash esperado sigue vigente. No se reescribió
ningún commit: el trabajo se añade encima del HEAD compartido.

Sin suite Go: el cambio es un artefacto de build regenerado con el script
canónico más documentación; no se tocó código Go. Deuda pendiente: ninguna
para esta entrega; el orquestador actualiza `docs/BACKLOG.json` y
`docs/REGISTRO.md`.

## V54 — Reproducibilidad del build `wasip1/wasm` (2026-12-21)

Trabajo directo en `main` del repo principal, sin worktree, sin push y sin
tocar código Go. Alcance: medir si `./cmd/sonda` compilado a `wasip1/wasm` es
byte a byte reproducible y si varía con VCS sucio; decidir, con esa evidencia,
si la rama `wasi` de `scripts/build.sh` necesita las mismas banderas que V52
aplicó a la rama `js`. Por restricción del encargo no se actualizaron
`docs/BACKLOG.json` ni `docs/REGISTRO.md`, no se usó CDP y no se ejecutó el
binario WASI (no hay runtime WASI en la VM). HEAD medido:
`910902fcadb21a813518a04e3cce862503476f1e`.

### 1. Medición en estado limpio (comandos literales y hashes)

`df -h /data` → `/dev/vdb 20G 19G 571M 98% /data` al inicio; antes de cada
build se volvió a medir: `518M`, `473M`, `465M`, `458M` y `451M` libres (98 %).
Sin ENOSPC en ningún momento; no hizo falta `go clean -cache`.

1. Dos builds normales (VCS por defecto, `auto`), rutas temporales
   `~/Develop/.tmp/v54-{a,b}/sonda.wasi.wasm`:

   ```
   tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=wasip1 GOARCH=wasm go build -o ~/Develop/.tmp/v54-a/sonda.wasi.wasm ./cmd/sonda
   tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=wasip1 GOARCH=wasm go build -o ~/Develop/.tmp/v54-b/sonda.wasi.wasm ./cmd/sonda
   sha256sum ~/Develop/.tmp/v54-a/sonda.wasi.wasm ~/Develop/.tmp/v54-b/sonda.wasi.wasm
   ```

   Salida: `15450aa7ae880216b9db018280b73e43dd38bdb342cd30b28ca66f4db6d8cafe`
   en ambos. **Sí: byte a byte idénticos** en estado limpio (7,2 MiB cada uno).

2. Dos builds con `-trimpath -buildvcs=false`, rutas
   `~/Develop/.tmp/v54-{c,d}/sonda.wasi.wasm`:

   ```
   tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=wasip1 GOARCH=wasm go build -trimpath -buildvcs=false -o ~/Develop/.tmp/v54-c/sonda.wasi.wasm ./cmd/sonda
   tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=wasip1 GOARCH=wasm go build -trimpath -buildvcs=false -o ~/Develop/.tmp/v54-d/sonda.wasi.wasm ./cmd/sonda
   sha256sum ~/Develop/.tmp/v54-a/sonda.wasi.wasm ~/Develop/.tmp/v54-b/sonda.wasi.wasm ~/Develop/.tmp/v54-c/sonda.wasi.wasm ~/Develop/.tmp/v54-d/sonda.wasi.wasm
   ```

   Salida: a y b `15450aa7…`; c y d
   `e12ffc591cbc294247a1198d8d48036193d33cd762e5e8bbbd237f90f155132a`.
   Idénticos entre sí, **distintos del build normal**.

### 2. Estado sucio sin tocar el repo versionado

Fichero no rastreado `v54-sucio.tmp` en la raíz: `git status -sb` →
`## main...origin/main [ahead 2440]` + `?? v54-sucio.tmp`. Se borró con
`rm -f v54-sucio.tmp` y `git status -sb` volvió a
`## main...origin/main [ahead 2440]`.

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=wasip1 GOARCH=wasm go build -buildvcs=auto -o ~/Develop/.tmp/v54-e/sonda.wasi.wasm ./cmd/sonda
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=wasip1 GOARCH=wasm go build -buildvcs=false -o ~/Develop/.tmp/v54-f/sonda.wasi.wasm ./cmd/sonda
sha256sum ~/Develop/.tmp/v54-a/sonda.wasi.wasm ~/Develop/.tmp/v54-c/sonda.wasi.wasm ~/Develop/.tmp/v54-e/sonda.wasi.wasm ~/Develop/.tmp/v54-f/sonda.wasi.wasm
```

Salida: a (auto, limpio) `15450aa7…`; c (trimpath + false, limpio)
`e12ffc59…`; e (auto, sucio)
`dffe4265db1c87fefb900e18b0ed4240ac736e46c1b8e89a63d4da8767ed405c`;
f (false, sucio) `8cad5626b375a31980ea02215b5f4dd7cf5ad7b0086c2803eda0af109def9ef4`.
**El build normal sí cambia con VCS sucio** (`15450aa7…` → `dffe4265…`):
el stamp pasa a `vcs.modified=true`. Para confirmar que `-buildvcs=false` es
inmune, ya limpio se repitió:

```
tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env GOOS=wasip1 GOARCH=wasm go build -buildvcs=false -o ~/Develop/.tmp/v54-g/sonda.wasi.wasm ./cmd/sonda
sha256sum ~/Develop/.tmp/v54-e/sonda.wasi.wasm ~/Develop/.tmp/v54-f/sonda.wasi.wasm ~/Develop/.tmp/v54-g/sonda.wasi.wasm
```

Salida: e `dffe4265…`; f (sucio) y g (limpio) ambos `8cad5626…`. Por tanto
`-buildvcs=false` aísla del estado VCS; `-trimpath` elimina además las rutas
absolutas, como en V52.

### 3. Decisión sobre `scripts/build.sh`

El build normal `wasip1/wasm` es reproducible en limpio pero **no resiste un
VCS sucio**, así que se añadieron `-trimpath -buildvcs=false` a la rama `wasi`
(`scripts/build.sh:23`, una línea), igual que V52 hizo en la rama `js`. El
hash que debe dar el próximo `sh scripts/build.sh wasi` es `e12ffc59…`
(medido dos veces en limpio). No cambia el comportamiento funcional: son
metadatos de compilación y rutas de depuración, mismo código y mismo target.
La rama `js` (`scripts/build.sh:18`) y `web/sonda.wasm` no se tocaron. El
artefacto `build/sonda.wasi.wasm` no se generó ni se ejecutó: el script
cambia **para el próximo build** y no hay runtime WASI en esta VM.

Gates: `sh -n scripts/build.sh` → sin salida; `git status -sb` →
`## main...origin/main [ahead 2440]`, sin ficheros modificados ni
no rastreados, justo antes de los commits de esta entrega. Sin suite Go,
`gofmt`, `vet` ni CDP: no se tocó código Go y el encargo excluye CDP.

Límites: las dos banderas no se aislaron individualmente en V54 (solo se
midieron juntas, `e12ffc59…`); `-buildvcs=false` sí se midió solo, en sucio y
en limpio (`8cad5626…`). Tampoco se probó la variación por ruta absoluta
copiando el repo, por el disco al 98 %: la justificación de `-trimpath` es la
misma evidencia ya medida en V52. Deuda pendiente: ninguna para esta entrega;
el orquestador actualiza `docs/BACKLOG.json` y `docs/REGISTRO.md`.
