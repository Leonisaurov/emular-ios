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
