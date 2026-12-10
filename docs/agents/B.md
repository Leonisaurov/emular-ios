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
