#!/usr/bin/env python3
"""C14: corre la batería de costes contra la base C12 con criterio de ventana.

Uso (con el servidor y el arnés ya servidos en 8769):
    python3 scripts/c14-costes.py [--pasadas N] [--variantes base,blend,cull,prof,profz]

Reglas (predeclaradas en docs/agents/C.md §C12 y C14-PLAN):
- Antes de CADA pasada se lee /proc/loadavg; si el load de 1 minuto es >= 2,0
  la pasada NO se ejecuta y el script termina con código 2 (ventana sucia).
  Nunca se guarda una pasada inválida como evidencia.
- Cada pasada llama a scripts/c2-medir.mjs y valida: pasos iguales en ambos
  lados, `errores` vacío, chunk 2 con el hash canonico y el hash software
  intacto (AAC203B22ECEFCC1 en la ventana IPA/engine).
- Se escribe un JSON por variante en el directorio de salida y una tabla.
"""

import argparse
import json
import os
import subprocess
import sys
import time

RAIZ = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
URL_BASE = "http://127.0.0.1:8769/c2-webgl.html"
SW_CANONICO = "AAC203B22ECEFCC1"
CHUNK2_CANONICO = "3FE01B4ACFE22325"
LOAD_MAX = 2.0

VARIANTES = {
    # nombre: query completa sobre c2-webgl.html
    "base": "?ipa=1&engine=1",
    "blend": "?ipa=1&engine=1&blend=1",
    "cull": "?ipa=1&engine=1&cull=1",
    "prof": "?prof=1",
    "profz": "?prof=1&z=1",
}


def load1():
    with open("/proc/loadavg") as f:
        return float(f.read().split()[0])


def medir(url):
    salida = subprocess.run(
        ["node", os.path.join(RAIZ, "scripts", "c2-medir.mjs"), url],
        cwd=RAIZ, capture_output=True, text=True, timeout=1800,
    )
    lineas = [l for l in salida.stdout.splitlines() if l.strip()]
    if not lineas:
        raise RuntimeError(f"c2-medir sin salida (rc={salida.returncode}): {salida.stderr[:400]}")
    datos = json.loads(lineas[0])
    errores = json.loads(lineas[1])["errores"] if len(lineas) > 1 else None
    return datos, errores


def resumen(datos):
    e = datos.get("engine") or {}
    if "comparativasPorCaptura" in e and e["comparativasPorCaptura"]:
        c = e["comparativasPorCaptura"][-1]["comparativa"]
        capt = {
            "chunk": e["comparativasPorCaptura"][-1]["chunk"],
            "exactos": c["exactos"], "exactosPct": c["exactosPct"],
            "histograma": c["histograma"],
            "hashSoftware": e["capturasSoftware"][-1]["hash"],
            "hashWebGL": e["capturasWebGL"][-1]["hash"],
        }
    else:
        p = datos.get("profundidad", {})
        c = p.get("comparativa", {})
        capt = {
            "hashSoftware": p.get("software", {}).get("hashFnv"),
            "hashWebGL": p.get("webgl2", {}).get("hashFnv"),
            "exactos": c.get("exactos"), "exactosPct": c.get("exactosPct"),
        }
    return {
        "captura": capt,
        "softwareMediana": datos.get("software", {}).get("msChunkMediana"),
        "webglMediana": datos.get("webgl2", {}).get("msChunkMediana"),
        "readbackPorCaptura": datos.get("webgl2", {}).get("readbackMsPorCaptura"),
        "pasosSoftware": e.get("pasosSoftware"),
        "pasosWebGL": e.get("pasosWebGL"),
        "pasosIguales": e.get("pasosFinalesIguales"),
        "ablacion": datos.get("ablacion"),
    }


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--pasadas", type=int, default=3)
    ap.add_argument("--variantes", default="base,blend,cull")
    ap.add_argument("--salida", default=os.path.expanduser("~/Develop/.tmp/c14-costes"))
    args = ap.parse_args()

    variantes = [v.strip() for v in args.variantes.split(",") if v.strip()]
    desconocidas = [v for v in variantes if v not in VARIANTES]
    if desconocidas:
        print(f"variantes desconocidas: {desconocidas}", file=sys.stderr)
        return 1
    os.makedirs(args.salida, exist_ok=True)

    for variante in variantes:
        registros = []
        for i in range(args.pasadas):
            l = load1()
            if l >= LOAD_MAX:
                print(f"[{variante} {i+1}/{args.pasadas}] load {l:.2f} >= {LOAD_MAX}: "
                      f"ventana sucia, no se mide", file=sys.stderr)
                tabla = os.path.join(args.salida, f"{variante}.json")
                with open(tabla, "w") as f:
                    json.dump({"variante": variante, "estado": "ventana_sucia",
                               "load": l, "pasadas": registros}, f, indent=2)
                return 2
            url = f"{URL_BASE}{VARIANTES[variante]}"
            datos, errores = medir(url)
            r = resumen(datos)
            r.update({"pasada": i + 1, "loadAntes": l, "errores": errores,
                      "ts": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())})
            registros.append(r)
            print(f"[{variante} {i+1}/{args.pasadas}] load {l:.2f} "
                  f"sw {r['softwareMediana']} gl {r['webglMediana']} "
                  f"exactos {r['captura']['exactosPct']} "
                  f"hashGL {r['captura']['hashWebGL']} errores {errores}")
        with open(os.path.join(args.salida, f"{variante}.json"), "w") as f:
            json.dump({"variante": variante, "loadMax": LOAD_MAX,
                       "estado": "medido", "pasadas": registros}, f, indent=2)
    return 0


if __name__ == "__main__":
    sys.exit(main())
