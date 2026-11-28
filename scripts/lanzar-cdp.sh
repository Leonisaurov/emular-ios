#!/bin/bash
# Arranque del navegador CDP de verificación (AGENTS.md §11).
# VM free tier: 764 MiB de RAM; flags obligatorios para no entrar en swap continuo.
# No lanzar un segundo navegador ni cambiar el puerto 9222.
set -eu

BIN=/home/rocky/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell
PROFILE=/home/rocky/Develop/.tmp/cdp-profile
LOG=/home/rocky/Develop/.tmp/cdp-chrome.log

mkdir -p "$PROFILE"
setsid nohup "$BIN" \
  --headless \
  --remote-debugging-port=9222 \
  --user-data-dir="$PROFILE" \
  --no-sandbox \
  --disable-gpu \
  --disable-dev-shm-usage \
  --single-process \
  --no-zygote \
  --js-flags=--max-old-space-size=128 \
  --renderer-process-limit=1 \
  --disable-background-networking \
  --disable-extensions \
  --disable-background-timer-throttling \
  --disable-renderer-backgrounding \
  --num-raster-threads=1 \
  about:blank > "$LOG" 2>&1 < /dev/null &

sleep 3
curl -s --max-time 10 http://127.0.0.1:9222/json/version | head -c 200
echo
