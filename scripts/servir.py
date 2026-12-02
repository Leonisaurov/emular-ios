#!/usr/bin/env python3
"""Servidor de vista previa en el puerto fijo 8765 con COOP/COEP.

Necesario para SharedArrayBuffer/Web Workers (D6). Sustituye al
`python3 -m http.server` de la fase de diseño, mantiene el mismo puerto y
sirve exclusivamente el directorio web/.
"""
import functools
import http.server
import socketserver
import sys

# Puerto fijo por defecto; se puede indicar otro cuando el 8765 lo ocupa
# otro proyecto (por ejemplo 8766).
PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 8765
DIRECTORY = "web"


class Handler(http.server.SimpleHTTPRequestHandler):
    def end_headers(self):
        self.send_header("Cross-Origin-Opener-Policy", "same-origin")
        self.send_header("Cross-Origin-Embedder-Policy", "require-corp")
        self.send_header("Cross-Origin-Resource-Policy", "same-origin")
        super().end_headers()


class ServidorReutilizable(socketserver.TCPServer):
    # Permite reenlazar el puerto justo después de un reinicio, cuando aún
    # quedan conexiones en TIME-WAIT (TCPServer no lo habilita por defecto).
    allow_reuse_address = True


if __name__ == "__main__":
    handler = functools.partial(Handler, directory=DIRECTORY)
    with ServidorReutilizable(("0.0.0.0", PORT), handler) as httpd:
        print(f"serving {DIRECTORY} on http://127.0.0.1:{PORT} (COOP/COEP)", flush=True)
        httpd.serve_forever()
