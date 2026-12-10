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
