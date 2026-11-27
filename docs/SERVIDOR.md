# Servidor de vista previa (puerto fijo 8765)

El puerto sigue siendo **8765** y el directorio servido, `web/`. Para D6 se
sustituye el `python3 -m http.server` inicial por un servidor que añade las
cabeceras exigidas por `SharedArrayBuffer`:

```
make servir
```

Equivale a:

```
python3 scripts/servir.py
```

Cabeceras verificadas:

```
curl -sI http://127.0.0.1:8765/index.html | grep -i 'HTTP/\|cross-origin'
```
```
HTTP/1.0 200 OK
Cross-Origin-Opener-Policy: same-origin
Cross-Origin-Embedder-Policy: require-corp
Cross-Origin-Resource-Policy: same-origin
```

Con esto `crossOriginIsolated === true` en la página y los Web Workers pueden
compartir el `SharedArrayBuffer` usado por `NucleoMotor.hilosReales(n)`.
`make verificar-todo` sigue ejecutando `cdp-check` y `engine-check` contra este
mismo servidor; no se abre un segundo puerto.
