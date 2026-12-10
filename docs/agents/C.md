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
- Entrega: (vacía de momento; la rellena C en su worktree y el orquestador la integra)
