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
- Entrega: (vacía de momento; la rellena B en su worktree y el orquestador la integra)
