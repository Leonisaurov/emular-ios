# Handoff D — Compatibilidad real, cargador y servicios

- Objetivo inicial (D1): causa raíz de la guarda de transición del IPA actual
  (`door_handler` 0x6BF50: `integerForKey:@"level1"`, `sl==0x1728`,
  `_unlockall_levels`) con trazas de NSUserDefaults y flujo real de la app.
  Después D2: inventario automático de símbolos y verificación en disco de
  `mm3freeipad.ipa` / `manic2free` (arquitecturas, procedencia).
- Reserva temporal exclusiva: `maquina/dyld.go` para D1; `loader/*`,
  `cmd/ipainfo/*`, sondas en `cmd/ipaejecutar/*`. Worktree
  `IOS-wt/compatibility`, puerto 8770.
- Ya leído: `docs/ESTADO.md` §5–§7, `docs/REGISTRO.md` cabecera (pad a 9,35 de
  la puerta 2, ±12 sostenido >100M pasos; las 3 condiciones fallan en limpio).
- Restricciones: **prohibido** forzar `_unlockall_levels`, escribir
  preferencias de progreso, teletransportar o usar sondas como evidencia de
  jugabilidad; prohibido copiar IPA privados al worktree o a git; símbolos
  desconocidos se listan, no se sustituyen por éxito silencioso.
- Done esperado: informe de causa clasificada (HLE incorrecto / interacción /
  restricción legítima) con comandos y salidas literales; si hay corrección,
  test general en verde con
  `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./loader ./maquina`.
- Entrega: (vacía de momento; la rellena D en su worktree y el orquestador la integra)
