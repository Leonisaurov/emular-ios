# Handoff A — CPU, ISA y recompilación

- Objetivo inicial (A1): arquitectura del recompilador dinámico general
  (descubrimiento de bloques básicos con flujo real, interworking ARM/Thumb,
  IT, fronteras HLE, fallback exacto) + prototipo pequeño con test diferencial
  contra el intérprete. Luego A2: perfil de bloques calientes y cobertura
  ponderada reproducible sobre el IPA real.
- Reserva: `recompilador/*`; `cpu/*`/`aarch64/*` solo lectura salvo contrato
  explícito con el orquestador. Worktree `IOS-wt/cpu-recompiler`, puerto 8767.
- Ya leído: `docs/RECOMPILACION-D5.md`, `docs/BENCH-D5.md`, `docs/CPU.md`,
  `docs/VECTORES-DORADOS.md`, `docs/ESTADO.md` §5/§9. Datos heredados a
  reverificar: cobertura 4 %, racha 0,04, híbrido 0/360 a 1,25M pasos/s.
- Restricciones: el intérprete es la referencia y la ruta por defecto; nada
  de comparar un bucle ya compilado contra máquinas recién creadas; sin casos
  especiales por aplicación.
- Done esperado: diseño + prototipo en su rama con
  `tcr -c 3 -m 2G -H 1536M -s 1G -r 512M go test -count=1 -p 1 ./recompilador ./cpu`
  en verde y salida literal pegada aquí; estado actualizado en este archivo.
- Entrega: (vacía de momento; la rellena A en su worktree y el orquestador la integra)
