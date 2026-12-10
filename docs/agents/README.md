# Trabajadores — roles, aislamiento y continuidad

Roles (máx. 5 simultáneos; solo el orquestador delega e integra):

| Rol | Rama / worktree | Puerto | Responsabilidad |
| --- | --- | --- | --- |
| A CPU/recompilación | `agent/cpu-recompiler` → `IOS-wt/cpu-recompiler` | 8767 | `cpu/`, `aarch64/`, `recompilador/`, vectores dorados |
| B Frameworks/UIKit | `agent/ios-frameworks` → `IOS-wt/ios-frameworks` | 8768 | ObjC, Foundation, UIKit, CoreAnimation, apps Mach-O propias |
| C Gráficos/multimedia | `agent/graphics` → `IOS-wt/graphics` | 8769 | `maquina/gl.go`, backend WebGL/software, CG, audio |
| D Compatibilidad | `agent/compatibility` → `IOS-wt/compatibility` | 8770 | `loader/`, Mach-O/IPA/dyld, servicios, matriz de apps |
| E Validación (opcional) | `agent/verification` | 8771 | Regresión, fuzzing acotado, benchmarks independientes |

Contrato de cada trabajador: escribe solo en su worktree; commits pequeños en
su rama (nunca `push`); verifica con `tcr` (`AGENTS.md` §7) y pega comando y
salida literal en su handoff (`A.md`…`D.md`); no toca `BACKLOG.json`,
`REGISTRO.md` ni archivos fuera de su reserva; no crea subagentes; ante un
bloqueo entrega evidencia + siguiente vía distinta, no una petición de
referencia al usuario. Vista principal de integración: **8766** (sirve el
`main`); un trabajador solo levanta su puerto con `python3 scripts/servir.py
<P>` desde la raíz de su worktree, y comparte el CDP 9222 serializando checks.

Continuidad (sin depender del historial conversacional):

```
bash scripts/orquestador-estado.sh   # estado real desde disco (worktrees, backlog, servidores)
```

Si una sesión de trabajador se agota o se pierde, el orquestador la reanuda
en su mismo worktree con su `sessionID` (follow-up) o, desde shell:
`opencode run -s <sesión> --agent builder "<siguiente tarea + puntero a su handoff>"`
ejecutado con `workdir` = worktree. El supervisor no auto-instala servicios ni
reinicia procesos ajenos: registra, detecta duplicados y deja las sesiones
recuperables desde `BACKLOG.json` + estos handoffs + git. Comprobación de
recuperación hecha el 2026-12-10 (ver `REGISTRO.md`, H0.9).
