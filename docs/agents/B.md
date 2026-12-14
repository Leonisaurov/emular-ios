# Handoff B — Frameworks nativos y aplicaciones UIKit

- Objetivo inicial (B1): primera aplicación UIKit nativa Mach-O propia vía
  `cmd/genbin` — `UIApplication`/delegate, `UIWindow`, `UILabel` y `UIButton`
  con evento real de pulsación, verificable por test/CDP. Después B2:
  contador con persistencia y sandbox por app.
- Reserva: runtime ObjC/Foundation/UIKit en `maquina/*` (coordinar con C si
  se toca CoreGraphics), `cmd/genbin/*`, `testdata/*`. Worktree
  `IOS-wt/ios-frameworks`, puerto 8768.
- Ya leído: `docs/FRAMEWORKS.md`, `docs/CARGA-HLE.md`, `docs/ESTADO.md` §4/§5.
  Una demo JSON de servicios sintéticos **no** cuenta como app UIKit nativa.
- Restricciones: el host web presenta lo que ejecuta la app (nada de recrear
  pantallas a mano); sin devolver valores ficticios para «que continúe»;
  toolchains legales únicamente, sin SDK propietarios.
- Done esperado: fixture Mach-O reproducible + test de arranque/evento con
  `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader`
  en verde y salida literal pegada aquí.
- Entrega B1 (2026-12-10, rama `agent/ios-frameworks`, sin push):

  - Commits: `f671b70` (HLE UIKit), `11b3f27` (genbin HelloUIKit),
    `955157b` (test). Este handoff va en el commit siguiente de la rama.
  - Fixture reproducible: `go run ./cmd/genbin` regenera, además del demo
    anterior sin cambios, `testdata/bin/helloworld_uikit.bin` (2748 bytes,
    Mach-O ARM32 propio de `cmd/genbin/helloworld.go`) y
    `testdata/bin/helloworld_uikit.ipa` (1273 bytes; **ignorado por
    `.gitignore`** —sólo excepciona `demo_dyld`—, pendiente de que
    el orquestador añada la excepción si quiere versionarlo).
  - La app es código A32 real del fixture, no un JSON: `_start` llama a
    `_UIApplicationMain`; `HelloAppDelegate
    applicationDidFinishLaunching:` crea UIWindow (320x480,
    `makeKeyAndVisible`), UILabel «Hola UIKit» (`setText:`),
    `HelloView` (detectable por `drawView`) y UIButton «Pulsa»
    (`addTarget:action:forControlEvents:` → `pulsado:`). `pulsado:` hace
    `setText:` «Pulsado» sobre la etiqueta.
  - HLE añadido en `maquina/frameworks.go`/`dyld.go`/`maquina.go`:
    `VistaUI` (clase/rect/texto/jerarquía), `Ventana`/`VentanaVisible`,
    `setText:`/`text`, `setTitle:forState:`/`titleForState:`,
    `addSubview:`, `makeKeyAndVisible`, rect por vista en
    `initWithFrame:`/`setFrame:`/`frame`, `UIButton` también por
    `alloc`+`initWithFrame:`. Sin valores ficticios: lo no modelado sigue
    cayendo al `default` anterior (devuelve el receptor).
  - Verificación por test (no CDP: `web/` está fuera de la reserva B y el
    catálogo web no incluye el fixture; `Instantanea()` omite el HLE a
    propósito, `maquina/maquina.go:1911`). `TestHelloUIKitB1`
    (`maquina/helloworld_uikit_test.go`) carga el Mach-O, ejecuta el
    arranque, comprueba ventana/etiqueta/botón/jerarquía, pulsa fuera
    (sin cambio) y dentro del rect del botón (160,122) y comprueba
    «Pulsado». Comandos y salidas literales (workdir del worktree):

    ```
    $ tcr -c 2 -m 1G -H 512M -s 1G -r 256M go run ./cmd/genbin
    testdata/bin/demo_dyld.bin: 636 bytes
    web/bin/demo_dyld.bin: 636 bytes
    testdata/bin/demo_dyld.ipa: 492 bytes
    web/bin/demo_dyld.ipa: 492 bytes
    testdata/bin/helloworld_uikit.bin: 2748 bytes
    testdata/bin/helloworld_uikit.ipa: 1273 bytes
    $ sha256sum testdata/bin/helloworld_uikit.bin
    e778208b5fc7ab19d3fff46f1ffee7145988bdd19cfec2551a904922f6c44e65  testdata/bin/helloworld_uikit.bin
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run TestHelloUIKitB1 -v ./maquina/
    === RUN   TestHelloUIKitB1
    --- PASS: TestHelloUIKitB1 (0.01s)
    PASS
    ok  	nucleo/maquina	0.009s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.054s
    ok  	nucleo/loader	0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./...
    ok  	nucleo/aarch64	0.005s
    ... (cmd/* sin tests) ...
    ok  	nucleo/core	0.002s
    ok  	nucleo/cpu	0.010s
    ok  	nucleo/loader	0.005s
    ok  	nucleo/maquina	0.044s
    ok  	nucleo/platform	0.002s
    ok  	nucleo/recompilador	0.002s
    ```

  - LIMITACIONES exactas: (1) Mach-O mínimo generado a mano: `__TEXT`
    en 0x8000 y `__DATA` en 0x1000 fijos, una clase por entrada en
    `__objc_classlist` con el layout de 32 bits que ya asume
    `loader/macho.go leerObjetosC`, selectores en `__cstring`, sin
    categorías, sin relocaciones externas clásicas (classrefs por binds
    de `LC_DYLD_INFO_ONLY`; funciones por `__nl_symbol_ptr` +
    `LC_DYSYMTAB`), sin firma ni cifrado (fixture propio). (2) Sin
    `UIScreen`: el rect 320x480 va literal en el fixture (perfil por
    defecto del HLE). (3) Las vistas no se rasterizan a píxeles: no hay
    `drawRect:`/presentación web de `VistaUI` todavía (siguiente vía:
    exponer vistas/botones en la instantánea web y presentarlos desde
    lo que ejecuta la app, nunca recreados a mano). (4) Quirk
    preexistente no introducido aquí: al agotarse el ciclo de vida el
    HLE entrega un `touchesEnded:` sintético en (340,100)
    (`Nueva` fija `TocX/TocY`); en este fixture cae fuera del botón y
    el test de control negativo lo cubre. (5) No se levantó servidor
    en 8768: no hay cambio web que presentar.
  - Siguiente acción (B2): contador con persistencia. Vía concreta:
    extender el IMP `pulsado:` del fixture para leer
    `integerForKey:@"contador"` (ya modelado en `maquina/dyld.go`),
    incrementar, `setInteger:forKey:` y reflejarlo con `setText:`; el
    estado vive hoy en el mapa en memoria `HLE.Defaults`, así que B2
    debe decidir/implementar el respaldo por app (sandbox) antes de
    afirmar persistencia entre reinicios.

- Entrega B2 (2026-12-10, misma rama, sin push; B1 ya integrada en main
  como hecho-con-limitación, esta rama continúa sobre `29ccc0c`):

  - Commits: `9a4d281` (sandbox + hit-test), `ad95c33` (fixture
    Contador), `e0d9091` (tests). Este handoff va en el siguiente.
  - App Contador (`cmd/genbin/contador.go`): Mach-O propio
    `testdata/bin/contador_uikit.bin` (3211 bytes, sha256
    `803f82582cfe54874940eea40a62807fb1f18d7dc25e0e6a2efbb0b95bc7409a`,
    idéntico en dos generaciones; `.ipa` análogo ignorado por
    `.gitignore`). Al arrancar muestra en la etiqueta el valor de
    `integerForKey:@"contador"` formateado en decimal por código A32
    del fixture (división por restas, sin SDIV); `pulsado:` suma 1,
    persiste con `setInteger:forKey:` y vuelve a mostrar.
  - Sandbox por app (`maquina/sandbox.go`): layout
    `<raiz>/<AppID>/Library/Preferences/<AppID>.json` con
    `{"formato":1,"valores":{...}}`, escritura atómica (tmp+rename,
    0600) en cada `setInteger:forKey:`. La raíz la pone el host
    (`HLE.SandboxRaiz` vía `ConfigurarSandbox`, o env
    `IOS_SANDBOX_DIR`); sugerida en esta VM:
    `~/Develop/.tmp/emulador-sandbox` (fuera de git). El AppID lo pone
    el host desde el bundle (`ConfigurarSandbox` tras `Cargar`; se
    conserva entre reinicios de la misma máquina) o se deriva del
    delegate; se sanea (sin separadores ni `..`) y las claves son
    entradas de mapa, nunca rutas: la app no puede salir de su
    subdirectorio. Sin raíz (build web) queda en memoria, como antes;
    verificado que `GOOS=js GOARCH=wasm go build ./maquina/ ./cmd/genbin/`
    sigue compilando. Sólo se persisten claves cargadas/escritas por
    la app, no las sembradas del HLE.
  - Hit-test jerárquico (`botonAlcanzable` en `maquina/dyld.go`):
    ancestro oculto bloquea; con ventana clave conocida, botón fuera
    de ella o punto fuera de su rect bloquea. Jerarquía desconocida
    (sin `VistaUI` o cadena no modelada) conserva el comportamiento
    anterior para no romper botones previos a `VistaUI`.
  - Rasterización: NO implementada (limitación exacta). Presentar
    vistas exige tocar el camino de presentación de C
    (`maquina/gl.go:980 presentarCuadro`, `gl.go:1089 Icono`: copian
    el framebuffer GL a `UltimoFramebuffer`) y los glifos necesitan
    el atlas del HUD de ese mismo subsistema; pintar rects desde los
    handlers pelearía con ese presente y con el hash canónico.
    Vía B3/C2: nuevo `maquina/vistas2d.go` (B) que pinte desde
    `HLE.Vistas`/`Botones` invocado al presentar, coordinado con C
    (dueño de `gl*.go`), o que C2 consuma ese estado ya expuesto.
    Nada recreado a mano en HTML.
  - Comandos y salidas literales:

    ```
    $ tcr -c 2 -m 1G -H 512M -s 1G -r 256M go run ./cmd/genbin
    testdata/bin/contador_uikit.bin: 3211 bytes
    testdata/bin/contador_uikit.ipa: 1454 bytes
    $ sha256sum testdata/bin/contador_uikit.bin
    803f82582cfe54874940eea40a62807fb1f18d7dc25e0e6a2efbb0b95bc7409a  testdata/bin/contador_uikit.bin
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run 'TestContadorPersisteEntreReinicios|TestHitTestJerarquiaB2|TestHelloUIKitB1' -v ./maquina/
    === RUN   TestContadorPersisteEntreReinicios
    --- PASS: TestContadorPersisteEntreReinicios (0.01s)
    === RUN   TestHitTestJerarquiaB2
    --- PASS: TestHitTestJerarquiaB2 (0.02s)
    === RUN   TestHelloUIKitB1
    --- PASS: TestHelloUIKitB1 (0.01s)
    PASS
    ok  	nucleo/maquina	0.037s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.079s
    ok  	nucleo/loader	0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./...
    ok  	nucleo/aarch64	0.002s
    ok  	nucleo/core	0.002s
    ok  	nucleo/cpu	0.010s
    ok  	nucleo/loader	0.003s
    ok  	nucleo/maquina	0.070s
    ok  	nucleo/platform	0.001s
    ok  	nucleo/recompilador	0.002s
    ```

  - Cobertura de los tests (`maquina/contador_b2_test.go`): arranque
    muestra «0», dos pulsaciones → «2» con fichero en disco exacto;
    máquina recreada con mismo sandbox muestra «2» sin pulsar y
    sigue en «3»; otra AppID u otra raíz ven «0». Jerarquía: ventana
    oculta, padre intermedio oculto y ventana encogida bloquean el
    toque dentro del rect, y restaurar cada nivel vuelve a contar.
  - Siguiente acción (B3, coordinada con C): superficie 2D que pinte
    `VistaUI`/`Botones` (rects + texto con el atlas del HUD) al
    presentar, sin tocar `gl*.go` desde B; antes, el orquestador debe
    decidir el punto de integración en `presentarCuadro`/`Icono`.

- Entrega B3 (2026-12-10, misma rama, sin push; sin rasterizar: B4/C2):

  - Commits: `f497944` (sandbox robusto), `caaf800` (UIScreen +
    contrato + fixtures). Este handoff va en el siguiente.
  - Sandbox (`maquina/sandbox.go`, hallazgo 2b): ningún error de E/S
    se traga — el último queda en `EstadoHLE.ErrorSandbox`, se emite
    como evento Diag `sandbox` al cambiar (desde
    `integerForKey:`/`setInteger:forKey:` en `maquina/dyld.go`) y
    `persistirDefaultsSandbox` devuelve el error. Semántica ante
    corrupto DECIDIDA: JSON inválido o formato != 1 NO se da por
    cargado como mapa vacío bueno; el original se renombra a
    `<AppID>.json.corrupto` (primer sufijo libre, sin sobrescribir
    respaldos), se registra y la sesión sigue con mapa vacío; la
    siguiente escritura crea fichero nuevo sin tocar la copia.
    Declarado en cabecera: SIN fsync (ni de fichero ni de directorio);
    atomicidad sólo de rename frente a lectores.
  - UIScreen (`maquina/uiscreen.go`): singleton estable
    (`mainScreen`), `bounds` = perfil (`ConfigurarPantalla` de gl.go;
    defecto 320x480), `applicationFrame` = bounds − 20 pt,
    `scale` = 1, orientación vía `ConfigurarOrientacionPantalla`
    (`portrait`/`landscape` intercambia; inválida se ignora).
    Fixtures HelloUIKit y Contador piden
    `[[UIScreen mainScreen] bounds]` (sret) para ventana y vista raíz;
    etiqueta/botón conservan sus rects literales de layout. Sus tests
    NO cambian ningún assert: con el perfil por defecto el rect sigue
    siendo 320x480, ahora procedente del HLE; el test nuevo prueba
    768x1024 (iPad) y 1024x768 (landscape). Fixtures regenerados:
    helloworld 2949 B sha256
    `df7b4c579b3abc191ddb5d134c148b2b13de9edf416745980a62d78dc564af60`,
    contador 3412 B sha256
    `41f6cacf2af2783beb0a42f1cfba21989d1a9333ecf60e286965e9ff7df54b29`
    (idénticos en dos generaciones).
  - Contrato para C (`maquina/vistas.go`): `InstantaneaVistas()`
    devuelve `JerarquiaVistas{Pantalla, Ventana, VentanaVisible,
    Vistas []VistaPlana}` con clase/rect/oculto/texto/título/acción/
    padre/nivel por vista, ordenado por (nivel, objeto); incluye
    botones sin `VistaUI`. Documentado para consumo desde
    `presentarCuadro` (gl.go, C) en C2/B4: coordenadas en puntos del
    perfil (escala 1), saltar subárboles ocultos por Ancestro,
    textos ya resueltos. Sin píxeles todavía (limitación mantenida).
  - Comandos y salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run 'TestHelloUIKitB1|TestContadorPersisteEntreReinicios|TestHitTestJerarquiaB2|TestSandboxCorruptoSeRespalda|TestSandboxErrorDeRenameQuedaRegistrado|TestUIScreenBoundsPorPerfil|TestHelloUIKitUsaBoundsDelPerfil|TestContratoVistasB3' -v ./maquina/
    === RUN   TestContadorPersisteEntreReinicios
    --- PASS: TestContadorPersisteEntreReinicios (0.01s)
    === RUN   TestHitTestJerarquiaB2
    --- PASS: TestHitTestJerarquiaB2 (0.03s)
    === RUN   TestHelloUIKitB1
    --- PASS: TestHelloUIKitB1 (0.00s)
    === RUN   TestSandboxCorruptoSeRespalda
    --- PASS: TestSandboxCorruptoSeRespalda (0.00s)
    === RUN   TestSandboxErrorDeRenameQuedaRegistrado
    --- PASS: TestSandboxErrorDeRenameQuedaRegistrado (0.00s)
    === RUN   TestUIScreenBoundsPorPerfil
    --- PASS: TestUIScreenBoundsPorPerfil (0.00s)
    === RUN   TestHelloUIKitUsaBoundsDelPerfil
    --- PASS: TestHelloUIKitUsaBoundsDelPerfil (0.01s)
    === RUN   TestContratoVistasB3
    --- PASS: TestContratoVistasB3 (0.00s)
    PASS
    ok  	nucleo/maquina	0.054s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.103s
    ok  	nucleo/loader	0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./...
    ok  	nucleo/aarch64	0.002s
    ok  	nucleo/core	0.002s
    ok  	nucleo/cpu	0.010s
    ok  	nucleo/loader	0.003s
    ok  	nucleo/maquina	0.082s
    ok  	nucleo/platform	0.002s
    ok  	nucleo/recompilador	0.001s
    $ sha256sum testdata/bin/helloworld_uikit.bin testdata/bin/contador_uikit.bin
    df7b4c579b3abc191ddb5d134c148b2b13de9edf416745980a62d78dc564af60  testdata/bin/helloworld_uikit.bin
    41f6cacf2af2783beb0a42f1cfba21989d1a9333ecf60e286965e9ff7df54b29  testdata/bin/contador_uikit.bin
    ```

  - Limitaciones restantes: (1) sin píxeles hasta B4/C2 (ver arriba);
    (2) sin fsync en el sandbox (declarado); (3) `scale` fijo 1 y
    orientación sólo portrait/landscape del perfil (no hay sensor ni
    rotación por evento todavía); (4) `applicationFrame` resta 20 pt
    constantes (sin barra de estado modelada como vista).
  - Siguiente acción (B4/C2, coordinada con C): pintar desde
    `InstantaneaVistas()` al presentar (gl.go es de C) con rects y
    texto vía el atlas del HUD; B aporta el contrato ya expuesto.

- Entrega B4 (2026-12-10, misma rama, sin push; SIN pintar todavía):

  - Commits: `c9c2fc7` (sandbox doble-corrupción), `07b7e06`
    (dispatch/fail-open). Este handoff va en el siguiente.
  - **La pintura a píxeles NO está implementada en esta ronda**,
    explícitamente: el gancho de C2 no está integrado en esta rama
    (verificado por grep: `InstantaneaVistas` sólo aparece en
    `maquina/vistas.go` y tests; ningún sitio en `gl.go` lo llama) y
    `maquina/gl*.go` es reserva de C. Pintar ahora sería código
    muerto o pelear con el presente/hash de C.
  - 1) Doble corrupción MISMA raíz (`maquina/sandbox_b3_test.go`):
    corrupto-1 → `.corrupto`, corrupto-2 (misma raíz/app) →
    `.corrupto-1` con el primero intacto: el bucle de
    `resguardarCorrupto` era correcto. El test hermano destapó un
    defecto real: con los 100 huecos de respaldo ocupados, el error
    de respaldo se perdía (sobrescrito por el mensaje de corrupto) y
    la siguiente escritura habría sobrescrito el corrupto sin copia.
    Corregido en general: sin respaldo, `defaultsEnDisco=nil` (la
    sesión sigue sólo en memoria, el corrupto jamás se sobrescribe)
    y `ErrorSandbox` conserva ambos motivos. Test:
    `TestSandboxRespaldoAgotadoNoSobrescribe` (fallaba antes del fix).
  - 2) Asserts de dispatch (`maquina/despacho_b4_test.go`): evento
    Diag categoría `sandbox` con «renombrar» tras pulsación real con
    rename forzado a fallar; y `scale`(==1.0), `bounds` y
    `applicationFrame` de UIScreen vía `_objc_msgSend` (sret
    incluido), no sólo métodos Go.
  - 3) Decisión fail-open (documentada en `botonAlcanzable`,
    `maquina/dyld.go`): se **conserva** fail-open sólo ante lo
    desconocido (botón sin `VistaUI`, ancestro no modelado, ventana
    sin clave conocida) y fail-closed ante hechos conocidos
    (ancestro oculto, otra clave, fuera del rect de la clave).
    Motivo: botones reales previos a `VistaUI` y ventanas que nunca
    hacen `makeKeyAndVisible` en el HLE no deben perder toques por
    un hueco del modelo. Frontera cubierta por
    `TestHitTestFronteraB4` (5 casos) + B2 de extremo a extremo.
  - 4) Plan de consumo para C2 (contrato exacto para C):
    * Punto de llamada: desde `(*EstadoHLE).presentarCuadro`
      (`maquina/gl.go`, C2), tras asentar el framebuffer y ANTES de
      `presentarDatos`/hash, llamar a `e.InstantaneaVistas()`
      (`maquina/vistas.go`). B4 pondrá
      `func (e *EstadoHLE) PintarVistas2D()` en un fichero nuevo
      `maquina/vistas2d.go` (B, no-gl) y C sólo añade esa llamada;
      debe marcar `tramaSucia` al pintar.
    * Datos: `JerarquiaVistas{Pantalla, Ventana, VentanaVisible,
      Vistas[]VistaPlana}`, orden (Nivel, Objeto), coords en puntos
      del perfil == píxeles (escala 1), recortar al lienzo
      (`Ancho`/`Alto`), saltar subárboles con ancestro `Oculto`,
      `Texto` (UILabel) y `Titulo` (UIButton) ya resueltos.
    * Glifos (qué necesitará B4 de C): hoy los píxeles de texto sólo
      existen como quads texturizados que emite la app sobre el
      atlas `default16x16.tga` (decodificado en
      `maquina/fuente_tga.go` a memoria emulada; rasterizado en
      `gl.go`), y los fixtures B1/B2 **no traen atlas en su bundle**.
      B4 necesita que C exponga UN blitter de glifos Go-side
      (p. ej. `pintarTexto2D(fb, ancho, alto, x, y, texto, px, color)`
      usando los píxeles del atlas ya subido
      `Texturas[FuenteTextura]` o una fuente incorporada), o que
      acepte que B duplique las métricas de la rejilla 16x16 leyendo
      ese atlas. Rects/fondos sí puede pintarlos B4 solo; el texto
      espera esa decisión de C2.
  - Comandos y salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run 'TestSandboxDiagRenameViaPulsacion|TestUIScreenDispatchB4|TestHitTestFronteraB4' -v ./maquina/
    --- PASS: TestSandboxDiagRenameViaPulsacion (0.00s)
    --- PASS: TestUIScreenDispatchB4 (0.00s)
    --- PASS: TestHitTestFronteraB4 (0.00s)
    PASS
    ok  	nucleo/maquina	0.008s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.108s
    ok  	nucleo/loader	0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./...
    ok  	nucleo/aarch64	0.005s
    ok  	nucleo/core	0.002s
    ok  	nucleo/cpu	0.013s
    ok  	nucleo/loader	0.002s
    ok  	nucleo/maquina	0.124s
    ok  	nucleo/platform	0.003s
    ok  	nucleo/recompilador	0.001s
    ```

  - Siguiente acción: cuando C2 integre el gancho en
    `presentarCuadro` y exponga/acuerde el blitter de glifos, B4
    implementa `PintarVistas2D` (fondos + texto) con test de píxeles
    (hash/rects sobre `UltimoFramebuffer`) sin tocar `gl*.go`.

- Condiciones del crítico B4 (APROBAR CON CONDICIONES), commit
  `a7824b4`. Vías elegidas explícitamente: **1(a) y 2(a)**:

  - 1. TOCTOU Stat→Rename: **vía (a)**. `resguardarCorrupto` ya no
    hace Stat: reclama cada candidato con `os.Link` (falla con
    `EEXIST` si existe, también si otro escritor lo crea entre
    medias) y sólo tras un Link bueno retira el original con
    `Remove`; si el Remove fallara, la copia ya está a salvo (error
    registrado, duplicado inocuo). Sin sobrescritura de respaldos
    ajenos ni en ventana de carrera. Test determinista
    `TestSandboxRespaldoColisionNoPisa`: enlazador inyectado
    (`resguardarCorruptoCon`) que crea el candidato con contenido
    ajeno justo antes del Link real; el ajeno queda intacto y el
    corrupto va al hueco siguiente.
  - 2. Texto «hasta que el host libere un hueco»: **vía (a)**,
    reintento real. `guardarDefaultsSandbox` llama a
    `reintentarRespaldoCorrupto` en cada escritura mientras el disco
    esté inhibido: si el host liberó un candidato a mitad de sesión,
    la siguiente escritura respalda el corrupto y ya persiste, sin
    reiniciar la máquina. Comentarios de cabecera y de la rama
    «sin respaldo» reescritos con esa semántica exacta. Test
    `TestSandboxReintentaRespaldoAlLiberarHueco`: 100 huecos
    ocupados → carga en memoria → se libera `.corrupto-37` → la
    pulsación respalda el corrupto ahí, persiste `contador=1` y no
    pisa ningún respaldo ajeno.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.100s
    ok  	nucleo/loader	0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run 'TestSandboxRespaldoColisionNoPisa|TestSandboxReintentaRespaldoAlLiberarHueco|TestSandboxDobleCorrupcionMismaRaiz|TestSandboxRespaldoAgotadoNoSobrescribe|TestSandboxCorruptoSeRespalda' -v ./maquina/
    --- PASS: TestSandboxCorruptoSeRespalda (0.00s)
    --- PASS: TestSandboxDobleCorrupcionMismaRaiz (0.00s)
    --- PASS: TestSandboxRespaldoAgotadoNoSobrescribe (0.00s)
    --- PASS: TestSandboxRespaldoColisionNoPisa (0.00s)
    --- PASS: TestSandboxReintentaRespaldoAlLiberarHueco (0.00s)
    PASS
    ok  	nucleo/maquina	0.018s
    ```

  - Sin cambios en `gl*.go`, `BACKLOG.json` ni `REGISTRO.md`;
    pintado a píxeles sigue diferido a B4/C2 según lo declarado.

- Condición del crítico, 2ª ronda B4 (commit `cfd8d62`): en
  `cargarDefaultsSandbox` el detalle registrado por
  `resguardarCorruptoCon` (p. ej. un `Remove` fallido tras un Link
  bueno, «retirar corrupto tras respaldar») se perdía al componer
  `ErrorSandbox` cuando SÍ había respaldo (sólo se anexaba en la
  rama sin respaldo). Corregido: `detalleRespaldo` (sólo si el
  respaldo cambió `ErrorSandbox`) se anexa también con respaldo, y
  llega al Diag vía `registrarErrorSandboxSiNuevo` en `dyld.go`.
  Test `TestSandboxDetalleRemoveTrasRespaldo`: enlazador inyectado
  (`EstadoHLE.enlazarRespaldo`) que tras enlazar de verdad convierte
  la ruta en directorio no vacío para que el `Remove` real falle;
  aserta respaldo intacto, detalle en `ErrorSandbox` (junto a
  «copia en ...») y evento Diag `sandbox` con el detalle. Salidas:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.109s
    ok  	nucleo/loader	0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run 'Sandbox|Contador|HitTest|HelloUIKit' ./maquina/
    ok  	nucleo/maquina	0.092s
    ```

- Entrega B5 (2026-12-10, misma rama, sin push; sin esperar a C3):

  - Commits: `c5007c6` (pintor + contrato), `d202a20` (tests).
    Este handoff va en el siguiente.
  - `maquina/vistas2d.go` (nuevo): `PintarJerarquiaEn(destino, ancho,
    alto, InstantaneaVistas())`, `(*EstadoHLE).PintarVistas2D(destino,
    ancho, alto)` y `RenderizarVistas()` (buffer propio del tamaño del
    perfil). C3 lo consume desde `presentarCuadro` sin que B toque
    `gl*.go`: `e.PintarVistas2D(e.Framebuffer, e.Ancho, e.Alto)`.
    Nadie lo llama aún en producción; la trama GL del IPA queda
    intacta (gate completa verde, sin tocar nada compartido salvo el
    campo aditivo `VistaPlana.Subvistas` en `maquina/vistas.go`).
  - Orden: pre-order del árbol (padre → hijos en orden de
    `addSubview:` vía el nuevo campo `Subvistas`), no el de la lista
    del contrato (Nivel, Objeto), que se conserva. Oculto efectivo
    por subárbol; con ventana clave conocida sólo su subárbol pinta.
    Rects recortados al buffer, puntos == píxeles (escala 1).
  - Colores (correspondencia declarada): NO son de UIKit. Cada vista
    lleva un opaco determinista `ColorVista2D(clase, objeto)` =
    FNV-1a(clase, 0x00, objeto LE) → (bits 31..24, 23..16, 15..8, 255).
    Misma identidad ⇒ mismo color siempre; es superficie de
    depuración del modelo, pendiente de apariencia real.
  - TEXTO: **no se pintan glifos** (nada falseado). Los fixtures no
    traen atlas en bundle (`default16x16.tga` sólo está en el bundle
    del juego; su rasterizador vive en `gl.go` vía `fuente_tga.go`).
    Etiqueta/botón se representan por el fondo uniforme de su rect
    (el test lo certifica: esquina == centro). Vía: blitter de glifos
    de C en C3 o métricas 16x16 acordadas leyendo el atlas subido,
    según el plan de B4 ya dejado aquí.
  - Volcado de píxeles (salida literal de los tests):

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run 'TestPintar' -v ./maquina/
    === RUN   TestPintarVistasHelloYContador
        vistas2d_test.go:43: HelloUIKit pixeles: vista(5,5)=#EE0E20FF etiqueta(160,40)=#A5A65AFF esquina(21,21)=#A5A65AFF boton(160,122)=#099B23FF ventana=#BF065BFF
        vistas2d_test.go:74: Contador pixeles: etiqueta(160,40)=#E91B47FF boton(160,122)=#08A17BFF vista(5,5)=#8A1D45FF
    --- PASS: TestPintarVistasHelloYContador (0.00s)
    === RUN   TestPintarOrdenYOcultosB5
        vistas2d_test.go:107: orden/ocultos: padre(5,5)=#0DBFABFF solape(20,20)=#E09AD7FF oculto(75,75)=#0DBFABFF nieto(70,70)=#0DBFABFF
    --- PASS: TestPintarOrdenYOcultosB5 (0.00s)
    === RUN   TestPintarVentanaOcultaNoPintaNada
        vistas2d_test.go:137: ventana oculta: boton(160,122)=#00000000 ventana(5,5)=#00000000
    --- PASS: TestPintarVentanaOcultaNoPintaNada (0.00s)
    === RUN   TestPintarVistasEnBufferDelHost
    --- PASS: TestPintarVistasEnBufferDelHost (0.00s)
    PASS
    ok  	nucleo/maquina	0.006s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.118s
    ok  	nucleo/loader	0.002s
    ```

  - Cobertura: píxeles clave de ventana/vista/etiqueta/botón en
    HelloUIKit y Contador según sus rects; orden padre→hijo en
    solape; subárbol oculto (y su nieto) no pinta; ventana oculta por
    `setHidden:` real deja la superficie transparente; buffer del
    host (ruta de C3) y defensas ante buffer corto/medidas cero.
    Trama del IPA sin cambios: `./...` verde sin tocar `gl*.go` ni
    el camino GL (ningún llamante nuevo en producción).
  - Siguiente acción: C3 integra la llamada en `presentarCuadro` y
    acuerda el blitter de glifos; con eso, B5b pinta texto sobre
    estos fondos sin falsearlo.

- Condiciones no bloqueantes B5 → B6 (commits `f7d008d`, `aa86840`;
  este handoff va en el siguiente):

  - 1) Solape ENTRE HERMANOS fijado en suite
    (`TestPintarSolapeEntreHermanosB6`): en la zona común manda el
    hermano añadido en último lugar (`Subvistas`), verificado en
    ambos órdenes de alta.
  - 2) Oculto efectivo independiente del orden de la lista
    (decisión: corregir, no documentar precondición):
    `PintarJerarquiaEn` ya no propaga en orden de lista; sigue la
    cadena de padres de cada vista (ciclo o ancestro desconocido
    cortan sin ocultar por lo desconocido). Test
    `TestPintarOcultoDesordenadoB6` con snapshot desordenado (nieto
    primero, padre oculto al final): el nieto no pinta.
  - 3) `VentanaVisible=false` respetado: con ventana clave conocida
    y no visible no se pinta nada (una línea al inicio de
    `PintarJerarquiaEn`); sin clave conocida (`Ventana==0`) se pinta
    lo visible, como el fail-open del hit-test. Test
    `TestPintarVentanaNoVisibleB6` con ambos casos. En producción
    `Ventana`/`VentanaVisible` van juntas (`dyld.go`
    `makeKeyAndVisible`), así que nada cambia para los fixtures.
  - Volcado B5 idéntico tras los cambios (salida literal:
    `HelloUIKit pixeles: vista(5,5)=#EE0E20FF etiqueta(160,40)=#A5A65AFF esquina(21,21)=#A5A65AFF boton(160,122)=#099B23FF ventana=#BF065BFF`;
    `Contador pixeles: etiqueta(160,40)=#E91B47FF boton(160,122)=#08A17BFF vista(5,5)=#8A1D45FF`;
    nuevos: `hermanos (temprano,tardio): comun(40,40)=#873F82FF solo-temprano(15,15)=#20522BFF solo-tardio(65,65)=#873F82FF`;
    `desordenado: nieto(40,40)=#0DBFABFF padre(25,25)=#0DBFABFF ventana(5,5)=#0DBFABFF`).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run 'TestPintar' -v ./maquina/
    --- PASS: TestPintarVistasHelloYContador (0.00s)
    --- PASS: TestPintarOrdenYOcultosB5 (0.00s)
    --- PASS: TestPintarSolapeEntreHermanosB6 (0.00s)
    --- PASS: TestPintarOcultoDesordenadoB6 (0.00s)
    --- PASS: TestPintarVentanaNoVisibleB6 (0.00s)
    --- PASS: TestPintarVentanaOcultaNoPintaNada (0.00s)
    --- PASS: TestPintarVistasEnBufferDelHost (0.00s)
    PASS
    ok  	nucleo/maquina	0.006s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.100s
    ok  	nucleo/loader	0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./...
    ok  	nucleo/aarch64	0.002s
    ok  	nucleo/core	0.002s
    ok  	nucleo/cpu	0.013s
    ok  	nucleo/loader	0.003s
    ok  	nucleo/maquina	0.096s
    ok  	nucleo/platform	0.001s
    ok  	nucleo/recompilador	0.003s
    ```

- Entrega B7 (condición pre-cableado del crítico B6 + gap de árbol;
  commits `2397bb3` modelo, `2a49f08` tests — este handoff va en el
  siguiente):

  - 1a) Ciclo Padre A→B→A EJECUTADO en suite
    (`TestPintarCicloPadresB7`): termina y pinta ambos rects.
    Semántica declarada en código (`maquina/vistas2d.go`): el pintor
    es fail-open ante ciclos (cortan la cadena sin ocultar; pintar
    rects de un árbol corrupto es inocuo en una superficie de
    depuración), ASIMÉTRICO a propósito con el hit-test, que ante un
    ciclo es fail-closed (`botonAlcanzable` no despacha: una acción
    de app sobre jerarquía corrupta sí es observable). Comentarios
    cruzados en ambos sitios.
  - 1b) Ancestro desconocido SOBRE padre oculto
    (`TestPintarAncestroDesconocidoSobreOcultoB7`): cadena
    nieto→padre oculto→0x9999 (sin modelar): el efectivo ya es true
    al llegar al break, el nieto no pinta.
  - 2) Modelo de árbol: `removeSubview:` modelado en el HLE
    (`maquina/dyld.go`) y reparentado limpio en `addSubview:` (sale
    de la lista del padre anterior; en el mismo padre se mueve al
    frente como UIKit). `Subvistas` ya no queda obsoleta desde el
    HLE; la guarda `hijo.Padre==padre` del pintor queda como defensa
    para snapshots construidos a mano (documentado en
    `maquina/vistas.go`). Test `TestRemoveSubviewYReparentadoB7` de
    extremo a extremo sobre Contador: orden tras quitar del medio
    ([vista,etiqueta,botón]→[vista,botón]), reparentado sin entrada
    obsoleta en la ventana, oculto efectivo tras reparentar
    (raíz oculta bloquea la pulsación y desocultar la restaura) y
    quitar el botón deja `Padre=0` sin tocar la ventana.
  - Volcado B5 idéntico (suite completa verde lo prueba); salidas:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run 'TestPintarCicloPadresB7|TestPintarAncestroDesconocidoSobreOcultoB7|TestRemoveSubviewYReparentadoB7|TestHitTestJerarquiaB2' -v ./maquina/
    === RUN   TestHitTestJerarquiaB2
    --- PASS: TestHitTestJerarquiaB2 (0.03s)
    === RUN   TestPintarCicloPadresB7
        vistas2d_test.go:241: ciclo: A(20,20)=#ABDBDFFF B(50,50)=#E16B77FF
    --- PASS: TestPintarCicloPadresB7 (0.00s)
    === RUN   TestPintarAncestroDesconocidoSobreOcultoB7
        vistas2d_test.go:266: desconocido-sobre-oculto: nieto(40,40)=#6CF52CFF padre(25,25)=#6CF52CFF raiz(5,5)=#6CF52CFF
    --- PASS: TestPintarAncestroDesconocidoSobreOcultoB7 (0.00s)
    === RUN   TestRemoveSubviewYReparentadoB7
        vistas2d_test.go:343: arbol B7: ventana=[16948]
    --- PASS: TestRemoveSubviewYReparentadoB7 (0.01s)
    PASS
    ok  	nucleo/maquina	0.047s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.132s
    ok  	nucleo/loader	0.002s
    ```

- Condiciones del crítico B7 (commit `77c3191`, sólo tests — ningún
  caso destapó defecto del modelo de B7, no se tocó código):

  - `TestRemoveSubviewPadreFalsoB7`: `removeSubview:` desde la vista
    raíz (padre falso) no altera el `Padre` del botón ni la
    `Subvistas` de la ventana, la lista del falso padre sigue vacía
    y el botón se sigue pintando en su sitio.
  - `TestReAddSubviewMismoPadreB7`: re-añadir la etiqueta a la
    ventana la mueve al frente (última) sin duplicarla (longitud
    estable 3, un ejemplar) y el solape etiqueta/botón (botón movido
    por `setFrame:` real al rect de la etiqueta) pasa de taparlo a
    ser tapado por la etiqueta re-añadida.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestRemoveSubviewPadreFalsoB7|TestReAddSubviewMismoPadreB7' -v ./maquina/
    === RUN   TestRemoveSubviewPadreFalsoB7
        vistas2d_test.go:436: falso-padre: boton(160,122)=#08A17BFF ventana-subs=[16948 16432 16952]
    --- PASS: TestRemoveSubviewPadreFalsoB7 (0.00s)
    === RUN   TestReAddSubviewMismoPadreB7
        vistas2d_test.go:471: re-add: comun(40,30)=#E91B47FF subs=[16948 16952 16432]
    --- PASS: TestReAddSubviewMismoPadreB7 (0.00s)
    PASS
    ok  	nucleo/maquina	0.008s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.145s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B8 (2026-12-10, misma rama, sin push; commits `f753ebe`
  fuente+pintor, `3e74213` tests — este handoff va en el siguiente):

  - Fuente propia (`maquina/fuente2d.go`): tabla 5x7 dibujada en
    código (`map[rune][7]string`, `#`/`.`), PROCEDENCIA declarada en
    cabecera: ningún fichero de fuente de terceros ni asset
    descargado. Cubre espacio, `-`/`+`, dígitos 0-9 y las letras de
    los fixtures (H U P I, a c d e i k l m n o r s t u); extensible
    con una entrada por carácter; sin entrada = avanza en blanco.
  - Pintado (`maquina/vistas2d.go`): `Texto` (UILabel, pegado a la
    izquierda con padding 2·escala) y `Titulo` (UIButton, centrado
    horizontal), ambos centrados en vertical, escala 2 si todo cabe
    a escala 2 en el rect (si no 1) y recorte estricto al rect y al
    buffer. Color de texto fijo blanco opaco `ColorTexto2D`
    (declarado, no de UIKit). Mismas reglas de oculto efectivo y
    ventana que B6/B7. Como el pintor ya está cableado vía C4 en
    main, con jerarquía el texto ahora SÍ se presenta; sin jerarquía
    (IPA) no cambia nada (ningún llamante nuevo en esta rama).
  - Ajuste B5 justificado: el centro del botón de HelloUIKit
    (160,122) pasó de fondo `#099B23FF` a glifo blanco `#FFFFFFFF`
    (cae en la `l` centrada de «Pulsa») y el buffer-del-host igual;
    el centro del botón del Contador (160,122) sigue siendo fondo
    (hueco entre vástagos de la `m`). Todo lo demás del volcado B5
    queda idéntico (vista, esquinas de etiqueta, ventana de color).
  - Volcado literal de texto:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPintarTextoHelloB8|TestPintarTextoContadorB8|TestPintarTextoRecorteB8|TestFuente2DCoberturaB8' -v ./maquina/
    === RUN   TestFuente2DCoberturaB8
    --- PASS: TestFuente2DCoberturaB8 (0.00s)
    === RUN   TestPintarTextoHelloB8
        texto_b8_test.go:80: texto Hello: etiqueta tinta=456 fondo=10744, boton tinta=252 fondo=4148 (456 desde B9; el volcado B8 original decía 400/10800)
    --- PASS: TestPintarTextoHelloB8 (0.00s)
    === RUN   TestPintarTextoContadorB8
        texto_b8_test.go:96: texto Contador: cero(26,33)=#FFFFFFFF i(128,118)=#FFFFFFFF
    --- PASS: TestPintarTextoContadorB8 (0.00s)
    === RUN   TestPintarTextoRecorteB8
        texto_b8_test.go:136: recorte: 39 px de glifo, todos dentro de [10 10 20 14]
    --- PASS: TestPintarTextoRecorteB8 (0.00s)
    PASS
    ok  	nucleo/maquina	0.013s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.131s
    ok  	nucleo/loader	0.002s
    ```

  - Limitaciones restantes: cobertura de caracteres limitada a la
    tabla (sin entrada = blanco que avanza); escala entera 1/2 sin
    suavizado; `scale` de UIScreen sigue fijo en 1 (la fuente no
    escala con perfiles @2x/@3x todavía).

- Condiciones del crítico B8 (commits `7ffb6e7` fix, `dc585a8`
  tests; este handoff va en el siguiente):

  - 1) Carácter sin tabla PINTADO (`TestPintarCaracterSinTablaB8`):
    con «ΩH», Ω no pinta ni un píxel de tinta en su celda y la `H`
    aparece desplazada exactamente una celda de avance (12 px a
    escala 2) respecto a pintar «H» a secas. El avance por índice de
    runa ya era el declarado: el test lo fija, sin cambio de código
    para este punto.
  - 2) Borde padding/escala 2 (`TestPintarBordePaddingEscalaB8`):
    antes del fix el test caía (rect de ancho exactamente el texto a
    escala 2 → inicio en rx0+4 amputaba la cola). Decisión fijada:
    **el padding cuenta en el «cabe»** cuando no es centrada —si el
    texto a escala 2 más el padding 2·escala no cabe en el rect, se
    baja a escala 1 y se lee entero— porque amputar es peor que ir
    más pequeño (semántica UILabel de una línea que trunca es la
    alternativa descartada aquí: nuestro texto se lee entero
    siempre que quepa a escala 1). Centrada no lleva padding y no
    cambia. Volcado B5 idéntico donde había texto (etiqueta
    `tinta=456` sin cambios desde B9: su rect sobra para padding+escala 2).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPintarCaracterSinTablaB8|TestPintarBordePaddingEscalaB8' -v ./maquina/
    === RUN   TestPintarCaracterSinTablaB8
    --- PASS: TestPintarCaracterSinTablaB8 (0.00s)
    === RUN   TestPintarBordePaddingEscalaB8
        texto_b8_test.go:184: borde-padding: H(12,16)=#FFFFFFFF a(31,18)=#FFFFFFFF
    --- PASS: TestPintarBordePaddingEscalaB8 (0.00s)
    PASS
    ok  	nucleo/maquina	0.010s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.163s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B9 (2026-12-10, misma rama, sin push; commits `c819a48`
  escala+pintado, `c5bddf7` tests — este handoff va en el siguiente):

  - Separación puntos/píxeles (`maquina/uiscreen.go`): lo que fija
    `ConfigurarPantalla` (gl.go) son PÍXELES del dispositivo; la
    escala del perfil (`EscalaPantalla`, 0=sin declarar→1, válida
    1/2/3) convierte: `bounds`/`applicationFrame` responden en
    PUNTOS (píxeles/escala) como hasta ahora, `scale` devuelve la
    escala efectiva y `DimensionesPixelesPantalla()` da el lienzo en
    píxeles. Nuevo `ConfigurarPerfilPantalla(anchoPx, altoPx, escala)`
    (delega en `ConfigurarPantalla` + escala) y
    `ConfigurarEscalaPantalla` (inválida se ignora). Sin declarar,
    escala 1 y todo queda como estaba (320x480 por defecto,
    768x1024 del engine sin cambios).
  - Pintado escalado (`maquina/vistas2d.go`): nueva
    `PintarJerarquiaEnEscala(destino, anchoPx, altoPx, j, escala)`
    (entero truncado ≥1, NaN/<1 → 1); `PintarJerarquiaEn` delega con
    escala 1 (firma intacta para C4) y `PintarVistas2D` (misma firma)
    usa la escala del perfil del HLE. Rects y glifos 5x7 se escalan
    en bloques enteros sin suavizado (bloque = escalaTexto ×
    escalaPantalla), recorte al rect en píxeles y al buffer.
    `RenderizarVistas()` dimensiona en píxeles del perfil.
  - Volcado a escala 2 (literal):

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestUIScreenEscalaDispatchB9|TestPintarEscala2B9|TestPintarJerarquiaEscalaManualB9' -v ./maquina/
    === RUN   TestUIScreenEscalaDispatchB9
    --- PASS: TestUIScreenEscalaDispatchB9 (0.00s)
    === RUN   TestPintarEscala2B9
        escala_b9_test.go:88: escala2: vista(10,10)=#EE0E20FF H(48,66)=#FFFFFFFF boton(320,244)=#FFFFFFFF esquina(224,204)=#099B23FF
    --- PASS: TestPintarEscala2B9 (0.00s)
    === RUN   TestPintarJerarquiaEscalaManualB9
        escala_b9_test.go:143: manual escala2: hijo(24,24)=#20522BFF ventana(10,10)=#0DBFABFF
    --- PASS: TestPintarJerarquiaEscalaManualB9 (0.00s)
    PASS
    ok  	nucleo/maquina	0.010s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.119s
    ok  	nucleo/loader	0.002s
    ```

  - Con scale=1 el volcado B5/B8 queda idéntico (mismos píxeles
    clave en la suite). Sin tocar `gl*.go`: C3/C4 ya llama a
    `PintarVistas2D` en main; con perfil retina declarado por el
    host, el mismo buffer del framebuffer recibe la versión
    escalada sin cambiar la firma.

- Entrega B10 (2026-12-10, misma rama, sin push; commits `577085e`
  tabla, `688ddef` tests — este handoff va en el siguiente):

  - Fuente completa a los **95 imprimibles ASCII (32..126)** en
    `maquina/fuente2d.go`: 64 glifos nuevos dibujados en código en el
    mismo estilo 5x7 (31 entradas previas intactas). Declarado en
    cabecera: el avance en blanco sin tinta es SÓLO para fuera del
    rango imprimible (controles/no-ASCII); dentro, todo carácter
    tiene glifo propio (sin aproximaciones inventadas).
  - Tests: cobertura por rango completo 32..126 + recuento == 95
    (`TestFuente2DCobertura95B10`, sin lista a mano); cadena mixta
    «Hola, Mundo! 123» con tinta en posiciones de glifo de H, o, coma,
    M, !, 1 y 3 y avance correcto (hueco entre celdas en fondo);
    recorte y borde-padding de B8-condiciones siguen verdes tal cual.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPintarTextoMixtoB10|TestFuente2DCobertura95B10' -v ./maquina/
    === RUN   TestFuente2DCobertura95B10
    --- PASS: TestFuente2DCobertura95B10 (0.00s)
    === RUN   TestPintarTextoMixtoB10
        texto_b8_test.go:175: mixto: H(14,13)=#FFFFFFFF coma(66,21)=#FFFFFFFF M(86,13)=#FFFFFFFF !(150,13)=#FFFFFFFF 1(174,13)=#FFFFFFFF 3(196,13)=#FFFFFFFF
    --- PASS: TestPintarTextoMixtoB10 (0.00s)
    PASS
    ok  	nucleo/maquina	0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.498s
    ok  	nucleo/loader	0.021s
    ```

  - Sin regresión: volcados B5/B8/B9 idénticos donde aplica (suite
    completa verde lo prueba: mismos píxeles clave en los tests de
    pintado previos; las entradas previas de la tabla no cambian).

- Entrega B11 (2026-12-10, misma rama, sin push; commits `b35b839`
  modelo+pintor, `9e1d51c` tests — este handoff va en el siguiente):

  - Modelo: `VistaUI.NumeroLineas` + `setNumberOfLines:`/
    `numberOfLines` en el HLE (`maquina/dyld.go`): defecto 1 (las
    vistas creadas nacen en 1), `setNumberOfLines:0` de UIKit se
    guarda como ilimitado (-1) y el getter lo devuelve como 0.
    El contrato `VistaPlana.NumeroLineas` lo expone tal cual
    (0 = sin declarar → el pintor lo trata como 1).
  - Pintado multilínea (`maquina/vistas2d.go`): segmentos por `\n`
    siempre respetados; en modo multilínea (>1 o ilimitado) ajuste
    por palabras al ancho interior (padding incluido en el «cabe»
    de B8-condiciones también por línea: la escala 2 se elige si la
    palabra más ancha cabe con padding). Palabra más larga que la
    línea: va sola y se recorta por la derecha, sin desbordar.
    Interlineado declarado en constante `interlineado2D = 1`
    (unidades de glifo): alto de línea = (7+1)·escala, bloque
    centrado en vertical y recorte por píxel al rect (las líneas
    que no caben quedan recortadas fuera). Con numberOfLines
    efectivo 1 el camino es el de B8/B10 byte a byte (el volcado
    previo no cambia: suite completa verde lo prueba).
  - Tests (`maquina/multiline_b11_test.go`): wrap con segunda línea
    donde toca según el ancho, `\n` explícito (incluida línea vacía
    intermedia), palabra larga recortada sin tinta fuera del rect,
    altura insuficiente con recorte vertical, y dispatch
    setter/getter sobre la etiqueta real del Contador. Volcado:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPintarWrapB11|TestPintarSaltoExplicitoB11|TestPintarPalabraLargaRecorteB11|TestPintarAlturaInsuficienteB11|TestNumberOfLinesDispatchB11' -v ./maquina/
    === RUN   TestPintarWrapB11
        multiline_b11_test.go:54: wrap: H(14,15)=#FFFFFFFF M(14,31)=#FFFFFFFF u(26,35)=#FFFFFFFF o(64,35)=#FFFFFFFF hueco(14,29)=#20522BFF
    --- PASS: TestPintarWrapB11 (0.00s)
    === RUN   TestPintarSaltoExplicitoB11
        multiline_b11_test.go:73: salto-explicito: M(14,31)=#FFFFFFFF M3(14,49)=#FFFFFFFF
    --- PASS: TestPintarSaltoExplicitoB11 (0.00s)
    === RUN   TestPintarPalabraLargaRecorteB11
        multiline_b11_test.go:93: palabra-larga: S(13,16)=#FFFFFFFF
    --- PASS: TestPintarPalabraLargaRecorteB11 (0.00s)
    === RUN   TestPintarAlturaInsuficienteB11
        multiline_b11_test.go:115: altura-insuficiente: H(12,10)=#FFFFFFFF M(12,18)=#FFFFFFFF
    --- PASS: TestPintarAlturaInsuficienteB11 (0.00s)
    === RUN   TestNumberOfLinesDispatchB11
    --- PASS: TestNumberOfLinesDispatchB11 (0.00s)
    PASS
    ok  	nucleo/maquina	0.025s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.136s
    ok  	nucleo/loader	0.002s
    ```
  - Limitación declarada: en modo multilínea los espacios repetidos
    se colapsan a uno (`strings.Fields` para el wrap); el modo
    1-línea conserva el texto tal cual carácter a carácter.

- Condición del crítico B11 (commit `4dcc8be`, sólo test): el doble
  espacio queda fijado en ambos modos por
  `TestPintarDobleEspacioB11` («Hola  Mundo»): en 1 línea el segundo
  espacio ocupa su celda (fondo en (74,13)) y la `M` empieza una
  celda más tarde (tinta en (86,13)); en multilínea ilimitado se
  colapsa a un espacio y la `M` va en (74,13). El comportamiento real
  coincide con lo declarado arriba: ningún defecto destapado, sin
  cambio de código. Salidas:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPintarDobleEspacioB11' -v ./maquina/
    === RUN   TestPintarDobleEspacioB11
        multiline_b11_test.go:182: doble-espacio: 1linea M(86,13)=#FFFFFFFF fondo(74,13)=#20522BFF | multi M(74,13)=#FFFFFFFF fondo(86,13)=#20522BFF
    --- PASS: TestPintarDobleEspacioB11 (0.00s)
    PASS
    ok  	nucleo/maquina	0.073s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.595s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B12 (2026-12-10, misma rama, sin push; commits `7e0fcc6`
  modelo+pintado, `132a4ed` tests — este handoff va en el siguiente):

  - Modelo UITextField con la misma fidelidad que UILabel/UIButton:
    `VistaUI.Placeholder/PlaceholderPtr/Secure`, casos
    `setPlaceholder:`/`placeholder` y `setSecureTextEntry:`/
    `isSecureTextEntry` en `maquina/dyld.go` (alloc/initWithFrame:/
    setText:/text ya eran genéricos de vista). Secure NO cambia el
    valor guardado, sólo la pintura. Contrato: `VistaPlana.
    Placeholder/Secure` copiados en `InstantaneaVistas`.
  - Pintado (`maquina/vistas2d.go`), siempre una línea: con texto
    real se pinta el texto —o tantos `•` (U+2022, única entrada
    no-ASCII deliberada de la tabla 5x7 en `fuente2d.go`) como
    caracteres si Secure— y un cursor básico tras el último
    carácter visible, recortado al rect del campo. Vacío: se pinta
    el placeholder tal cual (también en seguro) y SIN cursor
    (declarado: sin parpadeo ni selección en este modelo; el cursor
    complicaba el recorte junto al placeholder y se dejó fuera en
    ese caso, no en el de texto real).
  - Tests (`maquina/textfield_b12_test.go`): dispatch completo sobre
    instancia del modelo vía `_objc_msgSend` (alloc, setText/text,
    setPlaceholder/placeholder, secure on/off con el valor intacto)
    y píxeles de puntos/placeholder/texto/cursor en las coordenadas
    de la alineación de B8. UILabel no cambia (suite completa verde
    lo prueba: volcados B8/B11 idénticos).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTextField|TestPintarTextField' -v ./maquina/
    === RUN   TestTextFieldDispatchB12
    --- PASS: TestTextFieldDispatchB12 (0.00s)
    === RUN   TestPintarTextFieldSecureB12
        textfield_b12_test.go:117: secure: punto(18,29)=#FFFFFFFF fondo-letra(16,27)=#17A5ECFF cursor(98,25)=#FFFFFFFF
    --- PASS: TestPintarTextFieldSecureB12 (0.00s)
    === RUN   TestPintarTextFieldPlaceholderB12
        textfield_b12_test.go:144: placeholder/plano: C(16,23)=#FFFFFFFF cursor-ausente(74,25)=#17A5ECFF s(16,27)=#FFFFFFFF cursor(98,25)=#FFFFFFFF
    --- PASS: TestPintarTextFieldPlaceholderB12 (0.00s)
    PASS
    ok  	nucleo/maquina	0.005s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.408s
    ok  	nucleo/loader	0.004s
    ```

- Condiciones del crítico B12 (commit `f47ed1f`, tests + comentario;
  sin defecto de código destapado):

  - 1) Conteo completo de puntos en secure: asertados el 7.º punto
    (`(90,29)` con tinta) y el 8.º ausente (`(102,29)` en fondo del
    campo) para «secreto» (7 caracteres). El recuento real coincide
    con el modelo: sin corrección.
  - 2) Placeholder desaparece con texto: `(16,23)` (la `C` de
    «Clave») pasa a fondo del campo cuando hay texto real.
  - 3) Recorte de cursor (`TestPintarCursorRecorteB12`): rect de
    88 pt → el cursor cae entero fuera y no pinta (manda la ventana
    en x=98); rect de 89 pt → sólo cabe su primera columna (x=98
    con tinta, x=99 ya es ventana); barrido completo sin ningún
    píxel de tinta fuera del rect en ambos casos. La intersección
    con `rectPx` de B12 ya lo cumplía: el test lo fija.
  - 4) Cabecera de `fuente2d.go` corregida: declara la excepción `•`
    (única entrada no-ASCII deliberada, para secure) y que el avance
    en blanco sin tinta es para todo carácter sin entrada.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTextField|TestPintarTextField|TestPintarCursorRecorteB12' -v ./maquina/
    === RUN   TestTextFieldDispatchB12
    --- PASS: TestTextFieldDispatchB12 (0.00s)
    === RUN   TestPintarTextFieldSecureB12
        textfield_b12_test.go:125: secure: punto(18,29)=#FFFFFFFF fondo-letra(16,27)=#17A5ECFF cursor(98,25)=#FFFFFFFF
    --- PASS: TestPintarTextFieldSecureB12 (0.00s)
    === RUN   TestPintarTextFieldPlaceholderB12
        textfield_b12_test.go:157: placeholder/plano: C(16,23)=#FFFFFFFF cursor-ausente(74,25)=#17A5ECFF s(16,27)=#FFFFFFFF cursor(98,25)=#FFFFFFFF
    --- PASS: TestPintarTextFieldPlaceholderB12 (0.00s)
    === RUN   TestPintarCursorRecorteB12
        textfield_b12_test.go:196: cursor-recorte: fuera(98,25)=#0DBFABFF parcial(98,25)=#FFFFFFFF borde(99,25)=#0DBFABFF
    --- PASS: TestPintarCursorRecorteB12 (0.00s)
    PASS
    ok  	nucleo/maquina	0.006s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.893s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B13 (2026-12-10, misma rama, sin push; commits `5428436`
  modelo+pintado, `ba1a392` tests — este handoff va en el siguiente):

  - Modelo UIScrollView (`maquina/dyld.go`, campos en `VistaUI` y
    contrato `VistaPlana`): `setContentSize:`/`contentSize` (sret),
    `setContentOffset:`/`contentOffset` (sret) con clamp UIKit
    `offset ∈ [0, max(0, contenido − bounds)]` por eje,
    `setScrollEnabled:`/`isScrollEnabled` (defecto YES). Decisión
    fijada por test: con `scrollEnabled=false` el offset
    programático SÍ se aplica (como en UIKit real, donde el flag
    sólo bloquea el scroll de usuario), siempre con clamp.
  - Pintado (`maquina/vistas2d.go`): transformada por cadena de
    scrolls ancestros —hijos desplazados por −contentOffset
    acumulado y recortados por píxel a la intersección de los
    viewports de esos scroll (fondo, texto y cursor)—, respetando
    oculto efectivo/ventana de B6/B7. Sin scrolls ancestros el clip
    es el buffer entero: volcados B5–B12 idénticos.
  - Tests (`maquina/scrollview_b13_test.go`): dispatch completo con
    clamp en ambos bordes (negativo→0, exceso→máx) y offset
    programático deshabilitado; píxeles con offset en posiciones
    exactas y barrido sin tinta fuera del viewport.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestScrollViewDispatchB13|TestPintarScrollDesplazaYRecortaB13' -v ./maquina/
    === RUN   TestScrollViewDispatchB13
    --- PASS: TestScrollViewDispatchB13 (0.00s)
    === RUN   TestPintarScrollDesplazaYRecortaB13
        scrollview_b13_test.go:138: scroll: H(24,43)=#FFFFFFFF fondo(54,43)=#20522BFF H2(24,108)=#FFFFFFFF scroll(110,30)=#C7D140FF
    --- PASS: TestPintarScrollDesplazaYRecortaB13 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.139s
    ok  	nucleo/loader	0.002s
    ```

- Condiciones del crítico B13 (commit `3189bb3`, tests + comentario
  en `dyld.go`; sin cambio de comportamiento):

  - 1) Contenido < bounds fijado ejecutado por dispatch+sret:
    contenido 50x30 en bounds 100x40 ⇒ `setContentOffset:` clampea
    a (0,0) (el `max(0, contenido−bounds)` ya lo hacía).
  - 2) Dos UIScrollView anidados (outer→inner→hijo, offsets
    (20,10) y (15,25)): la tinta cae en la posición acumulada exacta
    (`H` en (29,38) = suma de ambos offsets) y el barrido completo
    no encuentra tinta fuera de la intersección de ambos viewports.
  - 3) Encoger tras fijar — semántica ELEGIDA y declarada en
    `setContentSize:` (`dyld.go`): **(b) sólo se clampea al fijar el
    offset**; encoger el contenido no re-clampea un offset ya fijado
    (puede exceder el máximo hasta el siguiente `setContentOffset:`,
    que sí clampea al nuevo máximo). El pintor desplaza por el
    offset almacenado tal cual, coherente con el getter (fijado por
    test en ambos niveles: (50,160) persiste tras encoger a 120x50
    y la `H` se pinta desplazada por él).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestScrollContenidoMenorQueBoundsB13|TestPintarScrollsAnidadosB13|TestScrollEncogerTrasFijarB13' -v ./maquina/
    === RUN   TestScrollContenidoMenorQueBoundsB13
    --- PASS: TestScrollContenidoMenorQueBoundsB13 (0.00s)
    === RUN   TestPintarScrollsAnidadosB13
        scrollview_b13_test.go:223: anidados: H(29,38)=#FFFFFFFF inner(15,25)=#802027FF
    --- PASS: TestPintarScrollsAnidadosB13 (0.00s)
    === RUN   TestScrollEncogerTrasFijarB13
        scrollview_b13_test.go:268: encoger: H-desplazada(14,13)=#FFFFFFFF
    --- PASS: TestScrollEncogerTrasFijarB13 (0.00s)
    PASS
    ok  	nucleo/maquina	0.009s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.125s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B14 (2026-12-10, misma rama, sin push; commits `96a54ce`
  modelo+pintado, `7d39beb` tests — este handoff va en el siguiente):

  - Modelo UISwitch (`VistaUI.SwitchOn`, defecto NO): despacho real
    `setOn:animated:`/`setOn:`/`isOn`/`on` en `maquina/dyld.go`
    (alloc/initWithFrame: genéricos de vista; el rect por defecto de
    UIKit ~51x31 pt lo aporta la app vía initWithFrame:, como en el
    resto de controles). La animación se ignora DECLARADO: el estado
    cambia al instante, sin temporizador. Contrato:
    `VistaPlana.SwitchOn`.
  - Pintado (`maquina/vistas2d.go`): el fondo del rect es el track
    (color derivado B5 `ColorVista2D`, no de UIKit) y el thumb un
    cuadrado blanco (`ColorTexto2D`) del alto del rect (válido para
    rects UISwitch w≥h; con h>w el thumb no es cuadrado —precisión del
    crítico B14—), a la
    izquierda en off y pegado a la derecha en on, recortado al
    viewport como el resto. Correspondencia de colores declarada
    en el código del pintor.
  - Fuera de alcance DECLARADO: el toque sobre el switch no se
    modela (nuestro hit-test despacha `Botones`/UIControl; forzar
    UISwitch ahí habría mezclado dos sistemas). El estado se fija
    por `setOn:` programático, que es lo que el dispatch prueba.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestSwitchDispatchB14|TestPintarSwitchB14' -v ./maquina/
    === RUN   TestSwitchDispatchB14
    --- PASS: TestSwitchDispatchB14 (0.00s)
    === RUN   TestPintarSwitchB14
        switch_b14_test.go:87: switch: off(25,50)=#FFFFFFFF track(115,50)=#ADCFBEFF | on(115,50)=#FFFFFFFF track(25,50)=#ADCFBEFF
    --- PASS: TestPintarSwitchB14 (0.00s)
    PASS
    ok  	nucleo/maquina	0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.148s
    ok  	nucleo/loader	0.002s
    ```

  - Oculto y ventana no visible respetados como en B6/B7 (testeado:
    oculto deja ver la ventana debajo; sin ventana visible, nada).
    UILabel y resto de volcados previos idénticos (suite verde).

- Entrega B15 (2026-12-10, misma rama, sin push; commits `f53e6a8`
  hit-test, `5c2a765` tests — este handoff va en el siguiente):

  - Toque sobre UISwitch en el sistema de hit-test existente:
    `despacharSwitchUIKit` se llama DESPUÉS de
    `despacharBotonUIKit` en ambos caminos (`touchesEnded` directo e
    idle), así que un botón solapado sobre el switch gana el toque
    (precedencia fijada por test). Dentro del rect efectivo
    (descontados los contentOffset de scroll ancestros): alterna
    on/off y consume el evento; fuera, oculto (propio o por
    ancestro) o ventana no/clave distinta: sin cambio y el toque
    sigue su camino a la vista. Target/action del switch modelados
    (`SwitchTarget/SwitchAccion` vía el mismo `addTarget:action:
    forControlEvents:` que los botones): al alternar se despacha la
    acción si hay IMP, estilo UIControl; sin IMP el toggle vale igual.
  - Defecto destapado por el test y corregido en general:
    `botonAlcanzable` no miraba el oculto PROPIO de la vista (los
    botones lo cubrían con su chequeo previo de `BotonUI.Oculto`);
    un UISwitch oculto alternaba. Ahora el helper devuelve false si
    `vista.Oculto`, con B2/B6/B7 en verde.
  - Pintado tras el toque verificado en píxeles (thumb en el extremo
    opuesto tras alternar).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestToqueSwitch|TestSwitchDispatch|TestPintarSwitch' -v ./maquina/
    === RUN   TestSwitchDispatchB14
    --- PASS: TestSwitchDispatchB14 (0.00s)
    === RUN   TestPintarSwitchB14
        switch_b14_test.go:87: switch: off(25,50)=#FFFFFFFF track(115,50)=#ADCFBEFF | on(115,50)=#FFFFFFFF track(25,50)=#ADCFBEFF
    --- PASS: TestPintarSwitchB14 (0.00s)
    === RUN   TestToqueSwitchAlternaB15
        switch_b15_test.go:57: toque-switch: on(115,50)=#FFFFFFFF off-track(25,50)=#ADCFBEFF
    --- PASS: TestToqueSwitchAlternaB15 (0.00s)
    === RUN   TestToqueSwitchOcultoOVentanaB15
    --- PASS: TestToqueSwitchOcultoOVentanaB15 (0.00s)
    === RUN   TestToqueSwitchAccionYPrecedenciaB15
    --- PASS: TestToqueSwitchAccionYPrecedenciaB15 (0.00s)
    === RUN   TestToqueSwitchEnScrollB15
    --- PASS: TestToqueSwitchEnScrollB15 (0.00s)
    PASS
    ok  	nucleo/maquina	0.006s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.154s
    ok  	nucleo/loader	0.006s
    ```

- Condición del crítico B15 (commits `78b88c4` fix, `47b2a98`
  test — este handoff va en el siguiente): confirmado por test
  rojo→verde. `despacharSwitchUIKit` desplazaba por contentOffset
  pero nunca comprobaba el VIEWPORT: un switch con el rect efectivo
  fuera del viewport del scroll alternaba al tocar esa zona
  invisible. Arreglo espejo del pintor (`transformadaDe`): la cadena
  de ancestros se recorre de arriba abajo acumulando offsets y
  exigiendo que el punto caiga en TODOS los viewports ya
  desplazados de los scroll ancestros. Test
  `TestToqueSwitchFueraDeViewportB15`: dentro del viewport alterna
  (control positivo, ya cubierto en B15) y en su posición efectiva
  fuera (x=115 ≥ borde 100) no alterna y el toque llega a la vista.
  Limitación separada DECLARADA (no corregida aquí): los BOTONES en
  scroll tienen el hueco hermano más amplio —`despacharBotonUIKit`
  ni siquiera desplaza por contentOffset—; arreglarlo exige el
  mismo tratamiento completo (desplazamiento+viewport), no es el
  defecto de una línea del switch, y queda fuera de esta condición.

  ```
  $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestToqueSwitchFueraDeViewportB15' -v ./maquina/
  === RUN   TestToqueSwitchFueraDeViewportB15
      switch_b15_test.go:196: viewport: dentro-alterna=true fuera-del-viewport=true
  --- PASS: TestToqueSwitchFueraDeViewportB15 (0.00s)
  PASS
  ok  	nucleo/maquina	0.006s
  $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
  ok  	nucleo/maquina	0.129s
  ok  	nucleo/loader	0.003s
  ```

- Entrega B16 (2026-12-10, misma rama, sin push; commits `2eb91e2`
  hit-test, `ea4c869` tests — este handoff va en el siguiente):
  cierra la limitación declarada en B15-condiciones.

  - Helper compartido `transformadaScrollHit` en `maquina/dyld.go`:
    desplazamiento acumulado y viewports ya desplazados de los
    UIScrollView ancestros de una vista (espejo de `transformadaDe`
    del pintor). Lo usan `despacharSwitchUIKit` (sustituye su paseo
    inline, misma semántica) y `despacharBotonUIKit`: el botón se
    comprueba contra su rect EFECTIVO y el punto debe caer en la
    intersección de todos los viewports, además de
    `botonAlcanzable`. Sin `VistaUI` para el botón no hay cadena
    conocida: (0,0,nil), comportamiento previo intacto.
  - Tests (`maquina/boton_scroll_b16_test.go`): botón en scroll con
    offset —toque en su posición efectiva pintada SÍ despacha su
    acción (y el pintado confirma la misma geometría), toque en la
    posición sin desplazar NO (llega a la vista), y toque efectivo
    fuera del viewport NO despacha (control dentro del viewport sí).
    Sin scroll, la suite B2/B6/B7 es el control sin regresión.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestBotonEnScroll|TestBotonFueraDeViewport' -v ./maquina/
    === RUN   TestBotonEnScrollDespachaEnPosicionEfectivaB16
        boton_scroll_b16_test.go:55: boton-scroll: efectivo-despacha PC=0x7000 pintado(31,61)=#16A1B4FF
    --- PASS: TestBotonEnScrollDespachaEnPosicionEfectivaB16 (0.00s)
    === RUN   TestBotonFueraDeViewportScrollNoDespachaB16
        boton_scroll_b16_test.go:81: boton-viewport: dentro PC=0x7000 fuera PC=0x7100
    --- PASS: TestBotonFueraDeViewportScrollNoDespachaB16 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.143s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B17 (2026-12-10, misma rama, sin push; commit `980af05`,
  sólo tests —este handoff va en el siguiente—): sin divergencia
  destapada; precedencia y helper ya eran correctos.

  - `TestCombinadoBotonSobreSwitchScrollB17`: botón solapado sobre
    switch, ambos dentro de un UIScrollView con offset (30,10) —el
    toque en la zona de solape EFECTIVA despacha la acción del
    botón (PC=0x7000) y el switch NO alterna; el toque en la zona
    del switch fuera del botón (con scroll aplicado) SÍ lo alterna.
    La precedencia botón>switch queda fijada ejecutada bajo scroll.
  - `TestTransformadaScrollSinVistaUIB17`: assert directo del helper
    —botón sin `VistaUI` ⇒ `(0,0,nil)` y despacho previo conservado
    (PC=0x7000); objeto desconocido ⇒ `(0,0,nil)`; switch sin scroll
    ancestro ⇒ `(0,0,nil)`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestCombinadoBotonSobreSwitchScrollB17|TestTransformadaScrollSinVistaUIB17' -v ./maquina/
    === RUN   TestCombinadoBotonSobreSwitchScrollB17
        combinado_b17_test.go:47: combinado: solape PC=0x7000 switchOn=false
        combinado_b17_test.go:54: combinado: zona-switch alterna=true
    --- PASS: TestCombinadoBotonSobreSwitchScrollB17 (0.00s)
    === RUN   TestTransformadaScrollSinVistaUIB17
    --- PASS: TestTransformadaScrollSinVistaUIB17 (0.00s)
    PASS
    ok  	nucleo/maquina	0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.147s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B18 (2026-12-11, misma rama, sin push; commits `6bec202`
  modelo+pintado, `325a24b` tests —este handoff va en el siguiente):

  - Despacho real vía `_objc_msgSend` reutilizando el camino de
    recursos existente (`recursoPara` sobre `Recursos` cargados del
    bundle, el mismo que `fopen`): `imageNamed:` (nombre → PNG del
    bundle), `dataWithBytes:length:` + `imageWithData:`/
    `initWithData:` (NSData copiado de memoria emulada), decodificación
    PNG con `image/png` de la stdlib (`maquina/imagen.go`, con
    límites declarados de tamaño). `setImage:`/`image` sobre
    `VistaUI.Imagen`. Sin sistema de recursos paralelo.
  - Semántica de fallo DECIDIDA y fijada por test: recurso ausente o
    PNG corrupto ⇒ `imageNamed:`/`imageWithData:` devuelven nil (0)
    con evento Diag visible (`no existe` / `corrupto`), nunca éxito
    silencioso; `setImage:nil` limpia la imagen (fondo de vista) y
    `setImage:` con objeto desconocido deja `ImagenError` registrado
    en la vista + Diag, sin imagen.
  - Pintado (`maquina/vistas2d.go`): la imagen se escala al rect por
    muestreo de bloques enteros sin suavizado
    (`src = (dst-rect0)*tamImg/tamRect`), recortada al rect efectivo
    y al clip de viewport/scroll como el resto; copia RGBA tal cual
    (sin mezcla alfa, declarado). Sin imagen: fondo de vista
    derivado como hasta ahora (declarado).
  - Volcado literal (PNG 2x2 generado por código en el test, sin
    assets de terceros):

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestImageViewDispatchB18|TestPintarImageViewB18' -v ./maquina/
    === RUN   TestImageViewDispatchB18
    --- PASS: TestImageViewDispatchB18 (0.00s)
    === RUN   TestPintarImageViewB18
        imagenview_b18_test.go:160: imagen: (20,20)=#FF0000FF (119,20)=#00FF00FF (20,69)=#0000FFFF (119,69)=#FFFFFFFF centro(70,45)=#FFFFFFFF
    --- PASS: TestPintarImageViewB18 (0.00s)
    PASS
    ok  	nucleo/maquina	0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.161s
    ok  	nucleo/loader	0.004s
    ```

- Condiciones del crítico B18 (commits `364ef1c` fix, `09bc271`
  tests —este handoff va en el siguiente):

  - 1) `initWithData:` corrupto devolvía el receptor con Diag pero
    sin imagen ni nil, sin ningún test. Corregido: corrupto ⇒ nil
    (0) con Diag, como `imageWithData:`; válido ⇒ receptor con
    imagen cargada. Tests de éxito y corrupto vía `_objc_msgSend`
    en `TestImageViewDispatchB18`.
  - 2) Recorte de imagen fijado ejecutado
    (`TestPintarImagenRecorteB18`): imagen parcialmente fuera del
    viewport de un scroll ancestro y fuera del buffer — barrido
    completo sin píxeles de la imagen fuera de
    rect∩clip∩buffer (el código ya recortaba en `pintarImagen2D`).
  - 3) Getter `image` honesto tras desconocido: tras
    `setImage:0x7777` devuelve 0 (nil) si no hay imagen válida, no
    el puntero bogus registrado; el error queda en `ImagenError`.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestImageViewDispatchB18|TestPintarImageViewB18|TestPintarImagenRecorteB18' -v ./maquina/
    === RUN   TestImageViewDispatchB18
    --- PASS: TestImageViewDispatchB18 (0.00s)
    === RUN   TestPintarImageViewB18
        imagenview_b18_test.go:187: imagen: (20,20)=#FF0000FF (119,20)=#00FF00FF (20,69)=#0000FFFF (119,69)=#FFFFFFFF centro(70,45)=#FFFFFFFF
    --- PASS: TestPintarImageViewB18 (0.00s)
    === RUN   TestPintarImagenRecorteB18
        imagenview_b18_test.go:247: recorte-scroll: rojo(25,25)=#FF0000FF
        imagenview_b18_test.go:268: recorte-buffer: (85,85)=#FF0000FF (99,99)=#FF0000FF
    --- PASS: TestPintarImagenRecorteB18 (0.00s)
    PASS
    ok  	nucleo/maquina	0.008s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.135s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B19 (2026-12-11, misma rama, sin push; commits `10583e0`
  modelo+pintado, `5af7e93` tests —este handoff va en el siguiente):

  - Modelo (`maquina/dyld.go`, `frameworks.go`, contrato en
    `vistas.go`): `UINavigationBar.navigationItem` perezoso único por
    barra (`setNavigationItem:` también), `UINavigationItem` con
    `setTitle:`/`title`, y laterales `setLeftBarButtonItem:`/
    `setRightBarButtonItem:` (+getters) como **botones UIButton del
    sistema existente** (sin sistema paralelo): al asignarlos ocupan
    su hueco de `anchoSlotNav`=60 pt en el rect de la barra, cuelgan
    de ella en la jerarquía (oculto/scroll heredados) y despachan su
    target/action por el hit-test de botones de B2/B15. Limitación
    declarada: el hueco se fija al asignar; mover la barra después
    no reubica los huecos.
  - Pintado (`maquina/vistas2d.go`): fondo de barra derivado B5
    (no-UIKit, declarado), título del item centrado con la fuente
    5x7, laterales con su título si lo tienen (sin título, sólo su
    fondo —nada falseado—). Barra sin item: fondo sin texto.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestNavBar' -v ./maquina/
    === RUN   TestNavBarDispatchB19
        nav_b19_test.go:114: nav: titulo-A(121,15)=#FFFFFFFF izq-I(15,15)=#FFFFFFFF
        nav_b19_test.go:125: nav: der-D(273,15)=#FFFFFFFF
    --- PASS: TestNavBarDispatchB19 (0.00s)
    === RUN   TestNavBarSinItemB19
    --- PASS: TestNavBarSinItemB19 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.141s
    ok  	nucleo/loader	0.003s
    ```

- Condiciones del crítico B19 (commits `3b7ba48` fix, `44d0f41`
  tests —este handoff va en el siguiente). Dos defectos confirmados,
  corregidos; la afirmación de B19 «el hueco se fija al asignar»
  queda corregida por lo de abajo (el hueco se (re)aplica al entrar
  el item en la barra y al reasignar):

  - 1) Item externo pre-configurado perdía todo: `setTitle:`/
    `setLeft…:`/`setRight…:` sobre un `UINavigationItem` aún no
    registrado eran no-op. Ahora `itemNavDeReceptor` registra el
    item al primer setter si el receptor es de clase
    `UINavigationItem`, y `setNavigationItem:` transfiere título y
    laterales pre-configurados aplicando sus huecos en la barra.
    Test `TestNavItemPreconfiguradoB19` (título `X` pintado y
    lateral despachable tras la asignación tardía).
  - 2) Reasignar/nil no retiraba al anterior: quedaba hijo pintable
    y despachable en el hueco. Ahora reasignar o pasar nil retira al
    anterior de `Subvistas` de la barra y lo marca oculto en ambos
    registros (ni pinta ni despacha; si el mismo botón pasa de un
    lado al otro se limpia el lado origen). Tests
    `TestNavBarReasignaYLimpiaLateralesB19` (el viejo no despacha ni
    pinta; el nuevo sí; nil deja el hueco vacío sin crash).
  - 3) C3: doble `navigationItem` devuelve el MISMO objeto
    (perezoso único, asertado) y lateral sin título pinta sólo su
    fondo (sin texto inventado), ambos en
    `TestNavBarItemUnicoYSinTituloLateralB19`.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestNavItemPreconfiguradoB19|TestNavBarReasignaYLimpiaLateralesB19|TestNavBarItemUnicoYSinTituloLateralB19' -v ./maquina/
    === RUN   TestNavItemPreconfiguradoB19
        navcond_b19_test.go:80: preconfigurado: X(155,15)=#FFFFFFFF
    --- PASS: TestNavItemPreconfiguradoB19 (0.00s)
    === RUN   TestNavBarReasignaYLimpiaLateralesB19
        navcond_b19_test.go:127: reasigna/nil: hueco-vacio(30,22)=#5490D7FF
    --- PASS: TestNavBarReasignaYLimpiaLateralesB19 (0.00s)
    === RUN   TestNavBarItemUnicoYSinTituloLateralB19
        navcond_b19_test.go:162: sin-titulo: lateral(50,32)=#C62635FF titulo(81,25)=#FFFFFFFF
    --- PASS: TestNavBarItemUnicoYSinTituloLateralB19 (0.00s)
    PASS
    ok  	nucleo/maquina	0.005s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.150s
    ok  	nucleo/loader	0.002s
    ```

- Condiciones del crítico B19, 2ª ronda (commits `47db891` fix,
  `b5ae7fb` tests —este handoff va en el siguiente): dos bordes de
  retirada cerrados, ambos con test rojo→verde:

  - 1) `setNavigationItem:nil` o reemplazo por otro item retira los
    laterales del item saliente de la barra (fuera de `Subvistas`,
    ocultos en ambos registros): ni pintan (hueco = fondo de barra)
    ni despachan; los del item nuevo sí si los tiene. Antes sólo se
    sobrescribía `NavItemObj` y seguían colgados.
    (`TestNavBarSetNavigationItemNilYReemplazoB19`, variantes nil y
    reemplazo.)
  - 2) Retirada con barra==nil (lateral pre-configurado en un item
    nunca asignado): `retirarLateralDeBarra` ahora descuella al
    botón de su `Padre` real y oculta su `Vista` independientemente
    de la barra (antes sólo ocultaba `Botones` y su `Vista` podía
    seguir pintable vía jerarquía). Test
    `TestNavLateralPreasignadoNilB19`: tras el nil pre-asignado ni
    pinta (zona = ventana) ni despacha.
  - 3) Píxel del hueco tras reasignar la izquierda asertado en
    `TestNavBarReasignaYLimpiaLateralesB19`: (30,22) es el fondo del
    botón nuevo (`Der`), donde el viejo («Izq») tenía tinta de su
    `z` — el viejo ya no pinta ahí.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestNavBarSetNavigationItemNilYReemplazoB19|TestNavLateralPreasignadoNilB19|TestNavBarReasignaYLimpiaLateralesB19' -v ./maquina/
    === RUN   TestNavBarReasignaYLimpiaLateralesB19
        navcond_b19_test.go:133: reasigna/nil: hueco-vacio(30,22)=#5490D7FF
    --- PASS: TestNavBarReasignaYLimpiaLateralesB19 (0.00s)
    === RUN   TestNavBarSetNavigationItemNilYReemplazoB19
        navcond_b19_test.go:196: item-nil: hueco-vacio(30,22)=#5490D7FF
    --- PASS: TestNavBarSetNavigationItemNilYReemplazoB19 (0.00s)
    === RUN   TestNavLateralPreasignadoNilB19
        navcond_b19_test.go:274: preasignado-nil: zona(30,30)=#FCD918FF
    --- PASS: TestNavLateralPreasignadoNilB19 (0.00s)
    PASS
    ok  	nucleo/maquina	0.034s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.149s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B20 (2026-12-11, misma rama, sin push; commits `af6be95`
  modelo+pintado, `22724b4` tests —este handoff va en el siguiente):

  - Modelo UITabBar/UITabBarItem (`maquina/dyld.go`,
    `frameworks.go`): `arrayWithObjects:` mínimo (NSArray como lista
    de objetos, terminada en nil), `initWithTitle:image:tag:` por
    item, `setBadgeValue:`/`badgeValue`, `setItems:`/`items`,
    `setSelectedItem:`/`selectedItem`/`isSelected` con selección
    EXCLUSIVA (sincronizada al asignar items: queda el primero si el
    anterior sale de la lista) y `setDelegate:` de la barra. El
    toque usa el mismo hit-test que botones/switch
    (`transformadaScrollHit`+viewports+`botonAlcanzable`): orden
    declarado Boton>TabBar>Switch en ambos caminos; al tocar un
    hueco se selecciona en exclusiva y se despacha
    `tabBar:didSelectItem:` al delegate si está modelado.
  - Pintado (`maquina/vistas2d.go`): fondo de barra derivado B5
    (no-UIKit, declarado); huecos repartidos en el ancho con título
    centrado por hueco (5x7) y badge arriba a la derecha; el
    seleccionado lleva el fondo derivado `UITabBarItem` de su objeto
    (distinguible declarado, sin inventar colores UIKit). Sin items:
    sólo fondo, sin texto.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTabBar' -v ./maquina/
    === RUN   TestTabBarDispatchB20
        tabbar_b20_test.go:109: tabbar: Uno-U(36,17)=#FFFFFFFF sel-hueco(5,5)=#29D85BFF badge3(198,3)=#FFFFFFFF
    --- PASS: TestTabBarDispatchB20 (0.00s)
    === RUN   TestTabBarSinItemsB20
    --- PASS: TestTabBarSinItemsB20 (0.00s)
    PASS
    ok  	nucleo/maquina	0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.144s
    ok  	nucleo/loader	0.002s
    ```

- Condiciones del crítico B20 (commits `0bffa89` fix, `b4dcd53`
  tests —este handoff va en el siguiente): bug confirmado del item
  fantasma 0 en `arrayWithObjects:` (0/1 objetos sembraban
  `[R2,R3]` sin filtrar el nil inicial y `setItems:` creaba
  `ItemsTab[0]`, dejando muerta media barra de 1 item), corregido
  en general: la secuencia completa `[R2, R3, pila...]` se corta en
  el PRIMER nil. Además el borde derecho exacto de un hueco
  (`x == borde`) clampea al último índice en vez de descartarse.
  Corrección a la descripción de B20: los items NO son entradas de
  `Botones`; tienen dispatcher propio (`despacharTabBarUIKit`) que
  comparte helpers con botones/switches
  (`transformadaScrollHit`, `botonAlcanzable`).
  Tests ejecutados vía `_objc_msgSend`: longitudes 0/1/2 sin fantasma
  y selección en toda la anchura incluido el borde; getters
  `badgeValue`/`items` por dispatch (no sólo estado interno); toque
  en hueco SIN delegate registrado (selecciona sin crash y sin
  despacho `didSelectItem:`).

  ```
  $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestArrayWithObjectsLongitudesB20|TestTabBarGettersYSinDelegateB20' -v ./maquina/
  === RUN   TestArrayWithObjectsLongitudesB20
  --- PASS: TestArrayWithObjectsLongitudesB20 (0.00s)
  === RUN   TestTabBarGettersYSinDelegateB20
  --- PASS: TestTabBarGettersYSinDelegateB20 (0.00s)
  PASS
  ok  	nucleo/maquina	0.005s
  $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
  ok  	nucleo/maquina	0.138s
  ok  	nucleo/loader	0.002s
  ```

- Entrega B21 (2026-12-11, misma rama, sin push; commits `2bb349a`
  modelo+pintado, `c83128f` tests —este handoff va en el siguiente):

  - Simplificación DECLARADA (sin fingir protocolos): una sola
    sección; las filas las define la app con `setRowTitles:` (setter
    propio de este modelo que toma un NSArray de NSString y lo
    resuelve a títulos ya resueltos; NO es API de UIKit ni hay
    dataSource con callbacks que no existen). Alto de fila constante
    `altoFilaTabla=44` pt.
  - Selección: toque en fila visible ⇒ exclusiva (interna sección
    0), `indexPathForSelectedRow` con `NSIndexPath` modelado
    (`section`/`row`), delegate opcional
    `tableView:didSelectRowAtIndexPath:` despachado si hay IMP
    (mismo patrón que B20); sin delegate la selección vale igual.
    Toque fuera de filas/viewport: sin cambio, sigue a la vista.
    Scroll: la tabla NO implementa scroll propio; el desplazamiento
    lo aporta un UIScrollView ancestro si lo hay (transformada de
    B13, incluido hit-test) y sin ancestro las filas fuera del rect
    se recortan por píxel. Orden de despacho declarado:
    Boton>TabBar>Tabla>Switch.
  - Pintado: filas con su texto 5x7, separador blanco de 1px×escala
    en el borde inferior y fila seleccionada con fondo derivado
    `UITableView#sel` de la tabla (declarado, no de UIKit), recorte
    al rect/viewport como el resto.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTablaDispatchB21|TestPintarTablaB21' -v ./maquina/
    === RUN   TestTablaDispatchB21
    --- PASS: TestTablaDispatchB21 (0.01s)
    === RUN   TestPintarTablaB21
        tabla_b21_test.go:145: tabla: U(24,25)=#FFFFFFFF sel(100,90)=#F6EDE6FF sep(100,53)=#FFFFFFFF fondo(100,40)=#00515AFF
    --- PASS: TestPintarTablaB21 (0.00s)
    PASS
    ok  	nucleo/maquina	0.015s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.710s
    ok  	nucleo/loader	0.070s
    ```

- Condiciones del crítico B21 (commits `c0be584` fix, `69a862f`
  tests —este handoff va en el siguiente):

  - C1 (defecto confirmado, corregido): las filas desbordaban el
    rect de la tabla (tabla h=100 con 3 filas de 44 ⇒ la tercera
    pintaba texto/separador/fondo de selección a y=100–132). Ahora
    cada fila se intersecta con `rectPx` de la tabla
    (`clipFilas = clip ∩ rectPx`) antes de pintar fondo, texto y
    separador. Test `TestPintarTablaRecorteRectB21`: barrido completo
    sin ningún píxel de fila a y≥borde inferior del rect y la fila
    visible sigue correcta.
  - C2: scroll ancestro con offset≠0 ejecutado
    (`TestTablaEnScrollAncestroB21`): la fila desplazada es
    seleccionable sólo en su posición efectiva dentro del viewport
    (fuera no, el toque llega a la vista) y su selección no pinta
    fuera del viewport.
  - C3: solape botón/tabla en camino directo ejecutado
    (`TestBotonSobreTablaPrecedenciaB21`): el botón gana (su IMP) y
    la tabla no selecciona; sin cambio de producción necesario.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPintarTablaRecorteRectB21|TestTablaEnScrollAncestroB21|TestBotonSobreTablaPrecedenciaB21' -v ./maquina/
    === RUN   TestPintarTablaRecorteRectB21
        tabla_b21_test.go:216: recorte-rect: D(24,69)=#FFFFFFFF fondo(100,90)=#00515AFF
    --- PASS: TestPintarTablaRecorteRectB21 (0.00s)
    === RUN   TestTablaEnScrollAncestroB21
        tabla_b21_test.go:278: scroll-tabla: sel(50,90)=#F6EDE6FF fuera(50,110)=#FCD918FF
    --- PASS: TestTablaEnScrollAncestroB21 (0.00s)
    === RUN   TestBotonSobreTablaPrecedenciaB21
    --- PASS: TestBotonSobreTablaPrecedenciaB21 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.594s
    ok  	nucleo/loader	0.004s
    ```

- Entrega B22 (2026-12-11, misma rama, sin push; commits `789c987`
  modelo+pintado, `340569e` tests —este handoff va en el siguiente):

  - Simplificación DECLARADA (sigue sin fingir dataSource): las
    secciones las declara la app con `setSections:` (setter propio
    que toma un NSArray de NSArray de NSString, uno por sección) y
    `setSectionHeaders:` (NSArray de NSString, opcional; ausente o
    corta ⇒ cabecera vacía pero presente con su alto
    `altoCabeceraTabla=28` pt). Ningún callback de dataSource.
  - Selección: exclusiva en toda la tabla con IndexPath
    (sección, fila) CORRECTOS en selección, getter
    `indexPathForSelectedRow` (`section`/`row`) y delegate
    `tableView:didSelectRowAtIndexPath:` con el IndexPath real de la
    fila tocada. Tocar una cabecera no selecciona ni consume.
    `setRowTitles:` sigue siendo sección única sin cabecera: el
    modelo de B21 se comporta igual (volcados B21 idénticos en la
    suite). Sin scroll propio (B21): el desplazamiento lo aporta un
    ancestro; las filas/cabeceras se recortan al rect de la tabla
    (C1) y al viewport como el resto.
  - Pintado: cabeceras con fondo derivado `UITableView#hdr`
    (declarado, distinto del de fila), texto 5x7, separador tras
    cada cabecera y fila, seleccionada con `UITableView#sel`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTablaSeccionesDispatchB22|TestPintarTablaSeccionesB22' -v ./maquina/
    === RUN   TestTablaSeccionesDispatchB22
        secciones_b22_test.go:121: secciones: sel=(2,0) delegate PC=0x7200
    --- PASS: TestTablaSeccionesDispatchB22 (0.00s)
    === RUN   TestPintarTablaSeccionesB22
        secciones_b22_test.go:170: secciones-pintado: hdrF(24,17)=#FFFFFFFF hdrbg(100,12)=#03AE64FF sel(100,120)=#F6EDE6FF sep-hdr(100,37)=#FFFFFFFF
    --- PASS: TestPintarTablaSeccionesB22 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.501s
    ok  	nucleo/loader	0.003s
    ```

- Condiciones del crítico B22 (commits `53da14d` fix, `70a951f`
  tests —este handoff va en el siguiente):

  - 1) R3 del delegate asertado: el test captura el `NSIndexPath`
    que recibe el IMP en R3 tras el toque (antes de llamar al
    getter) y aserta sección=2/fila=0 desde ese objeto vía
    `section`/`row` — un mutante que pasara (0,fila) ya no pasa
    inadvertido.
  - 2) Cabecera fuera del rect fijada ejecutada
    (`TestPintarCabeceraFueraDeRectB22`): con scroll ancestro
    desplazando la tabla, barrido completo sin ningún píxel de
    cabecera/texto/separador fuera de rect∩clip∩buffer y la `U` de
    la fila 0 visible dentro del viewport correcta.
  - 3) Orden inverso de setters — vía (a) adoptada: sin secciones,
    `setSectionHeaders:` guarda las cabeceras pendientes
    (`TablaCabecerasPend`) y `setSections:` las aplica al llegar
    (nada se pierde en silencio; `setRowTitles:` las descarta al
    volver a sección única). Test
    `TestTablaCabecerasAntesDeSeccionesB22`.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTablaSeccionesDispatchB22|TestPintarTablaSeccionesB22|TestPintarCabeceraFueraDeRectB22|TestTablaCabecerasAntesDeSeccionesB22' -v ./maquina/
    === RUN   TestTablaSeccionesDispatchB22
        secciones_b22_test.go:135: secciones: sel=(2,0) delegate PC=0x7200
    --- PASS: TestTablaSeccionesDispatchB22 (0.00s)
    === RUN   TestPintarTablaSeccionesB22
        secciones_b22_test.go:184: secciones-pintado: hdrF(24,17)=#FFFFFFFF hdrbg(100,12)=#03AE64FF sel(100,120)=#F6EDE6FF sep-hdr(100,37)=#FFFFFFFF
    --- PASS: TestPintarTablaSeccionesB22 (0.00s)
    === RUN   TestPintarCabeceraFueraDeRectB22
        secciones_b22_test.go:246: cabecera-fuera: U(24,33)=#FFFFFFFF hdrbg-fuera=#00515AFF
    --- PASS: TestPintarCabeceraFueraDeRectB22 (0.00s)
    === RUN   TestTablaCabecerasAntesDeSeccionesB22
    --- PASS: TestTablaCabecerasAntesDeSeccionesB22 (0.00s)
    PASS
    ok  	nucleo/maquina	0.009s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.415s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B23 (2026-12-11, misma rama, sin push; commits `1ba2f6e`
  modelo+pintado+hit-test, `0fa33df` tests —este handoff va en el
  siguiente):

  - Semántica DECLARADA: `presentViewController:animated:completion:`
    (presentado=r2, animated=r3, completion en [sp]) y
    `dismissViewControllerAnimated:completion:` (animated=r2,
    completion=r3) por `_objc_msgSend` real, sin IMP registrado
    para el selector en la clase del receptor (pre-check habitual).
    La animación se IGNORA: el cambio de pila es instantáneo, sin
    temporizador; lo único diferido es la entrega del completion,
    que se encola (patrón `accionPend`) y se despacha en el siguiente
    hueco del run loop (`DespacharEventoUI`, antes que los toques)
    si el bloque tiene IMP (`invoke` en +12 del Block_literal_1
    ARM32); sin bloque/IMP no crashea (Diag visible, el cambio de
    estado vale igual). Getters `presentedViewController` /
    `presentingViewController` sobre la pila.
  - El objeto presentado hace las veces de raíz de su vista en
    `VistaUI` (Rect = rect de la modal, Subvistas = contenido, como
    `VistaObjeto`): no hay objeto VC separado con `view` asociado ni
    ciclo viewDidLoad (simplificación declarada en código).
    Presentar dos veces SIN dismiss APILA (la segunda queda encima;
    elegirla «desde la presentada» es lo habitual). Dismiss sobre
    la presentada se cierra a sí misma (y lo apilado encima); sobre
    el presentador cierra lo presentado y su cadena: manda la
    entrada más baja en la que el receptor sea presentador o
    presentado. Presentado nil: no apila ni encola (Diag);
    ya-presentado/uno mismo: ignorado con Diag, completion sí
    encolado. Dismiss en vacío: sin cambio, completion encolado.
  - Pintado: `JerarquiaVistas.Modales` (orden de apilado); la pasada
    base excluye los subárboles presentados y éstos se pintan
    encima en orden, recortados cada uno a su Rect efectivo (clip =
    rect de la raíz): pantalla completa ⇒ base tapada; parcial ⇒
    base visible fuera del rect, desborde de contenido recortado.
    Hit-test: nada bajo una modal que cubra el punto despacha
    (`botonAlcanzable`); fuera del rect de las superiores, la base
    sigue alcanzable (modal parcial declarada).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestModal' -v ./maquina/
    === RUN   TestModalDispatchB23
        modal_b23_test.go:139: modal-dispatch: present encolado y ejecutado PC=0x7300 pila=[{Presentador:40960 Presentado:45312}]
    --- PASS: TestModalDispatchB23 (0.00s)
    === RUN   TestModalPintadoB23
        modal_b23_test.go:216: modal-pintado: modal(250,230)=#6D409BFF base(22,22)=#16A1B4FF btnModal(82,182)=#D36601FF fuera(269,125)=#FCD918FF
        modal_b23_test.go:252: modal-restaurado: zona(250,230)=#FCD918FF base(22,22)=#16A1B4FF
    --- PASS: TestModalPintadoB23 (0.01s)
    === RUN   TestModalPantallaCompletaB23
        modal_b23_test.go:272: modal-full: base(22,22)=#6D409BFF centro(250,230)=#6D409BFF
    --- PASS: TestModalPantallaCompletaB23 (0.00s)
    === RUN   TestModalDoblePresentacionB23
        modal_b23_test.go:296: modal-doble: zona(240,230)=#B08C81FF
    --- PASS: TestModalDoblePresentacionB23 (0.01s)
    === RUN   TestModalHitTestB23
        modal_b23_test.go:356: modal-hit: bloqueado=0x7100 base=0x7000 modal=0x7010
    --- PASS: TestModalHitTestB23 (0.08s)
    PASS
    ok  	nucleo/maquina	0.178s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.999s
    ok  	nucleo/loader	0.006s
    ```

- Condiciones del crítico B23 (commits `77185eb` fix, `3d8f12b`
  tests —este handoff va en el siguiente). Corrige dos afirmaciones
  de la entrega B23 anterior:

  - 1) Excepción legacy CORREGIDA: la nota B23 decía «nada bajo una
    modal que cubra el punto despacha» sin matiz, pero un botón SOLO
    `BotonUI` sin `VistaUI` escapaba (retorno anticipado `true`).
    Ahora el bloqueo modal aplica también sin VistaUI: si alguna
    modal cubre el punto (rect efectivo de su raíz), el legacy
    queda bloqueado igual; fuera de toda modal se conserva el
    fail-open de B4. Limitación declarada: sin VistaUI no hay capa
    conocible, así que cualquier modal que cubra el punto bloquea
    (también si el legacy viviera dentro de la modal sin vista
    modelada; con VistaUI la capa sí se distingue). Test
    `TestModalLegacySinVistaB23`: sin modal despacha (0x7020), bajo
    completa y parcial no (0x7100), tras dismiss sí. La precedencia
    Boton>TabBar>Tabla>Switch no se tocó.
  - 2) `completion=nil` ahora emite Diag visible («completion
    ausente (nil): no encolado», categoría `hle`), como el caso
    sin IMP: la afirmación B23 «sin bloque/IMP … (Diag visible)»
    pasa a ser cierta también para nil. Asertado sobre
    `Diag.Eventos()` en `TestModalDispatchB23`.
  - 3) `TestModalPantallaCompletaB23` añade barrido completo
    320×480: ningún píxel con colores de la base (ventana ni sus
    dos botones).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestModal' -v ./maquina/
    === RUN   TestModalDispatchB23
        modal_b23_test.go:140: modal-dispatch: present encolado y ejecutado PC=0x7300 pila=[{Presentador:40960 Presentado:45312}]
        modal_b23_test.go:159: modal-diag-nil: evento completion ausente presente
    --- PASS: TestModalDispatchB23 (0.00s)
    === RUN   TestModalPintadoB23
        modal_b23_test.go:228: modal-pintado: modal(250,230)=#6D409BFF base(22,22)=#16A1B4FF btnModal(82,182)=#D36601FF fuera(269,125)=#FCD918FF
        modal_b23_test.go:264: modal-restaurado: zona(250,230)=#FCD918FF base(22,22)=#16A1B4FF
    --- PASS: TestModalPintadoB23 (0.01s)
    === RUN   TestModalPantallaCompletaB23
        modal_b23_test.go:284: modal-full: base(22,22)=#6D409BFF centro(250,230)=#6D409BFF
        modal_b23_test.go:311: modal-full-barrido: sin píxeles de la base en 320x480
    --- PASS: TestModalPantallaCompletaB23 (0.00s)
    === RUN   TestModalDoblePresentacionB23
        modal_b23_test.go:329: modal-doble: zona(240,230)=#B08C81FF
    --- PASS: TestModalDoblePresentacionB23 (0.07s)
    === RUN   TestModalHitTestB23
        modal_b23_test.go:389: modal-hit: bloqueado=0x7100 base=0x7000 modal=0x7010
    --- PASS: TestModalHitTestB23 (0.00s)
    === RUN   TestModalLegacySinVistaB23
        modal_b23_test.go:449: modal-legacy: bloqueado=0x7100 restaurado=0x7020
    --- PASS: TestModalLegacySinVistaB23 (0.00s)
    PASS
    ok  	nucleo/maquina	0.088s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	1.111s
    ok  	nucleo/loader	0.005s
    ```

- Entrega B24 (2026-12-11, misma rama, sin push; commits `5f34b55`
  modelo+pintado+hit-test, `a47361c` tests —este handoff va en el
  siguiente):

  - Semántica DECLARADA: `UINavigationController` básico sobre el
    modelo B23 (cada VC hace las veces de raíz de su vista en
    `VistaUI`; su `UINavigationBar` de B19 cuelga de ella con su
    `UINavigationItem`). Pila en `EstadoHLE.NavPilas` (raíz primero).
    Despacho real: `initWithRootViewController:` (raíz nil ⇒ pila
    vacía con Diag), `pushViewController:animated:` y
    `popViewControllerAnimated` (devuelve el VC quitado),
    `topViewController`. Animación IGNORADA en todo (instantáneo,
    sin temporizador). Push sin init previo: el primer empujado hace
    de raíz. Push de nil o de un VC ya en la pila (Diag): ignorado,
    sin duplicar entrada (espejo del duplicado modal de B23).
    `popViewControllerAnimated` con sólo la raíz NO la saca (como
    UIKit): no cambia nada, devuelve nil y deja Diag; ídem pila
    vacía. No se modelan delegate de navegación ni
    `viewControllers` como array.
  - Pintado: `JerarquiaVistas.NavRoots/NavTops`; la pasada base
    excluye todos los subárboles de pila y sólo se pinta el top de
    cada una, encima de la base y debajo de las modales (una modal
    tapa la pila entera), recortado a su Rect con oculto/scroll como
    el resto. El resto de la pila queda tapado siempre (declarado,
    también fuera del rect del top). La barra del top muestra el
    título de SU item (B19). Pop restaura la vista anterior.
  - Hit-test: sólo el top despacha (`botonAlcanzable`): lo demás de
    la pila bloqueado siempre; fuera de toda pila, bloqueado si
    algún top cubre el punto (incluye VCs aún no apilados y legacy
    sin VistaUI, como en B23-condiciones).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestNavDispatchB24|TestNavPintadoB24|TestNavHitTestB24' -v ./maquina/
    === RUN   TestNavDispatchB24
        nav_b24_test.go:152: nav-dispatch: push/pop/top ok, pop-en-raiz=nil top=0xC100
    --- PASS: TestNavDispatchB24 (0.00s)
    === RUN   TestNavPintadoB24
        nav_b24_test.go:178: nav-pintado-raiz: fondo(10,470)=#388239FF titulo(minX=143 tinta=156)
        nav_b24_test.go:192: nav-pintado-top2: fondo(10,470)=#7BCE1FFF titulo(minX=83 tinta=648)
        nav_b24_test.go:210: nav-pintado-pop: fondo(10,470)=#388239FF titulo(minX=143 tinta=156)
    --- PASS: TestNavPintadoB24 (0.00s)
    === RUN   TestNavHitTestB24
        nav_b24_test.go:242: nav-hit: raiz=0x7000 top2=0x7010
    --- PASS: TestNavHitTestB24 (0.01s)
    PASS
    ok  	nucleo/maquina	0.104s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.995s
    ok  	nucleo/loader	0.002s
    ```

- Condiciones C3 del crítico B24 (commit `c3f5763`, solo tests: ningún caso destapó divergencia y no hubo cambio de producción):

  - 1) Precedencia modal>top>base fijada por píxeles
    (`TestModalSobreNavTopB24`): con VC2 de top y modal parcial
    encima, el solape pinta la modal (su fondo y el de su etiqueta,
    con glifos), fuera de su rect se ve el top y tras dismiss el
    top vuelve en las tres zonas asertadas.
  - 2) Legacy sin VistaUI bajo el top (`TestNavLegacySinVistaB24`):
    botón solo `BotonUI` en un punto que el top VC2 (pantalla
    completa) cubre y la raíz VC1 parcial no: sin push despacha
    (0x7020), con el top encima no (0x7100, llega a la vista) y
    tras pop vuelve a despachar (0x7020). Limitación vigente
    declarada: sin VistaUI no hay capa conocible, así que si el
    top revelado también cubriera el punto, el legacy seguiría
    bloqueado (simétrico a la limitación de B23-condiciones).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestModalSobreNavTopB24|TestNavLegacySinVistaB24' -v ./maquina/
    === RUN   TestModalSobreNavTopB24
        nav_b24_test.go:281: modal-sobre-top: solape(250,230)=#6D409BFF etiqueta(81,81)=#2ACE05FF fuera(300,470)=#7BCE1FFF
        nav_b24_test.go:310: modal-sobre-top-restaurado: solape(250,230)=#7BCE1FFF etiqueta(81,81)=#7BCE1FFF
    --- PASS: TestModalSobreNavTopB24 (0.08s)
    === RUN   TestNavLegacySinVistaB24
        nav_b24_test.go:368: nav-legacy: bloqueado=0x7100 restaurado=0x7020
    --- PASS: TestNavLegacySinVistaB24 (0.01s)
    PASS
    ok  	nucleo/maquina	0.090s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.786s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B25 (2026-12-11, misma rama, sin push; commits `28ee90c`
  modelo+despacho+pintado, `f6759bf` tests —este handoff va en el
  siguiente):

  - Simplificación DECLARADA (sin fingir dataSource/delegate de
    layout): las celdas las declara la app con `setCellTitles:`
    (setter propio, NSArray de NSString en orden fila a fila; NO es
    API de UIKit). Una sección (0). Rejilla derivada del rect:
    celda constante 80×80 pt con interlineado 0 (sin huecos),
    columnas = ancho/80 entero (ancho<80 ⇒ sin columnas ni celdas).
  - Selección: toque en celda visible (descontados los offsets de
    UIScrollView ancestros vía `transformadaScrollHit`, con sus
    viewports, como B13/B16) ⇒ exclusiva con IndexPath (0,item)
    correcto en el getter `indexPathForSelectedItem` y en el objeto
    recibido por el delegate en R3 (`collectionView:didSelectItemAtIndexPath:`
    sólo si hay IMP, patrón B20/B21). Fuera de celdas —franja
    derecha sin columna completa o por debajo de la última fila—
    no selecciona y el toque sigue a la vista. Sin scroll propio
    (lo aporta un ancestro, como B21). Precedencia declarada:
    Boton>TabBar>Tabla>Coleccion>Switch.
  - Pintado: texto 5×7 centrado en cada celda; seleccionada con
    fondo derivado `UICollectionView#sel` (declarado, distinguible);
    recorte al rect de la colección (`clip ∩ rectPx`, C1 de B21)
    heredando oculto/scroll/modal/nav como el resto.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestColeccionDispatchB25|TestColeccionEnScrollAncestroB25|TestPintarColeccionB25' -v ./maquina/
    === RUN   TestColeccionDispatchB25
        coleccion_b25_test.go:125: coleccion: sel=5 delegate PC=0x7250 R3=(0,5)
    --- PASS: TestColeccionDispatchB25 (0.00s)
    === RUN   TestColeccionEnScrollAncestroB25
        coleccion_b25_test.go:210: coleccion-scroll: dentro=5 fuera=viewport-bloqueado
    --- PASS: TestColeccionEnScrollAncestroB25 (0.00s)
    === RUN   TestPintarColeccionB25
        coleccion_b25_test.go:253: coleccion-pintado: tintaUno=156 tintaTres=178 sel(102,12)=#08F78EFF
    --- PASS: TestPintarColeccionB25 (0.00s)
    PASS
    ok  	nucleo/maquina	0.008s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.810s
    ok  	nucleo/loader	0.002s
    ```

- Condiciones del crítico B25 (commits `899f2ee` fix, `e829d9c`
  tests —este handoff va en el siguiente):

  - 1) Selector `item` añadido a NSIndexPath como espejo de `row`
    (misma fila registrada; en esta colección de una sección,
    item==row). Fijado en el IndexPath capturado en R3 del delegate
    de `TestColeccionDispatchB25`: section/row/item = 0/5/5 por
    `_objc_msgSend`, antes de llamar al getter.
  - 2) Bordes ejecutados, sin divergencia de producción (el fix
    fue solo el selector):
    (a) ancho<80 ⇒ 0 columnas declaradas: no pinta celdas, no
    selecciona al tocar y el toque llega a la vista
    (`TestColeccionAnchoEstrechoB25`);
    (b) franja derecha parcial (ancho 300): sin selección en la
    franja ni texto/fondo de celda en ella al pintar; la última
    columna completa sí selecciona y pinta
    (`TestColeccionFranjaDerechaB25`);
    (c) solapes en camino directo (`TestSolapeColeccionB25`):
    botón sobre celda gana (IMP del botón, sin selección) y
    colección sobre switch gana (item 5, switch intacto). El
    camino idle comparte el orden por lectura
    (`despacharToquesUIKit` llama a `despacharColeccionUIKit`
    entre tabla y switch, igual que `enviarToqueSelector`).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestColeccionDispatchB25|TestColeccionAnchoEstrechoB25|TestColeccionFranjaDerechaB25|TestSolapeColeccionB25' -v ./maquina/
    === RUN   TestColeccionDispatchB25
        coleccion_b25_test.go:130: coleccion: sel=5 delegate PC=0x7250 R3=(0,5)
    --- PASS: TestColeccionDispatchB25 (0.00s)
    === RUN   TestColeccionAnchoEstrechoB25
        coleccion_b25_test.go:330: coleccion-estrecha: sin columnas, sin pintar ni seleccionar
    --- PASS: TestColeccionAnchoEstrechoB25 (0.00s)
    === RUN   TestColeccionFranjaDerechaB25
        coleccion_b25_test.go:374: coleccion-franja: sel(172,12)=#08F78EFF
    --- PASS: TestColeccionFranjaDerechaB25 (0.00s)
    === RUN   TestSolapeColeccionB25
        coleccion_b25_test.go:426: solape-coleccion: boton=0x7000 coleccion=5 switch=intacto
    --- PASS: TestSolapeColeccionB25 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	1.005s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B26 (2026-12-11, misma rama, sin push; commits `a25f737`
  modelo+despacho+contrato, `e2c2292` tests —este handoff va en el
  siguiente):

  - Simplificación DECLARADA (sin fingir dataSource/delegate de
    layout): las secciones las declara la app con
    `setCellSections:` (setter propio que toma un NSArray de
    NSArray de NSString, uno por sección; NO es API de UIKit). Sin
    cabeceras de sección en este modelo. Cada sección empieza en
    una fila nueva de la rejilla 80×80 de B25 (la siguiente ocupa
    ceil(n/cols) filas); una sección vacía no ocupa filas.
    `setCellTitles:` sigue siendo sección única sin cambios (sus
    volcados B25 son idénticos en la suite).
  - Selección: exclusiva (sección,item) con IndexPath CORRECTOS en
    el getter `indexPathForSelectedItem` y en el objeto recibido
    por el delegate en R3 (`collectionView:didSelectItemAtIndexPath:`
    sólo con IMP; section/row/item asertados desde R3 antes del
    getter). Toque en huecos —relleno tras la última celda de una
    sección, franja sin columna completa o bajo la última
    sección— no selecciona. Scroll ancestro descontado como en
    B25; sin scroll propio.
  - Pintado: celdas de cada sección en la rejilla derivada con su
    texto centrado; seleccionada distinguible (`UICollectionView#sel`);
    recorte al rect de la colección (C1) y oculto/scroll como el
    resto. Sin secciones: sin crash ni texto inventado.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestColeccionSeccionesDispatchB26|TestColeccionSeccionesScrollB26|TestPintarColeccionSeccionesB26|TestPintarColeccionB25' -v ./maquina/
    === RUN   TestPintarColeccionB25
        coleccion_b25_test.go:258: coleccion-pintado: tintaUno=156 tintaTres=178 sel(102,12)=#08F78EFF
    --- PASS: TestPintarColeccionB25 (0.00s)
    === RUN   TestColeccionSeccionesDispatchB26
        coleccion_secciones_b26_test.go:132: coleccion-secciones: sel=(2,4) delegate PC=0x7250 R3=(2,4,4)
    --- PASS: TestColeccionSeccionesDispatchB26 (0.00s)
    === RUN   TestColeccionSeccionesScrollB26
        coleccion_secciones_b26_test.go:179: coleccion-secciones-scroll: sel=(1,1)
    --- PASS: TestColeccionSeccionesScrollB26 (0.00s)
    === RUN   TestPintarColeccionSeccionesB26
        coleccion_secciones_b26_test.go:227: coleccion-secciones-pintado: tintaUno=156 tintaCinco=220 tintaSiete=260 sel(22,172)=#08F78EFF
    --- PASS: TestPintarColeccionSeccionesB26 (0.00s)
    PASS
    ok  	nucleo/maquina	0.009s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.900s
    ok  	nucleo/loader	0.002s
    ```

- Condiciones C1/C2 del crítico B26 (commit `0c617d0`, solo tests:
  ningún caso destapó divergencia entre hit-test y pintado multi y
  no hubo cambio de producción):

  - C1) Preservación tras hueco (`TestColeccionSeccionesPreservaTrasHuecoB26`):
    en el mismo fixture multi se selecciona primero (2,2) y DESPUÉS
    se toca el relleno tras la última celda de la sección 1 (280,120)
    y el relleno bajo la última celda de la sección 2 (120,300):
    la selección queda intacta y el getter sigue devolviendo (2,2).
  - C2) Scroll multi ejecutado (`TestColeccionSeccionesScrollEjecutadoB26`):
    (a) con offset≠0, el toque en la posición efectiva fuera del
    viewport no selecciona y conserva la previa (1,1);
    (b) el pintado multi vía `InstantaneaVistas` REAL
    (`RenderizarVistas`, sin FilaPlana a mano) coloca la celda en su
    posición efectiva desplazada por el offset y el barrido no deja
    ni texto ni fondo de seleccionada fuera del viewport.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestColeccionSeccionesPreservaTrasHuecoB26|TestColeccionSeccionesScrollEjecutadoB26' -v ./maquina/
    === RUN   TestColeccionSeccionesPreservaTrasHuecoB26
        coleccion_secciones_b26_test.go:305: coleccion-secciones-preserva: (2,2) intacta tras hueco y relleno final
    --- PASS: TestColeccionSeccionesPreservaTrasHuecoB26 (0.00s)
    === RUN   TestColeccionSeccionesScrollEjecutadoB26
        coleccion_secciones_b26_test.go:345: coleccion-secciones-scroll-pintado: sel(82,102)=#08F78EFF sobre(82,10)=#C7D140FF
        coleccion_secciones_b26_test.go:375: coleccion-secciones-scroll-ejecutado: conserva (1,1), pinta desplazado sin salir del viewport
    --- PASS: TestColeccionSeccionesScrollEjecutadoB26 (0.00s)
    PASS
    ok  	nucleo/maquina	0.005s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.706s
    ok  	nucleo/loader	0.072s
    ```

- Entrega B27 (2026-12-11, misma rama, sin push; commits `0e61b5e`
  gesto pan, `872a3fe` tests —este handoff va en el siguiente):

  - Gesto pan sobre el UIScrollView de B13, en los tres caminos por
    los que llegan fases (directo, cola del run loop vía
    `enviarToqueSelector` e idle en `despacharToquesUIKit`).
    CONVENCIÓN DE SIGNO declarada (la de UIKit):
    `offset = offsetAlEmpezar − traslación` — arrastrar hacia arriba
    (dy<0) SUBE el contenido y offsetY aumenta; hacia la izquierda
    (dx<0) offsetX aumenta. El clamp de B13
    `[0, max(0, contenido−bounds)]` se aplica por eje en CADA paso
    (moved y ended). Un eje sin contenido desplazable conserva su
    offset tal cual.
  - Candidato: scroll habilitado con contenido>bounds en algún eje,
    punto en su rect efectivo y alcanzable (`botonAlcanzable`: se
    respetan oculto/ventana/modal/nav). `began` lo captura y las
    fases `moved`/`ended` con desplazamiento las consume el gesto
    (no llegan a la vista ni a los despachadores de tap), declarado.
    Un `ended` SIN desplazamiento es un tap y sigue el camino normal
    con su precedencia intacta (Boton>TabBar>Tabla>Coleccion>Switch).
    `scrollEnabled=false` o contenido ≤ bounds: no hay candidato, el
    arrastre no cambia el offset y las fases caen a la vista como
    hasta ahora (declarado y fijado por test). Un solo toque modelado
    (estado en `Maquina.pan*`); un nuevo `began` reinicia el ancla.
  - Pintado/hit-test posteriores siguen la posición desplazada por
    el offset almacenado (B13/B16), fijado por píxeles y por PC.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestScrollPan' -v ./maquina/
    === RUN   TestScrollPanDesplazamientoB27
        scroll_pan_b27_test.go:87: pan-arriba: offsetY=50
        scroll_pan_b27_test.go:108: pan-direcciones: arriba=50 abajo=0 izquierda=50
    --- PASS: TestScrollPanDesplazamientoB27 (0.00s)
    === RUN   TestScrollPanClampB27
        scroll_pan_b27_test.go:133: pan-clamp: maxY=160 minY=0 maxX=80
    --- PASS: TestScrollPanClampB27 (0.00s)
    === RUN   TestScrollPanTapB27
        scroll_pan_b27_test.go:163: pan-tap: botón=0x7000 vacío=0x7100 offset intacto
    --- PASS: TestScrollPanTapB27 (0.00s)
    === RUN   TestScrollPanInerteB27
        scroll_pan_b27_test.go:194: pan-inerte: deshabilitado y sin-contenido sin cambio de offset
    --- PASS: TestScrollPanInerteB27 (0.00s)
    === RUN   TestScrollPanPintadoEHitTestB27
        scroll_pan_b27_test.go:214: pan-pintado: nuevo(22,52)=#16A1B4FF viejo(22,102)=#C7D140FF
        scroll_pan_b27_test.go:236: pan-hit: desplazado=0x7000 viejo=0x7100
    --- PASS: TestScrollPanPintadoEHitTestB27 (0.01s)
    PASS
    ok  	nucleo/maquina	0.092s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	1.102s
    ok  	nucleo/loader	0.005s
    ```

- Condición CONFIRMADA del crítico B27 (commits `181b7bf` fix,
  `2e40537` test —este handoff va en el siguiente): la captura y el
  moved del pan no ponían el latch `ToquesUIKit` que el camino
  normal sí pone, así que un `DespacharEventoUI()` (idle) entre
  moved y ended cerraba el gesto en curso y el ended real caía como
  tap en las coordenadas desplazadas. Arreglo mínimo general:
  captura, moved y ended consumido ponen `m.ToquesUIKit = true`
  (el mismo latch del camino normal; el drenaje de cola lo resetea
  por fase como en B15/B16 y el tap sin desplazamiento sigue siendo
  tap con su precedencia intacta, fijado por `TestScrollPanTapB27`
  en verde). Test rojo→verde `TestScrollPanIdleIntercaladoB27`:
  began→moved (offsetY=50)→idle intercalado→ended aserta pan vivo
  tras el idle, CERO despachos de tap (ningún PC de botón 0x7000 ni
  de vista 0x7100 alcanzado por el ended) y offset final (0,50).
  Antes del arreglo el test fallaba en «el idle intercalado cerró el
  pan en curso».
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestScrollPanIdleIntercaladoB27|TestScrollPanTapB27' -v ./maquina/
    === RUN   TestScrollPanTapB27
        scroll_pan_b27_test.go:163: pan-tap: botón=0x7000 vacío=0x7100 offset intacto
    --- PASS: TestScrollPanTapB27 (0.00s)
    === RUN   TestScrollPanIdleIntercaladoB27
        scroll_pan_b27_test.go:275: pan-idle-intercalado: sin tap, offsetY=50, PC=0x0
    --- PASS: TestScrollPanIdleIntercaladoB27 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	1.001s
    ok  	nucleo/loader	0.005s
    ```

- Entrega B28 (2026-12-11, misma rama, sin push; commits `34f9a67`
  modelo+pintado, `fcd28a3` tests —este handoff va en el siguiente):

  - `UITextView` básico reutilizando la maquinaria de `UILabel`
    multilínea de B11, sin diagnóstico paralelo: mismo
    almacenamiento `setText:`/`text` (el texto completo —con `\n` y
    espacios repetidos— se guarda VERBATIM y el getter devuelve el
    mismo NSString; el round-trip queda fijado por test). Como este
    modelo es multilínea por definición, la semántica de colapso de
    espacios de B11-condiciones en multilínea APLICA al pintar
    (ajuste por palabras), declarado en código y handoff.
    `alloc`/`initWithFrame:` reales vía el handler genérico; sin
    `initWithFrame:` el rect queda a cero (no se inventa rect por
    defecto de UIKit, declarado y fijado por test).
  - Pintado: EL MISMO camino que `UILabel` en `vistas2d.go` (sin
    rama propia): la clase `UITextView` manda multilínea ilimitado
    (aunque un snapshot traiga `NumeroLineas` 0), con el mismo wrap
    por palabras, interlineado y recorte al rect/viewport. La vista
    nace con `NumeroLineas=-1` en `obtenerVista`. Texto vacío: sin
    crash ni texto inventado.
  - FUERA DE ALCANCE declarado (sin falsear un editor): editable,
    selección de rango, teclado y scroll propio no se modelan.
  - `UILabel` (B11) no cambia: la suite completa en verde lo prueba
    con sus volcados intactos.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTextViewDispatchB28|TestPintarTextViewB28' -v ./maquina/
    === RUN   TestTextViewDispatchB28
        textview_b28_test.go:73: textview-dispatch: round-trip "Hola  mundo\nSegunda linea" ok
    --- PASS: TestTextViewDispatchB28 (0.00s)
    === RUN   TestPintarTextViewB28
        textview_b28_test.go:128: textview-pintado: tintaArriba=914 tintaAbajo=1186
        textview_b28_test.go:153: textview-vacio: sin tinta inventada
    --- PASS: TestPintarTextViewB28 (0.00s)
    PASS
    ok  	nucleo/maquina	0.084s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	1.495s
    ok  	nucleo/loader	0.005s
    ```

- Entrega B29 (2026-12-11, misma rama, sin push; commits `0c68c5e`
  edición+clase tardía, `1140771` tests —este handoff va en el
  siguiente):

  - Edición mínima por despacho real, sin teclado fingido:
    `insertText:` inserta al FINAL del texto visible y
    `deleteBackward:` borra la última runa si hay texto; ambos
    resincronizan `TextoPtr` con un NSString sintético nuevo para
    que el getter `text` refleje el texto vigente (round-trip
    fijado por `_objc_msgSend`, incluido vaciar borrando de más).
    Sin selección ni cursor modelados (declarado): el punto de
    inserción es siempre el final. Fuera de `UITextView` se ignora
    con Diag visible (p. ej. en `UILabel` no muta). Selección de
    rango, cursor, teclado y scroll propio siguen fuera de alcance.
  - Pintado tras editar por el mismo camino multilínea de B28
    (recorte heredado), fijado por píxeles vía `RenderizarVistas`:
    tras insertar crece la tinta y aparece la segunda línea; tras
    borrar×3 decrece.
  - Esquina `obtenerVista` cerrada en general: al fijar
    `Clase="UITextView"` en la rama de retorno anticipado (clase
    tardía), `NumeroLineas` pasa a -1 — antes el pintado ya era
    multilínea por el override de clase en `vistas2d.go`, ahora el
    modelo también lo dice. Test de la vía normal alloc-sin-init
    (nace en -1) y de la vía clase-tardía (vista preexistente con
    clase vacía rellenada al despachar `setText:`).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTextViewEdicionB29|TestTextViewClaseTardiaB29|TestPintarTextViewEditadoB29' -v ./maquina/
    === RUN   TestTextViewEdicionB29
        textview_edit_b29_test.go:40: textview-edit: insertar → "Hola mundo\nSegunda"
        textview_edit_b29_test.go:53: textview-edit: borrar×3 → "Hola mundo\nSegu"
    --- PASS: TestTextViewEdicionB29 (0.00s)
    === RUN   TestTextViewClaseTardiaB29
        textview_edit_b29_test.go:115: textview-clase-tardia: normal=-1 tardia=-1
    --- PASS: TestTextViewClaseTardiaB29 (0.00s)
    === RUN   TestPintarTextViewEditadoB29
        textview_edit_b29_test.go:148: textview-edit-pintado: tras insertar total=1256 abajo=562 (antes=208)
        textview_edit_b29_test.go:161: textview-edit-pintado: tras borrar×3 total=1092 (antes=1256)
    --- PASS: TestPintarTextViewEditadoB29 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	1.101s
    ok  	nucleo/loader	0.005s
    ```

- Condiciones del crítico B29 (commits `eb1d771` fix, `8e57788`
  tests —este handoff va en el siguiente):

  - 1) Tope de 240 B SUPRIMIDO en general (vía b): auditoría previa
    —`sintetizarNSString` solo lo usan `insertText:`/`deleteBackward:`
    (2 llamadores) y el límite real compartido era el lector NSKE
    (`k<0x108`, 248 B). Ahora el paso entre objetos se deriva de la
    longitud (mínimo 0x100) con nul explícito y el lector NSKE lee
    hasta el nul acotado por la memoria emulada; el otro creador
    (`stringWithUTF8String:`, payload ≤64 B con nul) lee exactamente
    igual que antes — la suite de defaults/títulos lo cubre en
    verde. Único límite restante: la memoria emulada. Test
    `TestTextViewLargoB29`: 306 B tras insertar con round-trip
    completo por `text` y por el lector NSKE, y borrar la «á» final
    deja 304 B válidos sin corte de runa.
  - 2) Tests que faltaban: (a) `deleteBackward:` sobre `UILabel`
    tampoco muta (espejo del `insertText:` ya fijado, en
    `TestTextViewEdicionB29`); (b) borrado de runa multibyte completa
    (`TestTextViewRunasMultibyteB29`): emoji de 4 B y «é» de 2 B se
    borran enteros, sin UTF-8 inválido ni en el modelo ni en `text`
    — el modelo ya cortaba por `[]rune`; el arreglo de (1) cubre el
    único camino por bytes que quedaba (el buffer sintético).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTextViewEdicionB29|TestTextViewRunasMultibyteB29|TestTextViewLargoB29' -v ./maquina/
    === RUN   TestTextViewEdicionB29
        textview_edit_b29_test.go:42: textview-edit: insertar → "Hola mundo\nSegunda"
        textview_edit_b29_test.go:55: textview-edit: borrar×3 → "Hola mundo\nSegu"
    --- PASS: TestTextViewEdicionB29 (0.00s)
    === RUN   TestTextViewRunasMultibyteB29
        textview_edit_b29_test.go:204: textview-runas: emoji y «é» borrados enteros, UTF-8 válido
    --- PASS: TestTextViewRunasMultibyteB29 (0.08s)
    === RUN   TestTextViewLargoB29
        textview_edit_b29_test.go:236: textview-largo: 306 B round-trip completo
        textview_edit_b29_test.go:247: textview-largo: borrar «á» final deja 304 B válidos
    --- PASS: TestTextViewLargoB29 (0.00s)
    PASS
    ok  	nucleo/maquina	0.084s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	1.422s
    ok  	nucleo/loader	0.006s
    ```

- Entrega B30 (2026-12-11, misma rama, sin push; commits
  `7146932`+`bf54d60` endurecimiento NSKE y su test, `65fe7b2`
  slider, `f42df14` tests de slider —este handoff va en el
  siguiente):

  - UISlider mínimo por `_objc_msgSend`: `setValue:`/
    `setValue:animated:`/`value` y `setMinimumValue:`/
    `setMaximumValue:`/`minimumValue`/`maximumValue` con floats en
    r2 (bits) y retorno en r0 — patrón de floats ya probado del
    dispatcher (`scale`, `setContentSize:`), verificado por el
    round-trip de los tests. Defecto UIKit 0/1/0 al nacer.
    ORDEN/CLAMP declarado: fijar min/max clampea el valor vigente
    al rango efectivo `[min, max(max,min)]`; con max<min el rango
    degenera a `[min,min]` (valor clavado en min) y los getters
    devuelven los valores CRUDOS. NaN se declara como min.
  - Gesto: `began` sobre el slider lo captura ANTES que el pan de
    scroll (declarado); `moved`/`ended` fijan el valor proporcional
    a la x dentro del rect de la pista (clamp en extremos):
    absoluto fuera del thumb, relativo al valor de arranque sobre
    el thumb (un tap sin arrastre sobre el thumb no cambia el
    valor). `valueChanged` (target/action de
    `addTarget:action:forControlEvents:`, máscara 4096; 0 =
    cualquier evento, declarado) SOLO por gesto y solo cuando el
    valor cambia; `setValue:` programático nunca dispara
    (fijado por test con IMP registrado). Sin IMP, el gesto fija el
    valor sin crash. Precedencia de ended declarada:
    Boton>TabBar>Tabla>Coleccion>Slider>Switch en ambos caminos.
    El latch `ToquesUIKit` se pone como en el pan (B27-condición).
  - Pintado: pista = fondo derivado del rect; thumb cuadrado en
    blanco de lado min(ancho,alto) en la fracción proporcional del
    valor, recortado como el resto (scroll/viewport heredados).
  - NSKE endurecido (rojo→verde): el lector devuelve `("", false)`
    si no halla nul antes del fin de la memoria emulada (antes
    devolvía la cola de RAM con `true`); un nul en el último byte
    sí cierra la cadena — fijado con cabecera forjada al final de
    RAM. `stringWithUTF8String:` y los sintéticos de B29 (siempre
    con nul) leen igual: suite en verde.
  - Nota de test: la acción de `addTarget:` se pasa como cadena C en
    dirección fija porque `direccionCadena` reutiliza un scratch que
    el propio `_objc_msgSend` pisa con su selector en R1 antes de
    leer R3 (hallado depurando el primer rojo del gesto).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestSliderDispatchB30|TestSliderGestoB30|TestPintarSliderB30|TestNSKEEndurecidoB30' -v ./maquina/
    === RUN   TestNSKEEndurecidoB30
        nske_b30_test.go:46: nske-endurecido: sin-nul=false, nul-en-ultimo-byte="AB"
    --- PASS: TestNSKEEndurecidoB30 (0.00s)
    === RUN   TestSliderDispatchB30
        slider_b30_test.go:125: slider-dispatch: floats round-trip, clamp y min>max declarados
    --- PASS: TestSliderDispatchB30 (0.00s)
    === RUN   TestSliderGestoB30
        slider_b30_test.go:164: slider-gesto: absoluto 25→50→100 con valueChanged
        slider_b30_test.go:189: slider-gesto: tap-thumb intacto, relativo Δ50→50
        slider_b30_test.go:212: slider-gesto: ended-suelto y sin-IMP ok
    --- PASS: TestSliderGestoB30 (0.00s)
    === RUN   TestPintarSliderB30
        slider_b30_test.go:224: slider-pintado-25pct: thumb(63,36)=#FFFFFFFF pista(30,36)=#D9E41DFF
        slider_b30_test.go:235: slider-pintado-75pct: thumb(160,36)=#FFFFFFFF viejo(63,36)=#D9E41DFF
    --- PASS: TestPintarSliderB30 (0.00s)
    PASS
    ok  	nucleo/maquina	0.009s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.282s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B31 (2026-12-11, misma rama, sin push; commits `4bb2a08`
  modelo+pintado, `fbd5b29` tests —este handoff va en el siguiente):

  - `UITextField` mínimo sobre el almacenamiento de B28 y la
    edición al final de B29, sin camino paralelo: `alloc`/
    `initWithFrame:` por el handler genérico (sin frame: rect cero
    declarado como en B28, sin inventar el de UIKit),
    `setText:`/`text` con el mismo round-trip verbatim (el
    almacenamiento conserva `\n` y espacios repetidos).
  - UNA línea declarado: el pintado muestra sólo la PRIMERA línea
    (el helper compartido de B11 ya recorta a `segmentos[:1]` en
    modo 1 línea). El enmascarado secure cuenta las runas de esa
    primera línea — antes contaba el texto completo tras el `\n`
    (test rojo→verde `TestTextFieldSaltoLineaB31`: con secure,
    "ab\ncdef" pinta exactamente como "ab").
  - `secureTextEntry:` setter (bool en r2) ya existía de B12; se
    añade el getter `secureTextEntry` de la API real junto al
    `isSecureTextEntry` de B12 (mismo valor 0/1). Con secure, el
    PINTADO enmascara con • por carácter de la primera línea (sin
    ningún glifo real: el render coincide píxel a píxel con pintar
    los propios •) sin mutar el modelo — `text` sigue devolviendo
    el texto íntegro tras enmascarar, y al apagar secure el pintado
    restaura el texto real idéntico. El enmascarado vive solo en
    el pintado.
  - Edición al final generalizada: la guarda de
    `insertText:`/`deleteBackward:` admite ahora `UITextView`
    (B29, byte a byte en la suite) y `UITextField`; `UILabel` sigue
    ignorándolos. El cursor VISUAL de B12 se conserva tal cual; no
    hay modelo de cursor/selección de edición (la inserción es
    siempre al final, como en B29) ni de
    teclado/firstResponder: fuera de alcance declarado, sin editor
    fingido.
  - Placeholder: YA modelado desde B12 (se pinta con texto vacío,
    sin cursor) — se conserva tal cual, declarado aquí.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTextFieldDispatchB31|TestTextFieldSecurePintadoB31|TestTextFieldEdicionB31|TestTextFieldSaltoLineaB31' -v ./maquina/
    === RUN   TestTextFieldSaltoLineaB31
        textfield_b31_test.go:80: textfield-salto-linea: primera linea manda, tambien enmascarando
    --- PASS: TestTextFieldSaltoLineaB31 (0.00s)
    === RUN   TestTextFieldDispatchB31
        textfield_b31_test.go:132: textfield-dispatch: round-trip verbatim y secure set/get ok
    --- PASS: TestTextFieldDispatchB31 (0.00s)
    === RUN   TestTextFieldSecurePintadoB31
        textfield_b31_test.go:164: textfield-secure: •×7 sin mutar el modelo (text sigue «Secreto»)
    --- PASS: TestTextFieldSecurePintadoB31 (0.00s)
    === RUN   TestTextFieldEdicionB31
        textfield_b31_test.go:199: textfield-edicion: insertar/borrar al final con text coherente
    --- PASS: TestTextFieldEdicionB31 (0.00s)
    PASS
    ok  	nucleo/maquina	0.010s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.203s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B32 (2026-12-11, misma rama, sin push; commits `d766dfb`
  modelo+gesto+pintado, `7993b17` tests —este handoff va en el
  siguiente):

  - `UIStepper` mínimo reutilizando los patrones de `UISlider`
    (B30) sin camino paralelo: comparte campos de rango/valor/
    target y los helpers de clamp y de disparo. Defectos UIKit al
    nacer: min 0, max 100, step 1, value 0, wraps false.
    `setValue:`/`setValue:animated:`/`value`, min/max (+getters) y
    `setStepValue:`/`stepValue` por `_objc_msgSend` con floats en
    r2→r0; clamp declarado `[min, max(max,min)]` al fijar valor y
    al fijar el rango (step se guarda tal cual). Sin frame: rect
    cero declarado como en B28/B31.
  - Gesto: `began` sobre el stepper lo captura tras el slider y
    antes que el pan (latch `ToquesUIKit` como en B27-condición:
    el idle intercalado no lo rompe, fijado por test); `moved` no
    aplica nada (sin autorepeat modelado, declarado) y el `ended`
    aplica UN paso según su mitad: izquierda (−) resta, derecha
    (+) suma. REPARTO del borde declarado: `x = rectX+ancho/2`
    exacto pertenece a la mitad DERECHA (+); fijado en x=120 (+)
    y x=119 (−) sobre un rect de 200 en x=20. `valueChanged` solo
    por gesto CON cambio (IMP registrado); `setValue:`
    programático nunca dispara (fijado con IMP vivo); sin IMP el
    gesto fija sin crash. Precedencia de ended declarada:
    Boton>TabBar>Tabla>Coleccion>Slider>Stepper>Switch.
  - `wraps=false` (defecto): en max/min el toque no envuelve ni
    dispara. `wraps=true` declarado: al pasarse de un extremo
    envuelve al OTRO extremo exacto (min↔max), sin módulo sobre el
    exceso.
  - Pintado: fondo derivado de la pista; «−» centrado en la mitad
    izquierda y «+» en la derecha (fuente 5×7), valor actual
    centrado en el rect. Recorte/herencia de scroll como el resto.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestStepperDispatchB32|TestStepperGestoB32|TestPintarStepperB32' -v ./maquina/
    === RUN   TestStepperDispatchB32
        stepper_b32_test.go:121: stepper-dispatch: defectos 0/100/1, floats y clamp ok
    --- PASS: TestStepperDispatchB32 (0.00s)
    === RUN   TestStepperGestoB32
        stepper_b32_test.go:232: stepper-gesto: mitades, borde-derecha, clamp, wraps y sin-IMP ok
    --- PASS: TestStepperGestoB32 (0.00s)
    === RUN   TestPintarStepperB32
        stepper_b32_test.go:255: stepper-pintado(25): menos=20 mas=36 centro=124 pista(22,22)=#B3CD35FF
        stepper_b32_test.go:272: stepper-pintado(0): centro=76
    --- PASS: TestPintarStepperB32 (0.00s)
    PASS
    ok  	nucleo/maquina	0.010s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.472s
    ok  	nucleo/loader	0.005s
    ```

- Corrección del crítico B32 (commits `b48b499` fix, `1b3afbb`
  tests —este handoff va en el siguiente). La afirmación «defectos
  UIKit 0/100/1/0» de la entrega B32 era falsa en la vía sin frame
  (alloc/init no creaban vista y los getters caían a 0). Ahora los
  defectos existen desde el nacimiento, con o sin frame: solo para
  `UIStepper`, `alloc` e `init` crean la `VistaUI` (rect cero
  declarado intacto) y los getters numéricos usan
  `vistaNumericaControl` (`obtenerVista` acotado a
  UISlider/UIStepper, sin crear vistas para otras clases).
  `initWithFrame:` posterior reutiliza la misma vista: un setter
  antes del frame se conserva tras fijarlo (fijado por test).
  Tests nuevos: defectos tras alloc+init sin frame (max=100,
  step=1), 99+2.5 tap+ → 100 exacto, `setMinimumValue:` por encima
  del valor clampea y se lee de vuelta, round-trip
  `setValue:animated:`/`setMaximumValue:` en el stepper, gesto
  cruzado began+→ended− que aplica según la mitad del ended, y
  wraps=false en el mínimo sin cambio ni evento con IMP vivo.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestStepperDefectosSinFrameB32|TestStepperBordesB32' -v ./maquina/
    === RUN   TestStepperDefectosSinFrameB32
        stepper_b32_test.go:328: stepper-sin-frame: defectos al nacer y valor pre-frame conservado
    --- PASS: TestStepperDefectosSinFrameB32 (0.00s)
    === RUN   TestStepperBordesB32
        stepper_b32_test.go:387: stepper-bordes: clamp 99+2.5=100, min clampea, cruzado por ended, wraps-min sin evento
    --- PASS: TestStepperBordesB32 (0.01s)
    PASS
    ok  	nucleo/maquina	0.016s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.264s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B35 (2026-12-11, misma rama, sin push; commits `95c3a08`
  modelo+gesto+pintado, `f8c4be4` tests —este handoff va en el
  siguiente):

  - `UIPickerView` mínimo con la simplificación declarada habitual:
    componentes y filas por `setComponentTitles:` (setter propio
    con NSArray de NSArray de NSString; NO es API de UIKit ni finge
    un dataSource). Alto de fila constante declarado:
    `altoFilaPicker=36` pt. Sin componentes/filas: sin crash y sin
    pintar inventos.
  - Despacho real: `selectRow:inComponent:animated:` fija la
    selección (fila en r2, componente en r3 — verificado por
    round-trip discriminante 2-en-1: un cruce de registros se
    desempataría al revés) y `selectedRow:inComponent:` devuelve la
    fila o −1 sin selección de ese componente (como UIKit).
    FUERA DE RANGO declarado: fila o componente fuera de rango se
    IGNORA conservando la selección (con Diag), espejo del
    segmentado; al re-registrar títulos, la selección válida por
    componente se conserva y la inválida vuelve a −1.
    `selectRow:` programático nunca dispara el delegate.
  - Delegate: `pickerView:didSelectRow:inComponent:` SOLO con IMP
    registrado vía `setDelegate:`, con fila en R3 y componente en
    [sp] (quinto argumento AAPCS escrito tras fijar el SP del
    evento) — ambos asertados desde los registros capturados en el
    callback, antes de cualquier getter. Sin delegate/IMP la
    selección por gesto vale igual.
  - Gesto y pintado: captura en `began` con latch tras
    slider/stepper/segmentado y antes que el pan (ended suelto sin
    tracking NO selecciona, espejo del segmentado B33-condiciones;
    el despachador limpia la captura al consumir). El ended aplica
    según su punto: componente por ancho entero por columna
    (`ancho/n` truncado, franja resto sin componente — espejo
    pintado/hit-test como en B33, sin divergencia destapada) y
    fila por Y con alto 36; fuera del rect efectivo o del viewport
    del scroll ancestro no selecciona (scroll descontado como en
    B21/B26). Precedencia declarada: Boton>TabBar>Tabla>Coleccion>
    Slider>Stepper>Segmentado>Picker>Switch. Pintado: texto
    centrado por fila, seleccionada distinguible por componente
    con fondo derivado `UIPickerView#sel`, recorte al rect (C1).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPickerDispatchB35|TestPickerGestoB35|TestPickerScrollB35|TestPintarPickerB35' -v ./maquina/
    === RUN   TestPickerDispatchB35
        picker_b35_test.go:143: picker-dispatch: r2=fila r3=componente discriminados, fuera-de-rango ignora
    --- PASS: TestPickerDispatchB35 (0.00s)
    === RUN   TestPickerGestoB35
        picker_b35_test.go:196: picker-gesto: delegate R3=fila1 [sp]=comp1 capturados
    --- PASS: TestPickerGestoB35 (0.00s)
    === RUN   TestPickerScrollB35
        picker_b35_test.go:275: picker-scroll: fuera-del-viewport no, dentro si
    --- PASS: TestPickerScrollB35 (0.00s)
    === RUN   TestPintarPickerB35
        picker_b35_test.go:318: picker-pintado: sel0(22,48)=#3EDABCFF sel1(142,12)=#3EDABCFF tintaVerde=268
        picker_b35_test.go:348: picker-vacio: sin tinta inventada
    --- PASS: TestPintarPickerB35 (0.00s)
    PASS
    ok  	nucleo/maquina	0.006s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.371s
    ok  	nucleo/loader	0.002s
    ```

- Condiciones del crítico B35 (commit `998e88d`, solo tests: la
  producción ya era correcta por lectura y ningún caso destapó
  divergencia):

  - C1) Delegate discriminante (`TestPickerDelegateDiscriminanteB35`):
    gesto que selecciona fila 2, componente 1, asertando desde lo
    capturado en el callback ANTES de todo getter que R3=2 (fila) y
    [sp]=1 (componente) — un intercambio de registros daría
    R3=1/[sp]=2 y fallaría por construcción.
  - C2) Tres casos antes solo por lectura, ahora ejecutados:
    (a) franja resto con ancho no exacto (200/3=66, resto x[218,220)):
    el toque en la franja no selecciona en ningún componente
    (control positivo en comp2 en la misma máquina);
    (b) gesto cruzado began-en-comp0 → ended-en-comp1(fila2):
    selecciona en el componente del ENDED con su fila, con args
    capturados R3=2/[sp]=1 y comp0 intacto;
    (c) pintado vía el contrato REAL (`RenderizarVistas` desde el
    modelo, sin `FilaPlana` a mano): la seleccionada de comp0 y
    comp2 aparece en su píxel efectivo y la franja resto no pinta
    título ni fondo de celda alguna (barrido).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPickerDelegateDiscriminanteB35|TestPickerRestoCruzadoB35|TestPintarPickerRealB35' -v ./maquina/
    === RUN   TestPickerDelegateDiscriminanteB35
        picker_b35_test.go:373: picker-delegate-discriminante: R3=2 [sp]=1 sin swap
    --- PASS: TestPickerDelegateDiscriminanteB35 (0.00s)
    === RUN   TestPickerRestoCruzadoB35
        picker_b35_test.go:447: picker-resto-cruzado: franja sin componente, cruzado por ended
    --- PASS: TestPickerRestoCruzadoB35 (0.00s)
    === RUN   TestPintarPickerRealB35
        picker_b35_test.go:461: picker-real: sel0(22,58)=#3EDABCFF sel2(154,22)=#3EDABCFF resto(219,30)=#F3BE87FF
    --- PASS: TestPintarPickerRealB35 (0.00s)
    PASS
    ok  	nucleo/maquina	0.009s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.305s
    ok  	nucleo/loader	0.008s
    ```

- Entrega B36 (2026-12-11, misma rama, sin push; commits `45033c2`
  modelo+gesto+pintado, `85f87b5` tests —este handoff va en el
  siguiente):

  - `UIAlertController` mínimo con la simplificación declarada
    habitual, sin fingir `UIAlertAction`/handlers por bloque:
    setters propios `setAlertTitle:`/`setAlertMessage:` (verbatim
    con su NSString, patrón B28) y `setAlertButtonTitles:` +
    `setAlertButtonActions:` (arrays paralelos; botón i = título i
    + acción i, declarados no-API en código). Sin
    título/mensaje/botones: sin crash y sin inventar textos (solo
    se pinta lo declarado; sin frame no hay caja).
  - Presentación reutilizando la pila modal de B23:
    `presentViewController:animated:completion:` apila la alerta
    (el Rect del controlador es el TAMAÑO de la caja; al presentar
    se centra en pantalla) y `dismissViewControllerAnimated:completion:`
    la cierra. Dismiss sin alerta: no-op sin crash. Doble
    presentación sin descartar: SEGUNDA IGNORADA (declarado,
    espejo del duplicado de B23).
  - Gesto: `began` sobre un botón de la alerta presentada lo
    captura antes que cualquier otro control (latch `ToquesUIKit`
    como en B27-condición); el `ended` despacha la acción de ESE
    botón al delegate (`setDelegate:` del case único fusionado;
    dos botones con IMPs distintos discriminados por PC) y
    descarta la alerta. Sin IMP el toque descarta igualmente sin
    crash. Toque fuera de los botones (mensaje/título de la caja
    o fuera de ella): NO descarta ni muta (declarado, como una
    alerta de acción en UIKit). Tracking acotado al gesto
    capturado, espejo segmentado B33-condiciones.
  - Pintado: caja centrada derivada del rect de presentación
    (scroll ancestro no aplica: es modal), título y mensaje
    multilínea por el camino compartido, fila de botones a ancho
    entero `ancho/n` con fondo derivado por botón y títulos
    centrados; recorte a la caja/viewport heredado. Precedencia
    declarada: la captura `began` de la alerta va primera (sus
    botones ganan a lo subyacente — fijado con solape
    botón-alerta/botón-subyacente en el mismo rect); en la cadena
    de `ended`: Boton>…>Picker>Alerta>Switch.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestAlertaDispatchB36|TestAlertaPresentacionB36|TestAlertaGestoB36' -v ./maquina/
    === RUN   TestAlertaDispatchB36
        alerta_b36_test.go:145: alerta-dispatch: titulo/mensaje/botones por setters propios ok
    --- PASS: TestAlertaDispatchB36 (0.00s)
    === RUN   TestAlertaPresentacionB36
        alerta_b36_test.go:183: alerta-pintado: titulo=244 mensaje=804 btn0=376 btn1=360
    --- PASS: TestAlertaPresentacionB36 (0.00s)
    === RUN   TestAlertaGestoB36
        alerta_b36_test.go:294: alerta-gesto: acciones discriminadas, fuera no descarta, precedencia alerta
    --- PASS: TestAlertaGestoB36 (0.00s)
    PASS
    ok  	nucleo/maquina	0.008s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.337s
    ok  	nucleo/loader	0.007s
    ```

- Entrega B33 (2026-12-11, misma rama, sin push; commits `e6e2c11`
  modelo+gesto+pintado, `522dba2` tests —este handoff va en el
  siguiente):

  - `UISegmentedControl` mínimo con la simplificación declarada
    habitual: los segmentos se registran con `setSegmentTitles:`
    (setter propio que toma un NSArray de NSString; NO es API de
    UIKit ni finge la API de inserción de segmentos). Sin títulos:
    sin crash y sin pintar títulos inventados. Sin frame: rect
    cero declarado como en B28/B31.
  - `selectedSegmentIndex` (set/get entero por `_objc_msgSend`):
    sin selección inicial (−1, como UIKit). Fijar −1 deselecciona.
    FUERA DE RANGO declarado: un índice fuera de `[-1,n)` se IGNORA
    conservando la selección previa (con Diag visible), fijado por
    test; reducir los títulos por debajo de la selección la pierde
    a −1. El getter refleja siempre el modelo.
  - Gesto: `began` sobre el control lo captura tras slider/stepper
    y antes que el pan (latch `ToquesUIKit` como en B27-condición:
    el idle intercalado no lo rompe, fijado por test); el `ended`
    selecciona según el segmento de SU x (gesto cruzado incluido).
    `valueChanged` SOLO por gesto y SOLO si el índice cambia (tap
    en el ya seleccionado no redispara), vía el registro
    `addTarget:action:` existente; `setSelectedSegmentIndex:`
    programático nunca dispara (fijado con IMP vivo); sin IMP el
    gesto selecciona sin crash. Precedencia declarada:
    Boton>TabBar>Tabla>Coleccion>Slider>Stepper>Segmentado>Switch.
    El hit-test descuenta scrolls ancestros (transformada
    compartida), siguiendo la posición pintada.
  - Pintado: segmentos a anchos IGUALES enteros derivados del rect
    (`ancho/n` truncado en puntos); la franja derecha restante
    (`ancho − n·entero`) no es de ningún segmento — ni se pinta
    como tal ni selecciona (declarado, espejo pintado/hit-test,
    sin divergencia en el borde). Título centrado por segmento;
    el seleccionado lleva fondo derivado
    `UISegmentedControl#sel` distinguible bajo su título.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestSegmentadoDispatchB33|TestSegmentadoGestoB33|TestPintarSegmentadoB33' -v ./maquina/
    === RUN   TestSegmentadoDispatchB33
        segmento_b33_test.go:158: segmentado-dispatch: −1 inicial, fuera-de-rango ignora, −1 deselecciona
    --- PASS: TestSegmentadoDispatchB33 (0.00s)
    === RUN   TestSegmentadoGestoB33
        segmento_b33_test.go:238: segmentado-gesto: exclusiva, sin redisparo, cruzado por ended, resto sin cambio
    --- PASS: TestSegmentadoGestoB33 (0.00s)
    === RUN   TestPintarSegmentadoB33
        segmento_b33_test.go:261: segmentado-pintado: tinta=156/172/192 sel(88,22)=#B22CBAFF pista(22,22)=#085E51FF resto(219,30)=#085E51FF
        segmento_b33_test.go:287: segmentado-vacio: sin tinta inventada
    --- PASS: TestPintarSegmentadoB33 (0.01s)
    PASS
    ok  	nucleo/maquina	0.028s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.510s
    ok  	nucleo/loader	0.003s
    ```

- Condiciones del crítico B33 (commits `5b33e17` fix, `4651eca`
  tests —este handoff va en el siguiente; tests rojos antes del fix
  en los tres casos nuevos):

  - 1) Ended fuera del rect en Y ya no selecciona: `aplicarSegmentadoDesdeX`
    exige también la Y dentro del rect EFECTIVO (descontado el
    scroll ancestro, espejo de `segmentadoCandidato`) y dentro de
    todos los viewports de esos scroll, antes de aplicar por la X.
    Fijado: began(60,42)→ended(60,500) y →ended(60,−50) sin
    selección ni evento; con scroll ancestro (offset≠0), ended en
    el rect efectivo pero fuera del viewport tampoco selecciona, y
    dentro de ambos sí.
  - 2) Began fuera + ended dentro ya no selecciona: guarda de
    tracking acotada al segmentado — `despacharSegmentadoUIKit`
    solo aplica si un began capturó ESTE control
    (`segmentadoActivo`/`segmentadoObj`, reutilizando el mecanismo
    de captura de slider/stepper). El ended suelto del segmentado
    NO muta por diseño; el de slider/stepper conserva su «ended
    suelto muta» de B30/B32 (suites en verde como evidencia de
    no-regresión: la guarda no es compartida). Los tests de gesto
    existentes pasaron a secuencias began+ended; el ended legítimo
    tras began-dentro se conserva en camino directo, cola e idle
    intercalado sin pérdida.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestSegmentadoEndedFueraRectB33|TestSegmentadoBeganFueraB33|TestSegmentadoScrollEndedB33|TestSegmentadoGestoB33' -v ./maquina/
    === RUN   TestSegmentadoGestoB33
        segmento_b33_test.go:244: segmentado-gesto: exclusiva, sin redisparo, cruzado por ended, resto sin cambio
    --- PASS: TestSegmentadoGestoB33 (0.00s)
    === RUN   TestSegmentadoEndedFueraRectB33
        segmento_b33_test.go:312: segmentado-ended-fuera-y: sin selección ni evento
    --- PASS: TestSegmentadoEndedFueraRectB33 (0.00s)
    === RUN   TestSegmentadoBeganFueraB33
        segmento_b33_test.go:331: segmentado-began-fuera: ended dentro sin tracking no selecciona
    --- PASS: TestSegmentadoBeganFueraB33 (0.00s)
    === RUN   TestSegmentadoScrollEndedB33
        segmento_b33_test.go:379: segmentado-scroll-ended: fuera-del-viewport no, dentro si
    --- PASS: TestSegmentadoScrollEndedB33 (0.00s)
    PASS
    ok  	nucleo/maquina	0.018s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.443s
    ok  	nucleo/loader	0.002s
    ```

- Condición única del crítico B33, 2ª ronda — incierto nº5
  (commits `0af7f1a` fix, `576f079` test —este handoff va en el
  siguiente): `segmentadoActivo` solo se limpiaba en el camino
  directo; si el camino idle consumía el gesto, el activo quedaba
  rancio y un segundo ended suelto podría aplicar como si hubiera
  tracking. Cerrado POR CONSTRUCCIÓN (vía preferida): al consumir,
  `despacharSegmentadoUIKit` limpia `segmentadoActivo` y el objeto
  capturado — espejo del camino directo — sin tocar la semántica
  «ended-suelto muta» de slider/stepper (sus suites siguen verdes).
  Lectura complementaria: la captura pone el latch `ToquesUIKit`
  (B27-condición), así que el idle real ni entra con un gesto en
  curso; la limpieza cierra el hueco también si esa guarda dejara
  de bastar. Test rojo→verde `TestSegmentadoIdleConsumeLimpiaActivoB33`:
  began-dentro → consumo vía el despachador de la cadena idle
  (aplica y dispara) → captura limpia asertada → segundo ended
  suelto dentro del rect sin selección nueva ni evento. Antes del
  fix fallaba en «tras consumo idle: activo=true…, esperado limpio».
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestSegmentadoIdleConsumeLimpiaActivoB33' -v ./maquina/
    === RUN   TestSegmentadoIdleConsumeLimpiaActivoB33
        segmento_b33_test.go:424: segmentado-idle-limpia: consumo idle sin activo rancio
    --- PASS: TestSegmentadoIdleConsumeLimpiaActivoB33 (0.00s)
    PASS
    ok  	nucleo/maquina	0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.243s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B37 (2026-12-11, misma rama, sin push; commits `85c500e`
  loader, `8b8bf5c` demo+generador, `42f2fd8` test —este handoff va
  en el siguiente). Mapa de autoría: las demos web son JSON de
  segmentos crudos (sin trampolinas dyld ni clases registradas); la
  vía ObjC previa es Mach-O vía `cmd/genbin` (ensamblador A32
  propio), que no encaja con la ruta web. Eslabones que faltaban y
  cómo se cerraron sin toolchain nueva: el despacho usa `svc #7`
  directo a `_objc_msgSend`; el registro de clases viaja en el
  campo opcional `clases` de B34; y los IMPs reales de delegados
  viajan en el nuevo campo opcional `metodos` (clase → selector →
  IMP hex) que el Resolver copia a `HLE.Metodos` igual que los
  `ObjCMetodos` de un Mach-O. Escena elegida: DEMO HERMANA
  `web/demos/uikit2.json` (bundle `demo.nucleo.uikit2`, generador
  `cmd/genbin/uikit2.go` enganchado en el `main` de genbin
  reutilizando su mini-ensamblador): la escena B34 y su test quedan
  byte a byte intactos (mismo volcado, verificado en la misma
  corrida). La escena nueva crea por `_objc_msgSend` ventana +
  `UIPickerView` (2 componentes × 3 filas vía `setComponentTitles:`,
  selección fila 2 del componente 1 vía
  `selectRow:inComponent:animated:`) y presenta un
  `UIAlertController` («Aviso») con 2 botones cuyas acciones
  resuelven a IMPs reales del delegate registrado en el JSON.
  NO registrada en `web/demos.js` (territorio de V): ruta
  `demos/uikit2.json`, bundle `demo.nucleo.uikit2`, servida en el
  8773 de B34 (sigue vivo) con `200 3050`. Generador determinista
  verificado: dos regeneraciones seguidas dejan el árbol limpio y
  el mismo sha256 (`e8410745…dbccb`).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDemoUIKit2B37|TestDemoUIKitB34' -v ./maquina/
    === RUN   TestDemoUIKit2B37
        uikit2_demo_b37_test.go:46: uikit2-picker: seleccion=[-1 2]
        uikit2_demo_b37_test.go:79: uikit2-alerta: titulo="Aviso" botones=[{Cancelar cancelar:} {Aceptar aceptar:}] IMPs 0x7600/0x7610 presentada
        uikit2_demo_b37_test.go:85: uikit2-pixeles: picker-sel(162,94)=#CD4B60FF titulo=244 btn1=360
    --- PASS: TestDemoUIKit2B37 (0.00s)
    === RUN   TestDemoUIKitB34
        uikit_demo_b34_test.go:60: uikit-demo: ventana+etiqueta+boton+slider creados por la demo
    --- PASS: TestDemoUIKitB34 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit2.json
    200 3050
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	1.790s
    ok  	nucleo/loader	0.009s
    ```

- Condición (b) del crítico B37 (commits `8546985` fix,
  `db6620b` test —este handoff va en el siguiente): en
  `loader/demo.go` las entradas de `metodos` con clase vacía o
  selector vacío se aceptaban en silencio. Ahora se rechazan con
  el mismo estilo de error que `clases` (error envuelto en
  `ErrJSONInvalido`, retorno `nil, err`). Asserts añadidos a
  `TestDemoJSONClasesB34`: sin campo `metodos` ⇒ `ObjCMetodos==nil`;
  IMP malformado (no-hex) ⇒ error; clase vacía y selector vacío ⇒
  error. Sin cambio para JSON válidos: uikit2 y las demos previas
  cargan igual (suite en verde, incluido el volcado de ambas).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDemoJSONClasesB34|TestDemoUIKit2B37|TestDemoUIKitB34' -v ./loader/ ./maquina/
    === RUN   TestDemoJSONClasesB34
    --- PASS: TestDemoJSONClasesB34 (0.00s)
    PASS
    ok  	nucleo/loader	0.085s
    === RUN   TestDemoUIKit2B37
        uikit2_demo_b37_test.go:79: uikit2-alerta: titulo="Aviso" botones=[{Cancelar cancelar:} {Aceptar aceptar:}] IMPs 0x7600/0x7610 presentada
    --- PASS: TestDemoUIKit2B37 (0.01s)
    === RUN   TestDemoUIKitB34
        uikit_demo_b34_test.go:60: uikit-demo: ventana+etiqueta+boton+slider creados por la demo
    --- PASS: TestDemoUIKitB34 (0.00s)
    PASS
    ok  	nucleo/maquina	0.098s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	2.286s
    ok  	nucleo/loader	0.004s
    ```

- Entrega B38 (2026-12-11, misma rama, sin push; commits `4603e4e`
  selección de tabla por mensaje, `a3f0224` demo+generador,
  `944e912` test —este handoff va en el siguiente). Tercera escena
  web como DEMO HERMANA `web/demos/uikit3.json` (bundle
  `demo.nucleo.uikit3`, NO registrada en `web/demos.js`): generador
  nuevo `cmd/genbin/uikit3.go` reutilizando el mini-ensamblador de
  genbin y los campos `clases`/`metodos` del loader; las escenas
  B34/B37 y sus volcados quedan byte a byte intactos (verificados
  en la misma corrida). Su ARM crea por `_objc_msgSend`/`svc #7`:
  ventana + `UINavigationController` (`initWithRootViewController:`
  con VC «Primero» y `pushViewController:animated:` de VC
  «Segundo», cada uno con su barra B19 y título), y dentro de un
  `UIScrollView` ancestro (hijo del top VC) con
  `setContentOffset:` (0,66) de B13, una `UITableView`
  multi-sección (setters de B22) con la selección fijada desde el
  código demo por mensaje — eslabón que NO existía y se añadió en
  `4603e4e`: `indexPathForRow:inSection:` (devuelve el IndexPath
  modelado) + `selectRow:atIndexPath:animated:scrollPosition:`
  (índice en r2; fuera de rango ignorado conservando, con Diag;
  animated/scrollPosition ignorados declarados). Determinismo
  verificado: dos regeneraciones seguidas dejan el árbol limpio y
  el mismo sha256 (`945043c6…1f56`); el resto de fixtures de genbin
  sin diff. Servida en el 8773 de B34/B37 (sigue vivo):
  `curl …/demos/uikit3.json` → `200 3944`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDemoUIKit3B38|TestDemoUIKitB34|TestDemoUIKit2B37|TestTablaSelectRowPorMensajeB38' -v ./maquina/
    === RUN   TestDemoUIKit3B38
        uikit3_demo_b38_test.go:55: uikit3-nav: pila=[16388 16400] top=0x4010 titulo-top="Segundo"
        uikit3_demo_b38_test.go:81: uikit3-tabla: secciones=2 seleccion=(1,1) offsetY=66
        uikit3_demo_b38_test.go:89: uikit3-pixeles: tituloTop=380 selTabla(24,300)=#399233FF filasDesc=804
    --- PASS: TestDemoUIKit3B38 (0.00s)
    === RUN   TestTablaSelectRowPorMensajeB38
        uikit3_demo_b38_test.go:135: tabla-selectrow-mensaje: (2,0) fijada por mensaje, fuera-de-rango conserva
    --- PASS: TestTablaSelectRowPorMensajeB38 (0.00s)
    === RUN   TestDemoUIKitB34
        uikit_demo_b34_test.go:60: uikit-demo: ventana+etiqueta+boton+slider creados por la demo
    --- PASS: TestDemoUIKitB34 (0.00s)
    PASS
    ok  	nucleo/maquina	0.013s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit3.json
    200 3944
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.216s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B39 (2026-12-11, misma rama, sin push; commits `006aa9a`
  selector de colección, `71ed247` demo+generador, `e67a0d3` test
  —este handoff va en el siguiente). Cuarta escena web como DEMO
  HERMANA `web/demos/uikit4.json` (bundle `demo.nucleo.uikit4`, NO
  registrada en `web/demos.js`: lista para V con ruta/bundle/
  volcado copiables de esta nota), generador nuevo
  `cmd/genbin/uikit4.go` sobre el mini-ensamblador de genbin y los
  campos `clases`/`metodos` del loader; su ARM crea por
  `_objc_msgSend`/`svc #7`: ventana + `UICollectionView`
  multi-sección (2 secciones vía `setCellSections:` de B26) con la
  selección fijada por mensaje desde la propia demo, un
  `UIStepper` a 42 vía `setValue:` y un `UISegmentedControl` en el
  segmento 2 vía `setSelectedSegmentIndex:`. ESLABÓN NUEVO
  declarado (como el selectRow de B38): `selectItemAtIndexPath:animated:scrollPosition:`
  en el HLE — índice en r2, animated/scrollPosition ignorados,
  fuera de rango ignorado conservando (Diag), nunca dispara el
  delegate; fijado además con test directo discriminante
  (indexPathForRow:0 inSection:2 → selección (2,0)). Las escenas
  B34/B37/B38 y sus volcados quedan byte a byte intactos
  (selectores nuevos solo añaden casos; tests verdes en la misma
  corrida). Determinismo verificado: dos regeneraciones dejan el
  árbol limpio y el mismo sha256 (`f04f35e3…838f5`); resto de
  fixtures de genbin sin diff. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit4.json` → `200 2727`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDemoUIKit4B39|TestColeccionSelectItemPorMensajeB39' -v ./maquina/
    === RUN   TestDemoUIKit4B39
        uikit4_demo_b39_test.go:49: uikit4-modelo: coleccion=(1,1) stepper=42 segmentado=2
        uikit4_demo_b39_test.go:58: uikit4-pixeles: coll-sel(102,182)=#5087BAFF seg-sel(208,302)=#FB298AFF stepperCentro=168
    --- PASS: TestDemoUIKit4B39 (0.00s)
    === RUN   TestColeccionSelectItemPorMensajeB39
        uikit4_demo_b39_test.go:99: coleccion-selectitem-mensaje: (2,0) fijada por mensaje, fuera-de-rango conserva
    --- PASS: TestColeccionSelectItemPorMensajeB39 (0.00s)
    PASS
    ok  	nucleo/maquina	0.005s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit4.json
    200 2727
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.221s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B40 (2026-12-11, misma rama, sin push; commits `ea9a08b`
  demo+generador, `0bdce68` test —este handoff va en el siguiente).
  Quinta escena web como DEMO HERMANA `web/demos/uikit5.json`
  (bundle `demo.nucleo.uikit5`, NO registrada en `web/demos.js`:
  ruta/bundle/volcado listos para V en esta nota), generador nuevo
  `cmd/genbin/uikit5.go` sobre el mini-ensamblador de genbin y los
  campos `clases`/`metodos` del loader. Su ARM crea por
  `_objc_msgSend`/`svc #7` con los selectores exactos de los tests
  B15/B28/B31: ventana + `UITextField` con «Secreto» por `setText:`
  y secure activado por `setSecureTextEntry:` (el modelo conserva
  el texto íntegro; el pintado enmascara con • por carácter de la
  primera línea, B31), `UITextView` con dos líneas por `setText:`
  («Primera linea\nSegunda linea», B28) y `UISwitch` encendido por
  `setOn:animated:` (B15). Las escenas B34/B37/B38/B39 y sus
  volcados quedan byte a byte intactos (verificados en la misma
  corrida). Determinismo verificado: dos regeneraciones dejan el
  árbol limpio y el mismo sha256 (`5086cd59…2239`); resto de
  fixtures de genbin sin diff. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit5.json` → `200 1891`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDemoUIKit5B40' -v ./maquina/
    === RUN   TestDemoUIKit5B40
        uikit5_demo_b40_test.go:46: uikit5-modelo: campo="Secreto" secure=true textview="Primera linea\nSegunda linea" switchOn=true
        uikit5_demo_b40_test.go:73: uikit5-secure: enmascara sin mutar (tinta=56 difiere del claro)
        uikit5_demo_b40_test.go:78: uikit5-textview: banda1=576 banda2=616
        uikit5_demo_b40_test.go:85: uikit5-switch: thumb(115,230)=#FFFFFFFF pista(25,230)=#3B6FC1FF
    --- PASS: TestDemoUIKit5B40 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit5.json
    200 1891
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.446s
    ok  	nucleo/loader	0.006s
    ```

- Entrega B41 (2026-12-11, misma rama, sin push; commits `d392c32`
  demo+generador, `a153860` test —este handoff va en el siguiente).
  Sexta escena web como DEMO HERMANA `web/demos/uikit6.json`
  (bundle `demo.nucleo.uikit6`, NO registrada en `web/demos.js`:
  ruta/bundle/volcado listos para V en esta nota), generador nuevo
  `cmd/genbin/uikit6.go` sobre el mini-ensamblador de genbin y los
  campos `clases`/`metodos` del loader. Su ARM crea por
  `_objc_msgSend`/`svc #7` con los selectores exactos de los tests
  B20 (`initWithTitle:image:tag:` por item, `setBadgeValue:`,
  `setItems:`, `setSelectedItem:`): ventana + `UITabBar` inferior
  (0,436,320,44) con tres items («Inicio», «Medio» con badge «5»,
  «Fin») y la selección fijada por mensaje en el tercero. Las
  escenas B34/B37/B38/B39/B40 y sus volcados quedan byte a byte
  intactos (verificados en la misma corrida). Determinismo
  verificado: dos regeneraciones dejan el árbol limpio y el mismo
  sha256 (`91e1b588…d4ba`); resto de fixtures de genbin sin diff.
  Servida en el 8773 (sigue vivo): `curl …/demos/uikit6.json` →
  `200 1887`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDemoUIKit6B41|TestDemoUIKitB34' -v ./maquina/
    === RUN   TestDemoUIKit6B41
        uikit6_demo_b41_test.go:61: uikit6-modelo: items=[Inicio Medio Fin] badgeMedio="5" seleccionado=Fin
        uikit6_demo_b41_test.go:70: uikit6-pixeles: sel(214,438)=#67C566FF titulo0=248 badge=17 titulo2=140
    --- PASS: TestDemoUIKit6B41 (0.01s)
    === RUN   TestDemoUIKitB34
        uikit_demo_b34_test.go:60: uikit-demo: ventana+etiqueta+boton+slider creados por la demo
    --- PASS: TestDemoUIKitB34 (0.00s)
    PASS
    ok  	nucleo/maquina	0.017s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit6.json
    200 1887
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.291s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B42 (2026-12-11, misma rama, sin push; commits `9c1dbba`
  recognizer, `f79ac73` tests —este handoff va en el siguiente):

  - `UIPanGestureRecognizer` mínimo y general (no el pan interno
    del scroll de B27): creación por despacho real con
    `initWithTarget:action:` (target/acción como los controles;
    `addTarget:action:` también se admite y reasigna) y adjunción
    con `addGestureRecognizer:` sobre la vista objetivo (el
    recognizer recuerda su vista). SEGUNDA ADJUNCIÓN declarada:
    ignorada con Diag (a la misma u otra vista); el recognizer
    conserva su primera vista.
  - Máquina de estados sobre began/moved/ended/cancelled:
    `began` dentro de la vista adjunta despacha el estado began
    UNA vez; cada `moved` despacha changed; el `ended` despacha
    ended una vez y el recognizer vuelve a possible (la
    translation del último dispatch queda retenida y legible).
    `translationInView:`/`translation` devuelven el SNAPSHOT
    fijado en el momento de cada dispatch (antes del salto al
    callback, legible desde él), con la convención del pan de B27
    (desplazamiento acumulado en pantalla desde el began);
    `setTranslation:inView:` reinicia el origen para que la
    translation actual pase a ser la fijada. Getter `state`
    (possible=0, began=1, changed=2, ended=3). Sin IMP el
    recognizer rastrea estados/translation sin crash.
  - Bordes declarados y fijados: ended suelto sin began no
    despacha; began fuera de la vista adjunta no captura;
    cancelled vuelve a possible sin ended; segundo began sin
    ended previo REINICIA el origen (y redispara began).
  - Precedencia declarada: la alerta va primero (B36); tras ella,
    el recognizer adjunto captura el began dentro de su vista
    ANTES que slider/stepper/segmentado/picker y que el pan
    interno del scroll — dentro de un `UIScrollView` el
    recognizer captura y el offset del scroll no se mueve (el pan
    de B27 no se rompe: solo cede ante el recognizer adjunto a la
    vista interior). Latch `ToquesUIKit` como en B27-condición:
    el idle intercalado no cierra el gesto.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPanSecuenciaB42|TestPanBordesB42|TestPanPrecedenciaYAdjuncionB42' -v ./maquina/
    === RUN   TestPanSecuenciaB42
        pan_gesture_b42_test.go:143: pan-secuencia: began→changed→ended con translations exactas
    --- PASS: TestPanSecuenciaB42 (0.00s)
    === RUN   TestPanBordesB42
        pan_gesture_b42_test.go:233: pan-bordes: suelto/fuera/cancelled/reinicio/setTranslation/sin-IMP ok
    --- PASS: TestPanBordesB42 (0.01s)
    === RUN   TestPanPrecedenciaYAdjuncionB42
        pan_gesture_b42_test.go:266: pan-precedencia: recognizer gana al hijo, segunda adjunción ignorada
        pan_gesture_b42_test.go:294: pan-en-scroll: recognizer captura, offset intacto
    --- PASS: TestPanPrecedenciaYAdjuncionB42 (0.00s)
    PASS
    ok  	nucleo/maquina	0.012s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.234s
    ok  	nucleo/loader	0.002s
    ```

- Condiciones del crítico B42 (commit `f817bca`, solo tests: ningún
  caso destapó divergencia de producción):

  - 1) `addTarget:action:` reasigna (`TestPanAddTargetReasignaB42`):
    recognizer con IMP inicial A, reasignado a B; el began despacha
    B (PC capturado), no A.
  - 2) `translationInView:` leída DESDE el callback ejecutado
    (`TestPanTranslationDesdeCallbackB42`): un IMP ARM real
    registrado como acción llama al getter vía `svc #7` durante su
    ejecución y los valores exactos por evento (began (0,0), moved
    (30,20), ended (−10,−40)) se leen en los registros justo tras
    retornar el getter, dentro del IMP — la afirmación
    «legible desde el callback» queda probada, sin rebajarla a
    snapshot tras el hecho.
  - 3) Dos recognizers en la misma vista (`TestPanDosRecognizersMismaVistaB42`):
    permitidos ambos adjuntos; gana el de objeto mayor (criterio
    del candidato descendente, declarado en código); el menor
    queda en possible sin capturar.
  - 4) Solape recognizer-vs-slider (`TestPanSolapeSliderB42`): el
    gesto que empieza sobre el slider dentro de la vista con
    recognizer lo captura el recognizer (began/changed/ended) y el
    slider no cambia; tras ended, un tap posterior sobre el slider
    (ended suelto, sin began del recognizer) vuelve a responderle
    — el «ended suelto muta» de B30 intacto.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPanAddTargetReasignaB42|TestPanTranslationDesdeCallbackB42|TestPanDosRecognizersMismaVistaB42|TestPanSolapeSliderB42' -v ./maquina/
    === RUN   TestPanAddTargetReasignaB42
        pan_gesture_b42_test.go:327: pan-addtarget: reasigna A->B y despacha B
    --- PASS: TestPanAddTargetReasignaB42 (0.00s)
    === RUN   TestPanTranslationDesdeCallbackB42
        pan_gesture_b42_test.go:410: pan-translation-callback: valores exactos leídos durante el IMP
    --- PASS: TestPanTranslationDesdeCallbackB42 (0.00s)
    === RUN   TestPanDosRecognizersMismaVistaB42
        pan_gesture_b42_test.go:452: pan-dos-recognizers: gana el de objeto mayor (0x400C > 0x4004)
    --- PASS: TestPanDosRecognizersMismaVistaB42 (0.00s)
    === RUN   TestPanSolapeSliderB42
        pan_gesture_b42_test.go:492: pan-solape-slider: recognizer gana el arrastre, ended-suelto devuelve el slider
    --- PASS: TestPanSolapeSliderB42 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.352s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B43 (2026-12-11, misma rama, sin push; commits `c5120d5`
  escena 1 con acción, `5c256d2` test —este handoff va en el
  siguiente). Cierre del residual de V5 en la propia demo: el botón
  «Pulsa» de la escena 1 ahora registra `addTarget:action:forControlEvents:`
  con la ventana como target real creado por la demo y acción
  `pulsa:`; su IMP es una rutina ARM mínima de la demo (campo
  `metodos`: clase `UIWindow` → `pulsa:`) que deja marca observable
  vía `_NSLog` («PULSADO» en `Mensajes` — se eligió sobre escribir
  a datos porque el STR del IMP no persiste tras el retorno en
  este arnés, observado también en B42). Test por la vía real de
  carga (`TestDemoUIKitB34` extendido): tras cargar+ejecutar, un
  toque en las coordenadas pintadas del botón (100,102) dispara la
  acción (PC == IMP capturado, marca «PULSADO» tras ejecutarlo) y
  las 4 vistas de B34 siguen creándose intactas; toque fuera del
  botón en carga fresca: ni IMP ni marca (control negativo). La
  escena 1 cambia de sha: `00cb918e…b2e` → `8d8fcdfe…29e5` (1931 →
  2216 B); `web/demos.js` NO se toca y su manifiesto NO cita el sha
  de uikit.json (verificado por grep: sin coincidencias), así que
  nada que actualizar ahí por hashes — solo el comportamiento.
  Escenas 2–6 y demás fixtures byte a byte intactos. Determinismo:
  dos regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo): `curl
  …/demos/uikit.json` → `200 2216`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDemoUIKitB34' -v ./maquina/
    === RUN   TestDemoUIKitB34
        uikit_demo_b34_test.go:30: uikit-vista: clase="UIButton" texto="" titulo="Pulsa" slider=0/0
        uikit_demo_b34_test.go:86: uikit-boton-accion: toque dispara IMP 0x8260 y marca PULSADO
        uikit_demo_b34_test.go:109: uikit-demo: ventana+etiqueta+boton+slider creados por la demo
    --- PASS: TestDemoUIKitB34 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit.json
    200 2216
    $ sha256sum web/demos/uikit.json
    8d8fcdfe7a044a830bcee4ecfb2d6ecf3533c9014b28c5862131274d86bc29e5  web/demos/uikit.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.289s
    ok  	nucleo/loader  0.002s
    ```

- Condición menor del crítico B43 (commit `739a74b`, solo
  comentario): la cabecera de `cmd/genbin/uikit.go` decía que el IMP
  dejaba marca en la «palabra de datos «marca»»; el mecanismo real
  es vía `_NSLog` («PULSADO» en Mensajes, visible en el log del
  motor, no estado UI). Comentario corregido sin tocar código del
  generador ni regenerar: `sha256sum web/demos/uikit.json` idéntico
  antes/después (`8d8fcdfe…29e5`), grep de la frase nueva en
  `uikit.go:10` y gate en verde.

- Regresión B43/V5 al integrar en main (commits `e79e26a`
  producción portada, `161ca02` test adaptado —este handoff va en
  el siguiente): `TestToqueDemoVisiblePromueveYEntregaV5` (en main,
  no en esta línea) fallaba en destino con
  `ToquesEntregados=0, esperado 1`: aseveraba que el toque en
  (100,101) caía al fallback sin handler, pero B43 dio al botón un
  `addTarget:action:` real y ahora lo consume el IMP. Traído el test
  tal cual de main a esta rama y reproducido el ROJO exacto (línea
  74: `ToquesEntregados=0, esperado 1`) tras portar fielmente de
  main el bloque de promoción por ventana visible y el fallback
  `imp==0` tras la cadena de controles a `enviarToqueSelector` de
  esta línea (`maquina/dyld.go`, commit `e79e26a` — al integrar por
  cherry-pick sobre main, ese hunk duplica el de V5 ya presente
  allí y puede descartarse al fusionar; en esta rama era necesario
  para reproducir el mismo fallo de destino). Arreglo del test
  conservando su intención (la ruta nueva de V5): toque en el botón
  ⇒ promoción intacta + dispatch al IMP `pulsa:` (PC capturado y
  marca «PULSADO» tras ejecutarlo, como en `TestDemoUIKitB34`),
  con `ToquesEntregados` quedando a 0: con imp de vista=0 en esta demo,
  el único incremento alcanzable es el fallback sin handler (con
  handler genérico de vista también incrementaría en `dyld.go`;
  semántica previa: el control que consume no cuenta entrega a la
  vista — análisis por lectura de `enviarToqueSelector`, sin
  divergencia de producción que corregir más allá del puerto);
  cobertura de fallback
  conservada con el toque fuera de controles (160,430):
  `ToquesEntregados` incrementa a 1 sin dispatch a IMP. Descarte
  sin ventana visible intacto. Escena 1 sin cambio de sha
  (`8d8fcdfe…29e5`). Gate verde EN ESTA RAMA con el test V5
  presente.
  - Salidas literales:

    ```
    # antes (rojo reproducido): toque_demo_v5_test.go:74: ToquesEntregados=0, esperado 1 (entregado sin handler) --- FAIL
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestToqueDemoVisiblePromueveYEntregaV5|TestToqueSinVentanaVisibleDescartaV5' -v ./maquina/
    === RUN   TestToqueDemoVisiblePromueveYEntregaV5
        toque_demo_v5_test.go:95: toque-demo-v5: botón (100,101) promovido y despachado al IMP 0x8260 (marca PULSADO)
        toque_demo_v5_test.go:109: toque-demo-v5: fallback sin handler en (160,430) entregado: toques=1
    --- PASS: TestToqueDemoVisiblePromueveYEntregaV5 (0.00s)
    === RUN   TestToqueSinVentanaVisibleDescartaV5
        toque_demo_v5_test.go:149: toque-demo-v5: sin ventana visible el toque se descarta sin promoción ni entrega
    --- PASS: TestToqueSinVentanaVisibleDescartaV5 (0.00s)
    PASS
    ok  	nucleo/maquina	0.006s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.270s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B44 (2026-12-11, misma rama, sin push; commits `92d0954`
  escena 7 generador+JSON, `f92a4c8` test —este handoff va en el
  siguiente). Séptima escena web ejecutable
  `web/demos/uikit7.json` (bundle `demo.nucleo.uikit7`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit7.json`, 1447 B, sha256 nuevo
  `53488655…dbb6d7`), generada por `cmd/genbin/uikit7.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–6 byte a byte intactas: mismos sha256 tras regenerar).
  Mapa: el ARM de la demo crea por `_objc_msgSend` (svc #7) la
  ventana clave visible y una `UIView` objetivo (20,20,280,280),
  crea un `UIPanGestureRecognizer` con `initWithTarget:action:`
  (target = la propia ventana creada por la demo; acción
  `alMover:`) y lo adjunta con `addGestureRecognizer:` — selectores
  y semántica exactos de B42, sin eslabón simulado: todo el camino
  creación→init→adjunción lo ejecuta el código de la demo. El IMP
  de `alMover:` (clase `UIWindow`, campo `metodos`) es ARM real:
  mueve el recognizer de r2 a r0, llama a `translationInView:` vía
  svc #7 DURANTE el callback y deja marca «PAN» vía `_NSLog`
  (svc #6, como B43). Layout fijo del IMP (mov r0,r2 +
  movw/movt r1 + svc #7 = 4 instrucciones): al retornar el getter
  el PC es IMP+0x10, con r0/r1 = dx/dy — el test avanza instrucción
  a instrucción hasta ese PC y lee los registros EN ese instante,
  dentro del IMP (mismo método que la condición 2 de B42; no se
  usa captura por STR a memoria). Lo declarado: la translation que
  lee el IMP es el snapshot fijado por el dispatch antes del salto
  (semántica B42); la vista pasada a `translationInView:` se ignora
  (declarado en dyld.go). Test por la vía real (`TestDemoUIKit7B44`:
  loader JSON → `Ejecutar`, sin montar HLE a mano ni fijar
  `UIActiva` — la promoción V5 actúa en el primer toque):
  began→moved→moved→ended despacha began/changed/changed/ended
  con translations (0,0), (30,20), (20,40), (−10,−40) leídas desde
  el callback, estados 1/2/2/0 vía getter `state` y una marca
  «PAN» por fase; ended suelto sin began en carga fresca no
  despacha ni deja marca (control negativo). Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo sha256.
  Servida en el 8773 (sigue vivo): `curl …/demos/uikit7.json` →
  `200 1447`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit7B44 -v ./maquina/
    === RUN   TestDemoUIKit7B44
        uikit7_demo_b44_test.go:98: uikit7-demo: ventana=0x4000 vista=0x4004 recognizer=0x4008 IMP=0x8138
        uikit7_demo_b44_test.go:148: uikit7-pan: began en (120,140) leído en callback (0,0) estado=1
        uikit7_demo_b44_test.go:153: uikit7-pan: moved en (150,160) leído en callback (30,20) estado=2
        uikit7_demo_b44_test.go:154: uikit7-pan: moved en (140,180) leído en callback (20,40) estado=2
        uikit7_demo_b44_test.go:155: uikit7-pan: ended en (110,100) leído en callback (-10,-40) estado=0
        uikit7_demo_b44_test.go:179: uikit7-pan-negativo: ended suelto sin began no despacha
    --- PASS: TestDemoUIKit7B44 (0.00s)
    PASS
    ok  	nucleo/maquina	0.003s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit7.json
    200 1447
    $ sha256sum web/demos/uikit7.json
    53488655d2908999fddeb205c4746c3f1fa65a872f76ee91a5149d6d9bdbb6d7  web/demos/uikit7.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.237s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B45 (2026-12-11, misma rama, sin push; commits `92ad149`
  modelo, `2ff398f` tests —este handoff va en el siguiente).
  `UITapGestureRecognizer` mínimo reutilizando la maquinaria de
  B42 sin camino paralelo: mismo registro (`PanRecogUI`, con campo
  `EsTap`), misma adjunción (`addGestureRecognizer:`; segunda
  adjunción del mismo recognizer ignorada con Diag, como en B42),
  mismo target/acción (`initWithTarget:action:` y
  `addTarget:action:` que reasigna, verificados) y mismo slot único
  de tracking en `enviarToqueSelector`. El tipo lo fija la clase del
  receptor en `alloc`/`initWithTarget:`/`addTarget:`. Lo declarado:
  - Umbral: desplazamiento euclídeo desde el began ≤ 10 puntos
    (`umbralTapPuntos = 10`, constante en `frameworks.go`).
  - Estados: durante el tracking el tap permanece en `possible`
    sin despachar nada (began y moved consumidos en silencio);
    al llegar el ended dentro del umbral despacha UNA vez con
    estado `recognized` (= 3, mismo valor que `ended` en UIKit)
    fijado DURANTE el callback —leído dentro del IMP real vía el
    getter `state` por svc #7 en los tests— y queda en
    `recognized` hasta el siguiente began, que lo rearma a
    `possible`. Si un moved supera el umbral, el reconocimiento
    se cancela a `possible` SIN dispatch y el tracking termina
    (ese moved se consume; las fases posteriores siguen la cadena
    normal); un ended directo ya sobre el umbral también cancela
    sin dispatch (consumido). `cancelled` vuelve a `possible` sin
    dispatch, como en B42. Ended suelto sin began: sin dispatch.
    Sin IMP: rastrea y fija estado sin crash.
  - Precedencia: la captura en began ocupa la misma posición que
    el pan de B42 (tras la alerta, antes que
    slider/stepper/segmentado/picker, que el pan de scroll B27 y
    que el dispatch de botones del ended). Tap adjunto vs botón
    hijo en el mismo punto: gana el tap limpio (captura en began,
    consume el ended; fijado por test con el punto dentro del
    botón, cuyo IMP nunca se despacha). Tap y pan en la misma
    vista: MUTUAMENTE EXCLUYENTES por construcción — el began
    elige un solo recognizer (el de objeto mayor, regla B42) y
    solo ese rastrea el gesto: con tap mayor, el tap limpio
    reconoce y el arrastre lo cancela sin que el pan participe;
    con pan mayor, el gesto es de pan (began/ended B42) y el tap
    nunca participa (ambas órdenes fijadas por test).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTap' -v ./maquina/
    === RUN   TestTapLimpioGanaBotonB45
        tap_gesture_b45_test.go:232: tap-limpio: recognized una vez en (62,42) con estado 3 en callback; gana al botón
    --- PASS: TestTapLimpioGanaBotonB45 (0.00s)
    === RUN   TestTapBajoUmbralB45
        tap_gesture_b45_test.go:256: tap-bajo-umbral: moved (105,103) sin dispatch; ended (107,104) reconoce
    --- PASS: TestTapBajoUmbralB45 (0.00s)
    === RUN   TestTapArrastreCancelaB45
        tap_gesture_b45_test.go:292: tap-arrastre: moved a +30 y ended directo a +35 cancelan sin dispatch
    --- PASS: TestTapArrastreCancelaB45 (0.00s)
    === RUN   TestTapEndedSueltoYSinImpB45
        tap_gesture_b45_test.go:326: tap-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash
    --- PASS: TestTapEndedSueltoYSinImpB45 (0.00s)
    === RUN   TestTapAddTargetReasignaB45
        tap_gesture_b45_test.go:353: tap-addtarget: reasigna A->B y despacha B
    --- PASS: TestTapAddTargetReasignaB45 (0.00s)
    === RUN   TestTapVsPanMismaVistaB45
        tap_gesture_b45_test.go:395: tap-vs-pan: tap mayor reconoce el tap y cancela el arrastre; el pan no participa
        tap_gesture_b45_test.go:419: tap-vs-pan: pan mayor se queda el gesto; el tap no participa
    --- PASS: TestTapVsPanMismaVistaB45 (0.00s)
    PASS
    ok  	nucleo/maquina	0.005s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.230s
    ok  	nucleo/loader	0.004s
    ```

- Condiciones del crítico B45 (commits `114abe3` tests,
  `235e975` fixes —esta nota va en el siguiente):
  - 1) Rearme + botón vivo (`TestTapRearmeYBotonVivoB45`): el
    segundo tap limpio despacha UNA segunda vez — el began ya
    rearmaba a `possible` desde `recognized`, verificado por
    ejecución sin cambio de producción— y un tap posterior sobre
    el botón (ended sin began del recognizer) despacha SU IMP
    (PC = 0x7000 capturado).
  - 2) Diag por tipo (cosmético CONFIRMADO): `despacharPanRecog`
    nombraba siempre `UIPanGestureRecognizer`; ahora elige el
    nombre según `EsTap` (mismo patrón que el `cancelled`).
  - 3) Doble began / slot robado (heredado B42): un segundo began
    de OTRO recognizer sin ended previo roba el slot; semántica
    elegida y fijada: el recognizer previo vuelve a `possible`
    (estado y translation a cero, Diag «robado por un segundo
    began») sin ended tardío, y el nuevo rastrea normal; si es el
    MISMO recognizer, el reinicio de origen de B42 queda intacto.
    Rojo reproducido antes del fix (`A quedó en estado 1
    (zombie)`) y verde después (`TestDobleBeganRobaSlotB45`, dos
    panes en vistas solapadas). Sin romper: rearme del tap,
    reinicio B42 del mismo recognizer ni el ended-suelto de
    slider/stepper (suite completa verde).
  - Volcado literal:

    ```
    # antes (rojo): tap_gesture_b45_test.go:550: al robar el slot A quedó en estado 1 (zombie), esperado possible(0) --- FAIL
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTap|TestDobleBegan|TestPan' -v ./maquina/
    === RUN   TestTapRearmeYBotonVivoB45
        tap_gesture_b45_test.go:472: tap-rearme: segundo tap reconoce otra vez y el botón despacha su IMP 0x7000
    --- PASS: TestTapRearmeYBotonVivoB45 (0.00s)
    === RUN   TestDobleBeganRobaSlotB45
        tap_gesture_b45_test.go:580: doble-began: B roba el slot, A vuelve a possible sin zombie y B termina normal
    --- PASS: TestDobleBeganRobaSlotB45 (0.00s)
    PASS
    ok  	nucleo/maquina	0.011s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.236s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B46 (2026-12-11, misma rama, sin push; commits `4e23048`
  escena 8 generador+JSON, `c23f7a7` test —este handoff va en el
  siguiente). Octava escena web ejecutable
  `web/demos/uikit8.json` (bundle `demo.nucleo.uikit8`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit8.json`, 1421 B, sha256 nuevo
  `58ac06da…224a2e`), generada por `cmd/genbin/uikit8.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–7 byte a byte intactas: mismos sha256 tras regenerar).
  Mapa: el ARM de la demo crea por `_objc_msgSend` (svc #7) la
  ventana clave visible y una `UIView` objetivo (20,20,280,280),
  crea un `UITapGestureRecognizer` con `initWithTarget:action:`
  (target = la propia ventana creada por la demo; acción
  `alTocar:`) y lo adjunta con `addGestureRecognizer:` —
  selectores y semántica exactos de B45 (umbral declarado de 10 pt
  euclídeos en el modelo), sin eslabón simulado. El IMP de
  `alTocar:` (clase `UIWindow`, campo `metodos`) es ARM real: mueve
  el recognizer de r2 a r0, llama al getter `state` vía svc #7
  DURANTE el callback y deja marca «TAP» vía `_NSLog` (svc #6, como
  B43/B44). Layout fijo del IMP (mov r0,r2 + movw/movt r1 + svc #7
  = 4 instrucciones): al retornar el getter el PC es IMP+0x10, con
  r0 = estado — el test avanza instrucción a instrucción hasta ese
  PC y lee el registro EN ese instante, dentro del IMP (mismo
  método que la condición 2 de B42 y B44; no se usa captura por STR
  a memoria). Lo declarado: el estado vale `recognized` (3) durante
  el callback porque el dispatch lo fija antes del salto con el
  snapshot del ended (semántica B45); tras el callback queda en
  `recognized` hasta el siguiente began. Test por la vía real
  (`TestDemoUIKit8B46`: loader JSON → `Ejecutar`, sin montar HLE a
  mano ni fijar `UIActiva` — la promoción V5 actúa en el primer
  toque, como en B44): (a) tap limpio began+ended dentro del umbral
  ⇒ dispatch una vez con estado 3 leído en el callback y marca
  «TAP» (began sin dispatch, en `possible`); (b) arrastre con moved
  a +35 (> 10 pt) en carga fresca ⇒ cancelación sin dispatch ni
  marca, estado `possible` (control negativo). Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo sha256.
  Servida en el 8773 (sigue vivo): `curl …/demos/uikit8.json` →
  `200 1421`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit8B46 -v ./maquina/
    === RUN   TestDemoUIKit8B46
        uikit8_demo_b46_test.go:101: uikit8-demo: ventana=0x4000 vista=0x4004 tap=0x4008 IMP=0x8138
        uikit8_demo_b46_test.go:148: uikit8-tap: limpio en (121,141) reconocido con estado 3 leído en callback
        uikit8_demo_b46_test.go:172: uikit8-tap-arrastre: moved a +35 cancela sin dispatch ni marca
    --- PASS: TestDemoUIKit8B46 (0.08s)
    PASS
    ok  	nucleo/maquina	0.089s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit8.json
    200 1421
    $ sha256sum web/demos/uikit8.json
    58ac06da335f88b52fe4e7cbecd1b6ef4d7a691b548fc7e5de39ff41ce224a2e  web/demos/uikit8.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	3.501s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B47 (2026-12-11, misma rama, sin push; commits `c0cdd04`
  modelo, `b0aed95` tests —este handoff va en el siguiente).
  `UILongPressGestureRecognizer` mínimo reutilizando la maquinaria
  B42/B45 sin camino paralelo: mismo registro (`PanRecogUI` con
  `EsLongPress` junto a `EsTap`), misma adjunción (segunda
  adjunción ignorada), mismo slot único de tracking y misma
  selección por objeto mayor; el tipo lo fija la clase del receptor
  en `alloc`/`initWithTarget:`/`addTarget:` (que reasigna).
  Lo declarado:
  - Duración mínima: **100 pasos** de ejecución del modelo
    (`Maquina.Pasos`, el reloj de instrucciones entre eventos;
    `duracionMinimaLongPressPasos = 100`). El arnés de tests avanza
    pasos entre eventos con un bucle inocuo `b .` (pasos directos
    `Paso()`); la condición se evalúa en moved/ended.
  - Tolerancia: **10 pt euclídeos** desde el began (mismo valor que
    el umbral de tap B45; `toleranciaLongPressPuntos = 10`).
  - Estados: began inicia el tracking SIN despachar (estado
    `possible`, `PasosBegan` fijado); al cumplirse duración dentro
    de tolerancia en un moved, despacha `began` UNA vez
    (estado=began leído dentro del callback vía getter `state` por
    svc #7); los moved posteriores (ya reconocido, aunque se aleje)
    despachan `changed`; el ended despacha `ended` una vez y vuelve
    a `possible`. Colapsado declarado: si el primer evento tras
    cumplirse la duración es el ended, despacha `began` una vez y
    queda en `began` (legible en el callback) hasta el siguiente
    began, que rearma.
  - Cancelación: soltar antes de la duración mínima ⇒ sin dispatch
    (soltado pronto, fijado); moverse más allá de la tolerancia
    antes de reconocer (en moved o en el propio ended) ⇒ cancelado
    sin dispatch y tracking terminado (fijado en ambas vías);
    ended suelto sin began ⇒ sin dispatch; sin IMP rastrea y fija
    estados sin crash.
  - Exclusión/precedencia: misma posición que pan/tap (tras la
    alerta, antes que …, controles y pan de scroll). Tap y
    long-press en la misma vista se excluyen por objeto mayor
    (slot único): long-press mayor ⇒ el gesto es del long-press
    (reconoce por duración, sin tap); tap mayor ⇒ tap limpio del
    tap y el long-press nunca participa (ambas órdenes fijadas).
    Segundo began de otro recognizer: roba el slot y resetea al
    previo (semántica B45-condiciones, conservada e incluida en el
    reset `Reconocido`/`PasosBegan`).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestLongPress' -v ./maquina/
    === RUN   TestLongPressSecuenciaB47
        longpress_b47_test.go:236: longpress-secuencia: began(1)->changed(2)->ended->possible con duración 120>=100
        longpress_b47_test.go:257: longpress-colapsado: ended tras duración despacha began una vez y termina
    --- PASS: TestLongPressSecuenciaB47 (0.00s)
    === RUN   TestLongPressSoltadoProntoB47
        longpress_b47_test.go:290: longpress-pronto: 40<100 pasos suelta sin dispatch (con y sin moved)
    --- PASS: TestLongPressSoltadoProntoB47 (0.00s)
    === RUN   TestLongPressToleranciaB47
        longpress_b47_test.go:337: longpress-tolerancia: +25/+40/+12 sobre 10 pt cancelan sin dispatch
    --- PASS: TestLongPressToleranciaB47 (0.01s)
    === RUN   TestLongPressEndedSueltoYSinImpB47
        longpress_b47_test.go:375: longpress-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash
    --- PASS: TestLongPressEndedSueltoYSinImpB47 (0.08s)
    === RUN   TestLongPressVsTapB47
        longpress_b47_test.go:406: lp-vs-tap: long-press mayor reconoce por duración; el tap no participa
        longpress_b47_test.go:429: lp-vs-tap: tap mayor se queda el tap limpio; el long-press no participa
    --- PASS: TestLongPressVsTapB47 (0.00s)
    PASS
    ok  	nucleo/maquina	0.099s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	1.188s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B48 (2026-12-11, misma rama, sin push; commits `5d7bdd3`
  escena 9 generador+JSON, `be80fd3` test —este handoff va en el
  siguiente). Novena escena web ejecutable
  `web/demos/uikit9.json` (bundle `demo.nucleo.uikit9`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit9.json`, 1437 B, sha256 nuevo
  `466a3be6…ffb71`), generada por `cmd/genbin/uikit9.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–8 byte a byte intactas: mismos sha256 tras regenerar).
  Mapa: el ARM de la demo crea por `_objc_msgSend` (svc #7) la
  ventana clave visible y una `UIView` objetivo (20,20,280,280),
  crea un `UILongPressGestureRecognizer` con
  `initWithTarget:action:` (target = la propia ventana creada por
  la demo; acción `alPresionar:`) y lo adjunta con
  `addGestureRecognizer:` — selectores y semántica exactos de B47
  (duración mínima de 100 pasos del modelo y tolerancia euclídea
  de 10 pt declaradas en el modelo), sin eslabón simulado. El IMP
  de `alPresionar:` (clase `UIWindow`, campo `metodos`) es ARM
  real: mueve el recognizer de r2 a r0, llama al getter `state` vía
  svc #7 DURANTE el callback y deja marca «LP» vía `_NSLog`
  (svc #6, como B43/B44/B46). Layout fijo del IMP (mov r0,r2 +
  movw/movt r1 + svc #7 = 4 instrucciones): al retornar el getter
  el PC es IMP+0x10, con r0 = estado — el test avanza instrucción a
  instrucción hasta ese PC y lee el registro EN ese instante,
  dentro del IMP (mismo método que B42-condiciones/B44/B46; no se
  usa captura por STR a memoria). Lo declarado: el estado vale
  `began` (1) / `changed` (2) durante sus callbacks porque el
  dispatch los fija antes del salto (semántica B47); el del ended
  vuelve a `possible` antes de ejecutar el IMP (patrón B42). El
  avance de pasos entre eventos reutiliza el arnés de B47 (bucle
  inocuo `b .` con pasos directos, reactivando la máquina en cada
  iteración). Test por la vía real (`TestDemoUIKit9B48`: loader
  JSON → `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva` —
  la promoción V5 actúa en el primer toque, como en B44/B46):
  (a) began + espera de 120 pasos dentro de tolerancia + moved ⇒
  `began` despachado una vez con estado 1 leído en el callback,
  moved posterior ⇒ `changed` (estado 2 leído en callback), ended
  ⇒ ended y vuelta a `possible`, una marca «LP» por dispatch;
  (b) control negativo en carga fresca: soltar tras 40 pasos
  (< 100) ⇒ sin dispatch ni marca. Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo sha256.
  Servida en el 8773 (sigue vivo): `curl …/demos/uikit9.json` →
  `200 1437`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit9B48 -v ./maquina/
    === RUN   TestDemoUIKit9B48
        uikit9_demo_b48_test.go:142: uikit9-demo: ventana=0x4000 vista=0x4004 longpress=0x4008 IMP=0x8138
        uikit9_demo_b48_test.go:172: uikit9-longpress: began leído en callback con estado 1 tras 120>=100 pasos
        uikit9_demo_b48_test.go:193: uikit9-longpress: changed(2) y ended despachados; vuelta a possible
        uikit9_demo_b48_test.go:214: uikit9-longpress-pronto: 40<100 pasos suelta sin dispatch ni marca
    --- PASS: TestDemoUIKit9B48 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit9.json
    200 1437
    $ sha256sum web/demos/uikit9.json
    466a3be69a30016547fed2223d7c8fd2a84b773ac5ff1105897d6a6a912ffb71  web/demos/uikit9.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	2.396s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B49 (2026-12-11, misma rama, sin push; commits `ae469e5`
  modelo, `cfb3feb` tests —este handoff va en el siguiente).
  `UISwipeGestureRecognizer` mínimo reutilizando la maquinaria
  B42/B45/B47 sin camino paralelo: mismo registro (`PanRecogUI`
  con `EsSwipe`), misma adjunción (segunda ignorada), mismo slot
  único y selección por objeto mayor; el tipo lo fija la clase del
  receptor en `alloc`/`initWithTarget:`/`addTarget:`.
  Lo declarado:
  - Direcciones: máscara entera estilo UIKit vía `setDirection:`
    (Right=1, Left=2, Up=4, Down=8; getter `direction:`); en
    coordenadas de pantalla dy<0 es Up y dy>0 es Down. **Sin
    configurar, la máscara es 0 = ninguna dirección** (defecto
    declarado y fijado).
  - Umbral: desplazamiento longitudinal (eje dominante; empate
    |dx|=|dy| ⇒ horizontal) ≥ **30 pt** (`umbralSwipePuntos`) en
    dirección configurada, con transversal ≤ **15 pt**
    (`toleranciaTransversalSwipePuntos`).
  - Estados: began sin dispatch (`possible`); al cruzar el umbral
    en moved despacha UNA vez `recognized` (=3, leído dentro del
    IMP real vía getter `state` svc #7) y el tracking sigue hasta
    el ended SIN más dispatches (moved posteriores no re-despachan;
    el ended vuelve a `possible`). Si la condición se cumple justo
    en el ended, despacha `recognized` una vez y queda `recognized`
    hasta el siguiente began (rearma a `possible`).
  - Cancelación sin dispatch: dirección no configurada al cruzar
    el umbral (en moved o en ended) y transversal > 15 antes de
    reconocer terminan el tracking a `possible`; soltar bajo el
    umbral no despacha; ended suelto sin began ⇒ sin dispatch; sin
    IMP rastrea y fija estado sin crash.
  - Exclusión/precedencia: misma captura que pan/tap/long-press
    (tras la alerta, antes que …, controles y scroll). Swipe y tap
    en la misma vista se excluyen por objeto mayor (slot único):
    swipe mayor ⇒ reconoce el arrastre sin tap; tap mayor ⇒ tap
    limpio del tap sin swipe (ambas órdenes fijadas). La misma
    construcción cubre pan/long-press por el slot compartido.
    Segundo began de otro recognizer: roba el slot y resetea al
    previo (semántica B45-condiciones, conservada).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestSwipe' -v ./maquina/
    === RUN   TestSwipeDireccionConfiguradaB49
        swipe_b49_test.go:206: swipe-configurada: Right +35/+2 reconoce una vez (estado 3 en callback); ended a possible
    --- PASS: TestSwipeDireccionConfiguradaB49 (0.00s)
    === RUN   TestSwipeDireccionNoConfiguradaB49
        swipe_b49_test.go:243: swipe-no-configurada: Right con máscara Left y sin configurar (0) cancelan sin dispatch
    --- PASS: TestSwipeDireccionNoConfiguradaB49 (0.00s)
    === RUN   TestSwipeBajoUmbralYTransversalB49
        swipe_b49_test.go:282: swipe-bajoumbral-transversal: +18 al soltar y transversal 25>15 no despachan
    --- PASS: TestSwipeBajoUmbralYTransversalB49 (0.00s)
    === RUN   TestSwipeEndedSueltoYSinImpB49
        swipe_b49_test.go:312: swipe-suelto-sinimp: ended suelto no despacha; sin IMP reconoce sin crash
    --- PASS: TestSwipeEndedSueltoYSinImpB49 (0.00s)
    === RUN   TestSwipeVsTapB49
        swipe_b49_test.go:340: swipe-vs-tap: swipe mayor reconoce el arrastre; el tap no participa
        swipe_b49_test.go:363: swipe-vs-tap: tap mayor se queda el tap limpio; el swipe no participa
    --- PASS: TestSwipeVsTapB49 (0.00s)
    PASS
    ok  	nucleo/maquina	0.009s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	3.790s
    ok  	nucleo/loader	0.080s
    ```

- Condiciones del crítico B49 (commits `fb72504` tests, `9f52d0a`
  guarda —esta nota va en el siguiente):
  - 1) Ended-colapsado fijado (`TestSwipeEndedColapsadoB49`):
    began→ended directo a +35 sin moved despacha `recognized` una
    vez con estado 3 LEÍDO DENTRO del IMP real (getter `state`
    svc #7 en callback), queda en `recognized`, y el siguiente
    began rearma a `possible` y re-reconoce.
  - 2) Exclusiones swipe-vs-pan y swipe-vs-longpress fijadas en
    AMBAS órdenes (`TestSwipeVsPanB49`,
    `TestSwipeVsLongPressB49`): mayor reconoce su gesto y el otro
    nunca participa (estado `possible`, sin dispatch); la
    construcción compartida (slot único + objeto mayor) sí lo
    garantiza, verificado por ejecución —sin rebaje a «por
    construcción, sin fijar»—.
  - 3) Positivo Up (dy<0 con máscara Up despacha) y fronteras
    exactas con valores pivote (`TestSwipePositivoFronterasB49`):
    longitudinal exactamente 30 reconoce (`>=`), transversal
    exactamente 15 reconoce (`>` cancela), transversal 16 cancela
    sin dispatch. Guarda opcional añadida: `setDirection:`/
    `direction:` solo actúan si `EsSwipe` (un pan los ignora:
    no almacena máscara y el getter devuelve 0;
    `TestSwipeSetDirectionSoloSwipeB49`, rojo→verde: antes del fix
    el pan almacenaba Direcciones=1).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestSwipe' -v ./maquina/
    === RUN   TestSwipeEndedColapsadoB49
        swipe_b49_test.go:404: swipe-colapsado: ended directo +35 reconoce (3 en callback), rearma y re-reconoce
    --- PASS: TestSwipeEndedColapsadoB49 (0.00s)
    === RUN   TestSwipePositivoFronterasB49
        swipe_b49_test.go:422: swipe-up: dy=-38 con máscara Up reconoce
        swipe_b49_test.go:431: swipe-frontera30: longitudinal exactamente 30 reconoce
        swipe_b49_test.go:440: swipe-frontera15: transversal exactamente 15 reconoce
        swipe_b49_test.go:453: swipe-frontera16: transversal 16 cancela sin dispatch
    --- PASS: TestSwipePositivoFronterasB49 (0.00s)
    === RUN   TestSwipeVsPanB49
        swipe_b49_test.go:579: swipe-vs-pan: swipe mayor reconoce el arrastre; el pan no participa
        swipe_b49_test.go:607: swipe-vs-pan: pan mayor se queda el gesto; el swipe no participa
    --- PASS: TestSwipeVsPanB49 (0.00s)
    === RUN   TestSwipeVsLongPressB49
        swipe_b49_test.go:634: swipe-vs-lp: swipe mayor reconoce el arrastre; el long-press no participa
        swipe_b49_test.go:662: swipe-vs-lp: long-press mayor reconoce por duración; el swipe no participa
    --- PASS: TestSwipeVsLongPressB49 (0.00s)
    === RUN   TestSwipeSetDirectionSoloSwipeB49
        swipe_b49_test.go:682: swipe-guarda: setDirection: en pan se ignora; en swipe fija Right
    --- PASS: TestSwipeSetDirectionSoloSwipeB49 (0.01s)
    PASS
    ok  	nucleo/maquina	0.097s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	2.497s
    ok  	nucleo/loader	0.005s
    ```

- Entrega B50 (2026-12-11, misma rama, sin push; commits `c797a93`
  escena 10 generador+JSON, `8d06d8e` test —este handoff va en el
  siguiente). Décima escena web ejecutable
  `web/demos/uikit10.json` (bundle `demo.nucleo.uikit10`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit10.json`, 1506 B, sha256 nuevo
  `8ccf1b7e…cf8ec`), generada por `cmd/genbin/uikit10.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–9 byte a byte intactas: mismos sha256 tras regenerar).
  Mapa: el ARM de la demo crea por `_objc_msgSend` (svc #7) la
  ventana clave visible y una `UIView` objetivo (20,20,280,280),
  crea un `UISwipeGestureRecognizer` con `initWithTarget:action:`
  (target = la propia ventana creada por la demo; acción
  `alDeslizar:`), le configura la dirección Right con
  `setDirection:` y lo adjunta con `addGestureRecognizer:` —
  selectores y semántica exactos de B49 (umbral longitudinal ≥30 pt,
  transversal ≤15 pt declarados en el modelo), sin eslabón
  simulado. El IMP de `alDeslizar:` (clase `UIWindow`, campo
  `metodos`) es ARM real: mueve el recognizer de r2 a r0, llama al
  getter `state` vía svc #7 DURANTE el callback y deja marca
  «SWIPE» vía `_NSLog` (svc #6, como B43/B44/B46/B48). Layout fijo
  del IMP (mov r0,r2 + movw/movt r1 + svc #7 = 4 instrucciones): al
  retornar el getter el PC es IMP+0x10, con r0 = estado — el test
  avanza instrucción a instrucción hasta ese PC y lee el registro
  EN ese instante, dentro del IMP (mismo método que
  B42-condiciones/B44/B46/B48; no se usa captura por STR a
  memoria). Lo declarado: el estado vale `recognized` (3) durante
  el callback porque el dispatch lo fija antes del salto con el
  snapshot del moved (semántica B49); tras reconocer queda en
  `recognized` hasta el ended, que vuelve a `possible` sin segundo
  dispatch. Test por la vía real (`TestDemoUIKit10B50`: loader
  JSON → `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva` —
  la promoción V5 actúa en el primer toque, como en
  B44/B46/B48): la demo deja `direction == Right` leído por el
  getter; (a) swipe began+moved a +35/+2 ⇒ reconocimiento una vez
  con estado 3 leído en el callback y marca «SWIPE», ended a
  `possible` sin re-despacho; (b) control negativo en carga fresca:
  desplazamiento +18 (< 30) ⇒ sin dispatch ni marca. Determinismo:
  dos regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo): `curl
  …/demos/uikit10.json` → `200 1506`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit10B50 -v ./maquina/
    === RUN   TestDemoUIKit10B50
        uikit10_demo_b50_test.go:134: uikit10-demo: ventana=0x4000 vista=0x4004 swipe=0x4008 IMP=0x814C dir=Right
        uikit10_demo_b50_test.go:172: uikit10-swipe: Right +35/+2 reconocido con estado 3 en callback; ended a possible
        uikit10_demo_b50_test.go:193: uikit10-swipe-bajoumbral: +18 suelta sin dispatch ni marca
    --- PASS: TestDemoUIKit10B50 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit10.json
    200 1506
    $ sha256sum web/demos/uikit10.json
    8ccf1b7ee0826f6e8dd39e08ed73bb3f80b0f19d95ce9e9bd2cdacad6abcf8ec  web/demos/uikit10.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	2.098s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B51 (2026-12-11, misma rama, sin push; commits `4237e64`
  modelo+pintado, `4d26ac3` tests —este handoff va en el
  siguiente). `UIProgressView` mínimo reutilizando los patrones de
  floats del slider B30 (r2→r0) sin camino paralelo:
  `setProgress:animated:`/`progress` por `_objc_msgSend` real, con
  el flag animated IGNORADO declarado (sin animación modelada: el
  valor se fija ya, también con animated=1; un r3 basura no altera
  el valor, que sigue solo a r2). Clamp declarado a **[0,1]** en el
  setter (−0,5→0, 1,5→1 fijados por test; NaN→0 declarado). Sin
  target/action ni eventos (nada de valueChanged inventado). Sin
  frame (alloc sin `initWithFrame:`): rect a cero declarado
  (B28/B31) y getter operativo (0 sin vista previa).
  Pintado (`vistas2d`, espejo del slider): la pista es el fondo
  derivado ya pintado en todo el rect; el relleno es blanco
  (`ColorTexto2D`) desde la izquierda con ancho entero
  `int(progreso × anchoPx)` truncado — el resto queda pista; al
  100% cubre todo el ancho. Volcado al 0 % (todo pista), 25 %
  (borde exacto en x=70 para ancho 200) y 100 % (relleno completo).
  Scroll ancestro HEREDADO del camino compartido (`rectPx`/
  `clipPx` del pintor, como en el slider): con `offsetY=50` el
  relleno se pinta desplazado y recortado al viewport (fijado por
  test); sin scroll propio modelado. Contrato plano:
  `VistaPlana.Progreso` ya clampeado.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestProgress' -v ./maquina/
    === RUN   TestProgressDispatchB51
        progress_b51_test.go:88: progress-dispatch: round-trip exacto, animated ignorado (r3 basura no manda), clamp [0,1] y NaN->0
    --- PASS: TestProgressDispatchB51 (0.00s)
    === RUN   TestProgressSinFrameB51
        progress_b51_test.go:108: progress-sinframe: rect cero declarado y progreso 0.5 operativo
    --- PASS: TestProgressSinFrameB51 (0.00s)
    === RUN   TestProgressPintadoB51
        progress_b51_test.go:152: progress-pintado: 0% pista, 25% borde en x=70, 100% relleno completo
    --- PASS: TestProgressPintadoB51 (0.02s)
    === RUN   TestProgressScrollAncestroB51
        progress_b51_test.go:193: progress-scroll: relleno desplazado por offsetY=50 y recortado al viewport
    --- PASS: TestProgressScrollAncestroB51 (0.00s)
    PASS
    ok  	nucleo/maquina	0.103s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	2.484s
    ok  	nucleo/loader	0.006s
    ```

- Condición del crítico B51 (commit `d5e6f71`, solo test):
  sobreafirmación de evidencia en el test de scroll — el rect
  efectivo quedaba entero dentro del viewport y «recortado al
  viewport» no estaba probado. Vía (a) ejecutada: el mismo test
  ahora monta el cruce real del borde (frame (20,230,200,20) con
  offset 0 ⇒ efectivo 230..250 sobre viewport 0..240) asertando
  relleno en la última fila dentro (69,239), pista en el borde
  lateral (70,239) y fondo de la ventana fuera (69,240), conservando
  las aserciones de desplazamiento con offsetY=50. El clip
  compartido sí recorta este control (verde a la primera, sin
  divergencia de producción ni cambio de código); Logf y esta nota
  quedan coherentes con lo ejecutado. Sin tocar producción, el
  test focalizado basta (sin gate completo).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 -run TestProgress -v ./maquina/
    === RUN   TestProgressScrollAncestroB51
        progress_b51_test.go:217: progress-scroll: desplazado por offsetY=50 y recortado al cruzar el borde del viewport (239 sí, 240 no)
    --- PASS: TestProgressScrollAncestroB51 (0.01s)
    PASS
    ok  	nucleo/maquina	0.109s
    ```

- Entrega B52 (2026-12-11, misma rama, sin push; commits `06fdfe4`
  escena 11 generador+JSON, `b26a15d` test —este handoff va en el
  siguiente). Undécima escena web ejecutable
  `web/demos/uikit11.json` (bundle `demo.nucleo.uikit11`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit11.json`, 1068 B, sha256 nuevo
  `1ae06167…9c4ced5`), generada por `cmd/genbin/uikit11.go`
  reutilizando el mini-ensamblador y el campo `clases` (sin
  `metodos`: el progress view no tiene IMP que registrar; escenas
  1–10 y demás fixtures de genbin byte a byte intactos: mismos
  sha256 tras regenerar — en la misma corrida, `git status` limpio
  tras regenerar dos veces). Mapa: el ARM de la demo crea por
  `_objc_msgSend` (svc #7) la ventana clave visible y un
  `UIProgressView` con frame (20,20,280,20), y fija su progreso
  DESDE la propia demo con `setProgress:animated:` a **0,37**
  (animated=1, ignorado declarado en B51: se fija ya; el float
  viaja en r2 como en los tests B30/B51) — sin eslabón simulado.
  Test por la vía real (`TestDemoUIKit11B52`: loader JSON →
  `Ejecutar`, sin montar HLE a mano): el progreso del modelo es el
  0,37 exacto fijado por la demo (bits `0x3EBD70A4` por contrato
  plano y por el getter `progress` tras ejecutar) y los píxeles del
  relleno caen en el borde exacto de la truncación entera de B51:
  `int(0,37×280)=103` px desde el origen ⇒ último píxel de relleno
  en x=122, primero de pista en x=123, pista hasta el final del
  rect en x=299. Determinismo: dos regeneraciones seguidas dejan
  el árbol limpio y el mismo sha256. Servida en el 8773 (sigue
  vivo): `curl …/demos/uikit11.json` → `200 1068`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit11B52 -v ./maquina/
    === RUN   TestDemoUIKit11B52
        uikit11_demo_b52_test.go:40: uikit11-vista: clase="UIProgressView" rect=[20 20 280 20] progreso=0.37
        uikit11_demo_b52_test.go:63: uikit11-progreso: 0,37 fijado por la demo y leído por getter (bits 0x3EBD70A4)
        uikit11_demo_b52_test.go:84: uikit11-relleno: borde exacto en x=123 (relleno hasta 122, pista desde 123)
    --- PASS: TestDemoUIKit11B52 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit11.json
    200 1068
    $ sha256sum web/demos/uikit11.json
    1ae06167a5bf3263e742130f0d18489b6d127fd60f59482a32997553d9c4ced5  web/demos/uikit11.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	1.010s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B53 (2026-12-11, misma rama, sin push; commits `d92f7e2`
  modelo+pintado, `daf7868` tests —este handoff va en el
  siguiente). `UIActivityIndicatorView` mínimo reutilizando los
  patrones bool/switch sin camino paralelo:
  - Selectores modelados (declarado): `startAnimating`,
    `stopAnimating`, `setAnimating:` (equivalente, bool en r2),
    `isAnimating` (bool 0/1 en r0), `setHidesWhenStopped:` y
    `hidesWhenStopped` (defecto true de UIKit al nacer, también
    sin vista creada). No modelados: `color` ni
    `activityIndicatorViewStyle` (fuera de alcance declarado); sin
    target/action ni eventos nuevos. Sin frame: rect a cero
    declarado (B28/B31) con el estado igualmente operativo.
  - Fase derivada de `Maquina.Pasos` (declarado: no hay reloj real;
    `EstadoHLE.Pasos` es espejo sincronizado en `Paso()` para que
    el pintor trabaje solo sobre el contrato): fase =
    `(Pasos/10) mod 12` radios; el brillo de cada radio decrece
    con su edad tras la cabeza (`255-edad×16`). Sin avanzar pasos
    dos renders son byte a byte idénticos (fijado); tras +10 pasos
    la fase avanza un bucket y el píxel del radio superior cambia
    de brillo derivado (255→239 en el volcado). Scroll ancestro
    heredado del camino compartido (`rectPx`/`clipPx` del pintor,
    como el resto de controles; sin scroll propio modelado).
  - Parado: con `hidesWhenStopped=true` (defecto) no se pintan
    radios (queda la pista); con `false` se pinta estático en
    **fase 0** (elegido y declarado, aunque la fase derivada de
    Pasos haya avanzado). Contrato plano:
    `VistaPlana.IndicadorAnimando/Oculta/Fase` con la fase ya
    derivada en la instantánea.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestIndicador' -v ./maquina/
    === RUN   TestIndicadorRoundTripB53
        activity_b53_test.go:95: indicador-roundtrip: start/stop/setAnimating/isAnimating y hidesWhenStopped por dispatch real
    --- PASS: TestIndicadorRoundTripB53 (0.00s)
    === RUN   TestIndicadorFaseB53
        activity_b53_test.go:132: indicador-fase: estable sin pasos; tras +10 pasos el radio superior pasa de [255 255 255 255] a [239 239 239 255]
    --- PASS: TestIndicadorFaseB53 (0.00s)
    === RUN   TestIndicadorParadoB53
        activity_b53_test.go:156: indicador-parado: hides=true oculta los radios; hides=false pinta fase 0 estática
    --- PASS: TestIndicadorParadoB53 (0.00s)
    === RUN   TestIndicadorSinFrameB53
        activity_b53_test.go:181: indicador-sinframe: rect cero declarado y estado operativo
    --- PASS: TestIndicadorSinFrameB53 (0.00s)
    PASS
    ok  	nucleo/maquina	0.097s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	2.722s
    ok  	nucleo/loader	0.007s
    ```

- Entrega B54 (2026-12-11, misma rama, sin push; commits `ab9f7f1`
  escena 12 generador+JSON, `0a67a79` test —este handoff va en el
  siguiente). Duodécima escena web ejecutable
  `web/demos/uikit12.json` (bundle `demo.nucleo.uikit12`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit12.json`, 1039 B, sha256 nuevo
  `737b8da9…25f5b1`), generada por `cmd/genbin/uikit12.go`
  reutilizando el mini-ensamblador y el campo `clases` (sin
  `metodos`: el indicador no tiene IMP que registrar; escenas
  1–11 y demás fixtures de genbin byte a byte intactos: mismos
  sha256 tras regenerar — en la misma corrida, `git status` limpio
  tras regenerar dos veces). Mapa: el ARM de la demo crea por
  `_objc_msgSend` (svc #7) la ventana clave visible y un
  `UIActivityIndicatorView` con frame (20,20,80,80), y lo arranca
  DESDE la propia demo con `startAnimating` (selectores y semántica
  exactos de B53; `hidesWhenStopped` intacto en su defecto true
  declarado, sin fijarlo por mensaje) — sin eslabón simulado: el
  estado animating lo fija el código de la demo. Test por la vía
  real (`TestDemoUIKit12B54`: loader JSON → `Ejecutar`, sin montar
  HLE a mano): (a) `isAnimating=true` leído por el getter tras
  cargar (y por el contrato plano); (b) dos renders sin pasos
  intermedios byte a byte idénticos (fase estable, derivación de
  Pasos de B53); (c) tras avanzar +10 pasos con el arnés de B47
  (bucle inocuo reactivando la máquina), la fase avanza un bucket
  y el radio superior (60,25) cambia al brillo derivado esperado
  (159→143 en el volcado: la ejecución de la propia demo deja los
  pasos en la fase 6). Determinismo: dos regeneraciones seguidas
  dejan el árbol limpio y el mismo sha256. Servida en el 8773
  (sigue vivo): `curl …/demos/uikit12.json` → `200 1039`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit12B54 -v ./maquina/
    === RUN   TestDemoUIKit12B54
        uikit12_demo_b54_test.go:41: uikit12-vista: clase="UIActivityIndicatorView" rect=[20 20 80 80] animando=true oculta=true fase=6
        uikit12_demo_b54_test.go:65: uikit12-indicador: isAnimating=true leído por getter tras cargar (hides=true por defecto)
        uikit12_demo_b54_test.go:77: uikit12-fase: renders idénticos sin avanzar; radio superior=[159 159 159 255]
        uikit12_demo_b54_test.go:95: uikit12-fase: tras +10 pasos el radio superior pasa de [159 159 159 255] a [143 143 143 255]
    --- PASS: TestDemoUIKit12B54 (0.08s)
    PASS
    ok  	nucleo/maquina	0.090s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit12.json
    200 1039
    $ sha256sum web/demos/uikit12.json
    737b8da9b0756369a8f4dfca0000ac0c12e9fd4e31454980ec0f08f6cd25f5b1  web/demos/uikit12.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	3.285s
    ok  	nucleo/loader	0.080s
    ```

- Entrega B55 (2026-12-11, misma rama, sin push; commits `0fc64ce`
  escena 13 generador+JSON, `13be8f6` test —este handoff va en el
  siguiente). Escena combinada web ejecutable
  `web/demos/uikit13.json` (bundle `demo.nucleo.uikit13`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit13.json`, 3154 B, sha256 nuevo
  `cc4aed98…608ccb8`), generada por `cmd/genbin/uikit13.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–12 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y CUATRO
  `UIView` disjuntas en rejilla 2×2 declarada — (20,20,130,100)
  pan, (170,20,130,100) tap, (20,140,130,100) long-press,
  (170,140,130,100) swipe — adjuntando a cada una su recognizer
  creado con `initWithTarget:action:` (target = la ventana creada
  por la demo para los cuatro; el swipe además `setDirection:`
  Right), selectores y semántica exactos de B42/B45/B47/B49. Los
  cuatro IMPs son ARM reales distinguibles por dirección y marca
  `_NSLog` («PAN»/«TAP»/«LP»/«SWIPE»), cada uno leyendo su getter
  (translationInView: el pan; state los demás) vía svc #7 DURANTE
  el callback. Test por la vía real (`TestDemoUIKit13B55`: loader
  JSON → `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva` —
  la promoción V5 actúa en el primer toque): las cuatro secuencias
  sobre sus vistas despachan SOLO a su recognizer — pan
  began/moved/ended con translation (0,0)→(30,20) leída en
  callback; tap limpio reconocido una vez; long-press reconocido
  tras 120≥100 pasos; swipe Right +35/+2 reconocido — con la
  secuencia exacta de marcas `[PAN PAN PAN TAP LP LP SWIPE]` y los
  demás recognizers en `possible` tras cada gesto ajeno (control
  negativo cruzado por construcción del slot único y asertado por
  marcas/estados). Determinismo: dos regeneraciones seguidas dejan
  el árbol limpio y el mismo sha256. Servida en el 8773 (sigue
  vivo): `curl …/demos/uikit13.json` → `200 3154`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit13B55 -v ./maquina/
    === RUN   TestDemoUIKit13B55
        uikit13_demo_b55_test.go:151: uikit13-demo: 4 vistas disjuntas con pan/tap/lp/swipe adjuntos IMPs 0x8370/0x8390/0x83B0/0x83D0
        uikit13_demo_b55_test.go:179: uikit13-pan: began(0,0)->moved(30,20)->ended solo despacha al pan
        uikit13_demo_b55_test.go:202: uikit13-tap: limpio reconocido una vez (3 en callback); los demás no participan
        uikit13_demo_b55_test.go:221: uikit13-lp: began tras 120>=100 pasos (1 en callback) y ended; solo el lp
        uikit13_demo_b55_test.go:241: uikit13-swipe: Right +35/+2 reconocido (3 en callback); secuencia exacta sin cruces
    --- PASS: TestDemoUIKit13B55 (0.00s)
    PASS
    ok  	nucleo/maquina	0.009s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit13.json
    200 3154
    $ sha256sum web/demos/uikit13.json
    cc4aed981311c069f468349d2a1aaabf9df9be4b63eaa456bf9e0e3db608ccb8  web/demos/uikit13.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	2.391s
    ok  	nucleo/loader	0.005s
    ```

- Condición del crítico B55 (commit `d3438f7`, solo test):
  completados los asserts de estado de los recognizers ajenos tras
  las fases long-press y swipe. Matiz destapado al añadirlos con el
  valor literal `possible`: el TAP ajeno NO está en `possible`
  tras LP ni tras swipe — queda en `recognized` (3), que es la
  persistencia DECLARADA de B45 (confirmada en su condición 1:
  queda recognized hasta su siguiente began, que lo rearma; el
  test de B45 asevera exactamente ese estado tras reconocer). No
  es participación en el gesto ajeno (sin dispatch suyo: la
  secuencia de marcas sigue exacta) ni divergencia nueva, así que
  no se corrigió producción: los asserts fijan los valores
  correctos —pan y swipe en `possible` tras el LP; pan y
  long-press en `possible` tras el swipe; tap en `recognized`
  (persistencia B45) en ambas fases— y la frase del handoff B55
  («los demás en possible tras cada gesto») queda precisada: el
  tap es la única excepción, por su persistencia declarada. Sin
  tocar producción, el test focalizado basta (sin gate completo).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run TestDemoUIKit13B55 -v ./maquina/
    === RUN   TestDemoUIKit13B55
        uikit13_demo_b55_test.go:151: uikit13-demo: 4 vistas disjuntas con pan/tap/lp/swipe adjuntos IMPs 0x8370/0x8390/0x83B0/0x83D0
        uikit13_demo_b55_test.go:234: uikit13-lp: began tras 120>=100 pasos (1 en callback) y ended; solo el lp
        uikit13_demo_b55_test.go:266: uikit13-swipe: Right +35/+2 reconocido (3 en callback); secuencia exacta sin cruces
    --- PASS: TestDemoUIKit13B55 (0.00s)
    PASS
    ok  	nucleo/maquina	0.084s
    # evidencia del matiz (assert literal possible antes de ajustar):
    # tras la secuencia del lp, tap no está en possible: estado=3 --- FAIL
    ```

- Entrega B56 (2026-12-11, misma rama, sin push; commits `09d8220`
  modelo+pintado, `f57c1e8` fix setDelegate sin frame, `21ec4c3`
  tests —este handoff va en el siguiente). `UISearchBar` mínimo
  reutilizando el almacenamiento/edición de texto de B28/B31 y su
  camino de pintado de una línea, sin camino paralelo:
  - Selectores modelados (declarado): `text`/`setText:` (round-trip
    verbatim genérico ya existente, incl. `\n` y espacios repetidos
    en el almacenamiento), `placeholder`/`setPlaceholder:` (el
    selector real ya modelado desde B12 para UITextField,
    reutilizado tal cual en el mismo caso genérico —sin fijar:
    vacío, sin texto inventado—), `insertText:`/`deleteBackward:`
    (guarda generalizada: UITextView/UITextField/**UISearchBar**,
    UILabel sigue ignorándolos), `setDelegate:` (rama propia por
    clase). No modelados: resto de la API de delegate
    (shouldBeginEditing, searchButtonClicked, cancel…).
  - Delegate SOLO por edición: `searchBar:textDidChange:` (r2=
    searchbar, r3=TextoPtr vigente ya resincronizado) se despacha
    únicamente tras `insertText:`/`deleteBackward:` efectivos y
    solo con IMP registrado; `setText:` programático NUNCA dispara
    (fijado con IMP vivo). El texto se asevera desde lo capturado
    en el callback (IMP real que lee el getter `text` vía svc #7
    durante su ejecución), no reconstruido tras el hecho. Sin
    IMP/delegate la edición vale igual sin crash. Sin
    cursor/selección/teclado/firstResponder: fuera de alcance
    declarado, sin editor fingido (como B31).
  - Pintado: una línea por el camino compartido de UITextField
    (misma rama, recorte al rect heredado): se muestra la primera
    línea si hay `\n` (semántica B31 declarada igual aquí); con
    texto vacío se pinta el placeholder si está fijado y con texto
    nunca (positivo y negativo por píxeles); el cursor visual B12
    queda solo para UITextField (la search bar no modela cursor de
    edición). Sin frame: rect a cero declarado (B28/B31).
  - Divergencia destapada y corregida en general: sin frame, un
    `setDelegate:` previo a cualquier setter se perdía (la rama
    exigía vista existente; rojo: `PC=0x0` al leer el delegate).
    La rama de search bar ahora nace la vista vía `obtenerVista`
    (rect cero, como el resto de setters), fijado por el caso
    sin-frame con delegate funcionando. B28/B29/B31 verdes en la
    misma corrida (la generalización de la guarda no dispara el
    delegate en textview/campo: el dispatch exige clase searchbar).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestBuscador' -v ./maquina/
    === RUN   TestBuscadorRoundTripB56
        searchbar_b56_test.go:131: buscador-roundtrip: verbatim con \n, placeholder Buscar por setPlaceholder: y vacío por defecto
    --- PASS: TestBuscadorRoundTripB56 (0.00s)
    === RUN   TestBuscadorUnaLineaPlaceholderB56
        searchbar_b56_test.go:160: buscador-una-linea: primera línea; placeholder solo con texto vacío y nunca con texto
    --- PASS: TestBuscadorUnaLineaPlaceholderB56 (0.01s)
    === RUN   TestBuscadorDelegateSoloEdicionB56
        searchbar_b56_test.go:199: buscador-delegate: solo-edición dispara (Hola!/Hola leídos en callback); setText: nunca
    --- PASS: TestBuscadorDelegateSoloEdicionB56 (0.00s)
    === RUN   TestBuscadorSinImpYSinFrameB56
        searchbar_b56_test.go:226: buscador-sinimp-sinframe: edición sin crash sin delegate; rect cero sin frame
    --- PASS: TestBuscadorSinImpYSinFrameB56 (0.00s)
    PASS
    ok  	nucleo/maquina	0.095s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	7.087s
    ok  	nucleo/loader	0.203s
    ```

- Entrega B57 (2026-12-11, misma rama, sin push; commits `c435fff`
  escena 14 generador+JSON, `f550722` test —este handoff va en el
  siguiente). Escena web ejecutable con `UISearchBar`
  `web/demos/uikit14.json` (bundle `demo.nucleo.uikit14`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit14.json`, 1552 B, sha256 nuevo
  `b8986384…8375a139`), generada por `cmd/genbin/uikit14.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–13 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y una
  `UISearchBar` con frame (20,20,280,36); crea un objeto delegate
  (clase propia `DelegadoBusqueda` de la demo) y lo registra con
  `setDelegate:` ANTES de fijar texto; fija el placeholder
  («Buscar») con `setPlaceholder:` y el texto inicial («Hola»)
  con `setText:` — todo desde la propia demo, selectores y
  semántica exactos de B56 (delegate solo por edición efectiva,
  nunca por `setText:` programático: la escena carga sin marcas).
  El IMP de `searchBar:textDidChange:` es ARM real (clase del
  delegate en `metodos`): lee el getter `text` vía svc #7 DURANTE
  el callback y deja marca «BUSCADO» vía `_NSLog` (svc #6, como en
  B43/B44/B46/B48/B50). Layout fijo del IMP (mov r0,r2 +
  movw/movt r1 + svc #7 = 4 instrucciones): al retornar el getter
  el PC es IMP+0x10, con r0 = NSString del texto vigente — el test
  avanza instrucción a instrucción hasta ese PC y resuelve el
  NSString EN ese instante, dentro del IMP (mismo método que
  B42-condiciones/B44/B46/B48; la constante NSString de la demo se
  resuelve con el lector del HLE, `hleTextoNSString`). Test por la
  vía real (`TestDemoUIKit14B57`: loader JSON → `Ejecutar`, sin
  montar HLE a mano): el modelo muestra placeholder y texto
  fijados por la demo (getters tras cargar, sin marcas al cargar);
  una edición `insertText:` despacha `searchBar:textDidChange:`
  UNA vez con el texto vigente («Hola!») leído dentro del IMP; un
  `setText:` programático posterior NO dispara el delegate
  (control negativo con IMP vivo: ni PC ni marca nueva).
  Determinismo: dos regeneraciones seguidas dejan el árbol limpio
  y el mismo sha256. Servida en el 8773 (sigue vivo): `curl
  …/demos/uikit14.json` → `200 1552`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit14B57 -v ./maquina/
    === RUN   TestDemoUIKit14B57
        uikit14_demo_b57_test.go:51: uikit14-vista: clase="UISearchBar" rect=[20 20 280 36] texto="Hola" placeholder="Buscar"
        uikit14_demo_b57_test.go:91: uikit14-modelo: placeholder/texto de la demo y delegate vivo sin disparar al cargar
        uikit14_demo_b57_test.go:120: uikit14-edicion: insertText: dispara una vez; «Hola!» leído dentro del IMP
        uikit14_demo_b57_test.go:135: uikit14-settext: programático posterior sin dispatch (control negativo)
    --- PASS: TestDemoUIKit14B57 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit14.json
    200 1552
    $ sha256sum web/demos/uikit14.json
    b898638460a338f70d4bf25c6987de117f4908f9d2fc9245bb5f78ad8375a139  web/demos/uikit14.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	6.094s
    ok  	nucleo/loader	0.020s
    ```

- Entrega B58 (2026-12-11, misma rama, sin push; commits `f739733`
  modelo, `c9d4594` tests —este handoff va en el siguiente).
  `UIPinchGestureRecognizer` mínimo reutilizando la maquinaria
  B42/B45/B47/B49 sin camino paralelo para los recognizers de un
  toque: mismo registro (`PanRecogUI.EsPinch`/`Escala`), misma
  adjunción (segunda ignorada), mismo slot único de tracking y
  selección por objeto mayor; el tipo lo fija la clase del receptor
  en `alloc`/`initWithTarget:`/`addTarget:` (scale nace en 1).
  Alcance del segundo toque ACOTADO y declarado: el dispatcher
  compartido sigue siendo de un solo puntero (pan/tap/long-press/
  swipe/scroll y controles intactos, firmas sin cambiar); la única
  extensión es `EnviarToquePinch(indice, fase, x, y)` —API interna
  de tests, índice 0/1, fases began/moved/ended— SOLO para la ruta
  pinch: el dedo 0 entra por la captura normal de
  `enviarToqueSelector` (promoción V5, robo de slot y captura
  silenciosa incluidos) y el dedo 1 (y los moved/ended de ambos
  mientras el pinch rastrea) por el handler `toquePinch`. Fuera de
  un pinch en tracking, los eventos de esta API se ignoran (sin
  caer al dispatcher de un toque), salvo el began del dedo 0, que
  delega en el camino normal intacto.
  Semántica: el primer dedo solo no despacha nada (captura en
  `possible`); el segundo dedo dentro de la vista adjunta fija la
  distancia inicial y despacha `began` una vez (scale=1); cada
  moved de cualquier dedo despacha `changed` con el scale vigente
  (distancia actual/inicial, legible vía getter `scale` —fusión en
  el caso `scale` existente de UIScreen— durante el callback); el
  ended de cualquier dedo despacha `ended` una vez y vuelve a
  `possible` liberando ambos dedos (el que queda apoyado no
  re-despacha hasta un nuevo par completo). Segundo dedo fuera de
  la vista o sin primer dedo: ignorado. Distancia inicial cero al
  apoyar el segundo dedo: cancelado sin dispatch (declarado y
  fijado). Sin IMP rastrea sin crash. Exclusión por objeto mayor
  con pan fijada en ambas órdenes (pinch mayor: par de dedos del
  pinch sin pan; pan mayor: gesto de un dedo del pan por la API
  normal sin pinch); misma construcción para tap/long-press/swipe
  por el slot compartido; precedencia tras la alerta conservada.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPinch' -v ./maquina/
    === RUN   TestPinchSecuenciaB58
        pinch_b58_test.go:200: pinch-secuencia: began scale=1, changed 1,5 y 1,6 en callback, ended libera ambos dedos
    --- PASS: TestPinchSecuenciaB58 (0.00s)
    === RUN   TestPinchUnSoloDedoB58
        pinch_b58_test.go:245: pinch-undedo: un dedo, dedo fuera y distancia cero-cancelada sin dispatch
    --- PASS: TestPinchUnSoloDedoB58 (0.00s)
    === RUN   TestPinchEndedSueltoYSinImpB58
        pinch_b58_test.go:278: pinch-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash
    --- PASS: TestPinchEndedSueltoYSinImpB58 (0.08s)
    === RUN   TestPinchVsPanPinchMayorB58
        pinch_b58_test.go:350: pinch-vs-pan: pinch mayor reconoce el par de dedos; el pan no participa
    --- PASS: TestPinchVsPanPinchMayorB58 (0.02s)
    === RUN   TestPinchVsPanPanMayorB58
        pinch_b58_test.go:381: pinch-vs-pan: pan mayor se queda el gesto de un dedo; el pinch no participa
    --- PASS: TestPinchVsPanPanMayorB58 (0.00s)
    PASS
    ok  	nucleo/maquina	0.098s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	6.011s
    ok  	nucleo/loader	0.007s
    ```

- Aclaración (re-crítica B58, hallazgo 6): un `ended` del dedo 1 sin
  que ese dedo se haya apoyado nunca (dedo 0 esperando par) libera
  el slot sin despachar (guardas en `dyld.go`); nunca hay dispatch
  indebido. «Ended de cualquier dedo libera» incluye ese dedo
  nunca apoyado.
- Entrega B59 (2026-12-11, misma rama, sin push; commits `bc3f13e`
  escena 15 generador+JSON, `8b11bee` test —este handoff va en el
  siguiente). Decimoquinta escena web ejecutable con pinch
  `web/demos/uikit15.json` (bundle `demo.nucleo.uikit15`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit15.json`, 1441 B, sha256 nuevo
  `0ede744c…1bc6bf`), generada por `cmd/genbin/uikit15.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–14 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y una
  `UIView` objetivo (20,20,280,280), crea un
  `UIPinchGestureRecognizer` con `initWithTarget:action:`
  (target = la ventana creada por la demo; acción
  `alPellizcar:`) y lo adjunta con `addGestureRecognizer:` —
  selectores y semántica exactos de B58 (began al segundo dedo,
  scale=distancia/inicial leído vía getter `scale`, ended libera
  ambos dedos). El IMP de `alPellizcar:` es ARM real (clase
  `UIWindow` en `metodos`): lee `scale` vía svc #7 DURANTE el
  callback y deja marca «PINCH» vía `_NSLog` (svc #6, como en
  B43/B44/B46/B48/B50/B57). Layout fijo del IMP (mov r0,r2 +
  movw/movt r1 + svc #7 = 4 instrucciones): al retornar el getter
  el PC es IMP+0x10, con r0 = scale en bits — el test avanza
  instrucción a instrucción hasta ese PC y lee el registro EN ese
  instante, dentro del IMP (mismo método que
  B42-condiciones/B44/B46/B48; no se usa captura por STR a
  memoria). Test por la vía real (`TestDemoUIKit15B59`: loader
  JSON → `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva` —
  la promoción V5 actúa en el primer toque, como en
  B44/B46/B48) y DESPUÉS la secuencia de dos dedos con la API
  interna de pinch de B58 (`EnviarToquePinch` índice 0/1): par de
  dedos dentro de la vista ⇒ began (scale=1 leído dentro del IMP),
  moved de un dedo ⇒ changed con scale exacto (100→150 = 1,5),
  ended de un dedo ⇒ ended una vez y vuelta a `possible` con ambos
  dedos liberados; control negativo en carga fresca: un solo dedo
  sobre la vista no despacha nada ni deja marca. Determinismo:
  dos regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo): `curl
  …/demos/uikit15.json` → `200 1441`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit15B59 -v ./maquina/
    === RUN   TestDemoUIKit15B59
        uikit15_demo_b59_test.go:132: uikit15-demo: ventana=0x4000 vista=0x4004 pinch=0x4008 IMP=0x8138
        uikit15_demo_b59_test.go:161: uikit15-pinch: began con scale=1 leído dentro del IMP
        uikit15_demo_b59_test.go:190: uikit15-pinch: changed scale=1,5 leído en callback; ended libera ambos dedos
        uikit15_demo_b59_test.go:210: uikit15-pinch-undedo: un solo dedo sin dispatch ni marca
    --- PASS: TestDemoUIKit15B59 (0.01s)
    PASS
    ok  	nucleo/maquina	0.098s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit15.json
    200 1441
    $ sha256sum web/demos/uikit15.json
    0ede744c12ec66307c4eb35bcd80976f121e00119f4e0750e70f3faeeb1bc6bf  web/demos/uikit15.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	9.103s
    ok  	nucleo/loader	0.086s
    ```

- Entrega B60 (2026-12-11, misma rama, sin push; commits `ccf5792`
  modelo, `aae1030` tests —este handoff va en el siguiente).
  `UIRotationGestureRecognizer` mínimo reutilizando la maquinaria
  B42/B45/B47/B49 y el segundo toque ACOTADO de B58 sin camino
  paralelo: mismo registro (`PanRecogUI.EsRotation`/`Rotacion`),
  misma adjunción (segunda ignorada), mismo slot único y selección
  por objeto mayor; el tipo lo fija la clase en
  `alloc`/`initWithTarget:`/`addTarget:` (que reasigna). La ruta de
  dos dedos es la misma costura acotada de B58 (`EnviarToquePinch`
  enruta por tipo a `toquePinch`/`toqueRotacion` compartiendo
  posiciones de dedos y distancia inicial; la ruta de UN toque —
  pan/tap/long-press/swipe/scroll y controles— queda intacta, su
  suite verde es la evidencia).
  Semántica declarada: el primer dedo solo no despacha (`possible`,
  captura silenciosa en el slot único); el segundo dedo dentro de
  la vista adjunta fija el ángulo inicial entre dedos y despacha
  `began` una vez; cada moved de cualquier dedo despacha `changed`;
  el ended de cualquier dedo despacha `ended` una vez, vuelve a
  `possible` y libera ambos dedos (el que queda no re-despacha
  hasta un nuevo par completo). `rotation` = ángulo actual entre
  dedos menos el inicial, **normalizado a (−π,π]**, con signo
  **positivo = horario en pantalla** (vector dedo0→dedo1 con
  `atan2(dy,dx)` y la y hacia abajo), legible vía getter `rotation`
  DURANTE el callback (snapshot fijado antes del salto, como
  translation/scale). Distancia inicial cero al apoyar el segundo
  dedo: cancelado sin dispatch (espejo del pinch). Sin IMP rastrea
  y fija estados sin crash. Comparación float de los tests:
  tolerancia declarada **1e-4 rad** (atan2 en float64, snapshot
  float32). Exclusión rotation-vs-pinch fijada en ambas órdenes
  (slot único/objeto mayor, como B42–B59); misma construcción para
  pan/tap/long-press/swipe; precedencia tras la alerta conservada;
  robo de slot por segundo began: semántica B45-condiciones
  conservada (el previo vuelve a `possible`, incluidos ángulo/
  rotation reseteados).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestRotacion' -v ./maquina/
    === RUN   TestRotacionSecuenciaB60
        rotation_b60_test.go:195: rotacion-secuencia: began con rotation=0 leído en callback
        rotation_b60_test.go:204: rotacion-secuencia: changed +π/2 y atan2(50,100) leídos en callback (±1e-4)
    --- PASS: TestRotacionSecuenciaB60 (0.00s)
    === RUN   TestRotacionUnDedoYDist0B60
        rotation_b60_test.go:254: rotacion-undedo-dist0: un dedo y distancia cero-cancelada sin dispatch
    --- PASS: TestRotacionUnDedoYDist0B60 (0.00s)
    === RUN   TestRotacionEndedSueltoYSinImpB60
        rotation_b60_test.go:289: rotacion-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash
    --- PASS: TestRotacionEndedSueltoYSinImpB60 (0.00s)
    === RUN   TestRotacionVsPinchB60
        rotation_b60_test.go:321: rotacion-vs-pinch: rotation mayor reconoce el giro; el pinch no participa
        rotation_b60_test.go:355: rotacion-vs-pinch: pinch mayor se queda el par de dedos; el rotation no participa
    --- PASS: TestRotacionVsPinchB60 (0.10s)
    PASS
    ok  	nucleo/maquina	0.114s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	7.417s
    ok  	nucleo/loader	0.004s
    ```

- Condiciones del crítico B60 (commit `d41f5de`, solo tests —esta
  nota va en el siguiente): huecos inciertos cerrados por ejecución
  sin destapar divergencia (sin cambio de producción):
  - 1) Dedo 0 simétrico (`TestRotacionDedo0B60`): con el par
    apoyado, el moved del dedo 0 despacha `changed` con la rotation
    correcta leída dentro del IMP (−π/4 al mover el dedo 0 a
    (170,270) con el dedo 1 fijo en (270,170)) y el ended del dedo
    0 despacha `ended` una vez liberando ambos dedos (el dedo 1
    que queda no re-despacha).
  - 2) Signo negativo (`TestRotacionSignoNegativoB60`): giro
    antihorario en la convención declarada da rotation negativa
    exacta leída en callback (−π/2 y −3π/4, tolerancia 1e-4).
  - 3) Wrap (`TestRotacionWrapB60`): par inicial a ≈170° y giro
    horario cruzando el eje ⇒ rotation ≈ +0,3435 rad (+20°) leída
    dentro del IMP, NO ≈ −5,94 (−340°): normalización a (−π,π]
    fijada por test con el valor pivote.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run 'TestRotacionDedo0B60|TestRotacionSignoNegativoB60|TestRotacionWrapB60' -v ./maquina/
    === RUN   TestRotacionDedo0B60
        rotation_b60_test.go:395: rotacion-dedo0: moved dedo0 changed -π/4 leído en callback; ended dedo0 libera ambos
    --- PASS: TestRotacionDedo0B60 (0.00s)
    === RUN   TestRotacionSignoNegativoB60
        rotation_b60_test.go:419: rotacion-signo: antihorario -π/2 y -3π/4 leídos negativos en callback (±1e-4)
    --- PASS: TestRotacionSignoNegativoB60 (0.00s)
    === RUN   TestRotacionWrapB60
        rotation_b60_test.go:446: rotacion-wrap: cruzando el eje lee 0.3435 rad (+20°) y no -340°
    --- PASS: TestRotacionWrapB60 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    ```

- Entrega B61 (2026-12-11, misma rama, sin push; commits `51af7fb`
  escena 16 generador+JSON, `2bad3d7` test —este handoff va en el
  siguiente). Decimosexta escena web ejecutable con rotation
  `web/demos/uikit16.json` (bundle `demo.nucleo.uikit16`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit16.json`, 1444 B, sha256 nuevo
  `da27d882…b4d1717`), generada por `cmd/genbin/uikit16.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–15 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y una
  `UIView` objetivo (20,20,280,280), crea un
  `UIRotationGestureRecognizer` con `initWithTarget:action:`
  (target = la ventana creada por la demo; acción `alGirar:`) y lo
  adjunta con `addGestureRecognizer:` — selectores y semántica
  exactos de B60 (began al segundo dedo, rotation normalizada a
  (−π,π] con positivo horario en pantalla leída vía getter
  `rotation` durante el callback, ended libera ambos dedos). El
  IMP de `alGirar:` es ARM real (clase `UIWindow` en `metodos`):
  lee `rotation` vía svc #7 DURANTE el callback y deja marca
  «ROTACION» vía `_NSLog` (svc #6, como en
  B43/B44/B46/B48/B50/B57/B59). Layout fijo del IMP (mov r0,r2 +
  movw/movt r1 + svc #7 = 4 instrucciones): al retornar el getter
  el PC es IMP+0x10, con r0 = rotation en bits — el test avanza
  instrucción a instrucción hasta ese PC y lee el registro EN ese
  instante, dentro del IMP (mismo método que
  B42-condiciones/B44/B48/B59; tolerancia de comparación float
  declarada 1e-4 rad, la de B60(condiciones)). Test por la vía
  real (`TestDemoUIKit16B61`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — la promoción V5 actúa en el
  primer toque, como en B44/B46/B48) y DESPUÉS la secuencia de dos
  dedos con la API interna de pinch/rotation de B58/B60
  (`EnviarToquePinch`): par dentro de la vista ⇒ began
  (rotation=0 leído dentro del IMP), moved de un dedo ⇒ changed
  con rotation exacta (+π/2), ended de un dedo ⇒ ended una vez y
  vuelta a `possible` con ambos dedos liberados; control negativo
  en carga fresca: un solo dedo sobre la vista sin dispatch ni
  marca. Determinismo: dos regeneraciones seguidas dejan el árbol
  limpio y el mismo sha256. Servida en el 8773 (sigue vivo): `curl
  …/demos/uikit16.json` → `200 1444`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit16B61 -v ./maquina/
    === RUN   TestDemoUIKit16B61
        uikit16_demo_b61_test.go:140: uikit16-demo: ventana=0x4000 vista=0x4004 rotation=0x4008 IMP=0x8138
        uikit16_demo_b61_test.go:167: uikit16-rotation: began con rotation=0 leído dentro del IMP
        uikit16_demo_b61_test.go:194: uikit16-rotation: changed +π/2 leído en callback; ended libera ambos dedos
        uikit16_demo_b61_test.go:214: uikit16-rotation-undedo: un solo dedo sin dispatch ni marca
    --- PASS: TestDemoUIKit16B61 (0.00s)
    PASS
    ok  	nucleo/maquina	0.087s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit16.json
    200 1444
    $ sha256sum web/demos/uikit16.json
    da27d8824ae868c214680c6d70f77385d240d6e076c590b5ef56dac19b4d1717  web/demos/uikit16.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	5.201s
    ok  	nucleo/loader	0.004s
    ```

- Entrega B62 (2026-12-11, misma rama, sin push; commits `df3f027`
  modelo, `0f57d2f` tests —este handoff va en el siguiente).
  `UIScreenEdgePanGestureRecognizer` mínimo reutilizando la
  maquinaria B42/B45/B47/B49/B58/B60 sin camino paralelo: mismo
  registro (`PanRecogUI.EsEdgePan`/`Bordes`), misma adjunción
  (segunda ignorada), mismo slot único y selección por objeto
  mayor; el tipo lo fija la clase en
  `alloc`/`initWithTarget:`/`addTarget:`. Semántica continua del
  pan (began al capturar, changed con translation acumulada
  —convención de signo del pan B27— leída dentro del IMP vía
  getter `translationInView:` svc #7, ended a `possible`), con la
  puerta de captura propia de esta clase:
  - Bordes: máscara entera estilo `UIRectEdge` vía
    `setEdges:`/`edges` (Left=1, Right=2, Top=4, Bottom=8) con
    guarda `EsEdgePan` (un pan ignora `setEdges:`, fijado). **Sin
    configurar, máscara 0 = ningún borde** (defecto declarado y
    fijado).
  - Banda: **20 pt** (`anchoBandaEdgePanPuntos`, inclusiva)
    medida sobre el rect EFECTIVO de la **vista adjunta** (scroll
    ancestro descontado como en el candidato; declarado y fijado
    por test —no sobre la ventana—). El recognizer solo es
    candidato si el began cae en la banda de un borde configurado
    (el candidato lo excluye en caso contrario y el gesto sigue
    su camino: otro recognizer menor o el botón bajo el punto
    responden, fijado por test con solape de botón).
  - Exclusión edge-vs-pan fijada en ambas órdenes por objeto
    mayor (edge mayor captura la banda y despacha; pan mayor se
    queda el gesto en banda sin edge); misma construcción para
    tap/long-press/swipe/pinch/rotation por el slot compartido;
    precedencia tras la alerta conservada; robo de slot por
    segundo began: semántica B45-condiciones conservada. Sin IMP
    rastrea y fija estados sin crash; ended suelto sin began: sin
    dispatch. La ruta de un toque y la de dos dedos quedan
    intactas (su suite verde es la evidencia).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestEdge' -v ./maquina/
    === RUN   TestEdgeSecuenciaB62
        screenedge_b62_test.go:211: edge-secuencia: began/moved(+40,+20)/ended solo dentro de la banda Left
    --- PASS: TestEdgeSecuenciaB62 (0.07s)
    === RUN   TestEdgeFueraDeBandaBotonB62
        screenedge_b62_test.go:244: edge-fuera-banda: sin captura en x=60 y el botón responde su IMP
    --- PASS: TestEdgeFueraDeBandaBotonB62 (0.00s)
    === RUN   TestEdgeNoConfiguradoB62
        screenedge_b62_test.go:282: edge-no-configurado: Right solo no captura en Left; defecto 0 tampoco
    --- PASS: TestEdgeNoConfiguradoB62 (0.00s)
    === RUN   TestEdgeEndedSueltoYSinImpB62
        screenedge_b62_test.go:317: edge-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash
    --- PASS: TestEdgeEndedSueltoYSinImpB62 (0.00s)
    === RUN   TestEdgeVsPanB62
        screenedge_b62_test.go:351: edge-vs-pan: edge mayor captura la banda y despacha; el pan no participa
        screenedge_b62_test.go:386: edge-vs-pan: pan mayor se queda el gesto en banda; el edge no participa
    --- PASS: TestEdgeVsPanB62 (0.00s)
    PASS
    ok  	nucleo/maquina	0.077s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	3.003s
    ok  	nucleo/loader	0.080s
    ```

- Condiciones del crítico B62 (commit `357c6c9`, solo tests —esta
  nota va en el siguiente): huecos de evidencia cerrados sin
  destapar divergencia (sin cambio de producción):
  - 1) Inclusividad del borde interior fijada con los pivotes
    exactos (`x <= effX+20`): began en x=40 (effX=20+20) CAPTURA;
    began en x=41 no captura y el botón subyacente responde su IMP.
  - 2) Banda bajo scroll ancestro fijada por test (fixture viable
    con el arnés B13): vista adjunta bajo `UIScrollView` con
    offsetX=30 ⇒ banda efectiva [−10,10]; began en la posición
    efectiva pintada (x=5) captura y began en la posición sin
    descontar (x=25, dentro de banda sin offset) NO captura. La
    banda se mide sobre el rect efectivo descontado, confirmado
    por ejecución (no solo por inspección del candidato).
  - 3) Positivos Right/Top/Bottom fijados por test en la misma
    corrida (cada began en su banda captura con translation exacta
    leída en callback): ninguna constante queda solo por inspección.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -run 'TestEdgeInclusividadB62|TestEdgeScrollAncestroB62|TestEdgeBordesRightTopBottomB62' -v ./maquina/
    === RUN   TestEdgeInclusividadB62
        screenedge_b62_test.go:424: edge-inclusividad: x=40 captura (borde inclusivo), x=41 no y responde el botón
    --- PASS: TestEdgeInclusividadB62 (0.00s)
    === RUN   TestEdgeScrollAncestroB62
        screenedge_b62_test.go:474: edge-scroll: banda sobre el rect efectivo con offsetX=30 (x=5 captura, x=25 no)
    --- PASS: TestEdgeScrollAncestroB62 (0.00s)
    === RUN   TestEdgeBordesRightTopBottomB62
        screenedge_b62_test.go:514: edge-borde-Right: captura en banda y translation exacta en callback
        screenedge_b62_test.go:514: edge-borde-Top: captura en banda y translation exacta en callback
        screenedge_b62_test.go:514: edge-borde-Bottom: captura en banda y translation exacta en callback
    --- PASS: TestEdgeBordesRightTopBottomB62 (0.00s)
    PASS
    ok  	nucleo/maquina	0.006s
    ```

- Entrega B63 (2026-12-11, misma rama, sin push; commits `1541c67`
  escena 17 generador+JSON, `9da9f9c` test —este handoff va en el
  siguiente). Decimoséptima escena web ejecutable con screen-edge
  pan `web/demos/uikit17.json` (bundle `demo.nucleo.uikit17`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit17.json`, 1521 B, sha256 nuevo
  `bdf67eb1…30c893f6`), generada por `cmd/genbin/uikit17.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–16 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y una
  `UIView` objetivo pegada al borde izquierdo de la pantalla
  (frame (0,20,280,280), x=0), crea un
  `UIScreenEdgePanGestureRecognizer` con `initWithTarget:action:`
  (target = la ventana creada por la demo; acción `alBorde:`),
  configura edges=Left con `setEdges:` y lo adjunta con
  `addGestureRecognizer:` — selectores y semántica exactos de B62
  (banda inclusiva de 20 pt sobre el rect efectivo de la vista
  adjunta). El IMP de `alBorde:` es ARM real (clase `UIWindow` en
  `metodos`): lee `translationInView:` vía svc #7 DURANTE el
  callback y deja marca «EDGE» vía `_NSLog` (svc #6, como en
  B43/B44/B46/B48/B50/B57/B59/B61). Layout fijo del IMP (mov
  r0,r2 + movw/movt r1 + svc #7 = 4 instrucciones): al retornar el
  getter el PC es IMP+0x10, con r0/r1 = translation en bits — el
  test avanza instrucción a instrucción hasta ese PC y lee los
  registros EN ese instante, dentro del IMP (mismo método que
  B42-condiciones/B44/B48/B59/B61). Test por la vía real
  (`TestDemoUIKit17B63`: loader JSON → `Ejecutar`, sin montar HLE
  a mano ni fijar `UIActiva` — la promoción V5 actúa en el primer
  toque, como en B44/B46/B48): la demo deja `edges == Left` leído
  por el getter; (a) began DENTRO de la banda (x=10) + moved ⇒
  began/changed despachados con la translation acumulada leída
  dentro del IMP (0,0)→(40,20), ended ⇒ ended y vuelta a
  `possible`, una marca «EDGE» por dispatch; (b) control negativo
  en carga fresca: began FUERA de la banda (x=60, interior de la
  vista a >20 pt del borde) ⇒ sin captura ni dispatch. Determinismo:
  dos regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo): `curl
  …/demos/uikit17.json` → `200 1521`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit17B63 -v ./maquina/
    === RUN   TestDemoUIKit17B63
        uikit17_demo_b63_test.go:136: uikit17-demo: ventana=0x4000 vista=0x4004 edge=0x4008 IMP=0x814C edges=Left
        uikit17_demo_b63_test.go:157: uikit17-edge: began en banda con translation (0,0) leída dentro del IMP
        uikit17_demo_b63_test.go:185: uikit17-edge: changed translation (40,20) en callback; ended a possible
        uikit17_demo_b63_test.go:207: uikit17-edge-fuerabanda: x=60 sin captura ni dispatch
    --- PASS: TestDemoUIKit17B63 (0.00s)
    PASS
    ok  	nucleo/maquina	0.003s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit17.json
    200 1521
    $ sha256sum web/demos/uikit17.json
    bdf67eb11dfd107b69bac5a9de9e0ffd2cd904e188179132405fa0ca30c893f6  web/demos/uikit17.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.331s
    ok  	nucleo/loader	0.004s
    ```

- Entrega B64 (2026-12-11, misma rama, sin push; commits `876497f`
  modelo, `44017ab` tests —este handoff va en el siguiente).
  `UIPressGestureRecognizer` mínimo reutilizando la maquinaria
  B42–B63 sin camino paralelo: mismo registro
  (`PanRecogUI.EsPress`), misma adjunción (segunda ignorada), mismo
  slot único y selección por objeto mayor; el tipo lo fija la clase
  en `alloc`/`initWithTarget:`/`addTarget:` (que reasigna).
  Semántica press, por contraste declarado con tap (B45) y
  long-press (B47): began dentro de la vista adjunta despacha
  `began` UNA vez AL CAPTURAR (sin esperar duración como el
  long-press ni soltar como el tap); moved dentro de la
  **tolerancia declarada de 10 pt euclídeos** desde el began
  (`toleranciaPressPuntos`, el mismo valor que el umbral de tap)
  despacha `changed`; ended dentro de tolerancia despacha `ended`
  una vez. Si el movimiento supera la tolerancia ANTES del ended
  (en un moved o directo en el propio ended), la presión se
  CANCELA a `possible` sin ended y el tracking termina — ese
  moved y los siguientes siguen la cadena normal. Estados leídos
  DENTRO del IMP real vía getter `state` svc #7: began(1) /
  changed(2) / ended(3) fijados por test en cada dispatch; tras
  el ended el estado queda `ended` persistente hasta el siguiente
  began, que rearma (persistencia espejo de la `recognized` del
  tap). La cancelación se asevera por ausencia de dispatch y
  vuelta a `possible`. Ended suelto sin began: sin dispatch. Sin
  IMP rastrea y fija estados sin crash. Exclusión por objeto
  mayor fijada contra pan y contra tap en ambas órdenes (press
  mayor: began inmediato 1/2/3 sin el otro; otro mayor: su gesto
  sin press); misma construcción para el resto por el slot
  compartido; precedencia tras la alerta conservada; robo de slot
  B45-condiciones conservado. Las rutas de un toque y de dos
  dedos quedan intactas (su suite verde es la evidencia).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPress' -v ./maquina/
    === RUN   TestPressSecuenciaB64
        press_b64_test.go:197: press-secuencia: began(1)->changed(2)->ended(3) en callback y rearme en el siguiente began
    --- PASS: TestPressSecuenciaB64 (0.00s)
    === RUN   TestPressCancelacionB64
        press_b64_test.go:245: press-cancelacion: moved +20 y ended directo +35 cancelan sin ended
    --- PASS: TestPressCancelacionB64 (0.00s)
    === RUN   TestPressEndedSueltoYSinImpB64
        press_b64_test.go:280: press-suelto-sinimp: ended suelto no despacha; sin IMP rastrea sin crash
    --- PASS: TestPressEndedSueltoYSinImpB64 (0.00s)
    === RUN   TestPressVsPanB64
        press_b64_test.go:313: press-vs-pan: press mayor despacha 1/2/3; el pan no participa
        press_b64_test.go:343: press-vs-pan: pan mayor se queda el gesto continuo; el press no participa
    --- PASS: TestPressVsPanB64 (0.00s)
    === RUN   TestPressVsTapB64
        press_b64_test.go:372: press-vs-tap: press mayor despacha al instante; el tap no participa
        press_b64_test.go:399: press-vs-tap: tap mayor se queda el tap limpio; el press no participa
    --- PASS: TestPressVsTapB64 (0.00s)
    PASS
    ok  	nucleo/maquina	0.005s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.391s
    ok  	nucleo/loader	0.007s
    ```

- Condiciones del crítico B64 (commit `807f5b1`, solo tests —esta
  nota va en el siguiente): huecos de evidencia cerrados sin
  destapar divergencia de producción:
  - 1) Pivote exacto de tolerancia fijado (`TestPressPivoteToleranciaB64`):
    moved a distancia euclídea exactamente 10 —axial (x+10,y) y
    diagonal (x+6,y+8)— DESPACHA `changed` (la regla es `>` para
    cancelar) y ended a exactamente 10 despacha `ended`.
  - 2) Began fuera de la vista adjunta fijado
    (`TestPressBeganFueraVistaB64`): sin captura ni dispatch del
    press, y el toque sigue su camino normal con PCs observables
    de la vista genérica (began 0x7102 / ended 0x7100 en el arnés),
    estado del press en `possible`.
  - 3) Cancelación con PC de vista (`TestPressCancelacionB64`
    reforzado): el moved que supera la tolerancia no se pierde —
    llega a la vista con PC 0x7101 (touchesMoved genérico) al
    seguir la cadena normal declarada, verificado por ejecución
    sin tocar producción.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPressPivoteToleranciaB64|TestPressBeganFueraVistaB64|TestPressCancelacionB64' -v ./maquina/
    === RUN   TestPressCancelacionB64
        press_b64_test.go:248: press-cancelacion: moved +20 y ended directo +35 cancelan sin ended
    --- PASS: TestPressCancelacionB64 (0.00s)
    === RUN   TestPressPivoteToleranciaB64
        press_b64_test.go:443: press-pivote: dist==10 despacha changed y ended (axial y diagonal 6,8)
    --- PASS: TestPressPivoteToleranciaB64 (0.00s)
    === RUN   TestPressBeganFueraVistaB64
        press_b64_test.go:476: press-fuera-vista: sin captura; la vista genérica recibe began/ended (0x7102/0x7100)
    --- PASS: TestPressBeganFueraVistaB64 (0.00s)
    PASS
    ok  	nucleo/maquina	0.011s
    ```

- Entrega B65 (2026-12-11, misma rama, sin push; commits `2bfc764`
  escena 18 generador+JSON, `f269fc7` test —este handoff va en el
  siguiente). Decimoctava escena web ejecutable con press
  `web/demos/uikit18.json` (bundle `demo.nucleo.uikit18`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit18.json`, 1441 B, sha256 nuevo
  `4c356c42…7326b9`), generada por `cmd/genbin/uikit18.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–17 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y una
  `UIView` objetivo (20,20,280,280), crea un
  `UIPressGestureRecognizer` con `initWithTarget:action:` (target =
  la ventana creada por la demo; acción `alPresionar:`) y lo
  adjunta con `addGestureRecognizer:` — selectores y semántica
  exactos de B64 (began al presionar dentro de la vista sin esperar
  duración ni soltar, tolerancia de 10 pt euclídeos, ended al
  soltar). El IMP de `alPresionar:` es ARM real (clase `UIWindow`
  en `metodos`): lee el getter `state` vía svc #7 DURANTE el
  callback y deja marca «PRESS» vía `_NSLog` (svc #6, como en
  B43/B44/B46/B48/B50/B57/B59/B61/B63). Layout fijo del IMP (mov
  r0,r2 + movw/movt r1 + svc #7 = 4 instrucciones): al retornar el
  getter el PC es IMP+0x10, con r0 = estado — el test avanza
  instrucción a instrucción hasta ese PC y lee el registro EN ese
  instante, dentro del IMP (mismo método que
  B42-condiciones/B44/B48/B59/B61/B63). Test por la vía real
  (`TestDemoUIKit18B65`: loader JSON → `Ejecutar`, sin montar HLE
  a mano ni fijar `UIActiva` — la promoción V5 actúa en el primer
  toque, como en B44/B46/B48): (a) began dentro de la vista +
  moved dentro de tolerancia + ended ⇒ began/changed/ended con
  los estados 1/2/3 LEÍDOS DENTRO del IMP, una marca «PRESS» por
  dispatch y vuelta a `possible` al siguiente began (persistencia
  `ended` declarada en B64); (b) control negativo en carga fresca:
  moved que supera la tolerancia (+20 > 10 pt) ⇒ cancelación sin
  ended del press ni marca nueva y estado de vuelta en `possible`
  (en la ruta demo no hay clase de vista genérica con IMPs
  0x710x: el moved sigue la cadena normal y aserta por estado/
  marcas, como en B64-condiciones el PC 0x7101 del arnés
  fabricado). Determinismo: dos regeneraciones seguidas dejan el
  árbol limpio y el mismo sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit18.json` → `200 1441`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit18B65 -v ./maquina/
    === RUN   TestDemoUIKit18B65
        uikit18_demo_b65_test.go:126: uikit18-demo: ventana=0x4000 vista=0x4004 press=0x4008 IMP=0x8138
        uikit18_demo_b65_test.go:144: uikit18-press: began con estado 1 leído dentro del IMP
        uikit18_demo_b65_test.go:167: uikit18-press: changed(2) y ended(3) leídos en callback
        uikit18_demo_b65_test.go:193: uikit18-press-cancelado: moved +20 cancela sin ended ni marca nueva
    --- PASS: TestDemoUIKit18B65 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit18.json
    200 1441
    $ sha256sum web/demos/uikit18.json
    4c356c42e482404092d21b5b69aacd92ad613b84336ec7f071b34f344c7326b9  web/demos/uikit18.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.342s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B66 (2026-12-11, misma rama, sin push; commits `bd81a1b`
  modelo+pintado, `fb37e03` tests —este handoff va en el
  siguiente). `UIPageControl` mínimo reutilizando los patrones de
  despacho entero del segmented (B33: r2 entra, r0 sale, round-trip
  discriminante) sin camino paralelo: mismo registro de
  target/action `valueChanged` del slider/stepper/segmentado
  (`SliderTarget` & cía. vía `addTarget:action:forControlEvents:`
  con su máscara en `[sp]`).
  - Despacho/clamp DECLARADO: `setNumberOfPages:`/`numberOfPages` y
    `setCurrentPage:`/`currentPage`. `currentPage` se clampea a
    [0,páginas−1] AL FIJARLA y AL REDUCIR páginas por debajo de la
    actual (clampea a la última, fijado por test); páginas
    negativas se tratan como 0; con 0 páginas `currentPage`
    devuelve 0 y ningún toque despacha.
  - Gesto por mitades tracking-gated (como el segmentado: began
    capturado requerido, el ended suelto NO muta —declarado—):
    tap en la mitad derecha incrementa en 1, en la izquierda
    decrementa en 1, con el borde exacto (x=mitad) perteneciendo a
    la DERECHA y el cruzado aplicando por la mitad del ENDED.
    Topes en [0,páginas−1] SIN envolver: en el extremo el toque no
    cambia ni despacha. `valueChanged` SOLO por gesto y SOLO si
    la página cambió (PC del IMP capturado); `setCurrentPage:`
    programático nunca dispara (fijado con IMP vivo). Sin IMP el
    gesto fija sin crash. Precedencia declarada
    Boton>TabBar>Tabla>Coleccion>Slider>Stepper>Segmentado>Picker>
    PageControl>Alerta>Switch, con captura began tras el picker y
    antes que el pan de scroll (un tap sobre el control no rompe
    botones vecinos: el ended lo consume solo si cambió).
  - Pintado (`vistas2d`, contrato de recorte compartido): puntos
    centrados horizontalmente en el rect con paso entre centros
    **16 pt** y diámetro **8 pt** declarados (raster círculo
    entero dx²+dy²≤r² en píxeles); la página actual en blanco
    (`ColorTexto2D`, distinguible) y las demás en el derivado
    `ColorVista2D("UIPageControl#off")` (no son colores de UIKit).
    Volcado con n=5/current=2: centros en 88/104/120/136/152, borde
    del punto actual inclusivo en dx=4 y fondo en dx=5; con 0
    páginas no se pinta punto alguno. Sin frame: rect a cero
    declarado. Scroll ancestro heredado del camino compartido
    (`rectPx`/`clipPx`, como el resto de controles: sin scroll
    propio modelado).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPagina' -v ./maquina/
    === RUN   TestPaginaRoundTripB66
        pagecontrol_b66_test.go:135: pagina-roundtrip: clamp en ambos extremos, al reducir (a la última) y con 0 páginas
    --- PASS: TestPaginaRoundTripB66 (0.00s)
    === RUN   TestPaginaGestoMitadesB66
        pagecontrol_b66_test.go:186: pagina-mitades: izquierda/derecha/borde/cruzado mueven y disparan; suelto no
    --- PASS: TestPaginaGestoMitadesB66 (0.00s)
    === RUN   TestPaginaExtremosYProgramaticoB66
        pagecontrol_b66_test.go:226: pagina-extremos: sin envolver ni dispatch en topes; programático nunca dispara
    --- PASS: TestPaginaExtremosYProgramaticoB66 (0.00s)
    === RUN   TestPaginaPintadoB66
        pagecontrol_b66_test.go:264: pagina-pintado: n=5 current=2 centrados (paso 16, diámetro 8); 0 páginas sin puntos
    --- PASS: TestPaginaPintadoB66 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.265s
    ok  	nucleo/loader	0.003s
    ```

- Condición bloqueante del crítico B66 (commits `116c31b` test rojo,
  `d783c80` guarda —esta nota va en el siguiente): un ended FUERA
  del rect en X mutaba y despachaba por la ruta directa
  (`aplicarPaginaDesdeXY` solo guardaba Y; el segmentado sí guarda
  X). Corregido en general espejo de la guarda X del segmentado:
  `rel<0 || rel>ancho` (rect efectivo) retorna sin mutar ni
  despachar, cubriendo ambos bordes con el mismo predicado. Test
  (`TestPaginaEndedFueraRectXB66`): began dentro (actual=2) +
  ended en X=10000 ⇒ sigue en 2 sin PC del IMP; borde simétrico
  ended en X=−50 ídem. Rojo antes del fix («ended en X=10000
  despachó valueChanged»), verde después.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPaginaEndedFueraRectXB66' -v ./maquina/
    === RUN   TestPaginaEndedFueraRectXB66
        pagecontrol_b66_test.go:281: ended en X=10000 despachó valueChanged (falta la guarda X)
    --- FAIL: TestPaginaEndedFueraRectXB66 (0.00s)
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPagina' -v ./maquina/
    === RUN   TestPaginaEndedFueraRectXB66
        pagecontrol_b66_test.go:298: pagina-fuerax: ended en X=10000 y X=-50 no mutan ni despachan
    --- PASS: TestPaginaEndedFueraRectXB66 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    ```

- Entrega B67 (2026-12-11, misma rama, sin push; commits `83cad24`
  escena 19 generador+JSON, `6cf4551` test —este handoff va en el
  siguiente). Decimonovena escena web ejecutable con page control
  `web/demos/uikit19.json` (bundle `demo.nucleo.uikit19`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit19.json`, 1587 B, sha256 nuevo
  `3834ef27…2109d4445b`), generada por `cmd/genbin/uikit19.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–18 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y un
  `UIPageControl` con frame (20,20,200,36); crea un objeto target
  (clase propia `DelegadoPagina` de la demo) y lo suscribe a
  valueChanged con `addTarget:action:forControlEvents:` (máscara
  4096 en `[sp]`) ANTES de fijar la página; fija 5 páginas y la
  página actual 2 por mensajes desde el propio código demo
  (`setNumberOfPages:`/`setCurrentPage:`, enteros en r2; el
  `setCurrentPage:` programático con el target ya suscrito no
  dispara, semántica B66) — selectores exactos de B66 (clamp
  [0,páginas−1], mitades, sin envolver, guarda X del ended).
  El IMP de `paginaCambiada:` es ARM real (clase del target en
  `metodos`): lee el getter `currentPage` vía svc #7 DURANTE el
  callback y deja marca «PAGINA» vía `_NSLog` (svc #6, como en
  B43/B44/B46/B48/B50/B57/B59/B61/B63/B65). Layout fijo del IMP
  (mov r0,r2 + movw/movt r1 + svc #7 = 4 instrucciones): al
  retornar el getter el PC es IMP+0x10, con r0 = currentPage — el
  test avanza instrucción a instrucción hasta ese PC y lee el
  registro EN ese instante, dentro del IMP (mismo método que
  B42-condiciones/B44/B48/B59/B61/B63/B65). Test por la vía real
  (`TestDemoUIKit19B67`: loader JSON → `Ejecutar`, sin montar HLE
  a mano ni fijar `UIActiva` — la promoción V5 actúa en el primer
  toque, como en B44/B46/B48): el modelo muestra 5 páginas/página
  2 fijadas por la demo (getters tras cargar, sin marcas al
  cargar); (a) tap en la mitad derecha ⇒ +1 (currentPage=3 leída
  dentro del IMP) y tap en la izquierda ⇒ −1 (2), una marca
  «PAGINA» por gesto con cambio; (b) controles negativos en carga
  fresca: con la página en el extremo derecho, toque hacia fuera
  ⇒ sin cambio ni dispatch (sin envolver), y ended fuera del rect
  en X (X=10000) ⇒ sin mutación ni dispatch (guarda X de
  B66-condiciones). `currentPage` se asevera por getter svc #7
  tras cada gesto, no solo por la marca. Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo sha256.
  Servida en el 8773 (sigue vivo): `curl …/demos/uikit19.json` →
  `200 1587`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit19B67 -v ./maquina/
    === RUN   TestDemoUIKit19B67
        uikit19_demo_b67_test.go:124: uikit19-vista: clase="UIPageControl" rect=[20 20 200 36] paginas=5 actual=2
        uikit19_demo_b67_test.go:137: uikit19-modelo: 5 páginas/página 2 de la demo y target suscrito sin disparar al cargar
        uikit19_demo_b67_test.go:155: uikit19-pagina: tap derecha +1 con currentPage=3 leída en callback
        uikit19_demo_b67_test.go:169: uikit19-pagina: tap izquierda −1 con currentPage=2 leída en callback
        uikit19_demo_b67_test.go:203: uikit19-negativos: extremo sin envolver y ended fuera en X sin mutación ni dispatch
    --- PASS: TestDemoUIKit19B67 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit19.json
    200 1587
    $ sha256sum web/demos/uikit19.json
    3834ef2760cc38d9ca3376fa912cd7c4f55128d568089d4ddf23ca2109d4445b  web/demos/uikit19.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.346s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B68 (2026-12-11, misma rama, sin push; commits `742c80d`
  modelo+pintado, `df548ab` separador, `e5f7889` tests —este
  handoff va en el siguiente). `UIToolbar` mínima con
  `UIBarButtonItem` reutilizando arrays de la tab bar (B20),
  segmentos del segmentado (B33) y despacho por toque de los
  controles, sin camino paralelo:
  - Superficie del item DECLARADA (mínima): `initWithTitle:action:`
    (título en r2 legible por getter `title`, acción en r3 como
    cadena) con **target = el propio item** —la acción se despacha
    al item con su IMP en `metodos` bajo `UIBarButtonItem`, patrón
    recognizers B42—; `setTarget:`/`target` NO se modelan.
    `UIToolbar`: `setItems:` con el NSArray creado por la app y
    getter `items` que devuelve ESE MISMO array (identidad y
    conteo asertados por test, discriminante).
  - Gesto: tap tracking-gated (began capturado requerido, ended
    suelto no muta ni despacha —declarado—) dentro del segmento del
    item i despacha su acción UNA vez (PC del IMP capturado);
    segmentos por reparto entero ancho/n con el ÚLTIMO absorbiendo
    el resto (declarado, espejo del hit-test clamp a n−1, incl.
    el borde derecho exacto). Item sin acción: no despacha nada
    (fijado con IMP vivo en otros items). Tap fuera del rect o
    ended suelto: sin dispatch y la vista bajo el punto sigue su
    camino normal. Precedencia declarada
    Boton>TabBar>Tabla>Coleccion>Slider>Stepper>Segmentado>Picker>
    PageControl>Toolbar>Alerta>Switch (captura began tras el page
    control, antes que el pan de scroll); fijada contra un vecino:
    con un botón hijo bajo el segmento, el tap lo despacha el item
    (captura en began), no el botón.
  - Pintado (`vistas2d`, contrato de recorte): fondo del rect y un
    segmento distinguible por item (`ColorVista2D("UIToolbar#<i>")`
    declarado, no de UIKit) con separador blanco de 1 px × escala
    en el borde izquierdo de cada segmento desde el segundo, y
    título centrado por segmento (camino del segmentado). Volcado
    con 3 items y rect (20,20,290,40) conocido. Sin frame o 0
    items: rect cero / solo la pista, sin crash. Scroll ancestro
    heredado del camino compartido (`rectEffPt`/`clipPx`); sin
    scroll propio modelado.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestToolbar' -v ./maquina/
    === RUN   TestToolbarRoundTripB68
        toolbar_b68_test.go:129: toolbar-roundtrip: items devuelve el mismo NSArray (identidad) y títulos por getter
    --- PASS: TestToolbarRoundTripB68 (0.00s)
    === RUN   TestToolbarGestoSegmentosB68
        toolbar_b68_test.go:150: toolbar-gesto: segmentos 0 y 2 (con absorbed resto) despachan sus IMPs
    --- PASS: TestToolbarGestoSegmentosB68 (0.00s)
    === RUN   TestToolbarSinAccionFueraSueltoB68
        toolbar_b68_test.go:180: toolbar-sinaccion-fuera: sin acción no despacha; fuera/suelto tampoco
    --- PASS: TestToolbarSinAccionFueraSueltoB68 (0.00s)
    === RUN   TestToolbarVecinoBotonB68
        toolbar_b68_test.go:191: toolbar-vecino: el segmento captura en began y gana al botón hijo vecino
    --- PASS: TestToolbarVecinoBotonB68 (0.00s)
    === RUN   TestToolbarPintadoB68
        toolbar_b68_test.go:227: toolbar-pintado: segmentos distinguibles con separador; 0 items solo pista
    --- PASS: TestToolbarPintadoB68 (0.00s)
    PASS
    ok  	nucleo/maquina	0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.336s
    ok  	nucleo/loader	0.002s
    ```

- Condiciones del crítico B68 (commit `c3d8aef`, solo tests —esta
  nota va en el siguiente): huecos de aserción cerrados sin destapar
  divergencia de producción:
  - 1) Título pintado asertado por píxeles: 156 píxeles blancos del
    título «Uno» contados en la zona centrada del segmento 0.
  - 2) Separador y borde del último segmento asertados en su
    geometría exacta: separador blanco en x=212 (20+2×96) y último
    segmento hasta x=309 sin separador tras él (x=310 ya es fondo
    de la ventana).
  - 3) Sin frame fijado: `setItems:`/`items` e identidad del array
    operativos con rect a cero declarado, título por getter y
    pintado sin crash.
  - 4) Tap fuera del rect con continuación fijado: began+ended en
    (160,200) —fuera del toolbar, dentro de la ventana— lo recibe
    la vista genérica con PCs observables (0x7102/0x7100) y el
    toolbar no despacha.
  - 5) Scroll ancestro por test (vía preferida, sin rebaja): con
    offsetX=30 el pintado se desplaza con el rect efectivo —
    separador del segmento 1 en su x efectiva 86 (no en la sin
    descontar 116) y segmento 0 visible recortado—; la redacción
    «heredado del camino compartido» queda además fijada por
    ejecución, no solo por inspección.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestToolbar' -v ./maquina/
    === RUN   TestToolbarPintadoB68
        toolbar_b68_test.go:247: toolbar-titulo: 156 píxeles blancos del título «Uno» en el segmento 0
        toolbar_b68_test.go:255: toolbar-pintado: segmentos distinguibles con separador; 0 items solo pista
    --- PASS: TestToolbarPintadoB68 (0.00s)
    === RUN   TestToolbarSinFrameB68
        toolbar_b68_test.go:279: toolbar-sinframe: rect cero declarado, items/título operativos y pintado sin crash
    --- PASS: TestToolbarSinFrameB68 (0.00s)
    === RUN   TestToolbarFueraRectContinuacionB68
        toolbar_b68_test.go:305: toolbar-fuera-continuacion: la vista recibe began/ended (0x7102/0x7100) y el toolbar no despacha
    --- PASS: TestToolbarFueraRectContinuacionB68 (0.00s)
    === RUN   TestToolbarScrollAncestroB68
        toolbar_b68_test.go:339: toolbar-scroll: pintado desplazado por offsetX=30 (separador efectivo en x=86)
    --- PASS: TestToolbarScrollAncestroB68 (0.00s)
    PASS
    ok  	nucleo/maquina	0.006s
    ```

- Entrega B69 (2026-12-11, misma rama, sin push; commits `20a7dc7`
  escena 20 generador+JSON, `a61a620` test —este handoff va en el
  siguiente). Vigésima escena web ejecutable con toolbar
  `web/demos/uikit20.json` (bundle `demo.nucleo.uikit20`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit20.json`, 2290 B, sha256 nuevo
  `3fd586cb…a77979c`), generada por `cmd/genbin/uikit20.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–19 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y un
  `UIToolbar` con frame (20,20,290,40); crea CUATRO
  `UIBarButtonItem` con `initWithTitle:action:` (target = el propio
  item según la superficie declarada de B68; el cuarto sin acción)
  con acciones distintas registradas en `metodos` con IMPs ARM
  reales que leen el getter `title` durante el callback y dejan
  marcas «UNO»/«DOS»/«TRES» vía `_NSLog`; los reúne en un NSArray
  creado por la propia demo (`arrayWithObjects:`) y lo fija con
  `setItems:` — semántica exacta de B68 (reparto entero por
  segmentos, el último absorbe el resto). Layout de cada IMP
  (fijo, lo usa el test para leer r0 justo tras el getter): mov
  r0,r2 (1) + cargarInmediato r1 (2) + svc #7 (1) = el PC tras
  retornar el getter es IMP+0x10, con r0 = NSString del título —
  el test avanza instrucción a instrucción hasta ese PC y resuelve
  el NSString EN ese instante, dentro del IMP (mismo método que
  B42-condiciones/B44/B48/B59/B61/B63/B65/B67; la constante
  NSString de la demo se resuelve con el lector del HLE). Test por
  la vía real (`TestDemoUIKit20B69`: loader JSON → `Ejecutar`, sin
  montar HLE a mano ni fijar `UIActiva` — la promoción V5 actúa en
  el primer toque, como en B44/B46/B48): el getter `items`
  devuelve el mismo array de la demo (identidad) y los títulos por
  getter; (a) tap en el segmento 0 y en el 2 ⇒ cada IMP despachado
  con su marca y el título del item leído DENTRO del IMP («Uno»/
  «Tres»); (b) controles negativos: tap en el segmento 3 sin
  acción (creado por la demo) ⇒ sin dispatch ni marca nueva, y
  began fuera del rect del toolbar (dentro de la ventana) ⇒ sin
  captura ni dispatch. Determinismo: dos regeneraciones seguidas
  dejan el árbol limpio y el mismo sha256. Servida en el 8773
  (sigue vivo): `curl …/demos/uikit20.json` → `200 2290`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit20B69 -v ./maquina/
    === RUN   TestDemoUIKit20B69
        uikit20_demo_b69_test.go:128: uikit20-vista: clase="UIToolbar" rect=[20 20 290 40] titulos=["Uno" "Dos" "Tres" "Cuatro"]
        uikit20_demo_b69_test.go:134: uikit20-demo: toolbar 0x4004 con 4 items y array de la demo 0x4018
        uikit20-toolbar: segmento 0 despacha uno: con título «Uno» leído en callback
        uikit20-toolbar: segmento 2 despacha tres: con título «Tres» leído en callback
        uikit20-negativos: segmento sin acción y fuera del rect sin dispatch ni marca nueva
    --- PASS: TestDemoUIKit20B69 (0.00s)
    PASS
    ok  	nucleo/maquina	0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit20.json
    200 2290
    $ sha256sum web/demos/uikit20.json
    3fd586cb1dba1efc2eeb0f2d0d0d91a8780c9a654de7b4fb315f5d2c0a77979c  web/demos/uikit20.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.212s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B70 (2026-12-11, misma rama, sin push; commits `b16efb8`
  modelo, `f45b644` tests —este handoff va en el siguiente). API
  común `enabled` de `UIGestureRecognizer` sobre la maquinaria
  B42–B64 sin camino paralelo: mismo registro por objeto
  (`PanRecogUI.Habilitado`), mismo slot único de tracking y misma
  selección por objeto mayor; el flag de tipo sigue fijándolo la
  clase en `alloc`/`initWithTarget:`/`addTarget:`.
  - Despacho: `setEnabled:` (bool en r2, ≠0 habilita) e
    `isEnabled` (bool 0/1 en r0) por `_objc_msgSend` real, con
    round-trip discriminante (r2 basura `0xDEADBEEF` habilita: el
    flag sigue a r2). Defecto DECLARADO: habilitado (true) tras
    alloc/`initWithTarget:`/`addTarget:` para TODOS los tipos
    (nace en `panRecogDe`); el flag vive por objeto y no contagia
    a otro recognizer del mismo tipo (fijado por test).
  - Semántica: un recognizer DESHABILITADO no captura el began
    (el candidato lo salta sin activar slot ni tracking) y no
    despacha nada en moved/ended; el toque sigue su camino normal
    y la vista/controles bajo el punto reciben began/moved/ended
    con PCs observables (fijado en pan y tap contra la vista
    genérica). Deshabilitar A MITAD de un gesto ya capturado
    CANCELA el tracking en silencio (estado a `possible`, dedos
    liberados si pinch/rotation, sin dispatch posterior —semántica
    elegida e implementada en `setEnabled:`, fijada por test en
    pan y tap—). Rehabilitar restaura la captura completa (pan
    despacha began; tap reconoce al soltar).
  - Exclusión independiente del flag: un recognizer deshabilitado
    MAYOR no bloquea a uno menor habilitado de la misma vista
    (el candidato salta deshabilitados y el menor captura y
    despacha —fijado contra el par pan-menor/tap-mayor—);
    precedencia tras la alerta y robo de slot B45-condiciones
    conservados. El resto de tipos (long-press/swipe/pinch/
    rotation/edge/press) comparte el mismo flag y el mismo
    candidato por construcción declarada. Las rutas de un toque y
    de dos dedos quedan intactas (su suite verde es la evidencia).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestHabilitado' -v ./maquina/
    === RUN   TestHabilitadoRoundTripB70
        enabled_b70_test.go:114: habilitado-roundtrip: defecto true en pan/tap, ambos sentidos y flag por objeto
    --- PASS: TestHabilitadoRoundTripB70 (0.00s)
    === RUN   TestHabilitadoNoCapturaB70
        enabled_b70_test.go:146: habilitado-nocaptura: pan deshabilitado deja pasar began/moved/ended a la vista
        enabled_b70_test.go:164: habilitado-nocaptura: tap deshabilitado no reconoce ni despacha
    --- PASS: TestHabilitadoNoCapturaB70 (0.00s)
    === RUN   TestHabilitadoRehabilitaB70
        enabled_b70_test.go:199: habilitado-rehabilita: pan y tap vuelven a capturar/despachar tras rehabilitar
    --- PASS: TestHabilitadoRehabilitaB70 (0.00s)
    === RUN   TestHabilitadoMitadDeGestoB70
        enabled_b70_test.go:253: habilitado-mitad: deshabilitar cancela el tracking en silencio (pan y tap)
    --- PASS: TestHabilitadoMitadDeGestoB70 (0.00s)
    === RUN   TestHabilitadoMayorDeshabilitadoB70
        enabled_b70_test.go:291: habilitado-menor: el mayor deshabilitado no bloquea; el pan menor captura y despacha
    --- PASS: TestHabilitadoMayorDeshabilitadoB70 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.190s
    ok  	nucleo/loader	0.002s
    ```

- Condiciones del crítico B70 (commit `eb57a0e`, solo tests —esta
  nota va en el siguiente): huecos de evidencia cerrados sin
  destapar divergencia (sin cambio de producción):
  - 1) Independencia con DOS recognizers del MISMO tipo fijada
    (`TestHabilitadoIndependenciaMismoTipoB70`): dos pan sobre la
    misma vista —deshabilitar el mayor no altera el flag del otro
    (`isEnabled` discriminante en ambos, en ambos sentidos) y el
    habilitado sigue capturando/despachando su gesto mientras el
    deshabilitado no captura nada. La afirmación «sin contaminar a
    otro recognizer del mismo tipo» queda fijada por test, no solo
    por el par pan+tap de tipos distintos.
  - 2) Tap deshabilitado con continuación observable fijada
    (`TestHabilitadoTapContinuacionB70`): began/moved/ended los
    recibe la vista genérica con PCs 0x7102/0x7101/0x7100 del
    arnés (no solo «≠IMP del recognizer»), y el tap deshabilitado
    a mitad entrega igual el resto del gesto a la vista
    (moved 0x7101 / ended 0x7100 tras la cancelación silenciosa).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestHabilitado' -v ./maquina/
    === RUN   TestHabilitadoIndependenciaMismoTipoB70
        enabled_b70_test.go:347: habilitado-mismo-tipo: deshabilitar un pan no contagia al otro; el habilitado despacha
    --- PASS: TestHabilitadoIndependenciaMismoTipoB70 (0.00s)
    === RUN   TestHabilitadoTapContinuacionB70
        enabled_b70_test.go:378: habilitado-tap-continuacion: la vista recibe began/moved/ended (0x7102/0x7101/0x7100)
        enabled_b70_test.go:400: habilitado-tap-mitad: el resto del gesto sigue a la vista (0x7101/0x7100)
    --- PASS: TestHabilitadoTapContinuacionB70 (0.00s)
    PASS
    ok  	nucleo/maquina	0.006s
    ```

- Entrega B71 (2026-12-11, misma rama, sin push; commits `8430fa0`
  escena 21 generador+JSON, `0250d9a` test —este handoff va en el
  siguiente). Vigesimoprimera escena web ejecutable con recognizer
  deshabilitado `web/demos/uikit21.json` (bundle
  `demo.nucleo.uikit21`, NO registrada en `web/demos.js`: eso lo
  hará V con esta evidencia; ruta `demos/uikit21.json`, 1513 B,
  sha256 nuevo `34c14ed8…53b6497526a`), generada por
  `cmd/genbin/uikit21.go` reutilizando el mini-ensamblador y los
  campos `clases`/`metodos` (escenas 1–20 y demás fixtures de
  genbin byte a byte intactos: mismos sha256 tras regenerar — en
  la misma corrida, `git status` limpio tras regenerar dos veces).
  Mapa: el ARM de la demo crea por `_objc_msgSend` (svc #7) la
  ventana clave visible y una `UIView` objetivo (20,20,280,280),
  crea un `UIPanGestureRecognizer` con `initWithTarget:action:`
  (target = la ventana creada por la demo; acción `alMover:`), lo
  adjunta con `addGestureRecognizer:` y lo DESHABILITA con
  `setEnabled:0` desde la propia demo — selectores y semántica
  exactos de B70 (defecto true; deshabilitado no captura). El IMP
  de `alMover:` es ARM real (clase `UIWindow` en `metodos`): lee
  `translationInView:` vía svc #7 DURANTE el callback y deja marca
  «PAN» vía `_NSLog` (svc #6, como en
  B43/B44/B46/B48/B50/B57/B59/B61/B63/B65/B67/B69). Layout fijo
  del IMP (mov r0,r2 + movw/movt r1 + svc #7 = 4 instrucciones):
  al retornar el getter el PC es IMP+0x10, con r0/r1 = translation
  en bits — el test avanza instrucción a instrucción hasta ese PC
  y lee los registros EN ese instante, dentro del IMP (mismo
  método que B42-condiciones/B44/B48/B59/B61/B63/B65/B67/B69).
  Test por la vía real (`TestDemoUIKit21B71`: loader JSON →
  `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva` — la
  promoción V5 actúa en el primer toque, como en
  B44/B46/B48/B59/B61/B63/B65/B67): `isEnabled=false` leído por
  getter svc #7 del objeto real de la demo; (a) began dentro de la
  vista + moved ⇒ SIN captura ni dispatch del pan ni marca
  (began+moved caen al fallback sin handler observable:
  `ToquesEntregados` +2 en la ruta demo, donde no hay clase de
  vista genérica con PCs 0x710x —en el arnés fabricado de B70 sí
  los hay: `0x7102/0x7101/0x7100`—); (b) rehabilitar con
  `setEnabled:1` por dispatch sobre el recognizer de la demo y
  repetir began+moved ⇒ began/changed despachados con la
  translation acumulada leída dentro del IMP ((0,0)→(40,20)) y
  marca «PAN», ended a `possible`. Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo sha256.
  Servida en el 8773 (sigue vivo): `curl …/demos/uikit21.json` →
  `200 1513`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit21B71 -v ./maquina/
    === RUN   TestDemoUIKit21B71
        uikit21_demo_b71_test.go:140: uikit21-demo: ventana=0x4000 vista=0x4004 pan=0x4008 IMP=0x814C deshabilitado por la demo
        uikit21_demo_b71_test.go:171: uikit21-deshabilitado: sin captura ni dispatch; began+moved caen al fallback observable
        uikit21_demo_b71_test.go:205: uikit21-rehabilitado: began/moved despachan con translation en callback; ended a possible
    --- PASS: TestDemoUIKit21B71 (0.00s)
    PASS
    ok  	nucleo/maquina	0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit21.json
    200 1513
    $ sha256sum web/demos/uikit21.json
    34c14ed83f3750919af901a84d08c5663609258b020d83b28593953b6497526a  web/demos/uikit21.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.383s
    ok  	nucleo/loader	0.003s
    ```

- Entrega B72 (2026-12-11, misma rama, sin push; commits `e9454e4`
  modelo, `2ba233f` tests —este handoff va en el siguiente).
  Getter común `view` de `UIGestureRecognizer` sobre el registro
  compartido `panRecogDe` sin duplicar por tipo: devuelve en r0 el
  objeto de la vista adjunta (**0 si ninguna**; antes de
  `addGestureRecognizer:` vale 0 y tras adjuntar la identidad
  EXACTA de la vista, round-trip discriminante). La adjunción es
  la del slot B42: la segunda adjunción del mismo recognizer se
  ignora y el `view` no cambia. Aplica a todos los tipos por
  construcción compartida (pan/tap fijados por test; el resto lee
  el mismo campo del registro común, sin ramas por tipo). Sin
  regresión en las rutas de un toque y dos dedos: su suite verde
  es la evidencia. Estabilidad fijada por test: `view` no cambia
  durante un gesto capturado (began/moved/ended), al volver a
  `possible` ni tras `setEnabled:` en ambos sentidos; un
  recognizer de otra vista devuelve la suya (sin contagio entre
  objetos, fijado con dos pan en dos vistas).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestView' -v ./maquina/
    === RUN   TestViewPanB72
        recognizer_view_b72_test.go:112: view-pan: 0 sin adjuntar, identidad exacta tras adjuntar y estable en gesto/enabled
    --- PASS: TestViewPanB72 (0.00s)
    === RUN   TestViewTapB72
        recognizer_view_b72_test.go:146: view-tap: 0 sin adjuntar, identidad exacta tras adjuntar y estable en gesto/enabled
    --- PASS: TestViewTapB72 (0.00s)
    === RUN   TestViewOtraVistaSegundaAdjuncionB72
        recognizer_view_b72_test.go:191: view-otravista: cada recognizer devuelve la suya; la segunda adjunción no cambia el view
    --- PASS: TestViewOtraVistaSegundaAdjuncionB72 (0.00s)
    PASS
    ok  	nucleo/maquina	0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.274s
    ok  	nucleo/loader	0.002s
    ```

- Entrega B73 (2026-12-11, misma rama, sin push; commits `3778234`
  escena 22 generador+JSON, `df08604` test —este handoff va en el
  siguiente). Vigesimosegunda escena web ejecutable que lee el
  getter `view` desde el código demo
  `web/demos/uikit22.json` (bundle `demo.nucleo.uikit22`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit22.json`, 1609 B, sha256 nuevo
  `f411320a…b24b7ade2`), generada por `cmd/genbin/uikit22.go`
  reutilizando el mini-ensamblador y los campos `clases`/`metodos`
  (escenas 1–21 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y una
  `UIView` objetivo (20,20,280,280); guarda la identidad de esa
  vista en una palabra de datos propia; crea un
  `UIPanGestureRecognizer` con `initWithTarget:action:` (target =
  la ventana creada por la demo; acción `alMover:`) y lo adjunta
  con `addGestureRecognizer:`; crea un SEGUNDO pan idéntico SIN
  adjuntar — semántica exacta de B72. El IMP de `alMover:` es ARM
  real (clase `UIWindow` en `metodos`): lee `[recognizer view]`
  vía svc #7 DURANTE el callback (el recognizer llega como sender
  en r2, verificado por el dispatch de B42), lo compara en ARM
  contra la palabra guardada por la demo (sin hardcodear la
  dirección: la identidad viaja en datos) y SOLO si coinciden
  salta a dejar marca «VISTA» vía `_NSLog` (svc #6, como en
  B43/B44/B46/B48/B50/B57/B59/B61/B63/B65/B67/B69/B71). Layout
  fijo del IMP hasta el getter (mov r0,r2 + movw/movt r1 + svc #7
  = 4 instrucciones): al retornar el getter el PC es IMP+0x10, con
  r0 = view — el test avanza instrucción a instrucción hasta ese
  PC y lee el registro EN ese instante, dentro del IMP (mismo
  método que B42-condiciones/B44/B48/B59/B61/B63/B65/B67/B69/B71).
  Test por la vía real (`TestDemoUIKit22B73`: loader JSON →
  `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva` — la
  promoción V5 actúa en el primer toque, como en
  B44/B46/B48/B59/B61/B63/B65/B67/B69/B71): el getter `view` desde
  el test devuelve la identidad exacta de la vista de la demo
  para el adjunto; (a) gesto de pan sobre la vista ⇒
  began/moved leen view==vista dentro del IMP y marcan «VISTA»,
  ended a `possible`; (b) control negativo en carga fresca: el
  segundo recognizer sin adjuntar devuelve view==0 por getter y
  ningún gesto lo despacha (estado `possible` tras la secuencia
  completa). Determinismo: dos regeneraciones seguidas dejan el
  árbol limpio y el mismo sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit22.json` → `200 1609`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit22B73 -v ./maquina/
    === RUN   TestDemoUIKit22B73
        uikit22_demo_b73_test.go:132: uikit22-demo: ventana=0x4000 vista=0x4004 pan=0x4008 IMP=0x8178 view=vista exacta
        uikit22_demo_b73_test.go:170: uikit22-view: began/moved leen view==vista dentro del IMP y marcan VISTA
        uikit22_demo_b73_test.go:191: uikit22-sinadjuntar: view=0 por getter y ningún gesto lo despacha
    --- PASS: TestDemoUIKit22B73 (0.00s)
    PASS
    ok  	nucleo/maquina	0.007s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit22.json
    200 1609
    $ sha256sum web/demos/uikit22.json
    f411320a06ce48a9b90659269f3bf9a320c78389eab8e8233cbb265b24b7ade2  web/demos/uikit22.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.322s
    ok  	nucleo/loader	0.002s
    ```

- Condición del crítico B73 (commit `9dd5a06`, solo test —esta
  nota va en el siguiente): el control negativo sin adjuntar nunca
  entraba en el IMP, así que no falsificaba un IMP que marcara
  siempre. Vía 1 preferida ejecutada (`TestDemoUIKit22MismatchB73`):
  se invoca la acción `alMover:` ENTRANDO DE VERDAD en el IMP real
  por la vía habitual del dispatcher (`iniciarEvento4`, la misma
  que usa `despacharPanRecog`) pasando como sender (r2) un
  recognizer cuyo view NO coincide con la palabra guardada por la
  demo —primero el segundo sin adjuntar (view=0 leído en callback
  tras el getter) y el simétrico con un recognizer adjunto a otra
  vista creada por dispatch (view=vistaB)— y en ambos se asevera
  PC del IMP alcanzado, view leído dentro del IMP y AUSENCIA de
  marca «VISTA» tras drenarlo (el beq no salta). Si el beq se
  volviera incondicional, ambos casos dejarían marca y el test
  caería: la condicionalidad queda falsada por ejecución, no solo
  por inspección del ARM. Sin divergencia de producción.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDemoUIKit22' -v ./maquina/
    === RUN   TestDemoUIKit22MismatchB73
        uikit22_demo_b73_test.go:247: uikit22-mismatch: entrando en el IMP con view=0 no hay marca VISTA (beq no salta)
        uikit22_demo_b73_test.go:281: uikit22-mismatch: entrando en el IMP con view=otra vista tampoco hay marca VISTA
    --- PASS: TestDemoUIKit22MismatchB73 (0.00s)
    PASS
    ok  	nucleo/maquina	0.005s
    ```

- Entrega B74 (2026-12-11, misma rama, sin push; commits `1d457c6`
  modelo+pintado, `97b2219` tests —este handoff va en el
  siguiente). Modelo mínimo `UIRefreshControl` reutilizando los
  patrones existentes, sin camino paralelo. Superficie EXACTA
  modelada por `_objc_msgSend` (svc #7):
  `setAttributedTitle:`/`attributedTitle` con round-trip
  discriminante (identidad del objeto NSString en r0 y contenido
  «Actualizando»/«Cargando» sin confusión entre dos objetos; sin
  fijar el getter devuelve **0** declarado);
  `isRefreshing` false por defecto tras alloc/init (r0 0/1 como
  B70), `beginRefreshing` true, `endRefreshing` false, repetible
  sin crash en ningún orden (begin sin título, doble begin, end
  sin begin, doble end) y flag **por objeto** (dos refresh
  controls sin contagio, verificado por getter). Pintado en
  vistas2d con su contrato de recorte: fondo distinguible en el
  rect y, solo refrescando, el derivado declarado
  `UIRefreshControl#on` sobre todo el rect para que el estado se
  lea en píxeles (25,25 verificado en ambos estados y vuelta al
  endRefreshing); el título se pinta centrado siempre que esté
  fijado, independiente del estado (píxeles blancos de texto
  contados en la zona centrada en ambos estados). Sin
  `initWithFrame:`: rect a cero declarado, con título y ciclo
  operativos por dispatch y pintado sin crash.
  - DECLARADO / fuera de alcance (sin simular):
    el título atribuido llega como **NSString en el mismo slot**:
    no hay clase `NSAttributedString` en el catálogo y no se
    inventa una nueva; se conserva la identidad (ptr) y el
    contenido resuelto para el pintado centrado. Fuera de
    alcance declarado: el gesto de scroll que lo dispararía en
    iOS real y su adjunción a un `UIScrollView` concreto (el
    estado se fija por `beginRefreshing`/`endRefreshing`); el
    scroll existente no lo soporta sin trabajo extra, así que no
    se afirma. Otros selectores de la clase no modelados
    (`tintColor:`, `addTarget:action:forControlEvents:` con
    valueChanged, etc.) quedan fuera y no se afirman.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestRefresh' -v ./maquina/
    === RUN   TestRefreshTituloRoundTripB74
        refreshcontrol_b74_test.go:85: refresh-titulo: identidad y contenido discriminantes entre dos objetos; 0 sin fijar
    --- PASS: TestRefreshTituloRoundTripB74 (0.00s)
    === RUN   TestRefreshCicloB74
        refreshcontrol_b74_test.go:125: refresh-ciclo: defecto false, begin/end repetibles sin crash y flag por objeto
    --- PASS: TestRefreshCicloB74 (0.00s)
    === RUN   TestRefreshPintadoB74
        refreshcontrol_b74_test.go:173: refresh-pintado: fondo #on solo refrescando y título centrado siempre que fijado
    --- PASS: TestRefreshPintadoB74 (0.00s)
    === RUN   TestRefreshSinFrameB74
        refreshcontrol_b74_test.go:194: refresh-sinframe: rect cero declarado con título y ciclo operativos
    --- PASS: TestRefreshSinFrameB74 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.008s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.239s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B75 (2026-12-11, misma rama, sin push; commits `0f92472`
  escena 23 generador+JSON, `a1b5590` test —este handoff va en el
  siguiente). Vigesimotercera escena web ejecutable con refresh
  control `web/demos/uikit23.json` (bundle
  `demo.nucleo.uikit23`, NO registrada en `web/demos.js`: eso lo
  hará V con esta evidencia; ruta `demos/uikit23.json`, 1282 B,
  sha256 nuevo `14c134ea…6fa25a184`), generada por
  `cmd/genbin/uikit23.go` reutilizando el mini-ensamblador y los
  campos `clases` (escenas 1–22 y demás fixtures de genbin byte a
  byte intactos: mismos sha256 tras regenerar — en la misma
  corrida, `git status` limpio tras regenerar dos veces). Mapa:
  el ARM de la demo crea por `_objc_msgSend` (svc #7) la ventana
  clave visible y un `UIRefreshControl` con frame (20,20,280,36)
  hijo de la ventana; crea su título con
  `[NSString stringWithUTF8String:]` («Actualizando»; receptor =
  dirección de clase `NSString` registrada en `clases`), se lo
  fija con `setAttributedTitle:` y lo pone a refrescar con
  `beginRefreshing` — todo desde la propia demo, semántica exacta
  de B74 (título NSString en el mismo slot; estado por objeto).
  Sin IMPs ni marcas nuevas (declarado): la evidencia es el
  estado leído por getters del objeto real, no un callback.
  Test por la vía real (`TestDemoUIKit23B75`: loader JSON →
  `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva`):
  (a) tras cargar, `attributedTitle` por getter == la identidad
  fijada por la demo (puntero del modelo, clase `NSString`,
  contenido «Actualizando») e `isRefreshing` == true por getter;
  (b) control: `endRefreshing` por dispatch sobre ese mismo
  control ⇒ `isRefreshing` false por getter, y un segundo
  `beginRefreshing` ⇒ true (el título no cambia con el ciclo).
  Determinismo: dos regeneraciones seguidas dejan el árbol
  limpio y el mismo sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit23.json` → `200 1282`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit23B75 -v ./maquina/
    === RUN   TestDemoUIKit23B75
        uikit23_demo_b75_test.go:94: uikit23-demo: ventana=0x4000 refresh=0x4004 titulo=0x4008 refrescando por la demo
        uikit23_demo_b75_test.go:110: uikit23-refresh: titulo e isRefreshing leidos por getter; end->false y begin->true por dispatch
    --- PASS: TestDemoUIKit23B75 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit23.json
    200 1282
    $ sha256sum web/demos/uikit23.json
    14c134ea414acdaf675b93c40774f6820243fc873ee4cf3ca29f2206fa25a184  web/demos/uikit23.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.218s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B76 (2026-12-11, misma rama, sin push; commits `febbce9`
  modelo, `dc944e6` tests —este handoff va en el siguiente).
  Modelo mínimo `UIDatePicker` en modo cuenta atrás reutilizando
  el patrón entero r2→r0 (como picker B30/segmented B33/
  pagecontrol B66), sin camino paralelo. Superficie EXACTA por
  `_objc_msgSend`: `setDatePickerMode:`/`datePickerMode` y
  `setCountDownDuration:`/`countDownDuration` (enteros, segundos
  para la duración), por objeto.
  - DEFECTOS DECLARADOS tras alloc/init: modo **0** (Date) y
    duración **0** (fijados por test; son los valores cero del
    modelo, no se afirma otro defecto de init de UIKit).
  - CLAMP DECLARADO: duración negativa se almacena/leé como **0**
    (−5 ⇒ 0 y pivote exacto 0 ⇒ 0, fijados por test). Modo fuera
    del rango de UIKit (99) **se guarda tal cual** (declarado; sin
    validación de enums que no se implementa, fijado por test).
    Independencia cruzada fijada: el modo no altera la duración
    ni la duración altera el modo. Round-trip discriminante en
    dos objetos (modo 3/3600 vs 1/45, sin confusión ni contagio).
  - Pintado: SOLO por el camino compartido de vistas (fondo
    genérico `ColorVista2D(UIDatePicker)` en el rect, volcado de
    píxel en (25,25) verificado), sin rama especial en el pintor
    ni trabajo extra. Sin `initWithFrame:`: rect a cero declarado
    con ambas propiedades operativas por dispatch.
  - FUERA DE ALCANCE DECLARADO (no modelado, no afirmado): las
    ruedas y cualquier `NSDate`/fecha real
    (`date`/`minimumDate`/`maximumDate`/`setDate:` quedan fuera).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDatePicker' -v ./maquina/
    === RUN   TestDatePickerDefectoRoundTripB76
        datepicker_b76_test.go:93: datepicker-defecto-roundtrip: defecto 0/0 y valores discriminantes por propiedad y objeto
    --- PASS: TestDatePickerDefectoRoundTripB76 (0.00s)
    === RUN   TestDatePickerClampIndependenciaB76
        datepicker_b76_test.go:134: datepicker-clamp: -5->0, pivote 0->0, modo 99 tal cual e independencia cruzada
    --- PASS: TestDatePickerClampIndependenciaB76 (0.00s)
    === RUN   TestDatePickerPintadoSinFrameB76
        datepicker_b76_test.go:162: datepicker-pintado: fondo compartido en el rect; sin frame rect cero con propiedades operativas
    --- PASS: TestDatePickerPintadoSinFrameB76 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.242s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B77 (2026-12-11, misma rama, sin push; commits `24f262a`
  escena 24 generador+JSON, `06ded4f` test —este handoff va en el
  siguiente). Vigesimocuarta escena web ejecutable con date
  picker `web/demos/uikit24.json` (bundle `demo.nucleo.uikit24`,
  NO registrada en `web/demos.js`: eso lo hará V con esta
  evidencia; ruta `demos/uikit24.json`, 1368 B, sha256 nuevo
  `c45d866a…186e7ce7cf`), generada por `cmd/genbin/uikit24.go`
  reutilizando el mini-ensamblador y el campo `clases` (escenas
  1–23 y demás fixtures de genbin byte a byte intactos: mismos
  sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y DOS
  `UIDatePicker` con frame hijos de la ventana: el primero
  (20,20,280,100) fijado desde la propia demo con
  `setDatePickerMode:3` (CountDownTimer) y
  `setCountDownDuration:3600`; el segundo (20,140,280,100) SIN
  fijar, en los defectos B76 (modo 0, duración 0) — semántica
  exacta de B76. Sin IMPs ni marcas (declarado): la evidencia es
  el estado leído por getters de ambos objetos reales. Test por
  la vía real (`TestDemoUIKit24B77`: loader JSON → `Ejecutar`,
  sin montar HLE a mano ni fijar `UIActiva`): tras cargar,
  `datePickerMode`/`countDownDuration` por getters dan 3/3600 en
  el primero y 0/0 (defectos B76) en el segundo; control
  negativo: `setCountDownDuration:-5` por dispatch sobre el
  primero ⇒ se lee 0 por el clamp B76 con el modo intacto en 3 y
  el segundo sin tocar (0/0). Determinismo: dos regeneraciones
  seguidas dejan el árbol limpio y el mismo sha256. Servida en
  el 8773 (sigue vivo): `curl …/demos/uikit24.json` → `200 1368`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit24B77 -v ./maquina/
    === RUN   TestDemoUIKit24B77
        uikit24_demo_b77_test.go:89: uikit24-demo: ventana=0x4000 primero=0x4004 3/3600 segundo=0x4008 0/0 por la demo
        uikit24_demo_b77_test.go:106: uikit24-clamp: -5 leido como 0 en el primero con modo 3 intacto y segundo sin tocar
    --- PASS: TestDemoUIKit24B77 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit24.json
    200 1368
    $ sha256sum web/demos/uikit24.json
    c45d866a36698313b21c07fc2330f385e78e37dcf69591da8d5c0f186e7ce7cf  web/demos/uikit24.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.273s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B78 (2026-12-11, misma rama, sin push; commits `503b6d1`
  caracterización, `1d29016` modelo, `19a0b84` tests —este
  handoff va en el siguiente). API común
  `cancelsTouchesInView` sobre el registro compartido `panRecogDe`
  (como `enabled` B70 y `view` B72), sin camino paralelo:
  `setCancelsTouchesInView:` (bool r2, basura ≠0 ⇒ true como en
  B70) y `cancelsTouchesInView` (bool r0), flag por objeto.
  DEFECTO **true** tras alloc/initWithTarget: para todos los
  tipos (nace en `panRecogDe`; fijado por test en pan y tap,
  resto por construcción compartida declarada). Round-trip en
  ambos sentidos y sin contagio entre dos recognizers fijados
  por test.
  - LÍNEA BASE caracterizada ANTES de implementar
    (`TestCancelsTouchesLineaBaseB78`): durante un pan capturado
    la vista adjunta **no recibe ningún toque**: began/moved/
    ended despachan una vez al IMP del recognizer y nunca a los
    PCs de la vista genérica (0x7102/0x7101/0x7100). Con true la
    entrega es exactamente esa línea base
    (`TestCancelsTouchesTrueEsLineaBaseB78`); la suite B1–B77
    verde es la evidencia de no-regresión.
  - BLOQUEO de la semántica false (declarado, sin simular): con
    false el flag se guarda/leé y el tracking del pan sigue
    intacto (captura y despacha began/changed/ended, vuelve a
    `possible`; `enabled` B70 sigue mandando aparte), pero la
    vista adjunta **no** recibe touchesMoved/touchesEnded
    simultáneos porque la maquinaria impide una segunda entrega
    en la misma fase: evidencia —
    `maquina/dyld.go:3553` `iniciarEvento4` rechaza un segundo
    evento con uno activo salvo anidamiento por entorno
    (`IOS_TOUCH_NESTED`/`IOS_ACEL_NESTED`, `maquina/maquina.go:98`
    y ss.), y las fases del recognizer retornan tras despachar
    al IMP sin alcanzar la cadena normal de la vista
    (`maquina/dyld.go:4440` moved de pan; bloque ended en
    `maquina/dyld.go:4444`). Sí existe una cola de toques
    pendientes (`colaToques` FIFO de 16,
    `maquina/dyld.go:4052` `encolarToque`, drenada en
    `maquina/maquina.go:1082`), pero su ítem `toqueEnCola` solo
    lleva `x,y,sel` (`maquina/maquina.go:243`), sin vista destino
    ni bypass, y al drenar `panRecogActivo` sigue true, así que
    re-entraría al bloque del recognizer en vez de entregar a la
    vista: inútil para la doble entrega de false tal cual está.
    Realizar false exigiría extender esa cola (camino paralelo
    improvisado en el handler, prohibido por el punto 2 del
    encargo sin acotarla). SIGUIENTE VÍA concreta: EXTENDER
    `toqueEnCola` con destino/bypass acotado (vista destino +
    entrega directa a sus touches saltando el bloque del
    recognizer), armada solo con flag=false y solo para pan
    moved/ended, con su propia batería (robo de slot,
    pinch/dos dedos, scopes) antes de quitar el bloqueo; no
    crear una cola paralela nueva. Fijado contra pan; tap/long-press por
    construcción compartida declarada. Exclusión por objeto
    mayor, precedencia tras alerta, robo de slot y rutas de
    uno/dos dedos intactas (suite verde).
  - Nota de entorno: el disco estaba al 98 % (437M libres) y se
    liberó con `go clean -cache` sin borrar temporales ajenos.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestCancelsTouches' -v ./maquina/
    === RUN   TestCancelsTouchesLineaBaseB78
        cancelstouches_b78_test.go:40: cancels-base: began/moved/ended despachan solo al recognizer; la vista no recibe touches
    --- PASS: TestCancelsTouchesLineaBaseB78 (0.00s)
    === RUN   TestCancelsTouchesDefectoRoundTripB78
        cancelstouches_b78_test.go:94: cancels-defecto-roundtrip: defecto true en pan/tap, round-trip con basura y sin contagio
    --- PASS: TestCancelsTouchesDefectoRoundTripB78 (0.00s)
    === RUN   TestCancelsTouchesTrueEsLineaBaseB78
        cancelstouches_b78_test.go:123: cancels-true: entrega identica a la linea base caracterizada
    --- PASS: TestCancelsTouchesTrueEsLineaBaseB78 (0.00s)
    === RUN   TestCancelsTouchesFalseBloqueoB78
        cancelstouches_b78_test.go:167: cancels-false-bloqueo: flag y tracking intactos; ENTREGA A LA VISTA BLOQUEADA documentada (sin cola de eventos)
    --- PASS: TestCancelsTouchesFalseBloqueoB78 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.204s
    ok  \tnucleo/loader\t0.003s
    ```

- Resolución B79 del bloqueo B78 (2026-12-11, misma rama, sin
  push; commits `e33f9b8` modelo, `802a11b` tests —esta nota va
  en el siguiente). La entrada B78 queda como registro histórico
  del bloqueo; desde B79 la semántica `cancelsTouchesInView=false`
  SÍ entrega a la vista, por la vía registrada (corregida en la
  condición editorial): extender la cola EXISTENTE, sin crear
  una paralela ni tocar `IOS_TOUCH_NESTED`.
  - MECANISMO elegido (declarado): `toqueEnCola` extendido con
    `vista`+`bypass` (`maquina/maquina.go:243` zona; cero = ítem
    legado intacto). Solo un pan puro
    (`panPuroParaBypass`, `maquina/dyld.go:4103` zona: excluye
    tap/long-press/swipe/pinch/rotation/edge-pan/press) con flag
    false encola bypass en moved (`maquina/dyld.go:4498`) y en
    ended (`maquina/dyld.go:4602`), mismo límite FIFO 16 (si está
    llena se descarta, declarado). El drenado ocurre sin segundo
    evento concurrente: al terminar el evento del recognizer,
    `FinalizarEvento` llama a `drenarToqueBypass`
    (`maquina/maquina.go:810` scopes y `:866` normal;
    `maquina/dyld.go:4082`), que fija `colaBypassVista` one-shot
    y re-entra a `enviarToqueSelector` saltando los bloques de
    recognizer y scroll-pan (`bypassVista == 0` en
    `maquina/dyld.go:4409`, `:4504`, `:4791`, `:4797`) y siguiendo
    la cadena normal hasta la vista (0x7101 moved / 0x7100 ended
    observables). El drenado de `Paso` acepta también ítems
    bypass por la misma vía (respaldo si no hubo evento que
    cerrar). Invariante de un solo evento activo intacto: el
    recognizer termina antes de que la vista reciba la suya.
  - Semántica fijada por test: began NO entrega a la vista
    (alcance moved/ended); moved/ended llegan a la vista tras el
    IMP del recognizer, en orden, y el recognizer cierra a
    `possible` sin ended duplicado ni perdido; el flag false no
    deshabilita (`enabled` B70 aparte e intacto). Con true
    (defecto) la entrega es la línea base B78 caracterizada
    (tests B78 verdes). Sin captura con false (deshabilitado o
    punto fuera de la vista) la entrega normal a vistas sigue
    intacta (0x7102/0x7101, sin bypass encolado). Pinch con false
    no interactúa por construcción (`panPuroParaBypass` lo
    excluye): secuencia de dos dedos normal y cola vacía, fijado
    por test B79 además de la suite pinch/rotation B58/B60.
    Robo de slot (B45-condiciones), dos dedos, scopes/componentes
    anidados de eventos y resto de rutas: suite completa verde
    como evidencia.
  - Nota de entorno: el disco estaba al 99 % (344M libres) y se
    liberó con `go clean -cache` sin borrar temporales ajenos.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestCancelsTouches' -v ./maquina/
    === RUN   TestCancelsTouchesLineaBaseB78
        cancelstouches_b78_test.go:40: cancels-base: began/moved/ended despachan solo al recognizer; la vista no recibe touches
    --- PASS: TestCancelsTouchesLineaBaseB78 (0.00s)
    === RUN   TestCancelsTouchesDefectoRoundTripB78
        cancelstouches_b78_test.go:94: cancels-defecto-roundtrip: defecto true en pan/tap, round-trip con basura y sin contagio
    --- PASS: TestCancelsTouchesDefectoRoundTripB78 (0.00s)
    === RUN   TestCancelsTouchesTrueEsLineaBaseB78
        cancelstouches_b78_test.go:123: cancels-true: entrega identica a la linea base caracterizada
    --- PASS: TestCancelsTouchesTrueEsLineaBaseB78 (0.00s)
    === RUN   TestCancelsTouchesFalseDobleEntregaB79
        cancelstouches_b78_test.go:204: cancels-false-doble: recognizer y vista reciben moved/ended en orden secuencial
    --- PASS: TestCancelsTouchesFalseDobleEntregaB79 (0.00s)
    === RUN   TestCancelsTouchesFalseSinCapturaB79
        cancelstouches_b78_test.go:246: cancels-false-sincaptura: entrega normal intacta deshabilitado y fuera de la vista
    --- PASS: TestCancelsTouchesFalseSinCapturaB79 (0.00s)
    === RUN   TestCancelsTouchesFalsePinchNoInteractuaB79
        cancelstouches_b78_test.go:279: cancels-false-pinch: pinch con false despacha normal y no encola bypass
    --- PASS: TestCancelsTouchesFalsePinchNoInteractuaB79 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.337s
    ok  \tnucleo/loader\t0.005s
    ```

- Condición del crítico B79 (commits `6ad245e` modelo,
  `e9ea3f9` test —esta nota va en el siguiente): corrección de
  la afirmación de destino de la entrada B79. Vía (a) ejecutada:
  con bypass, el tail de entrega genérica impone la vista
  destino guardada en el ítem como receptora — IMP =
  `Metodos[claseDestino][selector]` y receptor =
  `bypassVista` (`maquina/dyld.go:4814`) — y la entrega directa
  salta la cadena de controles solapados (botón/switch/…; rama
  bypass antes de esa cadena, `maquina/dyld.go:4836` zona, con
  su fallback «sin handler en vista destino» si la destino no
  tiene IMP touches*). Sin segundo evento concurrente: el
  drenado secuencial de B79 se conserva (primero el IMP del
  recognizer, después el drenado al drenar en
  `FinalizarEvento`). La vía normal sin bypass no cambia
  (`receptorVista` = `VistaObjeto`, misma línea de
  `iniciarEvento`).
  - Test discriminante nuevo
    (`TestCancelsTouchesFalseDestinoAdjuntoB79`): pan adjunto a
    la vista A (clase `UIView`, IMPs propios 0x7201/0x7200) con
    `VistaObjeto` = otra vista B (`VistaPrueba`, 0x7101/0x7100)
    y un `UISwitch` solapado sobre el punto de ended. Tras cada
    IMP del recognizer, moved/ended van a A (0x7201/0x7200),
    nunca a B ni al switch (sin togglear); el pan despacha
    began/changed/ended y cierra a `possible` sin duplicar.
    Observable declarado: PCs de los IMPs touches* propios de
    cada vista en el arnés. Conservados intactos: true = línea
    base B78, pinch excluido, sin-captura sin bypass, `enabled`
    B70.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestCancelsTouches' -v ./maquina/
    === RUN   TestCancelsTouchesFalseDestinoAdjuntoB79
        cancelstouches_b78_test.go:357: cancels-false-destino: moved/ended van a la vista adjunta A (0x7201/0x7200), no a VistaObjeto ni al switch
    --- PASS: TestCancelsTouchesFalseDestinoAdjuntoB79 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.005s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.362s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B80 (2026-12-11, misma rama, sin push; commits
  `63789c8` escena 25 generador+JSON, `fccea29` corrección
  SaltoSVC del drenado, `ffe3407` test —este handoff va en el
  siguiente). Vigesimoquinta escena web ejecutable de la doble
  entrega `web/demos/uikit25.json` (bundle
  `demo.nucleo.uikit25`, NO registrada en `web/demos.js`: eso lo
  hará V con esta evidencia; ruta `demos/uikit25.json`, 1765 B,
  sha256 nuevo `d88b956e…20f35829`), generada por
  `cmd/genbin/uikit25.go` reutilizando el mini-ensamblador y los
  campos `clases`/`metodos` (escenas 1–24 y demás fixtures de
  genbin byte a byte intactos: mismos sha256 tras regenerar — en
  la misma corrida, `git status` limpio tras regenerar dos
  veces). Mapa: el ARM de la demo crea por `_objc_msgSend`
  (svc #7) la ventana clave visible y una vista PROPIA
  `VistaDemo` (20,20,280,280) con IMPs ARM reales de
  `touchesMoved:withEvent:`/`touchesEnded:withEvent:` en
  `metodos` bajo su clase (marcas «VISTA-MOVED»/«VISTA-ENDED»
  vía `_NSLog`); crea un `UIPanGestureRecognizer` con
  `initWithTarget:action:` (target = la ventana; acción
  `alMover:`, IMP que lee `translationInView:` vía svc #7 en el
  callback y marca «PAN»), lo adjunta a esa vista y fija
  `setCancelsTouchesInView:0` desde la propia demo — semántica
  exacta de B79 (solo pan puro, moved/ended, drenado secuencial
  a la vista destino). Test por la vía real
  (`TestDemoUIKit25B80`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque): (a) began+moved dentro de la vista + ended ⇒ el
  recognizer despacha began/changed/ended (translation leída
  dentro de su IMP: (0,0) → (40,20)) y la vista de la demo
  recibe moved/ended TRAS el IMP del recognizer — secuencia de
  marcas asertada `[PAN PAN VISTA-MOVED PAN VISTA-ENDED]`;
  began NO llega a la vista (alcance B79); (b) control en carga
  fresca con el flag a true por dispatch del test ⇒ la vista no
  recibe moved/ended y el pan despacha igual (línea base B78).
  - Corrección de runtime necesaria (declarada): en ejecución
    real por `Ejecutar`, el avance secuencial del `svc` del stub
    de retorno pisaba el PC del IMP de la vista fijado por el
    hook de drenado dentro de `FinalizarEvento` (la doble
    entrega no llegaba a ejecutar el IMP destino; evidencia:
    traza PC 0xFFE0↔0xFFE4 sin marca, corregida tras fijar
    `CPU.SaltoSVC` solo cuando `SvcEventoFin` llega desde el
    stub en ejecución del intérprete —
    `maquina/maquina.go:1824`; llamadas directas del arnés sin
    stub no se tocan). Tras la corrección la traza muestra el
    salto al IMP destino y la marca en orden.
  - Nota de entorno: el disco estaba al 100 % (174M libres) y
    se liberó con `go clean -cache` (295M tras ello) sin borrar
    temporales ajenos.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit25B80 -v ./maquina/
    === RUN   TestDemoUIKit25B80
        uikit25_demo_b80_test.go:141: uikit25-demo: ventana=0x4000 vista=0x4004 pan=0x4008 impPan=0x814C impMov=0x816C impEnd=0x817C cancels=false
        uikit25_demo_b80_test.go:195: uikit25-doble: PAN began/changed/ended y VISTA-MOVED/ENDED tras cada IMP, en orden
        uikit25_demo_b80_test.go:230: uikit25-control-true: sin entregas a la vista con flag true, pan intacto
    --- PASS: TestDemoUIKit25B80 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit25.json
    200 1765
    $ sha256sum web/demos/uikit25.json
    d88b956edbbe72ab867e18242dcae199d14a179f593c2f0a77a7cc4c20f35829  web/demos/uikit25.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.296s
    ok  \tnucleo/loader\t0.002s
    ```

- Condición del crítico B80 (commit `35894e7` producción —
  esta nota va en el siguiente): defecto confirmado en modo
  `IOS_EVENT_SCOPES=1` corregido en general. Causa: en scopes,
  `FinalizarEvento` fija `SaltoSVC=marco.pc` antes de drenar, la
  guarda `SaltoSVC==0` de fccea29 no se cumplía tras el drenado
  y el intérprete saltaba al marco viejo en vez del IMP destino.
  Corrección acotada a la misma ruta (`SvcEventoFin` desde el
  stub en el intérprete + drenado con evento nuevo): se captura
  `saltoPrevio` antes de finalizar y se cede el control cuando
  el destino (R15 tras finalizar+drenar) difiere de él
  (`maquina/maquina.go:1824` zona); sin tocar llamadas directas
  del arnés (fuera del stub no dispara) ni `IOS_TOUCH_NESTED`,
  sin segundo evento concurrente. Batería B78/B79/B80 entera en
  scopes: verde tras la corrección (antes solo fallaba
  `TestDemoUIKit25B80`; ningún otro fallo de la batería en ese
  modo, antes ni después).
  - Salidas literales — rojo en scopes ANTES de la corrección
    (HEAD `14924a1`, batería `TestCancelsTouches|TestDemoUIKit25B80`
    en scopes; los 7 tests B78/B79 PASS, solo esta falla):

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_EVENT_SCOPES=1 go test -count=1 -timeout 60s -run 'TestCancelsTouches|TestDemoUIKit25B80' -v ./maquina/
    === RUN   TestDemoUIKit25B80
        uikit25_demo_b80_test.go:141: uikit25-demo: ventana=0x4000 vista=0x4004 pan=0x4008 impPan=0x814C impMov=0x816C impEnd=0x817C cancels=false
        uikit25_demo_b80_test.go:174: el evento no retornó (sigue activo tras drenar)
    --- FAIL: TestDemoUIKit25B80 (0.00s)
    FAIL
    FAIL	nucleo/maquina	0.006s
    ```

  - Salida literal del rojo pre-fix en modo default, reproducido
    honestamente DESPUÉS de aplicar la corrección desactivando
    temporalmente la guarda (`if false && …`, captura y
    restauración inmediata; sin tocar ningún otro número):

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit25B80 -v ./maquina/
    === RUN   TestDemoUIKit25B80
        uikit25_demo_b80_test.go:141: uikit25-demo: ventana=0x4000 vista=0x4004 pan=0x4008 impPan=0x814C impMov=0x816C impEnd=0x817C cancels=false
        uikit25_demo_b80_test.go:176: marcas tras moved completo=["PAN" "PAN"], esperado [PAN PAN VISTA-MOVED] en orden
    --- FAIL: TestDemoUIKit25B80 (0.00s)
    FAIL
    FAIL	nucleo/maquina	0.003s
    ```

  - Verde tras la corrección (literal):

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M env IOS_EVENT_SCOPES=1 go test -count=1 -timeout 60s -run 'TestCancelsTouches|TestDemoUIKit25B80' -v ./maquina/
    === RUN   TestDemoUIKit25B80
        uikit25_demo_b80_test.go:141: uikit25-demo: ventana=0x4000 vista=0x4004 pan=0x4008 impPan=0x814C impMov=0x816C impEnd=0x817C cancels=false
        uikit25_demo_b80_test.go:195: uikit25-doble: PAN began/changed/ended y VISTA-MOVED/ENDED tras cada IMP, en orden
        uikit25_demo_b80_test.go:230: uikit25-control-true: sin entregas a la vista con flag true, pan intacto
    --- PASS: TestDemoUIKit25B80 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.007s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.251s
    ok  \tnucleo/loader\t0.002s
    ```
  - Nota de entorno: el disco estaba al 100 % (71M libres) y
    se liberó con `go clean -cache` sin borrar temporales
    ajenos.

- Entrega B81 (2026-12-11, misma rama, sin push; commits `e394680`
  modelo, `a38964f` tests —este handoff va en el siguiente).
  Modelo mínimo `UIStackView` sin camino paralelo, reutilizando
  vistas con frame (`initWithFrame:`/`setFrame:`), round-trip
  entero r2→r0 (como B66/B76) y el getter `frame` sret existente.
  Superficie EXACTA por `_objc_msgSend`:
  `setAxis:`/`axis`, `setSpacing:`/`spacing`,
  `addArrangedSubview:` (identidad en orden por test).
  - DEFECTOS DECLARADOS tras alloc/init: axis **0** (vertical),
    spacing **0**. El eje se guarda tal cual (layout horizontal
    solo si vale 1); spacing negativo clampea a 0 al fijar
    (declarado, fijado por test con −5). Round-trip discriminante
    en dos objetos (1/12 vs 0/7, sin contagio).
  - SEGUNDA ADJUNCIÓN DECLARADA: la misma vista dos veces al
    mismo stack se **ignora** (espejo recognizers B42; fijado por
    test: una sola arranged y frame completo de rect único).
  - LAYOUT (semántica ÚNICA declarada): reparto por franjas en
    orden recalculado al añadir arranged subviews y en los
    setters `setAxis:`/`setSpacing:`/`setFrame:` (e
    `initWithFrame:`) del stack. Vertical: ancho completo, alto =
    división entera de (alto − spacing×(n−1)) entre n desde
    rect.y, resto entero al último (espejo B68); horizontal
    análogo por anchura desde rect.x. Fijado por test con getter
    `frame` (dispatch sret): stack (0,0,300,320) spacing 10 →
    (0,0,300,100)/(0,110,300,100)/(0,220,300,100) exactos; al
    fijar spacing 0 recalcula 106/106/108 (resto al último) y al
    fijar frame alto 100 → 33/33/34; horizontal 93/93/94 en
    orden y retorno a vertical por setter. Sin arranged
    subviews: sin crash.
  - SPACING SIN ESPACIO (declarado): si
    spacing×(n−1) ≥ dimensión, los tamaños se clampean a **0**
    (las posiciones siguen avanzando por spacing); fijado por
    test (alto 100, spacing 60, n=3 → altos 0).
  - Pintado: las subviews se pintan por el camino compartido con
    sus frames nuevos (volcado de píxeles en las franjas
    superior/central verificado); sin frame del stack, rect cero
    declarado, layout sin crash y propiedades operativas.
  - FUERA DE ALCANCE DECLARADO (no modelado, no afirmado):
    distribution por contenido / distribution modes, alignment
    fino, constraints y auto-layout real.
  - Nota de entorno: el disco estaba al 100 % (1,7M libres) y
    se liberó con `go clean -cache` sin borrar temporales
    ajenos.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestStack' -v ./maquina/
    === RUN   TestStackDefectoRoundTripB81
        stackview_b81_test.go:127: stack-defecto-roundtrip: defecto axis 0/spacing 0 y round-trip por objeto sin contagio
    --- PASS: TestStackDefectoRoundTripB81 (0.00s)
    === RUN   TestStackFramesVerticalesB81
        stackview_b81_test.go:176: stack-vertical: tres subrects exactos y recálculo en spacing y frame
    --- PASS: TestStackFramesVerticalesB81 (0.00s)
    === RUN   TestStackHorizontalOrdenB81
        stackview_b81_test.go:205: stack-horizontal: reparto por anchura en orden y retorno a vertical por setter
    --- PASS: TestStackHorizontalOrdenB81 (0.00s)
    === RUN   TestStackDuplicadaYSinEspacioB81
        stackview_b81_test.go:248: stack-duplicada-clamp: duplicada ignorada, sin espacio tamaños a 0 y spacing negativo a 0
    --- PASS: TestStackDuplicadaYSinEspacioB81 (0.00s)
    === RUN   TestStackPintadoSinFrameB81
        stackview_b81_test.go:287: stack-pintado: franjas pintadas con frames nuevos; sin frame rect cero sin crash
    --- PASS: TestStackPintadoSinFrameB81 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.005s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.240s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B82 (2026-12-11, misma rama, sin push; commits `d791b1f`
  escena 26 generador+JSON, `a72e76e` test —este handoff va en el
  siguiente). Vigesimosexta escena web ejecutable con stack view
  `web/demos/uikit26.json` (bundle `demo.nucleo.uikit26`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit26.json`, 2071 B, sha256 nuevo
  `dc911d0b…33d2ec9`), generada por `cmd/genbin/uikit26.go`
  reutilizando el mini-ensamblador y el campo `clases` (escenas
  1–25 y demás fixtures de genbin byte a byte intactos: mismos
  sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y un
  `UIStackView` con frame (20,20,300,320); le fija `setAxis:0`
  (vertical) y `setSpacing:10` desde la propia demo; crea tres
  subvistas hermanas y las añade EN ORDEN con
  `addArrangedSubview:`; una cuarta vista se añade a la ventana
  con `addSubview:` pero NO como arranged (control). Sin IMPs ni
  marcas (declarado): la evidencia es el frame leído por getter
  sret de cada subvista real. Test por la vía real
  (`TestDemoUIKit26B82`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva`): axis/spacing leídos por
  getter = 0/10 fijados por la demo; frames exactos en orden de
  adjunción — (20,20,300,100), (20,130,300,100),
  (20,240,300,100) (spacing 10, sin resto); el control no
  añadido conserva intacto su frame (10,420,100,40) fijado por
  la demo, no tocado por el layout. Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo): `curl
  …/demos/uikit26.json` → `200 2071`.
  - Nota de entorno: el disco estaba al 100 % (9M libres) y se
    liberó con `go clean -cache` (139M tras ello) sin borrar
    temporales ajenos.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit26B82 -v ./maquina/
    === RUN   TestDemoUIKit26B82
        uikit26_demo_b82_test.go:97: uikit26-demo: ventana=0x4000 stack=0x4004 arranged=[16392 16396 16400] control=0x4014
        uikit26_demo_b82_test.go:113: uikit26-frames: tres subrects exactos en orden por getter frame; control intacto
    --- PASS: TestDemoUIKit26B82 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit26.json
    200 2071
    $ sha256sum web/demos/uikit26.json
    dc911d0b3e15500c5a5173ad6f50c95888a0d0f31ee1d283e4710effc33d2ec9  web/demos/uikit26.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.259s
    ok  \tnucleo/loader\t0.009s
    ```

- Entrega B83 (2026-12-11, misma rama, sin push; commits `e226da2`
  modelo, `26ef940` tests —este handoff va en el siguiente).
  Items laterales despachables en la `UINavigationBar` existente
  reutilizando `UIBarButtonItem` B68 (`initWithTitle:action:`,
  target = el propio item) y el patrón tracking-gated de la
  toolbar B68, sin camino paralelo ni clase duplicada. La barra
  ya tenía título/pintado y laterales `UIButton` B19 sobre el
  `UINavigationItem` (superficie distinta, intacta); B83 añade
  los selectores SOBRE LA BARRA, distinguidos por clase del
  receptor en el dispatcher existente:
  `setLeftBarButtonItem:`/`leftBarButtonItem` y
  `setRightBarButtonItem:`/`rightBarButtonItem` guardan la
  identidad del `UIBarButtonItem` en la vista de la barra
  (round-trip discriminante en ambos lados fijado por test; sin
  fijar —o desasignado con 0— el getter devuelve **0**
  declarado).
  - ZONAS DECLARADAS: slot fijo de `anchoSlotNav` (60 pt, el de
    B19) desde cada borde del rect efectivo de la barra —
    izquierda `rel < 60`, derecha `rel >= anchoRect-60`; el
    centro (zona del título) no captura. Bordes exactos fijados
    por test en barra de 320: rel 59 despacha izquierda, rel 60
    centro sin dispatch, rel 259 centro sin dispatch, rel 260
    despacha derecha.
  - GESTO: tracking-gated began→ended (espejo toolbar): began en
    zona lateral con item capturado (sin item en la zona no hay
    captura y el tap sigue su camino normal); moved se consume
    en la captura; ended despacha la acción UNA vez solo si cae
    en la MISMA zona capturada (ended fuera de zona no despacha,
    fijado por test). Item sin acción: captura sin dispatch
    (declarado y fijado). Sin items fijados: zonas sin captura
    ni dispatch.
  - PRECEDENCIA DECLARADA (orden de despacho existente): los
    items heredan el slot de la barra — la captura began va tras
    la toolbar y antes que el pan de scroll (tras
    alerta/recognizers/slider/stepper/segmentado/picker/
    page-control en la cadena existente), y el camino idle
    espejo va tras la toolbar. Fijado contra el centro/título
    por test (sin captura en el título).
  - PINTADO DECLARADO: el título del `UIBarButtonItem` NO se
    pinta en la nav bar (los laterales B19 `UIButton` sí pintan
    por su camino, superficie distinta e intacta); el título
    queda en el modelo (verificado) y el dispatch es la
    evidencia — no se afirma pintado del item.
  - Nota de entorno: el disco estaba al 100 % (decenas de MiB,
    llegó a 9M en B82) y se liberó con `go clean -cache` sin
    borrar temporales ajenos; una corrida intermedia falló por
    espacio en la caché de build y pasó tras liberarla.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestNavItems' -v ./maquina/
    === RUN   TestNavItemsRoundTripB83
        navbar_items_b83_test.go:130: navitems-roundtrip: identidad discriminante en ambos lados, 0 sin fijar
    --- PASS: TestNavItemsRoundTripB83 (0.00s)
    === RUN   TestNavItemsTapZonasBordesB83
        navbar_items_b83_test.go:166: navitems-zonas: izquierdo/derecho por slot de 60pt con bordes exactos fijados
    --- PASS: TestNavItemsTapZonasBordesB83 (0.00s)
    === RUN   TestNavItemsCentroSinCapturaB83
        navbar_items_b83_test.go:198: navitems-centro: sin captura en el título y misma zona exigida began/ended
    --- PASS: TestNavItemsCentroSinCapturaB83 (0.00s)
    === RUN   TestNavItemsSinAccionSinItemsB83
        navbar_items_b83_test.go:236: navitems-sinaccion-sinitems: zonas sin dispatch declarado y camino normal intacto
    --- PASS: TestNavItemsSinAccionSinItemsB83 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.005s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.325s
    ok  \tnucleo/loader\t0.002s
    ```

- Condiciones del crítico B83 (commit `ed9d327`, solo tests —
  esta nota va en el siguiente; sin cambio de modelo por no
  haber divergencia): (1) cruce literal a la zona OPUESTA en
  ambos sentidos fijado por test
  (`TestNavItemsCruceOpuestaB83`): began izquierda + ended
  derecha y began derecha + ended izquierda despachan NINGÚN
  item (ni el capturado ni el de destino), la captura queda
  limpia (activo/bar/item a cero) y un tercer toque se comporta
  como la línea base (centro sin captura; tap completo en zona
  vuelve a despachar, sin tracking residual). El predicado de
  misma zona ya lo bloqueaba; ahora queda falsado en la zona
  opuesta, no solo en el centro. (2) Barra bajo ancestro
  `UIScrollView` desplazado fijado por test
  (`TestNavItemsScrollDesplazadoB83`): scroll con
  `ContentOffsetX=40` y barra en coords de contenido (60,0,320,44)
  → rect efectivo (20,0,320,44) vía `transformadaScrollHit`; el
  tap en la zona izquierda EFECTIVA (x=50) despacha el item
  izquierdo y el tap en la coordenada absoluta que sin scroll
  sería izquierda pero efectiva es centro (x=90) no captura ni
  despacha. El slot ya derivaba del rect efectivo: sin
  divergencia, sin cambio de producción.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestNavItems' -v ./maquina/
    === RUN   TestNavItemsCruceOpuestaB83
        navbar_items_b83_test.go:294: navitems-cruce-opuesta: izq->der y der->izq sin dispatch, captura limpia y recuperación
    --- PASS: TestNavItemsCruceOpuestaB83 (0.00s)
    === RUN   TestNavItemsScrollDesplazadoB83
        navbar_items_b83_test.go:356: navitems-scroll: el slot deriva del rect efectivo (offset x=40), no del absoluto
    --- PASS: TestNavItemsScrollDesplazadoB83 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.006s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.357s
    ok  \tnucleo/loader\t0.004s
    ```

- Entrega B84 (2026-12-11, misma rama, sin push; commits `13aa7d8`
  escena 27 generador+JSON, `194b64f` test —este handoff va en el
  siguiente). Vigesimoséptima escena web ejecutable con items
  laterales de nav bar `web/demos/uikit27.json` (bundle
  `demo.nucleo.uikit27`, NO registrada en `web/demos.js`: eso lo
  hará V con esta evidencia; ruta `demos/uikit27.json`, 1822 B,
  sha256 nuevo `4ae6bc2c…fcb48c`), generada por
  `cmd/genbin/uikit27.go` reutilizando el mini-ensamblador y los
  campos `clases`/`metodos` (escenas 1–26 y demás fixtures de
  genbin byte a byte intactos: mismos sha256 tras regenerar — en
  la misma corrida, `git status` limpio tras regenerar dos
  veces). Mapa: el ARM de la demo crea por `_objc_msgSend`
  (svc #7) la ventana clave visible y una `UINavigationBar`
  (20,20,320,44); crea DOS `UIBarButtonItem` con
  `initWithTitle:action:` (target = el propio item, B68;
  acciones `izq:`/`der:` con IMPs ARM reales que marcan
  «IZQ»/«DER» vía `_NSLog` en `metodos` bajo su clase; títulos y
  acciones como constantes NSString patrón uikit.go) y los fija
  desde la propia demo con `setLeftBarButtonItem:` /
  `setRightBarButtonItem:` — semántica exacta de B83 (slots de
  60 pt desde cada borde del rect efectivo; en esta escena sin
  scroll ancestro: izquierda x∈[20,80), derecha x∈[280,340],
  centro/título entre medias). Test por la vía real
  (`TestDemoUIKit27B84`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque): identidad por getters sobre la barra y
  títulos/acciones del modelo; (a) tap completo (began+ended,
  y=42) en x=30 ⇒ solo «IZQ», x=310 ⇒ solo «DER» (acumulado en
  orden); (b) controles: tap en centro x=180 ⇒ ninguna marca
  nueva; ended cruzado (began izquierda x=30, ended derecha
  x=310) ⇒ sin dispatch y captura limpia. Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo): `curl
  …/demos/uikit27.json` → `200 1822`.
  - Nota de entorno: el disco estaba al 100 % (52M libres; una
    compilación del test falló por espacio en la caché de
    build) y se liberó con `go clean -cache` sin borrar
    temporales ajenos.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit27B84 -v ./maquina/
    === RUN   TestDemoUIKit27B84
        uikit27_demo_b84_test.go:100: uikit27-demo: ventana=0x4000 barra=0x4004 izq=0x4008@0x818C der=0x400C@0x819C
        uikit27_demo_b84_test.go:139: uikit27-taps: IZQ/DER solo en sus zonas; centro y cruce sin dispatch
    --- PASS: TestDemoUIKit27B84 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit27.json
    200 1822
    $ sha256sum web/demos/uikit27.json
    4ae6bc2c93f798076851b26f0690f44315651721f06eed437a782c1346fcb48c  web/demos/uikit27.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.381s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B85 (2026-12-11, misma rama, sin push; commits `2d0fef9`
  modelo, `592b7e2` padre de la barra propia, `21311a9` tests
  —este handoff va en el siguiente). Caracterización previa:
  NO existía superficie `UITabBarController` (grep vacío en
  `maquina/`); la `UITabBar` B21 ya despacha taps por segmento
  en ended (tras Boton, antes que Switch; selecciona el item y
  avisa al delegate) y pinta el segmento seleccionado con su
  color derivado. Modelo mínimo sin camino paralelo ni clase
  duplicada, espejo de `NavPilas` B24: el estado vive en el
  objeto controller (`TabCtrls`), no en la vista.
  - ASOCIACIÓN controller↔tab bar DECLARADA: el controller
    posee/crea su tab bar perezosamente en el primer
    `setViewControllers:` (rect fijo (0,436,320,44), un
    `UITabBarItem` sintético por VC, colgando de la ventana
    visible si existe) y la reconstruye al cambiar la lista;
    `setItems:` manual sobre esa barra no se modela como
    asociación (fuera de alcance declarado).
  - Despacho real: `setViewControllers:`/`viewControllers` con
    identidad del `NSArray` creado por la app y contenido en
    orden (dos listas en dos controllers sin confusión por
    test; sin fijar, getter **0** declarado; NSArray
    desconocido = lista vacía conservando identidad).
    `setSelectedIndex:`/`selectedIndex` entero r2→r0 con
    DEFECTO **0** tras alloc/init y **clamp [0,n−1]** fijado
    por test (99→2 y −5→0 con 3 VCs; con 0 VCs se lee 0
    declarado sin crash en ningún orden; al reducir la lista,
    el índice se clampea al nuevo último).
  - GESTO: el tap (began+ended) en el segmento i de la tab bar
    ASOCIADA fija `selectedIndex=i` por el camino B21 existente
    (ended hit-test en el tail; precedencia heredada Boton >
    TabBar > resto, sin captura began propia nueva —los items
    del controller no añaden slot). Solo muta si cambia: re-tap
    en el ya seleccionado deja el mismo índice (sin cambio
    observable, declarado y fijado). Dos controllers con barras
    propias solapadas: gana la de mayor objeto (orden
    descendente de candidatos existente) y el otro índice no se
    contamina (fijado por test). Sin `viewControllers` fijados
    no hay tab bar propia y el tap no muta ningún índice
    (declarado y fijado).
  - PINTADO: el segmento seleccionado se distingue por píxeles
    en el camino compartido de la tab bar (centro del segmento
    seleccionado = color derivado del item; no seleccionado =
    fondo de barra), fijado por test tras `setSelectedIndex:`.
  - Nota de entorno: el disco estaba al 100 % (81M libres) y
    se liberó con `go clean -cache` sin borrar temporales
    ajenos.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTabCtrl' -v ./maquina/
    === RUN   TestTabCtrlRoundTripB85
        tabbarcontroller_b85_test.go:113: tabctrl-roundtrip: identidad y contenido discriminantes en dos controllers; 0 sin fijar
    --- PASS: TestTabCtrlRoundTripB85 (0.00s)
    === RUN   TestTabCtrlClampB85
        tabbarcontroller_b85_test.go:157: tabctrl-clamp: extremos arriba/abajo, 0 VCs lee 0 y reducción clampea
    --- PASS: TestTabCtrlClampB85 (0.00s)
    === RUN   TestTabCtrlTapSegmentosB85
        tabbarcontroller_b85_test.go:226: tabctrl-tap: segmento fija índice, re-tap sin cambio y barras independientes
    --- PASS: TestTabCtrlTapSegmentosB85 (0.00s)
    === RUN   TestTabCtrlSinVCsSinMutacionYPintadoB85
        tabbarcontroller_b85_test.go:262: tabctrl-sinvc-pintado: sin VCs sin mutación y selección distinguible por píxeles
    --- PASS: TestTabCtrlSinVCsSinMutacionYPintadoB85 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.274s
    ok  \tnucleo/loader\t0.003s
    ```

- Condición del crítico B85 (commits `41a5ad1` producción,
  `e5504bc` test —esta nota va en el siguiente): la tab bar
  propia ya no queda con el `Padre` de su creación. Al
  reconstruir por cambio de lista, `reconstruirTabBarDeCtrl`
  recuelga la barra de la ventana visible ACTUAL (0 si aún no
  hay ventana: sin padre declarado, sin crash; sin append a
  `Subvistas`, el pintor pinta huérfanas al final sin tocarlo).
  Test sin ventana pre-fijada por el arnés
  (`TestTabCtrlPadreTrasReconstruirB85`, dispatch real en ambos
  órdenes): (A) VCs fijados sin ventana (Padre 0) → ventana
  creada/`makeKeyAndVisible` por dispatch → cambio de lista
  (reconstrucción): Padre = ventana actual y el segmento
  seleccionado se distingue por píxeles en (0,436,320,44);
  (B) ventana primero → VCs después: Padre = ventana desde la
  creación y selección por píxeles. Declarado: la snapshot por
  sí sola no distingue «pintado por huérfana» de «por colgar de
  ventana» (el pintor pinta huérfanas al final); el discriminante
  del cuelgue es el `Padre` por estado tras la reconstrucción,
  fijado en ambos órdenes. Intactos: B21 sin controller,
  round-trip/clamp B85, solape por objeto mayor, sin-VCs sin
  mutación.
  - Nota de entorno: el disco estaba al 100 % (5,4M libres) y
    se liberó con `go clean -cache` sin borrar temporales
    ajenos.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTabCtrl' -v ./maquina/
    === RUN   TestTabCtrlPadreTrasReconstruirB85
        tabbarcontroller_b85_test.go:377: tabctrl-padre: cuelga de la ventana actual en ambos órdenes; selección por píxeles
    --- PASS: TestTabCtrlPadreTrasReconstruirB85 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.006s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.312s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B86 (2026-12-11, misma rama, sin push; commits `c3af16a`
  escena 28 generador+JSON, `22bc36f` test —este handoff va en
  el siguiente). Vigesimoctava escena web ejecutable con tab bar
  controller `web/demos/uikit28.json` (bundle
  `demo.nucleo.uikit28`, NO registrada en `web/demos.js`: eso lo
  hará V con esta evidencia; ruta `demos/uikit28.json`, 1239 B,
  sha256 nuevo `23d0ed8f…13e818`), generada por
  `cmd/genbin/uikit28.go` reutilizando el mini-ensamblador y el
  campo `clases` (escenas 1–27 y demás fixtures de genbin byte a
  byte intactos: mismos sha256 tras regenerar — en la misma
  corrida, `git status` limpio tras regenerar dos veces). Mapa:
  el ARM de la demo crea por `_objc_msgSend` (svc #7), en este
  orden, la ventana clave visible, un `UITabBarController` y dos
  `UIViewController`; fija los VCs desde la propia demo con
  `setViewControllers:` sobre un `NSArray` creado con
  `arrayWithObjects:` y selecciona inicialmente el índice 1 con
  `setSelectedIndex:` — semántica exacta de B85 (tab bar propia
  perezosa en el primer `setViewControllers:`, rect fijo
  (0,436,320,44), colgando de la ventana visible ya creada;
  segmentos de 160 pt: 0 en x∈[0,160), 1 en x∈[160,320)). Sin
  IMPs ni marcas (declarado): la evidencia es `viewControllers`/
  `selectedIndex` por getters y el cambio por tap. Test por la
  vía real (`TestDemoUIKit28B86`: loader JSON → `Ejecutar`, sin
  montar HLE a mano ni fijar `UIActiva`): identidad/contenido
  del NSArray y 2 VCs en orden, índice inicial 1; tap completo
  (began+ended) en el segmento del otro índice (centro x=80,
  y=458) ⇒ `selectedIndex` cambia solo a 0; re-tap en el ya
  seleccionado ⇒ sin cambio observable. Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo): `curl
  …/demos/uikit28.json` → `200 1239`.
  - Nota de entorno y GATE (declarado sin disimular): el disco
    estaba al 100 % (23M→65M libres tras `go clean -cache`, que
    se aplicó varias veces sin borrar temporales ajenos). El
    gate EXACTO prescrito se intentó dos veces tras limpiar y
    no pudo completarse por infraestructura: la compilación
    agota los ~65M libres en la caché de build/vet («No space
    left on device» al escribir la salida). Con `-vet=off` la
    suite completa sí corre: únicos fallos, dos tests de
    sandbox que ocupan 100 huecos de respaldo con 7 B cada uno
    (`TestSandboxRespaldoAgotadoNoSobrescribe` y
    `TestSandboxReintentaRespaldoAlLiberarHueco`,
    `sandbox_b3_test.go:117-125` y `:189-197`) y solo fallan —
    en el `WriteFile` de su setup «ocupar respaldo»— si el disco
    YA está al 100 %, reproducidos en cada intento y ajenos a
    B86, que no toca sandbox; saltándolos,
    ambos paquetes en verde. El gate exacto en destino lo
    ejecuta el orquestador.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -vet=off -count=1 -timeout 60s -run TestDemoUIKit28B86 -v ./maquina/
    === RUN   TestDemoUIKit28B86
        uikit28_demo_b86_test.go:98: uikit28-demo: ventana=0x4000 ctrl=0x4004 array=0x4010 vcs=[16392 16396] indice=1
        uikit28_demo_b86_test.go:116: uikit28-taps: segmento 0 fija índice 0 y el re-tap no cambia nada
    --- PASS: TestDemoUIKit28B86 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit28.json
    200 1239
    $ sha256sum web/demos/uikit28.json
    23d0ed8f9c188380d1c2ad6ad574879ecea015151703cb2d002e02c14c13e818  web/demos/uikit28.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -vet=off -count=1 -p 1 -skip 'TestSandboxRespaldoAgotadoNoSobrescribe|TestSandboxReintentaRespaldoAlLiberarHueco' ./maquina ./loader
    ok  \tnucleo/maquina\t0.259s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B87 (2026-12-11, misma rama, sin push; commits `ccd41cb`
  caracterización, `ac50c7f` modelo, `4e8fd3c` tests —este
  handoff va en el siguiente). La doble entrega de
  `cancelsTouchesInView=false` (B79) se extiende al
  `UITapGestureRecognizer` reutilizando la MISMA cola/drenado
  B79 (`toqueEnCola` extendido + `FinalizarEvento`/`Paso`), sin
  camino paralelo ni segundo evento concurrente.
  - CARACTERIZACIÓN previa de la línea base (commit propio,
    antes de tocar producción,
    `TestTapCancelsLineaBaseB87`): con el defecto true, el tap
    capturado no entrega NADA a la vista — began captura sin
    dispatch (sin touchesBegan), moved dentro de tolerancia
    tampoco llega ni despacha, y solo el ended limpio despacha
    `recognized` UNA vez (sin touchesEnded). Ese es el contrato
    de true.
  - ALCANCE DECLARADO con false: predicado acotado = la rama
    `EsTap` (tap puro por construcción) con flag=false y toque
    dentro de tolerancia B45: moved encola bypass a la vista
    adjunta (`touchesMoved:withEvent:`) y ended limpio encola
    `touchesEnded:withEvent:` tras despachar `recognized` una
    vez. **began NO entrega** (igual que el pan B79: alcance
    moved/ended declarado, no began). Moved/ended fuera de
    tolerancia cancelan el tap sin bypass (línea base). El
    drenado es el de B79: en moved el tap no abre evento propio,
    así que el bypass se drena en el siguiente límite de `Paso`
    sin evento activo; en ended se drena al cerrar el evento
    del `recognized` en `FinalizarEvento` — siempre secuencial,
    nunca concurrente, destino = vista adjunta (condición B79).
  - Con true (defecto o fijado por setter) la entrega es
    idéntica a la línea base caracterizada (test explícito).
    Sin captura con false (deshabilitado B70 o fuera de la
    vista) la entrega normal sigue intacta y sin bypass
    fantasma (fijado por test). Long-press/swipe/pinch/
    rotation/edge-pan/press NO cambian (fuera de alcance
    declarado; el pinch ya quedó excluido en B79). Exclusión
    por objeto mayor y robo de slot B45-condiciones intactos
    (suite completa verde como evidencia).
  - Nota de entorno: el disco estuvo al 100 % en rondas
    previas; en esta tarea había ~1,3G libres y no hizo falta
    liberar caché.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTapCancels' -v ./maquina/
    === RUN   TestTapCancelsLineaBaseB87
        tap_cancels_b87_test.go:47: tap-cancels-base: la vista no recibe touches; solo recognized al ended limpio
    --- PASS: TestTapCancelsLineaBaseB87 (0.00s)
    === RUN   TestTapCancelsFalseDobleEntregaB87
        tap_cancels_b87_test.go:115: tap-cancels-false: vista recibe moved/ended tras el recognizer; recognized una vez
    --- PASS: TestTapCancelsFalseDobleEntregaB87 (0.00s)
    === RUN   TestTapCancelsTrueEsBaseB87
        tap_cancels_b87_test.go:141: tap-cancels-true: entrega idéntica a la línea base caracterizada
    --- PASS: TestTapCancelsTrueEsBaseB87 (0.00s)
    === RUN   TestTapCancelsFalseSinCapturaB87
        tap_cancels_b87_test.go:179: tap-cancels-sincaptura: entrega normal intacta deshabilitado y fuera de la vista
    --- PASS: TestTapCancelsFalseSinCapturaB87 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.254s
    ok  \tnucleo/loader\t0.002s
    ```

- Condiciones del crítico B87 (commit `70dc458`, solo tests —
  esta nota va en el siguiente; sin divergencia, sin cambio de
  producción): (1) destino en ENDED asertado en el caso de
  doble entrega con false — la cola de ended lleva
  `vista == vistaObj` (la vista adjunta real del fixture),
  espejo de la aserción que ya existía en moved; el ítem de
  ended sí lleva destino por construcción (se encola con
  `recog.Vista` en la rama EsTap). (2) Caso dedicado
  false+FUERA DE TOLERANCIA
  (`TestTapCancelsFalseFueraToleranciaB87`): moved a dx=30
  (tolerancia 10) cancela el tap — sin `recognized`, sin bypass
  encolado en ese moved ni en el ended siguiente (que ya cae
  por la cadena normal 0x7100 sin bypass), estado de vuelta a
  `possible`; y ended directo fuera de tolerancia tampoco
  reconoce ni encola, estado `possible`. Intactos: true =
  línea base, sin-captura con false, exclusiones y robo de
  slot B87/B45.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTapCancels' -v ./maquina/
    === RUN   TestTapCancelsFalseFueraToleranciaB87
        tap_cancels_b87_test.go:246: tap-cancels-fuera-tolerancia: cancelación sin recognized ni bypass en ambos caminos
    --- PASS: TestTapCancelsFalseFueraToleranciaB87 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.315s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B88 (2026-12-11, misma rama, sin push; commits `4caed74`
  escena 29 generador+JSON, `968e30a` despertar del bypass,
  `5f0c15f` test —este handoff va en el siguiente). Vigesimonovena
  escena web ejecutable de la doble entrega del tap
  `web/demos/uikit29.json` (bundle `demo.nucleo.uikit29`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit29.json`, 1695 B, sha256 nuevo
  `2c9cbfb6…d58b76`), generada por `cmd/genbin/uikit29.go`
  reutilizando el mini-ensamblador y los campos
  `clases`/`metodos` con el patrón de la escena B80 (escenas
  1–28 y demás fixtures de genbin byte a byte intactos: mismos
  sha256 tras regenerar — en la misma corrida, `git status`
  limpio tras regenerar dos veces). Mapa: el ARM de la demo crea
  por `_objc_msgSend` (svc #7) la ventana clave visible y una
  vista propia `VistaDemo` (20,20,280,280) con IMPs ARM reales de
  `touchesMoved:withEvent:`/`touchesEnded:withEvent:` en
  `metodos` bajo su clase (marcas «VISTA-MOVED»/«VISTA-ENDED»
  vía `_NSLog`); crea un `UITapGestureRecognizer` con
  `initWithTarget:action:` (target = la ventana; acción
  `alTocar:` con IMP que marca «TAP»), lo adjunta a esa vista y
  fija `setCancelsTouchesInView:0` desde la propia demo —
  semántica exacta de B87 (tap puro, alcance moved/ended;
  began no entrega a la vista). Test por la vía real
  (`TestDemoUIKit29B88`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque): secuencia exacta asertada en (a) began dentro de la
  vista + moved dentro de tolerancia (123,142) + ended ⇒
  `[VISTA-MOVED TAP VISTA-ENDED]` (el moved de la vista llega
  por el drenado sin evento del recognizer en curso; TAP una
  sola vez al reconocer; VISTA-ENDED tras su IMP); (b) control
  en carga fresca con el flag a true por dispatch del test ⇒
  solo «TAP», la vista no recibe nada. Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo): `curl
  …/demos/uikit29.json` → `200 1695`.
  - Corrección de runtime necesaria (declarada): en la demo
    cargada vía `Ejecutar`, el moved del tap no abre evento del
    recognizer y la máquina queda `terminada` tras el SVC0 de
    carga, así que el drenado de `Paso` del bypass B87 nunca
    disparaba. `AtenderFlujoEventos` ahora drena también un
    bypass pendiente sin evento activo
    (`maquina/maquina.go:1191` zona) antes de los eventos de
    ciclo de vida: mismo drenado secuencial B79, sin concurrencia
    ni camino paralelo; las baterías B78/B79/B87 siguen verdes.
  - ROJO literal reproducido honestamente (condición del
    crítico B88): desactivando TEMPORALMENTE solo la guarda de
    drenado en `AtenderFlujoEventos` (condición a `false &&
    …`, sin tocar nada más), restaurada inmediatamente después
    (`git diff maquina/maquina.go` vacío contra el HEAD
    corregido `4f9633c`):

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDemoUIKit29B88' -v ./maquina/
    === RUN   TestDemoUIKit29B88
        uikit29_demo_b88_test.go:93: uikit29-demo: ventana=0x4000 vista=0x4004 tap=0x4008 impTap=0x814C impMov=0x815C impEnd=0x816C cancels=false
        uikit29_demo_b88_test.go:121: tras moved: PC=0x8148, esperado el IMP touchesMoved de la vista 0x815C
    --- FAIL: TestDemoUIKit29B88 (0.00s)
    FAIL
    FAIL	nucleo/maquina	0.003s
    ```
  - VERDE literal con la corrección (HEAD restaurado, mismo
    comando focal y gate completo):

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDemoUIKit29B88' -v ./maquina/
    === RUN   TestDemoUIKit29B88
        uikit29_demo_b88_test.go:93: uikit29-demo: ventana=0x4000 vista=0x4004 tap=0x4008 impTap=0x814C impMov=0x815C impEnd=0x816C cancels=false
        uikit29_demo_b88_test.go:160: uikit29-doble: VISTA-MOVED/TAP/VISTA-ENDED en orden secuencial
        uikit29_demo_b88_test.go:186: uikit29-control-true: solo TAP con flag true, la vista no recibe nada
    --- PASS: TestDemoUIKit29B88 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.611s
    ok  \tnucleo/loader\t0.002s
    ```
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit29B88 -v ./maquina/
    === RUN   TestDemoUIKit29B88
        uikit29_demo_b88_test.go:93: uikit29-demo: ventana=0x4000 vista=0x4004 tap=0x4008 impTap=0x814C impMov=0x815C impEnd=0x816C cancels=false
        uikit29_demo_b88_test.go:160: uikit29-doble: VISTA-MOVED/TAP/VISTA-ENDED en orden secuencial
        uikit29_demo_b88_test.go:186: uikit29-control-true: solo TAP con flag true, la vista no recibe nada
    --- PASS: TestDemoUIKit29B88 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit29.json
    200 1695
    $ sha256sum web/demos/uikit29.json
    2c9cbfb6c2d7c323231084b2a54416d27fc5a59c38e7df5db0274ad066d58b76  web/demos/uikit29.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.179s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B89 (2026-12-11, misma rama, sin push; commits `0a6d66b`
  modelo, `b323c49` tests —este handoff va en el siguiente).
  Flag `enabled` de `UIBarButtonItem` sobre la superficie B68
  existente (`initWithTitle:action:`, target = el propio item),
  reutilizando los despachos ya fijados de toolbar (B68) y nav
  bar (B83) sin camino paralelo:
  `setEnabled:` (bool r2, ≠0 habilita como B70, basura incluida)
  e `isEnabled` (bool 0/1 en r0), distinguidos por clase del
  receptor en el caso existente de recognizers (B70 intacto para
  gestos). DEFECTO **TRUE** observable tras
  alloc/`initWithTitle:action:` para todo item (el `ItemBarra`
  nace perezoso en el primer acceso vía `itemBarraDeReceptor`
  —getter/init/setItems—, no en `alloc`, que no lo crea;
  observablemente equivalente por API); flag por objeto sin
  contagio entre dos items (fijado por test, incluido getter
  tras alloc a secas).
  - SEMÁNTICA EN AMBAS SUPERFICIES (fijada por test en cada
    una): un item deshabilitado no captura el began de su
    segmento/zona ni despacha su acción — toolbar: el candidato
    salta el segmento deshabilitado y el tap sigue la cadena
    normal (vista genérica 0x7100 observable); nav bar: la zona
    deshabilitada no captura (sin tracking) y el tap sigue su
    camino normal. El vecino habilitado NO se bloquea (fijado
    en toolbar: segmento 0 despacha con el 1 deshabilitado; y en
    nav: la derecha despacha con la izquierda deshabilitada).
    Rehabilitar con `setEnabled:1` restaura captura+dispatch
    completos con el IMP capturado en ambas superficies.
    Guardas también en los aplicar (ended sin dispatch si el
    item quedó deshabilitado). Precedencia intacta: toolbar
    tras page control (B68), nav items heredan el slot de la
    barra (B83).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor no distingue habilitado de deshabilitado y no se
    inventa ningún gris); el dispatch es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestBarItemEnabled' -v ./maquina/
    === RUN   TestBarItemEnabledRoundTripB89
        baritem_enabled_b89_test.go:44: baritem-enabled-roundtrip: defecto true, round-trip con basura y sin contagio
    --- PASS: TestBarItemEnabledRoundTripB89 (0.00s)
    === RUN   TestBarItemEnabledToolbarB89
        baritem_enabled_b89_test.go:89: baritem-enabled-toolbar: deshabilitado sin captura ni dispatch; vecino y rehabilitado intactos
    --- PASS: TestBarItemEnabledToolbarB89 (0.00s)
    === RUN   TestBarItemEnabledNavB89
        baritem_enabled_b89_test.go:129: baritem-enabled-nav: deshabilitado sin captura ni dispatch; vecino y rehabilitado intactos
    --- PASS: TestBarItemEnabledNavB89 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.343s
    ok  \tnucleo/loader\t0.003s
    ```

- Condiciones del crítico B89 (commit `31b447c`, solo tests —
  esta nota va en el siguiente; sin divergencia, sin cambio de
  producción): (1) nav DERECHA deshabilitada fijada por test
  (`TestBarItemEnabledNavDerechaCentroB89`): zona derecha a 0
  sin captura ni dispatch, izquierdo habilitado despacha igual
  como vecino, y centro con la derecha a 0 sigue sin captura
  ni dispatch (el centro con la izquierda a 0 quedó en B83).
  (2) Disable A MITAD de gesto en AMBAS superficies fijado por
  test (`TestBarItemEnabledMitadDeGestoB89`): began con el item
  habilitado (captura real observable) → `setEnabled:0` por
  dispatch → ended SIN dispatch de la acción ni en toolbar ni
  en nav (las guardas en aplicar ya lo cubrían; ahora con
  cobertura), tracking limpio tras el ended, tap posterior
  completo tampoco despacha hasta rehabilitar (que restaura
  captura+dispatch en ambas). (3) Frase del defecto corregida
  arriba a la mecánica exacta (perezoso en el primer acceso,
  no en `alloc`).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestBarItemEnabled' -v ./maquina/
    === RUN   TestBarItemEnabledNavDerechaCentroB89
        baritem_enabled_b89_test.go:171: baritem-enabled-nav-der-centro: derecha a 0 sin dispatch, izquierdo intacto y centro limpio
    --- PASS: TestBarItemEnabledNavDerechaCentroB89 (0.00s)
    === RUN   TestBarItemEnabledMitadDeGestoB89
        baritem_enabled_b89_test.go:245: baritem-enabled-mitad: disable a mitad sin dispatch en ambas superficies; rehabilitar restaura
    --- PASS: TestBarItemEnabledMitadDeGestoB89 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    ```

- Entrega B90 (2026-12-11, misma rama, sin push; commits `934f956`
  escena 30 generador+JSON, `b8d99f3` test —este handoff va en el
  siguiente). Trigésima escena web ejecutable con un item
  deshabilitado `web/demos/uikit30.json` (bundle
  `demo.nucleo.uikit30`, NO registrada en `web/demos.js`: eso lo
  hará V con esta evidencia; ruta `demos/uikit30.json`, 1921 B,
  sha256 nuevo `25d61dd8…91e0c64c`), generada por
  `cmd/genbin/uikit30.go` reutilizando el mini-ensamblador y los
  campos `clases`/`metodos` (escenas 1–29 y demás fixtures de
  genbin byte a byte intactos: mismos sha256 tras regenerar — en
  la misma corrida, `git status` limpio tras regenerar dos
  veces). Superficie elegida: **toolbar** B68/B89 (la nav bar
  B83 queda cubierta por sus tests B89). Mapa: el ARM de la demo
  crea por `_objc_msgSend` (svc #7) la ventana clave visible y
  una `UIToolbar` (20,20,290,40); crea DOS `UIBarButtonItem` con
  `initWithTitle:action:` (target = el propio item; IMPs ARM
  reales en `metodos` bajo su clase que leen `title` en el
  callback y marcan «UNO»/«DOS» vía `_NSLog`, patrón B69), los
  fija con `setItems:` sobre un `NSArray` creado por la demo
  (`arrayWithObjects:`) y DESHABILITA el primero con
  `setEnabled:0` desde la propia demo — semántica exacta de B89.
  Segmentos de 145 pt desde x=20: deshabilitado x∈[20,165),
  habilitado x∈[165,310]. Test por la vía real
  (`TestDemoUIKit30B90`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque): `isEnabled` por getter svc #7 de ambos objetos reales
  = false (fijado por la demo) / true (defecto); (a) tap
  completo en el segmento deshabilitado (centro x=92, y=40) ⇒
  sin captura began ni marca de su IMP, con la cadena normal
  observable (`ToquesEntregados` crece); (b) tap en el segmento
  habilitado (x=237) ⇒ su marca «DOS», exactamente una vez.
  Determinismo: dos regeneraciones seguidas dejan el árbol
  limpio y el mismo sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit30.json` → `200 1921`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit30B90 -v ./maquina/
    === RUN   TestDemoUIKit30B90
        uikit30_demo_b90_test.go:95: uikit30-demo: ventana=0x4000 toolbar=0x4004 items=[16392 16396] uno@0x81B4 off dos@0x81D4 on
        uikit30_demo_b90_test.go:154: uikit30-taps: deshabilitado sin captura ni marca; habilitado DOS una vez
    --- PASS: TestDemoUIKit30B90 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit30.json
    200 1921
    $ sha256sum web/demos/uikit30.json
    25d61dd8d63915b887ea158dcf362ce9b78f819487056ebf94f411e911e0c64c  web/demos/uikit30.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.287s
    ok  \tnucleo/loader\t0.002s
    ```

- Condición del crítico B90 (commit `4d89010`, solo test —
  esta nota va en el siguiente; sin cambio de producción ni de
  generador por no haber divergencia): el tap del item
  HABILITADO ahora aserta el VALOR del getter `title` dentro de
  su IMP (patrón B69): al entrar en el IMP se avanza instrucción
  a instrucción hasta IMP+0x10 (justo tras el svc #7 del getter,
  layout mov r0,r2 + movw/movt r1 + svc #7), se lee R0 ahí y se
  asevera que es la identidad del NSString «Dos» real del item
  de la demo (`TituloPtr` del modelo) y su contenido «Dos» vía
  `hleTextoNSString`, y SOLO entonces se drena hasta la marca
  «DOS» exactamente una vez. Si se borrara el svc #7 del title
  del generador, la aserción de R0 caería (el comentario de
  `uikit30.go` «el test lo lee en ese instante» es ahora
  literalmente cierto). Resto de la escena intacto.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit30B90 -v ./maquina/
    === RUN   TestDemoUIKit30B90
        uikit30_demo_b90_test.go:95: uikit30-demo: ventana=0x4000 toolbar=0x4004 items=[16392 16396] uno@0x81B4 off dos@0x81D4 on
        uikit30_demo_b90_test.go:154: uikit30-taps: deshabilitado sin captura ni marca; habilitado DOS una vez
    --- PASS: TestDemoUIKit30B90 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.585s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B91 (2026-12-11, misma rama, sin push; commits `8ad3393`
  modelo, `169a576` tests —este handoff va en el siguiente).
  Flag `enabled` de `UIButton` sobre su superficie existente (un
  solo target/action registrados por botón; el único evento que
  hoy despacha es el ended tipo touchUpInside por hit-test en
  el tail tras Boton —sin captura began propia en el modelo—),
  reutilizando los patrones B70 (recognizers) y B89 (bar items)
  distinguidos por clase del receptor en el caso existente, sin
  camino paralelo:
  `setEnabled:` (bool r2, ≠0 habilita como B70/B89) e
  `isEnabled` (bool 0/1 en r0). Alcance SOLO-UIButton declarado:
  switch/slider/stepper/segmentado/pagecontrol/searchbar/picker
  NO cambian (su enabled no se afirma).
  - MECÁNICA DEL DEFECTO (exacta): el flag interno es invertido
    (`Deshabilitado`, cero = habilitado), así que el defecto
    TRUE vale en todo sitio de creación (`alloc`,
    `buttonWithType:`, `initWithFrame:`/`setFrame:`) sin que
    ninguno lo fije a true — por valor cero, no «nace en alloc»
    como afirmación de código; el getter no crea entrada nueva
    (solo lee el campo del objeto ya creado en `alloc`, y sobre
    un id sin entrada devuelve true por defecto sin crear
    entrada observable, fijado por test); el defecto true vale
    porque `Deshabilitado` nace a cero en `alloc` y ninguna ruta
    de creación lo fija a true. Flag por objeto sin
    contagio entre botones, round-trip con basura ≠0 incluido.
  - SEMÁNTICA (fijada por test): con false el tap completo
    (began+ended) sobre el botón NO despacha su acción: el
    hit-test único de ended (`despacharBotonUIKit`) lo salta y
    el toque sigue su cadena normal observable (vista genérica
    0x7100); rehabilitar con `setEnabled:1` restaura el dispatch
    con el IMP capturado exactamente una vez por tap. Disable a
    mitad de gesto (began habilitado → `setEnabled:0` → ended)
    sin dispatch, espejo del pin B89, con tap posterior tampoco
    despachando hasta rehabilitar. Un botón deshabilitado
    superpuesto encima (objeto mayor) NO bloquea al habilitado
    debajo: el bucle descendente lo salta y alcanza al de debajo
    (fijado por test). Precedencia del botón intacta (primero en
    el tail: Boton > TabBar > … > Switch). Sin items
    deshabilitados el comportamiento es el de siempre (suite
    verde).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor no distingue habilitado de deshabilitado y no se
    inventa ningún gris); el dispatch es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestButtonEnabled' -v ./maquina/
    === RUN   TestButtonEnabledRoundTripB91
        button_enabled_b91_test.go:125: button-enabled-roundtrip: defecto true, round-trip con basura y sin contagio
    --- PASS: TestButtonEnabledRoundTripB91 (0.00s)
    === RUN   TestButtonEnabledDeshabilitadoB91
        button_enabled_b91_test.go:153: button-enabled-servicio: deshabilitado sin dispatch, vecino intacto y rehabilitado restaura
    --- PASS: TestButtonEnabledDeshabilitadoB91 (0.00s)
    === RUN   TestButtonEnabledMitadVecinoB91
        button_enabled_b91_test.go:195: button-enabled-mitad-vecino: mitad sin dispatch y superpuesto deshabilitado no bloquea
    --- PASS: TestButtonEnabledMitadVecinoB91 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.490s
    ok  \tnucleo/loader\t0.002s
    ```

- Condiciones del crítico B91 (commit `d2f41c9`, solo tests —
  esta nota va en el siguiente; sin divergencia, sin cambio de
  producción): (1) frase del defecto corregida arriba a la
  mecánica exacta —`alloc` SÍ crea el `&BotonUI{}` a cero
  (dyld.go:757-758) y el getter no crea entrada nueva (solo lee
  el campo del objeto ya creado; sobre un id sin entrada devuelve
  true sin crear entrada observable, fijado por test nuevo). (2)
  Mitad de gesto con PC positivo: ended tras disable y tap
  posterior exigen ahora PC == 0x7100 (cadena normal observable,
  como el pin de deshabilitado), sin debilitar ninguna aserción
  previa (siguen exigiendo no dispatch del IMP). (3) Conteo exacto
  del rehabilitado: delta de `EventosBucle` == 1 por tap
  rehabilitado (un doble dispatch al mismo IMP incrementaría
  dos veces y caería). Intactos: superficie solo-UIButton,
  precedencia, pintado sin distinción, B70/B89.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestButtonEnabled' -v ./maquina/
    === RUN   TestButtonEnabledRoundTripB91
        button_enabled_b91_test.go:125: button-enabled-roundtrip: defecto true, round-trip con basura y sin contagio
    --- PASS: TestButtonEnabledRoundTripB91 (0.00s)
    === RUN   TestButtonEnabledDeshabilitadoB91
        button_enabled_b91_test.go:153: button-enabled-servicio: deshabilitado sin dispatch, vecino intacto y rehabilitado restaura
    --- PASS: TestButtonEnabledDeshabilitadoB91 (0.00s)
    === RUN   TestButtonEnabledMitadVecinoB91
        button_enabled_b91_test.go:195: button-enabled-mitad-vecino: mitad sin dispatch y superpuesto deshabilitado no bloquea
    --- PASS: TestButtonEnabledMitadVecinoB91 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    ```

- Entrega B92 (2026-12-11, misma rama, sin push; commits `f880388`
  escena 31 generador+JSON, `806459d` test —este handoff va en el
  siguiente). Trigésima primera escena web ejecutable con botón
  deshabilitado `web/demos/uikit31.json` (bundle
  `demo.nucleo.uikit31`, NO registrada en `web/demos.js`: eso lo
  hará V con esta evidencia; ruta `demos/uikit31.json`, 1735 B,
  sha256 nuevo `dd21dafb…4e9a8d2b5d`), generada por
  `cmd/genbin/uikit31.go` reutilizando el mini-ensamblador y los
  campos `clases`/`metodos`, patrón de las escenas B80/B88
  (escenas 1–30 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git
  status` limpio tras regenerar dos veces). Mapa: el ARM de la
  demo crea por `_objc_msgSend` (svc #7) la ventana clave
  visible y DOS `UIButton` con frames disjuntos
  (20,20,140,44) y (180,20,140,44), cada uno con
  `addTarget:action:forControlEvents:` (touchUpInside = 64) a la
  ventana con IMPs ARM reales en `metodos` bajo `UIWindow` que
  marcan «UNO»/«DOS» vía `_NSLog`; DESHABILITA el primero con
  `setEnabled:0` desde la propia demo — semántica exacta de B91
  (solo-UIButton; el otro queda en su defecto true por valor
  cero). Test por la vía real (`TestDemoUIKit31B92`: loader
  JSON → `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva`
  — promoción V5 en el primer toque): `isEnabled` por getter
  svc #7 de ambos objetos reales = false (fijado por la demo) /
  true (defecto); (a) tap completo en el deshabilitado (centro
  90,42) ⇒ sin marca de su IMP, con la cadena normal observable
  (`ToquesEntregados` crece); (b) tap en el habilitado (250,42)
  ⇒ «DOS» exactamente una vez (delta `EventosBucle` == 1
  asertado, pin de la condición B91).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit31B92 -v ./maquina/
    === RUN   TestDemoUIKit31B92
        uikit31_demo_b92_test.go:92: uikit31-demo: ventana=0x4000 uno=0x4004@0x81D0 off dos=0x4008@0x81E0 on
        uikit31_demo_b92_test.go:128: uikit31-taps: deshabilitado sin marca; habilitado DOS una vez con delta 1
    --- PASS: TestDemoUIKit31B92 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit31.json
    200 1735
    $ sha256sum web/demos/uikit31.json
    dd21dafb3155319605eec051b52145b4dd08466ea0879583a98c902e9a8d2b5d  web/demos/uikit31.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.267s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B93 (2026-12-11, misma rama, sin push; commits `1e17f56`
  modelo, `c7cf60e` tests —este handoff va en el siguiente).
  Flag `enabled` de `UISwitch` sobre su superficie existente
  (toggle en ended por hit-test en el tail con dispatch único de
  su target/action si hay IMP; sin captura began propia en el
  modelo), reutilizando los patrones B89 (bar items) y
  B91-condición (UIButton) distinguidos por clase del receptor
  en el caso existente, sin camino paralelo:
  `setEnabled:` (bool r2, ≠0 habilita) e `isEnabled` (bool 0/1
  en r0) **solo para UISwitch** en esta tarea (el resto de
  UIControl —slider/stepper/segmentado/pagecontrol/searchbar/
  picker— no cambia y su enabled no se afirma).
  - MECÁNICA EXACTA DEL DEFECTO: flag interno invertido
    (`SwitchDeshabilitado`, cero = habilitado). La vista del
    switch NO nace en `alloc` (solo stepper/botón/recognizers
    crean estado ahí; la del switch es perezosa vía
    `obtenerVista` en init/`setOn:`), así que el defecto TRUE
    vale por valor cero en todo sitio de creación, y el getter
    sin vista devuelve true sin crearla (fijado por test:
    getter tras alloc a secas ⇒ true y ninguna vista nueva
    observable). Flag por objeto sin contagio entre switches,
    round-trip con basura ≠0 incluido.
  - SEMÁNTICA (fijada por test): con false el tap completo NO
    togglea `on` (getter `isOn` inalterado) ni despacha su
    acción/valueChanged —el hit-test único de ended
    (`despacharSwitchUIKit`) lo salta y el toque sigue su
    cadena normal observable (vista genérica 0x7100, delta
    `EventosBucle` 0)—; rehabilitar con `setEnabled:1` restaura
    toggle+dispatch exactamente una vez por tap (delta
    `EventosBucle` == 1 asertado, pin B91-condición). Disable a
    mitad de gesto (began habilitado → `setEnabled:0` → ended)
    sin toggle ni dispatch, espejo de los pins B89/B91, y tap
    posterior tampoco hasta rehabilitar. Un switch deshabilitado
    superpuesto encima (objeto mayor) NO bloquea al habilitado
    debajo: el bucle descendente lo salta y el de debajo
    togglea+despacha (fijado por test). Precedencia del switch
    intacta (último en el tail: Boton>TabBar>…>Switch).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor solo distingue on/off por la posición del thumb; no
    se inventa ningún gris); el dispatch es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestSwitchEnabled' -v ./maquina/
    === RUN   TestSwitchEnabledRoundTripB93
        switch_enabled_b93_test.go:119: switch-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestSwitchEnabledRoundTripB93 (0.00s)
    === RUN   TestSwitchEnabledDeshabilitadoB93
        switch_enabled_b93_test.go:152: switch-enabled-servicio: deshabilitado sin toggle ni dispatch; rehabilitado una vez
    --- PASS: TestSwitchEnabledDeshabilitadoB93 (0.00s)
    === RUN   TestSwitchEnabledMitadVecinoB93
        switch_enabled_b93_test.go:208: switch-enabled-mitad-vecino: mitad sin toggle ni dispatch y superpuesto no bloquea
    --- PASS: TestSwitchEnabledMitadVecinoB93 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.450s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B94 (2026-12-11, misma rama, sin push; commits `18ba77d`
  escena 32 generador+JSON, `08127d9` test —este handoff va en el
  siguiente). Trigésima segunda escena web ejecutable con switch
  deshabilitado `web/demos/uikit32.json` (bundle
  `demo.nucleo.uikit32`, NO registrada en `web/demos.js`: eso lo
  hará V con esta evidencia; ruta `demos/uikit32.json`, 1703 B,
  sha256 nuevo `05bddcb1…873dc508f`), generada por
  `cmd/genbin/uikit32.go` reutilizando el mini-ensamblador y los
  campos `clases`/`metodos`, patrón de las escenas B80/B88
  (escenas 1–31 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git
  status` limpio tras regenerar dos veces). Mapa: el ARM de la
  demo crea por `_objc_msgSend` (svc #7) la ventana clave
  visible y DOS `UISwitch` disjuntos (20,20,80,44) y
  (180,20,80,44), cada uno con
  `addTarget:action:forControlEvents:` (valueChanged = 4096
  según la superficie B15/B93) apuntando a la ventana con IMPs
  ARM reales en `metodos` bajo `UIWindow` que marcan
  «UNO»/«DOS» vía `_NSLog`; DESHABILITA el primero con
  `setEnabled:0` desde la propia demo — semántica exacta de B93
  (solo-UISwitch; el otro queda en su defecto true por valor
  cero/perezoso según la mecánica declarada en B93). Test por
  la vía real (`TestDemoUIKit32B94`: loader JSON → `Ejecutar`,
  sin montar HLE a mano ni fijar `UIActiva` — promoción V5 en
  el primer toque): `isEnabled`/`isOn` por getters svc #7 de
  ambos objetos reales = false/off y true/off (defecto on de
  B93); (a) tap completo en el deshabilitado (centro 60,42) ⇒
  sin toggle (isOn inalterado), sin marca de su IMP y con la
  cadena normal observable (`ToquesEntregados` crece, delta
  `EventosBucle` 0); (b) tap en el habilitado (220,42) ⇒
  togglea exactamente una vez (`isOn` invertido por getter) y
  su marca «DOS» exactamente una vez (delta `EventosBucle` == 1
  asertado). Determinismo: dos regeneraciones seguidas dejan
  el árbol limpio y el mismo sha256. Servida en el 8773 (sigue
  vivo): `curl …/demos/uikit32.json` → `200 1703`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit32B94 -v ./maquina/
    === RUN   TestDemoUIKit32B94
        uikit32_demo_b94_test.go:98: uikit32-demo: ventana=0x4000 uno=0x4004@0x81D0 off dos=0x4008@0x81E0 on
        uikit32_demo_b94_test.go:147: uikit32-taps: deshabilitado sin toggle ni marca; habilitado DOS una vez con delta 1
    --- PASS: TestDemoUIKit32B94 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit32.json
    200 1703
    $ sha256sum web/demos/uikit32.json
    05bddcb13080a3c8f1cde030195ee003bfc8a4f6a972a6c990fb8f9873dc508f  web/demos/uikit32.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.359s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B95 (2026-12-11, misma rama, sin push; commits `c8d78f7`
  modelo, `383f864` tests —este handoff va en el siguiente).
  Flag `enabled` de `UISlider` sobre su superficie existente
  (captura began/moved/ended tracking-gated anterior al pan de
  scroll; valor por posición —relativo al thumb o absoluto en
  la pista— y `valueChanged` solo por gesto con cambio, único
  evento que hoy despacha), reutilizando los patrones B89
  (bar items), B91-condición (UIButton) y B93 (UISwitch)
  distinguidos por clase del receptor en el caso existente, sin
  camino paralelo: `setEnabled:` (bool r2, ≠0 habilita) e
  `isEnabled` (bool 0/1 en r0) **solo para UISlider** en esta
  tarea (stepper/segmentado/pagecontrol/searchbar/picker no
  cambian y su enabled no se afirma).
  - MECÁNICA EXACTA DEL DEFECTO: flag interno invertido
    (`SliderDeshabilitado`, cero = habilitado). La vista del
    slider NO nace en `alloc` (ese caso solo crea estado para
    recognizers/botón/stepper; la del slider es perezosa vía
    `obtenerVista` en init/`setValue:`), así que el defecto
    TRUE vale por valor cero y el getter sin vista devuelve
    true sin crearla (fijado por test: getter tras alloc a
    secas ⇒ true y ninguna vista nueva observable). Flag por
    objeto sin contagio entre sliders, round-trip con basura
    ≠0 incluido.
  - SEMÁNTICA (fijada por test): con false el arrastre completo
    NO captura (el candidato lo salta), NO cambia el valor
    (getter `value` inalterado antes/después) ni despacha
    `valueChanged` (delta `EventosBucle` 0); el toque sigue su
    camino normal observable (vista genérica
    0x7102/0x7101/0x7100). Rehabilitar con `setEnabled:1`
    restaura arrastre+dispatch con delta `EventosBucle` == 1
    por gesto (pin B91-condición). Disable a mitad de gesto
    (began habilitado → `setEnabled:0` → moved/ended) sin cambio
    de valor ni dispatch (guarda en aplicar), con la captura
    limpia tras el ended; tap posterior tampoco despacha hasta
    rehabilitar. Un slider deshabilitado superpuesto encima
    (objeto mayor) NO bloquea al habilitado debajo: el
    candidato lo salta y el de debajo captura y ajusta
    (fijado por test). Precedencia del slider intacta (su slot
    existente tras recognizers y antes que stepper/pan de scroll
    en began; en ended tras Boton>TabBar>Tabla>Coleccion).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor solo distingue valor/thumb; no se inventa ningún
    gris); el dispatch es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestSliderEnabled' -v ./maquina/
    === RUN   TestSliderEnabledRoundTripB95
        slider_enabled_b95_test.go:78: slider-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestSliderEnabledRoundTripB95 (0.00s)
    === RUN   TestSliderEnabledDeshabilitadoB95
        slider_enabled_b95_test.go:128: slider-enabled-servicio: deshabilitado sin cambio ni dispatch; rehabilitado una vez
    --- PASS: TestSliderEnabledDeshabilitadoB95 (0.00s)
    === RUN   TestSliderEnabledMitadVecinoB95
        slider_enabled_b95_test.go:199: slider-enabled-mitad-vecino: mitad sin cambio ni dispatch y superpuesto no bloquea
    --- PASS: TestSliderEnabledMitadVecinoB95 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.005s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.354s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B96 (2026-12-11, misma rama, sin push; commits `a2ae1d4`
  escena 33 generador+JSON, `244a4ff` test —este handoff va en el
  siguiente). Trigésima tercera escena web ejecutable con slider
  deshabilitado `web/demos/uikit33.json` (bundle
  `demo.nucleo.uikit33`, NO registrada en `web/demos.js`: eso lo
  hará V con esta evidencia; ruta `demos/uikit33.json`, 1949 B,
  sha256 nuevo `2a14579f…0d8de208`), generada por
  `cmd/genbin/uikit33.go` reutilizando el mini-ensamblador y los
  campos `clases`/`metodos`, patrón de las escenas B80/B88/B92
  (escenas 1–32 y demás fixtures de genbin byte a byte intactos:
  mismos sha256 tras regenerar — en la misma corrida, `git
  status` limpio tras regenerar dos veces). Mapa: el ARM de la
  demo crea por `_objc_msgSend` (svc #7) la ventana clave
  visible y DOS `UISlider` disjuntos (20,20,280,44) y
  (20,90,280,44), cada uno con `setMaximumValue:100`,
  `setValue:25` inicial y `addTarget:action:forControlEvents:`
  (valueChanged = 4096 según la superficie B30/B95) apuntando a
  la ventana con IMPs ARM reales en `metodos` bajo `UIWindow`
  que marcan «UNO»/«DOS» vía `_NSLog`; DESHABILITA el primero
  con `setEnabled:0` desde la propia demo — semántica exacta de
  B95 (solo-UISlider; el otro queda en su defecto true por valor
  cero). Test por la vía real (`TestDemoUIKit33B96`: loader
  JSON → `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva`
  — promoción V5 en el primer toque): `isEnabled` y valor por
  getters svc #7 de ambos objetos reales = false/25 y true/25;
  (a) arrastre completo sobre el deshabilitado (began 50,42 →
  moved/ended 230,42) ⇒ sin captura, sin cambio de valor
  (getter inalterado), sin marca y con la cadena normal
  observable (`ToquesEntregados` crece, delta
  `EventosBucle` 0); (b) arrastre sobre el habilitado (50,112 →
  230,112) ⇒ valor 75 por getter y su marca «DOS» exactamente
  una vez (delta total del gesto == 1 asertado; el ended en la
  misma x no re-despacha).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit33B96 -v ./maquina/
    === RUN   TestDemoUIKit33B96
        uikit33_demo_b96_test.go:102: uikit33-demo: ventana=0x4000 uno=0x4004@0x8230 off dos=0x4008@0x8240 on ambos=25
        uikit33_demo_b96_test.go:175: uikit33-arrastres: deshabilitado sin cambio ni marca; habilitado 75 con DOS una vez
    --- PASS: TestDemoUIKit33B96 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit33.json
    200 1949
    $ sha256sum web/demos/uikit33.json
    2a14579fa9a7036f720ad11f010c296addf880f0a217a36887fa5cfa0d8de208  web/demos/uikit33.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.330s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B97 (2026-12-11, misma rama, sin push; commits `b2fa18b`
  modelo, `7392e00` tests —este handoff va en el siguiente).
  Flag `enabled` de `UIStepper` sobre su superficie existente
  (captura began en el rect; ended aplica UN paso según la
  mitad —izquierda −, derecha +, borde exacto a la derecha—
  con clamp en min/max y `valueChanged` solo si el valor
  cambia; precedencia Boton>…>Slider>Stepper>… en la cadena),
  reutilizando los patrones B89/B91-condición/B93/B95
  distinguidos por clase del receptor en el caso existente, sin
  camino paralelo: `setEnabled:` (bool r2, ≠0 habilita) e
  `isEnabled` (bool 0/1 en r0) **solo para UIStepper** en esta
  tarea (segmentado/pagecontrol/searchbar/picker no cambian y
  su enabled no se afirma).
  - MECÁNICA EXACTA DEL DEFECTO: flag interno invertido
    (`StepperDeshabilitado`, cero = habilitado). La vista del
    stepper SÍ nace en `alloc` vía `obtenerVista` (solo esta
    clase junto a stepper en ese caso, B32-condiciones) con el
    campo a cero, así que el defecto TRUE vale por valor cero
    desde alloc y el getter sin vista devuelve true sin
    crearla (fijado por test: getter tras alloc a secas ⇒ true
    con la vista ya creada por alloc). Flag por objeto sin
    contagio entre steppers, round-trip con basura ≠0 incluido.
  - SEMÁNTICA (fijada por test en AMBAS mitades): con false el
    tap completo en la mitad + y en la − NO captura (el
    candidato lo salta), NO cambia el valor (getter `value`
    inalterado antes/después) ni despacha `valueChanged`
    (delta `EventosBucle` 0); el toque sigue su cadena normal
    observable (vista genérica 0x7102/0x7101/0x7100).
    Rehabilitar con `setEnabled:1` restaura ± con dispatch
    exactamente una vez por tap en cada mitad (delta == 1
    asertado por tap, pin B91-condición). Disable a mitad de
    gesto (began habilitado → `setEnabled:0` → ended) sin cambio
    de valor ni dispatch (guarda en aplicar; el bloque de ended
    consume y limpia la captura, PC en la continuación sin su
    IMP ni la genérica en ese ended), tap posterior tampoco
    despacha hasta rehabilitar. Un stepper deshabilitado
    superpuesto encima (objeto mayor) NO bloquea al habilitado
    debajo: el candidato lo salta y el de debajo captura y
    aplica (fijado por test). Precedencia del stepper intacta.
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor solo distingue valor/thumb; no se inventa ningún
    gris); el dispatch es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestStepperEnabled' -v ./maquina/
    === RUN   TestStepperEnabledRoundTripB97
        stepper_enabled_b97_test.go:90: stepper-enabled-roundtrip: defecto true en alloc, round-trip con basura y sin contagio
    --- PASS: TestStepperEnabledRoundTripB97 (0.00s)
    === RUN   TestStepperEnabledDeshabilitadoMitadesB97
        stepper_enabled_b97_test.go:130: stepper-enabled-deshabilitado: ambas mitades sin valor ni dispatch, continuación normal
    --- PASS: TestStepperEnabledDeshabilitadoMitadesB97 (0.00s)
    === RUN   TestStepperEnabledRehabilitadoMitadesB97
        stepper_enabled_b97_test.go:162: stepper-enabled-rehabilitado: ± restauran con dispatch exactamente una vez por tap
    --- PASS: TestStepperEnabledRehabilitadoMitadesB97 (0.00s)
    === RUN   TestStepperEnabledMitadVecinoB97
        stepper_enabled_b97_test.go:231: stepper-enabled-mitad-vecino: mitad sin cambio ni dispatch y superpuesto no bloquea
    --- PASS: TestStepperEnabledMitadVecinoB97 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.481s
    ok  \tnucleo/loader\t0.004s
    ```

- Condiciones del crítico B97 (commit `88d715a`, solo tests —
  esta nota va en el siguiente; sin divergencia, sin cambio de
  producción): (1) pin sin-vista realizable limpio y fijado por
  test — receptor = dirección de clase registrada `0x6000`
  (clase `UIStepper` resuelta desde `Clases[receptor]`,
  dyld.go:552, sin entrada en `Vistas`): `isEnabled` por
  `_objc_msgSend` real devuelve R0=1 y sigue sin entrada en
  `Vistas` tras la llamada (getter solo lookup, sin crear). La
  frase de B97 «getter sin vista devuelve true sin crearla
  (fijado por test)» queda así literalmente cierta. (2) PCs de
  continuación fijados los tres: began deshabilitada exige
  PC == 0x7102 y moved PC == 0x7101 (además del ended 0x7100 ya
  asertado), sin debilitar ninguna aserción previa. Intactos:
  round-trip/basura, ambas mitades ±, rehabilitación Δ==1 por
  mitad, mitad de gesto, superpuesto no bloqueante,
  precedencia y pintado-sin-distinción de B97.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestStepperEnabled' -v ./maquina/
    === RUN   TestStepperEnabledRoundTripB97
        stepper_enabled_b97_test.go:90: stepper-enabled-roundtrip: defecto true en alloc, round-trip con basura y sin contagio
    --- PASS: TestStepperEnabledRoundTripB97 (0.00s)
    === RUN   TestStepperEnabledDeshabilitadoMitadesB97
        stepper_enabled_b97_test.go:130: stepper-enabled-deshabilitado: ambas mitades sin valor ni dispatch, continuación normal
    --- PASS: TestStepperEnabledDeshabilitadoMitadesB97 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.007s
    ```

- Entrega B98 (2026-12-11, misma rama, sin push; commits `db282d8`
  escena 34 generador+JSON, `0aa13e4` test —este handoff va en el
  siguiente). Trigésima cuarta escena web ejecutable con stepper
  deshabilitado `web/demos/uikit34.json` (bundle
  `demo.nucleo.uikit34`, NO registrada en `web/demos.js`: eso lo
  hará V con esta evidencia; ruta `demos/uikit34.json`, 1820 B,
  sha256 nuevo `d9d5e5b2…217c1186bff7c`), generada por
  `cmd/genbin/uikit34.go` reutilizando el mini-ensamblador y los
  campos `clases`/`metodos`, patrón de las escenas habilitado/
  deshabilitado previas (escenas 1–33 y demás fixtures de genbin
  byte a byte intactos: mismos sha256 tras regenerar — en la
  misma corrida, `git status` limpio tras regenerar dos veces).
  Mapa: el ARM de la demo crea por `_objc_msgSend` (svc #7) la
  ventana clave visible y DOS `UIStepper` disjuntos
  (20,20,140,44) y (180,20,140,44), cada uno con
  `setValue:50` inicial, `addTarget:action:forControlEvents:`
  (valueChanged = 4096 según la superficie B32/B97) apuntando a
  la ventana con IMPs ARM reales en `metodos` bajo `UIWindow`
  que marcan «UNO»/«DOS» vía `_NSLog`; DESHABILITA el primero con
  `setEnabled:0` desde la propia demo — semántica exacta de B97
  (solo-UIStepper; el otro queda en su defecto true por valor
  cero). Mitades: borde exacto x=rectX+70 a la derecha (B32):
  stepper 1 izq x∈[20,90), der x∈[90,160]; stepper 2 izq
  x∈[180,250), der x∈[250,320]. Test por la vía real
  (`TestDemoUIKit34B98`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque): `isEnabled`/`value` por getters svc #7 de ambos
  objetos reales = false/50 y true/50; (a) taps completos en
  AMBAS mitades del deshabilitado (der centro 125,42 e izq
  centro 55,42) ⇒ sin cambio de valor (getter inalterado), sin
  captura ni marca, con la cadena normal observable
  (`ToquesEntregados` crece, delta `EventosBucle` 0); (b) tap
  en la mitad + del habilitado (285,42) ⇒ valor 51 por getter
  y su marca «DOS» exactamente una vez (delta total del tap
  == 1 asertado). Determinismo: dos regeneraciones seguidas
  dejan el árbol limpio y el mismo sha256. Servida en el 8773
  (sigue vivo): `curl …/demos/uikit34.json` → `200 1820`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit34B98 -v ./maquina/
    === RUN   TestDemoUIKit34B98
        uikit34_demo_b98_test.go:104: uikit34-demo: ventana=0x4000 uno=0x4004@0x8200 off dos=0x4008@0x8210 on ambos=50
        uikit34_demo_b98_test.go:179: uikit34-taps: deshabilitado sin cambio ni marca en ambas mitades; habilitado 51 con DOS una vez
    --- PASS: TestDemoUIKit34B98 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit34.json
    200 1820
    $ sha256sum web/demos/uikit34.json
    d9d5e5b2442a32c8bbd752354345e85338c111e95a51de286dd217c1186bff7c  web/demos/uikit34.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.365s
    ok  \tnucleo/loader\t0.003s
    ```

- Condición del crítico B98 (commit `0754afd`, solo tests —
  esta nota va en el siguiente; sin divergencia, sin cambio de
  producción): las aserciones por mitad del deshabilitado
  quedan fijadas sin debilitar ninguna previa — (1) tras el
  began de la mitad IZQUIERDA (55,42) se asevera
  `!stepperActivo`, espejo de la captura ya asertada tras el
  began derecho; (2) ENTRE ambas mitades (tras completar el
  tap derecho y antes del izquierdo, orden actual del test) se
  asevera el getter de valor == 50 en ese punto intermedio, de
  modo que un +1/−1 compensado entre mitades caería en la
  aserción intermedia y no solo en la final. El comentario
  «en cada mitad» queda así literalmente cierto.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit34B98 -v ./maquina/
    === RUN   TestDemoUIKit34B98
        uikit34_demo_b98_test.go:104: uikit34-demo: ventana=0x4000 uno=0x4004@0x8200 off dos=0x4008@0x8210 on ambos=50
        uikit34_demo_b98_test.go:179: uikit34-taps: deshabilitado sin cambio ni marca en ambas mitades; habilitado 51 con DOS una vez
    --- PASS: TestDemoUIKit34B98 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.391s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B99 (2026-12-11, misma rama, sin push; commits `977c870`
  modelo, `9e8ec1c` tests —este handoff va en el siguiente).
  Flag `enabled` de `UISegmentedControl` sobre su superficie
  existente (captura began tracking-gated; ended selecciona el
  segmento de su x y solo dispara `valueChanged` si el índice
  cambia; precedencia antes que Picker en la cadena),
  reutilizando
  los patrones B89/B91-condición/B93/B95/B97 distinguidos por
  clase del receptor en el caso existente, sin camino paralelo:
  `setEnabled:` (bool r2, ≠0 habilita) e `isEnabled` (bool 0/1
  en r0) **solo para UISegmentedControl** en esta tarea
  (pagecontrol/searchbar/picker no cambian y su enabled no se
  afirma).
  - MECÁNICA EXACTA DEL DEFECTO: flag interno invertido
    (`SegmentoDeshabilitado`, cero = habilitado). La vista del
    segmentado NO nace en `alloc` (ese caso solo crea estado
    para recognizers/botón/stepper; la del segmentado es
    perezosa vía `obtenerVista` en init/`setSegmentTitles:`),
    así que el defecto TRUE vale por valor cero y el getter sin
    vista devuelve true sin crearla (fijado por test: getter
    tras alloc a secas ⇒ true y ninguna vista nueva observable).
    Flag por objeto sin contagio entre segmentados, round-trip
    con basura ≠0 incluido.
  - SEMÁNTICA (fijada por test): con false, taps completos en
    DOS segmentos distintos no capturan, no cambian
    `selectedSegmentIndex` (getter antes/después) ni despachan
    `valueChanged` (delta `EventosBucle` 0), con continuación
    normal observable (vista genérica 0x7100 en ended).
    Rehabilitar con `setEnabled:1` restaura selección+dispatch
    exactamente una vez por cambio (delta == 1 asertado;
    re-tap en el ya seleccionado no redispara, B33). Disable a
    mitad de gesto (began habilitado → `setEnabled:0` → ended)
    sin cambio de selección ni dispatch, tap posterior tampoco
    hasta rehabilitar. Un segmentado deshabilitado superpuesto
    encima (objeto mayor) NO bloquea al habilitado debajo: el
    candidato lo salta y el de debajo captura y selecciona
    (fijado por test). Precedencia del segmentado intacta.
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor solo distingue el segmento seleccionado; no se
    inventa ningún gris); el dispatch es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestSegmentedEnabled' -v ./maquina/
    === RUN   TestSegmentedEnabledRoundTripB99
        segmented_enabled_b99_test.go:88: segmented-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestSegmentedEnabledRoundTripB99 (0.00s)
    === RUN   TestSegmentedEnabledDeshabilitadoB99
        segmented_enabled_b99_test.go:129: segmented-enabled-deshabilitado: dos segmentos sin cambio ni dispatch, continuación normal
    --- PASS: TestSegmentedEnabledDeshabilitadoB99 (0.00s)
    === RUN   TestSegmentedEnabledRehabilitadoB99
        segmented_enabled_b99_test.go:160: segmented-enabled-rehabilitado: restaura selección con dispatch exactamente una vez por cambio
    --- PASS: TestSegmentedEnabledRehabilitadoB99 (0.00s)
    === RUN   TestSegmentedEnabledMitadVecinoB99
        segmented_enabled_b99_test.go:235: segmented-enabled-mitad-vecino: mitad sin cambio ni dispatch y superpuesto no bloquea
    --- PASS: TestSegmentedEnabledMitadVecinoB99 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.274s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B100 (2026-12-11, misma rama, sin push; commits
  `309840a` escena 35 generador+JSON v1, `9cf4022` títulos vía
  stringWithUTF8String, `eccac41` test —este handoff va en el
  siguiente). Trigésima quinta escena web ejecutable con
  segmentado deshabilitado `web/demos/uikit35.json` (bundle
  `demo.nucleo.uikit35`, NO registrada en `web/demos.js`: eso lo
  hará V con esta evidencia; ruta `demos/uikit35.json`, 2586 B,
  sha256 final `28ffd7e9…222e7b65d`), generada por
  `cmd/genbin/uikit35.go` reutilizando el mini-ensamblador y los
  campos `clases`/`metodos`, patrón de las escenas
  habilitado/deshabilitado previas (escenas 1–34 y demás
  fixtures de genbin byte a byte intactos: mismos sha256 tras
  regenerar — en la misma corrida, `git status` limpio tras
  regenerar dos veces). Mapa: el ARM de la demo crea por
  `_objc_msgSend` (svc #7) la ventana clave visible y DOS
  `UISegmentedControl` disjuntos (20,20,280,44) y
  (20,90,280,44), cada uno con dos segmentos titulados vía
  `setSegmentTitles:` (setter propio declarado de B33, con
  títulos creados por `[NSString stringWithUTF8String:]` como
  en B33/B75; `initWithItems:`/`insertSegmentWithTitle:atIndex:`
  no existen en este modelo), `setSelectedSegmentIndex:0`
  inicial (programático, sin dispatch) y
  `addTarget:action:forControlEvents:` (valueChanged = 4096
  según la superficie B33/B99) apuntando a la ventana con IMPs
  ARM reales en `metodos` bajo `UIWindow` que marcan
  «UNO»/«DOS» vía `_NSLog`; DESHABILITA el primero con
  `setEnabled:0` desde la propia demo — semántica exacta de B99
  (solo-UISegmentedControl; el otro queda en su defecto true
  por valor cero). Segmentos de 140 pt desde x=20 (seg0
  [20,160), seg1 [160,300)). Test por la vía real
  (`TestDemoUIKit35B100`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque): `isEnabled`/`selectedSegmentIndex` por getters
  svc #7 de ambos objetos reales = false/0 y true/0; (a) tap
  completo en el segmento 1 del deshabilitado (centro 230,42)
  ⇒ sin captura, sin cambio de índice (getter inalterado), sin
  marca, con la cadena normal observable
  (`ToquesEntregados` crece, delta `EventosBucle` 0); (b) tap
  en el segmento 1 del habilitado (230,112) ⇒ el índice cambia
  exactamente a 1 por getter y su marca «DOS» exactamente una
  vez (delta total del tap == 1 asertado). Corrección del
  generador declarada: con títulos como constantes NSString el
  test caía antes (títulos vacíos vía `claveDeObjeto`); los
  títulos viajan ahora como objetos `[NSString
  stringWithUTF8String:]` (vía B33/B75) y el test pasa después
  (commit `9cf4022`). Determinismo: dos regeneraciones
  seguidas dejan el árbol limpio y el mismo sha256. Servida en
  el 8773 (sigue vivo): `curl …/demos/uikit35.json` → `200 2586`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit35B100 -v ./maquina/
    === RUN   TestDemoUIKit35B100
        uikit35_demo_b100_test.go:108: uikit35-demo: ventana=0x4000 uno=0x4004@0x8308 off dos=0x4218@0x8318 on ambos=idx0
        uikit35_demo_b100_test.go:169: uikit35-taps: deshabilitado sin cambio ni marca; habilitado índice 1 con DOS una vez
    --- PASS: TestDemoUIKit35B100 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit35.json
    200 2586
    $ sha256sum web/demos/uikit35.json
    28ffd7e945f846495df6c5c3e9bef53b4f3558f772849b41e00d899222e7b65d  web/demos/uikit35.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.344s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B101 (2026-12-11, misma rama, sin push; commits
  `08a74b1` modelo, `2657a09` tests —este handoff va en el
  siguiente). Flag `enabled` de `UIPageControl` sobre su
  superficie existente (captura began tracking-gated; ended
  aplica ±1 según su mitad —borde exacto a la derecha— con
  topes sin envolver y guarda X/Y + viewports de B66;
  `valueChanged` solo si la página cambia), reutilizando los
  patrones B89/B91-condición/B93/B95/B97/B99 distinguidos por
  clase del receptor en el caso existente, sin camino paralelo:
  `setEnabled:` (bool r2, ≠0 habilita) e `isEnabled` (bool 0/1
  en r0) **solo para UIPageControl** en esta tarea
  (searchbar/picker y los ya cubiertos en sus propias tareas no
  cambian y su enabled no se afirma).
  - MECÁNICA EXACTA DEL DEFECTO: flag interno invertido
    (`PaginaDeshabilitado`, cero = habilitado). La vista del
    page control NO nace en `alloc` (ese caso solo crea estado
    para recognizers/botón/stepper; la del page control es
    perezosa vía `obtenerVista` en init/`setNumberOfPages:`),
    así que el defecto TRUE vale por valor cero y el getter sin
    vista devuelve true sin crearla (fijado por test: getter
    tras alloc a secas ⇒ true y ninguna vista nueva observable).
    Flag por objeto sin contagio entre page controls,
    round-trip con basura ≠0 incluido.
  - SEMÁNTICA (fijada por test en AMBAS mitades): con false los
    taps completos no capturan (el candidato los salta), no
    cambian `currentPage` (getter antes/después y también
    intermedio entre mitades) ni despachan `valueChanged`
    (delta `EventosBucle` 0), con continuación normal
    observable por fases (vista genérica
    0x7102/0x7101/0x7100). Rehabilitar con `setEnabled:1`
    restaura ± con dispatch exactamente una vez por tap en
    cada mitad (delta == 1 asertado por tap, pin
    B91-condición). Disable a mitad de gesto (began habilitado
    → `setEnabled:0` → ended) sin cambio de página ni dispatch
    (guarda en aplicar; el despachador limpia la captura), tap
    posterior tampoco hasta rehabilitar. Un page control
    deshabilitado superpuesto encima (objeto mayor) NO bloquea
    al habilitado debajo: el candidato lo salta y el de debajo
    captura y aplica (fijado por test). Precedencia del page
    control intacta (tras Picker en la cadena existente; su
    guarda X de B66 sigue aplicando a los habilitados).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor solo distingue la página actual por sus puntos; no
    se inventa ningún gris); el dispatch es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPageControlEnabled' -v ./maquina/
    === RUN   TestPageControlEnabledRoundTripB101
        pagecontrol_enabled_b101_test.go:74: page-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestPageControlEnabledRoundTripB101 (0.00s)
    === RUN   TestPageControlEnabledDeshabilitadoMitadesB101
        pagecontrol_enabled_b101_test.go:121: page-enabled-deshabilitado: ambas mitades sin cambio ni dispatch, continuación normal
    --- PASS: TestPageControlEnabledDeshabilitadoMitadesB101 (0.00s)
    === RUN   TestPageControlEnabledRehabilitadoMitadesB101
        pagecontrol_enabled_b101_test.go:154: page-enabled-rehabilitado: ± restauran con dispatch exactamente una vez por tap
    --- PASS: TestPageControlEnabledRehabilitadoMitadesB101 (0.00s)
    === RUN   TestPageControlEnabledMitadVecinoB101
        pagecontrol_enabled_b101_test.go:223: page-enabled-mitad-vecino: mitad sin cambio ni dispatch y superpuesto no bloquea
    --- PASS: TestPageControlEnabledMitadVecinoB101 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.552s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B102 (2026-12-11, misma rama, sin push; commits
  `f2bb62e` escena 36 generador+JSON, `c00c43a` test —este
  handoff va en el siguiente). Trigésima sexta escena web
  ejecutable con page control deshabilitado
  `web/demos/uikit36.json` (bundle `demo.nucleo.uikit36`, NO
  registrada en `web/demos.js`: eso lo hará V con esta
  evidencia; ruta `demos/uikit36.json`, 1968 B, sha256 nuevo
  `0d345e5c…11fbd04`), generada por `cmd/genbin/uikit36.go`
  reutilizando el mini-ensamblador y los campos
  `clases`/`metodos`, patrón de las escenas
  habilitado/deshabilitado previas (escenas 1–35 y demás
  fixtures de genbin byte a byte intactos: mismos sha256 tras
  regenerar — en la misma corrida, `git status` limpio tras
  regenerar dos veces). Mapa: el ARM de la demo crea por
  `_objc_msgSend` (svc #7) la ventana clave visible y DOS
  `UIPageControl` disjuntos (20,20,280,44) y (20,90,280,44),
  cada uno con `setNumberOfPages:5`, `setCurrentPage:2`
  inicial (programático, sin dispatch),
  `addTarget:action:forControlEvents:` (valueChanged = 4096
  según la superficie B66/B101) a la ventana con IMPs ARM
  reales en `metodos` bajo `UIWindow` que marcan «UNO»/«DOS»
  vía `_NSLog`; DESHABILITA el primero con `setEnabled:0`
  desde la propia demo — semántica exacta de B101
  (solo-UIPageControl; el otro queda en su defecto true por
  valor cero). Mitades: borde exacto x=rectX+140 a la derecha
  (B66): pg1 izq x∈[20,160), der x∈[160,300]; pg2 idem en x.
  Test por la vía real (`TestDemoUIKit36B102`: loader JSON →
  `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva` —
  promoción V5 en el primer toque): `isEnabled`/`currentPage`
  por getters svc #7 de ambos objetos reales = false/2 y
  true/2; (a) taps completos en AMBAS mitades del
  deshabilitado (der centro 230,42 e izq centro 90,42) ⇒ sin
  captura, sin cambio de página (getter inalterado también
  intermedio entre mitades), sin marca y con la cadena normal
  observable (delta `EventosBucle` 0); (b) tap en la mitad
  derecha del habilitado (230,112) ⇒ la página cambia
  exactamente en +1 (a 3 por getter) y su marca «DOS»
  exactamente una vez (delta total del tap == 1 asertado).
  Determinismo: dos regeneraciones seguidas dejan el árbol
  limpio y el mismo sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit36.json` → `200 1968`.
  - Nota de entorno: el disco estaba al 100 % (107M libres) y
    se liberó con `go clean -cache` sin borrar temporales
    ajenos.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit36B102 -v ./maquina/
    === RUN   TestDemoUIKit36B102
        uikit36_demo_b102_test.go:108: uikit36-demo: ventana=0x4000 uno=0x4004@0x8230 off dos=0x4008@0x8240 on ambos=pag2
        uikit36_demo_b102_test.go:182: uikit36-taps: deshabilitado sin cambio ni marca en ambas mitades; habilitado 3 con DOS una vez
    --- PASS: TestDemoUIKit36B102 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit36.json
    200 1968
    $ sha256sum web/demos/uikit36.json
    0d345e5c210f7a2d1c03b09b06acd9b5c95c9c8110e47891ab8785f8e11fbd04  web/demos/uikit36.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.309s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B103 (2026-12-11, misma rama, sin push; commits
  `231541e` modelo, `cc83793` tests —este handoff va en el
  siguiente). Flag `enabled` de `UISearchBar` sobre su superficie
  existente (sin foco por tap en este modelo: la edición llega
  por `insertText:`/`deleteBackward:` y solo ella —nunca
  `setText:` programático— dispara `searchBar:textDidChange:`
  al delegate; el tap cae a la cadena genérica en ambos
  estados), reutilizando los patrones
  B89/B91-condición/B93/B95/B97/B99/B101 distinguidos por clase
  del receptor en el caso existente, sin camino paralelo:
  `setEnabled:` (bool r2, ≠0 habilita) e `isEnabled` (bool 0/1
  en r0) **solo para UISearchBar** en esta tarea (picker y los
  ya cubiertos en sus propias tareas no cambian y su enabled no
  se afirma).
  - MECÁNICA EXACTA DEL DEFECTO: flag interno invertido
    (`BuscadorDeshabilitado`, cero = habilitado). La vista de la
    search bar NO nace en `alloc` (ese caso solo crea estado
    para recognizers/botón/stepper; la de la search bar es
    perezosa vía `obtenerVista` en init/`setDelegate:`), así que
    el defecto TRUE vale por valor cero y el getter sin vista
    devuelve true sin crearla (fijado por test: getter tras
    alloc a secas ⇒ true y ninguna vista nueva observable).
    Flag por objeto sin contagio entre search bars, round-trip
    con basura ≠0 incluido.
  - SEMÁNTICA (fijada por test): con false, el tap completo no
    gana foco/edición (en este modelo el tap no enfoca en
    ningún estado: observable de texto inalterado por getter
    antes/después) y la edición por runas
    (`insertText:`/`deleteBackward:`) NO cambia el texto ni
    despacha el delegate (delta `EventosBucle` 0; único evento
    cubierto hoy: `searchBar:textDidChange:` solo-por-edición),
    con continuación normal observable (vista genérica
    0x7102/0x7100). Rehabilitar con `setEnabled:1` restaura la
    edición con dispatch exactamente una vez (delta == 1
    asertado, pin B91-condición; el texto se lee en el callback
    del delegate como en B56). Disable a mitad de gesto (began
    habilitado → `setEnabled:0` → ended + intento de edición)
    sin edición ni dispatch, tap posterior tampoco hasta
    rehabilitar. Una search bar deshabilitada SUPERPUESTA sobre
    un botón habilitado NO lo bloquea: el botón despacha igual
    debajo (delta total del tap == 1, solo el botón; fijado por
    test). Precedencia de la search bar intacta (sin candidato
    propio en la cadena: el tap siempre fue genérico; la
    edición es por selector, no por gesto).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor solo distingue texto/placeholder; no se inventa
    ningún gris); el dispatch es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestSearchBarEnabled' -v ./maquina/
    === RUN   TestSearchBarEnabledRoundTripB103
        searchbar_enabled_b103_test.go:90: searchbar-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestSearchBarEnabledRoundTripB103 (0.00s)
    === RUN   TestSearchBarEnabledDeshabilitadoB103
        searchbar_enabled_b103_test.go:152: searchbar-enabled-servicio: deshabilitado sin edición ni dispatch; rehabilitado una vez
    --- PASS: TestSearchBarEnabledDeshabilitadoB103 (0.00s)
    === RUN   TestSearchBarEnabledMitadVecinoB103
        searchbar_enabled_b103_test.go:216: searchbar-enabled-mitad-vecino: mitad sin edición ni dispatch y superpuesta no bloquea al botón
    --- PASS: TestSearchBarEnabledMitadVecinoB103 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.005s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.328s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B104 (2026-12-11, misma rama, sin push; commits
  `bf3a782` escena 37 generador+JSON, `4a52214` test —este
  handoff va en el siguiente). Trigésima séptima escena web
  ejecutable con search bar deshabilitada
  `web/demos/uikit37.json` (bundle `demo.nucleo.uikit37`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit37.json`, 2084 B, sha256 nuevo
  `35f5f5e1…b2f4a6892a39eb8`), generada por
  `cmd/genbin/uikit37.go` reutilizando el mini-ensamblador y los
  campos `clases`/`metodos`, patrón de las escenas
  habilitado/deshabilitado previas (escenas 1–36 y demás fixtures
  de genbin byte a byte intactos: mismos sha256 tras regenerar
  — en la misma corrida, `git status` limpio tras regenerar dos
  veces). Mapa: el ARM de la demo crea por `_objc_msgSend`
  (svc #7) la ventana clave visible y DOS `UISearchBar`
  disjuntas (20,20,280,44) y (20,90,280,44), cada una con texto
  inicial «Hola» vía `setText:` (NSString creado por la demo
  con `[NSString stringWithUTF8String:]`, vía B56/B75) y un
  delegate real creado por la demo (clases
  `DelegadoUno`/`DelegadoDos`) con `searchBar:textDidChange:`
  exacto registrado en `metodos` bajo su clase, IMPs ARM reales
  que marcan «UNO»/«DOS» vía `_NSLog`; DESHABILITA la primera
  con `setEnabled:0` desde la propia demo — semántica exacta de
  B103 (solo-UISearchBar; en este modelo el tap no enfoca en
  ningún estado y la edición llega por
  `insertText:`/`deleteBackward:`). Test por la vía real
  (`TestDemoUIKit37B104`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque): `isEnabled`/texto por getters svc #7 de ambos
  objetos reales = false/«Hola» y true/«Hola»; (a) tap
  completo (began+ended en 160,42) + `insertText: «!»` por el
  arnés sobre la DESHABILITADA ⇒ sin cambio de texto (getter
  inalterado), sin marca de su delegate y con la cadena normal
  observable (delta `EventosBucle` 0); (b) tap (160,112) +
  `insertText:` equivalente sobre la HABILITADA ⇒ el texto
  cambia exactamente a «Hola!» por getter y su marca «DOS»
  exactamente una vez (delta total tap+insert == 1 asertado).
  Determinismo: dos regeneraciones seguidas dejan el árbol
  limpio y el mismo sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit37.json` → `200 2084`.
  - Nota de entorno: el disco estaba al 100 % (151M libres) y
    se liberó con `go clean -cache` sin borrar temporales
    ajenos.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit37B104 -v ./maquina/
    === RUN   TestDemoUIKit37B104
        uikit37_demo_b104_test.go:106: uikit37-demo: ventana=0x4000 uno=0x4004@0x8230 off dos=0x410C@0x8240 on ambos=Hola
        uikit37_demo_b104_test.go:165: uikit37-taps: deshabilitada sin cambio ni marca; habilitada Hola! con DOS una vez
    --- PASS: TestDemoUIKit37B104 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\n' http://127.0.0.1:8773/demos/uikit37.json
    200 2084
    $ sha256sum web/demos/uikit37.json
    35f5f5e18cbf7acbbcfeef7daa6c661add78be75b95520000b2f4a6892a39eb8  web/demos/uikit37.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.363s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B105 (2026-12-11, misma rama, sin push; commits
  `640394b` modelo, `aa26fc0` tests —este handoff va en el
  siguiente). Flag `enabled` de `UIPickerView` sobre su
  superficie existente (componentes/filas por
  `setComponentTitles:`, selección por gesto con tracking de
  began —began/moved no aplican, ended según su punto— disparando
  `pickerView:didSelectRow:inComponent:` solo si la fila cambia),
  reutilizando los patrones
  B89/B91-condición/B93/B95/B97/B99/B101/B103 distinguidos por
  clase del receptor en el caso existente, sin camino paralelo:
  `setEnabled:` (bool r2, ≠0 habilita) e `isEnabled` (bool 0/1
  en r0) **solo para UIPickerView** en esta tarea (UIDatePicker
  y los ya cubiertos en sus propias tareas no cambian y su
  enabled no se afirma).
  - MECÁNICA EXACTA DEL DEFECTO: flag interno invertido
    (`PickerDeshabilitado`, cero = habilitado). La vista del
    picker NO nace en `alloc` (ese caso solo crea estado para
    recognizers/botón/stepper; la del picker es perezosa vía
    `obtenerVista` en init/`setComponentTitles:`/`setDelegate:`),
    así que el defecto TRUE vale por valor cero y el getter sin
    vista devuelve true sin crearla (fijado por test: getter
    tras alloc a secas ⇒ true y ninguna vista nueva observable).
    Flag por objeto sin contagio entre pickers, round-trip con
    basura ≠0 incluido.
  - SEMÁNTICA (fijada por test en AMBAS componentes): con false
    los taps completos no capturan (el candidato los salta), no
    cambian la selección (getter `selectedRow:inComponent:`
    antes/después y también intermedio entre componentes) ni
    despachan `didSelectRow:` (delta `EventosBucle` 0; único
    evento cubierto hoy), con continuación normal observable
    (vista genérica 0x7102/0x7100). Lo programático
    (`selectRow:inComponent:animated:`) sigue funcionando
    deshabilitado sin disparar el delegate, declarado UIKit
    (enabled bloquea la interacción por gesto, no el setter).
    Rehabilitar con `setEnabled:1` restaura la selección con
    dispatch exactamente una vez por tap en cada componente
    (delta == 1 asertado por tap, fila en R3 y componente en
    [sp] capturados como en B35). Disable a mitad de gesto
    (began habilitado → `setEnabled:0` → ended) sin selección
    ni dispatch y captura limpia, tap posterior tampoco hasta
    rehabilitar (que restaura con dispatch una vez). Un picker
    deshabilitado SUPERPUESTO sobre un botón habilitado NO lo
    bloquea: el botón despacha igual debajo (delta total del
    tap == 1, solo el botón; fijado por test). Precedencia del
    picker intacta (tras Segmentado en la cadena existente).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor solo distingue filas/selección; no se inventa ningún
    gris); el dispatch es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPickerEnabled' -v ./maquina/
    === RUN   TestPickerEnabledRoundTripB105
        picker_enabled_b105_test.go:88: picker-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestPickerEnabledRoundTripB105 (0.00s)
    === RUN   TestPickerEnabledDeshabilitadoB105
        picker_enabled_b105_test.go:194: picker-enabled-servicio: deshabilitado sin selección ni dispatch en ambas componentes; rehabilitado una vez por tap
    --- PASS: TestPickerEnabledDeshabilitadoB105 (0.00s)
    === RUN   TestPickerEnabledMitadVecinoB105
        picker_enabled_b105_test.go:281: picker-enabled-mitad-vecino: mitad sin selección ni dispatch y superpuesto no bloquea al botón
    --- PASS: TestPickerEnabledMitadVecinoB105 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.211s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B106 (2026-12-11, misma rama, sin push; commits
  `03d294d` escena 38 generador+JSON, `d40ffb2` test —este
  handoff va en el siguiente). Trigésima octava escena web
  ejecutable con picker deshabilitado
  `web/demos/uikit38.json` (bundle `demo.nucleo.uikit38`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit38.json`, 3912 B, sha256 nuevo
  `96530963…8857d9e418`), generada por
  `cmd/genbin/uikit38.go` reutilizando el mini-ensamblador y los
  campos `clases`/`metodos`, patrón de las escenas
  habilitado/deshabilitado previas (escenas 1–37 y demás fixtures
  de genbin byte a byte intactos: árbol limpio tras regenerar dos
  veces). Mapa: el ARM de la demo crea por `_objc_msgSend`
  (svc #7) la ventana clave visible y DOS `UIPickerView`
  disjuntos (20,20,280,120) y (20,170,280,120), cada uno con
  componentes 2×3 vía `setComponentTitles:` (NSArray de NSArray
  de NSString creados por la demo con
  `[NSString stringWithUTF8String:]`, superficie B35/B105 —los
  títulos se asertan por valor en el test), selección inicial
  fila 0 de ambas componentes vía
  `selectRow:inComponent:animated:` programático (sin dispatch)
  y un delegate real creado por la demo (clases
  `DelegadoUno`/`DelegadoDos`) con
  `pickerView:didSelectRow:inComponent:` exacto registrado en
  `metodos` bajo su clase, IMPs ARM reales que marcan
  «UNO»/«DOS» vía `_NSLog`; DESHABILITA el primero con
  `setEnabled:0` desde la propia demo — semántica exacta de
  B105 (solo-UIPickerView; el otro queda en su defecto true por
  valor cero). Componentes: anchoComp=140 (borde x=160),
  altoFilaPicker=36. Test por la vía real
  (`TestDemoUIKit38B106`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque): `isEnabled`/selección por getters svc #7 de ambos
  objetos reales = false/0-0 y true/0-0; (a) taps completos en
  AMBAS componentes del DESHABILITADO (comp0 fila2 (60,110) y
  comp1 fila1 (200,74)) ⇒ sin captura, sin cambio de selección
  (getter inalterado también intermedio entre componentes), sin
  marca y con la cadena normal observable (delta
  `EventosBucle` 0); (b) tap en la OTRA componente del
  HABILITADO (comp1 fila1 (200,224)) ⇒ la selección cambia
  exactamente a fila1/comp1 por getter (R3=1, [sp]=1 capturados
  antes de cerrar el evento) y su marca «DOS» exactamente una
  vez (delta total del tap == 1 asertado). Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit38.json` → `200 3912`.
  - Nota de arnés (declarada): el IMP del delegate del picker
    queda en curso tras `ended` por la vía directa (como en
    B35, que nunca ejecutó el IMP: solo PC/args); el test lo
    ejecuta hasta su `svc6 _NSLog` (la marca es real) y cierra
    el evento con `EventoFin` directo, patrón B35/B99. El
    retorno por Paso al stub anidado en este camino no
    restaura PC válido (evidencia en la corrida: PC se pierde
    tras 0xFFE0 y el evento no cierra) —quirk preexistente del
    camino directo, fuera del alcance de esta escena; no se
    tocó runtime.
  - Nota de entorno: el disco estaba al 100 % (134M libres) y
    se liberó con `go clean -cache` sin borrar temporales
    ajenos.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit38B106 -v ./maquina/
    === RUN   TestDemoUIKit38B106
        uikit38_demo_b106_test.go:135: uikit38-demo: ventana=0x4000 uno=0x4004@0x8550 off dos=0x463C@0x8560 on ambos=sel0/0
        uikit38_demo_b106_test.go:234: uikit38-taps: deshabilitado sin cambio ni marca en ambas componentes; habilitado fila1/comp1 con DOS una vez
    --- PASS: TestDemoUIKit38B106 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.004s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\\\n' http://127.0.0.1:8773/demos/uikit38.json
    200 3912
    $ sha256sum web/demos/uikit38.json
    96530963f374048cd3b2c6fdf91d8baa56035326a7f12bc392c0428857d9e418  web/demos/uikit38.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.418s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B107 (2026-12-11, misma rama, sin push; commits
  `2506843` modelo, `95d9576` tests —este handoff va en el
  siguiente). Flag `enabled` de `UITextField` sobre su superficie
  existente (sin foco por tap en este modelo: la edición llega
  por `insertText:`/`deleteBackward:` al final del texto, B29/B31
  generalizado también a search bar en B56; el tap cae a la
  cadena genérica en ambos estados), reutilizando los patrones
  B89/B91-condición/B93/B95/B97/B99/B101/B103/B105 distinguidos
  por clase del receptor en el caso existente, sin camino
  paralelo: `setEnabled:` (bool r2, ≠0 habilita) e `isEnabled`
  (bool 0/1 en r0) **solo para UITextField** en esta tarea
  (UITextView y los ya cubiertos en sus propias tareas no
  cambian y su enabled no se afirma).
  - MECÁNICA EXACTA DEL DEFECTO (contrastada en esta clase, no
    copiada): flag interno invertido (`CampoDeshabilitado`,
    cero = habilitado, en `frameworks.go` junto a
    Placeholder/Secure de B12). La vista del campo NO nace en
    `alloc` (`dyld.go` caso `alloc`: solo recognizers, botón y
    stepper crean estado ahí —stepper es la única vista que
    nace en alloc, B32-condiciones—; la del campo es perezosa
    vía `obtenerVista` en init/`setText:`/`insertText:`), así
    que el defecto TRUE vale por valor cero y el getter sin
    vista devuelve true sin crearla (fijado por test: getter
    tras alloc a secas ⇒ true y ninguna vista nueva observable).
    Flag por objeto sin contagio entre campos, round-trip con
    basura ≠0 incluido.
  - SEMÁNTICA (fijada por test): con false, el tap completo no
    gana foco/edición (en este modelo el tap no enfoca en
    ningún estado: observable de texto inalterado por getter
    antes/después en ambos) y la edición por runas
    (`insertText:` Y `deleteBackward:`) NO cambia el texto
    (getter tras cada una, no solo ausencia de marca). EVENTOS
    CUBIERTOS, declarados por nombre: **ninguno hoy** —esta
    superficie NO modela delegate de edición del UITextField
    (sin `textField:didChange`-equivalente ni control events;
    a diferencia de UISearchBar B56, no hay IMP que disparar):
    delta `EventosBucle` 0 en ambos estados y sin evento
    abierto, fijado por test. Continuación normal observable
    (vista genérica 0x7102/0x7100). Rehabilitar con
    `setEnabled:1` restaura la edición con su efecto
    exactamente una vez por operación (getter exacto: insert
    «!» una sola vez ⇒ «Hola!», delete una sola runa ⇒ «Hola»;
    delta `EventosBucle` sigue 0 porque no hay dispatch
    modelado, declarado). Disable a mitad de gesto (began
    habilitado → `setEnabled:0` → ended + intento de edición)
    sin edición ni dispatch, tap posterior tampoco hasta
    rehabilitar (que restaura una vez). Un campo deshabilitado
    SUPERPUESTO sobre un botón habilitado NO lo bloquea: el
    botón despacha igual debajo (delta total del tap == 1,
    solo el botón; fijado por test). Precedencia del campo
    intacta (sin candidato propio en la cadena: el tap siempre
    fue genérico; la edición es por selector, no por gesto).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor del campo solo distingue texto/placeholder/secure;
    no lee el flag y no se inventa ningún gris); el getter es
    la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTextFieldEnabled' -v ./maquina/
    === RUN   TestTextFieldEnabledRoundTripB107
        textfield_enabled_b107_test.go:95: textfield-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestTextFieldEnabledRoundTripB107 (0.00s)
    === RUN   TestTextFieldEnabledDeshabilitadoB107
        textfield_enabled_b107_test.go:169: textfield-enabled-servicio: deshabilitado sin edición ni dispatch; rehabilitado efecto una vez
    --- PASS: TestTextFieldEnabledDeshabilitadoB107 (0.00s)
    === RUN   TestTextFieldEnabledMitadVecinoB107
        textfield_enabled_b107_test.go:241: textfield-enabled-mitad-vecino: mitad sin edición ni dispatch y superpuesto no bloquea al botón
    --- PASS: TestTextFieldEnabledMitadVecinoB107 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.504s
    ok  \tnucleo/loader\t0.004s
    ```

- Entrega B108 (2026-12-11, misma rama, sin push; commits
  `fe35eae` escena 39 generador+JSON, `94d4e05` test —este
  handoff va en el siguiente). Trigésima novena escena web
  ejecutable con campo deshabilitado
  `web/demos/uikit39.json` (bundle `demo.nucleo.uikit39`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit39.json`, 1567 B, sha256 nuevo
  `a42a67e5…81d1299a9d`), generada por
  `cmd/genbin/uikit39.go` reutilizando el mini-ensamblador y el
  campo `clases`, patrón de las escenas habilitado/deshabilitado
  previas (escenas 1–38 y demás fixtures de genbin byte a byte
  intactos: árbol limpio tras regenerar dos veces). Mapa: el ARM
  de la demo crea por `_objc_msgSend` (svc #7) la ventana clave
  visible y DOS `UITextField` disjuntos (20,20,280,44) y
  (20,90,280,44), cada uno con texto inicial «Hola» vía
  `setText:` (NSString creado por la demo con
  `[NSString stringWithUTF8String:]`, vía B31/B56) y DESHABILITA
  el primero con `setEnabled:0` desde la propia demo —
  semántica exacta de B107 (solo-UITextField; el otro queda en
  su defecto true por valor cero). **Sin delegate ni `metodos`**
  (esta superficie NO modela delegate de edición del campo,
  declarado en B107: no se inventa ningún IMP que el HLE no
  despache; la evidencia de la escena es el getter de texto).
  Test por la vía real (`TestDemoUIKit39B108`: loader JSON →
  `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva` —
  promoción V5 en el primer toque): `isEnabled`/texto por
  getters svc #7 de ambos objetos reales = false/«Hola» y
  true/«Hola»; (a) tap (160,42) + `insertText: «!»` +
  `deleteBackward:` sobre el DESHABILITADO ⇒ sin cambio de
  texto tras CADA operación (getter inalterado tras tap, tras
  insert y tras delete, no solo ausencia de evento) y con la
  cadena normal observable (delta `EventosBucle` 0); (b) tap
  (160,112) + `insertText:` equivalente sobre el HABILITADO ⇒
  el texto cambia exactamente a «Hola!» tras un insert y la
  operación siguiente (delete) lo deja exactamente en «Hola»
  (efecto exactamente-una-vez fijado por getter, como en B107;
  delta `EventosBucle` 0 en ambos estados: sin dispatch
  modelado en esta superficie). Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit39.json` → `200 1567`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit39B108 -v ./maquina/
    === RUN   TestDemoUIKit39B108
        uikit39_demo_b108_test.go:101: uikit39-demo: ventana=0x4000 uno=0x4004 off dos=0x4108 on ambos=Hola
        uikit39_demo_b108_test.go:158: uikit39-taps: deshabilitado sin cambio tras tap/insert/delete; habilitado Hola! y vuelta a Hola una vez
    --- PASS: TestDemoUIKit39B108 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\\\n' http://127.0.0.1:8773/demos/uikit39.json
    200 1567
    $ sha256sum web/demos/uikit39.json
    a42a67e54b8882a4e43fdcdff58b6bd45754cae575cb4f507fa05c81d1299a9d  web/demos/uikit39.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.556s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B109 (2026-12-11, misma rama, sin push; commits
  `315d464` modelo, `0b337a4` tests —este handoff va en el
  siguiente). Flag `enabled` de `UITextView` sobre su superficie
  existente (sin foco por tap en este modelo: la edición llega
  por `insertText:`/`deleteBackward:` al final del texto, guarda
  generalizada B29 compartida con campo/search bar; el tap cae
  a la cadena genérica en ambos estados), reutilizando los
  patrones B89/B91-condición/B93/B95/B97/B99/B101/B103/B105/B107
  distinguidos por clase del receptor en el caso existente, sin
  camino paralelo: `setEnabled:` (bool r2, ≠0 habilita) e
  `isEnabled` (bool 0/1 en r0) **solo para UITextView** en esta
  tarea (UIDatePicker y los ya cubiertos en sus propias tareas
  no cambian y su enabled no se afirma).
  - MECÁNICA EXACTA DEL DEFECTO (contrastada EN ESTA CLASE, no
    copiada de B107): flag interno invertido
    (`TextoViewDeshabilitado`, cero = habilitado). La vista de
    texto NO nace en `alloc` (`dyld.go:735` caso `alloc`: solo
    recognizers, botón —`:754`— y stepper —`:761`, única vista
    que nace ahí— crean estado); la suya es perezosa vía
    `obtenerVista`, que en esta clase le fija además su defecto
    propio al crearla (`frameworks.go:995-996`:
    `NumeroLineas=-1` multilínea por definición; y `:971-972`
    si la clase llega tarde), en init/`setText:`/edición. Así
    el defecto TRUE vale por valor cero y el getter sin vista
    devuelve true sin crearla (fijado por test: getter tras
    alloc a secas ⇒ true y ninguna vista nueva observable).
    Flag por objeto sin contagio entre vistas, round-trip con
    basura ≠0 incluido.
  - SEMÁNTICA (fijada por test): con false, el tap completo no
    gana foco/edición (en este modelo el tap no enfoca en
    ningún estado: observable de texto inalterado por getter
    en ambos) y la edición por runas (`insertText:` Y
    `deleteBackward:`) NO cambia el texto (getter tras cada
    una, no solo ausencia de marca). EVENTOS, declarados por
    nombre tras grep del modelo: **ninguno hoy** —no existe
    campo delegado de UITextView en `VistaUI` (los campos son
    Tabla/Coleccion/Picker/Buscador/Tab), ni rama
    `setDelegate:` para esta clase (`dyld.go` caso
    `setDelegate:`: Tab/Tabla/Coleccion/Picker/SearchBar/
    Alerta únicamente), ni rama `addTarget:` (solo
    botón/switch/slider/stepper/segmentado/pagecontrol): sin
    delegate de edición ni control events modelados para
    UITextView. Delta `EventosBucle` 0 en ambos estados y sin
    evento abierto, fijado por test, con continuación normal
    observable (vista genérica 0x7102/0x7100). Rehabilitar con
    `setEnabled:1` restaura la edición con efecto exactamente
    una vez por operación (getter exacto: insert «!» una sola
    vez ⇒ «Hola!», delete una sola runa ⇒ «Hola»). Disable a
    mitad de gesto (began habilitado → `setEnabled:0` → ended
    + intento de edición) sin edición ni dispatch, tap
    posterior tampoco hasta rehabilitar (que restaura una
    vez). Una vista deshabilitada SUPERPUESTA sobre un botón
    habilitado NO lo bloquea: el botón despacha igual debajo
    (delta total del tap == 1, solo el botón; fijado por test).
    Precedencia intacta (sin candidato propio en la cadena).
  - SOLAPE DE SUPERFICIE (declarado): la guarda de edición hoy
    es compartida UITextView/UITextField/UISearchBar
    (`dyld.go:863` insert / `:890` delete para esta clase); la
    guarda por clase UITextView va DESPUÉS de las de search
    bar (B103) y campo (B107), que quedan intactas —evidencia:
    suites `TestSearchBarEnabled`/`TestTextFieldEnabled`/
    `TestBuscador` verdes en la regresión y gate completo en
    HEAD (abajo).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor de la vista solo distingue texto/multilínea; no lee
    el flag y no se inventa ningún gris); el getter es la
    evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTextFieldEnabled|TestSearchBarEnabled|TestTextView|TestTextField|TestBuscador' ./maquina/
    ok  \tnucleo/maquina\t0.018s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestTextViewEnabled' -v ./maquina/
    === RUN   TestTextViewEnabledRoundTripB109
        textview_enabled_b109_test.go:95: textview-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestTextViewEnabledRoundTripB109 (0.00s)
    === RUN   TestTextViewEnabledDeshabilitadoB109
        textview_enabled_b109_test.go:169: textview-enabled-servicio: deshabilitado sin edición ni dispatch; rehabilitado efecto una vez
    --- PASS: TestTextViewEnabledDeshabilitadoB109 (0.00s)
    === RUN   TestTextViewEnabledMitadVecinoB109
        textview_enabled_b109_test.go:241: textview-enabled-mitad-vecino: mitad sin edición ni dispatch y superpuesta no bloquea al botón
    --- PASS: TestTextViewEnabledMitadVecinoB109 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.335s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B110 (2026-12-11, misma rama, sin push; commits
  `0812956` escena 40 generador+JSON, `13698d0` test —este
  handoff va en el siguiente). Cuadragésima escena web
  ejecutable con vista de texto deshabilitada
  `web/demos/uikit40.json` (bundle `demo.nucleo.uikit40`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit40.json`, 1566 B, sha256 nuevo
  `ac2a90b2…beadc588`), generada por `cmd/genbin/uikit40.go`
  reutilizando el mini-ensamblador y el campo `clases`, patrón
  de las escenas habilitado/deshabilitado previas (escenas 1–39
  y demás fixtures de genbin byte a byte intactos: árbol limpio
  tras regenerar dos veces). Mapa: el ARM de la demo crea por
  `_objc_msgSend` (svc #7) la ventana clave visible y DOS
  `UITextView` disjuntos (20,20,280,120) y (20,170,280,120)
  (multilínea en este modelo: `NumeroLineas=-1` desde
  `obtenerVista`, B28 —asertado en el test—), cada uno con texto
  inicial «Hola» vía `setText:` (NSString creado por la demo
  con `[NSString stringWithUTF8String:]`, vía B28/B56) y
  DESHABILITA la primera con `setEnabled:0` desde la propia
  demo — semántica exacta de B109 (solo-UITextView; la otra
  queda en su defecto true por valor cero). **Sin delegate ni
  `metodos`** (declarado en B109: sin rama `setDelegate:`/
  `addTarget:` para esta clase; no se inventa ningún IMP que
  el HLE no despache; la evidencia es el getter de texto).
  Test por la vía real (`TestDemoUIKit40B110`: loader JSON →
  `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva` —
  promoción V5 en el primer toque): `isEnabled`/texto por
  getters svc #7 de ambos objetos reales = false/«Hola» y
  true/«Hola»; (a) tap (160,80) + `insertText: «!»` +
  `deleteBackward:` sobre la DESHABILITADA ⇒ sin cambio de
  texto tras CADA operación (getter inalterado tras tap, tras
  insert y tras delete, no solo ausencia de evento) y con la
  cadena normal observable (delta `EventosBucle` 0); (b) tap
  (160,230) + `insertText:` equivalente sobre la HABILITADA ⇒
  el texto cambia exactamente a «Hola!» tras un insert y la
  operación siguiente (delete) lo deja exactamente en «Hola»
  (efecto exactamente-una-vez por getter, como en B109; delta
  `EventosBucle` 0 en ambos estados: sin dispatch modelado en
  esta superficie). Determinismo: dos regeneraciones seguidas
  dejan el árbol limpio y el mismo sha256. Servida en el 8773
  (sigue vivo): `curl …/demos/uikit40.json` → `200 1566`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit40B110 -v ./maquina/
    === RUN   TestDemoUIKit40B110
        uikit40_demo_b110_test.go:106: uikit40-demo: ventana=0x4000 uno=0x4004 off dos=0x4108 on ambos=Hola
        uikit40_demo_b110_test.go:163: uikit40-taps: deshabilitada sin cambio tras tap/insert/delete; habilitada Hola! y vuelta a Hola una vez
    --- PASS: TestDemoUIKit40B110 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\\\n' http://127.0.0.1:8773/demos/uikit40.json
    200 1566
    $ sha256sum web/demos/uikit40.json
    ac2a90b2d651d5ad565d52f98b8403550422ad659eed2d5df37c5017beadc588  web/demos/uikit40.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.426s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B111 (2026-12-11, misma rama, sin push; commits
  `932e471` modelo, `9292f8c` tests —este handoff va en el
  siguiente). Flag `enabled` de `UIDatePicker` sobre su
  superficie real B76 (solo setters/getters de modo cuenta
  atrás y duración: `setDatePickerMode:`/`datePickerMode`,
  `setCountDownDuration:`/`countDownDuration`; sin ruedas ni
  NSDate —`date`/`minimumDate`/`maximumDate`/`setDate:` fuera
  de alcance desde B76—), reutilizando los patrones
  B89/B91-condición/B93/B95/B97/B99/B101/B103/B105/B107/B109
  distinguidos por clase del receptor en el caso existente,
  sin camino paralelo: `setEnabled:` (bool r2, ≠0 habilita) e
  `isEnabled` (bool 0/1 en r0) **solo para UIDatePicker** en
  esta tarea (los ya cubiertos no cambian y su enabled no se
  afirma). UIDatePicker NO reuse la maquinaria de UIPickerView
  (B105): sin candidato de gestos, sin `PickerComponentes`, sin
  delegate — familia picker en nombre, superficie distinta en
  código; la guarda B105 (`pickerCandidato`/`aplicarPicker`)
  queda intacta (suites cruzadas abajo).
  - MECÁNICA EXACTA DEL DEFECTO (contrastada EN ESTA CLASE):
    flag interno invertido (`FechaDeshabilitado`,
    `frameworks.go:690`, cero = habilitado). La vista NO nace
    en `alloc` (`dyld.go:735` caso `alloc`: solo recognizers,
    botón y stepper crean estado ahí) y `obtenerVista` NO le
    fija defectos propios al crearla (sin rama UIDatePicker en
    la creación: modo/duración 0 por valor cero, como ya leían
    los getters sin vista de B76), así que el defecto TRUE
    vale por valor cero y el getter sin vista devuelve true
    sin crearla (fijado por test: getter tras alloc a secas ⇒
    true y ninguna vista nueva observable; modo/duración por
    defecto 0/0 asertados). Flag por objeto sin contagio entre
    date pickers, round-trip con basura ≠0 incluido.
  - SEMÁNTICA (fijada por test sobre la interacción que la
    superficie YA cubre): sin candidato de gestos el tap no
    interactúa en ningún estado (genérica 0x7102/0x7100,
    valores intactos en ambos —declarado, sin foco ni
    captura—). Los setters de modo/duración son el único
    camino de mutación modelado y por tanto la interacción
    cubierta: con false NO mutan (getter `datePickerMode`/
    `countDownDuration` inalterado tras CADA setter, leído por
    dispatch real; guardas `dyld.go:2093`/`:2111` con Diag
    visible) —se afirma y fija por test que ESTOS setters no
    aplican deshabilitado en este modelo (el `setDate:` real
    de UIKit no está modelado: fuera de alcance, sin afirmar).
    EVENTOS declarados por nombre tras grep: **ninguno hoy**
    —sin campo delegado en `VistaUI`, sin rama `setDelegate:`
    ni `addTarget:` para UIDatePicker, sin dispatch alguno—:
    delta `EventosBucle` 0 en ambos estados y sin evento
    abierto, con continuación normal observable. Rehabilitar
    con `setEnabled:1` restaura cada setter con efecto
    exactamente una vez (getter exacto: modo 1, duración 60).
    Disable a mitad de gesto (began → `setEnabled:0` → ended
    + intento de setter) sin mutación ni dispatch, tap
    posterior tampoco hasta rehabilitar (que restaura una
    vez). Un date picker deshabilitado SUPERPUESTO sobre un
    botón habilitado NO lo bloquea: el botón despacha igual
    debajo (delta total del tap == 1, solo el botón; fijado
    por test) y sus valores quedan intactos. Precedencia
    intacta (sin candidato propio en la cadena en ningún
    estado).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor del date picker es el compartido de B76 por rect;
    no lee el flag y no se inventa ningún gris); los getters
    son la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPickerEnabled|TestDatePicker' -v ./maquina/
    === RUN   TestDatePickerDefectoRoundTripB76
    --- PASS: TestDatePickerDefectoRoundTripB76 (0.00s)
    === RUN   TestDatePickerClampIndependenciaB76
    --- PASS: TestDatePickerClampIndependenciaB76 (0.00s)
    === RUN   TestDatePickerPintadoSinFrameB76
    --- PASS: TestDatePickerPintadoSinFrameB76 (0.00s)
    === RUN   TestDatePickerEnabledRoundTripB111
        datepicker_enabled_b111_test.go:97: datepicker-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestDatePickerEnabledRoundTripB111 (0.00s)
    === RUN   TestDatePickerEnabledDeshabilitadoB111
        datepicker_enabled_b111_test.go:177: datepicker-enabled-servicio: deshabilitado sin mutación ni dispatch; rehabilitado efecto una vez por setter
    --- PASS: TestDatePickerEnabledDeshabilitadoB111 (0.00s)
    === RUN   TestDatePickerEnabledMitadVecinoB111
        datepicker_enabled_b111_test.go:251: datepicker-enabled-mitad-vecino: mitad sin mutación ni dispatch y superpuesto no bloquea al botón
    --- PASS: TestDatePickerEnabledMitadVecinoB111 (0.00s)
    === RUN   TestPickerEnabledRoundTripB105
    --- PASS: TestPickerEnabledRoundTripB105 (0.00s)
    === RUN   TestPickerEnabledDeshabilitadoB105
    --- PASS: TestPickerEnabledDeshabilitadoB105 (0.00s)
    === RUN   TestPickerEnabledMitadVecinoB105
    --- PASS: TestPickerEnabledMitadVecinoB105 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.009s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.294s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B112 (2026-12-11, misma rama, sin push; commits
  `65e7df5` escena 41 generador+JSON, `a5df3f4` test —este
  handoff va en el siguiente). Cuadragésima primera escena web
  ejecutable con date picker deshabilitado
  `web/demos/uikit41.json` (bundle `demo.nucleo.uikit41`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit41.json`, 1528 B, sha256 nuevo
  `28d6d7b3…107a920b`), generada por `cmd/genbin/uikit41.go`
  reutilizando el mini-ensamblador y el campo `clases`, patrón
  de las escenas habilitado/deshabilitado previas (escenas 1–40
  y demás fixtures de genbin byte a byte intactos: árbol limpio
  tras regenerar dos veces). Mapa: el ARM de la demo crea por
  `_objc_msgSend` (svc #7) la ventana clave visible y DOS
  `UIDatePicker` disjuntos (20,20,280,120) y (20,170,280,120),
  cada uno con modo cuenta atrás (3) y duración (3600) fijados
  desde la demo SOLO con los selectores de la superficie
  B76/B111 (`setDatePickerMode:`/`setCountDownDuration:`) y
  DESHABILITA el primero con `setEnabled:0` DESPUÉS de fijar
  sus valores — orden obligado en este modelo (declarado):
  deshabilitar antes bloquearía sus propios setters por la
  guarda B111, así que los valores distinguibles se fijan
  primero y se leen tras deshabilitar. Semántica exacta de
  B111 (solo-UIDatePicker; el otro queda en su defecto true
  por valor cero; sin candidato de gestos ni delegate en esta
  superficie: la escena no registra `metodos` y prueba los
  setters por getters). Test por la vía real
  (`TestDemoUIKit41B112`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque): `isEnabled`/modo/duración por getters svc #7 de
  ambos objetos reales = false/3/3600 y true/3/3600; (a) tap
  (160,80) + setters a modo 1/duración 60 sobre el
  DESHABILITADO ⇒ sin mutación tras CADA setter (getters
  inalterados 3/3600), cadena normal observable (delta
  `EventosBucle` 0; sin candidato el tap es genérico en ambos
  estados, declarado); (b) tap (160,230) + setters equivalentes
  sobre el HABILITADO ⇒ modo y duración cambian exactamente
  a 1 y 60 tras cada setter (efecto exactamente-una-vez por
  getter, como en B111; delta `EventosBucle` 0 en ambos
  estados: sin dispatch modelado en esta superficie).
  Determinismo: dos regeneraciones seguidas dejan el árbol
  limpio y el mismo sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit41.json` → `200 1528`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit41B112 -v ./maquina/
    === RUN   TestDemoUIKit41B112
        uikit41_demo_b112_test.go:109: uikit41-demo: ventana=0x4000 uno=0x4004 off dos=0x4008 on ambos=3/3600
        uikit41_demo_b112_test.go:169: uikit41-taps: deshabilitado sin mutación tras tap/setters; habilitado 1/60 exactos una vez
    --- PASS: TestDemoUIKit41B112 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\\\n' http://127.0.0.1:8773/demos/uikit41.json
    200 1528
    $ sha256sum web/demos/uikit41.json
    28d6d7b3629537de1cb59ee8357ebffbf3e0b7b4d9ef4fd52351a35b107a920b  web/demos/uikit41.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.300s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B113 (2026-12-11, misma rama, sin push; commits
  `2429f11` modelo, `942cb16` tests —este handoff va en el
  siguiente). Flag `enabled` de `UIRefreshControl` sobre su
  superficie real B74 (`setAttributedTitle:`/`attributedTitle`
  con el título como NSString en el mismo slot —sin clase
  `NSAttributedString` en el catálogo, declarado—,
  `beginRefreshing`/`endRefreshing`/`isRefreshing`; el gesto
  de scroll que lo dispararía en iOS real y su adjunción a un
  `UIScrollView` quedaron fuera de alcance en B74), reutilizando
  los patrones
  B89/B91-condición/B93/B95/B97/B99/B101/B103/B105/B107/B109/B111
  distinguidos por clase del receptor en el caso existente,
  sin camino paralelo: `setEnabled:` (bool r2, ≠0 habilita) e
  `isEnabled` (bool 0/1 en r0) **solo para UIRefreshControl**
  en esta tarea (los ya cubiertos no cambian y su enabled no
  se afirma).
  - MECÁNICA EXACTA DEL DEFECTO (contrastada EN ESTA CLASE):
    flag interno invertido (`RefrescoDeshabilitado`,
    `frameworks.go:682` junto a TituloAtr/Refrescando de B74,
    cero = habilitado). La vista NO nace en `alloc` (`dyld.go`
    caso `alloc`: solo recognizers, botón y stepper crean
    estado ahí) y `obtenerVista` NO le fija defectos propios
    al crearla (sin rama UIRefreshControl en la creación:
    `Refrescando` false por valor cero, como ya leía el getter
    `isRefreshing` sin vista de B74), así que el defecto TRUE
    vale por valor cero y el getter sin vista devuelve true
    sin crearla (fijado por test: getter tras alloc a secas ⇒
    true y ninguna vista nueva observable; `isRefreshing`
    false por defecto en ambos asertado). Flag por objeto sin
    contagio entre refresh controls, round-trip con basura
    ≠0 incluido.
  - SEMÁNTICA (fijada por test sobre la interacción que la
    superficie YA cubre): sin gesto modelado el tap no
    interactúa en ningún estado (genérica 0x7102/0x7100,
    estado intacto en ambos —declarado—). `beginRefreshing`
    es el único inicio modelado: con false NO inicia
    (`isRefreshing` por getter inalterado tras el intento,
    leído por dispatch real; guarda `dyld.go:2603` con Diag
    visible) —patrón B111: hecho de este modelo fijado por
    test, sin afirmar semántica UIKit general del gesto de
    scroll (no modelado)—. EVENTOS declarados por nombre tras
    grep: **ninguno hoy** —sin campo delegado en `VistaUI`,
    sin rama `setDelegate:`/`addTarget:` para esta clase, sin
    dispatch alguno en begin/end—: delta `EventosBucle` 0 en
    ambos estados y sin evento abierto, con continuación
    normal observable. Lo programático de configuración sigue
    deshabilitado (declarado y fijado): `setAttributedTitle:`
    fija el título (identidad leída por `attributedTitle`) y
    `endRefreshing` para un refresco en curso también
    deshabilitado (parar siempre funciona, fijado). Rehabilitar
    con `setEnabled:1` restaura el inicio con efecto
    exactamente una vez observable (`isRefreshing` true por
    getter). Disable a mitad de gesto (began → `setEnabled:0`
    → ended + intento de begin) sin inicio ni dispatch, tap
    posterior tampoco hasta rehabilitar (que restaura una
    vez). Un refresh deshabilitado SUPERPUESTO sobre un botón
    habilitado NO lo bloquea: el botón despacha igual debajo
    (delta total del tap == 1, solo el botón; fijado por test)
    y su estado queda intacto. Precedencia intacta (sin
    candidato propio en la cadena en ningún estado).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor distingue solo pista/`#on` por el estado
    `Refrescando` de B74; no lee el flag y no se inventa ningún
    gris); el getter es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestRefreshEnabled' -v ./maquina/
    === RUN   TestRefreshEnabledRoundTripB113
        refreshcontrol_enabled_b113_test.go:94: refresh-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestRefreshEnabledRoundTripB113 (0.00s)
    === RUN   TestRefreshEnabledDeshabilitadoB113
        refreshcontrol_enabled_b113_test.go:176: refresh-enabled-servicio: deshabilitado sin inicio ni dispatch; rehabilitado inicia una vez y end para siempre
    --- PASS: TestRefreshEnabledDeshabilitadoB113 (0.00s)
    === RUN   TestRefreshEnabledMitadVecinoB113
        refreshcontrol_enabled_b113_test.go:249: refresh-enabled-mitad-vecino: mitad sin inicio ni dispatch y superpuesto no bloquea al botón
    --- PASS: TestRefreshEnabledMitadVecinoB113 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.380s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B114 (2026-12-11, misma rama, sin push; commits
  `e52fbb3` escena 42 generador+JSON, `4b206c9` test —este
  handoff va en el siguiente). Cuadragésima segunda escena web
  ejecutable con refresh deshabilitado
  `web/demos/uikit42.json` (bundle `demo.nucleo.uikit42`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit42.json`, 1610 B, sha256 nuevo
  `9482edda…579e8db135`), generada por `cmd/genbin/uikit42.go`
  reutilizando el mini-ensamblador y el campo `clases`, patrón
  de las escenas habilitado/deshabilitado previas (escenas 1–41
  y demás fixtures de genbin byte a byte intactos: árbol limpio
  tras regenerar dos veces). Mapa: el ARM de la demo crea por
  `_objc_msgSend` (svc #7) la ventana clave visible y DOS
  `UIRefreshControl` disjuntos (20,20,280,36) y (20,90,280,36)
  hijos de la ventana (estructura de la escena 23/B75: el
  refresh standalone hijo de ventana es lo que el HLE ya monta
  desde código demo, sin scroll anidado), cada uno con título
  «Actualizando» fijado desde la demo vía `setAttributedTitle:`
  (NSString creado por la demo con
  `[NSString stringWithUTF8String:]`, superficie B74) y
  DESHABILITA el primero con `setEnabled:0` desde la propia
  demo DESPUÉS de fijar ambos títulos — orden declarado (en
  B113 la configuración programática sigue deshabilitado: el
  título fijado antes o después aplicaría igual, pero la
  escena fija primero por claridad). Semántica exacta de B113
  (solo-UIRefreshControl; el otro queda en su defecto true por
  valor cero; sin delegate ni `metodos`: esta superficie no
  despacha IMPs para esta clase; la evidencia es el getter
  `isRefreshing` —y el título por `attributedTitle`—). Test
  por la vía real (`TestDemoUIKit42B114`: loader JSON →
  `Ejecutar`, sin montar HLE a mano ni fijar `UIActiva` —
  promoción V5 en el primer toque): `isEnabled`/`isRefreshing`/
  título por getters svc #7 de ambos objetos reales =
  false/false/«Actualizando» y true/false/«Actualizando»;
  (a) tap (160,38) + `beginRefreshing` sobre el DESHABILITADO
  ⇒ sin inicio (`isRefreshing` inalterado tras tap y tras el
  intento de begin), cadena normal observable (delta
  `EventosBucle` 0; tap genérico sin candidato en ambos
  estados, declarado); (b) tap (160,108) + `beginRefreshing`
  equivalente sobre el HABILITADO ⇒ `isRefreshing` exactamente
  true tras un begin (efecto exactamente-una-vez observable
  por getter, como en B113) y su configuración sigue (título
  «Actualizando» por getter intacto; delta `EventosBucle` 0
  en ambos estados: sin dispatch modelado en esta superficie).
  Determinismo: dos regeneraciones seguidas dejan el árbol
  limpio y el mismo sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit42.json` → `200 1610`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit42B114 -v ./maquina/
    === RUN   TestDemoUIKit42B114
        uikit42_demo_b114_test.go:121: uikit42-demo: ventana=0x4000 uno=0x4004 off dos=0x4108 on ambos=Actualizando/no-refrescando
        uikit42_demo_b114_test.go:173: uikit42-taps: deshabilitado sin inicio tras tap/begin; habilitado true una vez con titulo intacto
    --- PASS: TestDemoUIKit42B114 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\\\n' http://127.0.0.1:8773/demos/uikit42.json
    200 1610
    $ sha256sum web/demos/uikit42.json
    9482edda9b9160853d3601d195303ad2c1d8e701a09e86905f1acf579e8db135  web/demos/uikit42.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.469s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B115 (2026-12-11, misma rama, sin push; commits
  `203b0f4` modelo, `83af683` tests —este handoff va en el
  siguiente). Gesto pull-to-refresh mínimo que cierra lo
  declarado fuera de alcance en B74/B113, sobre la superficie
  existente (pan de scroll B27 + refresh B74/B113), sin API de
  adjunto inventada:
  - ADJUNTO con líneas: por jerarquía existente —un
    `UIRefreshControl` con `Padre == scroll` (fijable desde
    código demo con el `addSubview:` real, que ya fija
    `Padre`/`Subvistas` en `dyld.go:2773`); helper
    `refrescoAdjunto` en `dyld.go:4627` (primero en orden
    descendente, espejo de los candidatos; 0 si no hay
    ninguno). Sin adjunto el gesto no dispara nada (fijado).
    Ningún selector nuevo: el adjunto es la jerarquía que el
    hit-test ya recorre (`botonAlcanzable`/`transformadaScrollHit`
    intactos).
  - DISPARO con líneas: en `aplicarPan` (`dyld.go:4612`), tras
    aplicar el offset B27 —condiciones acumuladas: gesto de
    pan de scroll capturado en `began` (rearme del latch en
    `dyld.go:5304`, latch `panRefrescoHecho` en
    `maquina.go:334`), `panOffY0 == 0` (desde el tope) y
    desplazamiento del dedo hacia abajo `dy >
    umbralPullRefresh` (`frameworks.go:367`,
    `umbralPullRefresh = 60` puntos, constante declarada) =>
    refresh adjunto habilitado pasa a `Refrescando=true` UNA
    vez por gesto (latch; el pan puede continuar sin
    redisparar). Espejo exacto del clamp B27: tirar hacia
    abajo desde el tope mantiene `ContentOffsetY` en 0 y el
    desplazamiento acumulado del pan es la magnitud que el
    umbral mide (declarado). `endRefreshing` apaga por getter
    y un nuevo gesto (nuevo `began`, latch rearmado) vuelve a
    disparar (fijado). El `ended` con desplazamiento también
    pasa por `aplicarPan`, así que un gesto began→ended sin
    moved intermedio también puede disparar (declarado).
  - GUARDA B113 respetada: con el refresh adjunto deshabilitado
    (`setEnabled:0`), el mismo gesto sobre-umbral NO inicia
    (getter `isRefreshing` inalterado; el latch no se pone) y
    rehabilitar con `setEnabled:1` restaura el disparo en el
    siguiente gesto (fijado). Sin manifiesto de eventos:
    EVENTOS declarados por nombre tras grep —**ninguno hoy**
    (sin campo delegado de refresh ni de scroll para este
    gesto, sin ramas `setDelegate:`/`addTarget:` que lo
    disparen; el disparo solo fija `Refrescando` + Diag, como
    `beginRefreshing`): delta `EventosBucle` 0 en todos los
    casos fijado por test. Sin IMPs inventados.
  - LÍMITES declarados (deuda menor, patrón B99/B105): (1) el
    disparo queda fijado en la vía directa (`moved`/`ended`
    del pan); la vía idle comparte `aplicarPan` por
    construcción (la cola drena por el mismo punto de
    captura) pero no tiene test separado —sin abrir reparación
    aquí—; (2) solo desde el tope (`panOffY0==0`): un pan que
    empieza desplazado no dispara aunque tire 100px hasta 0
    (fijado); (3) el umbral se mide en desplazamiento del
    dedo, no en offset de contenido (en el tope el offset
    queda clampado a 0 por B27).
  - SIN REGRESIÓN fijada por test: pan/scroll sin refresh
    adjunto se comporta como hoy (offset clamp intacto, sin
    refresco espurio en ninguna vista); refresh standalone
    (`Padre`=ventana, como en la escena 42/B114) no se
    dispara por gestos sobre el scroll y su
    `beginRefreshing` programático B74/B113 sigue intacto;
    suites de scroll/refresh/pan verdes en el gate.
  - PINTADO: sin cambios (el refresh ya se pinta `#on` cuando
    `Refrescando`, B74; el gesto no añade distinción visual
    nueva ni gris alguno por enabled, B113 intacto).
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullRefresh' -v ./maquina/
    === RUN   TestPullRefreshUmbralB115
        pullrefresh_b115_test.go:99: pull-umbral: 40 no, 60 exacto no (estricto >60), 61 si una vez por gesto
    --- PASS: TestPullRefreshUmbralB115 (0.00s)
    === RUN   TestPullRefreshDeshabilitadoB115
        pullrefresh_b115_test.go:136: pull-deshabilitado: sin inicio deshabilitado, rehabilita dispara y end+regesto redispara
    --- PASS: TestPullRefreshDeshabilitadoB115 (0.00s)
    === RUN   TestPullRefreshSinAdjuntoB115
        pullrefresh_b115_test.go:184: pull-sin-adjunto: sin refresco espurio, standalone intacto por gesto y no-tope sin disparo
    --- PASS: TestPullRefreshSinAdjuntoB115 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.004s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.289s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B116 (2026-12-11, misma rama, sin push; commit
  `ca26f52` test —este handoff va en el siguiente; tests-only,
  sin cambio de producción). Cierra la deuda menor de B115
  (recomendación no bloqueante del crítico B115): el disparo
  pull-to-refresh por la vía ENDED, confirmado hasta hoy solo
  por lectura (`touchesEnded` con desplazamiento llama
  `aplicarPan` antes de soltar en el intercept del pan de
  scroll), queda fijado por ejecución con un test aislado
  (`TestPullRefreshEndedOnlyB116`, mismo arnés B115: scroll
  con refresh adjunto habilitado por `Padre`, desde el tope):
  gesto began→ended SIN ningún `moved` intermedio — dy=40 y
  dy=60 exacto ⇒ sin inicio (latch limpio, delta
  `EventosBucle` 0), dy=100 ⇒ `isRefreshing` true exactamente
  una vez por getter tras el ended (latch puesto) — si el
  refresco inicia sin moved, solo pudo ser la vía ended.
  Guarda B113 en ended-only fijada: el mismo gesto dy=100 con
  el adjunto deshabilitado (`setEnabled:0`) ⇒ sin inicio y
  latch limpio; rehabilitar y repetir ⇒ dispara una vez.
  El test NO reveló fallo de la vía ended (dispara como
  predecía la lectura), así que por el punto 3 del encargo NO
  se tocó producción: la deuda queda cerrada con evidencia de
  ejecución, sin arreglo por precaución. Límites asentados en
  B115 que NO entran aquí y quedan como están, sin cambios ni
  afirmaciones nuevas: idle sin test separado (comparte
  `aplicarPan` solo en ended), caso 2-adjuntos (gana máx. ID)
  y pull sobre scroll solo-X.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullRefreshEndedOnly' -v ./maquina/
    === RUN   TestPullRefreshEndedOnlyB116
        pullrefresh_ended_b116_test.go:79: pull-ended-only: dy 40/60 sin inicio, dy100 dispara por ended sin moved y guarda B113 en ended
    --- PASS: TestPullRefreshEndedOnlyB116 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.395s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B117 (2026-12-11, misma rama, sin push; commit
  `463616b` test —este handoff va en el siguiente; tests-only,
  sin cambio de producción). Cierra el último límite asentado
  de B115: el disparo pull-to-refresh por la vía IDLE/cola,
  fijado por ejecución con aislamiento demostrable
  (`TestPullRefreshIdleB117`) sin tocar producción (la vía
  idle comparte `aplicarPan` y dispara, como predecía la
  lectura; sin arreglo por precaución, patrón B116).
  - VÍA IDLE EXACTA con líneas: el gesto entero
    (began/moved/ended del pan sobre el scroll con refresh
    adjunto, desde el tope) entra SOLO por la cola FIFO
    `colaToques` (`encolarToque`, `dyld.go:4493`): el arnés
    abre primero un evento ocupado con la maquinaria real de
    eventos (`iniciarEvento` con `preserva=true`, como los
    recognizers —al cerrarlo la máquina no termina—) para que
    los `EnviarToque*` se encolen en vez de entregarse directos
    (guarda de evento activo en `enviarToqueSelector`). Drena
    `Paso` sin evento activo (`maquina.go:1107`: un toque
    encolado por paso, entregado por el mismo
    `enviarToqueSelector` —moved en `dyld.go:5312`, ended en
    `:5319`, ambos a `aplicarPan`, donde vive el hook B115—).
    Aislamiento por traza del helper: antes del drenado hay
    exactamente 3 fases en `colaToques` en orden
    began/moved/ended, `panActivo=false` y
    `Refrescando=false` (la vía directa de B115/B116 no
    intervino); el disparo ocurre al drenar en los pasos de
    `Ejecutar`, no antes.
  - RESULTADO fijado por test: dy=100 encolado ⇒ `isRefreshing`
    true exactamente una vez por getter svc #7 tras drenar
    (latch puesto); dy=40 y dy=60 exacto encolados ⇒ sin
    inicio tras drenar (latch limpio). Guarda B113 en idle:
    con el adjunto deshabilitado el mismo gesto encolado
    dy=100 ⇒ sin inicio tras drenar; rehabilitar y repetir
    por cola ⇒ dispara una vez. Delta `EventosBucle` 0 en
    idle (sin dispatch, como en B115/B116).
  - LÍMITE declarado (deuda menor restante, sin abrir
    reparación): el bloque idle de `despacharToquesUIKit`
    (ended por `tocoPendiente` consumido en idle,
    `dyld.go:7426-7431`, su `aplicarPan` en `:7428`) NO tiene
    test separado — comparte el mismo `aplicarPan` por
    construcción y la vía ejercida aquí es el drenado FIFO de
    la cola en `Paso`, que es como los toques encolados se
    entregan en este modelo—. El camino `terminada` no drena
    ítems legados de cola (solo bypass, `maquina.go:1107`
    exige máquina corriendo): hecho del modelo, no de este
    gesto. Límites de B115 que siguen asentados sin cambios
    ni afirmaciones nuevas: 2-adjuntos (gana máx. ID) y pull
    sobre scroll solo-X.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullRefreshIdle' -v ./maquina/
    === RUN   TestPullRefreshIdleB117
        pullrefresh_idle_b117_test.go:136: pull-idle: dy 40/60 encolados sin inicio, dy100 dispara tras drenar en idle y guarda B113 en idle
    --- PASS: TestPullRefreshIdleB117 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.387s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B118 (2026-12-11, misma rama, sin push; commit
  `2937bf9` tests —este handoff va en el siguiente;
  tests-only, sin cambios de producción). Caracterización por
  ejecución de los dos límites menores asentados en B115
  (`TestPullDosAdjuntosB118`/`TestPullSoloXB118`, arnés B115:
  gesto directo began→moved→ended dy=100 sobre umbral):
  - 2-ADJUNTOS — criterio real verificado en código:
    `refrescoAdjunto` ordena por dirección de objeto
    descendente (`dyld.go:4637`
    `sort.Slice(... objetos[a] > objetos[b])`), así que gana
    el MAYOR ID (el segundo `alloc`: `SiguienteObj` creciente,
    asertado en el test). (a) Ganador habilitado ⇒ dispara
    ESE (`isRefreshing` true por getter) y el perdedor queda
    intacto (false). (b) Ganador deshabilitado
    (`setEnabled:0` por svc #7) con el perdedor habilitado ⇒
    el gesto sobre umbral NO inicia ninguno (ambos false por
    getter, latch limpio): el hook solo mira al ganador, sin
    fallback al siguiente — hecho medido, sin «arreglarlo» en
    esta tarea tests-only.
  - SOLO-X — resultado MEDIDO: un scroll desplazable solo en
    X en este modelo (`ContentAncho > Rect[2]` con
    `ContentAlto <= Rect[3]`; el candidato de pan exige
    desplazable en algún eje, `scrollPanCandidato` en
    `dyld.go`) con refresh adjunto habilitado SÍ dispara con
    pan vertical dy=100 desde el tope (`isRefreshing` true por
    getter, latch puesto). Lectura del porqué: el bloque pull
    de `aplicarPan` no exige eje Y ni contenido Y desplazable
    —solo `panOffY0==0 && dy > umbralPullRefresh`— y el
    candidato solo exige algún eje; el offset Y es inerte
    (sin bloque Y en `aplicarPan` para este scroll). Hecho
    del modelo fijado como está, declarado sin afirmar el
    comportamiento UIKit para scrolls solo-X.
  - Sin regresión: las 5 suites pull previas (B115/B116/B117)
    verdes junto a las 2 nuevas (7/7 en la corrida focal) y
    gate completo en HEAD. Ningún otro límite se toca ni se
    afirma (el idle-separado sigue como en B117).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullRefresh|TestPullDosAdjuntos|TestPullSoloX' -v ./maquina/
    === RUN   TestPullRefreshUmbralB115
    --- PASS: TestPullRefreshUmbralB115 (0.00s)
    === RUN   TestPullRefreshDeshabilitadoB115
    --- PASS: TestPullRefreshDeshabilitadoB115 (0.00s)
    === RUN   TestPullRefreshSinAdjuntoB115
    --- PASS: TestPullRefreshSinAdjuntoB115 (0.00s)
    === RUN   TestPullRefreshEndedOnlyB116
    --- PASS: TestPullRefreshEndedOnlyB116 (0.00s)
    === RUN   TestPullRefreshIdleB117
    --- PASS: TestPullRefreshIdleB117 (0.00s)
    === RUN   TestPullDosAdjuntosB118
        pullrefresh_limites_b118_test.go:72: pull-2adjuntos: gana mayor ID desc; ganador off => ninguno inicia (sin fallback)
    --- PASS: TestPullDosAdjuntosB118 (0.00s)
    === RUN   TestPullSoloXB118
        pullrefresh_limites_b118_test.go:102: pull-soloX: resultado medido = dispara (hook sin exigencia de eje Y; candidato solo exige algun eje desplazable)
    --- PASS: TestPullSoloXB118 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.010s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.391s
    ok  \tnucleo/loader\t0.005s
    ```

- Entrega B119 (2026-12-11, misma rama, sin push; commits
  `700e41c` modelo, `d333140` tests —este handoff va en el
  siguiente). Flag `enabled` de `UIProgressView` (la serie
  sigue abierta: `UIActivityIndicatorView` sigue sin
  `enabled` modelado, corrección del crítico de B119)
  sobre su superficie real B51 (`setProgress:animated:` con
  float en r2 y clamp [0,1] —NaN⇒0—, getter `progress`; sin
  target/action ni eventos ya en el comentario B51), en el
  patrón exacto
  B89/B91-condición/B93/B95/B97/B99/B101/B103/B105/B107/B109/B111/B113
  distinguido por clase del receptor en el caso existente, sin
  camino paralelo: `setEnabled:` (bool r2, ≠0 habilita) e
  `isEnabled` (bool 0/1 en r0) **solo para UIProgressView** en
  esta tarea (los ya cubiertos no cambian y su enabled no se
  afirma).
  - MECÁNICA EXACTA DEL DEFECTO (contrastada EN ESTA CLASE):
    flag interno invertido (`ProgresoDeshabilitado`,
    `frameworks.go:632` junto a `Progreso` de B51, cero =
    habilitado). La vista NO nace en `alloc` (`dyld.go` caso
    `alloc`: solo recognizers, botón y stepper crean estado
    ahí) y `obtenerVista` NO le fija defectos propios al
    crearla (`Progreso` 0 por valor cero, como ya leía el
    getter `progress` vía `vistaNumericaControl` sin vista),
    así que el defecto TRUE vale por valor cero y el getter
    sin vista devuelve true sin crearla (fijado por test:
    getter tras alloc a secas ⇒ true y ninguna vista nueva
    observable; progreso por defecto 0 en ambos asertado).
    Flag por objeto sin contagio entre progress views,
    round-trip con basura ≠0 incluido.
  - SEMÁNTICA (fijada por test sobre la superficie que B51 ya
    cubre): sin candidato de gestos el tap no la muta en
    ningún estado (genérica 0x7102/0x7100, valor intacto en
    ambos —declarado—). El setter es el único camino de
    mutación modelado: con false NO muta (getter `progress`
    inalterado tras cada intento —valor normal y 2.0—, leído
    por dispatch real; guarda `dyld.go:1880` con Diag visible;
    patrón B111 fijado como hecho de ESTE modelo por test,
    sin afirmar semántica UIKit general para vistas no
    interactivas). El clamp sigue aplicando rehabilitado
    (fijado: setProgress 2.0 ⇒ getter 1.0 exacto; 0.5 ⇒ 0.5
    exacto, una sola fijación observable por setter).
    EVENTOS declarados por nombre tras grep: **ninguno hoy**
    —sin campo delegado en `VistaUI`, sin ramas
    `setDelegate:`/`addTarget:` para esta clase, sin dispatch
    en el setter («sin target/action ni eventos», comentario
    B51)—: delta `EventosBucle` 0 en ambos estados y sin
    evento abierto, con continuación normal observable.
    Rehabilitar con `setEnabled:1` restaura el setter con
    efecto exactamente una vez (getter exacto, clamp incluido).
    Disable a mitad de gesto (began → `setEnabled:0` → ended +
    intento de setter) sin mutación ni dispatch, tap posterior
    tampoco hasta rehabilitar (que restaura una vez, clamp
    incluido) — el began es genérico porque esta clase no
    tiene candidato: límite honesto de la lectura «a mitad»,
    declarado—. Un progress deshabilitado SUPERPUESTO sobre un
    botón habilitado NO lo bloquea: el botón despacha igual
    debajo (delta total del tap == 1, solo el botón; fijado
    por test) y su valor queda intacto. Precedencia intacta
    (sin candidato propio en la cadena en ningún estado).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor distingue solo pista/relleno por `Progreso` de
    B51/B52; no lee el flag y no se inventa ningún gris); el
    getter es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestProgressEnabled' -v ./maquina/
    === RUN   TestProgressEnabledRoundTripB119
        progress_enabled_b119_test.go:97: progress-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestProgressEnabledRoundTripB119 (0.00s)
    === RUN   TestProgressEnabledDeshabilitadoB119
        progress_enabled_b119_test.go:169: progress-enabled-servicio: deshabilitado sin mutacion ni dispatch; rehabilitado con clamp una vez
    --- PASS: TestProgressEnabledDeshabilitadoB119 (0.00s)
    === RUN   TestProgressEnabledMitadVecinoB119
        progress_enabled_b119_test.go:244: progress-enabled-mitad-vecino: mitad sin mutacion ni dispatch y superpuesto no bloquea al boton
    --- PASS: TestProgressEnabledMitadVecinoB119 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.291s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B120 (2026-12-11, misma rama, sin push; commits
  `2574b6d` modelo, `a377b5b` tests —este handoff va en el
  siguiente). Flag `enabled` de `UIActivityIndicatorView`
  (corrige la afirmación falsa de «cierre de la serie» del
  handoff B119: el indicador estaba modelado sin rama
  `enabled`, que es exactamente esta tarea) sobre su superficie
  real B53 (`startAnimating`/`stopAnimating`/`setAnimating:`/
  `isAnimating` y `setHidesWhenStopped:`/`hidesWhenStopped`;
  sin target/action ni eventos ya en el comentario B53), en el
  patrón exacto
  B89/B91-condición/B93/B95/B97/B99/B101/B103/B105/B107/B109/B111/B113/B119
  distinguido por clase del receptor en el caso existente, sin
  camino paralelo: `setEnabled:` (bool r2, ≠0 habilita) e
  `isEnabled` (bool 0/1 en r0) **solo para
  UIActivityIndicatorView** en esta tarea (los ya cubiertos no
  cambian y su enabled no se afirma).
  - CIERRE VERIFICADO POR GREP (enumerado, como pide el
    encargo): tras esta tarea, las ramas por clase del caso
    `setEnabled:` existente (`dyld.go:2320-2495`, espejo en
    `isEnabled` `:2496-2660`) cubren, en orden:
    `UIBarButtonItem` (B89), `UIButton` (B91), `UISwitch`
    (B93), `UISlider` (B95), `UIStepper` (B97),
    `UISegmentedControl` (B99), `UIPageControl` (B101),
    `UISearchBar` (B103), `UIPickerView` (B105),
    `UITextField` (B107), `UITextView` (B109), `UIDatePicker`
    (B111), `UIRefreshControl` (B113), `UIProgressView`
    (B119) y `UIActivityIndicatorView` (B120), más los
    recognizers por el fallback común `panRecogDe` (B70). No
    queda ninguna otra subclase `UIControl` modelada sin rama
    según ese grep del caso (las demás vistas modeladas —
    etiquetas, scrolls, tablas, colecciones, stacks, barras
    como contenedores— no son subclases UIControl con
    superficie `enabled` en este modelo y no se afirma nada
    de ellas).
  - MECÁNICA EXACTA DEL DEFECTO (contrastada EN ESTA CLASE):
    flag interno invertido (`IndicadorDeshabilitado`,
    `frameworks.go:652` junto a Animando/OcultaAlParar de B53,
    cero = habilitado). La vista NO nace en `alloc` (`dyld.go`
    caso `alloc`: solo recognizers, botón y stepper crean
    estado ahí) y es perezosa vía `obtenerVista`, que SÍ le
    fija defecto propio al crearla: `OcultaAlParar=true`
    (hidesWhenStopped de UIKit, rama UIActivityIndicatorView
    de `obtenerVista` en creación y clase tardía, B53), con
    `Animando=false` por valor cero. El defecto TRUE de
    enabled vale por valor cero y el getter sin vista
    devuelve true sin crearla (fijado por test: getter tras
    alloc a secas ⇒ true y ninguna vista nueva observable;
    `isAnimating` false y `hidesWhenStopped` true por defecto
    en ambos asertados). Flag por objeto sin contagio entre
    indicadores, round-trip con basura ≠0 incluido.
  - SEMÁNTICA (fijada por test sobre la superficie que B53 ya
    cubre): sin candidato de gestos el tap no la muta en
    ningún estado (genérica 0x7102/0x7100, estado intacto en
    ambos —declarado—). Los inicios modelados son
    `startAnimating` y `setAnimating:1`: con false NO animan
    (`isAnimating` por getter inalterado tras cada intento,
    leído por dispatch real; guardas `dyld.go:1904`/`:1919`
    con Diag visible; patrón B111/B119 fijado como hecho de
    ESTE modelo por test, sin afirmar semántica UIKit
    general). EVENTOS declarados por nombre tras grep:
    **ninguno hoy** —sin campo delegado en `VistaUI`, sin
    ramas `setDelegate:`/`addTarget:` para esta clase, sin
    dispatch en start/stop («sin target/action ni eventos»,
    B53)—: delta `EventosBucle` 0 en ambos estados y sin
    evento abierto, con continuación normal observable.
    La configuración programática sigue deshabilitado
    (declarado y fijado, patrón B113): `setHidesWhenStopped:0`
    fija su getter deshabilitado, y parar siempre funciona
    (`stopAnimating` y `setAnimating:0` paran incluso
    deshabilitado, fijado). Rehabilitar con `setEnabled:1`
    restaura el inicio con efecto exactamente una vez
    observable (getter `isAnimating` true exacto). Disable a
    mitad de gesto (began → `setEnabled:0` → ended + intento
    de inicio) sin animación ni dispatch, tap posterior
    tampoco hasta rehabilitar (que restaura una vez) — el
    began es genérico porque esta clase no tiene candidato:
    límite honesto de la lectura «a mitad», declarado—. Un
    indicador deshabilitado SUPERPUESTO sobre un botón
    habilitado NO lo bloquea: el botón despacha igual debajo
    (delta total del tap == 1, solo el botón; fijado por
    test) y su estado queda intacto. Precedencia intacta
    (sin candidato propio en la cadena en ningún estado).
  - PINTADO DECLARADO: sin distinción visual por enabled (el
    pintor distingue solo la fase/estado `Animando` de B53;
    no lee el flag y no se inventa ningún gris); el getter
    es la evidencia.
  - Salidas literales:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestIndicatorEnabled' -v ./maquina/
    === RUN   TestIndicatorEnabledRoundTripB120
        activity_enabled_b120_test.go:103: indicator-enabled-roundtrip: defecto true perezoso, round-trip con basura y sin contagio
    --- PASS: TestIndicatorEnabledRoundTripB120 (0.00s)
    === RUN   TestIndicatorEnabledDeshabilitadoB120
        activity_enabled_b120_test.go:201: indicator-enabled-servicio: deshabilitado sin animar ni dispatch; rehabilitado inicia una vez y parar sigue
    --- PASS: TestIndicatorEnabledDeshabilitadoB120 (0.00s)
    === RUN   TestIndicatorEnabledMitadVecinoB120
        activity_enabled_b120_test.go:275: indicator-enabled-mitad-vecino: mitad sin animacion ni dispatch y superpuesto no bloquea al boton
    --- PASS: TestIndicatorEnabledMitadVecinoB120 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.369s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B121 (2026-12-11, misma rama, sin push; commits
  `ec30f94` escena 43 generador+JSON, `58dd32b` test —este
  handoff va en el siguiente). Cuadragésima tercera escena web
  ejecutable con indicador deshabilitado
  `web/demos/uikit43.json` (bundle `demo.nucleo.uikit43`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit43.json`, 1387 B, sha256 nuevo
  `5628d7fe…e2e863396`), generada por `cmd/genbin/uikit43.go`
  reutilizando el mini-ensamblador y el campo `clases`, patrón
  de las escenas habilitado/deshabilitado previas (escenas 1–42
  y demás fixtures de genbin byte a byte intactos: árbol limpio
  tras regenerar dos veces). Mapa: el ARM de la demo crea por
  `_objc_msgSend` (svc #7) la ventana clave visible y DOS
  `UIActivityIndicatorView` disjuntos (20,20,80,80) y
  (20,120,80,80) hijos de la ventana (estructura standalone
  que el HLE ya monta desde código demo, como la escena 23/B75
  para el refresh; B53 no tuvo escena web propia, declarado),
  cada uno con su configuración fijada desde la demo SOLO con
  `setHidesWhenStopped:1` (superficie B53/B120, reafirma el
  defecto true de `obtenerVista`) y DESHABILITA el primero con
  `setEnabled:0` desde la propia demo DESPUÉS de fijar ambas
  configuraciones — orden declarado (en B120 la configuración
  sigue deshabilitado: fijarla antes o después aplicaría
  igual, pero la escena fija primero por orden y claridad).
  Semántica exacta de B120
  (solo-UIActivityIndicatorView; el otro queda en su defecto
  true por valor cero/perezoso con `OcultaAlParar=true` al
  crear). Sin delegate ni `metodos`: esta superficie no
  despacha IMPs para esta clase; la evidencia es el getter
  `isAnimating` (y `hidesWhenStopped`). Test por la vía real
  (`TestDemoUIKit43B121`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque): `isEnabled`/`isAnimating`/`hidesWhenStopped` por
  getters svc #7 de ambos objetos reales =
  false/false/true y true/false/true; (a) tap (60,60) +
  `startAnimating` + `setAnimating:1` sobre el DESHABILITADO
  ⇒ sin animación tras CADA intento (`isAnimating` inalterado),
  cadena normal observable (delta `EventosBucle` 0; tap
  genérico sin candidato en ambos estados, declarado); (b)
  tap (60,160) + `startAnimating` equivalente sobre el
  HABILITADO ⇒ `isAnimating` exactamente true tras un inicio
  (efecto exactamente-una-vez observable por getter, como en
  B120) con su `hidesWhenStopped` intacto. Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit43.json` → `200 1387`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit43B121 -v ./maquina/
    === RUN   TestDemoUIKit43B121
        uikit43_demo_b121_test.go:114: uikit43-demo: ventana=0x4000 uno=0x4004 off dos=0x4008 on ambos=ocultan/no-animando
        uikit43_demo_b121_test.go:170: uikit43-taps: deshabilitado sin animacion tras tap/inicios; habilitado true una vez con oculta intacto
    --- PASS: TestDemoUIKit43B121 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\\\n' http://127.0.0.1:8773/demos/uikit43.json
    200 1387
    $ sha256sum web/demos/uikit43.json
    5628d7fe94c1672440338564d12e0d740da1b51e6fed42a0f12d841e2e863396  web/demos/uikit43.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.389s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B122 (2026-12-11, misma rama, sin push; commits
  `e795421` escena 44 generador+JSON, `015112d` test —este
  handoff va en el siguiente). Cuadragésima cuarta escena web
  ejecutable con progress deshabilitado
  `web/demos/uikit44.json` (bundle `demo.nucleo.uikit44`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit44.json`, 1412 B, sha256 nuevo
  `6f0dc406…6016d073f0168`), generada por
  `cmd/genbin/uikit44.go` reutilizando el mini-ensamblador y el
  campo `clases`, patrón de las escenas habilitado/deshabilitado
  previas (escenas 1–43 y demás fixtures de genbin byte a byte
  intactos: árbol limpio tras regenerar dos veces). Mapa: el
  ARM de la demo crea por `_objc_msgSend` (svc #7) la ventana
  clave visible y DOS `UIProgressView` disjuntos
  (20,20,280,20) y (20,70,280,20) (estructura y primer frame de
  la escena 11/B52), cada uno con progreso inicial 0.25 fijado
  desde la demo SOLO con `setProgress:animated:` (superficie
  B51/B119: float en r2 con clamp [0,1], `animated` ignorado
  declarado) y DESHABILITA el primero con `setEnabled:0` desde
  la propia demo DESPUÉS de fijar ambos progresos — orden
  obligado declarado (deshabilitar antes bloquearía el propio
  setter por la guarda B119 y el getter leería el defecto 0).
  Semántica exacta de B119 (solo-UIProgressView; el otro queda
  en su defecto true por valor cero). Sin delegate ni
  `metodos`: esta superficie no despacha IMPs para esta clase;
  la evidencia es el getter `progress`. Test por la vía real
  (`TestDemoUIKit44B122`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque; objetos localizados por rect disjunto, no por
  posición en fixture—): `isEnabled`/progreso por getters
  svc #7 de ambos objetos reales = false/0,25 y true/0,25 —el
  valor se lee tras deshabilitar el primero: el orden
  fijar→deshabilitar queda fijado por el getter—; (a) tap
  (160,30) + `setProgress:animated:` a 0.75 y a 2.0 sobre el
  DESHABILITADO ⇒ sin mutación tras CADA intento (getter
  inalterado 0,25, ni clamp), cadena normal observable (delta
  `EventosBucle` 0; tap genérico sin candidato en ambos
  estados, declarado); (b) tap (160,80) + setters equivalentes
  sobre el HABILITADO ⇒ progreso exactamente 1,0 tras 2.0
  (clamp) y exactamente 0,5 tras el siguiente setter (efecto
  exactamente-una-vez por getter, como en B119). Determinismo:
  dos regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit44.json` → `200 1412`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit44B122 -v ./maquina/
    === RUN   TestDemoUIKit44B122
        uikit44_demo_b122_test.go:111: uikit44-demo: ventana=0x4000 uno=0x4004 off dos=0x4008 on ambos=0.25
        uikit44_demo_b122_test.go:165: uikit44-taps: deshabilitado sin mutacion tras tap/setters; habilitado 1.0 por clamp y 0.5 exactos una vez
    --- PASS: TestDemoUIKit44B122 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\\\n' http://127.0.0.1:8773/demos/uikit44.json
    200 1412
    $ sha256sum web/demos/uikit44.json
    6f0dc406a5f4a86539a1305559ab58ee997ac5e00d995ac86c18160d073f0168  web/demos/uikit44.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.458s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B123 (2026-12-11, misma rama, sin push; commit
  `fe8d183` test —este handoff va en el siguiente; tests-only,
  sin cambios de producción). Discriminación experimental del
  criterio de selección con 2 adjuntos (incierto menor asentado
  en B118: allí mayor-ID y último-en-Subvistas coincidían y el
  criterio quedó fijado solo por lectura de código), cerrada
  por ejecución con `TestPullDosAdjuntosDiscriminacionB123`
  (espejo de B118, mismo arnés B115, vía directa):
  - MECANISMO DE REORDENACIÓN declarado: manipulación directa
    del slice `Subvistas` de la `VistaUI` del scroll en el
    fixture, DESPUÉS de montar ambos refresh por despacho
    real (`alloc`+`initWithFrame:`+`addSubview:`, arnés
    B115/B118): se saca al perdedor (menor ID / primer alloc)
    de la lista y se le añade al final, dejándolo ÚLTIMO en
    `Subvistas` y al ganador (mayor ID) primero entre los
    refresh — orden inverso al de B118. Es manipulación de
    fixture tests-only del mismo paquete (el slice es
    accesible desde el test): no toca producción (ningún
    handler cambia) y no rompe invariantes (el `Padre` de
    ambos sigue siendo el scroll, asertado por el adjunto
    real previo). Antes del gesto se aserta por lectura del
    fixture que el orden es el inverso (perdedor último,
    ganador antes que él) y que `refrescoAdjunto` sigue
    devolviendo al mayor ID.
  - RESULTADO DISCRIMINADO: (a) con ambos habilitados y
    `Subvistas` invertidas, el gesto sobre umbral dispara el
    MAYOR ID (`isRefreshing` true por getter svc #7) y el
    perdedor —pese a quedar último en `Subvistas`— queda
    intacto (false): el criterio es la dirección de objeto
    descendente (`dyld.go:4771-4781`), no la posición en
    `Subvistas`. (b) Con el mayor ID deshabilitado
    (`setEnabled:0` por svc #7) y el menor habilitado, sin
    inicio en ninguno pese al orden invertido (como en
    B118b). El incierto de B118 queda así discriminado por
    ejecución, no solo por lectura.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullRefresh|TestPullDosAdjuntos|TestPullSoloX' -v ./maquina/
    === RUN   TestPullDosAdjuntosDiscriminacionB123
        pullrefresh_2adj_discrim_b123_test.go:95: pull-2adj-discriminacion: con Subvistas invertidas sigue ganando el mayor ID; ganador off => ninguno
    --- PASS: TestPullDosAdjuntosDiscriminacionB123 (0.00s)
    === RUN   TestPullRefreshUmbralB115
    --- PASS: TestPullRefreshUmbralB115 (0.00s)
    === RUN   TestPullRefreshDeshabilitadoB115
    --- PASS: TestPullRefreshDeshabilitadoB115 (0.00s)
    === RUN   TestPullRefreshSinAdjuntoB115
    --- PASS: TestPullRefreshSinAdjuntoB115 (0.00s)
    === RUN   TestPullRefreshEndedOnlyB116
    --- PASS: TestPullRefreshEndedOnlyB116 (0.00s)
    === RUN   TestPullRefreshIdleB117
    --- PASS: TestPullRefreshIdleB117 (0.00s)
    === RUN   TestPullDosAdjuntosB118
    --- PASS: TestPullDosAdjuntosB118 (0.00s)
    === RUN   TestPullSoloXB118
    --- PASS: TestPullSoloXB118 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.007s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.283s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B124 (2026-12-11, misma rama, sin push; commit
  `d24c090` tests —este handoff va en el siguiente; tests-only,
  sin cambios de producción). Cierra por test las dos lagunas
  menores asentadas por los críticos de B117/B118, con los
  valores medidos coincidiendo con lo que se leía en el
  código (ningún delta ≠0 ni offset Y ≠0 que declarar como
  hecho contrario):
  - SOLO-X / offset Y inerte fijado DIRECTO
    (`TestPullSoloXOffsetYB124`, escenario solo-X de B118:
    `ContentAncho>Rect[2]`, `ContentAlto<=Rect[3]`, refresh
    adjunto habilitado, pan dy=100 que dispara): tras el
    disparo, `ContentOffsetY == 0` leído por el getter REAL
    `contentOffset` (existe con ese nombre exacto en el HLE,
    `dyld.go:1869`, retorno sret — r0=destino, r1=self,
    r2=_cmd vía `_objc_msgSend_stret`, par X/Y en memoria
    destino; Y=0 exacto y X=0 con dx=0 en el gesto) y cruzado
    con el campo `VistaUI.ContentOffsetY` que aserta el arnés
    de scroll de B27 (también 0). Es «offset Y inerte» fijado
    directo por getter+ campo, no inferido del disparo.
  - DELTAS IDLE en todos los subcasos
    (`TestPullIdleDeltasB124`, escenario idle de B117: cola
    FIFO drenada en `Paso`): delta `EventosBucle` == 0 MEDIDO
    también en dy=40 y dy=60 exacto (sin inicio) y en el
    subcaso deshabilitado B113 (dy=100 sin inicio), no solo en
    dy=100 como fijaba B117; el rehabilitado por cola
    (dispara una vez) también mide delta 0. El contador no se
    resetea al drenar en ningún subcaso (medido alrededor de
    encolar+drenar completos).
  - Sin producción tocada: ningún test reveló delta ≠0 ni
    offset Y ≠0 que fijar como hecho contrario; nada que
    «arreglar» en esta tarea (el arreglo, si procediera,
    sería tarea posterior con su evidencia).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPull' -v ./maquina/
    === RUN   TestPullDosAdjuntosDiscriminacionB123
    --- PASS: TestPullDosAdjuntosDiscriminacionB123 (0.00s)
    === RUN   TestPullRefreshUmbralB115
    --- PASS: TestPullRefreshUmbralB115 (0.00s)
    === RUN   TestPullRefreshDeshabilitadoB115
    --- PASS: TestPullRefreshDeshabilitadoB115 (0.00s)
    === RUN   TestPullRefreshSinAdjuntoB115
    --- PASS: TestPullRefreshSinAdjuntoB115 (0.00s)
    === RUN   TestPullSoloXOffsetYB124
        pullrefresh_cierres_b124_test.go:58: pull-soloX-offsetY: getter contentOffset.Y=0 exacto y campo cruzado 0 tras disparo
    --- PASS: TestPullSoloXOffsetYB124 (0.00s)
    === RUN   TestPullIdleDeltasB124
        pullrefresh_cierres_b124_test.go:105: pull-idle-deltas: 0 medido en dy40, dy60 exacto, deshabilitado y rehabilitado
    --- PASS: TestPullIdleDeltasB124 (0.00s)
    === RUN   TestPullRefreshEndedOnlyB116
    --- PASS: TestPullRefreshEndedOnlyB116 (0.00s)
    === RUN   TestPullRefreshIdleB117
    --- PASS: TestPullRefreshIdleB117 (0.00s)
    === RUN   TestPullDosAdjuntosB118
    --- PASS: TestPullDosAdjuntosB118 (0.00s)
    === RUN   TestPullSoloXB118
    --- PASS: TestPullSoloXB118 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.006s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.447s
    ok  \tnucleo/loader\t0.004s
    ```

- Entrega B125 (2026-12-11, misma rama, sin push; commit
  `c1055ab` test endurecido —este handoff va en el siguiente;
  tests-only, sin cambios de producción). Endurece el test
  solo-X de B124 (`TestPullSoloXOffsetYB124`) con centinela en
  el destino sret, mejora opcional sugerida por el crítico de
  B124:
  - MECANISMO del centinela (declarado con líneas): antes de
    llamar al getter `contentOffset` vía sret
    (`_objc_msgSend_stret`, r0=destino 0x9500, r1=scroll,
    r2=_cmd), el helper `offsetPorGetterB124` envenena AMBAS
    celdas destino con centinelas distintos de 0
    (`0xDEADBEEF` en X, `0xCAFEBABE` en Y) por escritura
    directa en la memoria de la máquina desde el fixture
    (`m.Memoria.Escribir32(destino/+4, ...)`, misma dirección
    que pasa como r0). Tras la llamada exige que NINGUNA
    celda conserve el suyo (relectura cruda `Leer32` de ambas)
    y que X/Y leídos sean los reales del escenario (0/0 en
    solo-X). Así, si el case `contentOffset` desapareciera o
    dejara de escribir el sret, el test fallaría por
    centinela conservado en vez de leer ceros en silencio
    desde la memoria a cero del destino recién estrenado.
  - El endurecimiento se apoya en que el destino SÍ es
    escribible desde el test del paquete (misma memoria de la
    máquina que el arnés ya usa para scratch/selectores): no
    hizo falta tocar producción ni exponer nada nuevo. Sin
    cambios en el resto de aserciones de B124 (disparo
    solo-X, campo cruzado `ContentOffsetY==0` de B27) y sin
    afirmar nada nuevo sobre idle/2-adjuntos (los límites de
    B117/B118/B123 quedan como estaban).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullSoloXOffsetY' -v ./maquina/
    === RUN   TestPullSoloXOffsetYB124
        pullrefresh_cierres_b124_test.go:78: pull-soloX-offsetY: getter contentOffset.Y=0 exacto y campo cruzado 0 tras disparo
    --- PASS: TestPullSoloXOffsetYB124 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.315s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B126 (2026-12-11, misma rama, sin push; commit
  `a1c08a4` test de caracterización —este handoff va en el
  siguiente; tests-only, sin cambios de producción).
  **BLOQUEO asentado con evidencia (punto 3 del encargo): el
  bloque idle de `despacharToquesUIKit` no es alcanzable por
  la secuencia natural; no se afirma el disparo por esa rama
  y no se tocó producción por precaución.** El test
  `TestPullIdleTerminadaAlcanzabilidadB126` fija el hecho
  medido en los 4 subcasos (dy=100 habilitado, dy=60 exacto,
  dy=40, dy=100 deshabilitado B113): sin inicio, pan sigue
  activo, ended sigue encolado, delta `EventosBucle` 0.
  - CADENA EXPLORADA con líneas (corregida en destino tras la
    crítica de B126, líneas de main): único caller de
    `despacharToquesUIKit` es `DespacharEventoUI`
    (`dyld.go:7636`); a ella llegan el temporizador de `Paso`
    (`maquina.go:985`, máquina corriendo), la rama `terminada`
    de `Ejecutar`→`AtenderFlujoEventos` (`maquina.go:1214`),
    `svcRunLoop` (`maquina.go:1598`) y los arneses
    `cmd/engine/main.go:271` y `cmd/c2escena/main.go:498,783`
    —hallazgo menor del crítico: la redacción original de esta
    entrega omitía svcRunLoop/cmd/engine—; todos pasan por el
    mismo gate inicial `if m.ToquesUIKit || ...`
    (`dyld.go:7551`), que ninguno libera. El bloque pan de ese
    idle está en `dyld.go:7568-7576` (`aplicarPan` en `:7570`),
    tras el gate y usando las coords encoladas si
    `tocoPendiente` (`:7561-7564`).
  - ESLABÓN QUE FALTA (medido con traza de estados): la
    secuencia natural — began directo del pan (captura pone
    `panActivo=true` Y latch `ToquesUIKit=true`,
    `dyld.go:5364-5369`; el comentario B27 en `:5355-5358`
    declara que ese latch existe precisamente para que el
    guard del idle no cierre un pan en curso) → ended
    encolado con el bucle ocupado (`tocoPendiente=true`) →
    cierre del evento ocupado sin preservar ⇒
    `terminada=true` con `panActivo=true` y latch SIGUE a
    true. En ese estado: (a) `despacharToquesUIKit` sale por
    su guard `:7472` (latch true) sin tocar el bloque pan;
    (b) el drenado FIFO de `Paso` no corre porque `Paso`
    retorna pronto en `terminada` (`maquina.go:955`) y en
    `terminada` solo se drenan ítems bypass
    (`AtenderFlujoEventos`, `maquina.go:1191`+; los legados
    «siguen su drenado en Paso», `dyld.go:4521-4522`). Los
    únicos resets del latch en todo el árbol son el inicial
    (`maquina.go:661`) y el del drenado FIFO justo antes de
    entregar el ítem (`maquina.go:1114`, que la entrega
    vuelve a poner a true en cada fase del pan) — no existe
    ventana producción donde latch=false con panActivo=true
    fuera de ese instante interno del drenado. Alcanzar el
    bloque exigiría falsear el latch a mano en el fixture
    (montar estado que producción nunca produce) o arreglar
    producción: ambas fuera del alcance tests-only de esta
    tarea.
  - SIGUIENTE VÍA concreta (tarea posterior con su evidencia,
    sin abrirla aquí): liberar el latch al terminar un
    evento/sin evento activo (p. ej. en `FinalizarEvento` al
    quedar `!EventoActivo`, o en la rama `terminada` de
    `AtenderFlujoEventos` antes de `DespacharEventoUI`)
    preservando la intención B27 (el guard usa coords
    encoladas `tocoPendiente`, no `TocX/TocY` rancios — el
    riesgo que el latch evitaba, `dyld.go:5355-5358`—) y
    re-corriendo B27/B115/B116/B117: el test B126 invertido
    (dispara en terminada) sería su evidencia de cierre.
    Hasta entonces, el disparo pull queda fijado solo en
    vía directa (B115), ended-only (B116) y drenado FIFO en
    `Paso` (B117); el bloque idle-en-terminada queda
    declarado inalcanzable medido, sin afirmar disparo.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullIdleTerminada' -v ./maquina/
    === RUN   TestPullIdleTerminadaAlcanzabilidadB126
        pullrefresh_idle_term_b126_test.go:107: pull-idle-terminada: bloque idle inalcanzable medido (latch true + terminada sin drenado legado) en los 4 subcasos
    --- PASS: TestPullIdleTerminadaAlcanzabilidadB126 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.346s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B127 (2026-12-11, misma rama, sin push; commits
  `4d2d818` arreglo, `8f17565` test invertido —este handoff
  va en el siguiente). Arreglo MÍNIMO de soporte para
  abrir la vía en terminada del pull-to-refresh (siguiente
  vía de B126, condicionada por el crítico), con el test de
  B126 invertido como evidencia de cierre:
  - VÍA ELEGIDA declarada (opción b del crítico): drenar la
    cola LEGADA en la rama `terminada`, espejo del bypass
    B88 ya existente en `AtenderFlujoEventos`
    (`maquina.go:1192-1201`): nuevo bloque tras el bypass en
    `maquina.go:1202` (comentario B127) — si no hay evento
    activo y la cabeza de `colaToques` NO es bypass, se saca
    de la cola, se liberan `tocoPendiente`/`colaToqueSel`,
    se resetea el latch `ToquesUIKit` por ítem (mismo reset
    que el drenado FIFO de `Paso`, `maquina.go:1114`) y se
    entrega por `enviarToqueSelector` con la máquina
    despertada (`terminada=false`, como `drenarToqueBypass`);
    si la entrega abre evento, retorna true (el bucle de
    `Ejecutar` sigue). NO se eligió la opción (a) —liberar
    el latch al terminar evento— porque abriría el bloque
    `despacharToquesUIKit` consumiendo el ended por
    `tocoPendiente` sin sacarlo de la cola (riesgo de doble
    entrega al drenar luego el FIFO): la (b) entrega cada
    ítem exactamente una vez, en orden FIFO, por el mismo
    intercept de siempre.
  - INTENCIÓN B27 PRESERVADA: el latch global no se toca
    fuera del drenado por ítem (espejo exacto de `Paso`);
    sin toque encolado el guard del idle sigue sin cerrar
    un pan en curso con coords rancias — el escenario B27
    `TestScrollPanIdleIntercaladoB27` sigue verde SIN tocar
    su test (corrida focal abajo)—; `AtenderFlujoEventos`
    sigue retornando false al instante si `!terminada`
    (`maquina.go:1179`), así que las apps corriendo no
    cambian de camino. El bloque `despacharToquesUIKit`
    (ended por `tocoPendiente` en idle) sigue sin abrirse y
    sin afirmarse: el límite declarado en B126 se desplaza,
    no se elimina en silencio — la vía abierta es el
    drenado legado en terminada, declarada.
  - EVIDENCIA (test B126 invertido,
    `TestPullIdleTerminadaDisparaB127`, mismo gesto de B126:
    began directo → ended encolado con bucle ocupado →
    cierre sin preservar ⇒ `terminada` con panActivo y
    latch): ahora dy=100 dispara exactamente una vez tras
    drenar en terminada (`isRefreshing` true por getter,
    pan cerrado, cola vacía); dy=40 y dy=60 exacto no inician
    (ended drenado y pan cerrado igualmente); guarda B113 en
    esta vía (deshabilitado sin inicio; rehabilitar y
    repetir dispara una vez). Delta `EventosBucle` 0 en
    todos los subcasos. Cambio de expectativa declarado:
    de «inalcanzable» (B126) a «alcanzable por drenado
    legado condicionado» (B127), con el mismo helper y la
    misma traza de estados previos al arreglo.
  - Sin regresión: focal pull completo (B115–B118 + B126
    invertido) y B27 idle-intercalado verdes en la misma
    corrida; gate completo en HEAD (abajo).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestScrollPanIdleIntercalado|TestPull' -v ./maquina/
    === RUN   TestPullDosAdjuntosDiscriminacionB123
    --- PASS: TestPullDosAdjuntosDiscriminacionB123 (0.00s)
    === RUN   TestPullRefreshUmbralB115
    --- PASS: TestPullRefreshUmbralB115 (0.00s)
    === RUN   TestPullRefreshDeshabilitadoB115
    --- PASS: TestPullRefreshDeshabilitadoB115 (0.00s)
    === RUN   TestPullRefreshSinAdjuntoB115
    --- PASS: TestPullRefreshSinAdjuntoB115 (0.00s)
    === RUN   TestPullSoloXOffsetYB124
    --- PASS: TestPullSoloXOffsetYB124 (0.00s)
    === RUN   TestPullIdleDeltasB124
    --- PASS: TestPullIdleDeltasB124 (0.00s)
    === RUN   TestPullRefreshEndedOnlyB116
    --- PASS: TestPullRefreshEndedOnlyB116 (0.00s)
    === RUN   TestPullRefreshIdleB117
    --- PASS: TestPullRefreshIdleB117 (0.00s)
    === RUN   TestPullIdleTerminadaDisparaB127
        pullrefresh_idle_term_b126_test.go:131: pull-terminada: dy100 dispara tras drenar legado en terminada, dy<=60 no, guarda B113 en terminada
    --- PASS: TestPullIdleTerminadaDisparaB127 (0.00s)
    === RUN   TestPullDosAdjuntosB118
    --- PASS: TestPullDosAdjuntosB118 (0.00s)
    === RUN   TestPullSoloXB118
    --- PASS: TestPullSoloXB118 (0.00s)
    === RUN   TestScrollPanIdleIntercaladoB27
    --- PASS: TestScrollPanIdleIntercaladoB27 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.014s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.309s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B128 (2026-12-11, misma rama, sin push; commit
  `81c8e18` test —este handoff va en el siguiente; tests-only,
  sin cambios de producción). Caracterización por ejecución de
  la cola MIXTA en terminada tras B127 (cobertura no ejercitada
  antes: legado+bypass y checks omitidos):
  - QUÉ ES el ítem bypass en este modelo (con líneas): un
    `toqueEnCola{vista, bypass:true}` en la MISMA FIFO
    `colaToques`, encolado SOLO por `encolarToqueVista`
    (`dyld.go:4652`), que invocan las fases moved/ended del pan
    puro con `cancelsTouchesInView=false` (`dyld.go:5045`,
    `:5124`, `:5144`, `:5234` — B79/B80): entrega doble a la
    vista adjunta saltando el bloque del recognizer al drenar
    (`drenarToqueBypass` en terminada, o la rama bypass del
    drenado FIFO de `Paso` en `maquina.go:1129`).
  - MONTAJE del test (declarado): (1º) ítem LEGADO real por la
    vía B127 (ended del pan dy=100 encolado con bucle ocupado,
    cierre sin preservar ⇒ terminada con latch/panActivo); a
    continuación (2º) ítem BYPASS encolado DETRÁS llamando
    desde el test del paquete a la función REAL de producción
    `encolarToqueVista(0x9000, touchesEnded, 160, 200)` —
    manipulación de fixture post-montaje-real declarada: la
    llamada es la misma que hace el pan puro B79 (el flag lo
    pone la función, no se falsea ningún campo a mano) y el
    destino es la VistaPrueba del fixture B27 con un IMP
    touchesEnded REAL escrito en el fixture (movw+svc6+bx lr,
    patrón B47/B56) que marca «BYPASS». Todo el drenado es de
    producción (`AtenderFlujoEventos`/`Ejecutar` como en
    B127, sin tocar código).
  - ORDEN/ENTREGA fijados por ejecución: pre-drenado
    `cola=[legado ended, bypass a 0x9000]`,
    `isRefreshing=false`, sin marcas; al drenar hasta quedar
    1 ítem, el LEGADO ya disparó el pull una vez
    (`isRefreshing` true por getter) con el bypass aún sin
    entregar (sin marcas) — orden FIFO estricto demostrado
    temporalmente, no solo por construcción—; al drenar el
    resto, el bypass se entrega exactamente una vez (su IMP
    real marca «BYPASS» una sola vez en `Mensajes`) y el
    legado NO se re-entrega (ya fuera de la cola tras el pop:
    sin segundo disparo ni segunda marca), con la cola vacía
    al final y el refresco sostenido. Delta `EventosBucle`
    0 en todo el escenario.
  - CHECKS OMITIDOS declarados como límite heredado del
    bypass (sin afirmar nada nuevo): ni el drenado legado
    B127 ni el bypass en terminada exigen
    `UIActiva`/`VistaObjeto!=0` como el drenado FIFO de
    `Paso` (`maquina.go:1107`) — aquí ambos están presentes
    del fixture B27, así que el escenario no falsifica ese
    check omitido; queda solo declarado como hecho del
    modelo heredado de B88/B127.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullColaMixta' -v ./maquina/
    === RUN   TestPullColaMixtaTerminadaB128
        pullrefresh_mixta_b128_test.go:126: pull-mixta: legado primero dispara una vez, bypass despues marca una vez, cola vacia
    --- PASS: TestPullColaMixtaTerminadaB128 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.418s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B129 (2026-12-11, misma rama, sin push; commit
  `1f76db2` test —este handoff va en el siguiente; tests-only,
  sin cambios de producción). Caracterización por ejecución del
  orden INVERSO bypass→legado en terminada (nota del crítico
  de B128, fuera de su alcance entonces), con
  `TestPullColaMixtaInversaB129`:
  - MONTAJE declarado: (1º) ítem BYPASS encolado primero con
    la función real `encolarToqueVista` (misma llamada
    declarada en B128, aceptada aquí igual) a la VistaPrueba
    con IMP touchesEnded real que marca «BYPASS»; (2º) ítem
    LEGADO detrás por los pasos reales de B127 inline
    (began directo del pan, evento ocupado, ended encolado
    dy=100, cierre sin preservar). B124/B128/B129 comparten
    el helper del IMP bypass de B128.
  - RESULTADO MEDIDO (conteo exacto): al cerrar el evento
    ocupado, `FinalizarEvento` drena el bypass de cabeza en
    el acto (`drenarToqueBypass` al quedar sin evento activo:
    marca «BYPASS» una vez, su evento queda en curso, la
    máquina despierta y queda solo el legado en cola); el
    drenado posterior por `Ejecutar` entrega el legado una
    vez (dispara el pull, `isRefreshing` true por getter).
    Total asertado (B129-condición): **5 llamadas `Ejecutar(1)`** hasta vaciar
    cola y cerrar eventos, en ambos subcasos; al vaciarse la
    cola ya constan marcas=[BYPASS] y (habilitado)
    refrescando=true. Es decir: NO en la misma llamada de
    cierre — el bypass se entrega al cerrar (su evento sigue
    en curso) y el legado en los pasos siguientes del
    drenado—; entrega única en ambos (sin segundo disparo ni
    segunda marca al seguir drenando), cola vacía al final.
    Delta `EventosBucle` 0 en todo el escenario.
  - GUARDA B113 en esta vía (incluida, fijada): con el adjunto
    deshabilitado el bypass marca igual exactamente una vez
    y el legado NO inicia (refrescando=false al vaciar y al
    final).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullColaMixtaInversa' -v ./maquina/
    === RUN   TestPullColaMixtaInversaB129
        pullrefresh_mixta_inversa_b129_test.go:119: pull-mixta-inversa: 5 llamadas Ejecutar(1) hasta drenar; al vaciar cola marcas=["BYPASS"] refrescando=true
        pullrefresh_mixta_inversa_b129_test.go:152: pull-mixta-inversa-off: 5 llamadas; al vaciar cola marcas=["BYPASS"] refrescando=false
    --- PASS: TestPullColaMixtaInversaB129 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.239s
    ok  \tnucleo/loader\t0.004s
    ```

- Entrega B130 (2026-12-11, misma rama, sin push; commit
  `5d98eb8` test —este handoff va en el siguiente; tests-only,
  sin cambios de producción). Caracterización por ejecución del
  drenado en `terminada` con UI INACTIVA (cobertura no
  ejercitada asentada en B127/B128: el bloque legado B127 y el
  bypass B88 en terminada omiten los checks
  `UIActiva`/`VistaObjeto!=0` que sí exige el drenado FIFO de
  `Paso`, `maquina.go:1107`):
  - QUÉ PONE «UI inactiva» en este modelo (con líneas):
    `UIActiva` es campo de `EstadoHLE` que producción SOLO
    pone a true (`= true` en `IniciarUIKit`
    `frameworks.go:1232`, promoción V5 `dyld.go:4718`,
    temporizador de `Paso` `maquina.go:962` y
    `dyld.go:3353`; grep en código no-test: ninguna asignación
    a false) y `VistaObjeto=0` es solo su valor inicial
    (ninguna asignación a 0 en producción). CORRECCIÓN
    B130-condición (la afirmación previa de inalcanzabilidad
    era falsa, verificada por grep): el estado SÍ es
    alcanzable por camino real — `Reiniciar()`/
    `reiniciarEstado` (`maquina.go:890`/`:582`) pone el HLE a
    cero (`m.HLE=nuevoEstadoHLE()` en `:614` ⇒
    `UIActiva=false`, `VistaObjeto=0`) y `terminada=false`
    (`:660`) SIN tocar `colaToques` (ningún `=nil` en
    código no-test, grep vacío), de modo que una cola viva
    sobrevive al reinicio; combinada con `_exit`
    (`dyld.go:3346`, `terminada=true` sin activar UI; el
    timer de `Paso` que activa UI exige `Metodos>2` cada 100
    pasos, `maquina.go:960-962`), ese estado se alcanza en
    el host real (`cmd/ipaejecutar/main.go:888` usa
    `Reiniciar`). Este escenario sigue siendo manipulación
    de fixture declarada que reproduce ese estado tras el
    montaje real (`UIActiva=false`, `VistaObjeto=0` directos
    sobre los campos, patrón de los fixtures del paquete) y
    los resultados medidos por ítem no cambian. NO se limpia
    `colaToques` en `reiniciarEstado` en esta tarea (sería
    producción fuera del alcance tests-only de B130): queda
    asentado como siguiente vía posible, sin abrirla.
  - RESULTADO MEDIDO por ítem (pre-drenado asertado en ambos:
    cola con el ítem, `UIActiva=false`, `VistaObjeto=0`, sin
    inicio ni marcas; drenado por producción
    `AtenderFlujoEventos`/`Ejecutar` como en B127/B128):
    LEGADO (ended dy=100 del escenario B127): se entrega y
    dispara el pull una vez (`isRefreshing` true por getter,
    cola vacía) — la entrega pasa por
    `enviarToqueSelector`, cuya promoción V5
    (`dyld.go:4711-4727`) reactiva la UI al momento
    (`UIActiva=true`, `VistaObjeto=Ventana` asertados tras la
    entrega) porque el fixture tiene ventana visible.
    BYPASS solo (montaje B128: `encolarToqueVista` a la
    VistaPrueba con IMP real): marca exactamente una vez
    («BYPASS») y la cola queda vacía, también con la UI
    promocionada en la entrega. Ningún ítem se pierde en
    silencio ni queda encolado (asertado len==0 en ambos).
    Delta `EventosBucle` 0 en ambos subcasos.
  - DIVERGENCIA declarada entre vías (sin «arreglarla» en
    esta tarea): el guard del drenado FIFO de `Paso`
    (`UIActiva ∧ VistaObjeto!=0`, `maquina.go:1107`) no
    existe en los drenados en terminada (legado B127 y
    bypass B88), pero la entrega por `enviarToqueSelector`
    re-promociona la UI si hay ventana visible (V5): con
    ventana NO visible, ese mismo camino re-encolaría el
    ítem (`dyld.go:4722-4726`) —límite declarado: el
    escenario no falsifica ese subcaso porque el fixture
    siempre tiene ventana clave visible—.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullTerminadaUIInactiva' -v ./maquina/
    === RUN   TestPullTerminadaUIInactivaB130
        pullrefresh_uiinactiva_b130_test.go:119: pull-terminada-sinUI: legado y bypass se entregan pese a UI inactiva (promoción V5 en la entrega), divergencia declarada frente al guard FIFO de Paso
    --- PASS: TestPullTerminadaUIInactivaB130 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.271s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B131 (2026-12-11, misma rama, sin push; commits
  `205e3bb` arreglo, `0f351b9` test —este handoff va en el
  siguiente). Arreglo MÍNIMO de producción asentado en B130
  (su siguiente vía, no abierta allí por ser tests-only):
  `reiniciarEstado` limpia `colaToques` al reiniciar el HLE.
  - CAMBIO acotado con líneas: `m.colaToques = nil` añadido en
    `reiniciarEstado` (`maquina.go:673`), junto al reset ya
    existente de `tocoPendiente=false` (`:668` en esta rama
    pre-cambio; el bloque de resets de cola queda contiguo),
    con comentario B131: la cola de la vida anterior no
    sobrevive al reinicio — el HLE vuelve a cero
    (`m.HLE=nuevoEstadoHLE()`) y entregar ítems viejos tras
    `Reiniciar` sería entrega espuria de transiciones de la
    ejecución anterior. Ningún otro comportamiento se toca:
    antes de aplicar, grep de suites con `Reiniciar` en tests
    (`TestRecursosSobrevivenReinicio` —error sin imagen, ni
    llega al reset— y `TestReiniciar` —re-ejecución hud
    determinista sin cola—): ninguna esperaba supervivencia
    de cola tras reiniciar, así que no hay camino legítimo
    dependiente de ella (evidencia en la corrida focal
    abajo, ambas verdes sin tocar sus tests).
  - EVIDENCIA (`TestReiniciarLimpiaColaB131`, contadores del
    arnés B127/B128): con la cola MIXTA viva montada por vía
    real (legado ended dy=100 en terminada + bypass detrás
    por `encolarToqueVista`, estado `terminada=true`,
    `panActivo=true`, len==2), `Reiniciar()` deja
    `len(colaToques)==0` al instante (y los resets previos
    `tocoPendiente=false`/`terminada=false` intactos); el
    drenado posterior por las vías de producción
    (`Ejecutar`/`DespacharEventoUI`, arnés de B127/B128) no
    entrega ningún ítem de la vida anterior: sin marcas
    (`Mensajes` vacío), sin eventos nuevos por ese drenado
    (delta `EventosBucle` 0 sobre el contador del HLE nuevo)
    y la vista del refresh de la vida anterior ya no existe
    en el HLE nuevo. Invariante restaurado: tras Reiniciar,
    ningún toque encolado antes del reinicio se entrega en
    la vida nueva.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestReiniciar' -v ./maquina/
    === RUN   TestReiniciar
    --- PASS: TestReiniciar (0.00s)
    === RUN   TestReiniciarLimpiaColaB131
        reiniciar_cola_b131_test.go:66: reiniciar-cola: cola mixta viva limpiada al reiniciar y sin entregas espurias al drenar
    --- PASS: TestReiniciarLimpiaColaB131 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestRecursosSobrevivenReinicio|TestScrollPanIdleIntercalado|TestPull' ./maquina/
    ok  \tnucleo/maquina\t0.019s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.298s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B132 (2026-12-11, misma rama, sin push; commits
  `9c8a6e5` arreglo, `54b192c` test —este handoff va en el
  siguiente). Caracterización y arreglo condicionado del
  estado `panActivo` superviviente a `Reiniciar` (nota menor
  del crítico de B131: `reiniciarEstado` no reseteaba ningún
  campo de pan — verificado por grep: solo las declaraciones
  en `maquina.go:328-334`—):
  - ESTADO MEDIDO tras `Reiniciar()` con un pan vivo montado
    por maquinaria real (began directo con captura sobre el
    scroll, `panActivo=true`, latch puesto): ANTES del
    arreglo sobrevivían `panActivo=true`,
    `panScroll=0x4300`, `panX0=160`, `panY0=100` (offsets a 0
    por ser el origen), `panRefrescoHecho=false` de grado y
    `cola=0` (la cola sí la limpiaba B131); el latch
    `ToquesUIKit` ya lo reseteaba el reinicio preexistente
    (`maquina.go:661`).
  - CONSUMO ESPURIO DEMOSTRADO (rojo pre-arreglo citado
    abajo): en la vida nueva, con un scroll+refresh nuevos
    montados en los mismos ids del fixture, un ended
    residual SIN began nuevo en esa vida fue consumido por
    el intercept del pan superviviente (`aplicarPan` con
    coords viejas) y disparó el pull del refresh nuevo sin
    gesto en esta vida. Evidencia suficiente para el arreglo
    (punto 2 del encargo), sin afirmar nada más allá del
    escenario medido.
  - ARREGLO mínimo aplicado: reset de los seis campos de pan
    (`panActivo=false`, `panScroll=0`, `panX0/panY0=0`,
    `panOffX0/panOffY0=0`, `panRefrescoHecho=false`) en
    `reiniciarEstado` (`maquina.go:680` en esta rama, junto a
    la limpieza de cola de B131), con comentario B132. Tras
    el arreglo el mismo test queda verde: estado de pan a
    cero tras Reiniciar, ended residual sin disparo ni
    offset aplicado ni delta, y el gesto nuevo completo
    (began sobrescribe) sigue disparando una vez — el camino
    sano no depende de estado superviviente—.
  - Sin regresión: `TestReiniciar`,
    `TestRecursosSobrevivenReinicio`, el escenario B27 de
    idle intercalado (sin tocar su test) y el focal pull
    completo verdes en la misma corrida (abajo); gate
    completo en HEAD.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestReiniciarPanActivo' -v ./maquina/   (antes del arreglo)
    === RUN   TestReiniciarPanActivoB132
        reiniciar_pan_b132_test.go:37: tras Reiniciar: panActivo=true panScroll=0x4300 panX0=160 panY0=100 panOff=(0,0) latch=false hecho=false cola=0
        reiniciar_pan_b132_test.go:75: ended residual tras Reiniciar disparó el pull de la vida nueva (consumo espurio del panActivo superviviente)
    --- FAIL: TestReiniciarPanActivoB132 (0.00s)
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestReiniciarPanActivo' -v ./maquina/   (tras el arreglo)
    === RUN   TestReiniciarPanActivoB132
        reiniciar_pan_b132_test.go:37: tras Reiniciar: panActivo=false panScroll=0x0 panX0=0 panY0=0 panOff=(0,0) latch=false hecho=false cola=0
        reiniciar_pan_b132_test.go:104: reiniciar-pan: sin consumo espurio del ended residual y gesto nuevo dispara
    --- PASS: TestReiniciarPanActivoB132 (0.00s)
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestReiniciar|TestRecursosSobrevivenReinicio|TestScrollPanIdleIntercalado|TestPull' ./maquina/
    ok  \tnucleo/maquina\t0.015s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.316s
    ok  \tnucleo/loader\t0.002s
    ```

- Entrega B133 (2026-12-11, misma rama, sin push; commits
  `1aa0881` arreglo, `14c80cb` tests —este handoff va en el
  siguiente). Cierre por familia de los campos `*Activo` de
  gesto supervivientes a `reiniciarEstado` (tras B131 cola y
  B132 pan), espejo de B132 por familia con rojo solo donde
  el test demuestra consumo espurio tras reiniciar:
  - INVENTARIO con líneas (struct `Maquina`, esta rama;
    `reiniciarEstado` en `maquina.go:582`, resets existentes
    solo cola B131 `:673` y pan B132 `:680` pre-B133): pan
    `panActivo/panScroll/panX0/panY0/panOffX0/panOffY0/
    panRefrescoHecho` `:328-334` (reseteado B132); slider
    `sliderActivo/sliderObj/sliderX0/sliderValor0/
    sliderRelativo` `:337-341`; stepper
    `stepperActivo/stepperObj` `:344-345`; segmentado
    `segmentadoActivo/segmentadoObj` `:348-349`; picker
    `pickerActivo/pickerObj` `:353-354`; página
    `paginaActivo/paginaObj` `:357-358`; toolbar
    `toolbarActivo/toolbarObj` `:361-362`; navItem
    `navItemActivo/navItemBar/navItemObj/navItemEsIzq`
    `:365-368`; alerta `alertaActivo/alertaObj` `:371-372`;
    panRecog `panRecogActivo/panRecogObj` `:376-377`; pinch
    `pinchDedos/pinchDistIni` `:381-382`; rotación
    `rotAngIni` `:385`; `toqueActivo` `:300` (decidido en el
    seguimiento abajo: reseteado con test). (`alertaClicPend/
    Indice` `:389-390` no se tocan ni se afirma nada de ellos
    aquí.)
  - ROJO DEMOSTRADO → RESET (bloque B133 en
    `maquina.go:685`, junto a B131/B132): segmentado, picker,
    página y toolbar. En los cuatro, el ended residual sin
    began nuevo en la vida nueva (control recreado por clon
    de vista declarado en el fixture, patrón B132) consumió
    y mutó/despachó antes del arreglo (segmento 0→2, picker
    −1→2, página 2→0 consumida, item seg2 despachado) y tras
    el reset no consume nada (`Activo` a false/0 tras
    Reiniciar asertado, valor/selección intactos, delta 0) y
    el gesto nuevo completo sigue funcionando una vez.
  - INERTES declarados SIN reset (medidos): slider y stepper
    — el flag sobrevive (asertado true/obj tras Reiniciar)
    pero el ended residual muta igual con o sin flag porque
    el ended suelto aplica por DISEÑO B30/B32 (a diferencia
    del segmentado tracking-gated): el consumo no es
    atribuible al superviviente, así que no se resetea por
    ellas—; alerta y panRecog — sin clon (estado fresco de
    producción: `alertaCtrlDe` vacío / registro de
    recognizer vacío en la vida nueva) el ended residual no
    despacha nada (sin IMP de alerta/recognizer, delta 0;
    único efecto: el ended se consume sin dispatch) —.
  - SEGUIMIENTO B138 (commits `f558f97` arreglo, `20e355d`
    test invertido): arreglo mínimo que ABRE el bloque pan de
    `despacharToquesUIKit` en idle por camino real, con el
    test B137 invertido como evidencia (rojo pre-arreglo
    literal en el volcado abajo; en verde tras el arreglo).
    Diseño en dos mitades, ambas condicionadas: (1)
    LIBERACIÓN condicionada — al quedar sin evento activo en
    `FinalizarEvento` (rama de ámbitos `maquina.go:864-866` y
    rama legacy `:936-938`), se libera `ToquesUIKit=false` SOLO
    si hay toque encolado (`tocoPendiente=true` o cola no
    vacía) y sigue sin evento activo tras el drenado bypass;
    sin toque encolado el latch queda como está (guard B27
    intacto: el idle intercalado sin cola no cierra el pan,
    `TestScrollPanIdleIntercaladoB27` verde sin tocar su
    test). (2) EXTRACCIÓN al consumir — en el bloque pan del
    idle (`dyld.go:7568-7594`), al consumir el ended por
    `tocoPendiente` se saca ESE ended de la cola en el mismo
    consumo (último `touchesEnded` con las coords consumidas;
    si la cola queda vacía se limpian
    `tocoPendiente/colaToqueSel`, si quedan ítems se
    recalculan desde el nuevo último ítem de la cola
    —invariante de enqueue: `tocoPendiente` refleja el último
    encolado, `dyld.go:7589-7591`—) de modo que el
    drenado FIFO posterior no lo re-entrega: entrega única
    en ambas vías, orden FIFO del resto intacto. Evidencia:
    el mismo gesto de B137 (began directo con latch/panActivo,
    ended encolado con bucle ocupado, cierre sin preservar
    ⇒ terminada) ahora consume el ended EN el bloque idle
    tras la sonda `DespacharEventoUI()` directa: latch
    liberado asertado tras el cierre con toque encolado,
    dy=100 dispara exactamente una vez (`isRefreshing` true
    por getter, pan cerrado, cola vacía por extracción),
    dy=60 consume sin inicio, deshabilitado consume sin
    inicio y rehabilitar + gesto nuevo completo dispara una
    vez; el drenado posterior no re-entrega (sin segundo
    disparo, delta 0 en todo). CASO LÍMITE medido
    (condición B138, tests-only, sin arreglo nuevo):
    `TestPullDespacharExtraccionLimiteB138` monta
    [ended@C, moved@C] en terminada: la extracción busca el
    último `touchesEnded` con las coords consumidas y extrae
    el ended (índice 0), dejando el moved solo en cola
    (`tocoPendiente` recalculado desde ese nuevo último
    ítem); al drenar después, el moved restante se entrega a
    la cadena genérica sin redisparar el pull (hecho del
    modelo fijado tal cual — ni doble entrega ni pérdida en
    este caso—; con dos ended@C quedaría un resto para el
    FIFO posterior — MEDIDO en B139 (`90f63cd`, corregido en
    B139-condiciones): la sonda idle extrae un ended@C y
    dispara una vez (pan cerrado, refresco en curso), queda
    un ended@C en cola (len==1, `tocoPendiente` recalculado a
    ese resto). INDISTINGUIBILIDAD declarada: los dos
    ended@C son ítems idénticos sin seq/id (`toqueEnCola` sin
    campo de secuencia), luego «extrae el último / queda el
    primero» vale por LECTURA del bucle inverso desde len-1
    en la extracción (`dyld.go:7578`), NO por observación —
    el test pasaría igual extrayendo el índice 0. Entrega del
    resto ASERTADA (no inferida de cola vacía: el pop precede
    a la llamada en el drenado legado y su error se descarta,
    `maquina.go:1267-1283`): delta `ToquesEntregados` == 1 en
    el drenado posterior y conteo Diag de arranques del hook
    (`dyld.go:4680`) == 1 en todo el escenario; el resto se
    entrega una vez a la cadena genérica SIN redisparar el
    pull (pan ya cerrado; refresco sostenido, sin segundo
    disparo ni segunda marca, delta 0 por tramo) — ni doble
    entrega ni pérdida; sin began nuevo intermedio no se
    consume como gesto nuevo legítimo). MEDIDO en B140
    (`a7bb4fb`, tests-only): con dos ended de coords DISTINTAS
    [ended@C1=(160,180), ended@C2=(160,200)] encolados por la
    vía real (dos `EnviarToque` ended con bucle ocupado, sin
    manipulación de fixture), la extracción es OBSERVABLE por
    coords: la sonda consume por C2 (`tocoPendiente` = último
    encolado) y extrae el ended@C2 — el resto en cola es
    ended@C1 por lectura de coords tras la sonda (len==1,
    `tocoPendiente` recalculado a C1)— y dispara el pull una
    vez; al drenar después, el resto@C1 se entrega una vez a
    la cadena genérica SIN redisparar (delta
    `ToquesEntregados` == 1 en ese tramo, Diag de arranques
    == 1 en todo el escenario, cola vacía al final). La
    identidad extraído/resto deja de ser solo lectura del
    bucle inverso: con coords distintas se discrimina por
    ejecución.
    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullDespacharToquesBloque' -v ./maquina/   (antes del arreglo)
        pullrefresh_despachar_b137_test.go:50: latch no liberado al quedar sin evento con toque encolado (liberación condicionada B138)
    --- FAIL: TestPullDespacharToquesBloqueB138 (0.00s)
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestPullDespacharToquesBloque' -v ./maquina/   (tras el arreglo)
        pullrefresh_despachar_b137_test.go:103: pull-despachar-bloque: idle consume y extrae el ended (dy100 una vez, dy60/deshab sin inicio)
    --- PASS: TestPullDespacharToquesBloqueB138 (0.00s)
    ok  \tnucleo/maquina\t0.003s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestScrollPanIdleIntercalado|TestPull' ./maquina/
    ok  \tnucleo/maquina\t0.014s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.299s
    ok  \tnucleo/loader\t0.002s
    ```
    navItem — ídem sin clon (sin barra/items en la vida
    nueva: ningún IMP de item se alcanza, delta 0; con clon
    CORRECTO desde `ItemsBarra` SÍ despachaba espurio —
    corregido en el seguimiento abajo)—.
  - PINCH/ROTACIÓN inertes por lectura de consumo (sin test
    de ejecución propio, declarado): ninguna ruta ended
    mono-toque lee `pinchDedos`/`pinchDistIni`/`rotAngIni`;
    la captura de un pinch/rotación nuevo reasigna
    `pinchDistIni` (`dyld.go:4428`, `:4511`) y `rotAngIni`
    (`dyld.go:4522`) al apoyar el segundo dedo, y ambos se
    ponen a 0 al terminar el gesto (`dyld.go:4327-4328`,
    `:4926-4934`). Sin reset en esta tarea.
  - SEGUIMIENTO (condiciones del crítico de B133, commits
    `3d138d5` arreglo, `b248ab0` tests): tres familias
    declaradas inertes sin clon SÍ despachan espurio con
    recreación clonada en la vida nueva (mismo criterio que
    toolbar: clon declarado de fixture tras montaje real) —
    alerta (ended residual → PC 0x7610 aceptar), panRecog
    (moved+ended residuales → alMover: 0x7700) — y se les
    añade reset en `reiniciarEstado` (bloque B133-seguimiento
    en `maquina.go`, junto a B133): `alertaActivo/alertaObj`,
    `panRecogActivo/panRecogObj`. navItem entraba en esta
    lista por el clon CORRECTO desde `ItemsBarra` (producción
    lee `ItemsBarra` en `dyld.go:6866`, no `ItemsNav` como
    clonó por error el primer test): con el clon correcto el
    ended residual despachaba izq: (rojo pre-arreglo
    PC 0x7300 medido), así que `navItemActivo/navItemBar/
    navItemObj/navItemEsIzq` también se resetean en el mismo
    bloque; el «inerte incluso con clon» previo era inercia
    artificial por el mapa equivocado, corregida aquí.
  - PINCH/ROTACIÓN: el dedo superviviente SÍ abre par con un
    dedo-1 nuevo sin dedo-0 nuevo (began dedo-1 lee
    `pinchDedos[0].abajo` en `dyld.go:4421`/`4502` antes de
    reasignar distancia/ángulo) — rojo medido: dedo-1
    residual quedó abajo y reconoció. Reset vía el helper
    existente `reiniciarPinch()` (`dyld.go:4325`: dedos +
    `pinchDistIni` + `rotAngIni` a cero) invocado desde
    `reiniciarEstado`; tras el arreglo el dedo-1 residual se
    ignora (sin par, distIni 0, sin dispatch) y el pinch
    nuevo completo reconoce una vez. La rotación entra por
    el mismo helper (mismo slot de dos dedos), sin ruta
    separada que la exima de lectura pre-reasignación.
  - `toqueActivo` (`maquina.go:300`, fuera de la tabla
    inicial): DECIDIDO con test — sobrevive a Reiniciar
    (medido true tras reinicio con toque vivo) y hace que
    `count` sobre el conjunto allTouches devuelva 1 sin
    toque nuevo (`dyld.go:692`; gemelo en
    `countByEnumerating...` `:708`): lectura superviviente
    observable. Reset `toqueActivo=false` en el mismo bloque
    B133-seguimiento; tras el arreglo `count` vuelve a 0.
  - SLIDER RELATIVO (incierto cerrado): con captura sobre el
    thumb (began x=62, borde del thumb con valor 25:
    thumbX=62 según `dyld.go:5177-5178`), el ended residual
    en x=180 muta a 84 por la vía relativa superviviente
    (`dyld.go:6356-6357`) frente a 80 del ended suelto
    absoluto (`:6358-6362`): magnitud distinta atribuible al
    superviviente — rojo demostrado solo en relativo. Reset
    de los campos slider (`sliderActivo/Obj/X0/Valor0/
    Relativo`) en el bloque B133-seguimiento; tras el
    arreglo el residual da 80 absoluto y el gesto nuevo
    aplica su valor. Stepper queda sin tocar (ended suelto
    B32, sin flag en su vía — confirmado en la corrida).
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestReiniciarGesto' -v ./maquina/   (antes del arreglo, solo familias con reset)
    reiniciar_gesto_b133_test.go:50: slider tras Reiniciar: activo=true obj=0x4000
    reiniciar_gesto_b133_test.go:57: slider valor=80 tras ended residual post-Reiniciar, esperado 25 intacto (sin consumo espurio)
    --- FAIL: TestReiniciarGestoSliderB133 (0.00s)
    reiniciar_gesto_b133_test.go:96: stepper valor=51 tras ended residual, esperado 50 intacto (sin consumo espurio)
    --- FAIL: TestReiniciarGestoStepperB133 (0.00s)
    reiniciar_gesto_b133_test.go:132: segmentado sel=2 tras ended residual, esperado 0 intacto (sin consumo espurio)
    --- FAIL: TestReiniciarGestoSegmentadoB133 (0.00s)
    reiniciar_gesto_b133_test.go:166: picker comp1=2 tras ended residual, esperado -1 intacto (sin consumo espurio)
    --- FAIL: TestReiniciarGestoPickerB133 (0.00s)
    reiniciar_gesto_b133_test.go:199: pagina=0 tras ended residual, esperado 2 intacto (sin consumo espurio)
    --- FAIL: TestReiniciarGestoPaginaB133 (0.00s)
    reiniciar_gesto2_b133_test.go:38: ended residual despachó el item seg2 del toolbar nuevo (consumo espurio)
    --- FAIL: TestReiniciarGestoToolbarB133 (0.00s)
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestReiniciarGesto' -v ./maquina/   (tras el arreglo)
    slider tras Reiniciar: activo=true obj=0x4000 (superviviente declarado)
    stepper tras Reiniciar: activo=true obj=0x4000 (superviviente declarado)
    segmentado tras Reiniciar: activo=false obj=0x0
    picker tras Reiniciar: activo=false obj=0x0
    pagina tras Reiniciar: activo=false obj=0x0
    toolbar tras Reiniciar: activo=false obj=0x0
    alerta tras Reiniciar: activo=true obj=0x4000 (superviviente declarado)
    panRecog tras Reiniciar: activo=true obj=0x4004 (superviviente declarado)
    navItem tras Reiniciar: activo=true obj=0x4004 bar=0x4000 (superviviente declarado)
    --- PASS: TestReiniciarGestoSliderB133 / StepperB133 / SegmentadoB133 / PickerB133 / PaginaB133 / ToolbarB133 / AlertaB133 / PanRecogB133 / NavItemB133
    PASS
    ok  \tnucleo/maquina\t0.008s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestReiniciar|TestRecursosSobrevivenReinicio|TestScrollPanIdleIntercalado|TestPull' ./maquina/
    ok  \tnucleo/maquina\t0.023s
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.280s
    ok  \tnucleo/loader\t0.003s
    ```

- Entrega B134 (2026-12-11, misma rama, sin push; commits
  `2052e96` escena 45 generador+JSON, `e6b59bc` test —este
  handoff va en el siguiente). Cuadragésima quinta escena web
  ejecutable de pull-to-refresh
  `web/demos/uikit45.json` (bundle `demo.nucleo.uikit45`, NO
  registrada en `web/demos.js`: eso lo hará V con esta evidencia;
  ruta `demos/uikit45.json`, 1576 B, sha256 nuevo
  `dfb38411…aebb4669`), generada por `cmd/genbin/uikit45.go`
  reutilizando el mini-ensamblador y el campo `clases`, patrón
  de las escenas previas (escenas 1–44 y demás fixtures de
  genbin byte a byte intactos: árbol limpio tras regenerar dos
  veces). Mapa: el ARM de la demo crea por `_objc_msgSend`
  (svc #7) la ventana clave visible, un `UIScrollView`
  (0,0,320,240) con contenido desplazable en Y vía el setter
  real `setContentSize:` 320×600 (`dyld.go:1790`, superficie
  B13 — la misma que fija la escena 3 desde código demo,
  uikit3.go:148-151: floats en r2/r3—) hijo de la ventana, y
  un `UIRefreshControl` (20,20,200,36) ADJUNTO al scroll por
  jerarquía real (`addSubview:` sobre el scroll ⇒
  `Padre==scroll`, como fija el adjunto B115 — NO standalone
  de ventana como en la escena 42/B114—) con título
  «Actualizando» vía `setAttributedTitle:` (NSString creado
  por la demo con `[NSString stringWithUTF8String:]`,
  superficie B74). Sin delegate ni `metodos`: la evidencia
  es el getter `isRefreshing`. Test por la vía real
  (`TestDemoUIKit45B134`: loader JSON → `Ejecutar`, sin montar
  HLE a mano ni fijar `UIActiva` — promoción V5 en el primer
  toque; el refresh se localiza por `Padre==scroll` leído del
  fixture y se cruza con `refrescoAdjunto`, sin depender solo
  de posición—): precondición `isRefreshing=false`, título
  «Actualizando» por getter y offset (0,0) por el getter
  `contentOffset` sret en el tope; (a) gestos directos desde
  el tope began (160,100) dentro del rect del scroll
  (0,0,320,240): dy=40 y dy=60 exacto ⇒ sin inicio; dy=100
  ⇒ `isRefreshing` true exactamente una vez por getter svc #7
  tras el moved sobre-umbral, sostenido al continuar el pan
  (220→230) y tras ended (umbral exacto 60 estricto, B115);
  (b) `endRefreshing` apaga y, con offset programático
  (0,66) vía `setContentOffset:`, el mismo dy=100 NO dispara
  (solo desde el tope, B115). Delta `EventosBucle` 0 en todo
  el escenario (sin dispatch modelado). Determinismo: dos
  regeneraciones seguidas dejan el árbol limpio y el mismo
  sha256. Servida en el 8773 (sigue vivo):
  `curl …/demos/uikit45.json` → `200 1576`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run TestDemoUIKit45B134 -v ./maquina/
    === RUN   TestDemoUIKit45B134
        uikit45_demo_b134_test.go:102: uikit45-demo: ventana=0x4000 scroll=0x4004 refresh=0x4008 adjunto titulo=Actualizando
        uikit45_demo_b134_test.go:149: uikit45-pull: dy40/60 sin inicio, dy100 en tope dispara una vez, no-tope sin disparo
    --- PASS: TestDemoUIKit45B134 (0.00s)
    PASS
    ok  \tnucleo/maquina\t0.002s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\\\\n' http://127.0.0.1:8773/demos/uikit45.json
    200 1576
    $ sha256sum web/demos/uikit45.json
    dfb3841129ee77ce45332dcbdb27c17637fe1183cbaf17c09d908eccaebb4669  web/demos/uikit45.json
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  \tnucleo/maquina\t0.271s
    ok  \tnucleo/loader\t0.003s
    ```
  - SEGUIMIENTO B135 (commit `4d9c57a`, tests-only): el test
    de la escena endurece el «exactamente una vez» contando
    arranques por transiciones observadas: tras CADA
    moved/ended del gesto se lee `isRefreshing` por getter
    svc #7 (sin pasos ocultos entre lecturas; mismo arnés
    B115 de lectura entre fases) y se cuentan los bordes
    false→true: dy=100 continuado (moved 200→230 + ended)
    = 1 exactamente, asertado ya tras el primer moved y al
    final del gesto; dy=40, dy=60 exacto y el subcaso no-tope
    = 0 transiciones, asertados igual con contador propio.
    La aserción primaria es la de transiciones observadas
    (no el Diag del hook B115, no cruzado aquí).
  - SEGUIMIENTO B136 (commit `6fa0e61`, tests-only):
    caracterización por ejecución del drenado en terminada
    SIN ventana visible (límite asentado en B130; sin
    cambios de producción). «Sin ventana» en este modelo =
    `VentanaVisible=false` + `UIActiva=false` +
    `VistaObjeto=0` (los tres campos que `enviarToqueSelector`
    consulta en `dyld.go:4711-4727` para promover (V5) o
    re-encolar): producción nunca asigna literalmente
    `UIActiva/VentanaVisible=false` ni `VistaObjeto=0` (solo
    `=true` en IniciarUIKit/promoción/timer y
    `makeKeyAndVisible`); el cero TAMBIÉN llega por reset a
    cero del struct (`reiniciarEstado` pone
    `m.HLE=nuevoEstadoHLE()` en `maquina.go:614`, sin esos
    campos ⇒ false/0), pero B131 (`maquina.go:673`
    `colaToques=nil`) cierra ya la vía Reiniciar+`_exit` de
    B130 (cola vacía y `terminada=false` tras reiniciar): en
    esta rama ese camino ya no deja cola viva que drenar.
    El estado de este test se falsea a mano en el fixture
    tras el montaje real (manipulación declarada, patrón
    B130) y el resultado es un hecho del modelo ante esa
    manipulación, sin citar B130 como alcanzable en B136.
    MEDIDO por ítem (pre-drenado asertado en ambos: ítem en
    cola, UI inactiva declarada, sin inicio ni marcas):
    LEGADO (ended dy=100, escenario B127): sin ventana el
    drenado en terminada lo RE-ENCOLA sin entregar (sigue en
    cola, len 1, sin pérdida; la rama else de V5 en
    `dyld.go:4722-4726`); despierta y sin UI, el guard FIFO
    de `Paso` (`UIActiva∧VistaObjeto!=0`) deja el ítem
    varado hasta un toque directo que promueve; al volver
    visible vía `makeKeyAndVisible` por dispatch
    (`dyld.go:2893-2898`) + promover se entrega una vez y
    dispara el pull.
    BYPASS solo (montaje B128): sin ventana se re-encola
    como ítem PLAIN (el re-encolo de V5 usa `encolarToque`,
    sin vista/bypass) sin entregar ni marcar; al volver
    visible vía `makeKeyAndVisible` + promover se entrega como ended genérico a la
    misma VistaPrueba destino y marca «BYPASS» exactamente
    una vez vía su IMP (destino == vista genérica de este
    fixture, medido). Delta `EventosBucle` 0 en ambos
    subcasos. Divergencia declarada frente al guard FIFO de
    `Paso` (`maquina.go:1157` en esta rama): los drenados en terminada
    (legado B127 y bypass B88) no lo exigen, pero la entrega
    misma re-promociona (V5) o re-encola según visibilidad —
    sin «arreglarla» en esta tarea.
  - SEGUIMIENTO B137 (commit `a492b7f`, tests-only):
    inalcanzabilidad MEDIDA del bloque idle de
    `despacharToquesUIKit` (ended por `tocoPendiente`
    consumido en idle; límite asentado desde B117/B126/B127,
    donde la vía abierta fue el drenado legado en terminada,
    no ese bloque). Enumeración en esta rama (grep código
    no-test): `ToquesUIKit=false` SOLO en `reiniciarEstado`
    (`maquina.go:661`), en el drenado FIFO de `Paso`
    (`maquina.go:1164`, justo antes de entregar el ítem) y en
    el drenado legado en terminada (`maquina.go:1266`, mismo
    patrón); toda entrega CON UI activa repone el latch a
    true (captura del pan `dyld.go:5449` y demás sitios); los
    dos returns sin latch de `enviarToqueSelector`
    (`dyld.go:4806` re-encolo sin ventana, `:4816` encolado
    con evento activo) exigen UI inactiva con pan vivo —
    inalcanzable en producción (la captura exige UIActiva y
    nadie la pone a false salvo tests/reinicio, que mata el
    pan) — matiz B137-condición.
    `panActivo=true` SOLO en `dyld.go:5444` (captura del
    began), seguido del latch a true (`:5369`). Callers de
    `DespacharEventoUI`: temporizador de `Paso`
    (`maquina.go:1025`, máquina corriendo), rama terminada de
    `AtenderFlujoEventos` (`maquina.go:1275`), svcRunLoop
    (llamada en `maquina.go:1659`; guarda del case en
    `:1657`) y el host `cmd/engine/main.go:257`.
    Conclusión: no existe ventana latch=false con
    panActivo=true fuera del instante interno del drenado
    (la propia entrega repone el latch) — el bloque pan de
    `despacharToquesUIKit` (`dyld.go:7568-7576`) es
    inalcanzable por camino real sin falsear el latch a
    mano, y falsearlo sería montar estado que producción
    nunca produce. Test
    (`TestPullDespacharToquesBloqueB137`): secuencia natural
    B127 (began directo con latch/panActivo puestos, ended
    encolado con bucle ocupado, cierre sin preservar ⇒
    terminada) + sonda `DespacharEventoUI()` directa: sale
    por el guard del latch sin tocar el bloque pan (sin
    disparo, pan sigue activo, ended sigue en cola en ambos
    subcasos habilitado/deshabilitado); el contraste B127
    (mismo gesto drenado por la vía legado en terminada)
    dispara/no-inicia según B113 como ya fijado. SIN arreglo
    de producción en esta tarea (punto 2: solo si el test lo
    justificara como acotado; la inalcanzabilidad medida no
    lo justifica por sí sola). SIGUIENTE VÍA declarada sin
    aplicarla: liberar el latch condicionado a toque
    encolado al quedar sin evento activo (FinalizarEvento)
    + sacar el ended de la cola al consumirlo en el bloque
    idle (evitar doble entrega), preservando el guard B27
    (coords `tocoPendiente`, no TocX/TocY rancios) — tarea
    posterior con su rojo/verde propio.
  - SEGUIMIENTO B141 (commits `9cc3299` arreglo, `5993889`
    test): extracción idle con BYPASS detrás del legado
    medida y corregida. Escenario: cola [ended@C legado,
    bypass-ended@C] en terminada (legado por vía real B127;
    bypass por la función real `encolarToqueVista` a la
    VistaPrueba con IMP real que marca, manipulación de
    fixture declarada como en B128, detrás del legado).
    MEDIDO pre-arreglo: la búsqueda del último
    `touchesEnded` con las coords consumidas (C=(160,200),
    las del bypass = último encolado vía `tocoPendiente`)
    extraía el BYPASS (resto = legado sin bypass,
    `bypass=false vista=0x0`, rojo literal abajo): la
    entrega propia del bypass se perdía como ítem bypass
    (la marca «casual» venía de la entrega genérica del
    legado al mismo IMP de la VistaPrueba). ARREGLO mínimo
    (`dyld.go` extracción): la búsqueda excluye ítems bypass
    (`!it.bypass`) — el bypass-ended con mismas coords NO es
    el ended del pan; su entrega propia queda intacta en la
    cola. Tras el arreglo: la sonda extrae el LEGADO (resto
    = bypass@C asertado, `tocoPendiente` recalculado a él),
    dispara el pull una vez, y el resto bypass se entrega
    exactamente una vez por su camino propio (marca
    «BYPASS» única, delta `ToquesEntregados` == 1 en ese
    tramo, Diag de arranques == 1 en todo el escenario, cola
    vacía, delta 0 por tramo). Sin began intermedio afirmado
    (fuera de este escenario). Rojo pre-arreglo literal:
    `pull-bypass-detras: resto tras sonda = sel="touchesEnded:withEvent:" bypass=false vista=0x0 coords=(160,200)` /
    `la extracción se quedó el bypass@C y dejó el legado: resto={...bypass:false} (esperado el bypass como resto...)` FAIL;
    verde tras el arreglo con el resto `bypass=true vista=0x9000`.
  - SEGUIMIENTO B142 (commit `2547afc`, tests-only): caso
    solo-bypass de la extracción idle medido sin defecto
    (`TestPullDespacharSoloBypassB142`): cola
    [bypass-ended@C] como ÚNICO ítem con el pan capturado vivo
    y el flujo en terminada. Matiz de montaje medido: el
    bypass se encola DESPUÉS del cierre sin preservar (encolarlo
    antes haría que `FinalizarEvento` lo drenara de cabeza en
    el acto, B88), así que al cerrar no había toque encolado
    y la liberación condicionada B138 NO se libera (latch
    sigue puesto, asertado). La sonda `DespacharEventoUI()`
    directa sale por el guard del latch sin tocar el bloque
    pan: no consume las coords del bypass como ended del pan
    (sin disparo, pan sigue activo, bypass intacto en cola).
    Al drenar después por producción, el bypass se entrega
    exactamente una vez por su camino (marca «BYPASS» única,
    delta `ToquesEntregados` == 1 en ese tramo, Diag de
    arranques == 0 en todo el escenario, refresco nunca
    iniciado). Sin doble lectura del ítem ni pérdida:
    tests-only sin producción (el arreglo de no-consumo no
    procede: la sonda ni siquiera entra al bloque).
  - SEGUIMIENTO B143 (commits `1b60e27` arreglo, `5c06a17`
    test): caso solo-bypass con el latch LIBERADO a mano
    (única manipulación declarada:
    `ToquesUIKit=false` en el fixture tras el montaje real —
    estado que producción solo alcanza en el instante interno
    del drenado FIFO de `Paso`, `maquina.go:1179`, NO un
    camino real completo). MEDIDO pre-arreglo: la sonda idle
    SÍ entraba al bloque pan (guard superado) y consumía las
    coords del bypass como ended del pan — disparo del pull
    con `panActivo=false` y el bypass intacto en cola
    (doble lectura del mismo ítem: coords-pan en la sonda +
    entrega bypass posterior; rojo literal:
    `tras sonda solo-bypass-liberado: refrescando=true
    panActivo=false cola=1` /
    `la sonda idle consumió las coords del bypass como ended
    del pan y disparó el pull (doble lectura del ítem
    bypass)` FAIL). ARREGLO mínimo condicionado
    (`dyld.go`, bloque pan del idle): si el ítem pendiente
    (último encolado, `tocoPendiente`) es bypass y NO hay
    ningún ended legado con esas coords en la cola, el bloque
    pan NO consume esas coords (retorna sin tocar el pan ni
    caer a la cadena idle de abajo: la sonda sale sin
    disparo, pan sigue vivo, bypass intacto); con ended
    legado presente (p. ej. bypass detrás con mismas coords,
    B141) el bloque pan consume el legado como hasta ahora
    (extracción B141 intacta). Tras el arreglo: sonda sin
    consumo (sin disparo, pan vivo, bypass en cola), drenado
    posterior entrega el bypass exactamente una vez por su
    camino (marca única, delta `ToquesEntregados` == 1 en ese
    tramo, Diag de arranques == 0 en todo) y B27/B115–B141
    verdes en la corrida focal.
  - SEGUIMIENTO B144 (commit `8de3c2d`, tests-only): camino
    `panActivo=false` con bypass pendiente medido sin
    dispatch espurio (`TestPullDespacharSinPanBypassB144`).
    Secuencia real: began directo del pan (captura), ended
    directo dy=100 que cierra el pan por la vía directa
    (dispara una vez, `panActivo=false` medido) +
    `endRefreshing` (base Diag de arranques == 1) + evento
    ocupado cerrado sin preservar (terminada; sin toque
    encolado al cerrar no hay liberación B138: latch asertado
    puesto) + bypass-ended@C=(160,200) encolado DESPUÉS por
    `encolarToqueVista` real a la VistaPrueba con IMP real.
    Eslabón que falta por camino real declarado: el estado
    pan-cerrado+terminada con latch liberado y solo-bypass
    pendiente no es alcanzable sin falsear el latch (en
    producción la liberación B138 exige toque encolado AL
    cerrar, y el bypass de cabeza se drenaría en el acto en
    `FinalizarEvento`, B88). Única manipulación declarada:
    `ToquesUIKit=false` a mano (como B143). Pre-sonda completo
    asertado. MEDIDO: la sonda `DespacharEventoUI()` directa
    no consume nada como pan — sale en el guard B143
    (pendiente bypass sin ended legado en cola,
    `dyld.go:7568-7587`, `return false` en `:7584-7585`) ANTES
    del bloque pan (`dyld.go:7588`) y de la cadena idle
    (`dyld.go:7598` en adelante); con `panActivo=false` el
    bloque pan tampoco habría aplicado — ambas capas quedan
    fijadas, la ejercida aquí es el guard (no
    `panActivo=false` como causa única). Sin disparo, pan
    sigue cerrado, `Mensajes` vacío, bypass intacto en cola
    por flag/vista/coords, Δ`ToquesEntregados` == 0 ASERTADO
    en la sonda (base pre-sonda → lectura post-sonda, sin
    pasos ocultos entre ambas salvo la propia sonda). Drenado posterior por producción
    (`AtenderFlujoEventos` drena el bypass de cabeza en
    terminada, B88): marca «BYPASS» exactamente una vez
    (conteo estricto), delta `ToquesEntregados` == 1 en ese
    tramo, Diag de arranques SIN delta sobre la base (solo el
    disparo legítimo inicial), refrescando false en todo tras
    `endRefreshing`. Sin doble lectura ni dispatch espurio:
    tests-only sin producción. Control en C en este fixture:
    solo scroll+refresh+botón hijo B27 (declarado); la sonda
    ni siquiera alcanza la cadena idle de abajo (retorna en
    el guard B143), así que no hay marca ni entrega suya.
  - SEGUIMIENTO B145 (commit `cdf57b4`, tests-only): extracción
    idle con bypass@C2 detrás de legado@C1, coords DISTINTAS
    (`TestPullDespacharBypassCoordDistintaB145`): C1=(160,180)
    legado por vía real (dy=80 desde began (160,100)), C2=(160,200)
    bypass por `encolarToqueVista` real a la VistaPrueba con IMP
    real, detrás. Latch liberado por camino real (el legado@C1
    ya estaba encolado al cerrar sin preservar ⇒ procede la
    liberación B138, sin manipulación). Pre-sonda completo
    asertado (ambos ítems sel/coords/bypass/vista, espejo a C2).
    MEDIDO en sonda: el guard B143 sale SIN consumir (pendiente
    bypass@C2 y sin ended legado@C2 en cola — el legado está a
    C1≠C2): sin disparo (Diag arranques 0, refrescando false),
    pan sigue vivo, AMBOS ítems intactos en cola en orden,
    Δ`ToquesEntregados`==0 asertado y Δ`EventosBucle`==0 en la
    sonda. Drenado posterior por producción (`Ejecutar` en
    terminada → `AtenderFlujoEventos`: legado FIFO primero,
    bypass después): el legado@C1 se entrega por el bloque pan
    con el pan aún vivo y DISPARA el pull una vez (dy=80>60;
    Diag total == 1 = sonda 0 + drenado-legado 1, refrescando
    true, pan cerrado — declarado como disparo del drenado del
    legado, no «sin disparo» a secas), y el bypass@C2 se
    entrega exactamente una vez por su camino (marca «BYPASS»
    única, conteo estricto). Δ`ToquesEntregados` del tramo de
    drenado == 1 MEDIDO, atribuido: el legado por pan retorna
    antes de incrementar (`dyld.go:5380-5391`) y su entrega se
    observa por Diag/refrescando/pan-cerrado; el bypass
    incrementa al entregar a su vista (`dyld.go:5435`). Cola
    vacía al final, Δ`EventosBucle` 0 por tramo. Sin doble
    entrega, pérdida ni disparo espurio atribuible a la
    extracción/guard: tests-only sin producción.
  - SEGUIMIENTO B146 (commit `5c167a3`, tests-only): orden
    inverso [bypass@C2, legado@C1] con coords DISTINTAS por la
    sonda idle (`TestPullDespacharBypassDelanteDistintoB146`).
    Montaje MEDIDO: encolar el bypass PRIMERO y cerrar sin
    preservar NO sostiene el orden — `FinalizarEvento` drena el
    bypass de cabeza en el acto (B88): tras el cierre la cola
    quedó solo con el legado@C1 (`terminada=false`, latch
    puesto, `mensajes=[]`; el evento bypass quedó iniciado sin
    ejecutar; log literal de la corrida de medición). La vía
    real no produce [bypass, legado] en terminada. Manipulación
    mínima declarada (única, punto 3): ambos ítems montados por
    camino real como en B145 ([legado@C1, bypass@C2] en
    terminada con latch liberado B138 sin manipulación) y luego
    REORDENACIÓN de la cola (swap) + ajuste del espejo
    `tocoPendiente` al nuevo último (legado@C1); sonda y drenado
    posteriores son producción sin tocar. Pre-sonda completo
    asertado ([bypass@C2, legado@C1] sel/coords/bypass/vista de
    ambos, espejo a C1, pan vivo, sin inicio ni marcas). MEDIDO
    en sonda: el pendiente es el legado@C1, el guard B143 NO
    sale, el bloque pan consume por C1 (dy=80>60) y DISPARA una
    vez en la sonda (Diag arranques == 1 atribuido a la sonda,
    refrescando true, pan cerrado); la extracción saca el
    legado@C1 (búsqueda por sel+coords C1) y el bypass@C2 queda
    intacto en cola (flag/vista/coords asertados,
    `tocoPendiente` recalculado a él); Δ`ToquesEntregados`==0 en
    la sonda (el bloque pan idle no incrementa) y
    Δ`EventosBucle`==0. Drenado posterior por producción
    (`Ejecutar` en terminada → `AtenderFlujoEventos` drena el
    bypass restante por su camino): marca «BYPASS» exactamente
    una vez (conteo estricto), Δ`ToquesEntregados` del tramo
    == 1 atribuido al bypass (incrementa al entregar a su
    vista, `dyld.go:5435`; el consumo pan de la sonda retornó
    antes de incrementar, como en B145), Diag total == 1 (sin
    segundo disparo), refrescando true sostenido, cola vacía.
    Sin afirmar el orden inverso como camino real: queda
    fijado solo bajo la reordenación declarada.
  - SEGUIMIENTO B147 (commit `036dfec`, tests-only): orden
    inverso con coords IGUALES [bypass@C, legado@C],
    C=(160,200) (`TestPullDespacharBypassDelanteIgualB147`).
    Montaje espejo de B146: ambos por camino real como en B141
    ([legado@C, bypass@C] en terminada con latch liberado B138
    sin manipulación) + reordenación declarada (swap) a
    [bypass@C, legado@C] con espejo `tocoPendiente` a C (último
    = legado; sel/coords idénticos en ambos ítems, distinguibles
    solo por flag bypass/vista — asertado). MEDIDO en sonda: el
    pendiente es el legado@C ⇒ el guard B143 NO sale; el bloque
    pan consume por C (dy=100>60) y DISPARA una vez en la sonda
    (Diag arranques == 1 sobre base pre-sonda 0, refrescando
    true, pan cerrado, Δ`ToquesEntregados`==0 asertado y
    Δ`EventosBucle`==0); la extracción por sel+coords C
    EXCLUYENDO bypass saca el LEGADO (único candidato
    no-bypass con esas coords; en esta orientación el escaneo
    inverso también lo halla primero por ser el último en
    cola —la exclusión aislada quedó fijada en [legado,bypass],
    B141—) y el bypass@C primero en cola queda intacto
    (flag/vista/coords asertados, `tocoPendiente` recalculado
    a él). Drenado
    posterior por producción (`Ejecutar` en terminada →
    `AtenderFlujoEventos` drena el bypass restante por su
    camino): marca «BYPASS» exactamente una vez (conteo
    estricto), Δ`ToquesEntregados` del tramo == 1 atribuido al
    bypass (incrementa al entregar a su vista, `dyld.go:5435`;
    el consumo pan de la sonda retornó antes de incrementar,
    como en B145), Diag total == 1 (sin segundo disparo),
    refrescando true sostenido, cola vacía. Sin doble entrega
    ni pérdida: tests-only sin producción.
  - SEGUIMIENTO B148 (commit `1269a36`, tests-only): bypass@C
    delante de moved@C sin ended legado
    (`TestPullDespacharBypassMovedB148`), C=(160,200). Montaje:
    el camino real produce [moved@C, bypass@C] (moved encolado
    por `EnviarToque` con bucle ocupado, bypass detrás por
    `encolarToqueVista` real; el orden directo [bypass, moved]
    no es montable — el bypass de cabeza se drena al cerrar,
    medido en B146—) ⇒ reordenación declarada de B146 (swap +
    espejo al moved) como única manipulación, con latch
    liberado B138 por camino real (el moved ya estaba encolado
    al cerrar). Pre-sonda completo asertado ([bypass-ended@C,
    moved@C] sel/coords/bypass/vista de ambos, espejo a C del
    moved, pan vivo, sin inicio ni marcas, base Diag == 0).
    MEDIDO en sonda: el guard B143 NO sale (pendiente moved, no
    bypass); el bloque pan SÍ consume las coords del moved vía
    `aplicarPan` y DISPARA el pull una vez (dy=100>60; Diag
    arranques == 1 sobre la base, refrescando true, pan
    cerrado, Δ`ToquesEntregados`==0 asertado y Δ`EventosBucle`
    ==0); la extracción por sel `touchesEnded`+coords C
    excluyendo bypass NO encuentra candidato (el bypass-ended
    queda excluido y el moved no es touchesEnded) y deja AMBOS
    ítems intactos en cola en orden (`tocoPendiente`
    recalculado al moved, último resto). Drenado posterior por
    producción (`Ejecutar` en terminada → `AtenderFlujoEventos`:
    bypass primero por su camino, moved después por la cadena
    genérica con el pan ya cerrado): cada ítem exactamente una
    vez — bypass marca «BYPASS» única (conteo estricto), moved
    sin marca IMP bypass — Δ`ToquesEntregados` del tramo == 2
    atribuido (bypass incrementa al entregar a su vista,
    `dyld.go:5514`; moved genérico incrementa en su endpoint
    de entrega `dyld.go:5568`/`5501`; el consumo pan de la
    sonda retornó antes de incrementar, como en B145), Diag
    total == 1 (el único disparo es el de la sonda; el moved
    al drenar no redispara con el pan cerrado), refrescando
    true sostenido, cola vacía. Sin doble entrega ni pérdida:
    tests-only sin producción (el consumo de coords del moved
    por el bloque pan idle es el hecho del modelo fijado tal
    cual, coherente con el caso límite de B138; un guard por
    sel exigiría rediseño de esa semántica y queda como vía
    siguiente declarada, no aplicada).
  - SEGUIMIENTO B149 (commit `4bc0054`, tests-only): cola
    [moved@C, bypass-ended@C] con C=(160,200), moved delante
    (`TestPullDespacharMovedDelanteBypassB149`). Montaje SIN
    reordenación — el orden que el camino real produce de forma
    natural (inverso exacto del de B148): began directo,
    bucle ocupado, moved@C PRIMERO por `EnviarToque` moved
    encolado, bypass-ended@C detrás por `encolarToqueVista`
    real a la VistaPrueba con IMP real, cierre sin preservar
    ⇒ terminada con latch liberado B138 por camino real (el
    moved ya estaba encolado al cerrar; ninguna manipulación).
    Pre-sonda completo asertado ([moved@C, bypass@C]
    sel/coords/bypass/vista de ambos, espejo a C del bypass
    último encolado, pan vivo, sin inicio ni marcas, base Diag
    == 0). MEDIDO en sonda: el guard B143 SALE sin consumir
    (pendiente bypass@C último y sin ended legado@C en cola:
    el moved no es touchesEnded) — sin disparo (Diag arranques
    0, refrescando false), pan sigue vivo, AMBOS ítems intactos
    en cola en orden, Δ`ToquesEntregados`==0 asertado y
    Δ`EventosBucle`==0 en la sonda (log literal:
    `refrescando=false panActivo=true cola=2
    entregadosDelta=0`). Drenado posterior por producción
    (`Ejecutar` en terminada → `AtenderFlujoEventos`: moved
    primero, bypass después): cada ítem exactamente una vez —
    el moved se entrega con el pan aún vivo por el bloque pan
    de `enviarToqueSelector` (aplica y retorna antes de
    incrementar, `dyld.go:5374-5378`) y DISPARA el pull una vez
    al drenar (dy=100>60), y el bypass se entrega por su
    camino (marca «BYPASS» única, conteo estricto) —,
    Δ`ToquesEntregados` del tramo == 1 MEDIDO atribuido solo
    al bypass (incrementa al entregar a su vista,
    `dyld.go:5435`; la entrega del moved se observa por
    Diag/refrescando), Diag total == 1 (sonda 0 + moved al
    drenar 1 + bypass 0; sin segundo disparo), refrescando
    true. MEDIDO además: el pan SIGUE ACTIVO tras el drenado —
    el bloque moved aplica y retorna sin cerrar el pan (solo
    un ended lo cierra, `dyld.go:5380-5391`) y en este
    escenario no llega ningún ended; la primera corrida del
    test asertaba «pan cerrado» y falló ahí (`pan sigue activo
    tras el drenado...`), corregida a lo medido. Cola vacía,
    Δ`EventosBucle` 0 por tramo. Sin doble entrega, pérdida ni
    disparo espurio atribuible al guard/extracción:
    tests-only sin producción. Sin began intermedio afirmado.
  - SEGUIMIENTO B150 (commit `e844941`, tests-only): cola
    [bypass-ended@C2, moved@C1] con coords DISTINTAS y el moved
    como último encolado (`TestPullDespacharBypassMovedDistintoB150`):
    C1=(160,180) (dy=80 desde began (160,100)), C2=(160,200).
    Montaje: el camino real produce [moved@C1, bypass@C2]
    (moved primero por `EnviarToque` con bucle ocupado,
    bypass detrás por `encolarToqueVista` real; el orden
    directo [bypass, moved] no es montable — el bypass de
    cabeza se drena al cerrar, medido en B146—) ⇒ reordenación
    declarada de B146 (swap + espejo al moved@C1) como única
    manipulación, con latch liberado B138 por camino real (el
    moved ya estaba encolado al cerrar sin preservar).
    Pre-sonda completo asertado ([bypass@C2, moved@C1]
    sel/coords/bypass/vista de ambos, espejo a C1 del moved,
    pan vivo, sin inicio ni marcas, base Diag == 0). MEDIDO en
    sonda: el guard B143 NO sale (pendiente moved@C1, no
    bypass); el bloque pan consume por C1 vía `aplicarPan` y
    DISPARA una vez (dy=80>60; Diag arranques == 1 sobre la
    base, refrescando true, pan cerrado por el bloque pan idle
    — medido `panActivo=false` tras la sonda, log literal
    `refrescando=true panActivo=false cola=2
    entregadosDelta=0`—, Δ`ToquesEntregados`==0 asertado y
    Δ`EventosBucle`==0); la extracción por sel
    `touchesEnded`+coords C1 excluyendo bypass NO encuentra
    candidato (el bypass-ended@C2 sí es touchesEnded pero a
    C2≠C1 y además excluido por bypass; el moved no es
    touchesEnded) y deja AMBOS intactos en orden
    (`tocoPendiente` recalculado al moved@C1, último resto).
    Drenado posterior por producción (`Ejecutar` en terminada
    → `AtenderFlujoEventos`: bypass primero por su camino,
    moved después por la cadena genérica con el pan ya cerrado
    por la sonda): cada ítem exactamente una vez — bypass
    marca «BYPASS» única (conteo estricto), moved sin marca IMP
    bypass — Δ`ToquesEntregados` del tramo == 2 atribuido
    (bypass incrementa al entregar a su vista, `dyld.go:5514`;
    moved genérico incrementa en su endpoint de entrega
    `dyld.go:5489`/`5501`; el consumo pan de la sonda retornó
    antes de incrementar, como en B145), Diag total == 1 (el
    único disparo es el de la sonda por C1; sin segundo
    disparo al drenar), refrescando true sostenido, pan sigue
    cerrado (sin began intermedio en este escenario), cola
    vacía. Sin doble entrega, pérdida ni disparo atribuible a
    extracción/guard: tests-only sin producción.
  - SEGUIMIENTO B151 (commit `d70ae57`, tests-only): cola
    [moved@C1, bypass-ended@C2] con coords DISTINTAS
    (`TestPullDespacharMovedDelanteDistintoB151`): C1=(160,180)
    (dy=80 desde began (160,100)), C2=(160,200). Montaje SIN
    reordenación — el orden que el camino real produce de forma
    natural (inverso exacto del de B150): began directo, bucle
    ocupado, moved@C1 PRIMERO por `EnviarToque` moved encolado,
    bypass-ended@C2 detrás por `encolarToqueVista` real a la
    VistaPrueba con IMP real, cierre sin preservar ⇒ terminada
    con latch liberado B138 por camino real (el moved@C1 ya
    estaba encolado al cerrar; ninguna manipulación).
    Pre-sonda completo asertado ([moved@C1, bypass@C2]
    sel/coords/bypass/vista de ambos, espejo a C2 del bypass
    último encolado, pan vivo, sin inicio ni marcas, base Diag
    == 0). MEDIDO en sonda: el guard B143 SALE sin consumir
    (pendiente bypass@C2 último y sin ended legado@C2 en cola:
    el moved@C1 no es touchesEnded y está a otras coords) —
    sin disparo (Diag arranques 0, refrescando false), pan
    sigue vivo, AMBOS ítems intactos en cola en orden
    moved-primero/bypass-detrás, Δ`ToquesEntregados`==0 asertado
    con base pre-sonda y Δ`EventosBucle`==0 en la sonda (log
    literal: `refrescando=false panActivo=true cola=2
    entregadosDelta=0`). Drenado posterior por producción
    (`Ejecutar` en terminada → `AtenderFlujoEventos`: moved
    primero con el pan aún vivo, bypass después por su
    camino): cada ítem exactamente una vez — el moved se
    entrega por el bloque pan de `enviarToqueSelector`
    (aplica por C1 y retorna antes de incrementar,
    `dyld.go:5454-5458` en esta rama) y DISPARA el pull una
    vez al drenar (dy=80>60), y el bypass se entrega por su
    camino con handler a la vista destino (marca «BYPASS»
    única, conteo estricto; incrementa en `dyld.go:5514`) —,
    Δ`ToquesEntregados` del tramo == 1 MEDIDO atribuido solo
    al bypass (la entrega del moved se observa por
    Diag/refrescando), Diag total == 1 (sonda 0 + moved al
    drenar 1 + bypass 0; sin segundo disparo), refrescando
    true. MEDIDO además: el pan SIGUE ACTIVO tras el drenado
    (el bloque moved aplica y retorna sin cerrar el pan; solo
    un ended legado con `bypassVista==0` lo cierra,
    `dyld.go:5460-5473`, y en este escenario no llega ningún
    ended — como en B149—). Cola vacía, Δ`EventosBucle` 0 por
    tramo. Sin doble entrega, pérdida ni disparo atribuible
    al guard/extracción: tests-only sin producción. Sin began
    intermedio afirmado.
  - SEGUIMIENTO B152 (commit `2210394`, tests-only): sin-pan
    [moved@C1, bypass@C2] coords DISTINTAS
    (`TestPullDespacharSinPanMovedBypassB152`): C1=(160,180),
    C2=(160,200). Secuencia real SIN manipulación de latch ni
    de orden, en este orden exacto: (1) began directo del pan
    (captura real); (2) ended directo SIN evento ocupado
    abierto que dispara una vez y cierra el pan
    (`panActivo=false` medido) + `endRefreshing` (base Diag
    total == 1 asertada); (3) evento ocupado abierto,
    moved@C1 encolado PRIMERO por `EnviarToque` moved,
    bypass-ended@C2 detrás por `encolarToqueVista` real;
    (4) cierre del ocupado sin preservar ⇒ terminada con latch
    liberado B138 POR CAMINO REAL (el moved ya estaba encolado
    al cerrar; sin tocar el latch a mano, a diferencia de
    B144). Fixture declarado además: stub terminante Thumb
    (`bx lr` = `0x4770` en `0x7100`, entrada `0x7101`) para el
    IMP `touchesMoved` de VistaPrueba — sin él el evento
    genérico del moved no termina nunca en el fixture B27
    (memoria a cero; MEDIDO: 200000 pasos `Ejecutar(1)`,
    `eventoActivo=true`, bypass retenido en cola con
    `mensajes=[]`) y el bypass FIFO detrás no saldría jamás;
    con el stub el drenado completo tarda 8 pasos. Es
    completado de fixture, no producción: el bloqueo sin stub
    se declara atribuible al fixture, no al guard/extracción.
    Pre-sonda completo asertado (terminada, latch liberado,
    panActivo=false por el cierre real, ambos ítems
    sel/coords/bypass/vista, espejo a C2 del bypass,
    refrescando false tras `endRefreshing`, sin marcas).
    MEDIDO en sonda: sale en el guard B143 sin consumir
    (pendiente bypass@C2 sin ended legado@C2; además
    panActivo=false) — sin delta Diag sobre la base 1,
    refrescando false, pan sigue cerrado, AMBOS intactos en
    orden, Δ`ToquesEntregados`==0 asertado y Δ`EventosBucle`
    ==0 (log literal: `refrescando=false panActivo=false
    cola=2 entregadosDelta=0`). Drenado posterior por
    producción paso a paso (`Ejecutar` en terminada →
    `AtenderFlujoEventos`: moved primero por la cadena
    genérica con el pan ya cerrado —endpoint con handler,
    IMP ≠ 0, `dyld.go:5580` en esta rama—, bypass después por
    su camino con handler, `dyld.go:5514`): cada ítem
    exactamente una vez — moved a la cadena genérica SIN
    redisparar (Diag total sigue == 1, refrescando false
    sostenido), bypass marca «BYPASS» única (conteo
    estricto) — Δ`ToquesEntregados` del tramo == 2 atribuido
    (moved `5501` + bypass `5435`), pan sigue cerrado (sin
    began intermedio), cola vacía, Δ`EventosBucle` 0 por
    tramo. Sin doble entrega, pérdida ni disparo espurio
    atribuible a guard/extracción: tests-only sin producción.
  - SEGUIMIENTO B153 (commits `6132a85` arreglo, `6f75a54`
    test): sin-pan [bypass@C2, moved@C1] coords DISTINTAS,
    pendiente moved (`TestPullDespacharSinPanBypassMovedB153`):
    C2=(160,200), C1=(160,180). Secuencia real de B152
    (began directo; ended directo sin ocupado que dispara y
    cierra el pan + `endRefreshing`, base Diag == 1; ocupado
    con moved@C1 primero y bypass@C2 detrás encolados por vía
    real; cierre sin preservar ⇒ latch liberado B138 por
    camino real, sin tocar el latch) + stub Thumb del IMP
    moved declarado como en B152 + reordenación declarada
    (swap + espejo a C1 del moved) como única manipulación de
    orden, aplicada tras el cierre real del pan. Pre-sonda
    completo asertado. MEDIDO pre-arreglo (rojo literal:
    `marcas=["BYPASS" "BYPASS"]` con la traza paso a paso del
    drenado: la 1ª marca ocurre en los pasos 0-3 con la cola
    aún intacta y `entregados=0`, y la 2ª al entregar el
    bypass encolado en el paso 8): la sonda NO sale por el
    guard B143 (pendiente moved) ni consume por el bloque pan
    (`panActivo=false`), pero CAE al fallback idle de tap
    (`dyld.go:7671-7684` en esta rama) que sintetiza un
    `touchesEnded` genérico con las coords C1 del moved
    pendiente (IMP genérico de VistaPrueba = el que marca
    «BYPASS» en este fixture) sin incrementar
    `ToquesEntregados` ni tocar la cola: doble lectura del
    bloque idle (evento espurio de la sonda + entrega real
    posterior del bypass). ARREGLO mínimo condicionado
    (`dyld.go`, justo antes del fallback de tap): si hay
    toque pendiente y su sel NO es `touchesEnded:withEvent:`,
    la sonda retorna `false` sin sintetizar el evento
    genérico; sin pendiente o con pendiente touchesEnded el
    fallback sigue como hasta ahora. Tras el arreglo la sonda
    sale sin consumo (sin delta Diag sobre la base 1,
    refrescando false, pan cerrado, AMBOS intactos en orden,
    Δ`ToquesEntregados`==0 asertado y Δ`EventosBucle`==0) y el
    drenado por producción entrega cada ítem exactamente una
    vez en 9 pasos: bypass primero por su camino (marca única,
    conteo estricto; endpoint con handler `dyld.go:5514`),
    moved después por la cadena genérica con handler
    (`dyld.go:5580`), Δ`ToquesEntregados` del tramo == 2
    atribuido, Diag total sigue == 1 (sin redisparo),
    refrescando false sostenido, pan sigue cerrado, cola
    vacía. Gate completo verde con el arreglo (B27/pull
    intactos). Sin began intermedio afirmado.
  - SEGUIMIENTO B154 (commits `448a77e` movimiento de guarda,
    `e5b0aa2` test): residuo 2c de B153 — la cadena de
    controles idle (botón primero) corre ANTES de la guarda
    B153 y tampoco mira el sel (`TestIdleControlesPendienteMovedB154`).
    Escenario sin pan (`panActivo=false`, nunca hubo began):
    moved@C1=(80,120) DENTRO del frame efectivo del botón del
    fixture B27 (20,100 120x44, hit positivo), como único
    encolado/pendiente en terminada con latch liberado B138 por
    camino real (bucle ocupado + moved + cierre sin preservar,
    sin manipular el latch). CONTROL POSITIVO en el mismo
    test: el mismo moved entregado por producción (drenado
    FIFO) va a la cadena genérica SIN despachar el botón
    (en `enviarToqueSelector` el botón solo corre para
    touchesEnded, `dyld.go:5520` en esta rama) — separa
    «coords fuera del botón» de «la sonda guardó el sel».
    Fixture declarado: stubs terminantes `bx lr` para el IMP
    moved Thumb (como B152) y para la acción del botón ARM
    `0x7000`. MEDIDO pre-movimiento (rojo literal:
    `tras sonda moved-sobre-boton: eventoActivo=true cola=1
    entregadosDelta=0 eventosDelta=1` /
    `la sonda idle despachó el botón con coords de un moved
    pendiente (tap espurio): Diag UIControl 0->1`): SÍ hay
    síntesis espuria por la cadena de controles —
    `despacharBotonUIKit` (`dyld.go:6032-6091` en esta rama)
    solo hace hit-test por coords (`transformadaScrollHit` +
    viewport + `botonAlcanzable`, sin mirar sel/fase), y al
    acertar inicia el evento de la acción
    (`iniciarEvento`, `EventosBucle++`, Diag «UIControl
    accion:», `dyld.go:6083-6087`): doble lectura análoga a
    la de B153 pero por controles. ARREGLO: la guarda de B153
    se MUEVE (no se duplica) a justo antes de la cadena de
    controles idle (tras el bloque pan, antes de
    `despacharBotonUIKit(x,y,"idle")`): pendiente no-ended ⇒
    `return false` cubriendo cadena de controles Y fallback
    con una sola guarda. Se elige mover y no duplicar porque
    todos los despachadores idle sintetizan acciones de tap
    desde coords y ninguno necesita correr con moved
    pendiente en los casos medidos (el arrastre legítimo de
    slider/pan se captura en `enviarToqueSelector` por began,
    no por la sonda idle con moved encolado; el bloque pan
    idle ya consumió arriba sus casos con `panActivo`). Tras
    el movimiento: la sonda sale sin consumir (Diag UIControl
    0 en todo el escenario, sin evento iniciado,
    Δ`EventosBucle`==0 y Δ`ToquesEntregados`==0 en la sonda,
    cola intacta) y el drenado entrega el moved exactamente
    una vez a la cadena genérica con handler
    (`dyld.go:5580` en esta rama; Δ del tramo == 1, sin
    LED/marca del botón, cola vacía). B153 sigue verde con la
    guarda movida (su caso no llegaba a la cadena: sin control
    en C1, el fallback era la única síntesis). Gate completo
    verde con el movimiento (B27/pull/botones intactos). Sin
    began intermedio afirmado.
  - SEGUIMIENTO B155 (commit `ceee301`, tests-only): tercer sel
    del pendiente —`touchesBegan:withEvent:`— sobre botón con
    hit positivo y sin pan (`TestIdlePendienteBeganB155`).
    Escenario espejo de B154 cambiando el sel a began:
    began@C1=(80,120) único encolado/pendiente en terminada,
    latch liberado B138 por camino real (bucle ocupado +
    began encolado por `EnviarToqueInicio` sin entregar +
    cierre sin preservar, sin tocar el latch),
    `panActivo=false` pre-sonda (el began encolado aún no
    entregado no ha armado nada). Frame verificado POR
    OBSERVABLE del modelo: `HLE.Botones[0x5000]` leído
    (X=20,Y=100,Ancho=120,Alto=44, Target/Accion presentes) y
    C1 asertado dentro (offset de scroll 0 en el fixture).
    Fixture declarado: stubs `bx lr` Thumb `0x4770@0x7100`
    (base efectiva de began `0x7102` y moved) y ARM para la
    acción del botón `0x7000`, como B152/B154. MEDIDO en
    sonda: sale sin consumir por la guarda única B153/B154
    (guard B143 no sale: pendiente no bypass; bloque pan idle
    no entra: `panActivo=false` — no mira el sel, solo el
    flag—; guarda pendiente!=ended retorna antes de la
    cadena) — Diag UIControl 0, sin evento iniciado,
    Δ`EventosBucle`==0 y Δ`ToquesEntregados`==0 asertados,
    began intacto en cola, pan sigue desarmado (log literal:
    `eventoActivo=false panActivo=false cola=1
    entregadosDelta=0 eventosDelta=0`). CONTROL POSITIVO
    medido en dos tramos: (a) el mismo began@C1 entregado por
    producción (drenado FIFO) ARMA el pan sobre el scroll
    (captura began en `enviarToqueSelector`,
    `scrollPanCandidato`, retorna sin evento ni contador:
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en ese tramo,
    Diag UIControl sigue 0 — la acción solo corre para
    touchesEnded, `dyld.go:5520` en esta rama) quedando
    `panActivo=true` declarado; (b) el ended@C1 posterior por
    producción (mismas coords: tap sin desplazamiento) cae
    del bloque pan al botón y dispara la acción exactamente
    una vez (Δ`EventosBucle`==1 en ese tramo por el
    `iniciarEvento` del botón, Δ`ToquesEntregados`==0 por
    retorno previo a los contadores, Diag UIControl total
    == 1, pan cerrado, sin marcas). La guarda NO impide el
    camino legítimo: el armado del pan desde un began
    pendiente ocurre en la entrega real del began al drenar,
    no en la sonda idle. Sin doble lectura ni síntesis:
    tests-only sin producción. El único began intermedio es
    ese control positivo declarado.
  - SEGUIMIENTO B156 (commit `ad22fd1`, tests-only):
    contrafactual de B155 — pan YA ARMADO + segundo began
    pendiente (`TestIdleBeganPanActivoB156`). Secuencia real
    sin manipular latch ni `panActivo`: (a) began@C0=(160,100)
    entregado directo que ARMA el pan (`panActivo=true`,
    origen C0 leído de `panX0/panY0`); (b) evento ocupado
    abierto, segundo began@C2=(160,200) encolado SIN entregar
    por `EnviarToqueInicio` con bucle ocupado (dy=100>60
    desde C0); (c) cierre sin preservar ⇒ terminada con latch
    liberado B138 por camino real. Sin stubs necesarios (la
    captura de pan y `aplicarPan` no inician eventos).
    Pre-sonda completo asertado (origen C0 del modelo, único
    ítem began@C2 con x/y en el ítem, espejo a C2, bases
    Diag/UIControl == 0). MEDIDO en sonda: el bloque pan idle
    SÍ consume las coords C2 del began pendiente — su
    condición (`dyld.go:7598-7599` en esta rama) solo exige
    `panActivo` y coords != origen, NO mira el sel del
    pendiente (guard B143 tampoco sale: pendiente no bypass;
    la guarda B153/B154 queda después del bloque pan y ni se
    alcanza porque este retorna `true`): `aplicarPan` dispara
    el pull una vez (dy=100>60; Diag arranques == 1 atribuido
    a la sonda, refrescando true), cierra el pan como un
    ended consumido (`panActivo=false` medido,
    `dyld.go:7600-7601`), y la extracción por
    `touchesEnded`+C2 no encuentra candidato (el pendiente
    es began: cola intacta, `tocoPendiente` recalculado a él;
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda).
    Contraste trazado con B155: mismo sel began pendiente y
    consumo opuesto solo por `panActivo` (allí false ⇒ ni
    bloque pan ni cadena; aquí true ⇒ consume antes que la
    guarda). Drenado posterior por producción: el began@C2
    se entrega exactamente una vez y REARMA el pan con origen
    C2 (captura began; Δ ambos contadores == 0 en ese tramo,
    sin segundo disparo); el ended de cierre declarado a
    (160,240) —dy=40 desde el origen rearmado, bajo umbral—
    cierra el pan sin redisparar (Δ ambos == 0). Diag total
    == 1 (solo la sonda), refrescando true sostenido, cola
    vacía, sin marcas ni UIControl. Sin doble entrega del
    ítem ni pérdida (las coords se leen en la sonda y el
    ítem se entrega una vez al drenar — misma clase de hecho
    del modelo ya fijada con moved en B148—): tests-only sin
    producción; un check de sel específico para began dentro
    del bloque pan queda como vía siguiente declarada si se
    quiere endurecer la semántica de fase, sin aplicarlo aquí
    (tocaría la semántica de consumo por coords de B138, que
    se apoya en que el bloque pan no distingue sel del
    pendiente con desplazamiento). Sin began intermedio
    afirmado fuera de los dos began declarados (armado y
    pendiente).
    CORRECCIÓN B156 (veredicto RECHAZAR del crítico modo B a
    la entrega anterior; commits `6132385` arreglo, `d0cb86f`
    test): el consumo fijado como esperado arriba era un
    DEFECTO distinto de B148 — el moved pendiente es
    desplazamiento del mismo gesto armado (su bloque en
    `enviarToqueSelector` lo aplica legítimamente), pero el
    began pendiente es un gesto NUEVO: su entrega real jamás
    aplica el pan anterior (captura began: `panActivo=false`,
    rearme con origen nuevo, `panRefrescoHecho=false`, sin
    `aplicarPan`). El rojo pre-arreglo de esta corrección se
    cita como evidencia del defecto, sin reescribir el
    historial medido arriba: con las expectativas invertidas
    el test falló sobre el código sin guarda con
    `tras sonda began-pan-activo: refrescando=true
    panActivo=false cola=1 entregadosDelta=0 eventosDelta=0`
    / `la sonda idle disparó el pullrefresh del gesto
    anterior con coords del began pendiente (consumo espurio
    del bloque pan), esperado false sin disparo` FAIL.
    ARREGLO mínimo delimitado por el crítico (`dyld.go`,
    junto al guard B143, antes del bloque pan):
    `if m.tocoPendiente && m.colaToqueSel ==
    "touchesBegan:withEvent:" { return false }` — solo-began;
    moved, ended, guard B143, guarda B153/B154, cadena idle,
    fallback y extracción intactos. Tras el arreglo la sonda
    sale sin consumir (Diag arranques sin delta, refrescando
    false, pan SIGUE ARMADO con origen C0 `(160,100)` intacto
    leído del modelo, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 asertados, cola intacta con x/y del
    began@C2 reasertadas) y el drenado entrega el began@C2
    exactamente una vez REARMANDO el pan con origen C2 sin
    aplicar el anterior ni disparar (Δ0/0); el ended de
    cierre a (160,240) cierra sin redisparar (dy=40 desde C2,
    sin cambio de valor necesario). Diag total del escenario
    == 0, refrescando false sostenido, cola vacía, sin
    marcas/UIControl. Regresión acotada ejecutada y verde:
    B148 (moved pendiente con pan consume y dispara ×1
    intacto), B150, B155 (began sin pan), B27 intercalado,
    pull completo y botones/demo, suite completa verde.
  - SEGUIMIENTO B157 (commit `26fcb0f`, tests-only): caso
    límite C2==C0 de la guarda solo-began
    (`TestIdleBeganOrigenPanActivoB157`): pan armado por began
    real@C0=(160,100) + segundo began pendiente con coords
    IGUALES al origen, sin manipular latch ni `panActivo` y
    sin stubs (como B156). Pre-sonda completo asertado
    (origen C0 leído de `panX0/panY0`, único ítem began@C0 con
    x/y en el ítem iguales al origen, espejo a C0, bases
    Δ/Diag/UIControl == 0). MEDIDO en sonda: sale sin consumir
    y es la GUARDA solo-began (`dyld.go:7595-7597` en esta
    rama) la que retorna — está antes del bloque pan
    (`dyld.go:7598`) y tras el guard B143 (`:7497`, que no
    sale: pendiente no bypass)—: sin disparo (Diag arranques
    0, refrescando false), pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados,
    cola intacta con x/y del began reasertadas post-sonda
    (log literal: `refrescando=false panActivo=true
    origen=(160,100) cola=1 entregadosDelta=0
    eventosDelta=0`). CONTRAFACTUAL LEÍDO (rotulado como tal,
    no ejecutado como hecho): sin la guarda de B156, el
    bloque pan con coords==origen tampoco entra en la rama
    de consumo (`x != panX0 || y != panY0` falso,
    `dyld.go:7599`), pero su sub-rama de tap pone
    `panActivo=false` (`dyld.go:7629`) antes de caer a la
    guarda no-ended B153/B154 (`dyld.go:7643`, que también
    retorna `false` para began): el observable distinto
    sería el pan desarmado sin disparo. Con la guarda, el pan
    queda armado intacto — ésa es la condición fijada por
    ejecución. Drenado por producción: el began@C0 se
    entrega exactamente una vez y REARMA el pan con origen C0
    (Δ0/0, sin disparo ni aplicación del anterior); el ended
    de cierre declarado a (160,140) —dy=40 desde C0, bajo
    umbral— cierra sin redisparar (Δ0/0). Diag total del
    escenario == 0, refrescando false sostenido, cola vacía,
    sin marcas/UIControl. Sin began intermedio afirmado fuera
    de los dos declarados (armado + pendiente): tests-only
    sin producción.
  - SEGUIMIENTO B158 (commits `7378b0a` arreglo, `034c97b`
    test): moved pendiente en el origen con pan armado
    (`TestIdleMovedOrigenPanActivoB158`). Secuencia real sin
    manipular latch/`panActivo`: began@C0=(160,100) directo
    que arma el pan (origen leído) + moved@C0==origen encolado
    sin entregar por `EnviarToque` moved con bucle ocupado +
    cierre sin preservar ⇒ terminada, latch liberado B138 por
    camino real. Fixture declarado: stub Thumb `bx lr`
    `0x4770@0x7100` para el IMP moved (como B152; no ejercido
    si el drenado va por el bloque moved). Pre-sonda completo
    asertado (ítem moved con x/y iguales al origen, espejo
    sel==touchesMoved verificado, bases == 0). MEDIDO
    pre-arreglo (rojo literal: `tras sonda moved-origen:
    refrescando=false panActivo=false origen=(160,100) cola=1
    entregadosDelta=0 eventosDelta=0` / `la sonda idle desarmó
    el pan desde un moved pendiente en el origen (tap
    espurio de la sub-rama del bloque pan)` FAIL): camino
    exacto con líneas de esta rama — guard B143 no sale
    (pendiente moved no bypass) → guarda solo-began no aplica
    (sel touchesMoved) → bloque pan idle: coords==origen
    salta la rama de consumo (`x != panX0 || y != panY0`
    falso, `dyld.go:7599`) y entra en la sub-rama de tap que
    ponía `panActivo=false` incondicional (`dyld.go:7637-7638`
    pre-arreglo) → guarda no-ended retorna `false` antes de
    la cadena. El desarme sin disparo desde un moved en el
    origen sintetiza semántica de ended (su entrega real con
    pan armado aplica desplazamiento 0 y NO desarma: bloque
    moved de `enviarToqueSelector`, `dyld.go:5454-5458`):
    consumo espurio equiparable al defecto de B156.
    ARREGLO mínimo condicionado: la sub-rama de tap solo
    desarma el pan sin pendiente o con pendiente
    touchesEnded; con moved pendiente el pan queda armado y
    la guarda no-ended detiene la sonda intacta. Tras el
    arreglo: sonda sin consumo ni desarme (Diag 0,
    refrescando false, `panActivo=true` origen C0 intacto,
    Δ0/0, moved intacto con x/y reasertadas) y drenado por
    producción: el moved@C0 se entrega exactamente una vez
    por el bloque moved legítimo con el pan aún armado
    (aplica desplazamiento 0, Δ ambos == 0, sin disparo, pan
    sigue armado — contraste directo con el desarme espurio
    pre-arreglo—), y el ended de cierre declarado a (160,140)
    —dy=40 desde C0— cierra sin redisparar (Δ0/0). Diag total
    del escenario == 0 atribuido por tramos (sonda 0 +
    drenado moved 0 + cierre 0), refrescando false sostenido,
    cola vacía, sin marcas/UIControl. CONTRAFACTUAL rotulado
    (leído, no ejecutado): sin la guarda no-ended
    B153/B154, la cadena idle/fallback recibiría las coords
    del moved en el origen como tap — su síntesis espuria ya
    está medida en B153/B154 para moved pendiente.
    B156/B157 verdes con el arreglo (sus began ya salían por
    la guarda solo-began antes del bloque pan). Sin
    began/moved intermedio afirmado fuera de los declarados
    (armado + pendiente moved).
  - SEGUIMIENTO B159 (commit `489436f`, tests-only): pins de
    la condición de la sub-rama de tap de B158
    (`TestIdleEndedOrigenDesarmaB159` pin (a) y
    `TestIdleSinPendienteTapSubRamaB159` pin (b), mismo fichero
    compartido `pullrefresh_despachar_b137_test.go`). PIN (a)
    — ended pendiente en el origen SÍ desarma (tap legítimo):
    pan armado por began real@C0=(160,100) + ended@C0 encolado
    sin entregar (`EnviarToque` ended con bucle ocupado,
    cierre sin preservar ⇒ latch liberado B138, espejo
    sel==touchesEnded verificado). Stub Thumb `bx lr`
    `0x4770@0x7100` declarado para el IMP touchesEnded de
    VistaPrueba. MEDIDO en sonda: guard B143 no sale → guarda
    solo-began no aplica → bloque pan: coords==origen salta la
    rama de consumo (la extracción vive dentro de esa rama:
    aquí NO corre y el ended queda intacto en cola) → sub-rama
    de tap con pendiente touchesEnded DESARMA sin disparo
    (`panActivo=false`, Diag arranques 0, refrescando false,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados) y
    el fallback de tap inicia el evento genérico con el stub
    (`eventoActivo=true` medido, sin incrementar contadores).
    Drenado: el ended se entrega exactamente una vez por la
    vía genérica (fuera del botón: C0 x=160 > 140 del frame
    20,100 120x44; Δ`ToquesEntregados` del tramo == 1 al
    endpoint con handler, Δ`EventosBucle`==0), Diag total
    == 0, cola vacía. PIN (b) — sin pendiente: estado
    construido por camino real (began encolado con bucle
    ocupado + cierre sin preservar + drenado FIFO del began
    que rearme el pan) con `tocoPendiente==false`, cola vacía
    y TocX/TocY==C0 verificados por lectura del modelo.
    MEDIDO: tras el drenado el latch `ToquesUIKit` queda
    `true` (lo pone la captura began), así que la sonda sale
    en la GUARDA DE ENTRADA por latch (`dyld.go:7551` en esta
    rama) ANTES de la sub-rama de tap: pan sigue armado intacto
    (`panActivo=true`, origen C0), sin evento iniciado,
    Δ0/0 — la cadena idle y el fallback ni se alcanzan (la
    guarda no-ended tampoco aplica: exige tocoPendiente), sin
    síntesis espuria. El ended de cierre declarado a (160,140)
    —dy=40 desde C0— cierra el pan por producción sin
    redisparar (Δ`ToquesEntregados`==0 en ese tramo), Diag
    total == 0, sin marcas. Ambos pins fijan el comportamiento
    preservado de la condición de B158 sin tocar producción:
    pin (a) desarma por sub-rama con ended pendiente; pin (b)
    ni siquiera alcanza la sub-rama (frena el latch de
    entrada), declarado como hecho medido distinto de la
    hipótesis inicial de la tarea.
    CORRECCIÓN B159 (veredicto RECHAZAR del crítico modo B a
    la entrega anterior; commits `b1d2a30` arreglo, `1709239`
    test): el pin (b) anterior quedó aceptable con nota de
    nombre; el pin (a) endurecía como esperado una DOBLE
    ENTREGA — tras desarmar el pan con ended pendiente en el
    origen, la guarda no-ended dejaba pasar el ended y el
    FALLBACK DE TAP iniciaba un evento genérico touchesEnded
    SIN extraer el ítem de la cola (la extracción vive solo
    en la rama de consumo coords!=origen), y después el
    drenado FIFO entregaba el mismo ended otra vez, ahora
    contado: dos inicios del mismo IMP para un solo gesto
    (el primero no contado, el segundo contado;
    `EventoActivo=true` con cola=1 tras la sonda era el
    observable). La prosa anterior («el fallback entrega el
    genérico» + «se entrega exactamente una vez al drenar»)
    bendecía ambas como si fueran la misma entrega única.
    El hallazgo medido anterior NO se reescribe: se cita
    como evidencia del defecto. Rojo de esta corrección
    (pin (a) re-asertado como entrega exactamente una vez EN
    TOTAL sobre el código sin el arreglo): `tras sonda
    pin-a: refrescando=false panActivo=false activo=true
    cola=1 entregadosDelta=0 eventosDelta=0` / `la sonda
    inició un evento genérico touchesEnded sin extraer el
    ítem (doble inicio del mismo IMP: sonda + drenado),
    esperado EventoActivo=false (entrega única total al
    drenar)` FAIL. ARREGLO mínimo en la sub-rama de tap
    (`dyld.go`): tras desarmar el pan con pendiente
    touchesEnded en el origen, retornar `true` SIN sintetizar
    (no caer a la cadena de controles ni al fallback): el
    ítem ended queda en cola y su entrega única contada la
    hace el drenado FIFO posterior. Solo esa rama: sin
    pendiente el comportamiento queda como hasta ahora (la
    condición sigue desarmando y no retorna ahí — brazo
    inalcanzable en la práctica según el pin (b) corregido—);
    rama de consumo, guardas B143/solo-began/no-ended, cadena
    idle para otros estados, fallback para el resto y
    extracción intactos. Tras el arreglo el pin (a) aserta
    entrega exactamente una vez EN TOTAL (sonda sin evento
    iniciado `EventoActivo==false` + drenado único contado:
    Δ`ToquesEntregados` TOTAL == 1 atribuido solo al
    drenado, Δ`EventosBucle` TOTAL == 0 medido por la vía
    genérica ejercida), manteniendo asertada la mitad
    conservada (desarme por sub-rama sin disparo Δ0/0 e ítem
    intacto). PIN (b) RENOMBRADO a
    `TestIdleLatchEntradaSinPendienteB159`: fija la GUARDA DE
    ENTRADA POR LATCH (`dyld.go:7551`: sale antes de la
    sub-rama de tap, la cadena y el fallback con el latch
    `ToquesUIKit=true` que la captura began pone y el drenado
    no limpia en ese estado), NO la cobertura de la rama
    `!tocoPendiente` de la condición B158. Argumento de
    inalcanzabilidad acotada registrado: con `panActivo`
    armado, el estado tocoPendiente=false + latch=false no es
    construible por camino real (toda liberación del latch
    exige ítem drenado o encolado —B138 solo libera con cola
    no vacía— y la captura began repone el latch al drenar lo
    que armó el pan); la rama `!tocoPendiente` queda
    preservada por lectura y sin ejecutor posible por camino
    real — el hueco 2b queda ACOTADO, no cerrado. Regresión
    acotada ejecutada y verde: tap legítimo sin desplazamiento
    por vía directa e idle existentes (B27 tap/intercalado,
    B138 bloque, B117 idle, B155/B156/B157/B158) + pull y
    botones/demo completos; ningún test previo esperaba el
    evento genérico del fallback tras desarmar con ended
    pendiente (verificado ejecutando la suite completa).
  - SEGUIMIENTO B160 (commits `6650e34` arreglo, `8b84292`
    test): residual `incierto` de la re-crítica de B159 —
    con `panActivo=false`, un touchesEnded pendiente no tiene
    bloque pan que lo consuma ni lo extraiga
    (`TestIdleEndedSinPanSobreBotonB160`). Escenario sin pan
    (nunca hubo began de scroll; `panActivo=false` leído del
    modelo) + touchesEnded@C1=(80,120) pendiente DENTRO del
    frame del botón verificado POR OBSERVABLE
    (`HLE.Botones[0x5000]` leído: 20,100 120x44), en terminada
    con latch liberado B138 por camino real (bucle ocupado +
    ended encolado sin entregar + cierre sin preservar, sin
    manipular latch ni `panActivo`). Fixture declarado: stub
    ARM `bx lr` para la acción del botón `@0x7000` (termina
    los eventos iniciados; el conteo estricto de acciones es
    la evidencia central). MEDIDO pre-arreglo (rojo literal:
    `tras sonda ended-sin-pan: UIControl=1 activo=true cola=1
    entregadosDelta=0 eventosDelta=1` / `cola tras sonda=1
    ([{...touchesEnded...}]), esperado 0: el ended consumido
    por la cadena debe salir de la cola (entrega única
    total), no repetirse al drenar` FAIL): camino exacto —
    guarda-latch de entrada deja pasar → guard B143 no sale →
    guarda solo-began no aplica → bloque pan no entra
    (`panActivo=false`) → guarda no-ended deja pasar ended →
    `despacharBotonUIKit(x,y,"idle")` consume por hit-test de
    coords (`iniciarEvento` de la acción, `EventosBucle++`,
    Diag «UIControl accion:») SIN extraer el ended de
    `colaToques` (ningún eslabón de la cadena extrae: la
    extracción vive solo en la rama de consumo B138), y el
    drenado posterior lo entregaría otra vez (doble inicio
    confirmado por construcción: sonda contó la acción una
    vez con el ítem aún en cola). ARREGLO mínimo condicionado
    (`dyld.go`, justo antes de la cadena idle y tras la
    guarda no-ended): con pendiente touchesEnded, extraer el
    ítem de la cola antes de despachar (misma búsqueda
    inversa sel+coords no-bypass y recálculo del espejo que
    la extracción B138), de forma que cadena o fallback
    entreguen el gesto exactamente una vez en total. Se elige
    extraer antes de despachar y no tras identificar consumo
    porque cubre uniformemente cadena y fallback con una sola
    extracción acotada al pendiente mismo; preserva el tap
    idle SIN pendiente (fallback histórico B27: sin pendiente
    no hay nada que extraer) y el ended ya extraído por la
    rama de consumo (retorna `true` arriba y nunca llega
    aquí). Tras el arreglo: sonda consume y EXTRAE
    (`UIControl==1`, `EventoActivo=true` por la acción
    iniciada, cola=0, `tocoPendiente=false`,
    Δ`EventosBucle`==1 en la sonda, Δ`ToquesEntregados`==0)
    y el drenado no repite (Δ ambos == 0 en ese tramo, cola
    vacía): conteo total de la acción == 1 (sonda+drenado),
    Δ`ToquesEntregados` TOTAL == 0 (la vía de botón retorna
    antes de incrementar en ambos caminos),
    Δ`EventosBucle` TOTAL == 1 atribuido solo a la sonda.
    Sin began de scroll en el escenario (declarado: nunca se
    armó pan).
    CORRECCIÓN B160 (condición única del crítico modo B —
    APROBAR CON CONDICIONES antes de integrar; commits
    `ced3a60` arreglo, `56fbf95` pin nuevo): hallazgo 2a
    confirmado — la extracción previa a la cadena de
    `6650e34`, en el caso FALLO (ended pendiente con coords
    fuera de todo control), extraía el ítem y el fallback
    sintetizaba sin contar ⇒ Δ`ToquesEntregados` TOTAL==0
    (entrega única NO contada, verificado con sonda propia
    del crítico @(300,300)). Antes de ese arreglo el caso
    contaba al drenar (el fallback no incrementa; el Δ1 lo
    daba el drenado FIFO) — patrón que B159 fijó como
    invariante (sonda sin síntesis, ítem intacto, drenado
    Δ==1). Agravante registrado: si `iniciarEvento` del
    fallback fallara, el ítem ya extraído se perdería del
    todo. Sin la condición, B160 cambiaba en silencio esa
    contabilidad. El rojo/hallazgo original de B160 NO se
    reescribe: se cita arriba como evidencia. Rojo propio
    del pin nuevo del caso fallo sobre el código con la
    extracción previa (sin esta condición): `tras sonda
    ended-fallo: UIControl=0 activo=true cola=0
    entregadosDelta=0 eventosDelta=0` / `la sonda inició un
    evento (fallback sintetizado) sin consumo de la cadena,
    esperado EventoActivo=false (abstención sin sintetizar)`
    FAIL. ARREGLO en la forma mínima del crítico
    (`dyld.go`): se suprime la extracción previa a la cadena;
    la cadena idle corre primero (orden y cortocircuito
    intactos vía `||` encadenado) y el pendiente
    touchesEnded se EXTRAE solo si algún `despachar*` retorna
    `true`, inmediatamente antes de su `return true` (misma
    búsqueda inversa sel+coords excluyendo bypass y recálculo
    del espejo de B138, bloque reutilizado movido). Si la
    cadena NO consume y hay pendiente touchesEnded:
    `return true` SIN extraer ni sintetizar (abstención como
    el retorno B159 en la sub-rama de tap: la sonda sale sin
    evento y el drenado FIFO entrega el ended contada una
    vez). Sin pendiente: fallback B27 intacto (la abstención
    exige tocoPendiente; no se extiende a otros estados).
    Piezas resultantes por orden: guarda-latch de entrada →
    guard B143 → guarda solo-began → bloque pan (rama de
    consumo/sub-rama de tap B158/B159 intactos) → guarda
    no-ended B153/B154 → CADENA idle → extracción solo tras
    consumo → abstención sin consumo con pendiente → fallback
    para el resto. PIN NUEVO del caso fallo
    (`TestIdleEndedSinPanFalloB160`): ended sin pan @(300,300)
    verificado fuera del botón POR OBSERVABLE (`HLE.Botones`
    leído) y de todo control del fixture, montado como el pin
    de botón (stub Thumb `bx lr` `0x4770@0x7100` declarado
    para el genérico). Tras la condición: sonda Δ0/0,
    `EventoActivo==false`, cola==1 intacta por sel/coords;
    drenado Δ`ToquesEntregados` TOTAL==1 (solo el drenado,
    endpoint con handler), Δ`EventosBucle` total según la
    vía ejercida (0 medido: la vía genérica no lo
    incrementa), cola vacía, sin marcas/UIControl — el
    invariante B159 queda restaurado. PIN DE BOTÓN B160
    intacto en sus totales con la forma nueva: la sonda
    consume por cadena y extrae (acción total==1,
    Δ`ToquesEntregados` TOTAL==0 por la vía de botón,
    Δ`EventosBucle` TOTAL==1 solo sonda, cola=0),
    re-ejecutado y citado. Regresión acotada ejecutada y
    verde: B27 tap/intercalado, B117 idle, B138 bloque,
    B154–B160 y pins B159, pull/botones/demo completos.
  - SEGUIMIENTO B161 (commit `3d3f1c1`, tests-only): segundo
    eslabón de la cadena idle `||` —`despacharTabBarUIKit`—
    con ended pendiente sin pan
    (`TestIdleEndedTabBarSinPanB161`). Escenario sin pan (nunca
    began de scroll; `panActivo=false` leído del modelo) +
    touchesEnded@C1=(160,24) pendiente DENTRO del hueco del
    segundo item de la tab bar del fixture B20 (geometría e
    items leídos POR OBSERVABLE: frame `(0,0,320,49)`, 3 items,
    índice de C1 re-derivado de `Rect`/`TabItems`; fuera del
    botón porque el fixture no registra botones —
    `len(HLE.Botones)==0` asertado, el primer eslabón retorna
    `false` por ese corte, trazado—), en terminada con latch
    liberado B138 por camino real (bucle ocupado + ended
    encolado sin entregar + cierre sin preservar, sin
    manipular latch/`panActivo` ni la selección previa, que se
    captura del modelo: `TabSeleccionado`==primero). Stub ARM
    `bx lr` para el IMP del delegate
    `tabBar:didSelectItem:` `@0x7200` declarado (termina el
    evento iniciado en la sonda; el conteo estricto de
    selecciones/Diag es la evidencia central). MEDIDO en sonda
    (camino `||` con líneas de esta rama):
    guarda-latch pasa → B143 no sale → solo-began no aplica →
    bloque pan no entra (`panActivo=false`) → guarda no-ended
    deja pasar ended → botón retorna `false` (sin modelos) →
    tabbar consume: hit-test por coords en
    `despacharTabBarUIKit` (`dyld.go:6100-6171` en esta rama:
    `transformadaScrollHit` + viewport + `botonAlcanzable`,
    índice por `anchoHueco`), `seleccionarTabItem` deja la
    selección exclusiva en el destino, `iniciarEvento4` del
    delegate + `EventosBucle++` (`:6082-6084`), Diag
    «UITabBar … seleccionado» (`:6088`) y retorna `true` →
    la extracción compartida tras consumo saca el ended justo
    antes del `return true` colectivo (`cola=0`,
    `tocoPendiente=false`, espejo apagado). Observables
    asertados tras la sonda: `TabSeleccionado`==destino leído
    del modelo + flags exclusivos en `ItemsTab`, Diag de tab
    == 1, UIControl == 0, `EventoActivo==true` (evento del
    delegate iniciado), Δ`EventosBucle`==1 en la sonda (lo
    incrementa el inicio del delegate), Δ`ToquesEntregados`
    ==0 (la vía de tab retorna antes de incrementar). Log
    literal: `sel=0x4108 UIControl=0 tabDiag=1 activo=true
    cola=0 entregadosDelta=0 eventosDelta=1`. Drenado por
    producción sin repetición: selección sostenida en el
    destino, Diag de tab TOTAL == 1 en todo el escenario,
    Δ ambos contadores == 0 en el drenado (totales:
    `EventosBucle`==1 solo sonda, `ToquesEntregados`==0),
    cola vacía, sin marcas. La extracción compartida tras
    consumo cubre el segundo eslabón sin producción nueva:
    tests-only. Sin began intermedio afirmado.
  - SEGUIMIENTO B162 (commit `3cdcc17`, tests-only): tercer y
    último eslabón de la cadena idle `||` —
    `despacharSwitchUIKit`— con ended pendiente sin pan
    (`TestIdleEndedSwitchSinPanB162`). Escenario sin pan
    (nunca began de scroll; `panActivo=false` leído del
    modelo) + touchesEnded@C1=(60,40) pendiente DENTRO del
    frame efectivo del switch A del fixture B93 verificado
    POR OBSERVABLE (`HLE.Vistas[swA].Rect`=(20,20,80,44)
    leído; estado `SwitchOn` previo capturado del modelo sin
    manipularlo: `false`) y fuera de todo eslabón anterior de
    la cadena `||` en este fixture — verificado leyendo los
    modelos: `len(HLE.Botones)==0` y ninguna vista
    UITabBar/UITableView/UICollectionView/UISlider/UIStepper/
    UISegmentedControl/UIPickerView/UIPageControl/UIToolbar
    registradas (cada `despachar*` anterior retorna `false`
    por ausencia de modelo o hit negativo trazado, sin afirmar
    hits no trazados)—), en terminada con latch liberado B138
    por camino real (bucle ocupado + ended encolado sin
    entregar + cierre sin preservar). Fixture declarado: stub
    ARM `bx lr` para la acción del switch A (`impSwitchAB93`
    @0x7600). MEDIDO en sonda (camino `||` eslabón a eslabón,
    líneas de esta rama): guarda-latch pasa → B143 no sale →
    solo-began no aplica → bloque pan no entra
    (`panActivo=false`) → guarda no-ended deja pasar ended →
    botón/tab/tabla/colección/slider/stepper/segmentado/
    picker/página/toolbar/nav/alerta retornan `false` (sin
    modelos en este fixture) → `despacharSwitchUIKit`
    (`dyld.go:7411-7468` en esta rama: hit-test por frame con
    `transformadaScrollHit` + viewport + `botonAlcanzable`,
    no deshabilitado) TOGGLEA el estado (`SwitchOn`
    invertido, `:7449`), despacha la acción vía
    `iniciarEvento` (`EventosBucle++`, `:7458-7460`), Diag
    «UISwitch 0x… -> on=… accionDespachada=…» (`:7464`) y
    retorna `true` → la extracción compartida tras consumo
    saca el ended justo antes del `return true` colectivo
    (`cola=0`, `tocoPendiente=false`). Observables asertados
    tras la sonda: `SwitchOn` invertido exactamente una vez
    respecto a la base, Diag con la subcadena GENÉRICA real
    del formato de esta rama (`"UISwitch 0x"` == 1; el
    genérico `"UIControl "` heredado de B160 == 0 — el switch
    no emite ese formato—), `EventoActivo==true` (evento de
    la acción iniciado), Δ`EventosBucle`==1 en la sonda (lo
    incrementa el inicio de la acción), Δ`ToquesEntregados`
    ==0 (la vía de switch retorna antes de incrementar). Log
    literal: `on=true UIControl=0 UISwitchDiag=1 activo=true
    cola=0 entregadosDelta=0 eventosDelta=1`. Drenado sin
    repetición: el evento de la acción iniciado en la sonda
    se cierra por la vía del arnés B93 (`SvcEventoFin`
    directa como `tapSwitchB93`: el stub de retorno oscila
    FFE0/FFE4 en este fixture y `Ejecutar` no lo termina —
    medido con 200000 pasos, declarado en el test—) y la cola
    ya quedó vacía por la extracción: estado sostenido
    invertido, Diag UISwitch TOTAL == 1 en todo el escenario,
    Δ ambos contadores == 0 en el drenado (totales:
    `EventosBucle`==1 solo sonda, `ToquesEntregados`==0), sin
    marcas. La extracción compartida tras consumo cubre el
    último eslabón sin producción nueva: tests-only. Sin
    began intermedio afirmado.
  - SEGUIMIENTO B163 (commit `61d3203`, tests-only): eslabón
    `despacharTablaUIKit` de la cadena idle `||` con ended
    pendiente sin pan (`TestIdleEndedTablaSinPanB163`).
    Escenario sin pan (nunca began de scroll;
    `panActivo=false` leído del modelo) + touchesEnded@C1=
    (160,60) pendiente DENTRO de la fila 1 de la UITableView
    del fixture B21 verificado POR OBSERVABLE (frame
    `(0,0,320,200)` leído de `HLE.Vistas`, 3 filas
    Uno/Dos/Tres, fila seleccionada previa capturada del
    modelo sin manipularla: `(-1,-1)`; C1 dentro de la fila
    destino re-derivado de los campos leídos: sección simple
    sin cabecera, `altoFilaTabla`=44 ⇒ fila 1 en `[44,88)`) y
    fuera de botón/tab anteriores en la cadena —declarado por
    eslabón: sin modelos registrados asertado por lectura
    (`len(HLE.Botones)==0` y ninguna vista UITabBar en
    `HLE.Vistas`; el botón retorna `false` por ese corte y la
    tab bar por ausencia de modelo)—), en terminada con latch
    liberado B138 por camino real (bucle ocupado + ended
    encolado sin entregar + cierre sin preservar, sin
    manipular latch/`panActivo`/selección previa). Fixture
    declarado: stub ARM `bx lr` para el IMP del delegate
    `tableView:didSelectRowAtIndexPath:` `@0x7200`. MEDIDO en
    sonda (camino `||` con líneas de esta rama): guarda-latch
    pasa → B143 no sale → solo-began no aplica → bloque pan
    no entra (`panActivo=false`) → guarda no-ended deja pasar
    ended → botón/tab retornan `false` → `despacharTablaUIKit`
    (`dyld.go:6182-6262` en esta rama) consume por hit-test
    de coords (frame efectivo + viewport; localiza
    sección/fila recorriendo filas de `altoFilaTabla` sin
    cabecera en simple): selecciona en exclusiva
    (`TablaSelSec=0`, `TablaSelFila=1`, `:6165-6166`),
    `iniciarEvento4` del delegate + `EventosBucle++`
    (`:6173-6175`), Diag «UITableView 0x… -> fila %d
    (delegateDespachado=…)» (`:6179`, subcadena genérica real
    `"UITableView 0x"` contada, no la heredada `"UIControl "`
    que da 0) y retorna `true` → la extracción compartida
    tras consumo saca el ended justo antes del `return true`
    colectivo (`cola=0`, `tocoPendiente=false`, espejo
    apagado). Observables asertados tras la sonda: fila
    seleccionada == destino (0,1) leída del modelo (no solo
    Diag), selección cambiada exactamente una vez respecto a
    la previa, Diag tabla == 1, UIControl == 0,
    `EventoActivo==true`, Δ`EventosBucle`==1 en la sonda (lo
    incrementa el inicio del delegate),
    Δ`ToquesEntregados`==0 (la vía de tabla retorna antes de
    incrementar). Log literal: `sel=(sec 0, fila 1)
    UIControl=0 tablaDiag=1 activo=true cola=0
    entregadosDelta=0 eventosDelta=1`. CIERRE rotulado con
    exactitud (condición de prosa de destino): el evento del
    delegate iniciado en la sonda se cierra por
    `SvcEventoFin` de arnés (`cerrarEventoPanB27`, como
    `tapSwitchB93` en B162), NO por producción — en este
    fixture `Ejecutar`-en-terminada no termina ese evento
    (medido: 200000 pasos sin cerrar, PC oscilando en el stub
    de retorno con Diag de svc sin trampolina que desaloja el
    Diag de tabla del registro anular); la cola ya quedó
    vacía por la extracción en la sonda, así que no hay nada
    que drenar y no se afirma un drenado que no ocurrió.
    Selección sostenida en el destino, Diag UITableView
    TOTAL == 1 en todo el escenario, Δ ambos contadores == 0
    en el tramo de cierre (totales: `EventosBucle`==1 solo
    sonda, `ToquesEntregados`==0), sin marcas. La extracción
    compartida tras consumo cubre el eslabón de tabla sin
    producción nueva: tests-only. Sin began intermedio
    afirmado.
  - SEGUIMIENTO B164 (commit `82ad1b6`, tests-only): eslabón
    `despacharColeccionUIKit` de la cadena idle `||` con ended
    pendiente sin pan (`TestIdleEndedColeccionSinPanB164`).
    Escenario sin pan (nunca began de scroll;
    `panActivo=false` leído del modelo) + touchesEnded@C1=
    (120,120) pendiente DENTRO de la celda destino (sección 0,
    item 5) de la UICollectionView del fixture B25 verificado
    POR OBSERVABLE (frame leído de `HLE.Vistas`:
    `(0,0,320,240)`, 6 títulos/celdas leídos, selección previa
    capturada del modelo sin manipularla: `(-1,-1)`; C1 dentro
    de la celda destino re-derivado de esos campos con
    `columnasColeccion`=4 y celdas 80×80: col 1, fila 1 ⇒
    item 5, rect `[80,160)×[80,160)`) y fuera de botón/tab/
    tabla anteriores en la cadena —declarado por eslabón:
    sin modelos registrados asertado por lectura
    (`len(HLE.Botones)==0` y ninguna vista UITabBar/
    UITableView en `HLE.Vistas`; cada eslabón anterior retorna
    `false` por ausencia de modelo)—), en terminada con latch
    liberado B138 por camino real (bucle ocupado + ended
    encolado sin entregar + cierre sin preservar, sin
    manipular latch/`panActivo`/selección previa). Fixture
    declarado: stub ARM `bx lr` para el IMP del delegate
    `collectionView:didSelectItemAtIndexPath:` `@0x7250`.
    MEDIDO en sonda (camino `||` con líneas de esta rama):
    guarda-latch pasa → B143 no sale → solo-began no aplica →
    bloque pan no entra (`panActivo=false`) → guarda no-ended
    deja pasar ended → botón/tab/tabla retornan `false` →
    `despacharColeccionUIKit` (`dyld.go:6278-6358` en esta
    rama: hit-test por frame efectivo + viewport, rejilla
    `columnasColeccion`/`anchoCeldaColeccion`, localiza
    sección/item; selecciona en exclusiva
    `ColeccionSelSec=0`/`ColeccionSelItem=5`,
    `:6262-6263`), `iniciarEvento4` del delegate +
    `EventosBucle++` (`:6269-6271`), Diag «UICollectionView
    0x… -> sección %d item %d (delegateDespachado=…)»
    (`:6275`, subcadena genérica real `"UICollectionView 0x"`
    contada) y retorna `true` → la extracción compartida tras
    consumo saca el ended justo antes del `return true`
    colectivo (`cola=0`, `tocoPendiente=false`, espejo
    apagado). Observables asertados tras la sonda: celda
    seleccionada == destino (0,5) leída del modelo (no solo
    Diag), selección cambiada exactamente una vez respecto a
    la previa, Diag colección == 1, UIControl == 0,
    `EventoActivo==true`, Δ`EventosBucle`==1 en la sonda (lo
    incrementa el inicio del delegate),
    Δ`ToquesEntregados`==0 (la vía de colección retorna antes
    de incrementar). Log literal: `sel=(sec 0, item 5)
    UIControl=0 colDiag=1 activo=true cola=0
    entregadosDelta=0 eventosDelta=1`. CIERRE rotulado con
    exactitud desde la cabecera: se intenta `Ejecutar` en
    terminada con presupuesto acotado (100 pasos) y el evento
    del delegate NO termina ahí (mismo stub de retorno
    oscilante FFE0/FFE4 medido en B162/B163), así que se
    cierra por `SvcEventoFin` de arnés
    (`cerrarEventoPanB27`) rotulado `SvcEventoFin-de-arnes`
    en log y aserciones — sin afirmar «drenado por producción»
    ni «el stub lo termina» para un cierre que no ocurrió por
    esa vía—; la cola ya quedó vacía por la extracción en la
    sonda. Selección sostenida en el destino, Diag
    UICollectionView TOTAL == 1 en todo el escenario, Δ ambos
    contadores == 0 en el tramo de cierre (totales:
    `EventosBucle`==1 solo sonda, `ToquesEntregados`==0), sin
    marcas. La extracción compartida tras consumo cubre el
    eslabón de colección sin producción nueva: tests-only.
    Sin began intermedio afirmado.
  - SEGUIMIENTO B165 (commit `d7de96a`, tests-only): eslabón
    `despacharSliderUIKit` de la cadena idle `||` con ended
    pendiente sin pan (`TestIdleEndedSliderSinPanB165`).
    Escenario sin pan (nunca began de scroll —la captura
    legítima por began de B30/B95 queda fuera, declarado—;
    `panActivo=false` leído del modelo) + touchesEnded@C1=
    (120,36) pendiente DENTRO del track del UISlider del
    fixture B30 verificado POR OBSERVABLE (frame leído de
    `HLE.Vistas`: `(20,20,200,32)`; min/max leídos `(0,100)`;
    VALOR previo capturado del modelo sin manipularlo: `0`;
    C1 dentro del track y valor esperado re-derivados de esos
    campos con la fórmula absoluta de `aplicarSliderDesdeX`:
    frac=`(120-20)/200`=0.5 ⇒ valor 50 ≠ previo, cambio
    observable) y fuera de botón/tab/tabla/colección
    anteriores en la cadena —declarado por eslabón: sin
    modelos registrados asertado por lectura
    (`len(HLE.Botones)==0` y ninguna vista UITabBar/
    UITableView/UICollectionView en `HLE.Vistas`; cada
    eslabón anterior retorna `false` por ausencia de
    modelo)—), en terminada con latch liberado B138 por
    camino real (bucle ocupado + ended encolado sin entregar
    + cierre sin preservar, sin manipular latch/`panActivo`/
    valor previo). Fixture declarado: stub ARM `bx lr` para
    la acción `valorCambiado:` `@0x7400`. MEDIDO en sonda
    (camino `||` con líneas de esta rama): guarda-latch pasa
    → B143 no sale → solo-began no aplica → bloque pan no
    entra (`panActivo=false`) → guarda no-ended deja pasar
    ended → botón/tab/tabla/colección retornan `false` →
    `despacharSliderUIKit` (`dyld.go:6478-6488` en esta rama:
    su comentario B30 fija el consumo SIN began capturado —
    «un toque terminado (sin began capturado) dentro de la
    pista fija el valor proporcional»—; `sliderCandidato`
    hit-test por frame sin deshabilitado, `:6309-6325`) consume
    vía `aplicarSliderDesdeX` absoluto (`:6358-6362`:
    frac por x clamped ⇒ 50; `:6364` clamp de rango; cambia
    ⇒ fija `SliderValor` y dispara valueChanged con
    `desdeGestual=true` vía `dispararValueChangedControl`:
    `iniciarEvento` + `EventosBucle++`, Diag
    «control 0x… valueChanged -> IMP 0x… (valor=…)»,
    `:6388-6391`, subcadena genérica real
    `"valueChanged -> IMP"` contada en el test) y retorna
    `true` → la extracción compartida tras consumo saca el
    ended justo antes del `return true` colectivo (`cola=0`,
    `tocoPendiente=false`, espejo apagado). Observables
    asertados tras la sonda: valor del slider == 50 leído del
    modelo (no solo Diag), fijación exactamente una vez
    respecto al previo 0, Diag valueChanged == 1, UIControl
    == 0, `EventoActivo==true`, Δ`EventosBucle`==1 en la
    sonda (lo incrementa el inicio de valueChanged),
    Δ`ToquesEntregados`==0 (la vía de slider retorna antes de
    incrementar). Log literal: `valor=50 UIControl=0
    valueChangedDiag=1 activo=true cola=0 entregadosDelta=0
    eventosDelta=1`. CIERRE rotulado con exactitud desde la
    cabecera: se intenta `Ejecutar` en terminada con
    presupuesto acotado (100 pasos) y el evento de
    valueChanged NO termina ahí (mismo stub de retorno
    oscilante FFE0/FFE4 medido en B162–B164), así que se
    cierra por `SvcEventoFin` de arnés (`cerrarEventoPanB27`)
    rotulado `SvcEventoFin-de-arnes` en log y aserciones —
    sin afirmar «drenado por producción» ni «el stub lo
    termina» para un cierre que no ocurrió por esa vía—; la
    cola ya quedó vacía por la extracción en la sonda. Valor
    sostenido en 50, Diag valueChanged TOTAL == 1 en todo el
    escenario, Δ ambos contadores == 0 en el tramo de cierre
    (totales: `EventosBucle`==1 solo sonda,
    `ToquesEntregados`==0), sin marcas. La extracción
    compartida tras consumo cubre el eslabón de slider sin
    producción nueva: tests-only. Sin began intermedio
    afirmado.
  - SEGUIMIENTO B166 (commit `56b21f7`, tests-only): eslabón
    `despacharStepperUIKit` de la cadena idle `||` con ended
    pendiente sin pan (`TestIdleEndedStepperSinPanB166`).
    Escenario sin pan (nunca began de scroll;
    `panActivo=false` leído del modelo —la captura por began
    queda fuera y no se exige: el despachador idle del stepper
    consume sin captura según su comentario B32, verificado
    abajo—) + touchesEnded@C1=(170,42) pendiente DENTRO de la
    zona derecha (+) del UIStepper del fixture B32 verificado
    POR OBSERVABLE (frame leído de `HLE.Vistas`:
    `(20,20,200,44)`; min/max/step leídos `(0,100,1)`; VALOR
    previo capturado del modelo sin manipularlo: `0`; C1 dentro
    de la zona + re-derivado de esos campos con la regla de
    esta rama: x >= effX+ancho/2 (120) ⇒ +step ⇒ valor esperado
    1 ≠ previo, cambio observable) y fuera de botón/tab/tabla/
    colección/slider anteriores en la cadena —declarado por
    eslabón: sin modelos registrados asertado por lectura
    (`len(HLE.Botones)==0` y ninguna vista UITabBar/
    UITableView/UICollectionView/UISlider en `HLE.Vistas`;
    cada eslabón anterior retorna `false` por ausencia de
    modelo)—), en terminada con latch liberado B138 por
    camino real (bucle ocupado + ended encolado sin entregar
    + cierre sin preservar, sin manipular latch/`panActivo`/
    valor previo). Fixture declarado: stub ARM `bx lr` para
    la acción `valorCambiado:` `@0x7400`. MEDIDO en sonda
    (camino `||` con líneas de esta rama): guarda-latch pasa
    → B143 no sale → solo-began no aplica → bloque pan no
    entra (`panActivo=false`) → guarda no-ended deja pasar
    ended → botón/tab/tabla/colección/slider retornan
    `false` → `despacharStepperUIKit` (`dyld.go:6567-6577` en
    esta rama: su comentario B32 fija el consumo SIN began
    capturado —«un toque terminado (sin began capturado)
    dentro del rect aplica un paso según su mitad»—;
    `stepperCandidato` hit-test por frame sin deshabilitado)
    consume vía `aplicarStepperDesdeX` (`:6448-6483`: delta
    ±`StepperPaso` por mitad con borde exacto a la derecha,
    clamp en min/max sin wraps; cambia ⇒ fija `SliderValor`
    y dispara valueChanged vía
    `dispararValueChangedControl`: `iniciarEvento` +
    `EventosBucle++`, Diag «control 0x… valueChanged -> IMP
    0x… (valor=…)», `:6388-6391`, subcadena genérica real
    `"valueChanged -> IMP"` contada en el test) y retorna
    `true` → la extracción compartida tras consumo saca el
    ended justo antes del `return true` colectivo (`cola=0`,
    `tocoPendiente=false`, espejo apagado). Observables
    asertados tras la sonda: valor del stepper == 1 leído del
    modelo (no solo Diag), fijación exactamente una vez
    respecto al previo 0, Diag valueChanged == 1, UIControl
    == 0, `EventoActivo==true`, Δ`EventosBucle`==1 en la
    sonda (lo incrementa el inicio de valueChanged),
    Δ`ToquesEntregados`==0 (la vía de stepper retorna antes de
    incrementar). Log literal: `valor=1 UIControl=0
    valueChangedDiag=1 activo=true cola=0 entregadosDelta=0
    eventosDelta=1`. CIERRE rotulado con exactitud desde la
    cabecera: `Ejecutar` en terminada con presupuesto acotado
    (100 pasos) NO termina el evento de valueChanged (mismo
    stub de retorno oscilante FFE0/FFE4 medido en
    B162–B165; el no-cierre queda fijado por
    bifurcación+log medido (pasos=100 consumidos con
    activo=true, vía SvcEventoFin-de-arnes), así que se
    cierra por
    `SvcEventoFin` de arnés (`cerrarEventoPanB27`) rotulado
    `SvcEventoFin-de-arnes` en log y aserciones — sin afirmar
    «drenado por producción» ni «el stub lo termina» para un
    cierre que no ocurrió por esa vía—; la cola ya quedó vacía
    por la extracción en la sonda. Valor sostenido en 1,
    Diag valueChanged TOTAL == 1 en todo el escenario, Δ
    ambos contadores == 0 en el tramo de cierre (totales:
    `EventosBucle`==1 solo sonda, `ToquesEntregados`==0), sin
    marcas. La extracción compartida tras consumo cubre el
    eslabón de stepper sin producción nueva: tests-only. Sin
    began intermedio afirmado.
  - SEGUIMIENTO B167 (commit `c48429c`, tests-only):
    CARACTERIZACIÓN del no-consumo del eslabón
    `despacharSegmentadoUIKit` sin captura
    (`TestIdleEndedSegmentadoSinPanB167`). A diferencia de
    slider/stepper (B165/B166: consumen sin began capturado),
    el despachador idle del segmentado EXIGE captura:
    guarda de tracking B33-2 (`dyld.go:6671-6674` en esta
    rama: `if !m.HLE.UIActiva || !m.segmentadoActivo { return
    false }`, con su comentario «el ended suelto del
    segmentado NO muta por diseño»). Escenario sin pan (nunca
    began de scroll; `panActivo=false` y
    `segmentadoActivo=false` leídos del modelo —sin began
    entregado disfrazado de sin-pan—) + touchesEnded@C1 dentro
    del segmento destino del UISegmentedControl del fixture
    B33 verificado POR OBSERVABLE (frame leído de
    `HLE.Vistas`: `(20,20,200,44)`; títulos leídos; segmento
    PREVIO capturado del modelo sin manipularlo: `-1`;
    destino != previo elegido desde ese campo (1) y C1 dentro
    de su segmento re-derivado con `anchoSegmento` del modelo:
    centro del span destino) y fuera de botón/tab/tabla/
    colección/slider/stepper anteriores en la cadena
    —declarado por eslabón: sin modelos registrados asertado
    por lectura (`len(HLE.Botones)==0` y ninguna vista
    UITabBar/UITableView/UICollectionView/UISlider/UIStepper
    en `HLE.Vistas`; cada eslabón anterior retorna `false`
    por ausencia de modelo)—), en terminada con latch liberado
    B138 por camino real (bucle ocupado + ended encolado sin
    entregar + cierre sin preservar, sin manipular
    latch/`panActivo`/selección previa). Fixture declarado:
    stub Thumb `bx lr` `0x4770@0x7100` para el genérico
    touchesEnded del drenado y stub ARM `@0x7400` para la
    acción (no ejercido: sin captura no hay disparo que
    terminar). MEDIDO en sonda (camino `||` con líneas):
    guarda-latch pasa → B143 no sale → solo-began no aplica →
    bloque pan no entra (`panActivo=false`) → guarda no-ended
    deja pasar ended → botón/tab/tabla/colección/slider/
    stepper retornan `false` → `despacharSegmentadoUIKit`
    retorna `false` en su guarda de tracking
    (`dyld.go:6671-6674`: exige `segmentadoActivo`, que el
    escenario sin began no cumple — condición exacta que
    falta, fijada como hecho medido) → el resto de la cadena
    no consume en este fixture y la abstención de
    B160-corrección sale sin evento ni extracción. Observables
    asertados tras la sonda: selección intacta (== previa
    leída del modelo, no solo Diag), Diag valueChanged == 0 y
    UIControl == 0, `EventoActivo==false`, cola intacta con el
    ended por sel/coords reasertadas, `segmentadoActivo` sigue
    `false`, Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0
    asertados. Log literal: `sel=-1 activo=false cola=1
    UIControl=0 valueChangedDiag=0 entregadosDelta=0
    eventosDelta=0`. Drenado por producción vía `Ejecutar` en
    terminada (hasta el IMP touchesEnded de VistaPrueba, stub
    declarado): el ended se entrega exactamente una vez
    contada por la vía genérica (Δ`ToquesEntregados` TOTAL
    == 1 atribuido solo al drenado, endpoint con handler
    `dyld.go:5580` en esta rama; Δ`EventosBucle` TOTAL == 0: la vía
    genérica no lo incrementa) SIN cambiar la selección
    (sin captura tampoco al drenar: el despachador exige
    tracking en ambos caminos), Diag valueChanged TOTAL
    == 0, cola vacía, sin marcas. CIERRE rotulado con
    exactitud desde la cabecera: el genérico del drenado NO
    termina por `Ejecutar`-en-terminada dentro del presupuesto
    acotado (100 pasos, fijado por bifurcación+log medido:
    `pasos=100 activo=true` antes del cierre por arnés, sin
    aserción inalcanzable sobre el bucle), así que su evento
    se cierra por `SvcEventoFin` de arnés
    (`cerrarEventoPanB27`) rotulado `SvcEventoFin-de-arnes`
    en log y aserciones — sin afirmar «drenado por producción»
    ni «el stub lo termina» para ese cierre—; la entrega
    contada del ended ocurrió al drenar (Δ==1 antes del
    cierre), y la selección nunca cambió. No hay consumo que
    corregir: la ausencia de consumo es el diseño B33-2
    fijado tal cual. Tests-only sin producción. Sin began
    intermedio afirmado.
  - SEGUIMIENTO B168 (commit `6814e48`, tests-only):
    CARACTERIZACIÓN del no-consumo del eslabón
    `despacharPickerUIKit` sin captura
    (`TestIdleEndedPickerSinPanB168`). Como el segmentado de
    B167 y a diferencia de slider/stepper (B165/B166), el
    despachador idle del picker EXIGE tracking: guarda B35
    (`dyld.go:7156-7158` en esta rama: `if !m.HLE.UIActiva ||
    !m.pickerActivo { return false }`, con su comentario «un
    toque terminado SOLO aplica si un began capturó ESTE
    picker»). Escenario sin pan (nunca began de scroll;
    `panActivo=false` y `pickerActivo=false` leídos del modelo
    —sin began entregado disfrazado de sin-pan—) +
    touchesEnded@C1=(260,110) pendiente DENTRO de la fila
    destino (componente 1, fila 2) del UIPickerView del fixture
    B35 verificado POR OBSERVABLE (frame leído de
    `HLE.Vistas`: `(20,20,320,216)`; componentes/filas leídos
    (2×3); selección previa capturada del modelo sin
    manipularla: `PickerSeleccion`==`[-1,-1]`; destino !=
    previo elegido desde ese campo (fila 2 del componente 1) y
    C1 dentro de su celda re-derivado con
    `anchoComponentePicker`/`altoFilaPicker` del modelo:
    centro del componente destino, fila destino) y fuera de
    botón/tab/tabla/colección/slider/stepper/segmentado
    anteriores en la cadena —declarado por eslabón: sin modelos
    registrados asertado por lectura (`len(HLE.Botones)==0` y
    ninguna vista UITabBar/UITableView/UICollectionView/
    UISlider/UIStepper/UISegmentedControl en `HLE.Vistas`;
    cada eslabón anterior retorna `false` por ausencia de
    modelo)—), en terminada con latch liberado B138 por camino
    real (bucle ocupado + ended encolado sin entregar + cierre
    sin preservar, sin manipular latch/`panActivo`/selección
    previa). Fixture declarado: stub Thumb `bx lr`
    `0x4770@0x7100` para el genérico touchesEnded del drenado y
    stub ARM `bx lr` `@0x7500` para la acción del picker (no
    ejercido: sin captura no hay disparo que terminar).
    MEDIDO en sonda (camino `||` con líneas): guarda-latch
    pasa → B143 no sale → solo-began no aplica → bloque pan no
    entra (`panActivo=false`) → guarda no-ended deja pasar
    ended → botón/tab/tabla/colección/slider/stepper/
    segmentado retornan `false` → `despacharPickerUIKit`
    retorna `false` en su guarda de tracking
    (`dyld.go:7156-7158`: exige `pickerActivo`, que el
    escenario sin began no cumple — condición exacta que
    falta, fijada como hecho medido) → el resto de la cadena
    no consume en este fixture y la abstención de
    B160-corrección sale sin evento ni extracción. Observables
    asertados tras la sonda: selección intacta (==
    `PickerSeleccion` previa leída del modelo, no solo Diag),
    Diag UIPickerView == 0 y UIControl == 0,
    `EventoActivo==false`, cola intacta con el ended por
    sel/coords reasertadas, `pickerActivo` sigue `false`,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados.
    Log literal: `sel=[-1 -1] activo=false cola=1 UIControl=0
    pickerDiag=0 entregadosDelta=0 eventosDelta=0`. Drenado
    por producción vía `Ejecutar` en terminada (hasta el IMP
    touchesEnded de VistaPrueba, stub declarado): el ended se
    entrega exactamente una vez contada por la vía genérica
    (Δ`ToquesEntregados` TOTAL == 1 atribuido solo al
    drenado, endpoint con handler `dyld.go:5580` en esta
    rama; Δ`EventosBucle` TOTAL == 0: la vía genérica no lo
    incrementa) SIN cambiar la selección (sin captura tampoco
    al drenar: el despachador exige tracking en ambos
    caminos), Diag UIPickerView TOTAL == 0, cola vacía, sin
    marcas. CIERRE rotulado con exactitud desde la cabecera:
    el genérico del drenado NO termina por
    `Ejecutar`-en-terminada dentro del presupuesto acotado
    (100 pasos, fijado por bifurcación+log medido:
    `pasos=100 activo=true` antes del cierre por arnés, sin
    aserción inalcanzable sobre el bucle), así que su evento
    se cierra por `SvcEventoFin` de arnés
    (`cerrarEventoPanB27`) rotulado `SvcEventoFin-de-arnes`
    en log y aserciones — sin afirmar «drenado por producción»
    ni «el stub lo termina» para ese cierre—; la entrega
    contada del ended ocurrió al drenar (Δ==1 antes del
    cierre), y la selección nunca cambió. No hay consumo que
    corregir: la ausencia de consumo es el diseño B35 fijado
    tal cual. Tests-only sin producción. Sin began intermedio
    afirmado.
  - SEGUIMIENTO B169 (commit `8e87e1d`, tests-only):
    CARACTERIZACIÓN del no-consumo del eslabón
    `despacharPaginaUIKit` sin captura
    (`TestIdleEndedPaginaSinPanB169`). Como segmentado/picker
    (B167/B168) y a diferencia de slider/stepper (B165/B166),
    el despachador idle de página EXIGE tracking: guarda B66
    (`dyld.go:6773-6775` en esta rama: `if !m.HLE.UIActiva ||
    !m.paginaActivo { return false }`, con su comentario «un
    toque terminado SOLO aplica si un began capturó ESTE page
    control»). Escenario sin pan (nunca began de scroll;
    `panActivo=false` y `paginaActivo=false` leídos del modelo
    —sin began entregado disfrazado de sin-pan—) +
    touchesEnded@C1=(170,38) pendiente DENTRO de la mitad
    derecha del UIPageControl del fixture B66 verificado POR
    OBSERVABLE (frame leído de `HLE.Vistas`:
    `(20,20,200,36)`; páginas leídas (5 fijadas por el arnés);
    página PREVIA capturada del modelo sin manipularla: `0`;
    destino != previo re-derivado del campo leído y de la
    regla de esta rama (`aplicarPaginaDesdeXY`: mitad derecha
    ⇒ +1 con clamp `[0,páginas-1]` ⇒ destino 1) y C1 dentro de
    esa mitad desde los campos leídos) y fuera de botón/tab/
    tabla/colección/slider/stepper/segmentado/picker anteriores
    en la cadena —declarado por eslabón: sin modelos registrados
    asertado por lectura (`len(HLE.Botones)==0` y ninguna vista
    UITabBar/UITableView/UICollectionView/UISlider/UIStepper/
    UISegmentedControl/UIPickerView en `HLE.Vistas`; cada
    eslabón anterior retorna `false` por ausencia de
    modelo)—), en terminada con latch liberado B138 por camino
    real (bucle ocupado + ended encolado sin entregar + cierre
    sin preservar, sin manipular latch/`panActivo`/página
    previa). Fixture declarado: stub Thumb `bx lr`
    `0x4770@0x7100` para el genérico touchesEnded del drenado y
    stub ARM `bx lr` `@0x7300` para la acción `paginaCambiada:`
    (no ejercido: sin captura no hay disparo que terminar).
    MEDIDO en sonda (camino `||` con líneas): guarda-latch
    pasa → B143 no sale → solo-began no aplica → bloque pan no
    entra (`panActivo=false`) → guarda no-ended deja pasar
    ended → botón/tab/tabla/colección/slider/stepper/
    segmentado/picker retornan `false` →
    `despacharPaginaUIKit` retorna `false` en su guarda de
    tracking (`dyld.go:6773-6775`: exige `paginaActivo`, que el
    escenario sin began no cumple — condición exacta que
    falta, fijada como hecho medido) → el resto de la cadena
    no consume en este fixture y la abstención de
    B160-corrección sale sin evento ni extracción. Observables
    asertados tras la sonda: página intacta (== previa leída
    del modelo, no solo Diag), Diag valueChanged == 0 y
    UIControl == 0, `EventoActivo==false`, cola intacta con el
    ended por sel/coords reasertadas, `paginaActivo` sigue
    `false`, Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0
    asertados. Log literal: `pagina=0 activo=false cola=1
    UIControl=0 valueChangedDiag=0 entregadosDelta=0
    eventosDelta=0`. Drenado por producción vía `Ejecutar` en
    terminada (hasta el IMP touchesEnded de VistaPrueba, stub
    declarado): el ended se entrega exactamente una vez
    contada por la vía genérica (Δ`ToquesEntregados` TOTAL
    == 1 atribuido solo al drenado, endpoint con handler
    `dyld.go:5580` en esta rama; Δ`EventosBucle` TOTAL == 0:
    la vía genérica no lo incrementa) SIN cambiar la página
    (sin captura tampoco al drenar: el despachador exige
    tracking en ambos caminos), Diag valueChanged TOTAL
    == 0, cola vacía, sin marcas. CIERRE rotulado con
    exactitud desde la cabecera: el genérico del drenado NO
    termina por `Ejecutar`-en-terminada dentro del presupuesto
    acotado (100 pasos, fijado por bifurcación+log medido:
    `pasos=100 activo=true` antes del cierre por arnés, sin
    aserción inalcanzable sobre el bucle), así que su evento
    se cierra por `SvcEventoFin` de arnés
    (`cerrarEventoPanB27`) rotulado `SvcEventoFin-de-arnes`
    en log y aserciones — sin afirmar «drenado por producción»
    ni «el stub lo termina» para ese cierre—; la entrega
    contada del ended ocurrió al drenar (Δ==1 antes del
    cierre), y la página nunca cambió. No hay consumo que
    corregir: la ausencia de consumo es el diseño B66 fijado
    tal cual. Tests-only sin producción. Sin began intermedio
    afirmado.
  - SEGUIMIENTO B170 (commit `00631ab`, tests-only):
    CARACTERIZACIÓN del no-consumo del eslabón
    `despacharToolbarUIKit` sin captura
    (`TestIdleEndedToolbarSinPanB170`). Como segmentado/picker/
    página (B167–B169) y a diferencia de slider/stepper
    (B165/B166), el despachador idle de toolbar EXIGE tracking:
    guarda B68 (`dyld.go:6997-6999` en esta rama: `if
    !m.HLE.UIActiva || !m.toolbarActivo { return false }`, con
    su comentario «un toque terminado SOLO aplica si un began
    capturó ESTA toolbar»). Escenario sin pan (nunca began de
    scroll; `panActivo=false` y `toolbarActivo=false` leídos
    del modelo —sin began entregado disfrazado de sin-pan—) +
    touchesEnded@C1=(164,40) pendiente DENTRO del item destino
    (índice 1, «Dos») de la UIToolbar del fixture B68 verificado
    POR OBSERVABLE (frame leído de `HLE.Vistas`:
    `(20,20,290,40)`; items leídos de `ToolbarItems` e
    `ItemsBarra` (título/acción/habilitado del destino); C1
    dentro del segmento destino re-derivado de esos campos con
    la regla de esta rama: segW=`int(ancho)/n`=96, spans
    `[20,116) [116,212) [212,308)`; centro del destino) y fuera
    de botón/tab/tabla/colección/slider/stepper/segmentado/
    picker/página anteriores en la cadena —declarado por
    eslabón: sin modelos registrados asertado por lectura
    (`len(HLE.Botones)==0` y ninguna vista UITabBar/
    UITableView/UICollectionView/UISlider/UIStepper/
    UISegmentedControl/UIPickerView/UIPageControl en
    `HLE.Vistas`; cada eslabón anterior retorna `false` por
    ausencia de modelo)—), en terminada con latch liberado
    B138 por camino real (bucle ocupado + ended encolado sin
    entregar + cierre sin preservar, sin manipular
    latch/`panActivo`/estado previo). Fixture declarado: stub
    Thumb `bx lr` `0x4770@0x7100` para el genérico
    touchesEnded del drenado y stub ARM `bx lr` `@0x7410` para
    la acción dos: del item destino (no ejercido: sin captura
    no hay disparo que terminar). MEDIDO en sonda (camino `||`
    con líneas): guarda-latch pasa → B143 no sale →
    solo-began no aplica → bloque pan no entra
    (`panActivo=false`) → guarda no-ended deja pasar ended →
    botón/tab/tabla/colección/slider/stepper/segmentado/
    picker/página retornan `false` →
    `despacharToolbarUIKit` retorna `false` en su guarda de
    tracking (`dyld.go:6997-6999`: exige `toolbarActivo`, que
    el escenario sin began no cumple — condición exacta que
    falta, fijada como hecho medido) → el resto de la cadena
    no consume en este fixture y la abstención de
    B160-corrección sale sin evento ni extracción. Observables
    asertados tras la sonda: sin despacho (Diag UIToolbar
    == 0 y UIControl == 0, `EventoActivo==false`), cola
    intacta con el ended por sel/coords reasertadas,
    `toolbarActivo` sigue `false`, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 asertados. Log literal: `activo=false
    cola=1 UIControl=0 toolbarDiag=0 entregadosDelta=0
    eventosDelta=0`. Drenado por producción vía `Ejecutar` en
    terminada (hasta el IMP touchesEnded de VistaPrueba, stub
    declarado): el ended se entrega exactamente una vez
    contada por la vía genérica (Δ`ToquesEntregados` TOTAL
    == 1 atribuido solo al drenado, endpoint con handler
    `dyld.go:5580` en esta rama; Δ`EventosBucle` TOTAL == 0:
    la vía genérica no lo incrementa) SIN despachar el item
    (sin captura tampoco al drenar: el despachador exige
    tracking en ambos caminos), Diag UIToolbar TOTAL == 0,
    cola vacía, sin marcas. CIERRE rotulado con exactitud
    desde la cabecera: el genérico del drenado NO termina por
    `Ejecutar`-en-terminada dentro del presupuesto acotado
    (100 pasos, fijado por bifurcación+log medido:
    `pasos=100 activo=true` antes del cierre por arnés, sin
    aserción inalcanzable sobre el bucle), así que su evento
    se cierra por `SvcEventoFin` de arnés
    (`cerrarEventoPanB27`) rotulado `SvcEventoFin-de-arnes`
    en log y aserciones — sin afirmar «drenado por producción»
    ni «el stub lo termina» para ese cierre—; la entrega
    contada del ended ocurrió al drenar (Δ==1 antes del
    cierre), y ningún item se despachó. No hay consumo que
    corregir: la ausencia de consumo es el diseño B68 fijado
    tal cual. Tests-only sin producción. Sin began intermedio
    afirmado.
  - SEGUIMIENTO B171 (commit `f778411`, tests-only):
    CARACTERIZACIÓN del no-consumo del eslabón
    `despacharNavItemUIKit` sin captura
    (`TestIdleEndedNavItemSinPanB171`). Como segmentado/picker/
    página/toolbar (B167–B170) y a diferencia de botón/tab/
    tabla/colección/slider/stepper/switch, el despachador idle
    de nav item EXIGE tracking: guarda B83 (`dyld.go:6886-6888`
    en esta rama: `if !m.HLE.UIActiva || !m.navItemActivo {
    return false }`, con su comentario «solo aplica con la
    captura de began viva (tracking-gated)»). Escenario sin pan
    (nunca began de scroll; `panActivo=false` y
    `navItemActivo=false` leídos del modelo —sin began entregado
    disfrazado de sin-pan—) + touchesEnded@C1=(290,22) pendiente
    DENTRO del item derecho de la UINavigationBar del fixture
    B83 verificado POR OBSERVABLE (frame leído de `HLE.Vistas`:
    `(0,0,320,44)`; items derecho/izquierdo leídos vía getters
    `rightBarButtonItem`/`leftBarButtonItem` tras fijarlos por
    dispatch como en B83 (acción der: habilitado leída de
    `ItemsBarra`); C1 dentro de la zona derecha re-derivado de
    esos campos con la regla de esta rama: rel >=
    ancho-`anchoSlotNav` (260), centro del slot) y fuera de
    botón/tab/tabla/colección/slider/stepper/segmentado/picker/
    página/toolbar anteriores en la cadena —declarado por
    eslabón: sin modelos registrados asertado por lectura
    (`len(HLE.Botones)==0` y ninguna vista UITabBar/
    UITableView/UICollectionView/UISlider/UIStepper/
    UISegmentedControl/UIPickerView/UIPageControl/UIToolbar en
    `HLE.Vistas`; cada eslabón anterior retorna `false` por
    ausencia de modelo)—), en terminada con latch liberado
    B138 por camino real (bucle ocupado + ended encolado sin
    entregar + cierre sin preservar, sin manipular
    latch/`panActivo`/estado previo). Fixture declarado:
    VistaPrueba registrada como en B27 (el fixture B83 no la
    fija: IMP touchesEnded `0x7100` con stub Thumb `bx lr`
    `0x4770@0x7100` que NO termina el genérico del drenado en
    100 pasos medidos —oscilación FFE0/FFE4 como en
    B162–B170; lo cierra el arnés vía SvcEventoFin, ver el
    tramo de cierre—) y stub ARM `bx lr` `@0x7310` para la
    acción der: del item derecho (no ejercido: sin captura no
    hay disparo que terminar). MEDIDO en sonda (camino `||`
    con líneas): guarda-latch pasa → B143 no sale →
    solo-began no aplica → bloque pan no entra
    (`panActivo=false`) → guarda no-ended deja pasar ended →
    botón/tab/tabla/colección/slider/stepper/segmentado/picker/
    página/toolbar retornan `false` →
    `despacharNavItemUIKit` retorna `false` en su guarda de
    tracking (`dyld.go:6886-6888`: exige `navItemActivo`, que
    el escenario sin began no cumple — condición exacta que
    falta, fijada como hecho medido) → el resto de la cadena
    no consume en este fixture y la abstención de
    B160-corrección sale sin evento ni extracción. Observables
    asertados tras la sonda: sin despacho (Diag
    UINavigationBar == 0 y UIControl == 0,
    `EventoActivo==false`), cola intacta con el ended por
    sel/coords reasertadas, `navItemActivo` sigue `false`,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados.
    Log literal: `activo=false cola=1 UIControl=0 navDiag=0
    entregadosDelta=0 eventosDelta=0`. Drenado por producción
    vía `Ejecutar` en terminada (hasta el IMP touchesEnded de
    VistaPrueba, stub declarado): el ended se entrega
    exactamente una vez contada por la vía genérica
    (Δ`ToquesEntregados` TOTAL == 1 atribuido solo al
    drenado, endpoint con handler `dyld.go:5580` en esta
    rama; Δ`EventosBucle` TOTAL == 0: la vía genérica no lo
    incrementa) SIN despachar el item (sin captura tampoco al
    drenar: el despachador exige tracking en ambos caminos),
    Diag UINavigationBar TOTAL == 0, cola vacía, sin marcas.
    CIERRE rotulado con exactitud desde la cabecera: el
    genérico del drenado NO termina por
    `Ejecutar`-en-terminada dentro del presupuesto acotado
    (100 pasos, fijado por bifurcación+log medido:
    `pasos=100 activo=true` antes del cierre por arnés, sin
    aserción inalcanzable sobre el bucle), así que su evento
    se cierra por `SvcEventoFin` de arnés
    (`cerrarEventoPanB27`) rotulado `SvcEventoFin-de-arnes`
    en log y aserciones —sin afirmar «drenado por producción»
    ni «el stub lo termina» para ese cierre—; la entrega
    contada del ended ocurrió al drenar (Δ==1 antes del
    cierre), y ningún item se despachó. No hay consumo que
    corregir: la ausencia de consumo es el diseño B83 fijado
    tal cual. Tests-only sin producción. Sin began intermedio
    afirmado.
  - SEGUIMIENTO B172 (commit `825fd10`, tests-only):
    CARACTERIZACIÓN del no-consumo del eslabón
    `despacharAlertaUIKit` sin captura
    (`TestIdleEndedAlertaSinPanB172`). Como segmentado/picker/
    página/toolbar/nav (B167–B171) y a diferencia de botón/tab/
    tabla/colección/slider/stepper/switch, el despachador idle
    de alerta EXIGE tracking: guarda B36 (`dyld.go:7273-7275`
    en esta rama: `if !m.HLE.UIActiva || !m.alertaActivo {
    return false }`, con su comentario «un toque terminado
    SOLO aplica si un began capturó la alerta»). Escenario sin
    pan (nunca began de scroll; `panActivo=false` y
    `alertaActivo=false` leídos del modelo —sin began entregado
    disfrazado de sin-pan—) + touchesEnded@C1=(95,304)
    pendiente DENTRO del botón destino (índice 0, «Cancelar»)
    de la alerta del fixture B36 verificado POR OBSERVABLE
    (caja derivada con `cajaAlerta` leída del modelo: frame del
    controlador y `BoundsPantalla`; botones leídos de
    `AlertaCtrl` (título/acción del destino); C1 centro del
    botón 0 re-derivado de esos campos con la regla de esta
    rama: banda inferior `botY0` y `segW` por botón) y fuera de
    botón/tab/tabla/colección/slider/stepper/segmentado/picker/
    página/toolbar/nav anteriores en la cadena —declarado por
    eslabón: el botón subyacente del fixture ocupa justo el
    rect del botón 1 (leído de `HLE.Botones`) y C1 cae en el
    botón 0, fuera de su frame (hit negativo trazado por
    observable); sin modelos UITabBar/UITableView/
    UICollectionView/UISlider/UIStepper/UISegmentedControl/
    UIPickerView/UIPageControl/UIToolbar/UINavigationBar
    registrados asertado por lectura—), en terminada con latch
    liberado B138 por camino real (bucle ocupado + ended
    encolado sin entregar + cierre sin preservar, sin
    manipular latch/`panActivo`/estado previo). Fixture
    declarado: stub Thumb `bx lr` `0x4770@0x7100` para el
    genérico touchesEnded del drenado (NO se afirma que
    termine el evento: ver cierre rotulado abajo) y stub ARM
    `bx lr` `@0x7600` para la acción cancelar: del botón
    destino (no ejercido: sin captura no hay disparo que
    terminar). MEDIDO en sonda (camino `||` con líneas):
    guarda-latch pasa → B143 no sale → solo-began no aplica →
    bloque pan no entra (`panActivo=false`) → guarda no-ended
    deja pasar ended → botón/tab/tabla/colección/slider/
    stepper/segmentado/picker/página/toolbar/nav retornan
    `false` → `despacharAlertaUIKit` retorna `false` en su
    guarda de tracking (`dyld.go:7273-7275`: exige
    `alertaActivo`, que el escenario sin began no cumple —
    condición exacta que falta, fijada como hecho medido) →
    el resto de la cadena no consume en este fixture y la
    abstención de B160-corrección sale sin evento ni
    extracción. Observables asertados tras la sonda: sin
    despacho (Diag UIAlertController == 0 y UIControl == 0,
    `EventoActivo==false`), alerta sigue presentada intacta
    en la pila modal, cola intacta con el ended por sel/coords
    reasertadas, `alertaActivo` sigue `false`,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados.
    Log literal: `activo=false cola=1 UIControl=0 alertaDiag=0
    entregadosDelta=0 eventosDelta=0 pila=1`. Drenado por
    producción vía `Ejecutar` en terminada (hasta el IMP
    touchesEnded de VistaPrueba, stub declarado): el ended se
    entrega exactamente una vez contada por la vía genérica
    (Δ`ToquesEntregados` TOTAL == 1 atribuido solo al
    drenado, endpoint con handler `dyld.go:5580` en esta
    rama; Δ`EventosBucle` TOTAL == 0: la vía genérica no lo
    incrementa) SIN despachar el botón ni descartar la alerta
    (sin captura tampoco al drenar: el despachador exige
    tracking en ambos caminos), Diag UIAlertController TOTAL
    == 0, cola vacía, sin marcas. CIERRE rotulado con
    exactitud desde la cabecera: el genérico del drenado NO
    termina por `Ejecutar`-en-terminada dentro del presupuesto
    acotado (100 pasos, fijado por bifurcación+log medido:
    `pasos=100 activo=true` antes del cierre por arnés, sin
    aserción inalcanzable sobre el bucle), así que su evento
    se cierra por `SvcEventoFin` de arnés
    (`cerrarEventoPanB27`) rotulado `SvcEventoFin-de-arnes`
    en log y aserciones —sin afirmar «drenado por producción»
    ni «el stub lo termina» para ese cierre—; la entrega
    contada del ended ocurrió al drenar (Δ==1 antes del
    cierre), y ningún botón se despachó ni la alerta se
    descartó. No hay consumo que corregir: la ausencia de
    consumo es el diseño B36 fijado tal cual. Tests-only sin
    producción. Sin began intermedio afirmado.
  - SEGUIMIENTO B173 (commit `91ea49e`, tests-only):
    PRECEDENCIA del bloque pan sobre la cadena idle con ended
    sobre botón y pan armado
    (`TestIdleEndedBotonPanActivoB173`). Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(80,40) entregado
    directo que ARMA el pan (`panActivo=true`, origen leído de
    `panX0/panY0`, `panScroll`==scroll del fixture); (b) evento
    ocupado abierto y touchesEnded@C1=(80,120) encolado SIN
    entregar por `EnviarToque` ended con bucle ocupado, DENTRO
    del frame efectivo del botón leído POR OBSERVABLE
    (`HLE.Botones[0x5000]`: (20,100,120,44), offset de scroll 0
    en el armado; C1 dentro re-derivado de esos campos) y con
    coords != origen (dy=80>60 desde C0, declarado: ejerce la
    rama de consumo con disparo de pullrefresh por el adjunto
    B115 como evidencia fuerte); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real.
    Contraste obligatorio en una frase: en B160 el mismo
    ended-sobre-botón SIN pan lo consumía la cadena (botón
    accionado una vez vía `despacharBotonUIKit`); aquí el único
    cambio de estado es `panActivo=true` con coords!=origen y
    el consumidor pasa a ser el bloque pan, anterior en la ruta
    a guarda solo-began/cadena/fallback. MEDIDO en sonda
    (precedencia trazada con líneas de esta rama): guarda-latch
    pasa → guard B143 no sale (pendiente no bypass) → guarda
    solo-began no aplica (sel ended) → BLOQUE PAN rama de
    consumo con coords!=origen (`dyld.go:7599` en esta rama:
    `aplicarPan(x,y)`, `:7521`; dispara el pullrefresh una vez
    si dy>umbral con adjunto —dy=80>60 en el tope, Diag de
    arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como ended consumido `panActivo=false`,
    `:7522`; extracción B138 del ended por sel+coords
    excluyendo bypass, `:7534-7536`; retorna `true` sin
    iniciar evento) — la cadena idle (botón/…) ni se alcanza.
    Observables asertados tras la sonda: pan cerrado por
    consumo, pull disparado exactamente una vez en la sonda
    (refrescando true por getter), offset del scroll leído del
    modelo (en el tope, dy descendente clampea a 0: no sube
    respecto al previo), botón NO accionado (Diag UIControl
    sin delta, sin marcas, `EventoActivo==false`: el consumo
    no inicia evento en esta rama), ended extraído (cola sin
    el ítem; `tocoPendiente=false`, espejo apagado leídos del
    modelo), Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la
    sonda atribuidos a la vía del bloque pan (retorna antes
    de incrementar e iniciar). Log literal:
    `refrescando=true panActivo=false offsetY=0 arranques=1
    UIControl=0 activo=false cola=0 entregadosDelta=0
    eventosDelta=0`. Después drena/cierra SIN repetir: no
    queda nada en cola ni evento iniciado (la rama de consumo
    no inicia ninguno en esta rama), así que el cierre es el
    bucle `Ejecutar` en terminada saliendo en 0 pasos sin
    afirmar drenado alguno sobre un evento inexistente; el
    botón nunca se acciona en todo el escenario (conteo
    estricto total UIControl==0 de principio a fin porque el
    ítem ya fue extraído por la rama de consumo),
    Δ totales atribuidos por tramos (sonda == todos los Δ;
    drenado == 0 porque no queda nada), cola vacía. Sin began
    intermedio afirmado fuera del began armado declarado.
  - SEGUIMIENTO B174 (commit `b685715`, tests-only):
    PRECEDENCIA del bloque pan con MOVED pendiente sobre botón
    y pan armado (`TestIdleMovedBotonPanActivoB174`):
    simétrico de B173 (ended) y complemento con botón de B148
    (moved con pan sin botón). Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(80,40) entregado directo
    que ARMA el pan (`panActivo=true`, origen leído de
    `panX0/panY0`, `panScroll`==scroll del fixture); (b) evento
    ocupado abierto y touchesMoved@C1=(80,120) encolado SIN
    entregar por `EnviarToque` moved con bucle ocupado, DENTRO
    del frame efectivo del botón leído POR OBSERVABLE
    (`HLE.Botones[0x5000]`: (20,100,120,44); C1 dentro
    re-derivado de esos campos) y con coords != origen
    (dy=80>60 desde C0, declarado: ejerce la rama de consumo
    con disparo de pullrefresh por el adjunto B115 como
    evidencia fuerte); (c) cierre sin preservar ⇒ terminada
    con latch liberado B138 por camino real. Contraste
    obligatorio en una frase: B148 fijó este consumo del moved
    sin botón de por medio y B173 fijó el ended-sobre-botón con
    pan; aquí el botón además está bajo las coords del moved y
    aun así nunca se acciona (los moved no accionan botones en
    la entrega real: el botón solo corre para touchesEnded).
    MEDIDO en sonda (precedencia trazada con líneas de esta
    rama): guarda-latch pasa → guard B143 no sale (pendiente no
    bypass) → guarda solo-began no aplica (sel moved) →
    BLOQUE PAN rama de consumo con coords!=origen
    (`dyld.go:7599` en esta rama: `aplicarPan(x,y)`, `:7521`;
    dispara el pullrefresh una vez si dy>umbral con adjunto
    —dy=80>60 en el tope, Diag de arranques atribuido a la
    sonda sobre la base pre-sonda—; cierra el pan como gesto
    consumido `panActivo=false`, `:7522` —también para moved,
    como fijó B148—; extracción por sel touchesEnded+coords C1
    excluyendo bypass NO encuentra candidato porque el
    pendiente es moved: el ítem queda intacto en cola,
    `tocoPendiente` recalculado a él; retorna `true` sin
    iniciar evento) — la cadena idle (botón/…) ni se alcanza.
    Observables asertados tras la sonda: pan cerrado por
    consumo, pull disparado exactamente una vez en la sonda
    (refrescando true por getter), offset del scroll leído del
    modelo (en el tope, dy descendente clampea a 0: no sube
    respecto al previo), botón NO accionado (Diag UIControl
    sin delta, sin marcas, `EventoActivo==false`: el consumo
    no inicia evento en esta rama), moved intacto en cola por
    sel/coords reasertadas con espejo recalculado a él,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda
    atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Log literal: `refrescando=true
    panActivo=false offsetY=0 arranques=1 UIControl=0
    activo=false cola=1 entregadosDelta=0 eventosDelta=0`.
    Después drena por producción vía `Ejecutar` en terminada
    (AtenderFlujoEventos): el moved se entrega exactamente una
    vez por la cadena genérica (el pan ya quedó cerrado por la
    sonda; endpoint con handler `dyld.go:5580` en esta rama,
    Δ`ToquesEntregados` del tramo == 1, stub Thumb declarado
    que termina su evento si `Ejecutar` lo alcanza —medido:
    3 pasos, sin cierre por arnés en este pin—) SIN accionar
    el botón nunca (los moved no corren el botón: conteo
    estricto UIControl==0 en todo el escenario),
    Δ`EventosBucle`==0 en el drenado, Diag de arranques TOTAL
    == 1 (solo la sonda por bloque pan), refrescando true
    sostenido, pan sigue cerrado, cola vacía. Sin began
    intermedio afirmado fuera del began armado declarado.
  - SEGUIMIENTO B175 (commit `6e21ca9`, tests-only): ended
    pendiente EN EL ORIGEN del pan armado cayendo además sobre
    un botón (`TestIdleEndedBotonOrigenPanActivoB175`):
    combinación de B159 pin (a) (sub-rama de tap desarma sin
    disparo y retorno sin sintetizar, sin botón de por medio)
    con B173 (ended sobre botón con pan y coords!=origen:
    extraído sin accionar nunca). Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(80,120) entregado directo
    sobre el scroll que ARMA el pan con origen C0 y cae ADEMÁS
    dentro del frame efectivo del botón leído POR OBSERVABLE
    (`HLE.Botones[0x5000]`: (20,100,120,44); C0 dentro
    re-derivado de esos campos; la captura began de scroll
    precede en `enviarToqueSelector` y arma el pan aquí como en
    B173, medido —sin bloqueo de geometría—; adjunto de refresh
    del escenario B115/B173: con coords==origen el tap no debe
    disparar el pull en ningún caso, `refrescando=false`
    sostenido es observable); (b) evento ocupado abierto y
    touchesEnded@C0 encolado SIN entregar por `EnviarToque`
    ended con bucle ocupado, con coords IGUALES al origen exacto
    (x/y del ítem == `panX0/panY0` asertadas en pre-sonda);
    (c) cierre sin preservar ⇒ terminada con latch liberado
    B138 por camino real. Stub ARM `bx lr` `@0x7000` para la
    acción del botón declarado (termina su evento si `Ejecutar`
    lo alcanza en este fixture, como en B160: medido 3 pasos en
    el drenado). MEDIDO en sonda (precedencia trazada con líneas
    de esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    ended) → BLOQUE PAN: rama de consumo NO corre porque
    coords==origen (su condición `x != panX0 || y != panY0`
    falso, `dyld.go:7599` en esta rama) → SUB-RAMA DE TAP:
    desarma el pan sin disparo (`panActivo=false`, sin pull:
    refrescando false sostenido, offset intacto) y, con
    pendiente touchesEnded, el retorno de B159 sale `true` SIN
    sintetizar el fallback ni caer a la cadena — el botón NO
    se acciona en la sonda (Diag UIControl sin delta, sin
    marcas, `EventoActivo==false`), ended intacto en cola por
    sel/coords reasertadas (la sub-rama de tap no extrae: la
    extracción vive solo en la rama de consumo), Δ sonda ==0/0
    contra bases. Log literal: `refrescando=false
    panActivo=false offsetY=0 arranques=0 UIControl=0
    activo=false cola=1 entregadosDelta=0 eventosDelta=0`.
    Después drena por producción (`Ejecutar` en terminada,
    AtenderFlujoEventos): el ended retenido se entrega
    exactamente una vez y el botón SÍ se acciona exactamente
    una vez EN TOTAL por la vía de envío real (despachador de
    botón para touchesEnded en `enviarToqueSelector`: acción
    una vez —conteo estricto Diag UIControl==1 en todo el
    escenario, atribuido solo al drenado—,
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento` de
    la acción, Δ`ToquesEntregados`==0 por retorno previo a los
    contadores, totales: `EventosBucle`==1 solo drenado,
    `ToquesEntregados`==0), sin que la sonda hubiera accionado
    nada; refrescando false sostenido (el tap en el origen
    nunca dispara el pull), pan sigue cerrado, cola vacía.
    La vía de cierre del evento de la acción al drenar fue
    `Ejecutar` en terminada terminándolo en 3 pasos (medido,
    sin cierre por arnés en este pin). Contraste obligatorio
    en una frase: B159a fijó este desarme sin botón de por
    medio (drenado genérico sin acción); B173 fijó el ended
    sobre botón con coords!=origen extraído sin accionar
    nunca; aquí el mismo ended retenido SÍ acciona el botón
    una vez al drenar por la vía de envío. Sin began
    intermedio afirmado fuera del began armado declarado.
  - SEGUIMIENTO B176 (commit `463d260`, tests-only): guarda
    solo-began con pan armado y began pendiente SOBRE un botón
    (`TestIdleBeganBotonPanActivoB176`): complemento con botón
    de B156 (began con pan sin botón de por medio) y simétrico
    de B175 (ended en origen sobre botón). Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(80,40) entregado
    directo que ARMA el pan (origen leído de `panX0/panY0`,
    `panScroll`==scroll del fixture; adjunto de refresh del
    escenario B115/B156: la sonda NO debe disparar el pull pese
    a dy>umbral y eso es observable); (b) evento ocupado abierto
    y segundo touchesBegan@C1=(80,120) encolado SIN entregar por
    `EnviarToqueInicio` con bucle ocupado, DENTRO del frame
    efectivo del botón leído POR OBSERVABLE
    (`HLE.Botones[0x5000]`: (20,100,120,44); C1 dentro
    re-derivado de esos campos) y con coords != origen
    (dy=80>60 desde C0, declarado); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Stub ARM
    `bx lr` `@0x7000` para la acción del botón declarado (si el
    drenado/cierre lo ejercita, termina su evento como en
    B160/B175: medido 2 pasos en el cierre de este pin).
    MEDIDO en sonda (guarda verificada por lectura, no supuesta
    — está tras B143 y ANTES del bloque pan en esta rama):
    guarda-latch pasa → guard B143 no sale (pendiente no bypass)
    → GUARDA SOLO-BEGAN (`dyld.go:7595` en esta rama: `if
    m.tocoPendiente && m.colaToqueSel ==
    "touchesBegan:withEvent:" { return false }`) retorna ANTES
    del bloque pan — el pan SIGUE ARMADO con origen C0 intacto
    leído del modelo tras la sonda, sin disparo (arranques sin
    delta sobre la base, refrescando false sostenido pese a
    dy>umbral con adjunto), offset intacto, botón NO accionado
    (Diag UIControl sin delta, sin marcas,
    `EventoActivo==false`), began intacto en cola por sel/coords
    reasertadas con espejo a C1, Δ sonda ==0/0 contra bases.
    Log literal: `refrescando=false panActivo=true
    origen=(80,40) offsetY=0 arranques=0 UIControl=0
    activo=false cola=1 entregadosDelta=0 eventosDelta=0`.
    Después drena por producción (`Ejecutar` en terminada,
    AtenderFlujoEventos): el began retenido se entrega
    exactamente una vez y REARMA el pan con origen C1
    (`panX0/panY0`==(80,120) y `panScroll` leídos del modelo
    tras el tramo; la captura began en la entrega real resetea
    el pan anterior sin aplicar pan ni disparar, retorna antes
    de incrementar e iniciar evento: Δ ambos == 0 en ese tramo)
    SIN accionar el botón nunca en ese tramo (los began no
    corren el botón en la entrega real: solo corre para
    touchesEnded, verificado por lectura de
    `enviarToqueSelector` en esta rama; conteo UIControl sigue
    0 tras el drenado). El ended de cierre declarado a las
    mismas coords C1 (tap sin desplazamiento desde el origen
    rearmado) se entrega por producción y SÍ acciona el botón
    exactamente una vez, atribuida solo a ese tramo de cierre
    (declarado con exactitud: no es del retenido ni de la
    sonda; Δ`EventosBucle`==1 en ese tramo por el
    `iniciarEvento` de la acción, Δ`ToquesEntregados`==0, Diag
    UIControl TOTAL == 1 solo por el cierre). Diag de arranques
    TOTAL == 0 en todo el escenario (sonda 0 + drenado began 0
    + cierre 0: ningún tramo disparó el pull), refrescando
    false sostenido, pan cerrado al final por el ended de
    cierre, cola vacía, sin marcas. La vía de cierre del evento
    de la acción al cierre fue `Ejecutar` en terminada
    terminándolo en 2 pasos (medido, sin cierre por arnés en
    este pin). Contraste obligatorio en una frase: B156 fijó
    esta guarda sin botón de por medio (sonda sin consumo,
    rearme al drenar); B175 fijó el ended en el origen sobre
    botón (desarme sin accionar en sonda, acción única al
    drenar); aquí el began sobre botón con pan ni siquiera
    alcanza el bloque pan en la sonda y el botón nunca se
    acciona en ningún tramo del retenido. Sin began intermedio
    afirmado fuera de los dos declarados (armado + pendiente).
  - SEGUIMIENTO B177 (commit `b6145a9`, tests-only): moved
    pendiente EN EL ORIGEN sobre un botón con pan armado
    (`TestIdleMovedBotonOrigenPanActivoB177`): complemento con
    botón de B158 (moved en origen sin botón: la sub-rama de tap
    NO desarma con moved pendiente por la condición de B158 y
    frena la guarda no-ended, con el pan armado intacto) y
    simétrico en origen de B174 (moved sobre botón con
    coords!=origen: la rama de consumo lo consumía). Secuencia
    real sin manipular latch/`panActivo`: (a) began@C0=(80,120)
    entregado directo sobre el scroll que ARMA el pan con origen
    C0 y cae ADEMÁS dentro del frame efectivo del botón leído
    POR OBSERVABLE (`HLE.Botones[0x5000]`: (20,100,120,44); C0
    dentro re-derivado de esos campos; `panScroll`/origen leídos
    del modelo tras el armado; adjunto de refresh del escenario
    B115: con coords==origen el moved no debe disparar el pull en
    ningún tramo); (b) evento ocupado abierto y
    touchesMoved@C0 encolado SIN entregar por `EnviarToque`
    moved con bucle ocupado, con coords IGUALES al origen exacto
    (x/y del ítem == `panX0/panY0` asertadas en pre-sonda; espejo
    sel==touchesMoved verificado); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Stubs
    declarados: Thumb `bx lr` `0x4770@0x7100` para el IMP moved
    de VistaPrueba (no ejercido: el drenado va por el bloque
    moved, que retorna antes del IMP, como en B158/B174) y ARM
    `bx lr` `@0x7000` para la acción del botón (ejercido solo en
    el cierre). MEDIDO en sonda (camino trazado con líneas de
    esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    moved) → BLOQUE PAN: rama de consumo NO corre porque
    coords==origen (su condición `x != panX0 || y != panY0`
    falso, `dyld.go:7599` en esta rama) → SUB-RAMA DE TAP: NO
    desarma con moved pendiente (condición de B158 en esta rama
    `dyld.go:7637`: solo desarma sin pendiente o con pendiente
    touchesEnded, verificada literal) → GUARDA NO-ENDED
    (`dyld.go:7665`: retorna `false` para todo sel !=
    touchesEnded antes de la cadena; el botón ni se alcanza).
    Observables asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre
    la base, refrescando false sostenido, offset intacto
    leído), botón NO accionado (Diag UIControl sin delta, sin
    marcas, `EventoActivo==false`), moved intacto en cola por
    sel/coords reasertadas con espejo a C0,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados
    contra bases. Log literal: `refrescando=false
    panActivo=true origen=(80,120) offsetY=0 arranques=0
    UIControl=0 activo=false cola=1 entregadosDelta=0
    eventosDelta=0`. Después drena por producción vía
    `Ejecutar` en terminada (AtenderFlujoEventos): el moved se
    entrega exactamente una vez por el bloque moved legítimo
    con el pan aún armado (`aplicarPan` con desplazamiento 0:
    no dispara, no desarma —`panActivo` sigue `true` leído tras
    el tramo—, retorna antes de incrementar e iniciar evento:
    Δ ambos == 0 en ese tramo, trazado con líneas de esta rama
    en el comentario del test) SIN accionar el botón nunca en
    ese tramo (los moved no corren el botón en la entrega real:
    solo corre para touchesEnded, verificado por lectura de
    `enviarToqueSelector`; conteo UIControl sigue 0 tras el
    drenado). El ended de cierre declarado a las mismas coords
    C0 (tap sin desplazamiento desde el origen aún armado) se
    entrega por producción y SÍ acciona el botón exactamente
    una vez, atribuida solo a ese tramo de cierre (declarado
    con exactitud: no es del retenido ni de la sonda;
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento` de
    la acción, Δ`ToquesEntregados`==0, Diag UIControl TOTAL
    == 1 solo por el cierre). Diag de arranques TOTAL == 0 en
    todo el escenario (sonda 0 + drenado moved 0 + cierre 0:
    ningún tramo disparó el pull), refrescando false sostenido,
    pan cerrado al final por el ended de cierre, cola vacía,
    sin marcas. La vía de cierre del evento de la acción al
    cierre fue `Ejecutar` en terminada terminándolo en 2 pasos
    (medido, sin cierre por arnés en este pin). Contraste
    obligatorio en una frase: B158 fijó este no-desarme sin
    botón de por medio; B174 fijó el moved sobre botón con
    coords!=origen consumido por la rama de consumo; aquí el
    moved en el origen ni consume ni desarma en la sonda, y el
    botón bajo las coords nunca se acciona en ningún tramo del
    retenido. Sin began/moved intermedio afirmado fuera de los
    declarados (armado + retenido).
  - SEGUIMIENTO B178 (commit `28b0ba8`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre un botón
    y pan armado (`TestIdleBeganBotonOrigenPanActivoB178`):
    complemento en origen de B176 (began sobre botón con
    coords!=origen: la guarda frenaba antes del bloque pan y el
    drenado rearme con origen en C1) y simétrico con botón de
    B157 (began en origen sin botón: la guarda frenaba y el
    drenado rearme con el mismo origen). Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(80,120) entregado
    directo sobre el scroll que ARMA el pan con origen C0 y cae
    ADEMÁS dentro del frame efectivo del botón leído POR
    OBSERVABLE (`HLE.Botones[0x5000]`: (20,100,120,44); C0 dentro
    re-derivado de esos campos; `panScroll`/origen leídos del
    modelo tras el armado); adjunto de refresh del escenario
    B115/B156 (con coords==origen la guarda no debe disparar el
    pull en ningún tramo: arranques==0 con adjunto es
    observable); (b) evento ocupado abierto y segundo
    touchesBegan@C0 encolado SIN entregar por
    `EnviarToqueInicio` con bucle ocupado, con coords IGUALES al
    origen exacto (x/y del ítem == `panX0/panY0` asertadas en
    pre-sonda; espejo sel==touchesBegan verificado); (c) cierre
    sin preservar ⇒ terminada con latch liberado B138 por camino
    real. Stub ARM `bx lr` `@0x7000` para la acción del botón
    declarado (termina su evento si `Ejecutar` lo alcanza en este
    fixture, como en B160/B175/B176: medido 2 pasos en el cierre
    de este pin). MEDIDO en sonda (guarda verificada por lectura,
    no supuesta — está tras B143 y ANTES del bloque pan en esta
    rama): guarda-latch pasa → guard B143 no sale (pendiente no
    bypass) → GUARDA SOLO-BEGAN (`dyld.go:7595` en esta rama: `if
    m.tocoPendiente && m.colaToqueSel ==
    "touchesBegan:withEvent:" { return false }`) retorna ANTES
    del bloque pan — el pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo tras la sonda
    (no solo `panActivo=true`), sin disparo (arranques sin delta
    sobre la base, refrescando false sostenido, offset intacto
    leído), botón NO accionado (Diag UIControl sin delta, sin
    marcas, `EventoActivo==false`), began intacto en cola por
    sel/coords reasertadas con espejo a C0, Δ sonda ==0/0 contra
    bases. Log literal: `refrescando=false panActivo=true
    origen=(80,120) offsetY=0 arranques=0 UIControl=0
    activo=false cola=1 entregadosDelta=0 eventosDelta=0`.
    Después drena por producción (`Ejecutar` en terminada,
    AtenderFlujoEventos): el began retenido se entrega
    exactamente una vez y REARMA el pan con el MISMO origen C0
    (`panX0/panY0`==(80,120) y `panScroll` leídos del modelo tras
    el tramo; la captura began en la entrega real resetea el pan
    anterior sin aplicar pan ni disparar, retorna antes de
    incrementar e iniciar evento: Δ ambos == 0 en ese tramo)
    SIN accionar el botón nunca en ese tramo (los began no
    corren el botón en la entrega real: solo corre para
    touchesEnded, verificado por lectura de
    `enviarToqueSelector` en esta rama; conteo UIControl sigue
    0 tras el drenado). El ended de cierre declarado a las
    mismas coords C0 (tap sin desplazamiento desde el origen
    rearmado) se entrega por producción y SÍ acciona el botón
    exactamente una vez, atribuida solo a ese tramo de cierre
    (declarado con exactitud: no es del retenido ni de la sonda;
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento` de
    la acción, Δ`ToquesEntregados`==0, Diag UIControl TOTAL
    == 1 solo por el cierre). Diag de arranques TOTAL == 0 en
    todo el escenario (sonda 0 + drenado began 0 + cierre 0:
    ningún tramo disparó el pull), refrescando false sostenido,
    pan cerrado al final por el ended de cierre, cola vacía,
    sin marcas. La vía de cierre del evento de la acción al
    cierre fue `Ejecutar` en terminada terminándolo en 2 pasos
    (medido, sin cierre por arnés en este pin). Contraste
    obligatorio en una frase: B157 fijó esta guarda sin botón
    de por medio (sonda sin consumo, rearme con el mismo origen
    al drenar); B176 fijó el began sobre botón con
    coords!=origen (guarda anterior al bloque pan, rearme en C1
    al drenar); aquí el began en el origen sobre botón ni
    siquiera alcanza el bloque pan en la sonda y el botón nunca
    se acciona en ningún tramo del retenido. Sin began
    intermedio afirmado fuera de los dos declarados (armado +
    retenido).
  - SEGUIMIENTO B179 (commit `4bafa14`, tests-only):
    PRECEDENCIA del bloque pan sobre la cadena idle con ended
    sobre TAB BAR y pan armado
    (`TestIdleEndedTabPanActivoB179`): segundo control
    consumidor de B173 (botón). Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(160,40) entregado directo
    sobre el scroll que ARMA el pan (`panActivo=true`, origen
    leído de `panX0/panY0`, `panScroll`==scroll del fixture;
    adjunto de refresh del escenario B115/B173: el disparo del
    pull en la sonda es la evidencia fuerte junto al offset);
    (b) evento ocupado abierto y touchesEnded@C1=(160,172)
    encolado SIN entregar por `EnviarToque` ended con bucle
    ocupado, DENTRO del hueco efectivo del segundo item de la
    tab bar añadida al fixture verificado POR OBSERVABLE
    (geometría/items leídos del modelo: frame
    `(0,150,320,44)`, índice de C1 re-derivado con
    `anchoHueco`/índice por x de esta rama == 1; item
    actualmente seleccionado capturado sin manipularlo) y con
    coords != origen (dy=132>60 desde C0, declarado: ejerce la
    rama de consumo con disparo de pullrefresh por el adjunto
    como evidencia fuerte); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: tab bar añadida al fixture B115 por escritura
    directa del modelo (vista UITabBar (0,150,320,44) con 3
    items; delegate `tabBar:didSelectItem:` registrado con stub
    ARM `bx lr` `@0x7200` no ejercido si la precedencia se
    cumple: el delegate nunca se inicia). Contraste obligatorio
    en una frase: B161 fijó este mismo ended-sobre-tab SIN pan
    consumido por la cadena (selección una vez vía
    `despacharTabBarUIKit` + extracción tras consumo); B173
    fijó la precedencia para el botón; aquí el único cambio de
    estado es `panActivo=true` con coords!=origen y el
    consumidor pasa a ser el bloque pan, anterior en la ruta a
    guarda solo-began/cadena/fallback, sin seleccionar nunca el
    tab. MEDIDO en sonda (precedencia trazada con líneas de
    esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    ended) → BLOQUE PAN rama de consumo con coords!=origen
    (`dyld.go:7599` en esta rama: `aplicarPan(x,y)`, `:7521`;
    dispara el pullrefresh una vez si dy>umbral con adjunto
    —dy=132>60 en el tope, Diag de arranques atribuido a la
    sonda sobre la base pre-sonda—; cierra el pan como ended
    consumido `panActivo=false`, `:7522`; extracción B138 del
    ended por sel+coords excluyendo bypass, `:7534-7536`;
    retorna `true` sin iniciar evento) — la cadena idle
    (tab/…) ni se alcanza. Observables asertados tras la sonda:
    pan cerrado por consumo, pull disparado exactamente una
    vez en la sonda (refrescando true por getter), offset del
    scroll leído del modelo (en el tope, dy descendente clampea
    a 0: no sube respecto al previo), tab NO seleccionada
    (selección==previa leída del modelo, Diag UITabBar sin
    delta, sin marcas, `EventoActivo==false`: el consumo no
    inicia evento en esta rama), ended extraído (cola sin el
    ítem; `tocoPendiente=false`, espejo apagado leídos del
    modelo), Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la
    sonda atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Log literal: `refrescando=true
    panActivo=false offsetY=0 arranques=1 UIControl=0 tabDiag=0
    activo=false cola=0 entregadosDelta=0 eventosDelta=0
    sel=0x6100`. Después drena/cierra SIN repetir: no queda
    nada en cola ni evento iniciado por la sonda (la rama de
    consumo no inicia ninguno en esta rama), así que el cierre
    es el bucle `Ejecutar` en terminada saliendo en 0 pasos sin
    afirmar drenado alguno sobre un evento inexistente; la
    selección del tab nunca cambia en todo el escenario
    (conteo estricto Diag de tab==0 y selección==previa de
    principio a fin porque el ítem ya fue extraído por la rama
    de consumo), Δ totales atribuidos por tramos (sonda ==
    todos los Δ; drenado == 0 porque no queda nada), cola
    vacía. Sin began intermedio afirmado fuera del began armado
    declarado.
  - SEGUIMIENTO B180 (commit `aa4feee`, tests-only):
    PRECEDENCIA del bloque pan con MOVED pendiente sobre TAB
    BAR y pan armado (`TestIdleMovedTabPanActivoB180`):
    simétrico con tab de B174 (moved sobre botón con pan: el
    bloque pan consumía las coords sin accionar el botón y la
    extracción por touchesEnded no encontraba candidato porque
    el pendiente es moved) y complemento de B179 (ended sobre
    tab con pan: consumido+extraído por el bloque pan sin
    seleccionar nunca). Secuencia real sin manipular latch/
    `panActivo`: (a) began@C0=(160,40) entregado directo que
    ARMA el pan (origen leído de `panX0/panY0`, `panScroll`
    leído; adjunto de refresh del escenario B115/B179: el
    disparo del pull en la sonda es la evidencia fuerte del
    consumo por bloque pan); (b) evento ocupado abierto y
    touchesMoved@C1=(160,172) encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, DENTRO del hueco
    efectivo del segundo item de la tab bar añadida al fixture
    verificado POR OBSERVABLE (geometría/items leídos del
    modelo: frame `(0,150,320,44)`, índice de C1 re-derivado con
    `anchoHueco`/índice por x de esta rama == 1; selección
    previa capturada sin manipularla) y con coords != origen
    (dy=132>60 desde C0, declarado); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: tab bar añadida al fixture B115 por escritura
    directa del modelo (vista UITabBar (0,150,320,44) con 3
    items; delegate `tabBar:didSelectItem:` registrado con stub
    ARM `bx lr` `@0x7200` no ejercido si la precedencia se
    cumple) + stub Thumb `bx lr` `0x4770@0x7100` para el IMP
    moved de VistaPrueba (termina el genérico del drenado si
    `Ejecutar` lo alcanza en este fixture, como en B174: medido
    3 pasos en el drenado). Contraste obligatorio en una frase:
    B179 fijó este mismo ended-sobre-tab con pan
    consumido+extraído por el bloque pan sin seleccionar nunca;
    B174 fijó el moved sobre botón con pan (consumo sin
    extracción, drenado genérico sin accionar); aquí el moved
    sobre tab ni se selecciona en la sonda ni al drenar, y el tab
    nunca cambia en ningún tramo del retenido. MEDIDO en sonda
    (precedencia trazada con líneas de esta rama): guarda-latch
    pasa → guard B143 no sale (pendiente no bypass) → guarda
    solo-began no aplica (sel moved) → BLOQUE PAN rama de consumo
    con coords!=origen (`dyld.go:7599` en esta rama:
    `aplicarPan(x,y)`, `:7521`; dispara el pullrefresh una vez
    si dy>umbral con adjunto —dy=132>60 en el tope, Diag de
    arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como gesto consumido `panActivo=false`,
    `:7522` —también para moved, como fijó B148—; extracción
    por sel touchesEnded+coords C1 excluyendo bypass NO
    encuentra candidato porque el pendiente es moved: el ítem
    queda intacto en cola, `tocoPendiente` recalculado a él;
    retorna `true` sin iniciar evento) — la cadena idle (tab/…)
    ni se alcanza. Observables asertados tras la sonda: pan
    cerrado por consumo, pull disparado exactamente una vez en
    la sonda (refrescando true por getter), offset del scroll
    leído del modelo (en el tope, dy descendente clampea a 0: no
    sube respecto al previo), tab NO seleccionada
    (selección==previa leída del modelo, Diag UITabBar sin
    delta, sin marcas, `EventoActivo==false`: el consumo no
    inicia evento en esta rama), moved intacto en cola por
    sel/coords reasertadas con espejo recalculado a él,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda
    atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Log literal: `refrescando=true
    panActivo=false offsetY=0 arranques=1 UIControl=0 tabDiag=0
    activo=false cola=1 entregadosDelta=0 eventosDelta=0
    sel=0x6100`. Después drena por producción vía `Ejecutar` en
    terminada (AtenderFlujoEventos): el moved se entrega
    exactamente una vez por la cadena genérica (el pan ya quedó
    cerrado por la sonda; endpoint con handler `dyld.go:5580`
    en esta rama, Δ`ToquesEntregados` del tramo == 1, stub Thumb
    declarado que termina su evento si `Ejecutar` lo alcanza
    —medido: 3 pasos, sin cierre por arnés en este pin—) SIN
    seleccionar el tab nunca (los moved no seleccionan tabs en
    la entrega real: el despachador de tab solo corre para
    touchesEnded, verificado por lectura de
    `enviarToqueSelector` en esta rama; conteo estricto Diag
    de tab==0 y selección==previa en todo el escenario),
    Δ`EventosBucle`==0 en el drenado, Diag de arranques TOTAL
    == 1 (solo la sonda por bloque pan), refrescando true
    sostenido, pan sigue cerrado, cola vacía. Sin began/moved
    intermedio afirmado fuera de los declarados (armado +
    retenido).
  - SEGUIMIENTO B181 (commit `fb850ca`, tests-only): guarda
    solo-began con began pendiente SOBRE TAB BAR y pan armado
    (`TestIdleBeganTabPanActivoB181`): complemento con tab de
    B176 (began sobre botón con pan: la guarda frenaba antes del
    bloque pan y el drenado rearme en C1 sin accionar nunca el
    retenido) y simétrico con began de B179/B180
    (ended/moved sobre tab con pan: el bloque pan consumía sin
    seleccionar nunca). Secuencia real sin manipular latch/
    `panActivo`: (a) began@C0=(160,40) entregado directo sobre el
    scroll que ARMA el pan (origen leído de `panX0/panY0`,
    `panScroll` leído; adjunto de refresh del escenario
    B115/B176: la sonda NO debe disparar el pull pese a
    dy>umbral y eso es observable); (b) evento ocupado abierto y
    segundo touchesBegan@C1=(160,172) encolado SIN entregar por
    `EnviarToqueInicio` con bucle ocupado, DENTRO del hueco
    efectivo del segundo item de la tab bar añadida al fixture
    verificado POR OBSERVABLE (geometría/items leídos del
    modelo: frame `(0,150,320,44)`, índice de C1 re-derivado con
    `anchoHueco`/índice por x de esta rama == 1; selección
    previa capturada sin manipularla) y con coords != origen
    (dy=132>60 desde C0, declarado); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: tab bar añadida al fixture B115 por escritura
    directa del modelo (vista UITabBar (0,150,320,44) con 3
    items; delegate `tabBar:didSelectItem:` registrado con stub
    ARM `bx lr` `@0x7200` no ejercido en sonda ni en el drenado
    del began: la captura began no inicia evento en ese tramo).
    MEDIDO en sonda (guarda verificada por lectura, no supuesta
    — está tras B143 y ANTES del bloque pan en esta rama):
    guarda-latch pasa → guard B143 no sale (pendiente no bypass)
    → GUARDA SOLO-BEGAN (`dyld.go:7595` en esta rama: `if
    m.tocoPendiente && m.colaToqueSel ==
    "touchesBegan:withEvent:" { return false }`) retorna ANTES
    del bloque pan — el pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo tras la sonda
    (no solo `panActivo=true`), sin disparo (arranques sin delta
    sobre la base, refrescando false sostenido pese a dy>umbral
    con adjunto, offset intacto leído), tab NO seleccionada
    (selección==previa leída del modelo, Diag UITabBar sin delta,
    sin marcas, `EventoActivo==false`), began intacto en cola por
    sel/coords reasertadas con espejo a C1, Δ sonda ==0/0 contra
    bases. Log literal: `refrescando=false panActivo=true
    origen=(160,40) offsetY=0 arranques=0 UIControl=0 tabDiag=0
    activo=false cola=1 entregadosDelta=0 eventosDelta=0
    sel=0x6100`. Después drena por producción (`Ejecutar` en
    terminada, AtenderFlujoEventos): el began retenido se
    entrega exactamente una vez y REARMA el pan con origen C1
    (`panX0/panY0`==(160,172) y `panScroll` leídos del modelo tras
    el tramo; la captura began en la entrega real resetea el pan
    anterior sin aplicar pan ni disparar, retorna antes de
    incrementar e iniciar evento: Δ ambos == 0 en ese tramo)
    SIN seleccionar el tab nunca en ese tramo (los began no
    seleccionan tabs en la entrega real: el despachador de tab
    solo corre para touchesEnded, verificado por lectura de
    `enviarToqueSelector` en esta rama; conteo Diag de tab sigue
    0 y selección==previa tras el drenado). El ended de cierre
    declarado a las mismas coords C1 (tap sin desplazamiento
    desde el origen rearmado) se entrega por producción y SÍ
    selecciona el tab exactamente una vez, atribuida solo a ese
    tramo de cierre (declarado con exactitud: no es del retenido
    ni de la sonda; Δ`EventosBucle`==1 en ese tramo por el
    `iniciarEvento4` del delegate, Δ`ToquesEntregados`==0, Diag
    UITabBar TOTAL == 1 solo por el cierre). Diag de arranques
    TOTAL == 0 en todo el escenario (sonda 0 + drenado began 0 +
    cierre 0: ningún tramo disparó el pull), refrescando false
    sostenido, pan cerrado al final por el ended de cierre, cola
    vacía, sin marcas. La vía de cierre del evento del delegate
    al cierre fue `Ejecutar` en terminada terminándolo en 2 pasos
    (medido, sin cierre por arnés en este pin). Contraste
    obligatorio en una frase: B176 fijó esta guarda con botón
    (coords!=origen: frena antes del bloque pan, rearme en C1 al
    drenar sin accionar nunca el retenido); B180 fijó el moved
    sobre tab con pan (bloque pan consume sin extraer, tab nunca
    seleccionada); aquí el began sobre tab ni siquiera alcanza
    el bloque pan en la sonda y el tab nunca se selecciona en
    ningún tramo del retenido, solo en el ended de cierre
    declarado. Sin began/moved intermedio afirmado fuera de los
    declarados (armado + retenido).
  - SEGUIMIENTO B182 (commit `9e7792c`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre un item de
    tab bar y pan armado (`TestIdleBeganTabOrigenPanActivoB182`):
    complemento en origen de B181 (began sobre tab con
    coords!=origen: la guarda frenaba antes del bloque pan y el
    drenado rearme en C1 sin seleccionar nunca el retenido) y
    simétrico con tab de B178 (began en el origen sobre botón:
    guarda anterior al bloque pan, rearme con el mismo origen al
    drenar sin accionar nunca el retenido). Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,172) entregado
    directo sobre el scroll que ARMA el pan con origen C0 y cae
    ADEMÁS dentro del hueco efectivo del segundo item de la tab
    bar añadida al fixture verificado POR OBSERVABLE (frame
    leído de `HLE.Vistas`: `(0,150,320,44)`; índice de C0
    re-derivado con `anchoHueco`/índice por x de esta rama == 1;
    selección previa capturada sin manipularla; el scroll del
    fixture B115 ocupa `(0,0,320,240)` y solapa la tab bar en
    `[150,194)`: C0 satisface a la vez scroll y tab por camino
    real, sin bloqueo de geometría —la captura began de scroll
    precede en `enviarToqueSelector` y arma el pan aquí como en
    B181, medido—; `panScroll`/origen leídos del modelo tras el
    armado; adjunto de refresh del escenario B115/B181: con
    coords==origen la guarda no debe disparar el pull en ningún
    tramo, arranques==0 con adjunto es observable); (b) evento
    ocupado abierto y segundo touchesBegan@C0 encolado SIN
    entregar por `EnviarToqueInicio` con bucle ocupado, con
    coords IGUALES al origen exacto (x/y del ítem ==
    `panX0/panY0` asertadas en pre-sonda; espejo
    sel==touchesBegan verificado); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: tab bar añadida al fixture B115 por escritura
    directa del modelo (vista UITabBar (0,150,320,44) con 3
    items; delegate `tabBar:didSelectItem:` registrado con stub
    ARM `bx lr` `@0x7200` no ejercido en sonda ni en el drenado
    del began: la captura began no inicia evento en ese tramo).
    MEDIDO en sonda (guarda verificada por lectura, no supuesta
    — está tras B143 y ANTES del bloque pan en esta rama):
    guarda-latch pasa → guard B143 no sale (pendiente no bypass)
    → GUARDA SOLO-BEGAN (`dyld.go:7595` en esta rama: `if
    m.tocoPendiente && m.colaToqueSel ==
    "touchesBegan:withEvent:" { return false }`) retorna ANTES
    del bloque pan — el pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo tras la sonda
    (no solo `panActivo=true`), sin disparo (arranques sin delta
    sobre la base, refrescando false sostenido, offset intacto
    leído), tab NO seleccionada (selección==previa leída del
    modelo, Diag UITabBar sin delta, sin marcas,
    `EventoActivo==false`), began intacto en cola por sel/coords
    reasertadas con espejo a C0, Δ sonda ==0/0 contra bases.
    Log literal: `refrescando=false panActivo=true
    origen=(160,172) offsetY=0 arranques=0 UIControl=0 tabDiag=0
    activo=false cola=1 entregadosDelta=0 eventosDelta=0
    sel=0x6100`. Después drena por producción (`Ejecutar` en
    terminada, AtenderFlujoEventos): el began retenido se entrega
    exactamente una vez y REARMA el pan con el MISMO origen C0
    (`panX0/panY0`==(160,172) y `panScroll` leídos del modelo tras
    el tramo; la captura began en la entrega real resetea el pan
    anterior sin aplicar pan ni disparar, retorna antes de
    incrementar e iniciar evento: Δ ambos == 0 en ese tramo)
    SIN seleccionar el tab nunca en ese tramo (los began no
    seleccionan tabs en la entrega real: el despachador de tab
    solo corre para touchesEnded, verificado por lectura de
    `enviarToqueSelector` en esta rama; conteo Diag de tab sigue
    0 y selección==previa tras el drenado). El ended de cierre
    declarado a las mismas coords C0 (tap sin desplazamiento
    desde el origen rearmado) se entrega por producción y SÍ
    selecciona el tab exactamente una vez, atribuida solo a ese
    tramo de cierre (declarado con exactitud: no es del retenido
    ni de la sonda; Δ`EventosBucle`==1 en ese tramo por el
    `iniciarEvento4` del delegate, Δ`ToquesEntregados`==0, Diag
    UITabBar TOTAL == 1 solo por el cierre). Diag de arranques
    TOTAL == 0 en todo el escenario (sonda 0 + drenado began 0 +
    cierre 0: ningún tramo disparó el pull), refrescando false
    sostenido, pan cerrado al final por el ended de cierre, cola
    vacía, sin marcas. La vía de cierre del evento del delegate
    al cierre fue `Ejecutar` en terminada terminándolo en 2 pasos
    (medido, sin cierre por arnés en este pin). Contraste
    obligatorio en una frase: B178 fijó esta guarda en el origen
    con botón (sonda sin consumo, rearme con el mismo origen al
    drenar sin accionar nunca el retenido); B181 fijó el began
    sobre tab con coords!=origen (guarda anterior al bloque pan,
    rearme en C1 al drenar sin seleccionar nunca el retenido);
    aquí el began en el origen sobre tab ni siquiera alcanza el
    bloque pan en la sonda y el tab nunca se selecciona en
    ningún tramo del retenido, solo en el ended de cierre
    declarado. Sin began intermedio afirmado fuera de los dos
    declarados (armado + retenido).
  - SEGUIMIENTO B183 (commit `d1c8cd0`, tests-only): ended
    pendiente EN EL ORIGEN sobre un item de tab bar con pan
    armado (`TestIdleEndedTabOrigenPanActivoB183`): complemento
    con tab de B175 (ended en el origen sobre botón: la sub-rama
    de tap desarmaba sin accionar en la sonda y el botón se
    accionaba una vez solo al drenar por la vía de envío) y
    simétrico en origen de B179 (ended sobre tab con
    coords!=origen: el bloque pan consumía+extraía sin
    seleccionar nunca). Secuencia real sin manipular latch/
    `panActivo`: (a) began@C0=(160,172) entregado directo sobre
    el scroll que ARMA el pan con origen C0 y cae ADEMÁS dentro
    del hueco efectivo del segundo item de la tab bar añadida
    al fixture verificado POR OBSERVABLE (geometría/items
    leídos del modelo: frame `(0,150,320,44)`, índice de C0
    re-derivado con `anchoHueco`/índice por x de esta rama == 1;
    selección previa capturada sin manipularla; el scroll del
    fixture B115 ocupa `(0,0,320,240)` y solapa la tab bar en
    `[150,194)`: C0 satisface a la vez scroll y tab por camino
    real, sin bloqueo de geometría —la captura began de scroll
    precede en `enviarToqueSelector` y arma el pan aquí como en
    B182, medido—; `panScroll`/origen leídos del modelo tras el
    armado; adjunto de refresh del escenario B115/B179: con
    coords==origen el tap no debe disparar el pull en ningún
    tramo); (b) evento ocupado abierto y touchesEnded@C0
    encolado SIN entregar por `EnviarToque` ended con bucle
    ocupado, con coords IGUALES al origen exacto (x/y del ítem
    == `panX0/panY0` asertadas en pre-sonda; espejo
    sel==touchesEnded verificado); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: tab bar añadida al fixture B115 por escritura
    directa del modelo (vista UITabBar (0,150,320,44) con 3
    items; delegate `tabBar:didSelectItem:` registrado con stub
    ARM `bx lr` `@0x7200` que termina su evento si `Ejecutar` lo
    alcanza en este fixture, como en B161/B182: medido 3 pasos
    en el drenado). MEDIDO en sonda (precedencia trazada con
    líneas de esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    ended) → BLOQUE PAN: rama de consumo NO corre porque
    coords==origen (su condición `x != panX0 || y != panY0`
    falso, `dyld.go:7599` en esta rama) → SUB-RAMA DE TAP:
    desarma el pan sin disparo (`panActivo=false`, sin pull:
    refrescando false sostenido, offset intacto) y, con
    pendiente touchesEnded, el retorno de B159 sale `true` SIN
    sintetizar el fallback ni caer a la cadena — el tab NO se
    selecciona en la sonda (selección==previa leída del modelo,
    Diag UITabBar sin delta, sin marcas, `EventoActivo==false`),
    ended intacto en cola por sel/coords reasertadas (la
    sub-rama de tap no extrae: la extracción vive solo en la
    rama de consumo), Δ sonda ==0/0 contra bases. Log literal:
    `refrescando=false panActivo=false offsetY=0 arranques=0
    UIControl=0 tabDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 sel=0x6100`. Después drena
    por producción (`Ejecutar` en terminada, AtenderFlujoEventos):
    el ended retenido se entrega exactamente una vez y el tab SÍ
    se selecciona exactamente una vez EN TOTAL por la vía de
    envío real (despachador de tab para touchesEnded en
    `enviarToqueSelector`: selección una vez —conteo estricto
    Diag UITabBar==1 y selección==destino leída del modelo en
    todo el escenario, atribuida solo al drenado—,
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento4` del
    delegate, Δ`ToquesEntregados`==0 por retorno previo a los
    contadores, totales: `EventosBucle`==1 solo drenado,
    `ToquesEntregados`==0), sin que la sonda hubiera seleccionado
    nada; Diag de arranques TOTAL == 0 (ningún tramo disparó el
    pull), refrescando false sostenido, pan sigue cerrado por
    el desarme de la sub-rama, cola vacía. La vía de cierre del
    evento del delegate al drenar fue `Ejecutar` en terminada
    terminándolo en 3 pasos (medido, sin cierre por arnés en
    este pin). Contraste obligatorio en una frase: B159a fijó
    el desarme sin botón de por medio (drenado genérico sin
    acción); B175 lo combinó con botón accionado solo al
    drenar por envío; B179 fijó el ended sobre tab con
    coords!=origen consumido+extraído por el bloque pan sin
    seleccionar nunca;
    aquí el mismo ended retenido en el origen SÍ selecciona el
    tab una vez al drenar por la vía de envío, y en la sonda ni
    desarma-consumo ni selecciona. Sin began/moved intermedio
    afirmado fuera de los declarados (armado + retenido).
  - SEGUIMIENTO B184 (commit `c94de2e`, tests-only): moved
    pendiente EN EL ORIGEN sobre un item de tab bar con pan
    armado (`TestIdleMovedTabOrigenPanActivoB184`): complemento
    con tab de B177 (moved en el origen sobre botón: ni consume
    ni desarma en la sonda —la sub-rama de tap no desarma con
    moved por la condición de B158— y frena la guarda no-ended,
    con drenado por bloque moved sin accionar nunca el retenido)
    y simétrico en origen de B180 (moved sobre tab con
    coords!=origen: el bloque pan consumía sin extraer, tab nunca
    seleccionada). Secuencia real sin manipular latch/
    `panActivo`: (a) began@C0=(160,172) entregado directo sobre
    el scroll que ARMA el pan con origen C0 y cae ADEMÁS dentro
    del hueco efectivo del segundo item de la tab bar añadida al
    fixture verificado POR OBSERVABLE (geometría/items leídos
    del modelo: frame `(0,150,320,44)`, índice de C0 re-derivado
    con `anchoHueco`/índice por x de esta rama == 1; selección
    previa capturada sin manipularla; el scroll del fixture B115
    ocupa `(0,0,320,240)` y solapa la tab bar en `[150,194)`: C0
    satisface a la vez scroll y tab por camino real, sin bloqueo
    de geometría —la captura began de scroll precede en
    `enviarToqueSelector` y arma el pan aquí como en B182/B183,
    medido—; `panScroll`/origen leídos del modelo tras el armado;
    adjunto de refresh del escenario B115: con coords==origen el
    moved no debe disparar el pull en ningún tramo); (b) evento
    ocupado abierto y touchesMoved@C0 encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, con coords IGUALES al
    origen exacto (x/y del ítem == `panX0/panY0` asertadas en
    pre-sonda; espejo sel==touchesMoved verificado); (c) cierre
    sin preservar ⇒ terminada con latch liberado B138 por camino
    real. Stubs declarados: Thumb `bx lr` `0x4770@0x7100` para el
    IMP moved de VistaPrueba (no ejercido: el drenado va por el
    bloque moved, que retorna antes del IMP, como en B158/B177) y
    ARM `bx lr` `@0x7200` para la acción del delegate (ejercido
    solo en el cierre). MEDIDO en sonda (camino trazado con
    líneas de esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    moved) → BLOQUE PAN: rama de consumo NO corre porque
    coords==origen (su condición `x != panX0 || y != panY0`
    falso, `dyld.go:7599` en esta rama) → SUB-RAMA DE TAP: NO
    desarma con moved pendiente (condición de B158 en esta rama
    `dyld.go:7637`: solo desarma sin pendiente o con pendiente
    touchesEnded, verificada literal) → GUARDA NO-ENDED
    (`dyld.go:7665`: retorna `false` para todo sel !=
    touchesEnded antes de la cadena; el tab ni se alcanza).
    Observables asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido, offset intacto leído),
    tab NO seleccionada (selección==previa leída del modelo,
    Diag UITabBar sin delta, sin marcas, `EventoActivo==false`),
    moved intacto en cola por sel/coords reasertadas con espejo a
    C0, Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados
    contra bases. Log literal: `refrescando=false
    panActivo=true origen=(160,172) offsetY=0 arranques=0
    UIControl=0 tabDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 sel=0x6100`. Después drena
    por producción vía `Ejecutar` en terminada
    (AtenderFlujoEventos): el moved se entrega exactamente una
    vez por el bloque moved legítimo con el pan aún armado
    (`aplicarPan` con desplazamiento 0: no dispara, no desarma
    —`panActivo` sigue `true` leído tras el tramo—, retorna
    antes de incrementar e iniciar evento: Δ ambos == 0 en ese
    tramo, trazado con líneas de esta rama en el comentario del
    test) SIN seleccionar el tab nunca en ese tramo (los moved
    no seleccionan tabs en la entrega real: el despachador de tab
    solo corre para touchesEnded, verificado por lectura de
    `enviarToqueSelector` en esta rama; conteo Diag de tab sigue
    0 y selección==previa tras el drenado). El ended de cierre
    declarado a las mismas coords C0 (tap sin desplazamiento
    desde el origen aún armado) se entrega por producción y SÍ
    selecciona el tab exactamente una vez, atribuida solo a ese
    tramo de cierre (declarado con exactitud: no es del retenido
    ni de la sonda; Δ`EventosBucle`==1 en ese tramo por el
    `iniciarEvento4` del delegate, Δ`ToquesEntregados`==0, Diag
    UITabBar TOTAL == 1 solo por el cierre). Diag de arranques
    TOTAL == 0 en todo el escenario (sonda 0 + drenado moved 0 +
    cierre 0: ningún tramo disparó el pull), refrescando false
    sostenido, pan cerrado al final por el ended de cierre, cola
    vacía, sin marcas. La vía de cierre del evento del delegate
    al cierre fue `Ejecutar` en terminada terminándolo en 2 pasos
    (medido, sin cierre por arnés en este pin). Contraste
    obligatorio en una frase: B177 fijó este no-desarme con
    botón (moved en el origen sobre botón: ni consume ni desarma
    en la sonda, drenado por bloque moved sin accionar nunca el
    retenido); B180 fijó el moved sobre tab con coords!=origen
    (bloque pan consume sin extraer, tab nunca seleccionada);
    aquí el moved en el origen sobre tab ni consume ni desarma en
    la sonda, y el tab nunca se selecciona en ningún tramo del
    retenido. Sin began/moved intermedio afirmado fuera de los
    declarados (armado + retenido).
  - SEGUIMIENTO B185 (commit `7d7d45e`, tests-only): precedencia
    del bloque pan sobre el ÚLTIMO eslabón consumidor de la
    cadena idle `||` —`despacharSwitchUIKit`, tras alerta— con
    ended pendiente sobre un UISwitch y pan armado
    (`TestIdleEndedSwitchPanActivoB185`): complemento con switch
    de B173 (botón) y B179 (tab). Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(160,40) entregado directo
    sobre el scroll que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído; adjunto de refresh del
    escenario B115/B173/B179: el disparo del pull en la sonda es
    la evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesEnded@C1=(70,165) encolado SIN entregar por
    `EnviarToque` ended con bucle ocupado, DENTRO del frame
    efectivo del switch añadido al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: switch
    `(20,150,102,30)`, C1 dentro re-derivado de esos campos;
    estado On PREVIO capturado sin manipularlo: `false`) y con
    coords != origen (dy=125>60 desde C0, declarado: ejerce la
    rama de consumo con disparo de pullrefresh por el adjunto
    como evidencia fuerte); (c) cierre sin preservar ⇒ terminada
    con latch liberado B138 por camino real. Fixture declarado:
    switch añadido al fixture B115 por escritura directa del
    modelo (vista UISwitch (20,150,102,30) con target/acción
    registrados y stub ARM `bx lr` `@0x7600` no ejercido si la
    precedencia se cumple: el switch ni se alcanza en la sonda
    ni al drenar —el ítem ya extraído—). Contraste obligatorio
    en una frase: B173 fijó esta precedencia para el botón y
    B179 para la tab (bloque pan consume+extrae sin
    accionar/seleccionar nunca); B162 fijó el switch SIN pan
    consumido por la cadena (toggle una vez + extracción tras
    consumo); aquí el único cambio de estado es
    `panActivo=true` con coords!=origen y el consumidor pasa a
    ser el bloque pan, anterior en la ruta a guarda
    solo-began/cadena/fallback, sin togglear nunca el switch.
    MEDIDO en sonda (precedencia trazada con líneas de esta
    rama): guarda-latch pasa → guard B143 no sale (pendiente no
    bypass) → guarda solo-began no aplica (sel ended) →
    BLOQUE PAN rama de consumo con coords!=origen
    (`dyld.go:7599` en esta rama: `aplicarPan(x,y)`, `:7521`;
    dispara el pullrefresh una vez si dy>umbral con adjunto
    —dy=125>60 en el tope, Diag de arranques atribuido a la
    sonda sobre la base pre-sonda—; cierra el pan como ended
    consumido `panActivo=false`, `:7522`; extracción B138 del
    ended por sel+coords excluyendo bypass, `:7534-7536`;
    retorna `true` sin iniciar evento) — la cadena idle
    (switch/…) ni se alcanza. Observables asertados tras la
    sonda: pan cerrado por consumo, pull disparado exactamente
    una vez en la sonda (refrescando true por getter), offset
    del scroll leído del modelo (en el tope, dy descendente
    clampea a 0: no sube respecto al previo), switch NO
    toggled (`SwitchOn`==previo leído del modelo, Diag UISwitch
    sin delta, sin marcas, `EventoActivo==false`: el consumo no
    inicia evento en esta rama), ended extraído (cola sin el
    ítem; `tocoPendiente=false`, espejo apagado leídos del
    modelo), Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la
    sonda atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Log literal: `refrescando=true
    panActivo=false offsetY=0 arranques=1 UIControl=0
    switchDiag=0 activo=false cola=0 entregadosDelta=0
    eventosDelta=0 on=false`. Después drena/cierra SIN repetir:
    no queda nada en cola ni evento iniciado por la sonda (la
    rama de consumo no inicia ninguno en esta rama), así que el
    cierre es el bucle `Ejecutar` en terminada saliendo en 0 pasos
    sin afirmar drenado alguno sobre un evento inexistente; el
    switch nunca cambia en todo el escenario (conteo estricto
    `SwitchOn`==previo y Diag UISwitch==0 de principio a fin
    porque el ítem ya fue extraído por la rama de consumo),
    Δ totales atribuidos por tramos (sonda == todos los Δ;
    drenado == 0 porque no queda nada), cola vacía. Sin
    began/moved intermedio afirmado fuera del began armado
    declarado.
  - SEGUIMIENTO B186 (commit `6b061a8`, tests-only): ended
    pendiente EN EL ORIGEN sobre un UISwitch con pan armado
    (`TestIdleEndedSwitchOrigenPanActivoB186`): complemento en
    origen de B185 (ended sobre switch con coords!=origen: el
    bloque pan consumía+extraía sin togglear nunca) y simétrico
    con switch de B175 (ended en el origen sobre botón: la
    sub-rama de tap desarmaba sin accionar en la sonda y el botón
    se accionaba exactamente una vez solo al drenar por la vía de
    envío). Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(70,165) entregado directo sobre el scroll que
    ARMA el pan con origen C0 y cae ADEMÁS dentro del frame
    efectivo del switch añadido al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: switch
    `(20,150,102,30)`, hijo de la ventana dentro del scroll
    `(0,0,320,240)` del fixture B115 —solape `[150,180)` en Y—:
    C0 satisface a la vez scroll y switch por camino real, sin
    bloqueo de geometría —la captura began de scroll precede en
    `enviarToqueSelector` y arma el pan aquí como en
    B182/B183/B185, medido—; estado On PREVIO capturado del
    modelo sin manipularlo: `false`; `panScroll`/origen leídos
    del modelo tras el armado; adjunto de refresh del escenario
    B115/B185: con coords==origen el tap no debe disparar el
    pull en ningún tramo); (b) evento ocupado abierto y
    touchesEnded@C0 encolado SIN entregar por `EnviarToque`
    ended con bucle ocupado, con coords IGUALES al origen exacto
    (x/y del ítem == `panX0/panY0` asertadas en pre-sonda;
    espejo sel==touchesEnded verificado); (c) cierre sin
    preservar ⇒ terminada con latch liberado B138 por camino
    real. Fixture declarado: switch añadido al fixture B115 por
    escritura directa del modelo (vista UISwitch
    `(20,150,102,30)` con target/acción registrados y stub ARM
    `bx lr` `@0x7600` que termina su evento si `Ejecutar` lo
    alcanza en este fixture, como en B162: el drenado ejerció la
    acción exactamente una vez —medido—). MEDIDO en sonda
    (precedencia trazada con líneas de esta rama): guarda-latch
    pasa → guard B143 no sale (pendiente no bypass) → guarda
    solo-began no aplica (sel ended) → BLOQUE PAN: rama de
    consumo NO corre porque coords==origen (su condición
    `x != panX0 || y != panY0` falso, `dyld.go:7599` en esta
    rama) → SUB-RAMA DE TAP: desarma el pan sin disparo
    (`panActivo=false`, sin pull: refrescando false sostenido,
    offset intacto leído) y, con pendiente touchesEnded, el
    retorno de B159 sale `true` SIN sintetizar el fallback ni
    caer a la cadena — el switch NO se togglea en la sonda
    (`SwitchOn`==previo leído del modelo, Diag UISwitch sin
    delta, sin marcas, `EventoActivo==false`), ended intacto en
    cola por sel/coords reasertadas (la sub-rama de tap no
    extrae: la extracción vive solo en la rama de consumo),
    Δ sonda ==0/0 contra bases. Log literal:
    `refrescando=false panActivo=false offsetY=0 arranques=0
    UIControl=0 switchDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 on=false`. Después drena
    por producción vía `Ejecutar` en terminada
    (AtenderFlujoEventos): el ended retenido se entrega
    exactamente una vez y el switch SÍ se togglea exactamente
    una vez EN TOTAL por la vía de envío real (despachador de
    switch para touchesEnded en `enviarToqueSelector`,
    `dyld.go:5560` en esta rama: `SwitchOn` invertido exactamente
    una vez respecto al previo y Diag UISwitch==1 en todo el
    escenario, atribuidos solo al drenado,
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento` de la
    acción, Δ`ToquesEntregados`==0 por retorno previo a los
    contadores, totales: `EventosBucle`==1 solo drenado,
    `ToquesEntregados`==0), sin que la sonda hubiera toggled
    nada; Diag de arranques TOTAL == 0 (sonda 0 + drenado 0:
    ningún tramo disparó el pull), refrescando false sostenido,
    pan sigue cerrado por el desarme de la sub-rama, cola
    vacía. La vía de cierre del evento de la acción al drenar
    fue `Ejecutar` en terminada terminándolo en exactamente
    3 pasos ASERTADOS en el test (Fatal explícito si
    `pasos != 3`, conteo asertado y no solo logueado, lección de
    B185 en destino; medido, sin cierre por arnés en este pin).
    Contraste obligatorio en una frase: B175 fijó este desarme
    en el origen con botón (sonda sin accionar, acción única
    solo al drenar por envío); B185 fijó el ended sobre switch
    con coords!=origen consumido+extraído por el bloque pan sin
    togglear nunca; aquí el mismo ended retenido en el origen SÍ
    togglea el switch una vez al drenar por la vía de envío, y
    en la sonda ni desarma-consumo ni togglea. Sin began/moved
    intermedio afirmado fuera de los declarados (armado +
    retenido).
  - SEGUIMIENTO B187 (commit `37e3741`, tests-only): precedencia
    del bloque pan con moved pendiente sobre un UISwitch y pan
    armado, coords != origen
    (`TestIdleMovedSwitchPanActivoB187`): complemento con switch
    de B174 (moved sobre botón con pan: el bloque pan consumía
    las coords sin accionar el botón y la extracción por
    touchesEnded no encontraba candidato porque el pendiente es
    moved) y simétrico con moved de B185 (ended sobre switch con
    pan: el bloque pan consumía+extraía sin togglear nunca).
    Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(160,40) entregado directo sobre el scroll que
    ARMA el pan (origen leído de `panX0/panY0`, `panScroll` leído;
    adjunto de refresh del escenario B115/B174/B185: el disparo
    del pull en la sonda es la evidencia fuerte junto al offset);
    (b) evento ocupado abierto y touchesMoved@C1=(70,165)
    encolado SIN entregar por `EnviarToque` moved con bucle
    ocupado, DENTRO del frame efectivo del switch añadido al
    fixture verificado POR OBSERVABLE (geometría leída del
    modelo: switch `(20,150,102,30)`, C1 dentro re-derivado de
    esos campos; estado On PREVIO capturado sin manipularlo:
    `false`) y con coords != origen (dy=125>60 desde C0,
    declarado: ejerce la rama de consumo con disparo de
    pullrefresh por el adjunto); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: switch añadido al fixture B115 por escritura
    directa del modelo (vista UISwitch (20,150,102,30) con
    target/acción registrados y stub ARM `bx lr` `@0x7600` no
    ejercido: el switch ni se alcanza en la sonda ni al drenar)
    + stub Thumb `bx lr` `0x4770@0x7100` para el IMP moved de
    VistaPrueba (ejercido al drenar por la cadena genérica con
    handler, como en B174/B180). MEDIDO en sonda (precedencia
    trazada con líneas de esta rama): guarda-latch pasa → guard
    B143 no sale (pendiente no bypass) → guarda solo-began no
    aplica (sel moved) → BLOQUE PAN rama de consumo con
    coords!=origen (`dyld.go:7520` en esta rama: `aplicarPan(x,y)`
    `:7521`; dispara el pullrefresh una vez si dy>umbral con
    adjunto —dy=125>60 en el tope, Diag de arranques atribuido a
    la sonda sobre la base pre-sonda—; cierra el pan como gesto
    consumido también para moved —`panActivo=false`
    incondicional en la rama, `:7522`—; extracción por
    touchesEnded+C1 excluyendo bypass NO encuentra candidato
    porque el pendiente es moved (`:7534`: el ítem moved queda
    intacto en cola, `tocoPendiente` recalculado a él `:7543-7545`);
    retorna `true` sin iniciar evento — la cadena idle
    (switch/…) ni se alcanza). Log literal:
    `refrescando=true panActivo=false offsetY=0 arranques=1
    UIControl=0 switchDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 on=false`. Observables
    asertados tras la sonda: pan cerrado por consumo, pull
    disparado exactamente una vez (refrescando true por getter),
    offset leído del modelo (en el tope, dy descendente clampea
    a 0: no sube respecto al previo), switch NO toggled
    (`SwitchOn`==previo leído del modelo, Diag UISwitch sin
    delta, sin marcas, `EventoActivo==false`: el consumo no
    inicia evento en esta rama), moved intacto en cola por
    sel/coords reasertadas con espejo recalculado a él,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda
    atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Después drena por producción
    (`Ejecutar` en terminada, AtenderFlujoEventos): el moved se
    entrega exactamente una vez por la cadena genérica con el
    pan ya cerrado por la sonda —endpoint de
    `enviarToqueSelector` con handler (`dyld.go:5577-5580`:
    inicia el evento del IMP e incrementa `ToquesEntregados`
    sin sumar `EventosBucle` en este tramo, Δ`ToquesEntregados`
    drenado==1 y Δ`EventosBucle` drenado==0 medidos) SIN
    togglear el switch nunca (los moved no togglean switches en
    la entrega real: el despachador de switch solo corre para
    touchesEnded, `dyld.go:5560`; conteo estricto
    `SwitchOn`==previo y Diag UISwitch==0 en todo el escenario;
    Δ totales por tramos: sonda 0/0 + drenado 1/0), cola vacía,
    pan sigue cerrado (sin began intermedio), refrescando true
    sostenido desde la sonda. La vía de cierre del evento
    genérico al drenar fue `Ejecutar` en terminada terminándolo
    en exactamente 3 pasos ASERTADOS en el test (Fatal explícito
    si `pasos != 3`, conteo asertado y no solo logueado; medido,
    sin cierre por arnés en este pin). Contraste obligatorio en
    una frase: B174 fijó el moved sobre BOTÓN con pan (consumo
    sin extracción, drenado genérico sin accionar); B185 fijó
    el ended sobre switch con pan consumido+extraído sin
    togglear nunca; aquí el moved sobre switch ni se togglea en
    la sonda ni al drenar, y el switch nunca cambia en ningún
    tramo del retenido. Sin began/moved intermedio afirmado
    fuera de los declarados (armado + retenido).
  - SEGUIMIENTO B188 (commit `04ece58`, tests-only): moved
    pendiente EN EL ORIGEN sobre un UISwitch con pan armado
    (`TestIdleMovedSwitchOrigenPanActivoB188`): complemento en
    origen de B187 (moved sobre switch con coords!=origen: el
    bloque pan consumía sin extraer el moved, switch nunca
    toggled) y simétrico con switch de B177 (moved en el origen
    sobre botón: ni consume ni desarma en la sonda —la sub-rama
    de tap no desarma con moved por la condición de B158— y frena
    la guarda no-ended, con drenado por bloque moved sin accionar
    nunca el retenido). Verificación previa del encargo: el
    texto recibido describe exactamente este escenario
    (moved@C0==origen, sin pull en ningún tramo) y coincide con
    el código de esta rama; sin discrepancia. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(70,165) entregado
    directo sobre el scroll que ARMA el pan con origen C0 y cae
    ADEMÁS dentro del frame efectivo del switch añadido al
    fixture verificado POR OBSERVABLE (geometría leída del
    modelo: switch `(20,150,102,30)`, hijo de la ventana dentro
    del scroll `(0,0,320,240)` del fixture B115 —solape
    `[150,180)` en Y—: C0 satisface a la vez scroll y switch por
    camino real, sin bloqueo de geometría —la captura began de
    scroll precede en `enviarToqueSelector` y arma el pan aquí
    como en B182/B183/B186, medido—; estado On PREVIO capturado
    del modelo sin manipularlo: `false`; `panScroll`/origen
    leídos del modelo tras el armado; adjunto de refresh del
    escenario B115/B187: con coords==origen el moved no debe
    disparar el pull en ningún tramo); (b) evento ocupado abierto
    y touchesMoved@C0 encolado SIN entregar por `EnviarToque`
    moved con bucle ocupado, con coords IGUALES al origen exacto
    (x/y del ítem == `panX0/panY0` asertadas en pre-sonda;
    espejo sel==touchesMoved verificado); (c) cierre sin
    preservar ⇒ terminada con latch liberado B138 por camino
    real. Stubs declarados: Thumb `bx lr` `0x4770@0x7100` para el
    IMP moved de VistaPrueba (no ejercido: el drenado va por el
    bloque moved, que retorna antes del IMP, como en B158/B177) y
    ARM `bx lr` `@0x7600` para la acción del switch (ejercido solo
    en el cierre). MEDIDO en sonda (camino trazado con líneas de
    esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    moved) → BLOQUE PAN: rama de consumo NO corre porque
    coords==origen (su condición `x != panX0 || y != panY0`
    falso, `dyld.go:7599` en esta rama) → SUB-RAMA DE TAP: NO
    desarma con moved pendiente (condición de B158 en esta rama
    `dyld.go:7637`: solo desarma sin pendiente o con pendiente
    touchesEnded, verificada literal) → GUARDA NO-ENDED
    (`dyld.go:7665`: retorna `false` para todo sel !=
    touchesEnded antes de la cadena; el switch ni se alcanza).
    Observables asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido, offset intacto leído),
    switch NO toggled (`SwitchOn`==previo leído del modelo, Diag
    UISwitch sin delta, sin marcas, `EventoActivo==false`),
    moved intacto en cola por sel/coords reasertadas con espejo a
    C0, Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados
    contra bases. Log literal: `refrescando=false
    panActivo=true origen=(70,165) offsetY=0 arranques=0
    UIControl=0 switchDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 on=false`. Después drena
    por producción vía `Ejecutar` en terminada
    (AtenderFlujoEventos): el moved se entrega exactamente una
    vez por el bloque moved legítimo con el pan aún armado
    (`aplicarPan` con desplazamiento 0: no dispara, no desarma
    —`panActivo` sigue `true` leído tras el tramo—, retorna
    antes de incrementar e iniciar evento: Δ ambos == 0 en ese
    tramo, trazado con líneas de esta rama en el comentario del
    test) SIN togglear el switch nunca en ese tramo (los moved
    no togglean switches en la entrega real: el despachador de
    switch solo corre para touchesEnded, verificado por lectura
    de `enviarToqueSelector` en esta rama —`dyld.go:5560`—;
    conteo estricto `SwitchOn`==previo y Diag UISwitch==0 tras
    el drenado). El ended de cierre declarado a las mismas coords
    C0 (tap sin desplazamiento desde el origen aún armado) se
    entrega por producción y SÍ togglea el switch exactamente
    una vez, atribuida solo a ese tramo de cierre (declarado con
    exactitud: no es del retenido ni de la sonda;
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento` de la
    acción, Δ`ToquesEntregados`==0, Diag UISwitch TOTAL == 1 solo
    por el cierre). Diag de arranques TOTAL == 0 en todo el
    escenario (sonda 0 + drenado moved 0 + cierre 0: ningún tramo
    disparó el pull), refrescando false sostenido, pan cerrado
    al final por el ended de cierre, cola vacía, sin marcas. La
    vía de cierre del evento de la acción al cierre fue
    `Ejecutar` en terminada terminándolo en exactamente 2 pasos
    ASERTADOS en el test (Fatal explícito si `pasos != 2`,
    conteo asertado y no solo logueado; medido, sin cierre por
    arnés en este pin). Contraste obligatorio en una frase: B177
    fijó este no-desarme con botón (moved en el origen sobre
    botón: ni consume ni desarma en la sonda, drenado por bloque
    moved sin accionar nunca el retenido); B187 fijó el moved
    sobre switch con coords!=origen (bloque pan consume sin
    extraer, switch nunca toggled); aquí el moved en el origen
    sobre switch ni consume ni desarma en la sonda, y el switch
    nunca se togglea en ningún tramo del retenido, solo en el
    ended de cierre declarado. Sin began/moved intermedio
    afirmado fuera de los declarados (armado + retenido).
  - SEGUIMIENTO B189 (commit `3d7dbad`, tests-only): guarda
    solo-began con began pendiente sobre un UISwitch y pan
    armado, coords != origen
    (`TestIdleBeganSwitchPanActivoB189`): complemento con switch
    de B176 (began sobre botón con pan: la guarda frenaba antes
    del bloque pan y el drenado rearme en C1 sin accionar nunca
    el retenido) y simétrico con began de B185/B187 (ended/moved
    sobre switch con pan: el bloque pan consumía sin togglear
    nunca). Verificación previa del encargo: el texto recibido
    describe exactamente este escenario (began sobre switch con
    coords!=origen, pan armado, guarda solo-began actuando en la
    sonda) y coincide con la lectura de esta rama; sin
    discrepancia. Secuencia real sin manipular latch/
    `panActivo`: (a) began@C0=(160,40) entregado directo sobre el
    scroll que ARMA el pan (origen leído de `panX0/panY0`,
    `panScroll` leído; adjunto de refresh del escenario B115: con
    dy>umbral la sonda NO debe disparar el pull —arranques==0 con
    adjunto es observable y refuerza que la guarda frena antes
    del bloque pan—); (b) evento ocupado abierto y segundo
    touchesBegan@C1=(70,165) encolado SIN entregar por
    `EnviarToque` began con bucle ocupado, DENTRO del frame
    efectivo del switch añadido al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: switch
    `(20,150,102,30)`, C1 dentro re-derivado de esos campos;
    estado On PREVIO capturado sin manipularlo: `false`) y con
    coords != origen (dy=125>60 desde C0, declarado); (c) cierre
    sin preservar ⇒ terminada con latch liberado B138 por camino
    real. Fixture declarado: switch añadido al fixture B115 por
    escritura directa del modelo (vista UISwitch (20,150,102,30)
    con target/acción registrados y stub ARM `bx lr` `@0x7600`
    no ejercido en sonda ni en el drenado del began —la captura
    began retorna antes del IMP del switch, como en B176—;
    ejercido solo en el cierre). MEDIDO en sonda (guarda trazada
    anterior al bloque pan por lectura de esta rama: guard B143
    `dyld.go:7497-7508`, guarda solo-began `dyld.go:7595-7597`,
    bloque pan desde `dyld.go:7519`): guarda-latch pasa → guard
    B143 no sale (pendiente no bypass) → GUARDA SOLO-BEGAN
    retorna `false` ANTES del bloque pan. Observables asertados
    tras la sonda: pan SIGUE ARMADO con `panX0/panY0`==C0
    intactos leídos del modelo (no solo `panActivo=true`), sin
    disparo (arranques sin delta sobre la base, refrescando
    false sostenido pese a dy>umbral con adjunto, offset intacto
    leído), switch NO toggled (`SwitchOn`==previo leído del
    modelo, Diag UISwitch sin delta, sin marcas,
    `EventoActivo==false`), began intacto en cola por sel/coords
    reasertadas con espejo a C1, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 asertados contra bases. Log literal:
    `refrescando=false panActivo=true origen=(160,40) offsetY=0
    arranques=0 UIControl=0 switchDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 on=false`. Después drena
    por producción vía `Ejecutar` en terminada: el began retenido
    se entrega exactamente una vez y REARMA el pan con origen C1
    (`panX0/panY0`==C1 y `panScroll` leídos del modelo tras el
    tramo; la captura began en la entrega real resetea el pan
    anterior sin aplicar pan ni disparar, retorna antes de
    incrementar e iniciar evento: Δ ambos == 0 en ese tramo,
    trazado con líneas de esta rama en el comentario del test)
    SIN togglear el switch nunca en ese tramo (los began no
    togglean switches en la entrega real: el despachador de
    switch solo corre para touchesEnded, verificado por lectura
    de `enviarToqueSelector` en esta rama —`dyld.go:5560`—;
    conteo Diag de switch sigue 0 y `SwitchOn`==previo tras el
    drenado). El ended de cierre declarado a las mismas coords
    C1 (tap sin desplazamiento desde el origen rearmado) se
    entrega por producción y SÍ togglea el switch exactamente
    una vez, atribuida solo a ese tramo de cierre (declarado con
    exactitud: no es del retenido ni de la sonda;
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento` de la
    acción, Δ`ToquesEntregados`==0, Diag UISwitch TOTAL == 1 solo
    por el cierre). Diag de arranques TOTAL == 0 en todo el
    escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo
    disparó el pull), refrescando false sostenido, pan cerrado
    al final por el ended de cierre, cola vacía, sin marcas. La
    vía de cierre del evento de la acción al cierre fue
    `Ejecutar` en terminada terminándolo en exactamente 2 pasos
    ASERTADOS en el test (Fatal explícito si `pasos != 2`,
    conteo asertado y no solo logueado; medido, sin cierre por
    arnés en este pin). Contraste obligatorio en una frase: B176
    fijó esta guarda con botón (coords!=origen: frena antes del
    bloque pan, rearme en C1 al drenar sin accionar nunca el
    retenido); B187 fijó el moved sobre switch con pan (bloque
    pan consume sin extraer, switch nunca toggled); aquí el began
    sobre switch ni siquiera alcanza el bloque pan en la sonda y
    el switch nunca se togglea en ningún tramo del retenido, solo
    en el ended de cierre declarado. Sin began/moved intermedio
    afirmado fuera de los declarados (armado + retenido).
  - SEGUIMIENTO B190 (commit `cfef738`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre un UISwitch
    y pan armado (`TestIdleBeganSwitchOrigenPanActivoB190`):
    complemento en origen de B189 (began sobre switch con
    coords!=origen: la guarda frenaba antes del bloque pan y el
    drenado rearme en C1 sin togglear nunca el retenido) y
    simétrico con switch de B178 (began en el origen sobre botón:
    guarda anterior al bloque pan, rearme con el mismo origen al
    drenar sin accionar nunca el retenido). Verificación previa
    del encargo: el texto recibido describe exactamente este
    escenario (began@C0==origen sobre switch, guarda actuando en
    la sonda) y coincide con la lectura de esta rama (guarda
    solo-began `dyld.go:7595-7597` tras B143 y antes del bloque
    pan `dyld.go:7598`); sin discrepancia. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(70,165) entregado
    directo sobre el scroll que ARMA el pan con origen C0 y cae
    ADEMÁS dentro del frame efectivo del switch añadido al
    fixture verificado POR OBSERVABLE (geometría leída del
    modelo: switch `(20,150,102,30)`, hijo de la ventana dentro
    del scroll `(0,0,320,240)` del fixture B115 —solape
    `[150,180)` en Y—: C0 satisface a la vez scroll y switch por
    camino real, sin bloqueo de geometría —la captura began de
    scroll precede en `enviarToqueSelector` y arma el pan aquí
    como en B182/B183/B186/B189, medido—; estado On PREVIO
    capturado del modelo sin manipularlo: `false`;
    `panScroll`/origen leídos del modelo tras el armado; adjunto
    de refresh del escenario B115: con coords==origen la guarda
    no debe disparar el pull en ningún tramo); (b) evento ocupado
    abierto y segundo touchesBegan@C0 encolado SIN entregar por
    `EnviarToque` began con bucle ocupado, con coords IGUALES al
    origen exacto (x/y del ítem == `panX0/panY0` asertadas en
    pre-sonda; espejo sel==touchesBegan verificado); (c) cierre
    sin preservar ⇒ terminada con latch liberado B138 por camino
    real. Fixture declarado: switch añadido al fixture B115 por
    escritura directa del modelo (vista UISwitch (20,150,102,30)
    con target/acción registrados y stub ARM `bx lr` `@0x7600`
    no ejercido en sonda ni en el drenado del began —la captura
    began retorna antes del IMP del switch, como en
    B176/B178/B189—; ejercido solo en el cierre). MEDIDO en sonda
    (guarda trazada anterior al bloque pan por lectura de esta
    rama): guarda-latch pasa → guard B143 no sale (pendiente no
    bypass) → GUARDA SOLO-BEGAN retorna `false` ANTES del bloque
    pan (`dyld.go:7595-7597`; con coords==origen es irrelevante
    aquí: la guarda precede a toda rama del bloque pan).
    Observables asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido, offset intacto leído),
    switch NO toggled (`SwitchOn`==previo leído del modelo, Diag
    UISwitch sin delta, sin marcas, `EventoActivo==false`),
    began intacto en cola por sel/coords reasertadas con espejo a
    C0, Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados
    contra bases. Log literal: `refrescando=false
    panActivo=true origen=(70,165) offsetY=0 arranques=0
    UIControl=0 switchDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 on=false`. Después drena
    por producción vía `Ejecutar` en terminada: el began retenido
    se entrega exactamente una vez y REARMA el pan con el MISMO
    origen C0 (`panX0/panY0`==C0 y `panScroll` leídos del modelo
    tras el tramo; la captura began en la entrega real resetea el
    pan anterior sin aplicar pan ni disparar, retorna antes de
    incrementar e iniciar evento: Δ ambos == 0 en ese tramo,
    trazado con líneas de esta rama en el comentario del test)
    SIN togglear el switch nunca en ese tramo (los began no
    togglean switches en la entrega real: el despachador de
    switch solo corre para touchesEnded, verificado por lectura
    de `enviarToqueSelector` en esta rama —`dyld.go:5560`—;
    conteo Diag de switch sigue 0 y `SwitchOn`==previo tras el
    drenado). El ended de cierre declarado a las mismas coords
    C0 (tap sin desplazamiento desde el origen rearmado) se
    entrega por producción y SÍ togglea el switch exactamente
    una vez, atribuida solo a ese tramo de cierre (declarado con
    exactitud: no es del retenido ni de la sonda;
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento` de la
    acción, Δ`ToquesEntregados`==0, Diag UISwitch TOTAL == 1 solo
    por el cierre). Diag de arranques TOTAL == 0 en todo el
    escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo
    disparó el pull), refrescando false sostenido, pan cerrado
    al final por el ended de cierre, cola vacía, sin marcas. La
    vía de cierre del evento de la acción al cierre es SOLO
    `Ejecutar` en terminada, SIN rama fallback de arnés en el
    código (condición de destino aplicada a B189): la aserción de
    pasos es incondicional en el test (exactamente 2 pasos,
    Fatal si difiere; medido, sin cierre por arnés en este pin
    ni en el código). Contraste obligatorio en una frase: B178
    fijó esta guarda en el origen con botón (sonda sin consumo,
    rearme con el mismo origen al drenar sin accionar nunca el
    retenido); B189 fijó el began sobre switch con
    coords!=origen (guarda anterior al bloque pan, rearme en C1
    al drenar sin togglear nunca el retenido); aquí el began en
    el origen sobre switch ni siquiera alcanza el bloque pan en
    la sonda y el switch nunca se togglea en ningún tramo del
    retenido, solo en el ended de cierre declarado. Sin
    began/moved intermedio afirmado fuera de los declarados
    (armado + retenido).
  - SEGUIMIENTO B191 (commit `5bc27c2`, tests-only): precedencia
    del bloque pan con ended pendiente sobre una fila de
    UITableView y pan armado, coords != origen
    (`TestIdleEndedTablaPanActivoB191`): complemento con tabla de
    B173 (botón) y B179 (tab). Verificación previa del encargo:
    el texto recibido describe exactamente este escenario
    (ended sobre tabla con coords!=origen, pan armado,
    precedencia del bloque pan) y coincide con la lectura de
    esta rama; sin discrepancia. Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(160,40) entregado directo
    sobre el scroll que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído; adjunto de refresh del
    escenario B115/B173/B179: el disparo del pull en la sonda es
    la evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesEnded@C1=(160,216) encolado SIN entregar por
    `EnviarToque` ended con bucle ocupado, DENTRO de la fila
    destino de la UITableView añadida al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: tabla
    `(0,150,320,200)` con 3 filas de `altoFilaTabla`=44 en sección
    simple sin cabecera; fila destino re-derivada por la regla de
    esta rama (y−effY)/altoFila == 1; selección previa capturada
    sin manipularla: sec=−1, fila=−1) y con coords != origen
    (dy=176>60 desde C0, declarado: ejerce la rama de consumo con
    disparo de pullrefresh por el adjunto como evidencia fuerte);
    (c) cierre sin preservar ⇒ terminada con latch liberado B138
    por camino real. Fixture declarado: tabla añadida al fixture
    B115 por escritura directa del modelo (vista UITableView
    `(0,150,320,200)` con objecto propio libre `0x4500` —evita el
    `0x4300` del scroll del fixture B27, declarado tras fijar por
    ejecución que reusarlo destruía el candidato de pan—, 3 filas
    y delegate registrado con stub ARM `bx lr` `@0x7200` no
    ejercido: el delegate ni se inicia en la sonda ni al drenar
    —el ítem ya extraído—). Contraste obligatorio en una frase:
    B163 fijó este mismo ended-sobre-tabla SIN pan consumido por
    la cadena (selección una vez vía `despacharTablaUIKit` +
    extracción tras consumo); B173/B179 fijaron la precedencia
    para botón/tab (bloque pan consume+extrae sin
    accionar/seleccionar nunca); aquí el único cambio de estado
    es `panActivo=true` con coords!=origen y el consumidor pasa a
    ser el bloque pan, anterior en la ruta a guarda
    solo-began/cadena/fallback, sin seleccionar nunca la fila.
    MEDIDO en sonda (precedencia trazada con líneas de esta
    rama): guarda-latch pasa → guard B143 no sale (pendiente no
    bypass) → guarda solo-began no aplica (sel ended) → BLOQUE
    PAN rama de consumo con coords!=origen (`dyld.go:7599` en
    esta rama: `aplicarPan(x,y)`, `:7521`; dispara el pullrefresh
    una vez si dy>umbral con adjunto —dy=176>60 en el tope, Diag
    de arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como ended consumido `panActivo=false`,
    `:7522`; extracción B138 del ended por sel+coords excluyendo
    bypass, `:7534-7536`; retorna `true` sin iniciar evento) — la
    cadena idle (tabla/…) ni se alcanza. Observables asertados
    tras la sonda: pan cerrado por consumo, pull disparado
    exactamente una vez en la sonda (refrescando true por
    getter), offset del scroll leído del modelo (en el tope, dy
    descendente clampea a 0: no sube respecto al previo), tabla
    NO seleccionada (selección==previa leída del modelo —
    `TablaSelSec`/`TablaSelFila`—, Diag UITableView sin delta, sin
    marcas, `EventoActivo==false`: el consumo no inicia evento en
    esta rama), ended extraído (cola sin el ítem;
    `tocoPendiente=false`, espejo apagado leídos del modelo),
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda
    atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Log literal: `refrescando=true
    panActivo=false offsetY=0 arranques=1 UIControl=0
    tablaDiag=0 activo=false cola=0 entregadosDelta=0
    eventosDelta=0 sel=(-1,-1)`. Después drena/cierra SIN repetir:
    no queda nada en cola ni evento iniciado por la sonda (la
    rama de consumo no inicia ninguno en esta rama), así que el
    cierre es el bucle `Ejecutar` en terminada saliendo en 0 pasos
    ASERTADOS en el test (Fatal explícito si `pasos != 0`, conteo
    asertado y no solo logueado) sin afirmar drenado alguno sobre
    un evento inexistente; la selección de la tabla nunca cambia
    en todo el escenario (conteo estricto selección==previa y
    Diag UITableView==0 de principio a fin porque el ítem ya fue
    extraído por la rama de consumo), Δ totales atribuidos por
    tramos (sonda == todos los Δ; drenado == 0 porque no queda
    nada), cola vacía. Sin began/moved intermedio afirmado fuera
    del began armado declarado.
  - SEGUIMIENTO B192 (commit `675679f`, tests-only): precedencia
    del bloque pan con moved pendiente sobre una fila de
    UITableView y pan armado, coords != origen
    (`TestIdleMovedTablaPanActivoB192`): complemento con tabla de
    B174 (moved sobre botón con pan: el bloque pan consumía sin
    extraer el moved, drenado genérico sin accionar) y B180
    (moved sobre tab con pan: consume sin extraer, tab nunca
    seleccionada). Verificación previa del encargo: el texto
    recibido describe exactamente este escenario (moved sobre
    tabla con coords!=origen, pan armado, precedencia del bloque
    pan sin seleccionar nunca) y coincide con la lectura de esta
    rama; sin discrepancia. Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(160,40) entregado directo
    sobre el scroll que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído; adjunto de refresh del
    escenario B115/B174/B180/B191: el disparo del pull en la sonda
    es la evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesMoved@C1=(160,216) encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, DENTRO de la fila
    destino de la UITableView añadida al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: tabla
    `(0,150,320,200)` con 3 filas de `altoFilaTabla`=44 en sección
    simple sin cabecera; fila destino re-derivada por la regla de
    esta rama (y-effY)/altoFila == 1; selección previa capturada
    sin manipularla: sec=-1, fila=-1) y con coords != origen
    (dy=176>60 desde C0, declarado: ejerce la rama de consumo con
    disparo de pullrefresh por el adjunto); (c) cierre sin
    preservar ⇒ terminada con latch liberado B138 por camino
    real. Fixture declarado: tabla añadida al fixture B115 por
    escritura directa del modelo con objeto libre `0x4500`
    (distinto del `0x4300` del scroll del fixture B27, como en
    B191) + stubs: Thumb `bx lr` `0x4770@0x7100` para el IMP
    moved de VistaPrueba (ejercido al drenar por la cadena
    genérica con handler, como en B174/B180/B187) y ARM `bx lr`
    `@0x7200` para el delegate de la tabla (no ejercido: ni la
    sonda ni el drenado lo inician). MEDIDO en sonda (precedencia
    trazada con líneas de esta rama): guarda-latch pasa → guard
    B143 no sale (pendiente no bypass) → guarda solo-began no
    aplica (sel moved) → BLOQUE PAN rama de consumo con
    coords!=origen (`dyld.go:7599` en esta rama: `aplicarPan(x,y)`
    `:7521`; dispara el pullrefresh una vez si dy>umbral con
    adjunto —dy=176>60 en el tope, Diag de arranques atribuido a
    la sonda sobre la base pre-sonda—; cierra el pan como gesto
    consumido también para moved —`panActivo=false`
    incondicional en la rama, `:7522`—; extracción por
    touchesEnded+C1 excluyendo bypass NO encuentra candidato
    porque el pendiente es moved (`:7534`: el ítem moved queda
    intacto en cola, `tocoPendiente` recalculado a él
    `:7543-7545`); retorna `true` sin iniciar evento — la cadena
    idle (tabla/…) ni se alcanza). Log literal:
    `refrescando=true panActivo=false offsetY=0 arranques=1
    UIControl=0 tablaDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 sel=(-1,-1)`. Observables
    asertados tras la sonda: pan cerrado por consumo, pull
    disparado exactamente una vez (refrescando true por getter),
    offset leído del modelo (en el tope, dy descendente clampea
    a 0: no sube respecto al previo), tabla NO seleccionada
    (selección==previa leída del modelo, Diag UITableView sin
    delta, sin marcas, `EventoActivo==false`: el consumo no
    inicia evento en esta rama), moved intacto en cola por
    sel/coords reasertadas con espejo recalculado a él,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda
    atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Después drena por producción
    (`Ejecutar` en terminada, AtenderFlujoEventos): el moved se
    entrega exactamente una vez por la cadena genérica con el
    pan ya cerrado por la sonda —endpoint de
    `enviarToqueSelector` con handler (`dyld.go:5577-5580`:
    inicia el evento del IMP e incrementa `ToquesEntregados`
    sin sumar `EventosBucle` en este tramo, Δ`ToquesEntregados`
    drenado==1 y Δ`EventosBucle` drenado==0 medidos, como en
    B187) SIN seleccionar la fila nunca (los moved no seleccionan
    filas en la entrega real: el despachador de tabla solo corre
    para touchesEnded, verificado por lectura de
    `enviarToqueSelector` en esta rama; conteo estricto
    selección==previa y Diag UITableView==0 de principio a fin
    del drenado del moved). Sin ended de cierre afirmado en este
    escenario (como en B174/B180/B187): la secuencia termina con
    el drenado del moved —cola vacía, selección intacta—;
    ningún tramo selecciona la fila de principio a fin. Δ
    totales por tramos (sonda 0/0 + drenado 1/0), refrescando
    true sostenido desde la sonda, pan sigue cerrado (sin began
    intermedio), sin marcas. La vía de cierre del evento
    genérico al drenar es SOLO `Ejecutar` en terminada, SIN rama
    fallback de arnés en el código (condición de destino en
    B189): la aserción de pasos es incondicional en el test
    (exactamente 3 pasos, Fatal si difiere; medido, sin cierre
    por arnés en este pin ni en el código). Contraste obligatorio
    en una frase: B174 fijó el moved sobre BOTÓN con pan
    (consumo sin extracción, drenado genérico sin accionar);
    B191 fijó el ended sobre TABLA con pan consumido+extraído sin
    seleccionar nunca; aquí el moved sobre tabla ni se selecciona
    en la sonda ni al drenar, y la tabla nunca cambia en ningún
    tramo del retenido. Sin began/moved intermedio afirmado fuera
    de los declarados (armado + retenido).
  - SEGUIMIENTO B193 (commit `4079950`, tests-only): guarda
    solo-began con began pendiente sobre una fila de UITableView
    y pan armado, coords != origen
    (`TestIdleBeganTablaPanActivoB193`): complemento con tabla de
    B176 (began sobre botón con pan: guarda anterior al bloque
    pan, rearme en C1 al drenar sin accionar nunca el retenido) y
    B181 (began sobre tab con pan). Verificación previa del
    encargo: el texto recibido describe exactamente este escenario
    (began sobre tabla con coords!=origen, pan armado, guarda
    solo-began actuando en la sonda) y coincide con la lectura de
    esta rama (guarda `dyld.go:7595-7597` tras B143 y antes del
    bloque pan `dyld.go:7598`); sin discrepancia. Secuencia real
    sin manipular latch/`panActivo`: (a) began@C0=(160,40)
    entregado directo sobre el scroll que ARMA el pan (origen
    leído de `panX0/panY0`, `panScroll` leído; adjunto de refresh
    del escenario B115: con dy>umbral la sonda NO debe disparar
    el pull —arranques==0 con adjunto es observable y refuerza que
    la guarda frena antes del bloque pan—); (b) evento ocupado
    abierto y segundo touchesBegan@C1=(160,216) encolado SIN
    entregar por `EnviarToque` began con bucle ocupado, DENTRO de
    la fila destino de la UITableView añadida al fixture
    verificado POR OBSERVABLE (geometría leída del modelo: tabla
    `(0,150,320,200)` con 3 filas de `altoFilaTabla`=44 en sección
    simple sin cabecera; fila destino re-derivada por la regla de
    esta rama (y-effY)/altoFila == 1; selección previa capturada
    sin manipularla: sec=-1, fila=-1) y con coords != origen
    (dy=176>60 desde C0, declarado); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: tabla añadida al fixture B115 por escritura directa
    del modelo con objeto libre `0x4500` (distinto del `0x4300`
    del scroll del fixture B27, como en B191/B192) + stub ARM
    `bx lr` `@0x7200` para el delegate de la tabla (no ejercido en
    sonda ni en el drenado del began —la captura began retorna
    antes de todo despachador, como en B176/B181/B189—; ejercido
    solo en el cierre). MEDIDO en sonda (guarda trazada anterior
    al bloque pan por lectura de esta rama): guarda-latch pasa →
    guard B143 no sale (pendiente no bypass) → GUARDA SOLO-BEGAN
    retorna `false` ANTES del bloque pan (`dyld.go:7595-7597`).
    Observables asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido pese a dy>umbral con
    adjunto, offset intacto leído), tabla NO seleccionada
    (selección==previa leída del modelo, Diag UITableView sin
    delta, sin marcas, `EventoActivo==false`), began intacto en
    cola por sel/coords reasertadas con espejo a C1,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=true
    origen=(160,40) offsetY=0 arranques=0 UIControl=0 tablaDiag=0
    activo=false cola=1 entregadosDelta=0 eventosDelta=0
    sel=(-1,-1)`. Después drena por producción vía `Ejecutar` en
    terminada: el began retenido se entrega exactamente una vez y
    REARMA el pan con origen C1 (`panX0/panY0`==C1 y `panScroll`
    leídos del modelo tras el tramo; la captura began en la
    entrega real resetea el pan anterior sin aplicar pan ni
    disparar, retorna antes de incrementar e iniciar evento: Δ
    ambos == 0 en ese tramo, trazado con líneas de esta rama en
    el comentario del test) SIN seleccionar la fila nunca en ese
    tramo (los began no seleccionan filas en la entrega real: el
    despachador de tabla solo corre para touchesEnded, verificado
    por lectura de `enviarToqueSelector` en esta rama; conteo
    estricto selección==previa y Diag UITableView==0 tras el
    drenado). El ended de cierre declarado a las mismas coords
    C1 (tap sin desplazamiento desde el origen rearmado) se
    entrega por producción y SÍ selecciona la fila destino
    exactamente una vez, atribuida solo a ese tramo de cierre
    (declarado con exactitud: no es del retenido ni de la sonda;
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento4` del
    delegate, Δ`ToquesEntregados`==0, Diag UITableView TOTAL == 1
    solo por el cierre). Diag de arranques TOTAL == 0 en todo el
    escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo
    disparó el pull), refrescando false sostenido, pan cerrado
    al final por el ended de cierre, cola vacía, sin marcas. La
    vía de cierre del evento del delegate al cierre fue medida
    por bifurcación declarada desde la cabecera del test:
    `Ejecutar` NO terminó el evento en 100 pasos (medido con
    log, como en B163) y se cerró por SvcEventoFin de arnés
    rotulado como tal (`SvcEventoFin-de-arnes`, pasos Ejecutar
    ==100 asertados antes del arnés; nunca se afirma que el stub
    ni Ejecutar lo terminaron por esa vía). Contraste obligatorio
    en una frase: B176 fijó esta guarda con botón
    (coords!=origen: frena antes del bloque pan, rearme en C1 al
    drenar sin accionar nunca el retenido); B192 fijó el moved
    sobre tabla con pan (bloque pan consume sin extraer, fila
    nunca seleccionada); aquí el began sobre tabla ni siquiera
    alcanza el bloque pan en la sonda y la fila nunca se
    selecciona en ningún tramo del retenido, solo en el ended de
    cierre declarado. Sin began/moved intermedio afirmado fuera
    de los declarados (armado + retenido).
  - SEGUIMIENTO B194 (commit `1a558ac`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre una fila de
    UITableView y pan armado
    (`TestIdleBeganTablaOrigenPanActivoB194`): complemento en
    origen de B193 (began sobre tabla con coords!=origen: la
    guarda frenaba antes del bloque pan y el drenado rearme en C1
    sin seleccionar nunca el retenido) y simétrico con tabla de
    B182 (began en el origen sobre tab) y B190 (began en el origen
    sobre switch). Verificación previa del encargo: el texto
    recibido describe exactamente este escenario (began@C0==origen
    sobre tabla, guarda actuando en la sonda) y coincide con la
    lectura de esta rama (guarda `dyld.go:7595-7597` tras B143 y
    antes del bloque pan `dyld.go:7599`); sin discrepancia.
    Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(160,216) entregado directo sobre el scroll que
    ARMA el pan con origen C0 y cae ADEMÁS dentro de una fila de
    la tabla añadida al fixture verificado POR OBSERVABLE
    (geometría leída del modelo: tabla `(0,150,320,200)` con 3
    filas de `altoFilaTabla`=44 en sección simple sin cabecera,
    dentro del scroll `(0,0,320,240)` del fixture B115 —solape
    `[150,240)` en Y—: fila destino re-derivada por la regla de
    esta rama (y-effY)/altoFila == 1; selección previa capturada
    sin manipularla: sec=-1, fila=-1; `panScroll`/origen leídos
    del modelo tras el armado; adjunto de refresh del escenario
    B115: con coords==origen la guarda no debe disparar el pull
    en ningún tramo); (b) evento ocupado abierto y segundo
    touchesBegan@C0 encolado SIN entregar por `EnviarToque`
    began con bucle ocupado, con coords IGUALES al origen exacto
    (x/y del ítem == `panX0/panY0` asertadas en pre-sonda;
    espejo sel==touchesBegan verificado); (c) cierre sin
    preservar ⇒ terminada con latch liberado B138 por camino
    real. Fixture declarado: tabla añadida al fixture B115 por
    escritura directa del modelo con objeto libre `0x4500`
    (distinto del `0x4300` del scroll del fixture B27, como en
    B191-B193) + stub ARM `bx lr` `@0x7200` para el delegate de
    la tabla (no ejercido en sonda ni en el drenado del began
    —la captura began retorna antes de todo despachador, como en
    B182/B190/B193—; ejercido solo en el cierre si Ejecutar
    alcanzara su evento). MEDIDO en sonda (guarda trazada
    anterior al bloque pan por lectura de esta rama): guarda-latch
    pasa → guard B143 no sale (pendiente no bypass) → GUARDA
    SOLO-BEGAN retorna `false` ANTES del bloque pan
    (`dyld.go:7595-7597`; con coords==origen es irrelevante aquí:
    la guarda precede a toda rama del bloque pan). Observables
    asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido, offset intacto leído),
    tabla NO seleccionada (selección==previa leída del modelo,
    Diag UITableView sin delta, sin marcas,
    `EventoActivo==false`), began intacto en cola por sel/coords
    reasertadas con espejo a C0, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 asertados contra bases. Log literal:
    `refrescando=false panActivo=true origen=(160,216) offsetY=0
    arranques=0 UIControl=0 tablaDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 sel=(-1,-1)`. Después drena
    por producción vía `Ejecutar` en terminada: el began retenido
    se entrega exactamente una vez y REARMA el pan con el MISMO
    origen C0 (`panX0/panY0`==C0 y `panScroll` leídos del modelo
    tras el tramo; la captura began en la entrega real resetea el
    pan anterior sin aplicar pan ni disparar, retorna antes de
    incrementar e iniciar evento: Δ ambos == 0 en ese tramo,
    trazado con líneas de esta rama en el comentario del test)
    SIN seleccionar la fila nunca en ese tramo (los began no
    seleccionan filas en la entrega real: el despachador de tabla
    solo corre para touchesEnded, verificado por lectura de
    `enviarToqueSelector` en esta rama; conteo estricto
    selección==previa y Diag UITableView==0 tras el drenado). El
    ended de cierre declarado a las mismas coords C0 (tap sin
    desplazamiento desde el origen rearmado) se entrega por
    producción y SÍ selecciona la fila destino exactamente una
    vez, atribuida solo a ese tramo de cierre (declarado con
    exactitud: no es del retenido ni de la sonda;
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento4` del
    delegate, Δ`ToquesEntregados`==0, Diag UITableView TOTAL == 1
    solo por el cierre). Diag de arranques TOTAL == 0 en todo el
    escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo
    disparó el pull), refrescando false sostenido, pan cerrado
    al final por el ended de cierre, cola vacía, sin marcas. La
    vía de cierre del evento del delegate al cierre fue medida
    por bifurcación declarada desde la cabecera del test:
    `Ejecutar` NO terminó el evento en 100 pasos (medido con
    log, como en B163/B193 para este mismo delegate) y se cerró
    por SvcEventoFin de arnés rotulado como tal
    (`SvcEventoFin-de-arnes`, pasos Ejecutar ==100 asertados
    antes del arnés; nunca se afirma que el stub ni Ejecutar lo
    terminaron por esa vía). Contraste obligatorio en una frase:
    B182 fijó esta guarda en el origen con tab (sonda sin consumo,
    rearme con el mismo origen al drenar sin accionar nunca el
    retenido); B193 fijó el began sobre tabla con
    coords!=origen (guarda anterior al bloque pan, rearme en C1
    al drenar sin seleccionar nunca el retenido); aquí el began
    en el origen sobre tabla ni siquiera alcanza el bloque pan en
    la sonda y la fila nunca se selecciona en ningún tramo del
    retenido, solo en el ended de cierre declarado. Sin
    began/moved intermedio afirmado fuera de los declarados
    (armado + retenido).
  - SEGUIMIENTO B195 (commit `be663f8`, tests-only): precedencia
    del bloque pan con ended pendiente sobre un ítem de
    UICollectionView y pan armado, coords != origen
    (`TestIdleEndedColeccionPanActivoB195`): complemento con
    colección de B191 (ended sobre tabla con pan: el bloque pan
    consume+extrae sin seleccionar nunca) y B173/B179
    (precedencia para botón/tab). Verificación previa del
    encargo: el texto recibido describe exactamente este escenario
    (ended sobre colección con coords!=origen, pan armado,
    precedencia del bloque pan) y coincide con la lectura de esta
    rama; sin discrepancia. Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(160,40) entregado directo
    sobre el scroll que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído; adjunto de refresh del
    escenario B115/B173/B179/B191: el disparo del pull en la sonda
    es la evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesEnded@C1=(160,216) encolado SIN entregar por
    `EnviarToque` ended con bucle ocupado, DENTRO del ítem destino
    de la UICollectionView añadida al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: colección
    `(0,150,320,200)` con rejilla de celdas 80x80
    (`anchoCeldaColeccion`/`altoCeldaColeccion` de esta rama);
    ítem destino re-derivado por la regla de esta rama
    (col=(x-effX)/80, filaGlobal=(y-effY)/80,
    ítem=filaGlobal*columnas+col == 2 en sección simple;
    selección previa capturada sin manipularla: sec=-1,
    ítem=-1) y con coords != origen (dy=176>60 desde C0,
    declarado: ejerce la rama de consumo con disparo de
    pullrefresh por el adjunto como evidencia fuerte); (c) cierre
    sin preservar ⇒ terminada con latch liberado B138 por camino
    real. Fixture declarado: colección añadida al fixture B115
    por escritura directa del modelo con objeto libre `0x4600`
    (distinto del `0x4300` del scroll del fixture B27, como en
    B191-B194; vista UICollectionView `(0,150,320,200)` con 6
    títulos y delegate registrado con stub ARM `bx lr` `@0x7250`
    no ejercido: el delegate ni se inicia en la sonda ni al
    drenar —el ítem ya extraído—). Contraste obligatorio en una
    frase: B164 fijó este mismo escenario de ended-sobre-colección SIN pan
    consumido por la cadena (selección una vez vía
    `despacharColeccionUIKit` + extracción tras consumo); B191
    fijó la precedencia para tabla (bloque pan consume+extrae sin
    seleccionar nunca); aquí el único cambio de estado es
    `panActivo=true` con coords!=origen y el consumidor pasa a
    ser el bloque pan, anterior en la ruta a guarda
    solo-began/cadena/fallback, sin seleccionar nunca el ítem.
    MEDIDO en sonda (precedencia trazada con líneas de esta
    rama): guarda-latch pasa → guard B143 no sale (pendiente no
    bypass) → guarda solo-began no aplica (sel ended) → BLOQUE
    PAN rama de consumo con coords!=origen (`dyld.go:7599-7601` en
    esta rama: `aplicarPan(x,y)`, `:7521`; dispara el pullrefresh
    una vez si dy>umbral con adjunto —dy=176>60 en el tope, Diag
    de arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como ended consumido `panActivo=false`,
    `:7522`; extracción B138 del ended por sel+coords excluyendo
    bypass, `:7534-7536`; retorna `true` sin iniciar evento) — la
    cadena idle (colección/…) ni se alcanza. Observables
    asertados tras la sonda: pan cerrado por consumo, pull
    disparado exactamente una vez en la sonda (refrescando true
    por getter), offset del scroll leído del modelo (en el tope,
    dy descendente clampea a 0: no sube respecto al previo),
    colección NO seleccionada (selección==previa leída del
    modelo, Diag UICollectionView sin delta, sin marcas,
    `EventoActivo==false`: el consumo no inicia evento en esta
    rama), ended extraído (cola sin el ítem;
    `tocoPendiente=false`, espejo apagado leídos del modelo),
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda
    atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Log literal: `refrescando=true
    panActivo=false offsetY=0 arranques=1 UIControl=0 colDiag=0
    activo=false cola=0 entregadosDelta=0 eventosDelta=0
    sel=(-1,-1)`. Después drena/cierra SIN repetir: no queda nada
    en cola ni evento iniciado por la sonda (la rama de consumo
    no inicia ninguno en esta rama), así que el cierre es el
    bucle `Ejecutar` en terminada saliendo en 0 pasos ASERTADOS
    en el test (Fatal explícito si `pasos != 0`, conteo asertado
    y no solo logueado) sin afirmar drenado alguno sobre un
    evento inexistente; la selección de la colección nunca
    cambia en todo el escenario (conteo estricto selección==previa
    y Diag UICollectionView==0 de principio a fin porque el ítem
    ya fue extraído por la rama de consumo), Δ totales atribuidos
    por tramos (sonda == todos los Δ; drenado == 0 porque no
    queda nada), cola vacía. Sin began/moved intermedio afirmado
    fuera del began armado declarado.
  - SEGUIMIENTO B196 (commit `b1604fd`, tests-only): precedencia
    del bloque pan con moved pendiente sobre un ítem de
    UICollectionView y pan armado, coords != origen
    (`TestIdleMovedColeccionPanActivoB196`): complemento con
    colección de B192 (moved sobre tabla con pan: consume sin
    extraer, drenado genérico sin seleccionar) y B180 (moved
    sobre tab con pan). Verificación previa del encargo: el texto
    recibido describe exactamente este escenario (moved sobre
    colección con coords!=origen, pan armado, precedencia del
    bloque pan sin seleccionar nunca) y coincide con la lectura de
    esta rama; sin discrepancia. Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(160,40) entregado directo
    sobre el scroll que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído; adjunto de refresh del
    escenario B115/B192/B195: el disparo del pull en la sonda es
    la evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesMoved@C1=(160,216) encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, DENTRO del ítem
    destino de la UICollectionView añadida al fixture verificado
    POR OBSERVABLE (geometría leída del modelo: colección
    `(0,150,320,200)` con rejilla de celdas 80x80; ítem destino
    re-derivado por la regla de esta rama (col=(x-effX)/80,
    filaGlobal=(y-effY)/80, ítem=filaGlobal*columnas+col == 2 en
    sección simple; selección previa capturada sin manipularla:
    sec=-1, ítem=-1) y con coords != origen (dy=176>60 desde C0,
    declarado: ejerce la rama de consumo con disparo de
    pullrefresh por el adjunto); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: colección añadida al fixture B115 por escritura
    directa del modelo con objeto libre `0x4600` (distinto del
    `0x4300` del scroll del fixture B27, como en B195) + stubs:
    Thumb `bx lr` `0x4770@0x7100` para el IMP moved de
    VistaPrueba (ejercido al drenar por la cadena genérica con
    handler, como en B174/B180/B192) y ARM `bx lr` `@0x7250` para
    el delegate de la colección (no ejercido: ni la sonda ni el
    drenado lo inician). MEDIDO en sonda (precedencia trazada con
    líneas de esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    moved) → BLOQUE PAN rama de consumo con coords!=origen
    (`dyld.go:7599` en esta rama: `aplicarPan(x,y)`, `:7521`;
    dispara el pullrefresh una vez si dy>umbral con adjunto
    —dy=176>60 en el tope, Diag de arranques atribuido a la sonda
    sobre la base pre-sonda—; cierra el pan como gesto consumido
    también para moved —`panActivo=false` incondicional en la
    rama, `:7522`—; extracción por touchesEnded+C1 excluyendo
    bypass NO encuentra candidato porque el pendiente es moved
    (`:7534`: el ítem moved queda intacto en cola,
    `tocoPendiente` recalculado a él `:7543-7545`); retorna
    `true` sin iniciar evento — la cadena idle (colección/…) ni
    se alcanza). Log literal: `refrescando=true panActivo=false
    offsetY=0 arranques=1 UIControl=0 colDiag=0 activo=false
    cola=1 entregadosDelta=0 eventosDelta=0 sel=(-1,-1)`.
    Observables asertados tras la sonda: pan cerrado por consumo,
    pull disparado exactamente una vez (refrescando true por
    getter), offset del scroll exactamente 0 leído del modelo (en
    el tope, dy descendente clampea a 0), colección NO
    seleccionada (selección==previa leída del modelo, Diag
    UICollectionView sin delta, sin marcas,
    `EventoActivo==false`: el consumo no inicia evento en esta
    rama), moved intacto en cola por sel/coords reasertadas con
    espejo recalculado a él, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 en la sonda atribuidos a la vía del bloque
    pan (retorna antes de incrementar e iniciar). Después drena
    por producción (`Ejecutar` en terminada, AtenderFlujoEventos):
    el moved se entrega exactamente una vez por la cadena
    genérica con el pan ya cerrado por la sonda —endpoint de
    `enviarToqueSelector` con handler (`dyld.go:5577-5580`:
    inicia el evento del IMP e incrementa `ToquesEntregados`
    sin sumar `EventosBucle` en este tramo, Δ`ToquesEntregados`
    drenado==1 y Δ`EventosBucle` drenado==0 medidos, como en
    B187/B192) SIN seleccionar el ítem nunca (los moved no
    seleccionan ítems en la entrega real: el despachador de
    colección solo corre para touchesEnded, verificado por
    lectura de `enviarToqueSelector` en esta rama; conteo
    estricto selección==previa y Diag UICollectionView==0 de
    principio a fin del drenado del moved). Sin ended de cierre
    afirmado en este escenario (como en B192): la secuencia
    termina con el drenado del moved —cola vacía, selección
    intacta—; ningún tramo selecciona el ítem de principio a
    fin. Δ totales por tramos (sonda 0/0 + drenado 1/0),
    refrescando true sostenido desde la sonda, pan sigue cerrado
    (sin began intermedio), sin marcas. La vía de cierre del
    evento genérico al drenar es SOLO `Ejecutar` en terminada,
    SIN rama fallback de arnés en el código (condición de destino
    en B189): la aserción de pasos es incondicional en el test
    (exactamente 3 pasos, Fatal si difiere; medido, sin cierre
    por arnés en este pin ni en el código). Contraste obligatorio
    en una frase: B192 fijó el moved sobre TABLA con pan
    (consumo sin extracción, drenado genérico sin seleccionar);
    B195 fijó el ended sobre COLECCIÓN con pan consumido+extraído
    sin seleccionar nunca; aquí el moved sobre colección ni se
    selecciona en la sonda ni al drenar, y la colección nunca
    cambia en ningún tramo del retenido. Sin began/moved
    intermedio afirmado fuera de los declarados (armado +
    retenido).
  - SEGUIMIENTO B197 (commit `a7fc15e`, tests-only): guarda
    solo-began con began pendiente sobre un ítem de
    UICollectionView y pan armado, coords != origen
    (`TestIdleBeganColeccionPanActivoB197`): complemento con
    colección de B193 (began sobre tabla con pan: guarda anterior
    al bloque pan, rearme en C1 al drenar sin seleccionar nunca el
    retenido) y B181 (began sobre tab con pan). Verificación
    previa del encargo: el texto recibido describe exactamente
    este escenario (began sobre colección con coords!=origen, pan
    armado, guarda solo-began actuando en la sonda) y coincide con
    la lectura de esta rama (guarda `dyld.go:7595-7597` tras B143
    y antes del bloque pan `dyld.go:7598`); sin discrepancia.
    Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(160,40) entregado directo sobre el scroll que
    ARMA el pan (origen leído de `panX0/panY0`, `panScroll` leído;
    adjunto de refresh del escenario B115: con dy>umbral la sonda
    NO debe disparar el pull —arranques==0 con adjunto es
    observable y refuerza que la guarda frena antes del bloque
    pan—); (b) evento ocupado abierto y segundo
    touchesBegan@C1=(160,216) encolado SIN entregar por
    `EnviarToque` began con bucle ocupado, DENTRO del ítem
    destino de la UICollectionView añadida al fixture verificado
    POR OBSERVABLE (geometría leída del modelo: colección
    `(0,150,320,200)` con rejilla de celdas 80x80; ítem destino
    re-derivado por la regla de esta rama (col=(x-effX)/80,
    filaGlobal=(y-effY)/80, ítem=filaGlobal*columnas+col == 2 en
    sección simple; selección previa capturada sin manipularla:
    sec=-1, ítem=-1) y con coords != origen (dy=176>60 desde C0,
    declarado); (c) cierre sin preservar ⇒ terminada con latch
    liberado B138 por camino real. Fixture declarado: colección
    añadida al fixture B115 por escritura directa del modelo con
    objeto libre `0x4600` (distinto del `0x4300` del scroll del
    fixture B27, como en B195/B196) + stub ARM `bx lr` `@0x7250`
    para el delegate de la colección (no ejercido en sonda ni en
    el drenado del began —la captura began retorna antes de todo
    despachador, como en B181/B189/B193—; ejercido solo en el
    cierre si Ejecutar alcanzara su evento). MEDIDO en sonda
    (guarda trazada anterior al bloque pan por lectura de esta
    rama): guarda-latch pasa → guard B143 no sale (pendiente no
    bypass) → GUARDA SOLO-BEGAN retorna `false` ANTES del bloque
    pan (`dyld.go:7595-7597`). Observables asertados tras la
    sonda: pan SIGUE ARMADO con `panX0/panY0`==C0 intactos leídos
    del modelo (no solo `panActivo=true`), sin disparo (arranques
    sin delta sobre la base, refrescando false sostenido pese a
    dy>umbral con adjunto, offset intacto leído), colección NO
    seleccionada (selección==previa leída del modelo, Diag
    UICollectionView sin delta, sin marcas,
    `EventoActivo==false`), began intacto en cola por sel/coords
    reasertadas con espejo a C1, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 asertados contra bases. Log literal:
    `refrescando=false panActivo=true origen=(160,40) offsetY=0
    arranques=0 UIControl=0 colDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 sel=(-1,-1)`. Después drena
    por producción vía `Ejecutar` en terminada: el began retenido
    se entrega exactamente una vez y REARMA el pan con origen C1
    (`panX0/panY0`==C1 y `panScroll` leídos del modelo tras el
    tramo; la captura began en la entrega real resetea el pan
    anterior sin aplicar pan ni disparar, retorna antes de
    incrementar e iniciar evento: Δ ambos == 0 en ese tramo,
    trazado con líneas de esta rama en el comentario del test)
    SIN seleccionar el ítem nunca en ese tramo (los began no
    seleccionan ítems en la entrega real: el despachador de
    colección solo corre para touchesEnded, verificado por lectura
    de `enviarToqueSelector` en esta rama; conteo estricto
    selección==previa y Diag UICollectionView==0 tras el drenado).
    El ended de cierre declarado a las mismas coords C1 (tap sin
    desplazamiento desde el origen rearmado) se entrega por
    producción y SÍ selecciona el ítem destino exactamente una
    vez, atribuida solo a ese tramo de cierre (declarado con
    exactitud: no es del retenido ni de la sonda;
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento4` del
    delegate, Δ`ToquesEntregados`==0, Diag UICollectionView TOTAL
    == 1 solo por el cierre). Diag de arranques TOTAL == 0 en todo
    el escenario (sonda 0 + drenado began 0 + cierre 0: ningún
    tramo disparó el pull), refrescando false sostenido, pan
    cerrado al final por el ended de cierre, cola vacía, sin
    marcas. La vía de cierre del evento del delegate al cierre
    fue medida por bifurcación declarada desde la cabecera del
    test: `Ejecutar` NO terminó el evento en 100 pasos (medido
    con log, como en B164 para este mismo delegate) y se cerró
    por SvcEventoFin de arnés rotulado como tal
    (`SvcEventoFin-de-arnes`, pasos Ejecutar ==100 asertados
    antes del arnés; nunca se afirma que el stub ni Ejecutar lo
    terminaron por esa vía). Contraste obligatorio en una frase:
    B193 fijó esta guarda con tabla (coords!=origen: frena antes
    del bloque pan, rearme en C1 al drenar sin seleccionar nunca
    el retenido); B196 fijó el moved sobre colección con pan
    (bloque pan consume sin extraer, ítem nunca seleccionado);
    aquí el began sobre colección ni siquiera alcanza el bloque
    pan en la sonda y el ítem nunca se selecciona en ningún tramo
    del retenido, solo en el ended de cierre declarado. Sin
    began/moved intermedio afirmado fuera de los declarados
    (armado + retenido).
  - SEGUIMIENTO B198 (commit `7913415`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre un ítem de
    UICollectionView y pan armado
    (`TestIdleBeganColeccionOrigenPanActivoB198`): complemento en
    origen de B197 (began sobre colección con coords!=origen: la
    guarda frenaba antes del bloque pan y el drenado rearme en C1
    sin seleccionar nunca el retenido) y simétrico con colección
    de B194 (began en el origen sobre tabla) y B190 (began en el
    origen sobre switch). Verificación previa del encargo: el
    texto recibido describe exactamente este escenario
    (began@C0==origen sobre colección, guarda actuando en la
    sonda) y coincide con la lectura de esta rama (guarda
    `dyld.go:7595-7597` tras B143 y antes del bloque pan
    `dyld.go:7598`); sin discrepancia. NOTA DE
    NO-DISCRIMINACIÓN (incorporada desde el diseño, condición de
    destino): con coords==origen este pin NO discrimina
    observacionalmente la guarda solo-began frente a la
    combinación B158+guarda-no-ended —sin la guarda, la sub-rama
    de tap tampoco desarmaría con un began pendiente (su
    condición `dyld.go:7637` exige sin pendiente o pendiente
    touchesEnded) y la guarda no-ended retornaría con el mismo
    observable (pan armado intacto, Δ0/0)—; la atribución a la
    guarda vale por lectura del orden (B143
    `dyld.go:7497-7508`, solo-began `:7595-7597`, bloque pan
    `:7519`), no por discriminación del pin. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,216) entregado
    directo sobre el scroll que ARMA el pan con origen C0 y cae
    ADEMÁS dentro de un ítem de la colección añadida al fixture
    verificado POR OBSERVABLE (geometría leída del modelo:
    colección `(0,150,320,200)` con rejilla de celdas 80x80,
    dentro del scroll `(0,0,320,240)` del fixture B115 —solape
    `[150,240)` en Y—; ítem destino re-derivado por la regla de
    esta rama (col=(x-effX)/80, filaGlobal=(y-effY)/80,
    ítem=filaGlobal*columnas+col == 2 en sección simple;
    selección previa capturada sin manipularla: sec=-1,
    ítem=-1; `panScroll`/origen leídos del modelo tras el
    armado; adjunto de refresh del escenario B115: con
    coords==origen la guarda no debe disparar el pull en ningún
    tramo); (b) evento ocupado abierto y segundo
    touchesBegan@C0 encolado SIN entregar por `EnviarToque`
    began con bucle ocupado, con coords IGUALES al origen exacto
    (x/y del ítem == `panX0/panY0` asertadas en pre-sonda;
    espejo sel==touchesBegan verificado); (c) cierre sin
    preservar ⇒ terminada con latch liberado B138 por camino
    real. Fixture declarado: colección añadida al fixture B115
    por escritura directa del modelo con objeto libre `0x4600`
    (distinto del `0x4300` del scroll del fixture B27, como en
    B195-B197) + stub ARM `bx lr` `@0x7250` para el delegate de
    la colección (no ejercido en sonda ni en el drenado del
    began —la captura began retorna antes de todo despachador,
    como en B190/B194/B197—; ejercido solo en el cierre si
    Ejecutar alcanzara su evento). MEDIDO en sonda (guarda
    trazada anterior al bloque pan por lectura de esta rama, con
    la nota de no-discriminación de arriba): guarda-latch pasa →
    guard B143 no sale (pendiente no bypass) → GUARDA SOLO-BEGAN
    retorna `false` ANTES del bloque pan (`dyld.go:7595-7597`;
    con coords==origen es irrelevante aquí: la guarda precede a
    toda rama del bloque pan). Observables asertados tras la
    sonda: pan SIGUE ARMADO con `panX0/panY0`==C0 intactos leídos
    del modelo (no solo `panActivo=true`), sin disparo (arranques
    sin delta sobre la base, refrescando false sostenido, offset
    intacto leído), colección NO seleccionada (selección==previa
    leída del modelo, Diag UICollectionView sin delta, sin
    marcas, `EventoActivo==false`), began intacto en cola por
    sel/coords reasertadas con espejo a C0,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=true
    origen=(160,216) offsetY=0 arranques=0 UIControl=0 colDiag=0
    activo=false cola=1 entregadosDelta=0 eventosDelta=0
    sel=(-1,-1)`. Después drena por producción vía `Ejecutar` en
    terminada: el began retenido se entrega exactamente una vez
    y REARMA el pan con el MISMO origen C0 (`panX0/panY0`==C0 y
    `panScroll` leídos del modelo tras el tramo; la captura began
    en la entrega real resetea el pan anterior sin aplicar pan ni
    disparar, retorna antes de incrementar e iniciar evento: Δ
    ambos == 0 en ese tramo, trazado con líneas de esta rama en
    el comentario del test) SIN seleccionar el ítem nunca en ese
    tramo (los began no seleccionan ítems en la entrega real: el
    despachador de colección solo corre para touchesEnded,
    verificado por lectura de `enviarToqueSelector` en esta rama;
    conteo estricto selección==previa y Diag UICollectionView==0
    tras el drenado). El ended de cierre declarado a las mismas
    coords C0 (tap sin desplazamiento desde el origen rearmado)
    se entrega por producción y SÍ selecciona el ítem destino
    exactamente una vez, atribuida solo a ese tramo de cierre
    (declarado con exactitud: no es del retenido ni de la sonda;
    Δ`EventosBucle`==1 en ese tramo por el `iniciarEvento4` del
    delegate, Δ`ToquesEntregados`==0, Diag UICollectionView TOTAL
    == 1 solo por el cierre). Diag de arranques TOTAL == 0 en todo
    el escenario (sonda 0 + drenado began 0 + cierre 0: ningún
    tramo disparó el pull), refrescando false sostenido, pan
    cerrado al final por el ended de cierre, cola vacía, sin
    marcas. La vía de cierre del evento del delegate al cierre
    fue medida por bifurcación declarada desde la cabecera del
    test: `Ejecutar` NO terminó el evento en 100 pasos (medido
    con log, como en B164/B197 para este mismo delegate) y se
    cerró por SvcEventoFin de arnés rotulado como tal
    (`SvcEventoFin-de-arnes`, pasos Ejecutar ==100 asertados
    antes del arnés; nunca se afirma que el stub ni Ejecutar lo
    terminaron por esa vía). Contraste obligatorio en una frase:
    B194 fijó esta guarda en el origen con tabla (sonda sin
    consumo, rearme con el mismo origen al drenar sin seleccionar
    nunca el retenido); B197 fijó el began sobre colección con
    coords!=origen (guarda anterior al bloque pan, rearme en C1
    al drenar sin seleccionar nunca el retenido); aquí el began
    en el origen sobre colección ni siquiera alcanza el bloque
    pan en la sonda y el ítem nunca se selecciona en ningún tramo
    del retenido, solo en el ended de cierre declarado. Sin
    began/moved intermedio afirmado fuera de los declarados
    (armado + retenido).
  - SEGUIMIENTO B199 (commit `c734c87`, tests-only): precedencia
    del bloque pan con ended pendiente sobre un UISlider y pan
    armado, coords != origen
    (`TestIdleEndedSliderPanActivoB199`): complemento con slider
    de B195 (ended sobre colección: el bloque pan consume+extrae
    sin seleccionar nunca) y B173/B179/B191 (precedencia para
    botón/tab/tabla). Verificación previa del encargo: el texto
    recibido describe exactamente este escenario (ended sobre
    slider con coords!=origen, pan armado, precedencia del bloque
    pan) y coincide con la lectura de esta rama; sin discrepancia.
    Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(160,40) entregado directo sobre el scroll que
    ARMA el pan (origen leído de `panX0/panY0`, `panScroll` leído;
    adjunto de refresh del escenario B115/B195: el disparo del
    pull en la sonda es la evidencia fuerte junto al offset);
    (b) evento ocupado abierto y touchesEnded@C1=(160,166)
    encolado SIN entregar por `EnviarToque` ended con bucle
    ocupado, DENTRO del frame efectivo del UISlider añadido al
    fixture verificado POR OBSERVABLE (geometría leída del
    modelo: slider `(20,150,200,32)` con rango 0..100; C1 dentro
    re-derivado de esos campos: sin pan, el despachador fijaría
    el valor proporcional frac=0.7 (70), distinto del previo;
    valor PREVIO capturado sin manipularlo: 25) y con coords !=
    origen (dy=126>60 desde C0, declarado: ejerce la rama de
    consumo con disparo de pullrefresh por el adjunto como
    evidencia fuerte); (c) cierre sin preservar ⇒ terminada con
    latch liberado B138 por camino real. Fixture declarado:
    slider añadido al fixture B115 por escritura directa del
    modelo con objeto libre `0x4700` (distinto del `0x4300` del
    scroll del fixture B27, como en B195-B198; vista UISlider
    `(20,150,200,32)` rango 0..100 valor 25, target/acción
    registrados con stub ARM `bx lr` `@0x7400` no ejercido: la
    acción ni se inicia en la sonda ni al drenar —el ítem ya
    extraído—). Contraste obligatorio en una frase: B165 fijó
    este mismo escenario de ended-sobre-slider SIN pan consumido
    por la cadena sin captura (valor fijado vía
    `despacharSliderUIKit` + extracción tras consumo); B195 fijó
    la precedencia para colección (bloque pan consume+extrae sin
    seleccionar nunca); aquí el único cambio de estado es
    `panActivo=true` con coords!=origen y el consumidor pasa a
    ser el bloque pan, anterior en la ruta a guarda
    solo-began/cadena/fallback, sin capturar nunca el slider.
    MEDIDO en sonda (precedencia trazada con líneas de esta
    rama): guarda-latch pasa → guard B143 no sale (pendiente no
    bypass) → guarda solo-began no aplica (sel ended) → BLOQUE
    PAN rama de consumo con coords!=origen (`dyld.go:7599` en
    esta rama: `aplicarPan(x,y)`, `:7521`; dispara el pullrefresh
    una vez si dy>umbral con adjunto —dy=126>60 en el tope, Diag
    de arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como ended consumido `panActivo=false`,
    `:7522`; extracción B138 del ended por sel+coords excluyendo
    bypass, `:7534-7536`; retorna `true` sin iniciar evento) — la
    cadena idle (slider/…) ni se alcanza. Observables asertados
    tras la sonda: pan cerrado por consumo, pull disparado
    exactamente una vez en la sonda (refrescando true por
    getter), offset del scroll exactamente el previo leído del
    modelo (0: en el tope, dy descendente clampea a 0), slider NO
    capturado (valor==previo leído del modelo —
    `SliderValor`—, `sliderActivo==false` leído del modelo, Diag
    de slider (`valueChanged -> IMP`) sin delta, sin marcas,
    `EventoActivo==false`: el consumo no inicia evento en esta
    rama), ended extraído (cola sin el ítem;
    `tocoPendiente=false`, espejo apagado leídos del modelo), Δ
    sonda ==0/0 contra bases atribuidos a la vía del bloque pan
    (retorna antes de incrementar e iniciar). Log literal:
    `refrescando=true panActivo=false offsetY=0 arranques=1
    UIControl=0 sliderDiag=0 activo=false cola=0
    entregadosDelta=0 eventosDelta=0 valor=25
    sliderActivo=false`. Después drena/cierra SIN repetir: no
    queda nada en cola ni evento iniciado por la sonda (la rama
    de consumo no inicia ninguno en esta rama), así que el cierre
    es el bucle `Ejecutar` en terminada saliendo en 0 pasos
    ASERTADOS en el test (Fatal explícito si `pasos != 0`, conteo
    asertado y no solo logueado) sin afirmar drenado alguno sobre
    un evento inexistente; el valor del slider nunca cambia en
    todo el escenario (conteo estricto valor==previo y Diag de
    slider==0 de principio a fin porque el ítem ya fue extraído
    por la rama de consumo; B165 caracterizó que el slider sin
    pan consume SIN captura —en este escenario manda la
    precedencia del bloque pan—), Δ totales atribuidos por
    tramos (sonda == todos los Δ; drenado == 0 porque no queda
    nada), cola vacía. Sin began/moved intermedio afirmado fuera
    del began armado declarado.
  - SEGUIMIENTO B200 (commit `20b7b71`, tests-only): precedencia
    del bloque pan con moved pendiente sobre un UISlider y pan
    armado, coords != origen
    (`TestIdleMovedSliderPanActivoB200`): complemento con slider
    de B196 (moved sobre colección con pan: consume sin extraer,
    drenado genérico sin seleccionar) y B192 (moved sobre tabla
    con pan). Verificación previa del encargo: el texto recibido
    describe exactamente este escenario (moved sobre slider con
    coords!=origen, pan armado, precedencia del bloque pan sin
    capturar nunca) y coincide con la lectura de esta rama; sin
    discrepancia. Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(160,40) entregado directo
    sobre el scroll que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído; adjunto de refresh del
    escenario B115/B196/B199: el disparo del pull en la sonda es
    la evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesMoved@C1=(160,166) encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, DENTRO del frame
    efectivo del UISlider añadido al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: slider
    `(20,150,200,32)` con rango 0..100; C1 dentro re-derivado de
    esos campos: sin pan, un ended fijaría el valor proporcional
    frac=0.7 (70), distinto del previo; valor PREVIO capturado
    sin manipularlo: 25) y con coords != origen (dy=126>60 desde
    C0, declarado: ejerce la rama de consumo con disparo de
    pullrefresh por el adjunto); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: slider añadido al fixture B115 por escritura
    directa del modelo con objeto libre `0x4700` (distinto del
    `0x4300` del scroll del fixture B27, como en B199; vista
    UISlider `(20,150,200,32)` rango 0..100 valor 25,
    target/acción registrados) + stubs: Thumb `bx lr`
    `0x4770@0x7100` para el IMP moved de VistaPrueba (ejercido
    al drenar por la cadena genérica con handler, como en
    B192/B196) y ARM `bx lr` `@0x7400` para la acción del slider
    (no ejercido: ni la sonda ni el drenado la inician). MEDIDO
    en sonda (precedencia trazada con líneas de esta rama):
    guarda-latch pasa → guard B143 no sale (pendiente no bypass)
    → guarda solo-began no aplica (sel moved) → BLOQUE PAN rama
    de consumo con coords!=origen (`dyld.go:7599-7600` en esta rama:
    `aplicarPan(x,y)`, `:7521`; dispara el pullrefresh una vez
    si dy>umbral con adjunto —dy=126>60 en el tope, Diag de
    arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como gesto consumido también para moved
    —`panActivo=false` incondicional en la rama, `:7522`—;
    extracción por touchesEnded+C1 excluyendo bypass NO
    encuentra candidato porque el pendiente es moved (`:7534`:
    el ítem moved queda intacto en cola, `tocoPendiente`
    recalculado a él `:7543-7545`); retorna `true` sin iniciar
    evento — la cadena idle (slider/…) ni se alcanza). Log
    literal: `refrescando=true panActivo=false offsetY=0
    arranques=1 UIControl=0 sliderDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 valor=25
    sliderActivo=false`. Observables asertados tras la sonda:
    pan cerrado por consumo, pull disparado exactamente una vez
    (refrescando true por getter), offset del scroll exactamente
    el previo leído del modelo (0: en el tope, dy descendente
    clampea a 0), slider NO capturado (valor==previo leído del
    modelo, `sliderActivo==false` leído del modelo, Diag de
    slider (`valueChanged -> IMP`) sin delta, sin marcas,
    `EventoActivo==false`: el consumo no inicia evento en esta
    rama), moved intacto en cola por sel/coords reasertadas con
    espejo recalculado a él, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 en la sonda atribuidos a la vía del bloque
    pan (retorna antes de incrementar e iniciar). Después drena
    por producción (`Ejecutar` en terminada, AtenderFlujoEventos):
    el moved se entrega exactamente una vez por la cadena
    genérica con el pan ya cerrado por la sonda —endpoint de
    `enviarToqueSelector` con handler (`dyld.go:5577-5580`:
    inicia el evento del IMP e incrementa `ToquesEntregados`
    sin sumar `EventosBucle` en este tramo, Δ`ToquesEntregados`
    drenado==1 y Δ`EventosBucle` drenado==0 medidos, como en
    B187/B192/B196) SIN capturar el slider nunca (sin sliderActivo,
    moved no fija valor: la regla de moved exige captura armada
    (sliderActivo) y aquí nunca se arma; la cadena de envío
    solo-ended tampoco lo alcanza; verificado por lectura de
    enviarToqueSelector en esta rama; conteo
    estricto valor==previo, `sliderActivo==false` y Diag de
    slider==0 de principio a fin del drenado del moved). Sin
    ended de cierre afirmado en este escenario (como en B196):
    la secuencia termina con el drenado del moved —cola vacía,
    valor intacto—; ningún tramo captura el slider de principio
    a fin. Δ totales por tramos (sonda 0/0 + drenado 1/0),
    refrescando true sostenido desde la sonda, pan sigue cerrado
    (sin began intermedio), sin marcas. La vía de cierre del
    evento genérico al drenar es SOLO `Ejecutar` en terminada,
    SIN rama fallback de arnés en el código (condición de destino
    en B189): la aserción de pasos es incondicional en el test
    (exactamente 3 pasos, Fatal si difiere; medido, sin cierre
    por arnés en este pin ni en el código). Contraste obligatorio
    en una frase: B196 fijó el moved sobre COLECCIÓN con pan
    (consumo sin extracción, drenado genérico sin seleccionar);
    B199 fijó el ended sobre SLIDER con pan consumido+extraído
    sin capturar nunca; aquí el moved sobre slider ni se captura
    en la sonda ni al drenar, y el slider nunca cambia en ningún
    tramo del retenido. Sin began/moved intermedio afirmado fuera
    de los declarados (armado + retenido).
  - SEGUIMIENTO B201 (commit `32275b0`, tests-only): guarda
    solo-began con began pendiente sobre un UISlider y pan
    armado, coords != origen
    (`TestIdleBeganSliderPanActivoB201`): complemento con slider
    de B197 (began sobre colección con pan: guarda anterior al
    bloque pan, rearme en C1 al drenar sin seleccionar nunca el
    retenido) y B181 (began sobre tab con pan). DESVIACIÓN
    DECLARADA frente a la premisa de rearme del texto encargado
    (fijada por lectura ANTES de montar, según el refuerzo, y
    declarada en el primer informe intermedio): al drenar el
    began@C1 el pan NO se rearma —la captura began de slider
    (`enviarToqueSelector`, `dyld.go:5245-5263`: «began sobre un
    UISlider lo captura ANTES que el pan de scroll»,
    `dyld.go:5238-5244`) precede a la captura de pan
    (`dyld.go:5442`) y retorna antes de ella: el drenado CAPTURA
    el slider (`sliderActivo=true`, Diag de gesto iniciado,
    valor aún intacto porque «began solo no aplica valor»,
    `dyld.go:5242-5244`) y el pan queda armado SIN rearmar
    (origen C0 intacto, sin aplicar pan). La sonda sí cumple la
    premisa encargada (guarda solo-began anterior al bloque pan,
    slider no capturado en la sonda). Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,40) entregado
    directo sobre el scroll que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído; adjunto de refresh del
    escenario B115: con dy>umbral la sonda NO debe disparar el
    pull —arranques==0 con adjunto es observable y refuerza que
    la guarda frena antes del bloque pan—); (b) evento ocupado
    abierto y segundo touchesBegan@C1=(160,166) encolado SIN
    entregar por `EnviarToque` began con bucle ocupado, DENTRO
    del frame efectivo del UISlider añadido al fixture verificado
    POR OBSERVABLE (geometría leída del modelo: slider
    `(20,150,200,32)` con rango 0..100; C1 dentro re-derivado de
    esos campos: un ended fijaría el valor proporcional frac=0.7
    (70), distinto del previo; valor PREVIO capturado sin
    manipularlo: 25) y con coords != origen (dy=126>60 desde C0,
    declarado); (c) cierre sin preservar ⇒ terminada con latch
    liberado B138 por camino real. Fixture declarado: slider
    añadido al fixture B115 por escritura directa del modelo con
    objeto libre `0x4700` (distinto del `0x4300` del scroll del
    fixture B27, como en B199/B200; vista UISlider
    `(20,150,200,32)` rango 0..100 valor 25, target/acción
    registrados) + stub ARM `bx lr` `@0x7400` para la acción
    valueChanged (no ejercido en sonda; ejercido en el cierre
    vía Ejecutar). MEDIDO en sonda (guarda trazada anterior al
    bloque pan por lectura de esta rama): guarda-latch pasa →
    guard B143 no sale (pendiente no bypass) → GUARDA SOLO-BEGAN
    retorna `false` ANTES del bloque pan (`dyld.go:7595-7597`).
    Observables asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido pese a dy>umbral con
    adjunto, offset intacto leído), slider NO capturado
    (valor==previo leído del modelo, `sliderActivo==false`
    leído, Diag de slider sin delta, sin marcas,
    `EventoActivo==false`), began intacto en cola por sel/coords
    reasertadas con espejo a C1, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 asertados contra bases. Log literal:
    `refrescando=false panActivo=true origen=(160,40) offsetY=0
    arranques=0 UIControl=0 sliderDiag=0 gesto=0 activo=false
    cola=1 entregadosDelta=0 eventosDelta=0 valor=25
    sliderActivo=false`. Después drena por producción vía
    `Ejecutar` en terminada (DESVIACIÓN DECLARADA arriba): la
    captura began de slider toma el gesto (`sliderActivo=true`
    leído, Diag UISlider gesto iniciado ==1 atribuido al
    drenado, valor intacto, Δ ambos ==0 en ese tramo) y el pan
    NO se rearme (`panX0/panY0`==C0 intactos leídos: la captura
    retorna antes del bloque de pan). Mecanismo condicionado a
    `sliderActivo` (verificado por lectura, lección B200): sin
    `sliderActivo` el began no fija valor; con él armado, el
    moved/ended sí fijan (`dyld.go:5265-5275`). El ended de
    cierre declarado a las mismas coords C1 se entrega por
    producción con `sliderActivo` armado y SÍ fija el valor
    exactamente una vez por esa vía (`aplicarSliderDesdeX`
    absoluto, `dyld.go:5271-5275`: 25->70, Δ`EventosBucle`==1
    en ese tramo, Δ`ToquesEntregados`==0, Diag valueChanged
    TOTAL == 1 solo por el cierre), sin disparo espurio del
    pull. Diag de arranques TOTAL == 0 en todo el escenario
    (sonda 0 + drenado began 0 + cierre 0: ningún tramo disparó
    el pull), refrescando false sostenido, cola vacía, sin
    marcas (el pan queda armado sin rearmar ni cerrar: hecho
    medido de la captura de slider, declarado). La vía de cierre
    del evento valueChanged al cierre fue medida por
    bifurcación declarada desde la cabecera del test:
    `Ejecutar` en terminada SÍ terminó el evento en exactamente
    2 pasos ASERTADOS en la rama Ejecutar (Fatal si difiere;
    medido, sin cierre por arnés en este pin). Contraste
    obligatorio en una frase: B197 fijó esta guarda con
    colección (coords!=origen: frena antes del bloque pan,
    rearme en C1 al drenar sin seleccionar nunca el retenido);
    B200 fijó el moved sobre slider con pan (bloque pan consume
    sin extraer, slider nunca capturado); aquí el began sobre
    slider ni siquiera alcanza el bloque pan en la sonda, y al
    drenar la captura began de slider (anterior a la de pan)
    toma el gesto sin fijar valor todavía: el valor solo cambia
    una vez, en el ended de cierre declarado. Sin began/moved
    intermedio afirmado fuera de los declarados (armado +
    retenido).
  - SEGUIMIENTO B202 (commit `92efa06`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre un
    UISlider, vía alternativa honesta declarada
    (`TestIdleBeganSliderOrigenPanActivoB202`): complemento en
    origen de B201 (began sobre slider con coords!=origen:
    guarda anterior al bloque pan en la sonda; al drenar la
    captura began de slider —anterior a la de pan— tomó el
    gesto sin fijar valor y el pan conservó C0) y simétrico con
    slider de B198 (began en el origen sobre colección) y B194
    (began en el origen sobre tabla). DESVIACIÓN DE PREMISA
    DECLARADA en el primer informe (confirmada por lectura antes
    de montar y por el propio texto encargado): con C0 dentro
    del slider, el PRIMER began lo captura el slider
    (`enviarToqueSelector`, `dyld.go:5245-5263`: la captura
    began de slider precede a la de pan `dyld.go:5442`, medido
    en B201), así que el pan NUNCA arma con origen C0 dentro del
    slider por la vía real —el escenario «pan armado con origen
    dentro del slider» es inalcanzable sin forzar el modelo—.
    Vía alternativa honesta ejecutada: fijar ese hecho medido
    (primer began captura slider sin fijar valor y sin armar
    pan), la guarda solo-began en la sonda, el drenado por
    recaptura de slider sin fijar valor, y el ended de cierre
    que fija el valor exactamente una vez. NOTA DE
    NO-DISCRIMINACIÓN (condición de destino, incorporada desde
    el diseño): con coords==origen (y aquí además sin pan
    armado) este pin NO discrimina observacionalmente la guarda
    solo-began frente a B158+guarda-no-ended —sin la guarda, el
    bloque pan se saltaría por `panActivo==false` (o la sub-rama
    de tap no desarmaría con began pendiente, `dyld.go:7637`) y
    la guarda no-ended retornaría con el mismo observable
    Δ0/0—; la atribución vale por lectura del orden (B143
    `dyld.go:7576-7587`, solo-began `dyld.go:7595-7597`, bloque
    pan `dyld.go:7598`). Sobre el no-rearme al drenar: con C0
    dentro del slider el observable que lo discrimina es
    `panActivo==false` sostenido con `panX0/panY0`/`panScroll` a
    cero leídos (el pan nunca armó, así que no hay rearme que
    observar: declarado indeterminado por construcción más allá
    de ese hecho). Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(160,166) entregado directo:
    la captura began de slider gana (`sliderActivo=true`, Diag
    gesto iniciado, valor intacto porque «began solo no aplica
    valor», `dyld.go:5242-5244`) y el pan NO arma
    (`panActivo==false` leído: hecho medido central de este
    pin). Slider verificado POR OBSERVABLE (frame
    `(20,150,200,32)` leído del modelo, dentro del scroll
    `(0,0,320,240)` del fixture B115; C0 dentro re-derivado de
    esos campos: un ended fijaría frac=0.7 (70), distinto del
    previo 25 capturado sin manipular); adjunto de refresh del
    escenario B115 (ningún tramo debe disparar el pull:
    arranques==0 observable). (b) evento ocupado abierto y
    segundo touchesBegan@C0 encolado SIN entregar por
    `EnviarToque` began con bucle ocupado, con coords IGUALES al
    origen exacto (x/y del ítem == C0 secundario: el punto de la
    captura previa, 160,166, asertadas en pre-sonda; espejo
    sel==touchesBegan verificado). (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: slider añadido al fixture B115 por escritura
    directa del modelo con objeto libre `0x4700` (distinto del
    `0x4300` del scroll del fixture B27, como en B199-B201) +
    stub ARM `bx lr` `@0x7400` para la acción valueChanged
    (ejercido solo en el cierre vía Ejecutar). MEDIDO en sonda
    (guarda trazada anterior al bloque pan por lectura de esta
    rama, con la nota de no-discriminación de arriba):
    guarda-latch pasa → guard B143 no sale (pendiente no bypass)
    → GUARDA SOLO-BEGAN retorna `false` ANTES del bloque pan
    (`dyld.go:7595-7597`). Observables asertados tras la sonda:
    pan sigue SIN armar (`panActivo==false` leído, nunca armó),
    sin disparo (arranques sin delta sobre la base, refrescando
    false sostenido, offset intacto leído), slider no capturado
    de nuevo en la sonda (valor==previo leído,
    `sliderActivo==true` sostenido del primer began —sin
    captura nueva: Diag gesto sin delta en la sonda—, sin
    marcas, `EventoActivo==false`), began intacto en cola por
    sel/coords reasertadas con espejo a C0,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=false
    sliderActivo=true offsetY=0 arranques=0 UIControl=0
    sliderDiag=0 gesto=1 activo=false cola=1 entregadosDelta=0
    eventosDelta=0 valor=25`. Después drena por producción vía
    `Ejecutar` en terminada: la captura began de slider
    recaptura el gesto sin fijar valor (`sliderActivo==true`
    leído, Diag gesto ==2 en total: primer began + este drenado;
    valor intacto; Δ ambos ==0 en ese tramo; el pan sigue sin
    armar —`panActivo==false`, `panX0/panY0` a cero leídos—).
    Mecanismo condicionado a `sliderActivo` (verificado por
    lectura, lección B200/B201): sin `sliderActivo` el began no
    fija valor; con él armado, el ended sí fija
    (`dyld.go:5271-5275`). El ended de cierre declarado a las
    mismas coords C0 se entrega por producción con
    `sliderActivo` armado y SÍ fija el valor exactamente una
    vez por esa vía (`aplicarSliderDesdeX` absoluto,
    `dyld.go:5271-5275`: 25->70, Δ`EventosBucle`==1 en ese
    tramo, Δ`ToquesEntregados`==0, Diag valueChanged TOTAL==1
    solo por el cierre), sin disparo espurio del pull. Diag de
    arranques TOTAL == 0 en todo el escenario (ningún tramo armó
    pan ni disparó el pull), refrescando false sostenido,
    `panActivo==false` sostenido, cola vacía, sin marcas. La vía
    de cierre del evento valueChanged al cierre fue medida por
    bifurcación declarada desde la cabecera del test:
    `Ejecutar` en terminada SÍ terminó el evento en exactamente
    2 pasos ASERTADOS en la rama Ejecutar (Fatal si difiere;
    medido —como en B201 para este mismo cierre—, sin cierre
    por arnés en este pin). Contraste obligatorio en una frase:
    B198 fijó esta guarda en el origen con colección (sonda sin
    consumo, rearme con el mismo origen al drenar sin seleccionar
    nunca el retenido); B201 fijó el began sobre slider con
    coords!=origen (guarda anterior al bloque pan; al drenar la
    captura de slider tomó el gesto sin fijar valor y el pan
    conservó C0); aquí el began en el origen sobre slider ni
    siquiera alcanza el bloque pan en la sonda —porque con C0
    dentro del slider el pan nunca puede armar por la vía
    real— y el slider nunca fija valor en ningún tramo del
    retenido, solo en el ended de cierre declarado. Sin
    began/moved intermedio afirmado fuera de los declarados
    (primer began capturado + retenido).
  - SEGUIMIENTO B203 (commit `40f864d`, tests-only): precedencia
    del bloque pan con ended pendiente sobre un UIStepper y pan
    armado, coords != origen
    (`TestIdleEndedStepperPanActivoB203`): complemento con
    stepper de B199 (ended sobre slider: el bloque pan
    consume+extrae sin capturar nunca) y B191 (precedencia para
    tabla). Verificación previa del encargo: el texto recibido
    describe exactamente este escenario (ended sobre stepper con
    coords!=origen, pan armado desde fuera del stepper como en
    B201, precedencia del bloque pan) y coincide con la lectura de
    esta rama; sin discrepancia —la captura began de stepper
    también precede a la de pan (`dyld.go:5277-5290`, como la de
    slider medida en B201/B202), por eso el armado se hace con un
    began FUERA del frame del stepper y se aserta
    `stepperActivo==false` tras el armado—. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,40) entregado
    directo sobre el scroll FUERA del stepper que ARMA el pan
    (origen leído de `panX0/panY0`, `panScroll` leído,
    `stepperActivo==false` leído tras el armado; adjunto de
    refresh del escenario B115/B199: el disparo del pull en la
    sonda es la evidencia fuerte junto al offset); (b) evento
    ocupado abierto y touchesEnded@C1=(170,172) encolado SIN
    entregar por `EnviarToque` ended con bucle ocupado, DENTRO
    del frame efectivo del UIStepper añadido al fixture verificado
    POR OBSERVABLE (geometría leída del modelo: stepper
    `(20,150,200,44)` con rango 0..100 paso 1; C1 en su mitad
    derecha (zona +) re-derivado de esos campos: sin pan, el
    despachador aplicaría +paso (25->26), distinto del previo;
    valor PREVIO capturado sin manipularlo: 25) y con coords !=
    origen (dy=132>60 desde C0, declarado: ejerce la rama de
    consumo con disparo de pullrefresh por el adjunto como
    evidencia fuerte); (c) cierre sin preservar ⇒ terminada con
    latch liberado B138 por camino real. Fixture declarado:
    stepper añadido al fixture B115 por escritura directa del
    modelo con objeto libre `0x4800` (distinto del `0x4300` del
    scroll del fixture B27, como en B195-B202; vista UIStepper
    `(20,150,200,44)` rango 0..100 paso 1 valor 25,
    target/acción registrados con stub ARM `bx lr` `@0x7400` no
    ejercido: la acción ni se inicia en la sonda ni al drenar
    —el ítem ya extraído—). Contraste obligatorio en una frase:
    B166 fijó este mismo escenario de ended-sobre-stepper SIN
    pan consumido por la cadena sin captura (incremento una vez
    vía `despacharStepperUIKit` + extracción tras consumo);
    B199 fijó la precedencia para slider (bloque pan
    consume+extrae sin capturar nunca); aquí el único cambio de
    estado es `panActivo=true` con coords!=origen y el
    consumidor pasa a ser el bloque pan, anterior en la ruta a
    guarda solo-began/cadena/fallback, sin incrementar nunca el
    stepper. MEDIDO en sonda (precedencia trazada con líneas de
    esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    ended) → BLOQUE PAN rama de consumo con coords!=origen
    (`dyld.go:7599-7600` en esta rama: `aplicarPan(x,y)`;
    dispara el pullrefresh una vez si dy>umbral con adjunto
    —dy=132>60 en el tope, Diag de arranques atribuido a la sonda
    sobre la base pre-sonda—; cierra el pan como ended consumido
    `panActivo=false`, `:7522`; extracción B138 del ended por
    sel+coords excluyendo bypass, `:7534-7536`; retorna `true`
    sin iniciar evento) — la cadena idle (stepper/…) ni se
    alcanza. Observables asertados tras la sonda: pan cerrado por
    consumo, pull disparado exactamente una vez en la sonda
    (refrescando true por getter), offset del scroll exactamente
    el previo leído del modelo (0: en el tope, dy descendente
    clampea a 0), stepper NO incrementado (valor==previo leído
    del modelo, `stepperActivo==false` leído, Diag de stepper
    (`valueChanged -> IMP`) sin delta, sin marcas,
    `EventoActivo==false`: el consumo no inicia evento en esta
    rama), ended extraído (cola sin el ítem;
    `tocoPendiente=false`, espejo apagado leídos del modelo), Δ
    sonda ==0/0 contra bases atribuidos a la vía del bloque pan
    (retorna antes de incrementar e iniciar). Log literal:
    `refrescando=true panActivo=false offsetY=0 arranques=1
    UIControl=0 stepperDiag=0 activo=false cola=0
    entregadosDelta=0 eventosDelta=0 valor=25
    stepperActivo=false`. Después drena/cierra SIN repetir: no
    queda nada en cola ni evento iniciado por la sonda (la rama
    de consumo no inicia ninguno en esta rama), así que el cierre
    es el bucle `Ejecutar` en terminada saliendo en 0 pasos
    ASERTADOS en el test (Fatal explícito si `pasos != 0`, conteo
    asertado y no solo logueado) sin afirmar drenado alguno sobre
    un evento inexistente; el valor del stepper nunca cambia en
    todo el escenario (conteo estricto valor==previo y Diag de
    stepper==0 de principio a fin porque el ítem ya fue extraído
    por la rama de consumo), Δ totales atribuidos por tramos
    (sonda == todos los Δ; drenado == 0 porque no queda nada),
    cola vacía. Sin began/moved intermedio afirmado fuera del
    began armado declarado.
  - SEGUIMIENTO B204 (commit `fc74452`, tests-only): precedencia
    del bloque pan con moved pendiente sobre un UIStepper y pan
    armado, coords != origen
    (`TestIdleMovedStepperPanActivoB204`): complemento con
    stepper de B200 (moved sobre slider con pan: consume sin
    extraer, drenado genérico sin capturar) y B196 (moved sobre
    colección con pan). Verificación previa del encargo: el texto
    recibido describe exactamente este escenario (moved sobre
    stepper con coords!=origen, pan armado desde fuera del
    stepper como en B203, precedencia del bloque pan sin
    incrementar nunca) y coincide con la lectura de esta rama;
    sin discrepancia —la captura began de stepper precede a la
    de pan (`dyld.go:5277-5289`), por eso el armado va fuera del
    frame y se aserta `stepperActivo==false` tras armar—.
    Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(160,40) entregado directo sobre el scroll
    FUERA del stepper que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído, `stepperActivo==false`
    leído tras el armado; adjunto de refresh del escenario
    B115/B200/B203: el disparo del pull en la sonda es la
    evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesMoved@C1=(170,172) encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, DENTRO del frame
    efectivo del UIStepper añadido al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: stepper
    `(20,150,200,44)` con rango 0..100 paso 1; C1 en su mitad
    derecha (zona +) re-derivado de esos campos: sin pan, un
    ended aplicaría +paso (25->26), distinto del previo; valor
    PREVIO capturado sin manipularlo: 25) y con coords !=
    origen (dy=132>60 desde C0, declarado: ejerce la rama de
    consumo con disparo de pullrefresh por el adjunto); (c)
    cierre sin preservar ⇒ terminada con latch liberado B138 por
    camino real. Fixture declarado: stepper añadido al fixture
    B115 por escritura directa del modelo con objeto libre
    `0x4800` (distinto del `0x4300` del scroll del fixture B27,
    como en B203; vista UIStepper `(20,150,200,44)` rango
    0..100 paso 1 valor 25, target/acción registrados) + stubs:
    Thumb `bx lr` `0x4770@0x7100` para el IMP moved de
    VistaPrueba (ejercido al drenar por la cadena genérica con
    handler, como en B200) y ARM `bx lr` `@0x7400` para la
    acción del stepper (no ejercido: ni la sonda ni el drenado
    la inician). MEDIDO en sonda (precedencia trazada con líneas
    de esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    moved) → BLOQUE PAN rama de consumo con coords!=origen
    (`dyld.go:7599-7600` en esta rama: `aplicarPan(x,y)`;
    dispara el pullrefresh una vez si dy>umbral con adjunto
    —dy=132>60 en el tope, Diag de arranques atribuido a la sonda
    sobre la base pre-sonda—; cierra el pan como gesto consumido
    también para moved —`panActivo=false` incondicional en la
    rama, `:7522`—; extracción por touchesEnded+C1 excluyendo
    bypass NO encuentra candidato porque el pendiente es moved
    (`:7534`: el ítem moved queda intacto en cola,
    `tocoPendiente` recalculado a él `:7543-7545`); retorna
    `true` sin iniciar evento — la cadena idle (stepper/…) ni se
    alcanza). Log literal: `refrescando=true panActivo=false
    offsetY=0 arranques=1 UIControl=0 stepperDiag=0 activo=false
    cola=1 entregadosDelta=0 eventosDelta=0 valor=25
    stepperActivo=false`. Observables asertados tras la sonda:
    pan cerrado por consumo, pull disparado exactamente una vez
    (refrescando true por getter), offset del scroll exactamente
    el previo leído del modelo (0: en el tope, dy descendente
    clampea a 0), stepper NO incrementado (valor==previo leído
    del modelo, `stepperActivo==false` leído, Diag de stepper
    (`valueChanged -> IMP`) sin delta, sin marcas,
    `EventoActivo==false`: el consumo no inicia evento en esta
    rama), moved intacto en cola por sel/coords reasertadas con
    espejo recalculado a él, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 en la sonda atribuidos a la vía del bloque
    pan (retorna antes de incrementar e iniciar). Después drena
    por producción (`Ejecutar` en terminada, AtenderFlujoEventos):
    el moved se entrega exactamente una vez por la cadena
    genérica con el pan ya cerrado por la sonda —endpoint de
    `enviarToqueSelector` con handler (`dyld.go:5577-5580`:
    inicia el evento del IMP e incrementa `ToquesEntregados`
    sin sumar `EventosBucle` en este tramo, Δ`ToquesEntregados`
    drenado==1 y Δ`EventosBucle` drenado==0 medidos, como en
    B187/B196/B200) SIN incrementar el stepper nunca: sin
    captura armada el moved no lo alcanza, y aun con
    `stepperActivo` el moved no aplica paso en esta rama (sin
    autorepeat modelado: el bloque moved de stepper retorna sin
    aplicar, `dyld.go:5290-5294`, mecanismo condicionado a la
    captura armada verificado por lectura; conteo estricto
    valor==previo, `stepperActivo==false` y Diag de stepper==0
    de principio a fin del drenado del moved). Sin ended de
    cierre afirmado en este escenario (como en B200): la
    secuencia termina con el drenado del moved —cola vacía,
    valor intacto—; ningún tramo incrementa el stepper de
    principio a fin. Δ totales por tramos (sonda 0/0 + drenado
    1/0), refrescando true sostenido desde la sonda, pan sigue
    cerrado (sin began intermedio), sin marcas. La vía de cierre
    del evento genérico al drenar es SOLO `Ejecutar` en
    terminada, SIN rama fallback de arnés en el código
    (condición de destino en B189): la aserción de pasos es
    incondicional en el test (exactamente 3 pasos, Fatal si
    difiere; medido, sin cierre por arnés en este pin ni en el
    código). Contraste obligatorio en una frase: B200 fijó el
    moved sobre SLIDER con pan (consumo sin extracción, drenado
    genérico sin capturar); B203 fijó el ended sobre STEPPER con
    pan consumido+extraído sin incrementar nunca; aquí el moved
    sobre stepper ni se incrementa en la sonda ni al drenar, y
    el stepper nunca cambia en ningún tramo del retenido. Sin
    began/moved intermedio afirmado fuera de los declarados
    (armado + retenido).
  - SEGUIMIENTO B205 (commit `ab41c7c`, tests-only): guarda
    solo-began con began pendiente sobre un UIStepper y pan
    armado desde fuera, coords != origen
    (`TestIdleBeganStepperPanActivoB205`): complemento con
    stepper de B201 (began sobre slider con pan armado desde
    fuera: guarda anterior al bloque pan en la sonda; al drenar
    la captura began de slider —anterior a la de pan— tomó el
    gesto sin fijar valor y el pan conservó C0; ended de cierre
    fijó el valor una vez) y B193 (began sobre tabla).
    Verificación previa del encargo: el texto recibido describe
    exactamente este escenario (began sobre stepper con
    coords!=origen, pan armado desde fuera del stepper como en
    B203/B204, guarda solo-began actuando en la sonda) y coincide
    con la lectura de esta rama; sin discrepancia —la captura
    began de stepper precede a la de pan (`dyld.go:5277-5289`),
    por eso el armado va fuera del frame y se aserta
    `stepperActivo==false` tras armar—. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,40) entregado
    directo FUERA del stepper sobre el scroll que ARMA el pan
    (origen leído de `panX0/panY0`, `panScroll` leído,
    `stepperActivo==false` leído tras armar; adjunto de refresh
    del escenario B115: con dy>umbral la sonda NO debe disparar
    el pull —arranques==0 con adjunto es observable y refuerza
    que la guarda frena antes del bloque pan—); (b) evento
    ocupado abierto y segundo touchesBegan@C1=(170,172) encolado
    SIN entregar por `EnviarToqueInicio` began con bucle ocupado,
    DENTRO del frame efectivo del UIStepper añadido al fixture
    verificado POR OBSERVABLE (geometría leída del modelo:
    stepper `(20,150,200,44)` con rango 0..100 paso 1; C1 en su
    mitad derecha (zona +) re-derivado de esos campos: un ended
    aplicaría +paso (25->26), distinto del previo; valor PREVIO
    capturado sin manipularlo: 25) y con coords != origen
    (dy=132>60 desde C0, declarado); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: stepper añadido al fixture B115 por escritura
    directa del modelo con objeto libre `0x4800` (distinto del
    `0x4300` del scroll del fixture B27, como en B203/B204;
    vista UIStepper `(20,150,200,44)` rango 0..100 paso 1 valor
    25, target/acción registrados) + stub ARM `bx lr` `@0x7400`
    para la acción valueChanged (no ejercido en sonda ni en el
    drenado del began; ejercido solo en el cierre vía Ejecutar).
    MEDIDO en sonda (guarda trazada anterior al bloque pan por
    lectura de esta rama): guarda-latch pasa → guard B143 no
    sale (pendiente no bypass) → GUARDA SOLO-BEGAN retorna
    `false` ANTES del bloque pan (`dyld.go:7595-7597`).
    Observables asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido pese a dy>umbral con
    adjunto, offset intacto leído), stepper NO incrementado
    (valor==previo leído del modelo, `stepperActivo==false`
    leído, Diag de stepper sin delta, sin marcas,
    `EventoActivo==false`), began intacto en cola por sel/coords
    reasertadas con espejo a C1, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 asertados contra bases. Log literal:
    `refrescando=false panActivo=true origen=(160,40) offsetY=0
    arranques=0 UIControl=0 stepperDiag=0 gesto=0 activo=false
    cola=1 entregadosDelta=0 eventosDelta=0 valor=25
    stepperActivo=false`. Después drena por producción vía
    `Ejecutar` en terminada: la captura began de stepper
    (`dyld.go:5277-5289`, anterior a la de pan `dyld.go:5442`)
    toma el gesto SIN incrementar (`stepperActivo==true` leído,
    Diag gesto iniciado ==1 atribuido al drenado, valor
    intacto, Δ ambos ==0 en ese tramo) y el pan NO se rearme
    (conserva origen C0 intacto leído: la captura retorna antes
    del bloque de pan, como en B201 con slider). Mecanismo
    condicionado a `stepperActivo` (verificado por lectura,
    lección B200/B201): sin captura armada el began no
    incrementa; con ella armada, el ended sí aplica el paso
    según la mitad (`dyld.go:5295-5301`). El ended de cierre
    declarado a las mismas coords C1 se entrega por producción
    con `stepperActivo` armado y SÍ incrementa exactamente una
    vez por esa vía (`aplicarStepperDesdeX` zona +,
    `dyld.go:5295-5301`: 25->26, Δ`EventosBucle`==1 en ese
    tramo, Δ`ToquesEntregados`==0, Diag valueChanged TOTAL==1
    solo por el cierre), sin disparo espurio del pull. Diag de
    arranques TOTAL == 0 en todo el escenario (sonda 0 + drenado
    began 0 + cierre 0: ningún tramo disparó el pull),
    refrescando false sostenido, cola vacía, sin marcas (el pan
    queda armado sin rearmar: hecho medido de la captura de
    stepper, declarado). La vía de cierre del evento
    valueChanged al cierre fue medida por bifurcación declarada
    desde la cabecera del test: `Ejecutar` en terminada SÍ
    terminó el evento en exactamente 2 pasos ASERTADOS en la
    rama Ejecutar (Fatal si difiere; medido en este fixture de
    modelo directo —difiere del fixture por dispatch de B166,
    declarado—; sin cierre por arnés en este pin). Contraste
    obligatorio en una frase: B201 fijó esta guarda con SLIDER
    (coords!=origen: frena antes del bloque pan; al drenar la
    captura de slider tomó el gesto sin fijar valor y el pan
    conservó C0); B204 fijó el moved sobre STEPPER con pan
    (bloque pan consume sin extraer, nunca incrementado); aquí
    el began sobre stepper ni siquiera alcanza el bloque pan en
    la sonda, y al drenar la captura began de stepper (anterior
    a la de pan) toma el gesto sin incrementar todavía: el
    valor solo cambia una vez, en el ended de cierre declarado.
    Sin began/moved intermedio afirmado fuera de los declarados
    (armado + retenido).
  - SEGUIMIENTO B206 (commit `08c7238`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre un
    UIStepper, vía alternativa (B) declarada
    (`TestIdleBeganStepperOrigenPanActivoB206`): complemento en
    origen de B205 (began sobre stepper con coords!=origen y pan
    armado desde fuera: guarda anterior al bloque pan en la
    sonda; al drenar la captura began de stepper tomó el gesto
    sin incrementar y el pan conservó C0) y simétrico con
    stepper de B202 (began en el origen sobre slider por la vía
    alternativa: el pan nunca armó con origen dentro del
    slider). REALIZACIÓN DECLARADA (fijada por lectura antes de
    montar, según el refuerzo): la realización (A) enunciada es
    geométricamente inconsistente —C0 no puede estar a la vez
    fuera del stepper (para armar el pan) y dentro (para que el
    segundo began caiga sobre el stepper con coords==origen)— y,
    con C0 dentro del stepper, el PRIMER began lo captura el
    stepper (`enviarToqueSelector`, `dyld.go:5277-5289`: la
    captura began de stepper precede a la de pan
    `dyld.go:5442`, medido en B201/B205), así que el pan NUNCA
    arma con origen C0 dentro del stepper por la vía real. Se
    ejecuta la vía (B): primer began captura stepper sin
    incrementar ni armar pan, sonda por la guarda solo-began sin
    consumir, drenado por recaptura de stepper sin incrementar,
    ended de cierre que incrementa exactamente una vez —sin
    deshabilitar el stepper ni manipular el modelo para forzar
    el armado, como en B202—. NOTA DE NO-DISCRIMINACIÓN
    (condición de destino, incorporada desde el diseño): con
    coords==origen (y aquí además sin pan armado) este pin NO
    discrimina observacionalmente la guarda solo-began frente a
    B158+guarda-no-ended —sin la guarda, el bloque pan se
    saltaría por `panActivo==false` (o la sub-rama de tap no
    desarmaría con began pendiente, `dyld.go:7637`) y la guarda
    no-ended retornaría con el mismo observable Δ0/0—; la
    atribución vale por lectura del orden (B143
    `dyld.go:7576-7587`, solo-began `dyld.go:7595-7597`, bloque
    pan `dyld.go:7598`). Sobre el no-rearme al drenar: con C0
    dentro del stepper el observable que lo discrimina es
    `panActivo==false` sostenido con `panX0/panY0`/`panScroll` a
    cero leídos (el pan nunca armó, así que no hay rearme que
    observar: declarado indeterminado por construcción más allá
    de ese hecho). Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(170,172) entregado directo:
    la captura began de stepper gana (`stepperActivo=true`,
    Diag gesto iniciado, valor intacto) y el pan NO arma
    (`panActivo==false` leído: hecho medido central de este
    pin). Stepper verificado POR OBSERVABLE (frame
    `(20,150,200,44)` leído del modelo, dentro del scroll
    `(0,0,320,240)` del fixture B115; C0 en su mitad derecha
    (zona +) re-derivado de esos campos: un ended aplicaría
    +paso (25->26), distinto del previo 25 capturado sin
    manipular); adjunto de refresh del escenario B115 (ningún
    tramo debe disparar el pull: arranques==0 observable).
    (b) evento ocupado abierto y segundo touchesBegan@C0
    encolado SIN entregar por `EnviarToque` began con bucle
    ocupado, con coords IGUALES al origen exacto (x/y del ítem
    == C0 secundario: el punto de la captura previa, 170,172,
    asertadas en pre-sonda; espejo sel==touchesBegan verificado).
    (c) cierre sin preservar ⇒ terminada con latch liberado B138
    por camino real. Fixture declarado: stepper añadido al
    fixture B115 por escritura directa del modelo con objeto
    libre `0x4800` (distinto del `0x4300` del scroll del fixture
    B27, como en B203-B205) + stub ARM `bx lr` `@0x7400` para la
    acción valueChanged (ejercido solo en el cierre vía
    Ejecutar). MEDIDO en sonda (guarda trazada anterior al
    bloque pan por lectura de esta rama, con la nota de
    no-discriminación de arriba): guarda-latch pasa → guard B143
    no sale (pendiente no bypass) → GUARDA SOLO-BEGAN retorna
    `false` ANTES del bloque pan (`dyld.go:7595-7597`).
    Observables asertados tras la sonda: pan sigue SIN armar
    (`panActivo==false` leído, nunca armó), sin disparo
    (arranques sin delta sobre la base, refrescando false
    sostenido, offset intacto leído), stepper no incrementado
    (valor==previo leído, `stepperActivo==true` sostenido del
    primer began —sin captura nueva: Diag gesto sin delta en la
    sonda—, sin marcas, `EventoActivo==false`), began intacto
    en cola por sel/coords reasertadas con espejo a C0,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=false
    stepperActivo=true offsetY=0 arranques=0 UIControl=0
    stepperDiag=0 gesto=1 activo=false cola=1 entregadosDelta=0
    eventosDelta=0 valor=25`. Después drena por producción vía
    `Ejecutar` en terminada: la captura began de stepper
    recaptura el gesto sin incrementar (`stepperActivo==true`
    leído, Diag gesto ==2 en total: primer began + este
    drenado; valor intacto; Δ ambos ==0 en ese tramo; el pan
    sigue sin armar —`panActivo==false`, `panX0/panY0` a cero
    leídos—). Mecanismo condicionado a `stepperActivo`
    (verificado por lectura, lección B200/B201): sin captura
    armada el began no incrementa; con ella armada, el ended sí
    aplica el paso según la mitad (`dyld.go:5295-5301`). El
    ended de cierre declarado a las mismas coords C0 se entrega
    por producción con `stepperActivo` armado y SÍ incrementa
    exactamente una vez por esa vía (`aplicarStepperDesdeX`
    zona +, `dyld.go:5295-5301`: 25->26, Δ`EventosBucle`==1 en
    ese tramo, Δ`ToquesEntregados`==0, Diag valueChanged
    TOTAL==1 solo por el cierre), sin disparo espurio del pull.
    Diag de arranques TOTAL == 0 en todo el escenario (ningún
    tramo armó pan ni disparó el pull), refrescando false
    sostenido, `panActivo==false` sostenido, cola vacía, sin
    marcas. La vía de cierre del evento valueChanged al cierre
    fue medida por bifurcación declarada desde la cabecera del
    test: `Ejecutar` en terminada SÍ terminó el evento en
    exactamente 2 pasos ASERTADOS en la rama Ejecutar (Fatal si
    difiere; medido —como en B205 para este mismo cierre—; sin
    cierre por arnés en este pin). Contraste obligatorio en una
    frase: B202 fijó esta guarda en el origen con SLIDER por la
    vía alternativa (el pan nunca armó con origen dentro del
    slider; drenado por captura de slider sin fijar valor);
    B205 fijó el began sobre STEPPER con coords!=origen y pan
    armado desde fuera (guarda anterior al bloque pan; al drenar
    la captura de stepper tomó el gesto sin incrementar y el pan
    conservó C0); aquí el began en el origen sobre stepper ni
    siquiera alcanza el bloque pan en la sonda —porque con C0
    dentro del stepper el pan nunca puede armar por la vía
    real— y el stepper nunca incrementa en ningún tramo del
    retenido, solo en el ended de cierre declarado. Sin
    began/moved intermedio afirmado fuera de los declarados
    (primer began capturado + retenido).
  - SEGUIMIENTO B207 (commit `b7b0924`, tests-only): precedencia
    del bloque pan con ended pendiente sobre un
    UISegmentedControl y pan armado desde fuera, coords !=
    origen (`TestIdleEndedSegmentadoPanActivoB207`):
    complemento con segmentado de B203 (ended sobre stepper: el
    bloque pan consume+extrae sin incrementar nunca) y B199
    (precedencia para slider). Verificación previa del encargo:
    el texto recibido describe exactamente este escenario (ended
    sobre segmentado con coords!=origen, pan armado desde fuera
    del control como en B203-B205, precedencia del bloque pan) y
    coincide con la lectura de esta rama; sin discrepancia —la
    captura began de segmentado también precede a la de pan en
    esta rama, por eso el armado va fuera del frame y se aserta
    `segmentadoActivo==false` tras armar; y sin pan el idle no
    consume por guarda de tracking según B167: aquí manda el
    bloque pan, anterior a la cadena—. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,40) entregado
    directo FUERA del segmentado sobre el scroll que ARMA el pan
    (origen leído de `panX0/panY0`, `panScroll` leído,
    `segmentadoActivo==false` leído tras armar; adjunto de
    refresh del escenario B115/B203: el disparo del pull en la
    sonda es la evidencia fuerte junto al offset); (b) evento
    ocupado abierto y touchesEnded@C1=(170,172) encolado SIN
    entregar por `EnviarToque` ended con bucle ocupado, DENTRO
    del segmento destino del UISegmentedControl añadido al
    fixture verificado POR OBSERVABLE (geometría leída del
    modelo: segmentado `(20,150,200,44)` con 3 títulos y ancho
    por segmento entero `anchoSegmento` de esta rama; índice
    destino re-derivado por la regla de esta rama
    (x-effX)/anchoSegmento == 2; selección PREVIA capturada sin
    manipularla: 0, estado inicial declarado del fixture) y con
    coords != origen (dy=132>60 desde C0, declarado: ejerce la
    rama de consumo con disparo de pullrefresh por el adjunto
    como evidencia fuerte); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: segmentado añadido al fixture B115 por escritura
    directa del modelo con objeto libre `0x4900` (distinto del
    `0x4300` del scroll del fixture B27, como en B203-B206;
    vista UISegmentedControl `(20,150,200,44)` con 3 títulos y
    selección inicial 0, target/acción registrados con stub ARM
    `bx lr` `@0x7400` no ejercido: la acción ni se inicia en la
    sonda ni al drenar —el ítem ya extraído—). Contraste
    obligatorio en una frase: B167 caracterizó el
    ended-sobre-segmentado SIN pan como no-consumido por guarda
    de tracking (sin captura ni selección en la sonda idle,
    drenado genérico contado sin mutar selección); B203 fijó la
    precedencia para stepper (bloque pan consume+extrae sin
    incrementar nunca); aquí el único cambio de estado es
    `panActivo=true` con coords!=origen y el consumidor pasa a
    ser el bloque pan, anterior en la ruta a guarda
    solo-began/cadena/fallback, sin cambiar nunca la selección
    del segmentado. MEDIDO en sonda (precedencia trazada con
    líneas de esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    ended) → BLOQUE PAN rama de consumo con coords!=origen
    (`dyld.go:7599-7600` en esta rama: `aplicarPan(x,y)`;
    dispara el pullrefresh una vez si dy>umbral con adjunto
    —dy=132>60 en el tope, Diag de arranques atribuido a la sonda
    sobre la base pre-sonda—; cierra el pan como ended consumido
    `panActivo=false`, `:7522`; extracción B138 del ended por
    sel+coords excluyendo bypass, `:7534-7536`; retorna `true`
    sin iniciar evento) — la cadena idle (segmentado/…) ni se
    alcanza, ni la guarda de tracking del segmentado se
    ejercita. Observables asertados tras la sonda: pan cerrado
    por consumo, pull disparado exactamente una vez en la sonda
    (refrescando true por getter), offset del scroll exactamente
    el previo leído del modelo (0: en el tope, dy descendente
    clampea a 0), segmentado NO seleccionado (selección==previa
    leída del modelo, `segmentadoActivo==false` leído, Diag de
    segmentado (`valueChanged -> IMP`) sin delta, sin marcas,
    `EventoActivo==false`: el consumo no inicia evento en esta
    rama), ended extraído (cola sin el ítem;
    `tocoPendiente=false`, espejo apagado leídos del modelo), Δ
    sonda ==0/0 contra bases atribuidos a la vía del bloque pan
    (retorna antes de incrementar e iniciar). Log literal:
    `refrescando=true panActivo=false offsetY=0 arranques=1
    UIControl=0 segDiag=0 activo=false cola=0 entregadosDelta=0
    eventosDelta=0 sel=0 segmentadoActivo=false`. Después
    drena/cierra SIN repetir: no queda nada en cola ni evento
    iniciado por la sonda (la rama de consumo no inicia ninguno
    en esta rama), así que el cierre es el bucle `Ejecutar` en
    terminada saliendo en 0 pasos ASERTADOS en el test (Fatal
    explícito si `pasos != 0`, conteo asertado y no solo
    logueado) sin afirmar drenado alguno sobre un evento
    inexistente; la selección del segmentado nunca cambia en
    todo el escenario (conteo estricto selección==previa y Diag
    de segmentado==0 de principio a fin porque el ítem ya fue
    extraído por la rama de consumo), Δ totales atribuidos por
    tramos (sonda == todos los Δ; drenado == 0 porque no queda
    nada), cola vacía. Sin began/moved intermedio afirmado fuera
    del began armado declarado.
  - SEGUIMIENTO B208 (commit `92c5bd1`, tests-only): precedencia
    del bloque pan con moved pendiente sobre un
    UISegmentedControl y pan armado desde fuera, coords !=
    origen (`TestIdleMovedSegmentadoPanActivoB208`):
    complemento con segmentado de B204 (moved sobre stepper con
    pan: consume sin extraer, drenado genérico sin incrementar)
    y B200 (moved sobre slider con pan). Verificación previa del
    encargo: el texto recibido describe exactamente este escenario
    (moved sobre segmentado con coords!=origen, pan armado desde
    fuera del control como en B207, precedencia del bloque pan
    sin cambiar nunca la selección) y coincide con la lectura de
    esta rama; sin discrepancia —la captura began de segmentado
    precede a la de pan en esta rama, por eso el armado va fuera
    del frame y se aserta `segmentadoActivo==false` tras armar;
    y sin pan el moved tampoco consume por guarda de tracking
    según B167: aquí manda el bloque pan—. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,40) entregado
    directo FUERA del segmentado sobre el scroll que ARMA el pan
    (origen leído de `panX0/panY0`, `panScroll` leído,
    `segmentadoActivo==false` leído tras armar; adjunto de
    refresh del escenario B115/B204/B207: el disparo del pull en
    la sonda es la evidencia fuerte junto al offset); (b) evento
    ocupado abierto y touchesMoved@C1=(170,172) encolado SIN
    entregar por `EnviarToque` moved con bucle ocupado, DENTRO
    del segmento destino del UISegmentedControl añadido al
    fixture verificado POR OBSERVABLE (geometría leída del
    modelo: segmentado `(20,150,200,44)` con 3 títulos y ancho
    por segmento entero `anchoSegmento` de esta rama; índice
    destino re-derivado por la regla de esta rama
    (x-effX)/anchoSegmento == 2; selección PREVIA capturada sin
    manipularla: 0, estado inicial declarado del fixture) y con
    coords != origen (dy=132>60 desde C0, declarado: ejerce la
    rama de consumo con disparo de pullrefresh por el adjunto);
    (c) cierre sin preservar ⇒ terminada con latch liberado B138
    por camino real. Fixture declarado: segmentado añadido al
    fixture B115 por escritura directa del modelo con objeto
    libre `0x4900` (distinto del `0x4300` del scroll del fixture
    B27, como en B207; vista UISegmentedControl
    `(20,150,200,44)` con 3 títulos y selección inicial 0,
    target/acción registrados) + stubs: Thumb `bx lr`
    `0x4770@0x7100` para el IMP moved de VistaPrueba (ejercido
    al drenar por la cadena genérica con handler, como en B204)
    y ARM `bx lr` `@0x7400` para la acción del segmentado (no
    ejercido: ni la sonda ni el drenado la inician). MEDIDO en
    sonda (precedencia trazada con líneas de esta rama):
    guarda-latch pasa → guard B143 no sale (pendiente no bypass)
    → guarda solo-began no aplica (sel moved) → BLOQUE PAN rama
    de consumo con coords!=origen (`dyld.go:7599-7600` en esta rama:
    `aplicarPan(x,y)`; dispara el pullrefresh una vez
    si dy>umbral con adjunto —dy=132>60 en el tope, Diag de
    arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como gesto consumido también para moved
    —`panActivo=false` incondicional en la rama, `:7522`—;
    extracción por touchesEnded+C1 excluyendo bypass NO
    encuentra candidato porque el pendiente es moved (`:7534`:
    el ítem moved queda intacto en cola, `tocoPendiente`
    recalculado a él `:7543-7545`); retorna `true` sin iniciar
    evento — la cadena idle (segmentado/…) ni se alcanza). Log
    literal: `refrescando=true panActivo=false offsetY=0
    arranques=1 UIControl=0 segDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 sel=0
    segmentadoActivo=false`. Observables asertados tras la
    sonda: pan cerrado por consumo, pull disparado exactamente
    una vez (refrescando true por getter), offset del scroll
    exactamente el previo leído del modelo (0: en el tope, dy
    descendente clampea a 0), segmentado NO seleccionado
    (selección==previa leída del modelo, `segmentadoActivo==false`
    leído, Diag de segmentado (`valueChanged -> IMP`) sin delta,
    sin marcas, `EventoActivo==false`: el consumo no inicia
    evento en esta rama), moved intacto en cola por sel/coords
    reasertadas con espejo recalculado a él,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda
    atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Después drena por producción
    (`Ejecutar` en terminada, AtenderFlujoEventos): el moved se
    entrega exactamente una vez por la cadena genérica con el
    pan ya cerrado por la sonda —endpoint de
    `enviarToqueSelector` con handler (`dyld.go:5577-5580`:
    inicia el evento del IMP e incrementa `ToquesEntregados`
    sin sumar `EventosBucle` en este tramo, Δ`ToquesEntregados`
    drenado==1 y Δ`EventosBucle` drenado==0 medidos, como en
    B187/B204) SIN cambiar la selección nunca: condicionado a
    la captura armada, sin `segmentadoActivo` el moved no
    alcanza el despachador, y aun con captura armada la
    selección solo se fija para touchesEnded en esta rama
    (despachador de segmentado invocado solo bajo touchesEnded
    en `enviarToqueSelector`, `dyld.go:5545`; conteo estricto
    selección==previa, `segmentadoActivo==false` y Diag de
    segmentado==0 de principio a fin del drenado del moved). Sin
    ended de cierre afirmado en este escenario (como en B204):
    la secuencia termina con el drenado del moved —cola vacía,
    selección intacta—; ningún tramo selecciona de principio a
    fin. Δ totales por tramos (sonda 0/0 + drenado 1/0),
    refrescando true sostenido desde la sonda, pan sigue cerrado
    (sin began intermedio), sin marcas. La vía de cierre del
    evento genérico al drenar es SOLO `Ejecutar` en terminada,
    SIN rama fallback de arnés en el código (condición de destino
    en B189): la aserción de pasos es incondicional en el test
    (exactamente 3 pasos, Fatal si difiere; medido, sin cierre
    por arnés en este pin ni en el código). Contraste obligatorio
    en una frase: B204 fijó el moved sobre STEPPER con pan
    (consumo sin extracción, drenado genérico sin incrementar);
    B207 fijó el ended sobre SEGMENTADO con pan
    consumido+extraído sin cambiar nunca la selección; aquí el
    moved sobre segmentado ni se selecciona en la sonda ni al
    drenar, y el segmentado nunca cambia en ningún tramo del
    retenido. Sin began/moved intermedio afirmado fuera de los
    declarados (armado + retenido).
  - SEGUIMIENTO B209 (commit `0baead1`, tests-only): guarda
    solo-began con began pendiente sobre un UISegmentedControl
    y pan armado desde fuera, coords != origen
    (`TestIdleBeganSegmentadoPanActivoB209`): complemento con
    segmentado de B205 (began sobre stepper con pan armado desde
    fuera: guarda anterior al bloque pan en la sonda; al drenar
    la captura began de stepper tomó el gesto sin incrementar y
    el pan conservó C0; ended de cierre incrementó una vez) y
    B201 (began sobre slider). Verificación previa del encargo:
    el texto recibido describe exactamente este escenario (began
    sobre segmentado con coords!=origen, pan armado desde fuera
    del control como en B207/B208, guarda solo-began actuando en
    la sonda) y coincide con la lectura de esta rama; sin
    discrepancia —la captura began de segmentado precede a la
    de pan (`dyld.go:5302-5312`), por eso el armado va fuera del
    frame y se aserta `segmentadoActivo==false` tras armar—.
    Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(160,40) entregado directo FUERA del segmentado
    sobre el scroll que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído, `segmentadoActivo==false`
    leído tras armar; adjunto de refresh del escenario B115: con
    dy>umbral la sonda NO debe disparar el pull —arranques==0 con
    adjunto es observable y refuerza que la guarda frena antes
    del bloque pan—); (b) evento ocupado abierto y segundo
    touchesBegan@C1=(170,172) encolado SIN entregar por
    `EnviarToque` began con bucle ocupado, DENTRO del segmento
    destino del UISegmentedControl añadido al fixture verificado
    POR OBSERVABLE (geometría leída del modelo: segmentado
    `(20,150,200,44)` con 3 títulos y ancho por segmento entero
    `anchoSegmento` de esta rama; índice destino re-derivado por
    la regla de esta rama (x-effX)/anchoSegmento == 2; selección
    PREVIA capturada sin manipularla: 0, estado inicial declarado
    del fixture) y con coords != origen (dy=132>60 desde C0,
    declarado); (c) cierre sin preservar ⇒ terminada con latch
    liberado B138 por camino real. Fixture declarado: segmentado
    añadido al fixture B115 por escritura directa del modelo con
    objeto libre `0x4900` (distinto del `0x4300` del scroll del
    fixture B27, como en B207/B208; vista UISegmentedControl
    `(20,150,200,44)` con 3 títulos y selección inicial 0,
    target/acción registrados) + stub ARM `bx lr` `@0x7400` para
    la acción valueChanged (no ejercido en sonda ni en el
    drenado del began; ejercido solo en el cierre vía Ejecutar).
    MEDIDO en sonda (guarda trazada anterior al bloque pan por
    lectura de esta rama): guarda-latch pasa → guard B143 no
    sale (pendiente no bypass) → GUARDA SOLO-BEGAN retorna
    `false` ANTES del bloque pan (`dyld.go:7595-7597`).
    Observables asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido pese a dy>umbral con
    adjunto, offset intacto leído), segmentado NO seleccionado
    (selección==previa leída del modelo, `segmentadoActivo==false`
    leído, Diag de segmentado sin delta, sin marcas,
    `EventoActivo==false`), began intacto en cola por sel/coords
    reasertadas con espejo a C1, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 asertados contra bases. Log literal:
    `refrescando=false panActivo=true origen=(160,40) offsetY=0
    arranques=0 UIControl=0 segDiag=0 gesto=0 activo=false
    cola=1 entregadosDelta=0 eventosDelta=0 sel=0
    segmentadoActivo=false`. Después drena por producción vía
    `Ejecutar` en terminada: la captura began de segmentado
    (`dyld.go:5302-5312`, anterior a la de pan `dyld.go:5442`)
    toma el gesto SIN cambiar la selección
    (`segmentadoActivo==true` leído, Diag gesto iniciado ==1
    atribuido al drenado, selección intacta, Δ ambos ==0 en ese
    tramo) y el pan NO se rearme (conserva origen C0 intacto
    leído: la captura retorna antes del bloque de pan, como en
    B201/B205). Mecanismo condicionado a `segmentadoActivo`
    (verificado por lectura, lección B200/B201): sin captura
    armada el began no selecciona; con ella armada, el ended sí
    aplica la selección según SU x (`dyld.go:5318-5323`). El
    ended de cierre declarado a las mismas coords C1 se entrega
    por producción con `segmentadoActivo` armado y SÍ cambia la
    selección exactamente una vez por esa vía
    (`aplicarSegmentadoDesdeX`, `dyld.go:5318-5323`: 0->2,
    Δ`EventosBucle`==1 en ese tramo, Δ`ToquesEntregados`==0,
    Diag valueChanged TOTAL==1 solo por el cierre), sin disparo
    espurio del pull. Diag de arranques TOTAL == 0 en todo el
    escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo
    disparó el pull), refrescando false sostenido, cola vacía,
    sin marcas (el pan queda armado sin rearmar: hecho medido de
    la captura de segmentado, declarado). La vía de cierre del
    evento valueChanged al cierre fue medida por bifurcación
    declarada desde la cabecera del test: `Ejecutar` en
    terminada SÍ terminó el evento en exactamente 2 pasos
    ASERTADOS en la rama Ejecutar (Fatal si difiere; medido —como
    en B205 para este mismo cierre—; sin cierre por arnés en
    este pin). Contraste obligatorio en una frase: B205 fijó
    esta guarda con STEPPER (coords!=origen: frena antes del
    bloque pan; al drenar la captura de stepper tomó el gesto
    sin incrementar y el pan conservó C0); B208 fijó el moved
    sobre SEGMENTADO con pan (bloque pan consume sin extraer,
    nunca seleccionado); aquí el began sobre segmentado ni
    siquiera alcanza el bloque pan en la sonda, y al drenar la
    captura began de segmentado (anterior a la de pan) toma el
    gesto sin cambiar la selección todavía: la selección solo
    cambia una vez, en el ended de cierre declarado. Sin
    began/moved intermedio afirmado fuera de los declarados
    (armado + retenido).
  - SEGUIMIENTO B210 (commit `97dd20a`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre un
    UISegmentedControl, vía alternativa (B) declarada
    (`TestIdleBeganSegmentadoOrigenPanActivoB210`): complemento
    en origen de B209 (began sobre segmentado con coords!=origen
    y pan armado desde fuera: guarda anterior al bloque pan en
    la sonda; al drenar la captura began de segmentado tomó el
    gesto sin cambiar la selección y el pan conservó C0; ended
    de cierre cambió la selección una vez) y simétrico con
    segmentado de B206 (began en el origen sobre stepper por la
    vía B) y B202 (began en el origen sobre slider por la vía
    alternativa). REALIZACIÓN DECLARADA (fijada por lectura antes
    de montar, según el refuerzo): la realización (A) enunciada
    es geométricamente inconsistente —C0 no puede estar a la vez
    fuera del segmentado (para armar el pan) y dentro (para que
    el segundo began caiga sobre el segmentado con
    coords==origen)— y, con C0 dentro del segmentado, el PRIMER
    began lo captura el segmentado (`enviarToqueSelector`,
    `dyld.go:5302-5312`: la captura began de segmentado precede
    a la de pan `dyld.go:5442`, medido en B209), así que el pan
    NUNCA arma con origen C0 dentro del segmentado por la vía
    real. Se ejecuta la vía (B): primer began captura
    segmentado sin seleccionar ni armar pan, sonda por la
    guarda solo-began sin consumir, drenado por recaptura de
    segmentado sin seleccionar, ended de cierre que selecciona
    exactamente una vez —sin deshabilitar el control ni
    manipular el modelo para forzar el armado, como en
    B202/B206—. NOTA DE NO-DISCRIMINACIÓN (condición de destino,
    incorporada desde el diseño): con coords==origen (y aquí
    además sin pan armado) este pin NO discrimina
    observacionalmente la guarda solo-began frente a
    B158+guarda-no-ended —sin la guarda, el bloque pan se
    saltaría por `panActivo==false` (o la sub-rama de tap no
    desarmaría con began pendiente, `dyld.go:7637`) y la guarda
    no-ended retornaría con el mismo observable Δ0/0—; la
    atribución vale por lectura del orden (B143
    `dyld.go:7576-7587`, solo-began `dyld.go:7595-7597`, bloque
    pan `dyld.go:7598`). Sobre el no-rearme al drenar: con C0
    dentro del segmentado el observable que lo discrimina es
    `panActivo==false` sostenido con `panX0/panY0`/`panScroll` a
    cero leídos (el pan nunca armó, así que no hay rearme que
    observar: declarado indeterminado por construcción más allá
    de ese hecho). Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(170,172) entregado directo:
    la captura began de segmentado gana (`segmentadoActivo=true`,
    Diag gesto iniciado, selección intacta) y el pan NO arma
    (`panActivo==false` leído: hecho medido central de este
    pin). Segmentado verificado POR OBSERVABLE (frame
    `(20,150,200,44)` leído del modelo, dentro del scroll
    `(0,0,320,240)` del fixture B115; C0 en el segmento destino
    re-derivado por la regla de esta rama
    (x-effX)/anchoSegmento == 2; selección PREVIA capturada sin
    manipularla: 0, estado inicial declarado del fixture);
    adjunto de refresh del escenario B115 (ningún tramo debe
    disparar el pull: arranques==0 observable). (b) evento
    ocupado abierto y segundo touchesBegan@C0 encolado SIN
    entregar por `EnviarToque` began con bucle ocupado, con
    coords IGUALES al origen exacto (x/y del ítem == C0
    secundario: el punto de la captura previa, 170,172,
    asertadas en pre-sonda; espejo sel==touchesBegan verificado).
    (c) cierre sin preservar ⇒ terminada con latch liberado B138
    por camino real. Fixture declarado: segmentado añadido al
    fixture B115 por escritura directa del modelo con objeto
    libre `0x4900` (distinto del `0x4300` del scroll del fixture
    B27, como en B207-B209) + stub ARM `bx lr` `@0x7400` para la
    acción valueChanged (ejercido solo en el cierre vía
    Ejecutar). MEDIDO en sonda (guarda trazada anterior al
    bloque pan por lectura de esta rama, con la nota de
    no-discriminación de arriba): guarda-latch pasa → guard B143
    no sale (pendiente no bypass) → GUARDA SOLO-BEGAN retorna
    `false` ANTES del bloque pan (`dyld.go:7595-7597`).
    Observables asertados tras la sonda: pan sigue SIN armar
    (`panActivo==false` leído, nunca armó), sin disparo
    (arranques sin delta sobre la base, refrescando false
    sostenido, offset intacto leído), segmentado no seleccionado
    (selección==previa leída, `segmentadoActivo==true` sostenido
    del primer began —sin captura nueva: Diag gesto sin delta en
    la sonda—, sin marcas, `EventoActivo==false`), began intacto
    en cola por sel/coords reasertadas con espejo a C0,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=false
    segmentadoActivo=true offsetY=0 arranques=0 UIControl=0
    segDiag=0 gesto=1 activo=false cola=1 entregadosDelta=0
    eventosDelta=0 sel=0`. Después drena por producción vía
    `Ejecutar` en terminada: la captura began de segmentado
    recaptura el gesto sin cambiar la selección
    (`segmentadoActivo==true` leído, Diag gesto ==2 en total:
    primer began + este drenado; selección intacta; Δ ambos ==0
    en ese tramo; el pan sigue sin armar —`panActivo==false`,
    `panX0/panY0` a cero leídos—). Mecanismo condicionado a
    `segmentadoActivo` (verificado por lectura, lección
    B200/B201): sin captura armada el began no selecciona; con
    ella armada, el ended sí aplica la selección según SU x
    (`dyld.go:5318-5323`). El ended de cierre declarado a las
    mismas coords C0 se entrega por producción con
    `segmentadoActivo` armado y SÍ cambia la selección
    exactamente una vez por esa vía (`aplicarSegmentadoDesdeX`,
    `dyld.go:5318-5323`: 0->2, Δ`EventosBucle`==1 en ese tramo,
    Δ`ToquesEntregados`==0, Diag valueChanged TOTAL==1 solo por
    el cierre), sin disparo espurio del pull. Diag de arranques
    TOTAL == 0 en todo el escenario (ningún tramo armó pan ni
    disparó el pull), refrescando false sostenido,
    `panActivo==false` sostenido, cola vacía, sin marcas. La vía
    de cierre del evento valueChanged al cierre fue medida por
    bifurcación declarada desde la cabecera del test: `Ejecutar`
    en terminada SÍ terminó el evento en exactamente 2 pasos
    ASERTADOS en la rama Ejecutar (Fatal si difiere; medido
    —como en B209 para este mismo cierre—; sin cierre por arnés
    en este pin). Contraste obligatorio en una frase: B206 fijó
    esta guarda en el origen con STEPPER por la vía (B) (el pan
    nunca armó con origen dentro del stepper; drenado por
    captura de stepper sin incrementar); B209 fijó el began
    sobre SEGMENTADO con coords!=origen y pan armado desde
    fuera (guarda anterior al bloque pan; al drenar la captura
    de segmentado tomó el gesto sin cambiar la selección y el
    pan conservó C0); aquí el began en el origen sobre
    segmentado ni siquiera alcanza el bloque pan en la sonda
    —porque con C0 dentro del segmentado el pan nunca puede
    armar por la vía real— y el segmentado nunca cambia la
    selección en ningún tramo del retenido, solo en el ended de
    cierre declarado. Sin began/moved intermedio afirmado fuera
    de los declarados (primer began capturado + retenido).
  - SEGUIMIENTO B211 (commit `64b38e7`, tests-only): precedencia
    del bloque pan con ended pendiente sobre un UIPickerView y
    pan armado desde fuera, coords != origen
    (`TestIdleEndedPickerPanActivoB211`): complemento con picker
    de B207 (ended sobre segmentado: el bloque pan
    consume+extrae sin cambiar la selección) y B203
    (precedencia para stepper). Verificación previa del encargo:
    el texto recibido describe exactamente este escenario (ended
    sobre picker con coords!=origen, pan armado desde fuera del
    control como en B207-B209, precedencia del bloque pan) y
    coincide con la lectura de esta rama; sin discrepancia —la
    captura began de picker precede a la de pan en esta rama,
    por eso el armado va fuera del frame y se aserta
    `pickerActivo==false` tras armar; y sin pan el ended no
    consume por guarda de tracking según B168: aquí manda el
    bloque pan, anterior a la cadena—. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,40) entregado
    directo FUERA del picker sobre el scroll que ARMA el pan
    (origen leído de `panX0/panY0`, `panScroll` leído,
    `pickerActivo==false` leído tras armar; adjunto de refresh
    del escenario B115/B207: el disparo del pull en la sonda es
    la evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesEnded@C1=(170,222) encolado SIN entregar por
    `EnviarToque` ended con bucle ocupado, DENTRO de la fila
    destino del UIPickerView añadido al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: picker
    `(20,150,200,144)` con 2 componentes x 3 filas de
    `altoFilaPicker`=36; componente/fila destino re-derivados
    por la regla de esta rama
    (comp=(x-effX)/anchoComponentePicker==1,
    fila=(y-effY)/altoFilaPicker==2); selección PREVIA capturada
    sin manipularla: [0,0], estado inicial declarado del
    fixture) y con coords != origen (dy=182>60 desde C0,
    declarado: ejerce la rama de consumo con disparo de
    pullrefresh por el adjunto como evidencia fuerte); (c)
    cierre sin preservar ⇒ terminada con latch liberado B138 por
    camino real. Fixture declarado: picker añadido al fixture
    B115 por escritura directa del modelo con objeto libre
    `0x4a00` (distinto del `0x4300` del scroll del fixture B27,
    como en B207-B210; vista UIPickerView `(20,150,200,144)` con
    2 componentes x 3 filas y selección inicial [0,0], delegate
    registrado con stub ARM `bx lr` `@0x7500` no ejercido: el
    delegate ni se inicia en la sonda ni al drenar —el ítem ya
    extraído—). Contraste obligatorio en una frase: B168
    caracterizó el ended-sobre-picker SIN pan como no-consumido
    por guarda de tracking (sin captura ni selección en la sonda
    idle, drenado genérico contado sin mutar selección); B207
    fijó la precedencia para segmentado (bloque pan
    consume+extrae sin cambiar nunca la selección); aquí el
    único cambio de estado es `panActivo=true` con
    coords!=origen y el consumidor pasa a ser el bloque pan,
    anterior en la ruta a guarda solo-began/cadena/fallback, sin
    cambiar nunca la selección del picker. MEDIDO en sonda
    (precedencia trazada con líneas de esta rama): guarda-latch
    pasa → guard B143 no sale (pendiente no bypass) → guarda
    solo-began no aplica (sel ended) → BLOQUE PAN rama de
    consumo con coords!=origen (`dyld.go:7599-7600` en esta rama:
    `aplicarPan(x,y)`; dispara el pullrefresh una vez
    si dy>umbral con adjunto —dy=182>60 en el tope, Diag de
    arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como ended consumido `panActivo=false`,
    `:7522`; extracción B138 del ended por sel+coords excluyendo
    bypass, `:7534-7536`; retorna `true` sin iniciar evento) — la
    cadena idle (picker/…) ni se alcanza, ni la guarda de
    tracking del picker se ejercita. Observables asertados tras
    la sonda: pan cerrado por consumo, pull disparado exactamente
    una vez en la sonda (refrescando true por getter), offset
    del scroll exactamente el previo leído del modelo (0: en el
    tope, dy descendente clampea a 0), picker NO seleccionado
    (selección==previa leída del modelo, `pickerActivo==false`
    leído, Diag UIPickerView sin delta, sin marcas,
    `EventoActivo==false`: el consumo no inicia evento en esta
    rama), ended extraído (cola sin el ítem;
    `tocoPendiente=false`, espejo apagado leídos del modelo), Δ
    sonda ==0/0 contra bases atribuidos a la vía del bloque pan
    (retorna antes de incrementar e iniciar). Log literal:
    `refrescando=true panActivo=false offsetY=0 arranques=1
    UIControl=0 pickerDiag=0 activo=false cola=0
    entregadosDelta=0 eventosDelta=0 sel=[0 0]
    pickerActivo=false`. Después drena/cierra SIN repetir: no
    queda nada en cola ni evento iniciado por la sonda (la rama
    de consumo no inicia ninguno en esta rama), así que el cierre
    es el bucle `Ejecutar` en terminada saliendo en 0 pasos
    ASERTADOS en el test (Fatal explícito si `pasos != 0`, conteo
    asertado y no solo logueado) sin afirmar drenado alguno sobre
    un evento inexistente; la selección del picker nunca cambia
    en todo el escenario (conteo estricto selección==previa y
    Diag de picker==0 de principio a fin porque el ítem ya fue
    extraído por la rama de consumo), Δ totales atribuidos por
    tramos (sonda == todos los Δ; drenado == 0 porque no queda
    nada), cola vacía. Sin began/moved intermedio afirmado fuera
    del began armado declarado.
  - SEGUIMIENTO B212 (commit `f6d344c`, tests-only): precedencia
    del bloque pan con moved pendiente sobre un UIPickerView y
    pan armado desde fuera, coords != origen
    (`TestIdleMovedPickerPanActivoB212`): complemento con picker
    de B208 (moved sobre segmentado con pan: consume sin
    extraer, drenado genérico sin cambiar la selección) y B204
    (moved sobre stepper con pan). Verificación previa del
    encargo: el texto recibido describe exactamente este escenario
    (moved sobre picker con coords!=origen, pan armado desde
    fuera del control como en B211, precedencia del bloque pan
    sin cambiar nunca la selección) y coincide con la lectura de
    esta rama; sin discrepancia —la captura began de picker
    precede a la de pan en esta rama, por eso el armado va fuera
    del frame y se aserta `pickerActivo==false` tras armar; y sin
    pan el moved tampoco consume por guarda de tracking según
    B168: aquí manda el bloque pan—. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,40) entregado
    directo FUERA del picker sobre el scroll que ARMA el pan
    (origen leído de `panX0/panY0`, `panScroll` leído,
    `pickerActivo==false` leído tras armar; adjunto de refresh
    del escenario B115/B211: el disparo del pull en la sonda es
    la evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesMoved@C1=(170,222) encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, DENTRO de la fila
    destino del UIPickerView añadido al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: picker
    `(20,150,200,144)` con 2 componentes x 3 filas de
    `altoFilaPicker`=36; componente/fila destino re-derivados
    por la regla de esta rama
    (comp=(x-effX)/anchoComponentePicker==1,
    fila=(y-effY)/altoFilaPicker==2); selección PREVIA capturada
    sin manipularla: [0,0], estado inicial declarado del
    fixture) y con coords != origen (dy=182>60 desde C0,
    declarado: ejerce la rama de consumo con disparo de
    pullrefresh por el adjunto); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: picker añadido al fixture B115 por escritura
    directa del modelo con objeto libre `0x4a00` (distinto del
    `0x4300` del scroll del fixture B27, como en B211; vista
    UIPickerView `(20,150,200,144)` con 2 componentes x 3 filas y
    selección inicial [0,0], delegate registrado) + stubs: Thumb
    `bx lr` `0x4770@0x7100` para el IMP moved de VistaPrueba
    (ejercido al drenar por la cadena genérica con handler, como
    en B208) y ARM `bx lr` `@0x7500` para el delegate del picker
    (no ejercido: ni la sonda ni el drenado lo inician). MEDIDO
    en sonda (precedencia trazada con líneas de esta rama):
    guarda-latch pasa → guard B143 no sale (pendiente no bypass)
    → guarda solo-began no aplica (sel moved) → BLOQUE PAN rama
    de consumo con coords!=origen (`dyld.go:7599-7600` en esta rama:
    `aplicarPan(x,y)`; dispara el pullrefresh una vez
    si dy>umbral con adjunto —dy=182>60 en el tope, Diag de
    arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como gesto consumido también para moved
    —`panActivo=false` incondicional en la rama, `:7522`—;
    extracción por touchesEnded+C1 excluyendo bypass NO
    encuentra candidato porque el pendiente es moved (`:7534`:
    el ítem moved queda intacto en cola, `tocoPendiente`
    recalculado a él `:7543-7545`); retorna `true` sin iniciar
    evento — la cadena idle (picker/…) ni se alcanza). Log
    literal: `refrescando=true panActivo=false offsetY=0
    arranques=1 UIControl=0 pickerDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 sel=[0 0]
    pickerActivo=false`. Observables asertados tras la sonda:
    pan cerrado por consumo, pull disparado exactamente una vez
    (refrescando true por getter), offset del scroll exactamente
    el previo leído del modelo (0: en el tope, dy descendente
    clampea a 0), picker NO seleccionado (selección==previa
    leída del modelo, `pickerActivo==false` leído, Diag
    UIPickerView sin delta, sin marcas, `EventoActivo==false`:
    el consumo no inicia evento en esta rama), moved intacto en
    cola por sel/coords reasertadas con espejo recalculado a él,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda
    atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Después drena por producción
    (`Ejecutar` en terminada, AtenderFlujoEventos): el moved se
    entrega exactamente una vez por la cadena genérica con el
    pan ya cerrado por la sonda —endpoint de
    `enviarToqueSelector` con handler (`dyld.go:5577-5580`:
    inicia el evento del IMP e incrementa `ToquesEntregados`
    sin sumar `EventosBucle` en este tramo, Δ`ToquesEntregados`
    drenado==1 y Δ`EventosBucle` drenado==0 medidos, como en
    B187/B208) SIN cambiar la selección nunca: condicionado a
    la captura armada, sin `pickerActivo` el moved no alcanza
    el despachador, y aun con captura armada la selección solo
    se fija para touchesEnded en esta rama (despachador de
    picker invocado solo bajo touchesEnded en
    `enviarToqueSelector`; conteo estricto selección==previa,
    `pickerActivo==false` y Diag de picker==0 de principio a
    fin del drenado del moved). Sin ended de cierre afirmado en
    este escenario (como en B208): la secuencia termina con el
    drenado del moved —cola vacía, selección intacta—; ningún
    tramo selecciona de principio a fin. Δ totales por tramos
    (sonda 0/0 + drenado 1/0), refrescando true sostenido desde
    la sonda, pan sigue cerrado (sin began intermedio), sin
    marcas. La vía de cierre del evento genérico al drenar es
    SOLO `Ejecutar` en terminada, SIN rama fallback de arnés en
    el código (condición de destino en B189): la aserción de
    pasos es incondicional en el test (exactamente 3 pasos,
    Fatal si difiere; medido, sin cierre por arnés en este pin
    ni en el código). Contraste obligatorio en una frase: B208
    fijó el moved sobre SEGMENTADO con pan (consumo sin
    extracción, drenado genérico sin cambiar la selección);
    B211 fijó el ended sobre PICKER con pan consumido+extraído
    sin cambiar nunca la selección; aquí el moved sobre picker
    ni se selecciona en la sonda ni al drenar, y el picker
    nunca cambia en ningún tramo del retenido. Sin began/moved
    intermedio afirmado fuera de los declarados (armado +
    retenido).
  - SEGUIMIENTO B213 (commit `657da3f1`, tests-only): guarda
    solo-began con began pendiente sobre un UIPickerView y pan
    armado desde fuera, coords != origen
    (`TestIdleBeganPickerPanActivoB213`): complemento con picker
    de B209 (began sobre segmentado con pan armado desde fuera:
    guarda anterior al bloque pan en la sonda; al drenar la
    captura began de segmentado tomó el gesto sin cambiar la
    selección y el pan conservó C0; ended de cierre cambió la
    selección una vez) y B205 (began sobre stepper).
    Verificación previa del encargo: el texto recibido describe
    exactamente este escenario (began sobre picker con
    coords!=origen, pan armado desde fuera del control como en
    B211/B212, guarda solo-began actuando en la sonda) y coincide
    con la lectura de esta rama; sin discrepancia —la captura
    began de picker precede a la de pan (`dyld.go:5328-5336`),
    por eso el armado va fuera del frame y se aserta
    `pickerActivo==false` tras armar—. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,40) entregado
    directo FUERA del picker sobre el scroll que ARMA el pan
    (origen leído de `panX0/panY0`, `panScroll` leído,
    `pickerActivo==false` leído tras armar; adjunto de refresh
    del escenario B115: con dy>umbral la sonda NO debe disparar
    el pull —arranques==0 con adjunto es observable y refuerza
    que la guarda frena antes del bloque pan—); (b) evento
    ocupado abierto y segundo touchesBegan@C1=(170,222) encolado
    SIN entregar por `EnviarToque` began con bucle ocupado,
    DENTRO de la fila destino del UIPickerView añadido al fixture
    verificado POR OBSERVABLE (geometría leída del modelo:
    picker `(20,150,200,144)` con 2 componentes x 3 filas de
    `altoFilaPicker`=36; componente/fila destino re-derivados
    por la regla de esta rama
    (comp=(x-effX)/anchoComponentePicker==1,
    fila=(y-effY)/altoFilaPicker==2); selección PREVIA capturada
    sin manipularla: [0,0], estado inicial declarado del
    fixture) y con coords != origen (dy=182>60 desde C0,
    declarado); (c) cierre sin preservar ⇒ terminada con latch
    liberado B138 por camino real. Fixture declarado: picker
    añadido al fixture B115 por escritura directa del modelo con
    objeto libre `0x4a00` (distinto del `0x4300` del scroll del
    fixture B27, como en B211/B212; vista UIPickerView
    `(20,150,200,144)` con 2 componentes x 3 filas y selección
    inicial [0,0], delegate registrado) + stub ARM `bx lr`
    `@0x7500` para el delegate del picker (no ejercido en sonda
    ni en el drenado del began; ejercido solo en el cierre si
    Ejecutar alcanzara su evento). MEDIDO en sonda (guarda
    trazada anterior al bloque pan por lectura de esta rama):
    guarda-latch pasa → guard B143 no sale (pendiente no bypass)
    → GUARDA SOLO-BEGAN retorna `false` ANTES del bloque pan
    (`dyld.go:7595-7597`). Observables asertados tras la sonda:
    pan SIGUE ARMADO con `panX0/panY0`==C0 intactos leídos del
    modelo (no solo `panActivo=true`), sin disparo (arranques
    sin delta sobre la base, refrescando false sostenido pese a
    dy>umbral con adjunto, offset intacto leído), picker NO
    seleccionado (selección==previa leída del modelo,
    `pickerActivo==false` leído, Diag de picker sin delta, sin
    marcas, `EventoActivo==false`), began intacto en cola por
    sel/coords reasertadas con espejo a C1,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=true
    origen=(160,40) offsetY=0 arranques=0 UIControl=0
    pickerDiag=0 gesto=0 activo=false cola=1 entregadosDelta=0
    eventosDelta=0 sel=[0 0] pickerActivo=false`. Después drena
    por producción vía `Ejecutar` en terminada: la captura began
    de picker (`dyld.go:5328-5336`, anterior a la de pan
    `dyld.go:5442`) toma el gesto SIN cambiar la selección
    (`pickerActivo==true` leído, Diag gesto iniciado ==1
    atribuido al drenado, selección intacta, Δ ambos ==0 en ese
    tramo) y el pan NO se rearme (conserva origen C0 intacto
    leído: la captura retorna antes del bloque de pan, como en
    B201/B205/B209). Mecanismo condicionado a `pickerActivo`
    (verificado por lectura, lección B200/B201): sin captura
    armada el began no selecciona; con ella armada, el ended sí
    aplica la selección según SU punto (`dyld.go:5342-5347`).
    El ended de cierre declarado a las mismas coords C1 se
    entrega por producción con `pickerActivo` armado y SÍ cambia
    la selección exactamente una vez por esa vía
    (`aplicarPickerDesdeXY`, `dyld.go:5342-5347`: [0,0]->[0,2],
    Δ`EventosBucle`==1 en ese tramo, Δ`ToquesEntregados`==0,
    Diag didSelectRow TOTAL==1 solo por el cierre), sin disparo
    espurio del pull. Diag de arranques TOTAL == 0 en todo el
    escenario (sonda 0 + drenado began 0 + cierre 0: ningún tramo
    disparó el pull), refrescando false sostenido, cola vacía,
    sin marcas (el pan queda armado sin rearmar: hecho medido de
    la captura de picker, declarado). La vía de cierre del
    evento del delegate al cierre fue medida por bifurcación
    declarada desde la cabecera del test: `Ejecutar` NO terminó
    el evento en 100 pasos (medido con log) y se cerró por
    SvcEventoFin de arnés rotulado como tal
    (`SvcEventoFin-de-arnes`, pasos Ejecutar ==100 asertados
    antes del arnés; nunca se afirma que el stub ni Ejecutar lo
    terminaron por esa vía). Contraste obligatorio en una frase:
    B209 fijó esta guarda con SEGMENTADO (coords!=origen: frena
    antes del bloque pan; al drenar la captura de segmentado
    tomó el gesto sin cambiar la selección y el pan conservó
    C0); B212 fijó el moved sobre PICKER con pan (bloque pan
    consume sin extraer, nunca seleccionado); aquí el began
    sobre picker ni siquiera alcanza el bloque pan en la sonda,
    y al drenar la captura began de picker (anterior a la de
    pan) toma el gesto sin cambiar la selección todavía: la
    selección solo cambia una vez, en el ended de cierre
    declarado. Sin began/moved intermedio afirmado fuera de los
    declarados (armado + retenido).
  - SEGUIMIENTO B214 (commit `f7bab06e`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre un
    UIPickerView, vía alternativa (B) declarada
    (`TestIdleBeganPickerOrigenPanActivoB214`): complemento en
    origen de B213 (began sobre picker con coords!=origen y pan
    armado desde fuera: guarda anterior al bloque pan en la
    sonda; al drenar la captura began de picker tomó el gesto
    sin cambiar la selección y el pan conservó C0) y simétrico
    con segmentado de B210 (began en el origen sobre segmentado por
    la vía B) y B206 (began en el origen sobre stepper por la
    vía B). REALIZACIÓN DECLARADA (fijada por lectura antes de
    montar, según el refuerzo): la realización (A) enunciada
    es geométricamente inconsistente —C0 no puede estar a la
    vez fuera del picker (para armar el pan) y dentro (para que
    el segundo began caiga sobre el picker con
    coords==origen)— y, con C0 dentro del picker, el PRIMER
    began lo captura el picker (`enviarToqueSelector`,
    `dyld.go:5328-5336`: la captura began de picker precede a
    la de pan `dyld.go:5442`, medido en B213), así que el pan
    NUNCA arma con origen C0 dentro del picker por la vía real.
    Se ejecuta la vía (B): primer began captura picker sin
    seleccionar ni armar pan, sonda por la guarda solo-began sin
    consumir, drenado por recaptura de picker sin seleccionar,
    ended de cierre que selecciona exactamente una vez —sin
    deshabilitar el control ni manipular el modelo para forzar
    el armado, como en B202/B206/B210—. El atajo con un control
    previo activo (sliderActivo/stepperActivo/segmentadoActivo,
    que saltaría la captura began de picker en `dyld.go:5328`)
    exigiría un gesto previo sin terminar preparado fuera de
    esta secuencia: es staging forzado no declarado, no una vía
    real de la realización (A); por eso no cuenta como vía no
    forzada (condición menor del crítico B214). NOTA DE
    NO-DISCRIMINACIÓN (condición de destino, incorporada desde
    el diseño): con coords==origen (y aquí además sin pan
    armado) este pin NO discrimina observacionalmente la
    guarda solo-began frente a B158+guarda-no-ended —sin la
    guarda, el bloque pan se saltaría por `panActivo==false`
    (o la sub-rama de tap no desarmaría con began pendiente,
    `dyld.go:7637`) y la guarda no-ended retornaría con el
    mismo observable Δ0/0—; la atribución vale por lectura del
    orden (B143 `dyld.go:7576-7587`, solo-began
    `dyld.go:7595-7597`, bloque pan `dyld.go:7598`). Sobre el
    no-rearme al drenar: con C0 dentro del picker el observable
    que lo discrimina es `panActivo==false` sostenido con
    `panX0/panY0`/`panScroll` a cero leídos (el pan nunca armó,
    así que no hay rearme que observar: declarado
    indeterminado por construcción más allá de ese hecho).
    Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(170,222) entregado directo: la captura began
    de picker gana (`pickerActivo=true`, Diag gesto iniciado,
    selección intacta) y el pan NO arma (`panActivo==false`
    leído: hecho medido central de este pin). Picker verificado
    POR OBSERVABLE (frame `(20,150,200,144)` leído del modelo,
    dentro del scroll `(0,0,320,240)` del fixture B115; C0 en
    la fila destino re-derivada por la regla de esta rama
    (comp=(x-effX)/anchoComponentePicker==1,
    fila=(y-effY)/altoFilaPicker==2); selección PREVIA capturada
    sin manipularla: [0,0], estado inicial declarado del
    fixture); adjunto de refresh del escenario B115 (ningún
    tramo debe disparar el pull: arranques==0 observable).
    (b) evento ocupado abierto y segundo touchesBegan@C0
    encolado SIN entregar por `EnviarToque` began con bucle
    ocupado, con coords IGUALES al origen exacto (x/y del ítem
    == C0 secundario: el punto de la captura previa, 170,222,
    asertadas en pre-sonda; espejo sel==touchesBegan verificado).
    (c) cierre sin preservar ⇒ terminada con latch liberado B138
    por camino real. Fixture declarado: picker añadido al
    fixture B115 por escritura directa del modelo con objeto
    libre `0x4a00` (distinto del `0x4300` del scroll del fixture
    B27, como en B211-B213) + stub ARM `bx lr` `@0x7500` para la
    acción del picker (ejercido solo en el cierre si Ejecutar
    alcanzara su evento). MEDIDO en sonda (guarda trazada
    anterior al bloque pan por lectura de esta rama, con la
    nota de no-discriminación de arriba): guarda-latch pasa →
    guard B143 no sale (pendiente no bypass) → GUARDA SOLO-BEGAN
    retorna `false` ANTES del bloque pan (`dyld.go:7595-7597`).
    Observables asertados tras la sonda: pan sigue SIN armar
    (`panActivo==false` leído, nunca armó), sin disparo
    (arranques sin delta sobre la base, refrescando false
    sostenido, offset intacto leído), picker no seleccionado
    (selección==previa leída, `pickerActivo==true` sostenido
    del primer began —sin captura nueva: Diag gesto sin delta
    en la sonda—, sin marcas, `EventoActivo==false`), began
    intacto en cola por sel/coords reasertadas con espejo a C0,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=false
    pickerActivo=true offsetY=0 arranques=0 UIControl=0
    pickerDiag=0 gesto=1 activo=false cola=1 entregadosDelta=0
    eventosDelta=0 sel=[0 0]`. Después drena por producción vía
    `Ejecutar` en terminada: la captura began de picker
    recaptura el gesto sin cambiar la selección
    (`pickerActivo==true` leído, Diag gesto ==2 en total:
    primer began + este drenado; selección intacta; Δ ambos ==0
    en ese tramo; el pan sigue sin armar —`panActivo==false`,
    `panX0/panY0` a cero leídos—). Mecanismo condicionado a
    `pickerActivo` (verificado por lectura, lección
    B200/B201): sin captura armada el began no selecciona; con
    ella armada, el ended sí aplica la selección según SU punto
    (`dyld.go:5342-5347`). El ended de cierre declarado a las
    mismas coords C0 se entrega por producción con
    `pickerActivo` armado y SÍ cambia la selección exactamente
    una vez por esa vía (`aplicarPickerDesdeXY`,
    `dyld.go:5342-5347`: [0,0]->[0,2], Δ`EventosBucle`==1 en
    ese tramo, Δ`ToquesEntregados`==0, Diag didSelectRow
    TOTAL==1 solo por el cierre), sin disparo espurio del pull.
    Diag de arranques TOTAL == 0 en todo el escenario (ningún
    tramo armó pan ni disparó el pull), refrescando false
    sostenido, `panActivo==false` sostenido, cola vacía, sin
    marcas. La vía de cierre del evento del delegate al cierre
    fue medida por bifurcación declarada desde la cabecera del
    test: `Ejecutar` NO terminó el evento en 100 pasos (medido
    con log, como en B213 para este mismo delegate) y se cerró
    por SvcEventoFin de arnés rotulado como tal
    (`SvcEventoFin-de-arnes`, pasos Ejecutar ==100 asertados
    antes del arnés; nunca se afirma que el stub ni Ejecutar lo
    terminaron por esa vía). Contraste obligatorio en una
    frase: B210 fijó esta guarda en el origen con SEGMENTADO
    por la vía (B) (el pan nunca armó con origen dentro del
    segmentado; drenado por captura de segmentado sin cambiar
    la selección); B213 fijó el began sobre PICKER con
    coords!=origen y pan armado desde fuera (guarda anterior al
    bloque pan; al drenar la captura de picker tomó el gesto
    sin cambiar la selección y el pan conservó C0); aquí el
    began en el origen sobre picker ni siquiera alcanza el
    bloque pan en la sonda —porque con C0 dentro del picker el
    pan nunca puede armar por la vía real— y el picker nunca
    cambia la selección en ningún tramo del retenido, solo en
    el ended de cierre declarado. Sin began/moved intermedio
    afirmado fuera de los declarados (primer began capturado +
    retenido).
  - SEGUIMIENTO B215 (commit `2446d2ff`, tests-only): precedencia
    del bloque pan con ended pendiente sobre un UIPageControl y
    pan armado desde fuera, coords != origen
    (`TestIdleEndedPagePanActivoB215`): complemento con page
    control de B211 (ended sobre picker: el bloque pan
    consume+extrae sin cambiar la selección) y B207
    (precedencia para segmentado). Verificación previa del
    encargo: el texto recibido describe exactamente este escenario
    (ended sobre page control con coords!=origen, pan armado
    desde fuera del control como en B211-B213, precedencia del
    bloque pan) y coincide con la lectura de esta rama; sin
    discrepancia —la captura began de page control precede a la
    de pan en esta rama, por eso el armado va fuera del frame y
    se aserta `paginaActivo==false` tras armar; y sin pan el
    ended no consume por guarda de tracking según B169: aquí
    manda el bloque pan, anterior a la cadena—. Secuencia real
    sin manipular latch/`panActivo`: (a) began@C0=(160,40)
    entregado directo FUERA del page control sobre el scroll que
    ARMA el pan (origen leído de `panX0/panY0`, `panScroll`
    leído, `paginaActivo==false` leído tras armar; adjunto de
    refresh del escenario B115/B211: el disparo del pull en la
    sonda es la evidencia fuerte junto al offset); (b) evento
    ocupado abierto y touchesEnded@C1=(170,168) encolado SIN
    entregar por `EnviarToque` ended con bucle ocupado, DENTRO
    del frame efectivo del UIPageControl añadido al fixture
    verificado POR OBSERVABLE (geometría leída del modelo: page
    control `(20,150,200,36)` con 5 páginas; C1 en su mitad
    derecha re-derivado de esos campos: sin pan, un ended
    capturado aplicaría +1 página (2->3), distinto de la previa;
    página PREVIA capturada sin manipularla: 2, estado inicial
    declarado del fixture) y con coords != origen (dy=128>60
    desde C0, declarado: ejerce la rama de consumo con disparo
    de pullrefresh por el adjunto como evidencia fuerte); (c)
    cierre sin preservar ⇒ terminada con latch liberado B138 por
    camino real. Fixture declarado: page control añadido al
    fixture B115 por escritura directa del modelo con objeto
    libre `0x4b00` (distinto del `0x4300` del scroll del fixture
    B27, como en B207-B214; vista UIPageControl
    `(20,150,200,36)` con 5 páginas y página inicial 2,
    target/acción registrados con stub ARM `bx lr` `@0x7300` no
    ejercido: la acción ni se inicia en la sonda ni al drenar
    —el ítem ya extraído—). Contraste obligatorio en una frase:
    B169 caracterizó el ended-sobre-page-control SIN pan como
    no-consumido por guarda de tracking (sin captura ni cambio
    de página en la sonda idle, drenado genérico contado sin
    mutar página); B211 fijó la precedencia para picker (bloque
    pan consume+extrae sin cambiar nunca la selección); aquí el
    único cambio de estado es `panActivo=true` con
    coords!=origen y el consumidor pasa a ser el bloque pan,
    anterior en la ruta a guarda solo-began/cadena/fallback, sin
    cambiar nunca la página. MEDIDO en sonda (precedencia
    trazada con líneas de esta rama): guarda-latch pasa → guard
    B143 no sale (pendiente no bypass) → guarda solo-began no
    aplica (sel ended) → BLOQUE PAN rama de consumo con
    coords!=origen (`dyld.go:7599-7600` en esta rama:
    `aplicarPan(x,y)`; dispara el pullrefresh una vez
    si dy>umbral con adjunto —dy=128>60 en el tope, Diag de
    arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como ended consumido `panActivo=false`,
    `:7522`; extracción B138 del ended por sel+coords excluyendo
    bypass, `:7534-7536`; retorna `true` sin iniciar evento) — la
    cadena idle (page control/…) ni se alcanza, ni la guarda de
    tracking se ejercita. Observables asertados tras la sonda:
    pan cerrado por consumo, pull disparado exactamente una vez
    en la sonda (refrescando true por getter), offset del scroll
    exactamente el previo leído del modelo (0: en el tope, dy
    descendente clampea a 0), page control NO cambiado de
    página (página==previa leída del modelo, `paginaActivo==false`
    leído, Diag de page control (`valueChanged -> IMP`) sin
    delta, sin marcas, `EventoActivo==false`: el consumo no
    inicia evento en esta rama), ended extraído (cola sin el
    ítem; `tocoPendiente=false`, espejo apagado leídos del
    modelo), Δ sonda ==0/0 contra bases atribuidos a la vía del
    bloque pan (retorna antes de incrementar e iniciar). Log
    literal: `refrescando=true panActivo=false offsetY=0
    arranques=1 UIControl=0 pageDiag=0 activo=false cola=0
    entregadosDelta=0 eventosDelta=0 pagina=2
    paginaActivo=false`. Después drena/cierra SIN repetir: no
    queda nada en cola ni evento iniciado por la sonda (la rama
    de consumo no inicia ninguno en esta rama), así que el cierre
    es el bucle `Ejecutar` en terminada saliendo en 0 pasos
    ASERTADOS en el test (Fatal explícito si `pasos != 0`, conteo
    asertado y no solo logueado) sin afirmar drenado alguno sobre
    un evento inexistente; la página nunca cambia en todo el
    escenario (conteo estricto página==previa y Diag de page
    control==0 de principio a fin porque el ítem ya fue extraído
    por la rama de consumo), Δ totales atribuidos por tramos
    (sonda == todos los Δ; drenado == 0 porque no queda nada),
    cola vacía. Sin began/moved intermedio afirmado fuera del
    began armado declarado.
  - SEGUIMIENTO B216 (commit `1f7cdcc9`, tests-only): precedencia
    del bloque pan con moved pendiente sobre un UIPageControl y
    pan armado desde fuera, coords != origen
    (`TestIdleMovedPagePanActivoB216`): complemento con page
    control de B212 (moved sobre picker con pan: consume sin
    extraer, drenado genérico sin cambiar la selección) y B208
    (moved sobre segmentado con pan). Verificación previa del
    encargo: el texto recibido describe exactamente este escenario
    (moved sobre page control con coords!=origen, pan armado
    desde fuera del control como en B215, precedencia del bloque
    pan sin cambiar nunca la página) y coincide con la lectura de
    esta rama; sin discrepancia —la captura began de page control
    precede a la de pan en esta rama, por eso el armado va fuera
    del frame y se aserta `paginaActivo==false` tras armar; y sin
    pan el moved tampoco consume por guarda de tracking según
    B169: aquí manda el bloque pan—. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,40) entregado
    directo FUERA del page control sobre el scroll que ARMA el
    pan (origen leído de `panX0/panY0`, `panScroll` leído,
    `paginaActivo==false` leído tras armar; adjunto de refresh
    del escenario B115/B215: el disparo del pull en la sonda es
    la evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesMoved@C1=(170,168) encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, DENTRO del frame
    efectivo del UIPageControl añadido al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: page control
    `(20,150,200,36)` con 5 páginas; C1 en su mitad derecha
    re-derivado de esos campos: sin pan, un ended capturado
    aplicaría +1 página (2->3), distinto de la previa; página
    PREVIA capturada sin manipularla: 2, estado inicial declarado
    del fixture) y con coords != origen (dy=128>60 desde C0,
    declarado: ejerce la rama de consumo con disparo de
    pullrefresh por el adjunto); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: page control añadido al fixture B115 por escritura
    directa del modelo con objeto libre `0x4b00` (distinto del
    `0x4300` del scroll del fixture B27, como en B215; vista
    UIPageControl `(20,150,200,36)` con 5 páginas y página
    inicial 2, target/acción registrados) + stubs: Thumb `bx lr`
    `0x4770@0x7100` para el IMP moved de VistaPrueba (ejercido
    al drenar por la cadena genérica con handler, como en B212)
    y ARM `bx lr` `@0x7300` para la acción del page control (no
    ejercido: ni la sonda ni el drenado la inician). MEDIDO en
    sonda (precedencia trazada con líneas de esta rama):
    guarda-latch pasa → guard B143 no sale (pendiente no bypass)
    → guarda solo-began no aplica (sel moved) → BLOQUE PAN rama
    de consumo con coords!=origen (`dyld.go:7599-7600` en esta rama:
    `aplicarPan(x,y)`; dispara el pullrefresh una vez
    si dy>umbral con adjunto —dy=128>60 en el tope, Diag de
    arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como gesto consumido también para moved
    —`panActivo=false` incondicional en la rama, `:7601`—;
    extracción por touchesEnded+C1 excluyendo bypass NO
    encuentra candidato porque el pendiente es moved (`:7534`:
    el ítem moved queda intacto en cola, `tocoPendiente`
    recalculado a él `:7543-7545`); retorna `true` sin iniciar
    evento — la cadena idle (page control/…) ni se alcanza).
    Log literal: `refrescando=true panActivo=false offsetY=0
    arranques=1 UIControl=0 pageDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 pagina=2
    paginaActivo=false`. Observables asertados tras la sonda:
    pan cerrado por consumo, pull disparado exactamente una vez
    (refrescando true por getter), offset del scroll exactamente
    el previo leído del modelo (0: en el tope, dy descendente
    clampea a 0), page control NO cambiado (página==previa leída
    del modelo, `paginaActivo==false` leído, Diag de page
    control (`valueChanged -> IMP`) sin delta, sin marcas,
    `EventoActivo==false`: el consumo no inicia evento en esta
    rama), moved intacto en cola por sel/coords reasertadas con
    espejo recalculado a él, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 en la sonda atribuidos a la vía del bloque
    pan (retorna antes de incrementar e iniciar). Después drena
    por producción (`Ejecutar` en terminada, AtenderFlujoEventos):
    el moved se entrega exactamente una vez por la cadena
    genérica con el pan ya cerrado por la sonda —endpoint de
    `enviarToqueSelector` con handler (`dyld.go:5577-5580`:
    inicia el evento del IMP e incrementa `ToquesEntregados`
    sin sumar `EventosBucle` en este tramo, Δ`ToquesEntregados`
    drenado==1 y Δ`EventosBucle` drenado==0 medidos, como en
    B187/B212) SIN cambiar la página nunca: condicionado a la
    captura armada, sin `paginaActivo` el moved no alcanza el
    despachador, y aun con captura armada la página solo se
    aplica para touchesEnded en esta rama (despachador de page
    control invocado solo bajo touchesEnded en
    `enviarToqueSelector`; conteo estricto página==previa,
    `paginaActivo==false` y Diag de page control==0 de principio
    a fin del drenado del moved). Sin ended de cierre afirmado
    en este escenario (como en B212): la secuencia termina con
    el drenado del moved —cola vacía, página intacta—; ningún
    tramo cambia de página de principio a fin. Δ totales por
    tramos (sonda 0/0 + drenado 1/0), refrescando true sostenido
    desde la sonda, pan sigue cerrado (sin began intermedio),
    sin marcas. La vía de cierre del evento genérico al drenar
    es SOLO `Ejecutar` en terminada, SIN rama fallback de arnés
    en el código (condición de destino en B189): la aserción de
    pasos es incondicional en el test (exactamente 3 pasos,
    Fatal si difiere; medido, sin cierre por arnés en este pin
    ni en el código). Contraste obligatorio en una frase: B212
    fijó el moved sobre PICKER con pan (consumo sin extracción,
    drenado genérico sin cambiar la selección); B215 fijó el
    ended sobre PAGECONTROL con pan consumido+extraído sin
    cambiar nunca la página; aquí el moved sobre page control
    ni cambia de página en la sonda ni al drenar, y el control
    nunca cambia en ningún tramo del retenido. Sin began/moved
    intermedio afirmado fuera de los declarados (armado +
    retenido).
  - SEGUIMIENTO B217 (commit `a5ddb2dc`, tests-only): guarda
    solo-began con began pendiente sobre un UIPageControl y pan
    armado desde fuera, coords != origen
    (`TestIdleBeganPagePanActivoB217`): complemento con page
    control de B213 (began sobre picker con pan armado desde
    fuera: guarda anterior al bloque pan en la sonda; al drenar
    la captura began de picker tomó el gesto sin cambiar la
    selección y el pan conservó C0; ended de cierre cambió la
    selección una vez) y B209 (began sobre segmentado).
    Verificación previa del encargo: el texto recibido describe
    exactamente este escenario (began sobre page control con
    coords!=origen, pan armado desde fuera del control como en
    B215/B216, guarda solo-began actuando en la sonda) y coincide
    con la lectura de esta rama; sin discrepancia —la captura
    began de page control precede a la de pan
    (`dyld.go:5348-5359`), por eso el armado va fuera del frame y
    se aserta `paginaActivo==false` tras armar—. Secuencia real
    sin manipular latch/`panActivo`: (a) began@C0=(160,40)
    entregado directo FUERA del page control sobre el scroll que
    ARMA el pan (origen leído de `panX0/panY0`, `panScroll`
    leído, `paginaActivo==false` leído tras armar; adjunto de
    refresh del escenario B115: con dy>umbral la sonda NO debe
    disparar el pull —arranques==0 con adjunto es observable y
    refuerza que la guarda frena antes del bloque pan—); (b)
    evento ocupado abierto y segundo touchesBegan@C1=(170,168)
    encolado SIN entregar por `EnviarToque` began con bucle
    ocupado, DENTRO del frame efectivo del UIPageControl añadido
    al fixture verificado POR OBSERVABLE (geometría leída del
    modelo: page control `(20,150,200,36)` con 5 páginas; C1 en
    su mitad derecha re-derivado de esos campos: un ended
    capturado aplicaría +1 página (2->3), distinto de la previa;
    página PREVIA capturada sin manipularla: 2, estado inicial
    declarado del fixture) y con coords != origen (dy=128>60
    desde C0, declarado); (c) cierre sin preservar ⇒ terminada
    con latch liberado B138 por camino real. Fixture declarado:
    page control añadido al fixture B115 por escritura directa
    del modelo con objeto libre `0x4b00` (distinto del `0x4300`
    del scroll del fixture B27, como en B215/B216; vista
    UIPageControl `(20,150,200,36)` con 5 páginas y página
    inicial 2, target/acción registrados) + stub ARM `bx lr`
    `@0x7300` para la acción (no ejercido en sonda ni en el
    drenado del began; ejercido solo en el cierre vía Ejecutar).
    MEDIDO en sonda (guarda trazada anterior al bloque pan por
    lectura de esta rama): guarda-latch pasa → guard B143 no
    sale (pendiente no bypass) → GUARDA SOLO-BEGAN retorna
    `false` ANTES del bloque pan (`dyld.go:7595-7597`).
    Observables asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido pese a dy>umbral con
    adjunto, offset intacto leído), page control NO cambiado
    (página==previa leída del modelo, `paginaActivo==false`
    leído, Diag de page control sin delta, sin marcas,
    `EventoActivo==false`), began intacto en cola por sel/coords
    reasertadas con espejo a C1, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 asertados contra bases. Log literal:
    `refrescando=false panActivo=true origen=(160,40) offsetY=0
    arranques=0 UIControl=0 pageDiag=0 gesto=0 activo=false
    cola=1 entregadosDelta=0 eventosDelta=0 pagina=2
    paginaActivo=false`. Después drena por producción vía
    `Ejecutar` en terminada: la captura began de page control
    (`dyld.go:5348-5359`, anterior a la de pan `dyld.go:5442`)
    toma el gesto SIN cambiar la página (`paginaActivo==true`
    leído, Diag gesto iniciado ==1 atribuido al drenado, página
    intacta, Δ ambos ==0 en ese tramo) y el pan NO se rearme
    (conserva origen C0 intacto leído: la captura retorna antes
    del bloque de pan, como en B201/B205/B209/B213). Mecanismo
    condicionado a `paginaActivo` (verificado por lectura,
    lección B200/B201): sin captura armada el began no cambia
    de página; con ella armada, el ended sí aplica el cambio
    según SU mitad (`dyld.go:5365-5371`). El ended de cierre
    declarado a las mismas coords C1 se entrega por producción
    con `paginaActivo` armado y SÍ cambia la página exactamente
    una vez por esa vía (`aplicarPaginaDesdeXY` zona +,
    `dyld.go:5365-5371`: 2->3, Δ`EventosBucle`==1 en ese tramo,
    Δ`ToquesEntregados`==0, Diag valueChanged TOTAL==1 solo por
    el cierre), sin disparo espurio del pull. Diag de arranques
    TOTAL == 0 en todo el escenario (sonda 0 + drenado began 0 +
    cierre 0: ningún tramo disparó el pull), refrescando false
    sostenido, cola vacía, sin marcas (el pan queda armado sin
    rearmar: hecho medido de la captura de page control,
    declarado). La vía de cierre del evento de la acción al
    cierre fue medida por bifurcación declarada desde la
    cabecera del test: `Ejecutar` en terminada SÍ terminó el
    evento en exactamente 2 pasos ASERTADOS en la rama Ejecutar
    (Fatal si difiere; medido —como en B209 para este mismo
    tipo de cierre—; sin cierre por arnés en este pin).
    Contraste obligatorio en una frase: B213 fijó esta guarda
    con PICKER (coords!=origen: frena antes del bloque pan; al
    drenar la captura de picker tomó el gesto sin cambiar la
    selección y el pan conservó C0); B216 fijó el moved sobre
    PAGECONTROL con pan (bloque pan consume sin extraer, nunca
    cambiado); aquí el began sobre page control ni siquiera
    alcanza el bloque pan en la sonda, y al drenar la captura
    began de page control (anterior a la de pan) toma el gesto
    sin cambiar la página todavía: la página solo cambia una
    vez, en el ended de cierre declarado. Sin began/moved
    intermedio afirmado fuera de los declarados (armado +
    retenido).
  - SEGUIMIENTO B218 (commit `1fc0f228`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre un
    UIPageControl, vía alternativa (B) declarada
    (`TestIdleBeganPageOrigenPanActivoB218`): complemento en
    origen de B217 (began sobre page control con coords!=origen
    y pan armado desde fuera: guarda anterior al bloque pan en
    la sonda; al drenar la captura began de page control tomó
    el gesto sin cambiar la página y el pan conservó C0; ended
    de cierre cambió la página una vez) y simétrico con B214
    (began en el origen sobre picker por la vía B) y B210 (began en el origen sobre segmentado por la
    vía B) y B206 (began en el origen sobre stepper por la vía
    B). REALIZACIÓN DECLARADA (fijada por lectura antes de
    montar, según el refuerzo): la realización (A) enunciada es
    geométricamente inconsistente —C0 no puede estar a la vez
    fuera del page control (para armar el pan) y dentro (para
    que el segundo began caiga sobre el page control con
    coords==origen)— y, con C0 dentro del page control, el
    PRIMER began lo captura el page control
    (`enviarToqueSelector`, `dyld.go:5348-5359`: la captura
    began de page control precede a la de pan `dyld.go:5442`,
    medido en B217), así que el pan NUNCA arma con origen C0
    dentro del page control por la vía real de este fixture (sin ningún
    *Activo previo armado, que saltaría la captura began de page control
    y sería staging forzado, no una vía no forzada; condición menor del
    crítico B218). Se ejecuta la vía
    (B): primer began captura page control sin cambiar la
    página ni armar pan, sonda por la guarda solo-began sin
    consumir, drenado por recaptura de page control sin cambiar
    la página, ended de cierre que cambia la página exactamente
    una vez —sin deshabilitar el control ni manipular el modelo
    para forzar el armado, como en B202/B206/B210/B214—. NOTA DE
    NO-DISCRIMINACIÓN (condición de destino, incorporada desde
    el diseño): con coords==origen (y aquí además sin pan
    armado) este pin NO discrimina observacionalmente la
    guarda solo-began frente a B158+guarda-no-ended —sin la
    guarda, el bloque pan se saltaría por `panActivo==false`
    (o la sub-rama de tap no desarmaría con began pendiente,
    `dyld.go:7637`) y la guarda no-ended retornaría con el
    mismo observable Δ0/0—; la atribución vale por lectura del
    orden (B143 `dyld.go:7576-7587`, solo-began
    `dyld.go:7595-7597`, bloque pan `dyld.go:7598`). Sobre el
    no-rearme al drenar: con C0 dentro del page control el
    observable que lo discrimina es `panActivo==false`
    sostenido con `panX0/panY0`/`panScroll` a cero leídos (el
    pan nunca armó, así que no hay rearme que observar:
    declarado indeterminado por construcción más allá de ese
    hecho). Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(170,168) entregado directo: la captura began
    de page control gana (`paginaActivo=true`, Diag gesto
    iniciado, página intacta) y el pan NO arma
    (`panActivo==false` leído: hecho medido central de este
    pin). Page control verificado POR OBSERVABLE (frame
    `(20,150,200,36)` leído del modelo, dentro del scroll
    `(0,0,320,240)` del fixture B115; C0 en su mitad derecha
    re-derivado de esos campos: un ended capturado aplicaría +1
    página (2->3), distinto de la previa; página PREVIA
    capturada sin manipularla: 2, estado inicial declarado del
    fixture); adjunto de refresh del escenario B115 (ningún
    tramo debe disparar el pull: arranques==0 observable).
    (b) evento ocupado abierto y segundo touchesBegan@C0
    encolado SIN entregar por `EnviarToque` began con bucle
    ocupado, con coords IGUALES al origen exacto (x/y del ítem
    == C0 secundario: el punto de la captura previa, 170,168,
    asertadas en pre-sonda; espejo sel==touchesBegan verificado).
    (c) cierre sin preservar ⇒ terminada con latch liberado B138
    por camino real. Fixture declarado: page control añadido al
    fixture B115 por escritura directa del modelo con objeto
    libre `0x4b00` (distinto del `0x4300` del scroll del fixture
    B27, como en B215-B217) + stub ARM `bx lr` `@0x7300` para la
    acción (ejercido solo en el cierre vía Ejecutar). MEDIDO en
    sonda (guarda trazada anterior al bloque pan por lectura de
    esta rama, con la nota de no-discriminación de arriba):
    guarda-latch pasa → guard B143 no sale (pendiente no bypass)
    → GUARDA SOLO-BEGAN retorna `false` ANTES del bloque pan
    (`dyld.go:7595-7597`). Observables asertados tras la sonda:
    pan sigue SIN armar (`panActivo==false` leído, nunca armó),
    sin disparo (arranques sin delta sobre la base, refrescando
    false sostenido, offset intacto leído), page control no
    cambiado (página==previa leída, `paginaActivo==true`
    sostenido del primer began —sin captura nueva: Diag gesto
    sin delta en la sonda—, sin marcas, `EventoActivo==false`),
    began intacto en cola por sel/coords reasertadas con espejo
    a C0, Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados
    contra bases. Log literal: `refrescando=false
    panActivo=false paginaActivo=true offsetY=0 arranques=0
    UIControl=0 pageDiag=0 gesto=1 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 pagina=2`. Después drena
    por producción vía `Ejecutar` en terminada: la captura began
    de page control recaptura el gesto sin cambiar la página
    (`paginaActivo==true` leído, Diag gesto ==2 en total:
    primer began + este drenado; página intacta; Δ ambos ==0 en
    ese tramo; el pan sigue sin armar —`panActivo==false`,
    `panX0/panY0` a cero leídos—). Mecanismo condicionado a
    `paginaActivo` (verificado por lectura, lección
    B200/B201): sin captura armada el began no cambia de
    página; con ella armada, el ended sí aplica el cambio
    según SU mitad (`dyld.go:5365-5371`). El ended de cierre
    declarado a las mismas coords C0 se entrega por producción
    con `paginaActivo` armado y SÍ cambia la página exactamente
    una vez por esa vía (`aplicarPaginaDesdeXY` zona +,
    `dyld.go:5365-5371`: 2->3, Δ`EventosBucle`==1 en ese tramo,
    Δ`ToquesEntregados`==0, Diag valueChanged TOTAL==1 solo por
    el cierre), sin disparo espurio del pull. Diag de arranques
    TOTAL == 0 en todo el escenario (ningún tramo armó pan ni
    disparó el pull), refrescando false sostenido,
    `panActivo==false` sostenido, cola vacía, sin marcas. La vía
    de cierre del evento de la acción al cierre fue medida por
    bifurcación declarada desde la cabecera del test: `Ejecutar`
    en terminada SÍ terminó el evento en exactamente 2 pasos
    ASERTADOS en la rama Ejecutar (Fatal si difiere; medido
    —como en B217 para este mismo cierre—; sin cierre por arnés
    en este pin). Contraste obligatorio en una frase: B214 fijó
    esta guarda en el origen con PICKER por la vía (B) (el pan
    nunca armó con origen dentro del picker; drenado por captura
    de picker sin cambiar la selección); B217 fijó el began
    sobre PAGECONTROL con coords!=origen y pan armado desde
    fuera (guarda anterior al bloque pan; al drenar la captura
    de page control tomó el gesto sin cambiar la página y el pan
    conservó C0); aquí el began en el origen sobre page control
    ni siquiera alcanza el bloque pan en la sonda —porque con
    C0 dentro del page control el pan nunca puede armar por la
    vía real— y el control nunca cambia de página en ningún
    tramo del retenido, solo en el ended de cierre declarado.
    Sin began/moved intermedio afirmado fuera de los declarados
    (primer began capturado + retenido).
  - SEGUIMIENTO B219 (commit `05dd0a80`, tests-only): precedencia
    del bloque pan con ended pendiente sobre un
    UIBarButtonItem de UIToolbar y pan armado desde fuera,
    coords != origen (`TestIdleEndedToolbarPanActivoB219`):
    complemento con toolbar de B215 (ended sobre page control:
    el bloque pan consume+extrae sin cambiar nunca la página) y
    B211 (precedencia para picker). Verificación previa del
    encargo: el texto recibido describe exactamente este escenario
    (ended sobre toolbar con coords!=origen, pan armado desde
    fuera del control como en B215-B217, precedencia del bloque
    pan) y coincide con la lectura de esta rama; sin discrepancia
    —la captura began de toolbar precede a la de pan en esta
    rama, por eso el armado va fuera del frame y se aserta
    `toolbarActivo==false` tras armar; y sin pan el ended no
    consume por guarda de tracking según B170: aquí manda el
    bloque pan, anterior a la cadena—. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,40) entregado
    directo FUERA de la toolbar sobre el scroll que ARMA el pan
    (origen leído de `panX0/panY0`, `panScroll` leído,
    `toolbarActivo==false` leído tras armar; adjunto de refresh
    del escenario B115/B215: el disparo del pull en la sonda es
    la evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesEnded@C1=(260,170) encolado SIN entregar por
    `EnviarToque` ended con bucle ocupado, DENTRO del ítem
    destino de la UIToolbar añadida al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: toolbar
    `(20,150,290,40)` con 3 ítems en segmentos iguales; ítem
    destino re-derivado por la regla de esta rama
    (x-effX)/anchoPorÍtem == 2 («Tres»); estado previo capturado
    sin manipularlo: sin acción ejercida en ningún tramo previo,
    Diag UIToolbar==0) y con coords != origen (dy=130>60 desde
    C0, declarado: ejerce la rama de consumo con disparo de
    pullrefresh por el adjunto como evidencia fuerte); (c) cierre
    sin preservar ⇒ terminada con latch liberado B138 por camino
    real. Fixture declarado: toolbar añadida al fixture B115 por
    escritura directa del modelo con objeto libre `0x4c00`
    (distinto del `0x4300` del scroll del fixture B27, como en
    B212-B218; vista UIToolbar `(20,150,290,40)` con 3 ítems
    Uno/Dos/Tres habilitados y acciones registradas con stubs ARM
    `bx lr` `@0x7400/0x7410/0x7420` no ejercidos: ninguna acción
    se inicia en la sonda ni al drenar —el ítem ya extraído—).
    Contraste obligatorio en una frase: B170 caracterizó el
    ended-sobre-toolbar SIN pan como no-consumido por guarda de
    tracking (sin captura ni acción en la sonda idle, drenado
    genérico contado sin despachar ítem); B215 fijó la
    precedencia para page control (bloque pan consume+extrae
    sin cambiar nunca la página); aquí el único cambio de estado
    es `panActivo=true` con coords!=origen y el consumidor pasa
    a ser el bloque pan, anterior en la ruta a guarda
    solo-began/cadena/fallback, sin accionar nunca el ítem.
    MEDIDO en sonda (precedencia trazada con líneas de esta
    rama): guarda-latch pasa → guard B143 no sale (pendiente no
    bypass) → guarda solo-began no aplica (sel ended) → BLOQUE
    PAN rama de consumo con coords!=origen (`dyld.go:7599-7600` en
    esta rama: `aplicarPan(x,y)`; dispara el pullrefresh
    una vez si dy>umbral con adjunto —dy=130>60 en el tope, Diag
    de arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como ended consumido `panActivo=false`,
    `:7522`; extracción B138 del ended por sel+coords excluyendo
    bypass, `:7534-7536`; retorna `true` sin iniciar evento) — la
    cadena idle (toolbar/…) ni se alcanza, ni la guarda de
    tracking se ejercita. Observables asertados tras la sonda:
    pan cerrado por consumo, pull disparado exactamente una vez
    en la sonda (refrescando true por getter), offset del scroll
    exactamente el previo leído del modelo (0: en el tope, dy
    descendente clampea a 0), toolbar NO accionada
    (`toolbarActivo==false` leído, Diag UIToolbar sin delta, sin
    marcas, `EventoActivo==false`: el consumo no inicia evento
    en esta rama), ended extraído (cola sin el ítem;
    `tocoPendiente=false`, espejo apagado leídos del modelo), Δ
    sonda ==0/0 contra bases atribuidos a la vía del bloque pan
    (retorna antes de incrementar e iniciar). Log literal:
    `refrescando=true panActivo=false offsetY=0 arranques=1
    UIControl=0 tbDiag=0 activo=false cola=0 entregadosDelta=0
    eventosDelta=0 toolbarActivo=false`. Después drena/cierra SIN
    repetir: no queda nada en cola ni evento iniciado por la
    sonda (la rama de consumo no inicia ninguno en esta rama),
    así que el cierre es el bucle `Ejecutar` en terminada
    saliendo en 0 pasos ASERTADOS en el test (Fatal explícito si
    `pasos != 0`, conteo asertado y no solo logueado) sin afirmar
    drenado alguno sobre un evento inexistente; el ítem nunca se
    acciona en todo el escenario (conteo estricto Diag de
    toolbar==0 de principio a fin porque el ítem ya fue extraído
    por la rama de consumo), Δ totales atribuidos por tramos
    (sonda == todos los Δ; drenado == 0 porque no queda nada),
    cola vacía. Sin began/moved intermedio afirmado fuera del
    began armado declarado.
  - SEGUIMIENTO B220 (commit `b5b9e1f1`, tests-only): precedencia
    del bloque pan con moved pendiente sobre un
    UIBarButtonItem de UIToolbar y pan armado desde fuera,
    coords != origen (`TestIdleMovedToolbarPanActivoB220`):
    complemento con toolbar de B212 (moved sobre picker con pan:
    consume sin extraer, drenado genérico sin cambiar la
    selección) y B208 (moved sobre segmentado con pan).
    Verificación previa del encargo: el texto recibido describe
    exactamente este escenario (moved sobre toolbar con
    coords!=origen, pan armado desde fuera del control como en
    B219, precedencia del bloque pan sin accionar nunca el ítem)
    y coincide con la lectura de esta rama; sin discrepancia
    —la captura began de toolbar precede a la de pan en esta
    rama, por eso el armado va fuera del frame y se aserta
    `toolbarActivo==false` tras armar; y sin pan el moved
    tampoco consume por guarda de tracking según B170: aquí
    manda el bloque pan—. Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(160,40) entregado directo
    FUERA de la toolbar sobre el scroll que ARMA el pan (origen
    leído de `panX0/panY0`, `panScroll` leído,
    `toolbarActivo==false` leído tras armar; adjunto de refresh
    del escenario B115/B219: el disparo del pull en la sonda es
    la evidencia fuerte junto al offset); (b) evento ocupado
    abierto y touchesMoved@C1=(260,170) encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, DENTRO del ítem
    destino de la UIToolbar añadida al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: toolbar
    `(20,150,290,40)` con 3 ítems en segmentos iguales; ítem
    destino re-derivado por la regla de esta rama
    (x-effX)/anchoPorÍtem == 2 («Tres»); estado previo capturado
    sin manipularlo: sin acción ejercida en ningún tramo previo,
    Diag UIToolbar==0) y con coords != origen (dy=130>60 desde
    C0, declarado: ejerce la rama de consumo con disparo de
    pullrefresh por el adjunto); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: toolbar añadida al fixture B115 por escritura
    directa del modelo con objeto libre `0x4c00` (distinto del
    `0x4300` del scroll del fixture B27, como en B219; vista
    UIToolbar `(20,150,290,40)` con 3 ítems Uno/Dos/Tres
    habilitados y acciones registradas) + stubs: Thumb `bx lr`
    `0x4770@0x7100` para el IMP moved de VistaPrueba (ejercido
    al drenar por la cadena genérica con handler, como en B212)
    y ARM `bx lr` `@0x7400/0x7410/0x7420` para las acciones de
    los ítems (no ejercidos: ni la sonda ni el drenado los
    inician). MEDIDO en sonda (precedencia trazada con líneas de
    esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    moved) → BLOQUE PAN rama de consumo con coords!=origen
    (`dyld.go:7599-7600` en esta rama: `aplicarPan(x,y)`;
    dispara el pullrefresh una vez si dy>umbral con adjunto
    —dy=130>60 en el tope, Diag de arranques atribuido a la sonda
    sobre la base pre-sonda—; cierra el pan como gesto consumido
    también para moved —`panActivo=false` incondicional en la
    rama, `:7522`—; extracción por touchesEnded+C1 excluyendo
    bypass NO encuentra candidato porque el pendiente es moved
    (`:7534`: el ítem moved queda intacto en cola,
    `tocoPendiente` recalculado a él `:7543-7545`); retorna
    `true` sin iniciar evento — la cadena idle (toolbar/…) ni se
    alcanza). Log literal: `refrescando=true panActivo=false
    offsetY=0 arranques=1 UIControl=0 tbDiag=0 activo=false
    cola=1 entregadosDelta=0 eventosDelta=0 toolbarActivo=false`.
    Observables asertados tras la sonda: pan cerrado por consumo,
    pull disparado exactamente una vez (refrescando true por
    getter), offset del scroll exactamente el previo leído del
    modelo (0: en el tope, dy descendente clampea a 0), toolbar
    NO accionada (`toolbarActivo==false` leído, Diag UIToolbar
    sin delta, sin marcas, `EventoActivo==false`: el consumo no
    inicia evento en esta rama), moved intacto en cola por
    sel/coords reasertadas con espejo recalculado a él,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda
    atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Después drena por producción
    (`Ejecutar` en terminada, AtenderFlujoEventos): el moved se
    entrega exactamente una vez por la cadena genérica con el
    pan ya cerrado por la sonda —endpoint de
    `enviarToqueSelector` con handler (`dyld.go:5577-5580`:
    inicia el evento del IMP e incrementa `ToquesEntregados`
    sin sumar `EventosBucle` en este tramo, Δ`ToquesEntregados`
    drenado==1 y Δ`EventosBucle` drenado==0 medidos, como en
    B187/B212) SIN accionar el ítem nunca: condicionado a la
    captura armada, sin `toolbarActivo` el moved no alcanza el
    despachador, y aun con captura armada el despachador de
    toolbar solo aplica para touchesEnded en esta rama
    (despachador de toolbar invocado solo bajo touchesEnded en
    `enviarToqueSelector`; conteo estricto `toolbarActivo==false`
    y Diag de toolbar==0 de principio a fin del drenado del
    moved). Sin ended de cierre afirmado en este escenario
    (como en B212): la secuencia termina con el drenado del
    moved —cola vacía, sin acción—; ningún tramo acciona el
    ítem de principio a fin. Δ totales por tramos (sonda 0/0 +
    drenado 1/0), refrescando true sostenido desde la sonda, pan
    sigue cerrado (sin began intermedio), sin marcas. La vía de
    cierre del evento genérico al drenar es SOLO `Ejecutar` en
    terminada, SIN rama fallback de arnés en el código
    (condición de destino en B189): la aserción de pasos es
    incondicional en el test (exactamente 3 pasos, Fatal si
    difiere; medido, sin cierre por arnés en este pin ni en el
    código). Contraste obligatorio en una frase: B212 fijó el
    moved sobre PICKER con pan (consumo sin extracción, drenado
    genérico sin cambiar la selección); B219 fijó el ended sobre
    TOOLBAR con pan consumido+extraído sin accionar nunca el
    ítem; aquí el moved sobre toolbar ni se acciona en la sonda
    ni al drenar, y la toolbar nunca cambia en ningún tramo del
    retenido. Sin began/moved intermedio afirmado fuera de los
    declarados (armado + retenido).
  - SEGUIMIENTO B221 (commit `f92b4b2e`, tests-only): guarda
    solo-began con began pendiente sobre un UIBarButtonItem de
    UIToolbar y pan armado desde fuera, coords != origen
    (`TestIdleBeganToolbarPanActivoB221`): complemento con
    toolbar de B213 (began sobre picker con pan armado desde
    fuera: guarda anterior al bloque pan en la sonda; al drenar
    la captura began de picker tomó el gesto sin cambiar la
    selección y el pan conservó C0; ended de cierre cambió la
    selección una vez) y B209 (began sobre segmentado).
    Verificación previa del encargo: el texto recibido describe
    exactamente este escenario (began sobre toolbar con
    coords!=origen, pan armado desde fuera del control como en
    B219/B220, guarda solo-began actuando en la sonda) y coincide
    con la lectura de esta rama; sin discrepancia —la captura
    began de toolbar precede a la de pan (`dyld.go:5372-5385`),
    por eso el armado va fuera del frame y se aserta
    `toolbarActivo==false` tras armar—. Secuencia real sin
    manipular latch/`panActivo`: (a) began@C0=(160,40) entregado
    directo FUERA de la toolbar sobre el scroll que ARMA el pan
    (origen leído de `panX0/panY0`, `panScroll` leído,
    `toolbarActivo==false` leído tras armar; adjunto de refresh
    del escenario B115: con dy>umbral la sonda NO debe disparar
    el pull —arranques==0 con adjunto es observable y refuerza
    que la guarda frena antes del bloque pan—); (b) evento
    ocupado abierto y segundo touchesBegan@C1=(260,170) encolado
    SIN entregar por `EnviarToque` began con bucle ocupado,
    DENTRO del ítem destino de la UIToolbar añadida al fixture
    verificado POR OBSERVABLE (geometría leída del modelo:
    toolbar `(20,150,290,40)` con 3 ítems en segmentos iguales;
    ítem destino re-derivado por la regla de esta rama
    (x-effX)/anchoPorÍtem == 2 («Tres»); estado previo capturado
    sin manipularlo: sin acción ejercida en ningún tramo previo,
    Diag UIToolbar==0) y con coords != origen (dy=130>60 desde
    C0, declarado); (c) cierre sin preservar ⇒ terminada con
    latch liberado B138 por camino real. Fixture declarado:
    toolbar añadida al fixture B115 por escritura directa del
    modelo con objeto libre `0x4c00` (distinto del `0x4300` del
    scroll del fixture B27, como en B219/B220; vista UIToolbar
    `(20,150,290,40)` con 3 ítems Uno/Dos/Tres habilitados y
    acciones registradas) + stubs ARM `bx lr`
    `@0x7400/0x7410/0x7420` para las acciones de los ítems (no
    ejercidos en sonda ni en el drenado del began; el del ítem
    destino ejercido solo en el cierre vía Ejecutar). MEDIDO en
    sonda (guarda trazada anterior al bloque pan por lectura de
    esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → GUARDA SOLO-BEGAN retorna `false`
    ANTES del bloque pan (`dyld.go:7595-7597`). Observables
    asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido pese a dy>umbral con
    adjunto, offset intacto leído), toolbar NO accionada
    (`toolbarActivo==false` leído, Diag de toolbar sin delta,
    sin marcas, `EventoActivo==false`), began intacto en cola
    por sel/coords reasertadas con espejo a C1,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=true
    origen=(160,40) offsetY=0 arranques=0 UIControl=0 tbDiag=0
    gesto=0 activo=false cola=1 entregadosDelta=0 eventosDelta=0
    toolbarActivo=false`. Después drena por producción vía
    `Ejecutar` en terminada: la captura began de toolbar
    (`dyld.go:5372-5385`, anterior a la de pan `dyld.go:5442`)
    toma el gesto SIN accionar el ítem (`toolbarActivo==true`
    leído, Diag gesto iniciado ==1 atribuido al drenado, Δ
    ambos ==0 en ese tramo) y el pan NO se rearme (conserva
    origen C0 intacto leído: la captura retorna antes del bloque
    de pan, como en B201/B205/B209/B213). Mecanismo condicionado
    a `toolbarActivo` (verificado por lectura, lección
    B200/B201): sin captura armada el began no acciona; con
    ella armada, el ended sí despacha el ítem según SU segmento
    (`dyld.go:5391-5397`). El ended de cierre declarado a las
    mismas coords C1 se entrega por producción con
    `toolbarActivo` armado y SÍ acciona el ítem exactamente una
    vez por esa vía (`aplicarToolbarDesdeXY` despacho por
    segmento, `dyld.go:5391-5397`: Δ`EventosBucle`==1 en ese
    tramo, Δ`ToquesEntregados`==0; Diag UIToolbar TOTAL==2 =
    gesto del drenado + despacho del cierre, sin delta en la
    sonda), sin disparo espurio del pull. Diag de arranques
    TOTAL == 0 en todo el escenario (sonda 0 + drenado began 0 +
    cierre 0: ningún tramo disparó el pull), refrescando false
    sostenido, cola vacía, sin marcas (el pan queda armado sin
    rearmar: hecho medido de la captura de toolbar, declarado).
    La vía de cierre del evento de la acción al cierre fue
    medida por bifurcación declarada desde la cabecera del
    test: `Ejecutar` en terminada SÍ terminó el evento en
    exactamente 2 pasos ASERTADOS en la rama Ejecutar (Fatal si
    difiere; medido —como en B209/B217 para este mismo tipo de
    cierre—; sin cierre por arnés en este pin). Contraste
    obligatorio en una frase: B213 fijó esta guarda con PICKER
    (coords!=origen: frena antes del bloque pan; al drenar la
    captura de picker tomó el gesto sin cambiar la selección y
    el pan conservó C0); B220 fijó el moved sobre TOOLBAR con
    pan (bloque pan consume sin extraer, nunca accionado); aquí
    el began sobre toolbar ni siquiera alcanza el bloque pan en
    la sonda, y al drenar la captura began de toolbar (anterior
    a la de pan) toma el gesto sin accionar el ítem todavía: el
    ítem solo se acciona una vez, en el ended de cierre
    declarado. Sin began/moved intermedio afirmado fuera de los
    declarados (armado + retenido).
  - SEGUIMIENTO B222 (commit `5b954659`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre un
    UIBarButtonItem de UIToolbar, vía alternativa (B) declarada
    (`TestIdleBeganToolbarOrigenPanActivoB222`): complemento en
    origen de B221 (began sobre toolbar con coords!=origen y pan
    armado desde fuera: guarda anterior al bloque pan en la
    sonda; al drenar la captura began de toolbar tomó el gesto
    sin accionar y el pan conservó C0; ended de cierre accionó
    una vez) y simétrico con toolbar de B218 (began en el origen
    sobre page control por la vía B) y B214 (began en el origen
    sobre picker por la vía B). REALIZACIÓN DECLARADA (corregida
    tras probe Modo B, verificada por lectura+ejecución): en
    ESTE fixture —sin ningún *Activo previo armado
    (slider/stepper/segmentado/picker/pagina/toolbar inactivos
    al primer began)— el primer began@C0 dentro de la toolbar lo
    captura la toolbar (`enviarToqueSelector`,
    `dyld.go:5372-5385`: la captura began de toolbar precede a
    la de pan `dyld.go:5442`, medido en B221) y el pan NO arma.
    La afirmación universal «el pan NUNCA arma con origen C0
    dentro de la toolbar por la vía real» queda FALSADA en su
    forma universal y se retira: con sliderActivo previo armado
    (began@slider declarado sin ended), un segundo began@C0
    dentro de la toolbar SÍ arma el pan con origen (260,170)
    —medido en probe (`panActivo=true` origen=(260,170)
    `toolbarActivo=false`)— porque la captura de toolbar exige
    `!sliderActivo&&!stepperActivo&&!segmentadoActivo&&
    !pickerActivo&&!paginaActivo` (`dyld.go:5295`) y la captura
    de pan (`dyld.go:5442`) es incondicional. El atajo NO
    realiza (A) completa, verificado por lectura+probe de la
    secuencia sonda→drenado→ended con slider previo activo: en
    la sonda el pan aún no está armado (arma al drenar el began
    retenido) y el ended@C0 lo toma la vía de sliderActivo
    (`dyld.go:5271-5275`: aplicarSliderDesdeX antes que la
    toolbar `dyld.go:5391-5397`), fijando el slider (25->100 por
    clamp de frac) sin accionar jamás la toolbar
    (`toolbarActivo==false` siempre, sin Diag de toolbar). El
    observable definitorio de (A) —«ended@C0 acciona la toolbar
    exactamente una vez con el slider intacto»— sigue
    inalcanzable por esa vía; por eso se conserva la vía (B) de
    este fixture sin ningún *Activo previo: primer began
    captura toolbar sin accionar ni armar pan, sonda por la
    guarda solo-began sin consumir, drenado por recaptura de
    toolbar sin accionar, ended de cierre que acciona
    exactamente una vez —sin deshabilitar el control ni
    manipular el modelo para forzar el armado, como en
    B202/B206/B210/B214/B218—. NOTA DE NO-DISCRIMINACIÓN
    (condición de destino, incorporada desde el diseño): con
    coords==origen (y aquí además sin pan armado) este pin NO
    discrimina observacionalmente la guarda solo-began frente a
    B158+guarda-no-ended —sin la guarda, el bloque pan se
    saltaría por `panActivo==false` (o la sub-rama de tap no
    desarmaría con began pendiente, `dyld.go:7637`) y la guarda
    no-ended retornaría con el mismo observable Δ0/0—; la
    atribución vale por lectura del orden (B143
    `dyld.go:7576-7587`, solo-began `dyld.go:7595-7597`, bloque
    pan `dyld.go:7598`). Sobre el no-rearme al drenar: en este
    fixture sin ningún *Activo previo (§REALIZACIÓN DECLARADA
    arriba) el observable que lo discrimina es
    `panActivo==false` sostenido con `panX0/panY0`/`panScroll` a
    cero leídos (el pan nunca armó en este fixture, así que no
    hay rearme que observar; con un *Activo previo armado el pan
    sí armaría en C0 al drenar —probe Modo B— pero el ended lo
    tomaría esa captura previa, no la toolbar). Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(260,170) entregado directo:
    la captura began de toolbar gana (`toolbarActivo=true`,
    Diag gesto iniciado, sin acción ejercida) y el pan NO arma
    (`panActivo==false` leído: hecho medido central de este
    pin). Toolbar verificada POR OBSERVABLE (frame
    `(20,150,290,40)` leído del modelo, dentro del scroll
    `(0,0,320,240)` del fixture B115; C0 en el ítem destino
    re-derivado por la regla de esta rama
    (x-effX)/anchoPorÍtem == 2 («Tres»); estado previo capturado
    sin manipularlo: sin acción ejercida en ningún tramo previo,
    Diag UIToolbar==0 salvo el gesto del primer began declarado
    en bases); adjunto de refresh del escenario B115 (ningún
    tramo debe disparar el pull: arranques==0 observable).
    (b) evento ocupado abierto y segundo touchesBegan@C0
    encolado SIN entregar por `EnviarToque` began con bucle
    ocupado, con coords IGUALES al origen exacto (x/y del ítem
    == C0 secundario: el punto de la captura previa, 260,170,
    asertadas en pre-sonda; espejo sel==touchesBegan verificado).
    (c) cierre sin preservar ⇒ terminada con latch liberado B138
    por camino real. Fixture declarado: toolbar añadida al
    fixture B115 por escritura directa del modelo con objeto
    libre `0x4c00` (distinto del `0x4300` del scroll del fixture
    B27, como en B219-B221; vista UIToolbar `(20,150,290,40)`
    con 3 ítems Uno/Dos/Tres habilitados y acciones registradas)
    + stubs ARM `bx lr` `@0x7400/0x7410/0x7420` para las acciones
    de los ítems (el del ítem destino ejercido solo en el cierre
    vía Ejecutar). MEDIDO en sonda (guarda trazada anterior al
    bloque pan por lectura de esta rama, con la nota de
    no-discriminación de arriba): guarda-latch pasa → guard B143
    no sale (pendiente no bypass) → GUARDA SOLO-BEGAN retorna
    `false` ANTES del bloque pan (`dyld.go:7595-7597`).
    Observables asertados tras la sonda: pan sigue SIN armar
    (`panActivo==false` leído, nunca armó), sin disparo
    (arranques sin delta sobre la base, refrescando false
    sostenido, offset intacto leído), toolbar no accionada
    (`toolbarActivo==true` sostenido del primer began —sin
    captura nueva: Diag gesto sin delta en la sonda—, sin
    marcas, `EventoActivo==false`), began intacto en cola por
    sel/coords reasertadas con espejo a C0,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=false
    toolbarActivo=true offsetY=0 arranques=0 UIControl=0
    tbDiag=1 gesto=1 activo=false cola=1 entregadosDelta=0
    eventosDelta=0`. Después drena por producción vía `Ejecutar`
    en terminada: la captura began de toolbar recaptura el
    gesto sin accionar (`toolbarActivo==true` leído, Diag gesto
    ==2 en total: primer began + este drenado; Δ ambos ==0 en
    ese tramo; el pan sigue sin armar —`panActivo==false`,
    `panX0/panY0` a cero leídos—). Mecanismo condicionado a
    `toolbarActivo` (verificado por lectura, lección
    B200/B201): sin captura armada el began no acciona; con
    ella armada, el ended sí despacha el ítem según SU segmento
    (`dyld.go:5391-5397`). El ended de cierre declarado a las
    mismas coords C0 se entrega por producción con
    `toolbarActivo` armado y SÍ acciona el ítem exactamente una
    vez por esa vía (`aplicarToolbarDesdeXY` despacho por
    segmento, `dyld.go:5391-5397`: Δ`EventosBucle`==1 en ese
    tramo, Δ`ToquesEntregados`==0; Diag UIToolbar TOTAL==3 =
    gesto x2 + despacho del cierre, aserción exacta como en
    B221 en destino), sin disparo espurio del pull. Diag de
    arranques TOTAL == 0 en todo el escenario (ningún tramo armó
    pan ni disparó el pull), refrescando false sostenido,
    `panActivo==false` sostenido, cola vacía, sin marcas. La vía
    de cierre del evento de la acción al cierre fue medida por
    bifurcación declarada desde la cabecera del test: `Ejecutar`
    en terminada SÍ terminó el evento en exactamente 2 pasos
    ASERTADOS en la rama Ejecutar (Fatal si difiere; medido
    —como en B221 para este mismo cierre—; sin cierre por arnés
    en este pin). Contraste obligatorio en una frase: B218 fijó
    esta guarda en el origen con PAGECONTROL por la vía (B) (el
    pan nunca armó con origen dentro del page control; drenado
    por captura de page control sin cambiar la página); B221
    fijó el began sobre TOOLBAR con coords!=origen y pan armado
    desde fuera (guarda anterior al bloque pan; al drenar la
    captura de toolbar tomó el gesto sin accionar y el pan
    conservó C0); aquí el began en el origen sobre toolbar ni
    siquiera alcanza el bloque pan en la sonda —porque en este
    fixture sin ningún *Activo previo la captura began de
    toolbar gana el primer began y el pan no arma (acotado así
    tras el probe de Modo B; con un *Activo previo armado el pan
    sí armaría en C0, pero el ended@C0 lo tomaría esa captura
    previa y no la toolbar)— y el ítem nunca se acciona en ningún tramo del
    retenido, solo en el ended de cierre declarado. Sin
    began/moved intermedio afirmado fuera de los declarados
    (primer began capturado + retenido).
  - SEGUIMIENTO B223 (commit `0132bd93`, tests-only): precedencia
    del bloque pan con ended pendiente sobre un
    UIBarButtonItem de UINavigationBar y pan armado desde fuera,
    coords != origen (`TestIdleEndedNavPanActivoB223`):
    complemento con nav bar de B219 (ended sobre toolbar: el
    bloque pan consume+extrae sin accionar nunca el ítem) y B215
    (precedencia para page control). Verificación previa del
    encargo: el texto recibido describe exactamente este escenario
    (ended sobre nav bar item con coords!=origen, pan armado
    desde fuera del control como en B219-B222, precedencia del
    bloque pan) y coincide con la lectura de esta rama; sin
    discrepancia —la captura began de nav bar precede a la de pan
    en esta rama (tras toolbar), por eso el armado va fuera del
    frame y se aserta `navItemActivo==false` tras armar; y sin
    pan el ended de nav bar despacha solo con captura armada
    según B83: aquí manda el bloque pan, anterior a la cadena—.
    Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(160,40) entregado directo FUERA de la nav bar
    sobre el scroll que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído, `navItemActivo==false`
    leído tras armar; adjunto de refresh del escenario
    B115/B219: el disparo del pull en la sonda es la evidencia
    fuerte junto al offset); (b) evento ocupado abierto y
    touchesEnded@C1=(290,172) encolado SIN entregar por
    `EnviarToque` ended con bucle ocupado, DENTRO del ítem
    derecho de la UINavigationBar añadida al fixture verificado
    POR OBSERVABLE (geometría leída del modelo: nav bar
    `(0,150,320,44)` con ítems izquierdo y derecho en zonas
    laterales de 60pt de esta rama; ítem destino re-derivado por
    la regla de esta rama (relX>=ancho-60 zona derecha == «Der»);
    estado previo capturado sin manipularlo: sin acción ejercida
    en ningún tramo previo, Diag UINavigationBar==0) y con
    coords != origen (dy=132>60 desde C0, declarado: ejerce la
    rama de consumo con disparo de pullrefresh por el adjunto
    como evidencia fuerte); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: nav bar añadida al fixture B115 por escritura
    directa del modelo con objeto libre `0x4d00` (distinto del
    `0x4300` del scroll del fixture B27, como en B215-B222;
    vista UINavigationBar `(0,150,320,44)` con ítems Izq/Der
    habilitados y acciones registradas con stubs ARM `bx lr`
    `@0x7300/0x7310` no ejercidos: ninguna acción se inicia en
    la sonda ni al drenar —el ítem ya extraído—). Contraste
    obligatorio en una frase: B83 fijó el ended-sobre-nav-bar
    SIN pan con su hecho medido (tap en zona lateral captura
    began y despacha la acción del ítem al terminar, sin
    captura no hay despacho en la sonda idle según B171/B83);
    B219 fijó la precedencia para toolbar (bloque pan
    consume+extrae sin accionar nunca el ítem); aquí el único
    cambio de estado es `panActivo=true` con coords!=origen y
    el consumidor pasa a ser el bloque pan, anterior en la ruta
    a guarda solo-began/cadena/fallback, sin accionar nunca el
    ítem. MEDIDO en sonda (precedencia trazada con líneas de
    esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    ended) → BLOQUE PAN rama de consumo con coords!=origen
    (`dyld.go:7599-7600` en esta rama: `aplicarPan(x,y)`;
    dispara el pullrefresh una vez si dy>umbral con adjunto
    —dy=132>60 en el tope, Diag de arranques atribuido a la sonda
    sobre la base pre-sonda—; cierra el pan como ended consumido
    `panActivo=false`, `:7522`; extracción B138 del ended por
    sel+coords excluyendo bypass, `:7534-7536`; retorna `true`
    sin iniciar evento) — la cadena idle (nav bar/…) ni se
    alcanza. Observables asertados tras la sonda: pan cerrado por
    consumo, pull disparado exactamente una vez en la sonda
    (refrescando true por getter), offset del scroll exactamente
    el previo leído del modelo (0: en el tope, dy descendente
    clampea a 0), nav bar NO accionada (`navItemActivo==false`
    leído, Diag UINavigationBar sin delta, sin marcas,
    `EventoActivo==false`: el consumo no inicia evento en esta
    rama), ended extraído (cola sin el ítem;
    `tocoPendiente=false`, espejo apagado leídos del modelo), Δ
    sonda ==0/0 contra bases atribuidos a la vía del bloque pan
    (retorna antes de incrementar e iniciar). Log literal:
    `refrescando=true panActivo=false offsetY=0 arranques=1
    UIControl=0 navDiag=0 activo=false cola=0 entregadosDelta=0
    eventosDelta=0 navItemActivo=false`. Después drena/cierra SIN
    repetir: no queda nada en cola ni evento iniciado por la
    sonda (la rama de consumo no inicia ninguno en esta rama),
    así que el cierre es el bucle `Ejecutar` en terminada
    saliendo en 0 pasos ASERTADOS en el test (Fatal explícito si
    `pasos != 0`, conteo asertado y no solo logueado) sin afirmar
    drenado alguno sobre un evento inexistente; el ítem nunca se
    acciona en todo el escenario (conteo estricto Diag de nav
    bar==0 de principio a fin porque el ítem ya fue extraído por
    la rama de consumo), Δ totales atribuidos por tramos (sonda
    == todos los Δ; drenado == 0 porque no queda nada), cola
    vacía. Sin began/moved intermedio afirmado fuera del began
    armado declarado.
  - SEGUIMIENTO B224 (commit `6e501d96`, tests-only): precedencia
    del bloque pan con moved pendiente sobre un
    UIBarButtonItem de UINavigationBar y pan armado desde fuera,
    coords != origen (`TestIdleMovedNavPanActivoB224`):
    complemento con nav bar de B212 (moved sobre picker con pan:
    consume sin extraer, drenado genérico sin cambiar la
    selección) y B208 (moved sobre segmentado con pan).
    Verificación previa del encargo: el texto recibido describe
    exactamente este escenario (moved sobre nav bar item con
    coords!=origen, pan armado desde fuera del control como en
    B223, precedencia del bloque pan sin accionar nunca el ítem)
    y coincide con la lectura de esta rama; sin discrepancia
    —la captura began de nav bar precede a la de pan en esta
    rama (tras toolbar), por eso el armado va fuera del frame y
    se aserta `navItemActivo==false` tras armar; y sin pan el
    moved tampoco consume por su guarda según B83/B171: aquí
    manda el bloque pan—. Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(160,40) entregado directo
    FUERA de la nav bar sobre el scroll que ARMA el pan (origen
    leído de `panX0/panY0`, `panScroll` leído, `navItemActivo==false`
    leído tras armar; adjunto de refresh del escenario
    B115/B223: el disparo del pull en la sonda es la evidencia
    fuerte junto al offset); (b) evento ocupado abierto y
    touchesMoved@C1=(290,172) encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, DENTRO del ítem
    derecho de la UINavigationBar añadida al fixture verificado
    POR OBSERVABLE (geometría leída del modelo: nav bar
    `(0,150,320,44)` con ítems izquierdo y derecho en zonas
    laterales de 60pt de esta rama; ítem destino re-derivado por
    la regla de esta rama (relX>=ancho-60 zona derecha ==
    «Der»); estado previo capturado sin manipularlo: sin acción
    ejercida en ningún tramo previo, Diag UINavigationBar==0) y
    con coords != origen (dy=132>60 desde C0, declarado: ejerce
    la rama de consumo con disparo de pullrefresh por el
    adjunto); (c) cierre sin preservar ⇒ terminada con latch
    liberado B138 por camino real. Fixture declarado: nav bar
    añadida al fixture B115 por escritura directa del modelo con
    objeto libre `0x4d00` (distinto del `0x4300` del scroll del
    fixture B27, como en B223; vista UINavigationBar
    `(0,150,320,44)` con ítems Izq/Der habilitados y acciones
    registradas) + stubs: Thumb `bx lr` `0x4770@0x7100` para el
    IMP moved de VistaPrueba (ejercido al drenar por la cadena
    genérica con handler, como en B212) y ARM `bx lr`
    `@0x7300/0x7310` para las acciones de los ítems (no
    ejercidos: ni la sonda ni el drenado las inician). MEDIDO en
    sonda (precedencia trazada con líneas de esta rama):
    guarda-latch pasa → guard B143 no sale (pendiente no bypass)
    → guarda solo-began no aplica (sel moved) → BLOQUE PAN rama
    de consumo con coords!=origen (`dyld.go:7599-7600` en esta rama:
    `aplicarPan(x,y)`; dispara el pullrefresh una vez
    si dy>umbral con adjunto —dy=132>60 en el tope, Diag de
    arranques atribuido a la sonda sobre la base pre-sonda—;
    cierra el pan como gesto consumido también para moved
    —`panActivo=false` incondicional en la rama, `:7522`—;
    extracción por touchesEnded+C1 excluyendo bypass NO
    encuentra candidato porque el pendiente es moved (`:7534`:
    el ítem moved queda intacto en cola, `tocoPendiente`
    recalculado a él `:7543-7545`); retorna `true` sin iniciar
    evento — la cadena idle (nav bar/…) ni se alcanza). Log
    literal: `refrescando=true panActivo=false offsetY=0
    arranques=1 UIControl=0 navDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 navItemActivo=false`.
    Observables asertados tras la sonda: pan cerrado por consumo,
    pull disparado exactamente una vez (refrescando true por
    getter), offset del scroll exactamente el previo leído del
    modelo (0: en el tope, dy descendente clampea a 0), nav bar
    NO accionada (`navItemActivo==false` leído, Diag
    UINavigationBar sin delta, sin marcas, `EventoActivo==false`:
    el consumo no inicia evento en esta rama), moved intacto en
    cola por sel/coords reasertadas con espejo recalculado a él,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda
    atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Después drena por producción
    (`Ejecutar` en terminada, AtenderFlujoEventos): el moved se
    entrega exactamente una vez por la cadena genérica con el
    pan ya cerrado por la sonda —endpoint de
    `enviarToqueSelector` con handler (`dyld.go:5577-5580`:
    inicia el evento del IMP e incrementa `ToquesEntregados`
    sin sumar `EventosBucle` en este tramo, Δ`ToquesEntregados`
    drenado==1 y Δ`EventosBucle` drenado==0 medidos, como en
    B187/B212) SIN accionar el ítem nunca: condicionado a la
    captura armada, sin `navItemActivo` el moved no alcanza el
    despachador, y aun con captura armada el despachador de nav
    bar solo aplica para touchesEnded en esta rama (despachador
    de nav bar invocado solo bajo touchesEnded en
    `enviarToqueSelector`; conteo estricto `navItemActivo==false`
    y Diag de nav bar==0 de principio a fin del drenado del
    moved). Sin ended de cierre afirmado en este escenario
    (como en B212): la secuencia termina con el drenado del
    moved —cola vacía, sin acción—; ningún tramo acciona el
    ítem de principio a fin. Δ totales por tramos (sonda 0/0 +
    drenado 1/0), refrescando true sostenido desde la sonda, pan
    sigue cerrado (sin began intermedio), sin marcas. La vía de
    cierre del evento genérico al drenar es SOLO `Ejecutar` en
    terminada, SIN rama fallback de arnés en el código
    (condición de destino en B189): la aserción de pasos es
    incondicional en el test (exactamente 3 pasos, Fatal si
    difiere; medido, sin cierre por arnés en este pin ni en el
    código). Contraste obligatorio en una frase: B212 fijó el
    moved sobre PICKER con pan (consumo sin extracción, drenado
    genérico sin cambiar la selección); B223 fijó el ended sobre
    NAV BAR con pan consumido+extraído sin accionar nunca el
    ítem; aquí el moved sobre nav bar ni se acciona en la sonda
    ni al drenar, y el ítem nunca cambia en ningún tramo del
    retenido. Sin began/moved intermedio afirmado fuera de los
    declarados (armado + retenido).
  - SEGUIMIENTO B225 (commit `0faff5d4`, tests-only): guarda
    solo-began con began pendiente sobre un UIBarButtonItem de
    UINavigationBar y pan armado desde fuera, coords != origen
    (`TestIdleBeganNavPanActivoB225`): complemento con nav bar
    de B221 (began sobre toolbar con pan armado desde fuera:
    guarda anterior al bloque pan en la sonda; al drenar la
    captura began de toolbar tomó el gesto sin accionar y el
    pan conservó C0; ended de cierre accionó una vez) y B213
    (began sobre picker). Verificación previa del encargo: el
    texto recibido describe exactamente este escenario (began
    sobre nav bar item con coords!=origen, pan armado desde
    fuera del control como en B223/B224, guarda solo-began
    actuando en la sonda) y coincide con la lectura de esta
    rama; sin discrepancia —la captura began de nav bar precede
    a la de pan (tras toolbar, `dyld.go:5398-5412`), por eso el
    armado va fuera del frame y se aserta `navItemActivo==false`
    tras armar—. Secuencia real sin manipular latch/
    `panActivo`: (a) began@C0=(160,40) entregado directo FUERA
    de la nav bar sobre el scroll que ARMA el pan (origen leído
    de `panX0/panY0`, `panScroll` leído, `navItemActivo==false`
    leído tras armar; adjunto de refresh del escenario B115: con
    dy>umbral la sonda NO debe disparar el pull —arranques==0 con
    adjunto es observable y refuerza que la guarda frena antes
    del bloque pan—); (b) evento ocupado abierto y segundo
    touchesBegan@C1=(290,172) encolado SIN entregar por
    `EnviarToque` began con bucle ocupado, DENTRO del ítem
    derecho de la UINavigationBar añadida al fixture verificado
    POR OBSERVABLE (geometría leída del modelo: nav bar
    `(0,150,320,44)` con ítems izquierdo y derecho en zonas
    laterales de 60pt de esta rama; ítem destino re-derivado por
    la regla de esta rama (relX>=ancho-60 zona derecha ==
    «Der»); estado previo capturado sin manipularlo: sin acción
    ejercida en ningún tramo previo, Diag UINavigationBar==0) y
    con coords != origen (dy=132>60 desde C0, declarado); (c)
    cierre sin preservar ⇒ terminada con latch liberado B138 por
    camino real. Fixture declarado: nav bar añadida al fixture
    B115 por escritura directa del modelo con objeto libre
    `0x4d00` (distinto del `0x4300` del scroll del fixture B27,
    como en B223/B224; vista UINavigationBar `(0,150,320,44)`
    con ítems Izq/Der habilitados y acciones registradas) +
    stubs ARM `bx lr` `@0x7300/0x7310` para las acciones de los
    ítems (no ejercidos en sonda ni en el drenado del began; el
    del ítem destino ejercido solo en el cierre vía Ejecutar).
    MEDIDO en sonda (guarda trazada anterior al bloque pan por
    lectura de esta rama): guarda-latch pasa → guard B143 no
    sale (pendiente no bypass) → GUARDA SOLO-BEGAN retorna
    `false` ANTES del bloque pan (`dyld.go:7595-7597`).
    Observables asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido pese a dy>umbral con
    adjunto, offset intacto leído), nav bar NO accionada
    (`navItemActivo==false` leído, Diag de nav bar sin delta, sin
    marcas, `EventoActivo==false`), began intacto en cola por
    sel/coords reasertadas con espejo a C1,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=true
    origen=(160,40) offsetY=0 arranques=0 UIControl=0 navDiag=0
    gesto=0 activo=false cola=1 entregadosDelta=0 eventosDelta=0
    navItemActivo=false`. Después drena por producción vía
    `Ejecutar` en terminada: la captura began de nav bar
    (`dyld.go:5398-5412`, anterior a la de pan `dyld.go:5442`)
    toma el gesto SIN accionar el ítem (`navItemActivo==true`
    leído, Diag gesto iniciado ==1 atribuido al drenado, Δ
    ambos ==0 en ese tramo) y el pan NO se rearme (conserva
    origen C0 intacto leído: la captura retorna antes del bloque
    de pan, como en B201/B205/B209/B213/B221). Mecanismo
    condicionado a `navItemActivo` (verificado por lectura,
    lección B200/B201): sin captura armada el began no
    acciona; con ella armada, el ended sí despacha el ítem
    según SU zona (`dyld.go:5419-5427`). El ended de cierre
    declarado a las mismas coords C1 se entrega por producción
    con `navItemActivo` armado y SÍ acciona el ítem exactamente
    una vez por esa vía (`aplicarNavItemDesdeXY` despacho por
    zona, `dyld.go:5419-5427`: Δ`EventosBucle`==1 en ese tramo,
    Δ`ToquesEntregados`==0; Diag UINavigationBar TOTAL==2 =
    gesto del drenado + despacho del cierre, sin delta en la
    sonda), sin disparo espurio del pull. Diag de arranques
    TOTAL == 0 en todo el escenario (sonda 0 + drenado began 0 +
    cierre 0: ningún tramo disparó el pull), refrescando false
    sostenido, cola vacía, sin marcas (el pan queda armado sin
    rearmar: hecho medido de la captura de nav bar, declarado).
    La vía de cierre del evento de la acción al cierre fue
    medida por bifurcación declarada desde la cabecera del
    test: `Ejecutar` en terminada SÍ terminó el evento en
    exactamente 2 pasos ASERTADOS en la rama Ejecutar (Fatal si
    difiere; medido —como en B221 para este mismo tipo de
    cierre—; sin cierre por arnés en este pin). Contraste
    obligatorio en una frase: B221 fijó esta guarda con TOOLBAR
    (coords!=origen: frena antes del bloque pan; al drenar la
    captura de toolbar tomó el gesto sin accionar y el pan
    conservó C0); B224 fijó el moved sobre NAV BAR con pan
    (bloque pan consume sin extraer, nunca accionado); aquí el
    began sobre nav bar ni siquiera alcanza el bloque pan en la
    sonda, y al drenar la captura began de nav bar (anterior a
    la de pan) toma el gesto sin accionar el ítem todavía: el
    ítem solo se acciona una vez, en el ended de cierre
    declarado. Sin began/moved intermedio afirmado fuera de los
    declarados (armado + retenido).
  - SEGUIMIENTO B226 (commit `343415e1`, tests-only): guarda
    solo-began con began pendiente EN EL ORIGEN sobre un
    UIBarButtonItem de UINavigationBar, vía alternativa (B)
    declarada y acotada
    (`TestIdleBeganNavOrigenPanActivoB226`): complemento en
    origen de B225 (began sobre nav bar item con coords!=origen
    y pan armado desde fuera: guarda anterior al bloque pan en
    la sonda; al drenar la captura began de nav bar tomó el
    gesto sin accionar y el pan conservó C0; ended de cierre
    accionó una vez) y simétrico con nav bar de B218 (began en
    el origen sobre page control por la vía B) y B214 (began en
    el origen sobre picker por la vía B). REALIZACIÓN DECLARADA
    (fijada por lectura antes de montar, según el refuerzo,
    acotada desde el diseño): en ESTE fixture —sin ningún
    *Activo previo armado al primer began
    (slider/stepper/segmentado/picker/pagina/toolbar/nav
    inactivos)— el primer began@C0 dentro de la nav bar lo
    captura la nav bar (`enviarToqueSelector`,
    `dyld.go:5398-5412`: la captura began de nav bar precede a
    la de pan `dyld.go:5442`, medido en B225) y el pan NO arma.
    Acotación (lección B222, verificada por lectura+probe en
    toolbar y trasladable por la misma guarda de captura
    `dyld.go:5401`): con un *Activo previo armado el pan SÍ
    podría armar en C0 al drenar (la captura de nav bar exige
    `!sliderActivo&&…&&!toolbarActivo`, `dyld.go:5401`, y la de
    pan `dyld.go:5442` es incondicional), pero el ended@C0 lo
    tomaría la vía de ese control previo (p. ej. sliderActivo
    en `dyld.go:5271-5275`, antes que la nav bar
    `dyld.go:5419-5427`) y el observable definitorio de (A)
    —«ended@C0 acciona la nav bar una vez con el control previo
    intacto»— seguiría inalcanzable por ese atajo; por eso se
    ejecuta la vía (B) de este fixture sin ningún *Activo
    previo, sin deshabilitar el control ni manipular el modelo
    para forzar el armado, como en B202/B206/B210/B214/B218/B222—.
    NOTA DE NO-DISCRIMINACIÓN (condición de destino,
    incorporada desde el diseño): con coords==origen (y aquí
    además sin pan armado) este pin NO discrimina
    observacionalmente la guarda solo-began frente a
    B158+guarda-no-ended —sin la guarda, el bloque pan se
    saltaría por `panActivo==false` (o la sub-rama de tap no
    desarmaría con began pendiente, `dyld.go:7637`) y la guarda
    no-ended retornaría con el mismo observable Δ0/0—; la
    atribución vale por lectura del orden (B143
    `dyld.go:7576-7587`, solo-began `dyld.go:7595-7597`, bloque
    pan `dyld.go:7598`). Sobre el no-rearme al drenar: en este
    fixture sin ningún *Activo previo el observable que lo
    discrimina es `panActivo==false` sostenido con
    `panX0/panY0`/`panScroll` a cero leídos (el pan nunca armó
    en este fixture, así que no hay rearme que observar; con un
    *Activo previo armado el pan sí armaría en C0 al drenar
    —probe B222— pero el ended lo tomaría esa captura previa,
    no la nav bar). Secuencia real sin manipular
    latch/`panActivo`: (a) began@C0=(290,172) entregado directo:
    la captura began de nav bar gana (`navItemActivo=true`,
    Diag gesto iniciado, sin acción ejercida) y el pan NO arma
    (`panActivo==false` leído: hecho medido central de este
    pin en este fixture). Nav bar verificada POR OBSERVABLE
    (frame `(0,150,320,44)` leído del modelo, dentro del scroll
    `(0,0,320,240)` del fixture B115; C0 en la zona derecha
    re-derivada por la regla de esta rama (relX>=ancho-60 ==
    «Der»); estado previo capturado sin manipularlo: sin acción
    ejercida en ningún tramo previo, Diag UINavigationBar==0
    salvo el gesto del primer began declarado en bases);
    adjunto de refresh del escenario B115 (ningún tramo debe
    disparar el pull: arranques==0 observable). (b) evento
    ocupado abierto y segundo touchesBegan@C0 encolado SIN
    entregar por `EnviarToque` began con bucle ocupado, con
    coords IGUALES al origen exacto (x/y del ítem == C0
    secundario: el punto de la captura previa, 290,172,
    asertadas en pre-sonda; espejo sel==touchesBegan verificado).
    (c) cierre sin preservar ⇒ terminada con latch liberado B138
    por camino real. Fixture declarado: nav bar añadida al
    fixture B115 por escritura directa del modelo con objeto
    libre `0x4d00` (distinto del `0x4300` del scroll del fixture
    B27, como en B223-B225; vista UINavigationBar
    `(0,150,320,44)` con ítems Izq/Der habilitados y acciones
    registradas) + stubs ARM `bx lr` `@0x7300/0x7310` para las
    acciones de los ítems (el del ítem destino ejercido solo en
    el cierre vía Ejecutar). MEDIDO en sonda (guarda trazada
    anterior al bloque pan por lectura de esta rama, con la
    nota de no-discriminación de arriba): guarda-latch pasa →
    guard B143 no sale (pendiente no bypass) → GUARDA SOLO-BEGAN
    retorna `false` ANTES del bloque pan (`dyld.go:7595-7597`).
    Observables asertados tras la sonda: pan sigue SIN armar
    (`panActivo==false` leído, nunca armó en este fixture), sin
    disparo (arranques sin delta sobre la base, refrescando
    false sostenido, offset intacto leído), nav bar no
    accionada (`navItemActivo==true` sostenido del primer began
    —sin captura nueva: Diag gesto sin delta en la sonda—, sin
    marcas, `EventoActivo==false`), began intacto en cola por
    sel/coords reasertadas con espejo a C0,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=false
    navItemActivo=true offsetY=0 arranques=0 UIControl=0
    navDiag=1 gesto=1 activo=false cola=1 entregadosDelta=0
    eventosDelta=0`. Después drena por producción vía `Ejecutar`
    en terminada: la captura began de nav bar recaptura el
    gesto sin accionar (`navItemActivo==true` leído, Diag gesto
    ==2 en total: primer began + este drenado; Δ ambos ==0 en
    ese tramo; el pan sigue sin armar —`panActivo==false`,
    `panX0/panY0` a cero leídos—). Mecanismo condicionado a
    `navItemActivo` (verificado por lectura, lección
    B200/B201): sin captura armada el began no acciona; con
    ella armada, el ended sí despacha el ítem según SU zona
    (`dyld.go:5419-5427`). El ended de cierre declarado a las
    mismas coords C0 se entrega por producción con
    `navItemActivo` armado y SÍ acciona el ítem exactamente una
    vez por esa vía (`aplicarNavItemDesdeXY` despacho por zona,
    `dyld.go:5419-5427`: Δ`EventosBucle`==1 en ese tramo,
    Δ`ToquesEntregados`==0; Diag UINavigationBar TOTAL==3 =
    gesto x2 + despacho del cierre, aserción exacta como en
    B221/B225 en destino), sin disparo espurio del pull. Diag de
    arranques TOTAL == 0 en todo el escenario (ningún tramo armó
    pan ni disparó el pull), refrescando false sostenido,
    `panActivo==false` sostenido, cola vacía, sin marcas. La vía
    de cierre del evento de la acción al cierre fue medida por
    bifurcación declarada desde la cabecera del test: `Ejecutar`
    en terminada SÍ terminó el evento en exactamente 2 pasos
    ASERTADOS en la rama Ejecutar (Fatal si difiere; medido
    —como en B225 para este mismo cierre—; sin cierre por arnés
    en este pin). Contraste obligatorio en una frase: B218 fijó
    esta guarda en el origen con PAGECONTROL por la vía (B) (el
    pan nunca armó con origen dentro del page control en el
    fixture sin *Activo previo; drenado por captura de page
    control sin cambiar la página); B225 fijó el began sobre
    NAV BAR con coords!=origen y pan armado desde fuera
    (guarda anterior al bloque pan; al drenar la captura de nav
    bar tomó el gesto sin accionar y el pan conservó C0); aquí
    el began en el origen sobre nav bar ni siquiera alcanza el
    bloque pan en la sonda —porque en este fixture sin ningún
    *Activo previo la captura began de nav bar gana el primer
    began y el pan no arma (acotado así desde el diseño,
    lección B222; con un *Activo previo armado el pan sí
    armaría en C0, pero el ended@C0 lo tomaría esa captura
    previa y no la nav bar)— y el ítem nunca se acciona en
    ningún tramo del retenido, solo en el ended de cierre
    declarado. Sin began/moved intermedio afirmado fuera de los
    declarados (primer began capturado + retenido).
  - SEGUIMIENTO B227 (commit `f310713c`, tests-only): precedencia
    del bloque pan con ended pendiente sobre un UISearchBar y
    pan armado desde fuera, coords != origen
    (`TestIdleEndedSearchPanActivoB227`): complemento con search
    bar de B219 (ended sobre toolbar: el bloque pan
    consume+extrae sin accionar nunca el ítem) y B215
    (precedencia para page control). Verificación previa por
    lectura del encargo: en esta rama NO existe captura began
    de search bar ni despachador idle de search bar (sin
    despacharSearch*/searchActivo en enviarToqueSelector; solo
    la edición de texto B56 y el enabled B103 tocan
    UISearchBar en dyld.go), así que el armado desde fuera no
    compite con ninguna captura previa del control y, sin pan,
    no hay caracterización previa del ended sobre searchbar que
    invocar (B103 fijó el enabled por superficie declarada y un
    tap ended directo sin captura, pero no el ended en sonda
    idle: sin captura ni selección en la sonda idle no hay hecho
    sin-pan de sonda idle que declarar aquí, sin inventarlo). Secuencia real
    sin manipular latch/`panActivo`: (a) began@C0=(160,40)
    entregado directo FUERA del search bar sobre el scroll que
    ARMA el pan (origen leído de `panX0/panY0`, `panScroll`
    leído; adjunto de refresh del escenario B115/B219: el
    disparo del pull en la sonda es la evidencia fuerte junto
    al offset); (b) evento ocupado abierto y touchesEnded@C1=
    (120,172) encolado SIN entregar por `EnviarToque` ended con
    bucle ocupado, DENTRO del frame efectivo del UISearchBar
    añadido al fixture verificado POR OBSERVABLE (geometría
    leída del modelo: search bar `(20,150,200,44)`; C1 dentro
    re-derivado de esos campos: centro del control; texto
    PREVIO capturado sin manipularlo: «» vacío) y con coords !=
    origen (dy=132>60 desde C0, declarado: ejerce la rama de
    consumo con disparo de pullrefresh por el adjunto como
    evidencia fuerte); (c) cierre sin preservar ⇒ terminada con
    latch liberado B138 por camino real. Fixture declarado:
    search bar añadida al fixture B115 por escritura directa
    del modelo con objeto libre `0x4e00` (distinto del `0x4300`
    del scroll del fixture B27, como en B215-B226; vista
    UISearchBar `(20,150,200,44)` con texto vacío y delegate
    registrado con stub ARM `bx lr` `@0x7780` no ejercido: el
    delegate ni se inicia en la sonda ni al drenar —el ítem ya
    extraído—). Contraste obligatorio en una frase: solo B103
    fijó el search bar sin pan (enabled por superficie
    declarada, sin caracterización del ended en la sonda idle);
    B219 fijó la precedencia para toolbar (bloque pan
    consume+extrae sin accionar nunca el ítem); aquí el único
    cambio de estado es `panActivo=true` con coords!=origen y
    el consumidor pasa a ser el bloque pan, anterior en la ruta
    a guarda solo-began/cadena/fallback, sin activar nunca la
    búsqueda. MEDIDO en sonda (precedencia trazada con líneas
    de esta rama): guarda-latch pasa → guard B143 no sale
    (pendiente no bypass) → guarda solo-began no aplica (sel
    ended) → BLOQUE PAN rama de consumo con coords!=origen
    (`dyld.go:7599-7600` en esta rama: `aplicarPan(x,y)`;
    dispara el pullrefresh una vez si dy>umbral con adjunto
    —dy=132>60 en el tope, Diag de arranques atribuido a la sonda
    sobre la base pre-sonda—; cierra el pan como ended consumido
    `panActivo=false`, `:7522`; extracción B138 del ended por
    sel+coords excluyendo bypass, `:7534-7536`; retorna `true`
    sin iniciar evento) — la cadena idle ni se alcanza.
    Observables asertados tras la sonda: pan cerrado por consumo,
    pull disparado exactamente una vez en la sonda (refrescando
    true por getter), offset del scroll exactamente el previo
    leído del modelo (0: en el tope, dy descendente clampea a 0),
    search bar NO activada (texto==previo leído del modelo, Diag
    UISearchBar sin delta, sin marcas, `EventoActivo==false`:
    el consumo no inicia evento en esta rama), ended extraído
    (cola sin el ítem; `tocoPendiente=false`, espejo apagado
    leídos del modelo), Δ sonda ==0/0 contra bases atribuidos a
    la vía del bloque pan (retorna antes de incrementar e
    iniciar). Log literal: `refrescando=true panActivo=false
    offsetY=0 arranques=1 UIControl=0 searchDiag=0 activo=false
    cola=0 entregadosDelta=0 eventosDelta=0 texto=""`. Después
    drena/cierra SIN repetir: no queda nada en cola ni evento
    iniciado por la sonda (la rama de consumo no inicia ninguno
    en esta rama), así que el cierre es el bucle `Ejecutar` en
    terminada saliendo en 0 pasos ASERTADOS en el test (Fatal
    explícito si `pasos != 0`, conteo asertado y no solo
    logueado) sin afirmar drenado alguno sobre un evento
    inexistente; la búsqueda nunca se activa en todo el
    escenario (conteo estricto texto==previo y Diag de search
    bar==0 de principio a fin porque el ítem ya fue extraído por
    la rama de consumo), Δ totales atribuidos por tramos (sonda
    == todos los Δ; drenado == 0 porque no queda nada), cola
    vacía. Sin began/moved intermedio afirmado fuera del began
    armado declarado.
  - SEGUIMIENTO B228 (commit `4bd6365f`, tests-only): precedencia
    del bloque pan con moved pendiente sobre un UISearchBar y
    pan armado desde fuera, coords != origen
    (`TestIdleMovedSearchPanActivoB228`): complemento con search
    bar de B212 (moved sobre picker con pan: consume sin
    extraer, drenado genérico sin cambiar la selección) y B208
    (moved sobre segmentado con pan). Verificación previa por
    lectura del encargo: en esta rama NO existe captura began
    de search bar ni despachador idle de search bar (sin
    despacharSearch*/searchActivo en enviarToqueSelector; solo
    la edición de texto B56 y el enabled B103 tocan UISearchBar
    en dyld.go, medido en B227), así que el armado desde fuera
    no compite con ninguna captura previa del control y el
    drenado del moved va por la cadena genérica con el pan ya
    cerrado por la sonda, sin activar nunca la búsqueda
    (condicionado a la captura armada, que no existe en esta
    rama para search bar); la premisa del encargo coincide.
    Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(160,40) entregado directo FUERA del search bar
    sobre el scroll que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído; adjunto de refresh del
    escenario B115/B227: el disparo del pull en la sonda es la
    evidencia fuerte junto al offset); (b) evento ocupado abierto
    y touchesMoved@C1=(120,172) encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, DENTRO del frame
    efectivo del UISearchBar añadido al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: search bar
    `(20,150,200,44)`; C1 dentro re-derivado de esos campos:
    centro del control; texto PREVIO capturado sin manipularlo:
    «» vacío) y con coords != origen (dy=132>60 desde C0,
    declarado: ejerce la rama de consumo con disparo de
    pullrefresh por el adjunto); (c) cierre sin preservar ⇒
    terminada con latch liberado B138 por camino real. Fixture
    declarado: search bar añadida al fixture B115 por escritura
    directa del modelo con objeto libre `0x4e00` (distinto del
    `0x4300` del scroll del fixture B27, como en B227; vista
    UISearchBar `(20,150,200,44)` con texto vacío y delegate
    registrado) + stubs: Thumb `bx lr` `0x4770@0x7100` para el
    IMP moved de VistaPrueba (ejercido al drenar por la cadena
    genérica con handler, como en B212) y ARM `bx lr` `@0x7780`
    para la acción del search bar (no ejercido: ni la sonda ni
    el drenado la inician). MEDIDO en sonda (precedencia trazada
    con líneas de esta rama): guarda-latch pasa → guard B143 no
    sale (pendiente no bypass) → guarda solo-began no aplica
    (sel moved) → BLOQUE PAN rama de consumo con coords!=origen
    (`dyld.go:7520` en esta rama: `aplicarPan(x,y)`, `:7521`;
    dispara el pullrefresh una vez si dy>umbral con adjunto
    —dy=132>60 en el tope, Diag de arranques atribuido a la sonda
    sobre la base pre-sonda—; cierra el pan como gesto consumido
    también para moved —`panActivo=false` incondicional en la
    rama, `:7522`—; extracción por touchesEnded+C1 excluyendo
    bypass NO encuentra candidato porque el pendiente es moved
    (`:7534`: el ítem moved queda intacto en cola,
    `tocoPendiente` recalculado a él `:7543-7545`); retorna
    `true` sin iniciar evento — la cadena idle ni se alcanza).
    Log literal: `refrescando=true panActivo=false offsetY=0
    arranques=1 UIControl=0 searchDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 texto=""`. Observables
    asertados tras la sonda: pan cerrado por consumo, pull
    disparado exactamente una vez (refrescando true por getter),
    offset del scroll exactamente el previo leído del modelo (0:
    en el tope, dy descendente clampea a 0), search bar NO
    activada (texto==previo leído del modelo, Diag UISearchBar
    sin delta, sin marcas, `EventoActivo==false`: el consumo no
    inicia evento en esta rama), moved intacto en cola por
    sel/coords reasertadas con espejo recalculado a él,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 en la sonda
    atribuidos a la vía del bloque pan (retorna antes de
    incrementar e iniciar). Después drena por producción
    (`Ejecutar` en terminada, AtenderFlujoEventos): el moved se
    entrega exactamente una vez por la cadena genérica con el
    pan ya cerrado por la sonda —endpoint de
    `enviarToqueSelector` con handler (`dyld.go:5498-5501`:
    inicia el evento del IMP e incrementa `ToquesEntregados`
    sin sumar `EventosBucle` en este tramo, Δ`ToquesEntregados`
    drenado==1 y Δ`EventosBucle` drenado==0 medidos, como en
    B187/B212) SIN activar nunca la búsqueda: condicionado a
    la captura armada, sin captura de search bar en esta rama
    el moved no alcanza despachador alguno del control, y aun
    con captura armada la activación solo podría venir de
    touchesEnded (sin despachador de search bar en
    `enviarToqueSelector`, verificado por lectura en B227;
    conteo estricto texto==previo y Diag de search bar==0 de
    principio a fin del drenado del moved). Sin ended de cierre
    afirmado en este escenario (como en B212): la secuencia
    termina con el drenado del moved —cola vacía, texto
    intacto—; ningún tramo activa la búsqueda de principio a
    fin. Δ totales por tramos (sonda 0/0 + drenado 1/0),
    refrescando true sostenido desde la sonda, pan sigue cerrado
    (sin began intermedio), sin marcas. La vía de cierre del
    evento genérico al drenar es SOLO `Ejecutar` en terminada,
    SIN rama fallback de arnés en el código (condición de destino
    en B189): la aserción de pasos es incondicional en el test
    (exactamente 3 pasos, Fatal si difiere; medido, sin cierre
    por arnés en este pin ni en el código). Contraste obligatorio
    en una frase: B212 fijó el moved sobre PICKER con pan
    (consumo sin extracción, drenado genérico sin cambiar la
    selección); B227 fijó el ended sobre SEARCHBAR con pan
    consumido+extraído sin activar nunca la búsqueda; aquí el
    moved sobre search bar ni activa la búsqueda en la sonda ni
    al drenar, y el control nunca cambia en ningún tramo del
    retenido. Sin began/moved intermedio afirmado fuera de los
    declarados (armado + retenido).
  - SEGUIMIENTO B229 (commit `609921ec`, tests-only): guarda
    solo-began con began pendiente sobre un UISearchBar y pan
    armado desde fuera, coords != origen
    (`TestIdleBeganSearchPanActivoB229`): complemento con search
    bar de B213 (began sobre picker con pan armado desde fuera:
    guarda anterior al bloque pan en la sonda; al drenar la
    captura began de picker tomó el gesto sin cambiar la
    selección y el pan conservó C0; ended de cierre cambió la
    selección una vez) y B209 (began sobre segmentado).
    Verificación previa por lectura del encargo: en esta rama
    NO existe captura began de search bar ni despachador idle
    de search bar (sin despacharSearch*/searchActivo en
    enviarToqueSelector; solo la edición de texto B56 y el
    enabled B103 tocan UISearchBar en dyld.go, medido en
    B227/B228 y reconfirmado por grep), así que el armado desde
    fuera no compite con ninguna captura previa del control y,
    al drenar, el began retenido lo toma la captura began de
    pan (dyld.go:5360-5372), rearmando el pan en C1 sin activar
    nunca la búsqueda; la premisa del encargo coincide con esa
    vía real. Secuencia real sin manipular latch/`panActivo`:
    (a) began@C0=(160,40) entregado directo FUERA del search bar
    sobre el scroll que ARMA el pan (origen leído de
    `panX0/panY0`, `panScroll` leído; adjunto de refresh del
    escenario B115/B227: con dy>umbral la sonda NO debe disparar
    el pull —arranques==0 con adjunto es observable y refuerza
    que la guarda frena antes del bloque pan—); (b) evento
    ocupado abierto y segundo touchesBegan@C1=(120,172) encolado
    SIN entregar por `EnviarToque` began con bucle ocupado,
    DENTRO del frame efectivo del UISearchBar añadido al fixture
    verificado POR OBSERVABLE (geometría leída del modelo: search
    bar `(20,150,200,44)`; C1 dentro re-derivado de esos campos:
    centro del control; texto PREVIO capturado sin manipularlo:
    «» vacío) y con coords != origen (dy=132>60 desde C0,
    declarado); (c) cierre sin preservar ⇒ terminada con latch
    liberado B138 por camino real. Fixture declarado: search bar
    añadida al fixture B115 por escritura directa del modelo con
    objeto libre `0x4e00` (distinto del `0x4300` del scroll del
    fixture B27, como en B227/B228; vista UISearchBar
    `(20,150,200,44)` con texto vacío y delegate registrado) +
    stub ARM `bx lr` `@0x7780` para la acción del search bar (no
    ejercido en ningún tramo: ni la sonda ni el drenado lo
    inician, sin captura propia del control en esta rama).
    MEDIDO en sonda (guarda trazada anterior al bloque pan por
    lectura de esta rama): guarda-latch pasa → guard B143 no
    sale (pendiente no bypass) → GUARDA SOLO-BEGAN retorna
    `false` ANTES del bloque pan (`dyld.go:7516-7518`).
    Observables asertados tras la sonda: pan SIGUE ARMADO con
    `panX0/panY0`==C0 intactos leídos del modelo (no solo
    `panActivo=true`), sin disparo (arranques sin delta sobre la
    base, refrescando false sostenido pese a dy>umbral con
    adjunto, offset intacto leído), search bar NO activada
    (texto==previo leído del modelo, Diag UISearchBar sin delta,
    sin marcas, `EventoActivo==false`), began intacto en cola
    por sel/coords reasertadas con espejo a C1,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `refrescando=false panActivo=true
    origen=(160,40) offsetY=0 arranques=0 UIControl=0
    searchDiag=0 activo=false cola=1 entregadosDelta=0
    eventosDelta=0 texto=""`. Después drena por producción vía
    `Ejecutar` en terminada: sin captura propia del control en
    esta rama, la entrega real del began retenido va por la
    captura began de pan (`dyld.go:5360-5372`: resetea el pan
    anterior sin aplicar pan ni disparar, retorna antes de
    incrementar e iniciar: Δ0/0) y REARMA el pan con origen C1
    leído (`panX0/panY0`==C1 y `panScroll` leídos del modelo tras
    el tramo; pasos==1 ASERTADOS —una entrega por captura de
    pan, conteo asertado y no solo logueado—) sin activar nunca
    la búsqueda (texto==previo y Diag de search bar==0 de
    principio a fin). Sin ended de cierre afirmado en este
    escenario (como en B212/B228): la secuencia termina con el
    drenado del began —cola vacía, pan rearmado en C1, texto
    intacto—; ningún tramo activa la búsqueda de principio a
    fin. Diag de arranques TOTAL == 0 en todo el escenario
    (sonda 0 + drenado began 0: ningún tramo disparó el pull),
    refrescando false sostenido, Δ`ToquesEntregados`==0 y
    Δ`EventosBucle`==0 en todo el escenario (sonda 0/0 + drenado
    0/0), sin marcas (el pan queda rearmado en C1: hecho medido
    de la captura de pan al drenar, declarado). La vía de cierre
    es exacta por construcción del tramo drenado: la captura
    began de pan no inicia evento (`dyld.go:5360-5372` retorna
    antes de incrementar e iniciar), así que no hay evento que
    cerrar y no se afirma vía de cierre sobre un evento
    inexistente; el bucle de drenado queda fijado por pasos==1
    medido. Contraste obligatorio en una frase: B213 fijó esta
    guarda con PICKER (coords!=origen: frena antes del bloque
    pan; al drenar la captura de picker tomó el gesto sin
    cambiar la selección y el pan conservó C0); B228 fijó el
    moved sobre SEARCHBAR con pan (bloque pan consume sin
    extraer, nunca activada); aquí el began sobre search bar ni
    siquiera alcanza el bloque pan en la sonda, y al drenar la
    captura began de pan —sin captura propia del control en
    esta rama— rearme el pan en C1 sin activar nunca la
    búsqueda. Sin began/moved intermedio afirmado fuera de los
    declarados (armado + retenido).
  - SEGUIMIENTO B230 (commit `c3a37363`, tests-only): sonda idle
    con touchesEnded pendiente sobre un UISearchBar SIN pan
    armado (`TestIdleEndedSearchSinPanB230`): celda sin-pan del
    ended sobre search bar, declarada no caracterizada en B227.
    Verificación previa por lectura del encargo: en esta rama
    NO existe captura began de search bar ni despachador idle
    de search bar (sin despacharSearch*/searchActivo en
    enviarToqueSelector; solo la edición de texto B56 y el
    enabled B103 tocan UISearchBar en dyld.go, reconfirmado por
    grep), así que sin pan el ended no tiene consumidor en la
    cadena idle y su drenado va por la vía genérica. Secuencia
    real sin ningún began que arme el pan (panActivo==false y
    origen a cero leídos del modelo, sin manipular
    latch/`panActivo`): evento ocupado abierto y touchesEnded
    @C1=(120,172) encolado SIN entregar por `EnviarToque` ended
    con bucle ocupado, DENTRO del frame efectivo del
    UISearchBar añadido al fixture verificado POR OBSERVABLE
    (geometría leída del modelo: search bar `(20,150,200,44)`;
    C1 dentro re-derivado de esos campos: centro del control;
    texto PREVIO capturado sin manipularlo: «» vacío); cierre
    sin preservar ⇒ terminada con latch liberado B138 por camino
    real. Fixture declarado: search bar añadida al fixture B115
    por escritura directa del modelo con objeto libre `0x4e00`
    (distinto del `0x4300` del scroll del fixture B27, como en
    B227-B229; vista UISearchBar `(20,150,200,44)` con texto
    vacío y delegate registrado) + stubs: Thumb `bx lr`
    `0x4770@0x7100` para el IMP touchesEnded de VistaPrueba
    (ejercido al drenar por la cadena genérica con handler) y
    ARM `bx lr` `@0x7780` para la acción del search bar (no
    ejercido en ningún tramo). MEDIDO en sonda (consumidor real
    trazado con líneas de esta rama): guarda-latch pasa → guard
    B143 no sale (pendiente no bypass) → guarda solo-began no
    aplica (sel ended) → bloque pan no corre (sin pan armado) →
    CADENA IDLE `dyld.go:7598-7610` sin eslabón de search bar:
    ningún eslabón casa (sin modelos de esos controles en el
    fixture salvo el botón B27 fuera de C1) → ABSTENCIÓN
    B160-corrección `dyld.go:7645-7647` (con pendiente
    touchesEnded sin consumo, salir SIN extraer ni sintetizar).
    Observables asertados tras la sonda: pan sigue sin armar
    (`panActivo==false`, origen a cero leídos), sin disparo
    (arranques sin delta sobre la base), search bar NO activada
    (texto==previo leído del modelo, Diag UISearchBar sin delta,
    sin marcas, `EventoActivo==false`), ended intacto en cola
    por sel/coords reasertadas con espejo a C1,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `panActivo=false origen=(0,0) offsetY=0
    arranques=0 UIControl=0 searchDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 texto=""`. Después drena
    por producción vía `Ejecutar` en terminada: el ended retenido
    se entrega exactamente una vez por la cadena genérica con
    handler —endpoint de `enviarToqueSelector`
    (`dyld.go:5498-5501`: inicia el evento del IMP e incrementa
    `ToquesEntregados` sin sumar `EventosBucle` en este tramo,
    Δ`ToquesEntregados` drenado==1 y Δ`EventosBucle`
    drenado==0 medidos) SIN activar nunca la búsqueda
    (condicionado a la captura armada, que no existe para search
    bar en esta rama; conteo estricto texto==previo y Diag de
    search bar==0 de principio a fin del drenado del ended). Sin
    ended adicional afirmado tras el drenado: la secuencia
    termina con la entrega única del ended retenido —cola
    vacía, texto intacto, pan nunca armado—. Δ totales por
    tramos (sonda 0/0 + drenado 1/0), refrescando false sostenido
    desde el principio (ningún tramo disparó el pull; Diag de
    arranques TOTAL==0), sin marcas. La vía de cierre del evento
    genérico al drenar es SOLO `Ejecutar` en terminada, SIN rama
    fallback de arnés en el código (condición de destino en
    B189): la aserción de pasos es incondicional en el test
    (exactamente 419 pasos ASERTADOS —conteo medido, sin aislar
    el mecanismo de consumo de pasos de esta entrega
    terminada; el moved de B212/B228 cerró en 3 pasos en su
    fixture—; sin cierre por arnés en este pin ni en el código).
    Contraste obligatorio en una frase: B103 fijó el search bar
    sin pan solo por enabled de superficie declarada (sin
    caracterización del ended en la sonda idle —declarado así
    sin inventarlo—); B227 fijó el ended sobre SEARCHBAR con pan
    consumido+extraído por el bloque pan sin activar nunca la
    búsqueda; aquí, sin ningún began que arme el pan, el ended
    sobre search bar no tiene consumidor en la sonda idle (sin
    eslabón en la cadena en esta rama) y solo se entrega una vez
    al drenar por la vía genérica, sin activar nunca la búsqueda
    en ningún tramo. Sin began/moved intermedio afirmado fuera
    del montaje declarado (ningún began previo en este pin).
  - SEGUIMIENTO B231 (commit `3bbc459e`, tests-only): sonda idle
    con touchesMoved pendiente sobre un UISearchBar SIN pan
    armado (`TestIdleMovedSearchSinPanB231`): celda sin-pan del
    moved sobre search bar, espejo de B230 (ended sin pan:
    abstención sin eslabón y drenado genérico único).
    Verificación previa por lectura del encargo: en esta rama NO
    existe captura began de search bar ni despachador idle de
    search bar (sin despacharSearch*/searchActivo en
    enviarToqueSelector; solo la edición de texto B56 y el
    enabled B103 tocan UISearchBar en dyld.go, reconfirmado en
    B227-B230), y la guarda no-ended de la sonda
    (`dyld.go:7586`: con pendiente sel != touchesEnded, retornar
    false antes de la cadena) antecede a todo eslabón.
    Secuencia real sin ningún began que arme el pan
    (`panActivo==false` y origen a cero leídos del modelo, sin
    manipular latch/`panActivo`): evento ocupado abierto y
    touchesMoved@C1=(120,172) encolado SIN entregar por
    `EnviarToque` moved con bucle ocupado, DENTRO del frame
    efectivo del UISearchBar añadido al fixture verificado POR
    OBSERVABLE (geometría leída del modelo: search bar
    `(20,150,200,44)`; C1 dentro re-derivado de esos campos:
    centro del control; texto PREVIO capturado sin manipularlo:
    «» vacío); cierre sin preservar ⇒ terminada con latch
    liberado B138 por camino real. Fixture declarado: search bar
    añadida al fixture B115 por escritura directa del modelo con
    objeto libre `0x4e00` (distinto del `0x4300` del scroll del
    fixture B27, como en B227-B230; vista UISearchBar
    `(20,150,200,44)` con texto vacío y delegate registrado) +
    stubs: Thumb `bx lr` `0x4770@0x7100` para el IMP moved de
    VistaPrueba (ejercido al drenar por la cadena genérica con
    handler) y ARM `bx lr` `@0x7780` para la acción del search
    bar (no ejercido en ningún tramo). MEDIDO en sonda
    (consumidor real trazado con líneas de esta rama):
    guarda-latch pasa → guard B143 no sale (pendiente no
    bypass) → guarda solo-began no aplica (sel moved) → bloque
    pan no corre (sin pan armado) → GUARDA NO-ENDED retorna
    `false` antes de la cadena (`dyld.go:7586`). Observables
    asertados tras la sonda: pan sigue sin armar
    (`panActivo==false`, origen a cero leídos), sin disparo
    (arranques sin delta sobre la base), search bar NO activada
    (texto==previo leído del modelo, Diag UISearchBar sin delta,
    sin marcas, `EventoActivo==false`), moved intacto en cola
    por sel/coords reasertadas con espejo a C1,
    Δ`ToquesEntregados`==0 y Δ`EventosBucle`==0 asertados contra
    bases. Log literal: `panActivo=false origen=(0,0) offsetY=0
    arranques=0 UIControl=0 searchDiag=0 activo=false cola=1
    entregadosDelta=0 eventosDelta=0 texto=""`. Después drena
    por producción vía `Ejecutar` en terminada: el moved retenido
    se entrega exactamente una vez por la cadena genérica con
    handler —endpoint de `enviarToqueSelector`
    (`dyld.go:5498-5501`: inicia el evento del IMP e incrementa
    `ToquesEntregados` sin sumar `EventosBucle` en este tramo,
    Δ`ToquesEntregados` drenado==1 y Δ`EventosBucle`
    drenado==0 medidos) SIN activar nunca la búsqueda y sin
    armar el pan (sin captura propia del control en esta rama;
    el bloque moved de la entrega real exige `panActivo`, y aquí
    no lo hay; conteo estricto texto==previo y Diag de search
    bar==0 de principio a fin del drenado del moved). Sin ended
    adicional afirmado tras el drenado (como en B212/B228): la
    secuencia termina con la entrega única del moved retenido
    —cola vacía, texto intacto, pan nunca armado—. Δ totales por
    tramos (sonda 0/0 + drenado 1/0), refrescando false sostenido
    (ningún tramo disparó el pull; Diag de arranques TOTAL==0),
    sin marcas. La vía de cierre del evento genérico al drenar es
    SOLO `Ejecutar` en terminada, SIN rama fallback de arnés en
    el código (condición de destino en B189): la aserción de
    pasos es incondicional en el test (exactamente 3 pasos
    ASERTADOS —conteo medido, sin aislar el mecanismo de consumo
    de pasos de esta entrega terminada, lección B230-fix—; sin
    cierre por arnés en este pin ni en el código). Contraste
    obligatorio en una frase: B228 fijó el moved sobre SEARCHBAR
    con pan (bloque pan consume sin extraer, drenado genérico sin
    activar nunca la búsqueda); B230 fijó el ended sobre
    SEARCHBAR sin pan (cadena sin eslabón → abstención sin
    extraer, drenado genérico único); aquí el moved sobre search
    bar sin pan ni siquiera alcanza la cadena en la sonda
    (guarda no-ended anterior), y solo se entrega una vez al
    drenar por la vía genérica, sin activar nunca la búsqueda en
    ningún tramo. Sin began/moved intermedio afirmado fuera del
    montaje declarado (ningún began previo en este pin).

- Entrega B34 (2026-12-11, misma rama, sin push; commits `5098f73`
  loader, `8b5ae0c` demo+generador, `7c6f5eb` test —este handoff va
  en el siguiente). Mapa de autoría (paso 1): las demos web son JSON
  de segmentos crudos sin trampolinas dyld ni registro de clases; la
  vía ObjC existente es Mach-O vía `cmd/genbin` (ensamblador A32
  propio + binds), que no encaja con la ruta web (`demos.js` solo
  carga `.json`). Eslabón que faltaba para la vía web: el registro
  de clases en el HLE — resuelto con el campo opcional `clases` del
  loader (retrocompatible: sin campo, `ObjCClases` queda nil) que el
  Resolver ya sabía poblar en `HLE.Clases`; el despacho usa
  `svc #7` directo (sin trampolinas). Generador reutilizado: el
  mini-ensamblador de genbin en una función nueva
  (`cmd/genbin/uikit.go`, enganchada en su `main`).
  - Demo nueva `web/demos/uikit.json` (bundle `demo.nucleo.uikit`,
    NO registrada en `web/demos.js`: eso lo hará V con esta
    evidencia): su ARM crea por `_objc_msgSend` una `UIWindow`
    clave y visible con `UILabel` «Hola UIKit», `UIButton` «Pulsa»
    (buttonWithType: + título + marco) y `UISlider` al 25% de
    [0,100], todo con los selectores/patrones de los tests B2x/B3x.
  - Verificación en el motor por la misma vía de carga que la web
    (`TestDemoUIKitB34`: loader JSON → `Ejecutar`, sin montar el HLE
    a mano): volcado de las cuatro vistas creadas (clases, textos,
    título y estado del slider) y thumb en su fracción.
  - Servida desde este worktree en el puerto propio 8773
    (`scripts/servir.py 8773`, vivo en esta sesión):
    `curl …/demos/uikit.json` → `200 1931`.
  - Volcado literal:

    ```
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -timeout 60s -run 'TestDemoUIKitB34' -v ./maquina/
    === RUN   TestDemoUIKitB34
        uikit_demo_b34_test.go:30: uikit-vista: clase="UIWindow" texto="" titulo="" slider=0/0
        uikit_demo_b34_test.go:30: uikit-vista: clase="UILabel" texto="Hola UIKit" titulo="" slider=0/0
        uikit_demo_b34_test.go:30: uikit-vista: clase="UIButton" texto="" titulo="Pulsa" slider=0/0
        uikit_demo_b34_test.go:30: uikit-vista: clase="UISlider" texto="" titulo="" slider=0/25
        uikit_demo_b34_test.go:53: uikit-thumb: (90,156)=#FFFFFFFF pista(25,156)=#17D128FF
        uikit_demo_b34_test.go:60: uikit-demo: ventana+etiqueta+boton+slider creados por la demo
    --- PASS: TestDemoUIKitB34 (0.00s)
    PASS
    ok  	nucleo/maquina	0.016s
    $ curl -s -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8773/demos/uikit.json
    200 1931
    $ tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./maquina ./loader
    ok  	nucleo/maquina	0.177s
    ok  	nucleo/loader	0.002s
    ```

    Nota de no-discriminación (condición del crítico B190): con coords==origen, aun sin la guarda
    solo-began la sub-rama de tap (B158) + guarda no-ended darían los mismos observables; la
    atribución a la guarda vale por lectura del orden (7595 precede a 7598), y la discriminación
    diferencial la fijó B189 con coords!=origen.
    Nota de no-discriminación (condición del crítico B194): con coords==origen, aun sin la guarda
    solo-began este pin daría los mismos observables (la sub-rama de tap B158 no desarma con
    pendiente began y la guarda no-ended retorna antes de la cadena); la atribución a la guarda
    vale por lectura del orden (7595 precede a 7599), y la discriminación diferencial la fijó
    B193 con coords!=origen.