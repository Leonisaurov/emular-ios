#!/bin/bash
# Estado del programa integral (mandato 2026-12-10) desde disco, sin mutar nada.
# Uso: bash scripts/orquestador-estado.sh
# Reanudación: opencode run -s <sesion> --agent builder "<tarea>" (workdir = worktree)
set -u
raiz=$(dirname "$0")/..
cd "$raiz" || exit 1
echo "== fecha =="; date '+%Y-%m-%d %H:%M %Z'
echo "== git =="; git status -sb | head -3; git log --oneline -3
echo "== worktrees =="; git worktree list
for wt in $(git worktree list --porcelain | awk '/^worktree /{print $2}'); do
  echo "-- $wt"; git -C "$wt" status -sb | head -2
done
echo "== backlog =="
python3 -c "
import json,collections
d=json.load(open('docs/BACKLOG.json'))
c=collections.Counter(t['estado'] for t in d['tareas'])
print('base', d['base'], 'actualizado', d['actualizado'])
for t in d['tareas']:
    print(f\"{t['id']:22s} {t['estado']:12s} resp={t['responsable']}\")
print('resumen', dict(c))
"
echo "== recursos =="; free -h | head -2; df -h . | tail -1; uptime
echo "== servicios (solo lectura) =="
curl -s -o /dev/null -w 'web 8766: %{http_code} %{size_download}\n' --max-time 5 http://127.0.0.1:8766/index.html || echo "web 8766: sin respuesta"
curl -s -o /dev/null -w 'cdp 9222: %{http_code}\n' --max-time 5 http://127.0.0.1:9222/json/version || echo "cdp 9222: sin respuesta"
echo "== reanudar trabajador (documentado, no ejecutado aqui) =="
echo "opencode run -s <sessionID> --agent builder \"Continua tu tarea; lee docs/agents/<rol>.md y docs/BACKLOG.json\""
