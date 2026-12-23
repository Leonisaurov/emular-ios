#!/usr/bin/env python3
"""Laboratorio de navegación de Emular/IOS.

Compara sistemáticamente entradas (acelerómetro, touchpad, toques) desde el
MISMO snapshot del emulador, de forma acotada y reproducible, y tabula por
experimento: posición, velocidad lineal y angular, gravedad, rumbo, regulador,
tiempo físico y de juego, contactos, distancia al waypoint y desenlace.

Uso:
  python3 scripts/laboratorio_navegacion.py \
      --arnes build/ipaejecutar --ipa web/ipa-ref/mm3freeipad.ipa \
      --dir-snap ~/Develop/.tmp/emular-snapshots \
      --base s1300 --experimentos experimentos.json [--limite 400000000]

Formato de experimentos.json (lista):
  [
    {"nombre": "acel-1g-x",
     "entradas": ["acel 1 0", "run 20000000"],
     "objetivo": [137, 37]},
    {"nombre": "pad-derecha",
     "entradas": ["inicio 300,120", "movimiento 300,120", "run 20000000",
                  "padfin"]}
  ]

Cada experimento programa comandos literales del REPL del arnés y termina con
la captura de su estado. No modifica el snapshot base: restaurar es de solo
lectura sobre él.
"""

import argparse
import json
import math
import os
import re
import subprocess
import sys

CAMPOS_BOLA = re.compile(
    r"paso=(?P<paso>\d+).*?bola=(?P<bola>[-\d.,e]+)"
    r"(?: rb=(?P<rb>0x[0-9A-F]+) v=(?P<v>[-\d.,e]+) w=(?P<w>[-\d.,e]+)"
    r" activ=(?P<activ>\d+) grav=(?P<grav>[-\d.,e]+) invm=(?P<invm>[-\d.e]+))?"
)
CAMPOS_ESTADO = re.compile(r"(?P<clave>_[a-z_]+|thumb_pad_[xy]|vel_offset|regulated_[a-z_]+|old_[xy]_dir)=[-\d.e]+")


def numeros(texto):
    if not texto:
        return None
    return [float(x) for x in texto.split(",")]


def parsear_estado(linea):
    estado = {}
    m = CAMPOS_BOLA.search(linea)
    if not m:
        return None
    estado["paso"] = int(m.group("paso"))
    estado["bola"] = numeros(m.group("bola"))
    for clave, campo in (("v", "v"), ("w", "w"), ("grav", "grav")):
        valor = numeros(m.group(campo))
        if valor is not None:
            estado[clave] = valor
    if m.group("invm"):
        estado["invm"] = float(m.group("invm"))
    for clave, valor in re.findall(r"(_[a-z_]+|thumb_pad_[xy]|vel_offset|regulated_[a-z_]+|old_[xy]_dir)=([-\d.e]+)", linea):
        try:
            estado[clave] = float(valor)
        except ValueError:
            pass
    return estado


def guion(experimento, base, dir_snap, resultados):
    nombre = experimento["nombre"]
    lineas = [f"snapshot load {base}"]
    for entrada in experimento["entradas"]:
        lineas.append(entrada)
    lineas.append(f"snapshot save {nombre} mem")
    lineas.append(f"snapshot info {nombre}")
    lineas.append("man")
    lineas.append("quit")
    return "\n".join(lineas) + "\n"


def lanzar(arnes, ipa, dir_snap, limite, guion_texto, entorno):
    cmd = [arnes, ipa, str(limite)]
    env = dict(os.environ)
    env.update({"IOS_REPL": "1", "IOS_SNAPSHOT_DIR": dir_snap})
    env.update(entorno)
    proc = subprocess.run(
        cmd,
        input=guion_texto.encode(),
        capture_output=True,
        env=env,
        timeout=1800,
    )
    # La salida del arnés puede incluir volcados binarios: se decodifica de
    # forma tolerante en vez de fallar por un byte no UTF-8.
    return proc.stdout.decode("utf-8", "replace") + proc.stderr.decode("utf-8", "replace")


def analizar(salida, objetivo):
    """Extrae el estado antes de la primera ejecución y el final."""
    estados = []
    for linea in salida.splitlines():
        estado = parsear_estado(linea)
        if estado is not None:
            estados.append(estado)
    contactos = None
    for linea in salida.splitlines():
        if "BOLAMAN" in linea:
            m = re.search(r"BOLAMAN n=(\d+)", linea)
            if m:
                contactos = int(m.group(1))
    if len(estados) < 2:
        return None
    # estados[0] es el arranque del proceso; el primero tras `snapshot load`
    # es el estado inicial del experimento.
    inicio, fin = estados[1], estados[-1]
    fila = {
        "nombre": None,
        "paso_ini": inicio["paso"],
        "paso_fin": fin["paso"],
        "pos_ini": inicio["bola"],
        "pos_fin": fin["bola"],
        "v_fin": fin.get("v"),
        "w_fin": fin.get("w"),
        "grav_fin": fin.get("grav"),
        "contactos": contactos,
        "level_time": fin.get("_level_time"),
        "par": fin.get("_par"),
        "calibmode": fin.get("_calibmode"),
        "paused": fin.get("_paused"),
        "thumb_pad": fin.get("_use_thumb_pad"),
        "pad_x": fin.get("thumb_pad_x"),
        "pad_y": fin.get("thumb_pad_y"),
        "vel_offset": fin.get("vel_offset"),
        "reg_vel": fin.get("regulated_vel_accel"),
        "reg_turn": fin.get("regulated_turn_accel"),
    }
    if fin.get("v"):
        v = fin["v"]
        fila["rumbo"] = round(math.degrees(math.atan2(v[1], v[0])), 1)
        fila["velocidad"] = round(math.sqrt(sum(c * c for c in v)), 2)
    if objetivo and fin["bola"]:
        dx = objetivo[0] - fin["bola"][0]
        dy = objetivo[1] - fin["bola"][1]
        fila["dist_waypoint"] = round(math.hypot(dx, dy), 2)
    if inicio["bola"] and fin["bola"]:
        fila["desplazamiento"] = round(
            math.dist(inicio["bola"], fin["bola"]), 3)
        fila["dt_z"] = round(fin["bola"][2] - inicio["bola"][2], 3)
    if fin.get("_level_time") is not None and inicio.get("_level_time") is not None:
        fila["dt_juego_ms"] = int(fin["_level_time"] - inicio["_level_time"])
    return fila


COLUMNAS = [
    "nombre", "paso_ini", "paso_fin", "pos_fin", "desplazamiento", "dt_z",
    "velocidad", "rumbo", "v_fin", "w_fin", "grav_fin", "contactos",
    "level_time", "dt_juego_ms", "par", "calibmode", "paused", "thumb_pad",
    "pad_x", "pad_y", "vel_offset", "reg_vel", "reg_turn", "dist_waypoint",
]


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--arnes", required=True)
    ap.add_argument("--ipa", required=True)
    ap.add_argument("--dir-snap", required=True)
    ap.add_argument("--base", required=True, help="snapshot del que parte cada experimento")
    ap.add_argument("--experimentos", required=True, help="JSON con la lista")
    ap.add_argument("--limite", type=int, default=400000000)
    ap.add_argument("--resultados", default="lab")
    ap.add_argument("--entorno", action="append", default=[], help="CLAVE=VALOR extra")
    ap.add_argument("--salida", default="lab_navegacion.tsv")
    args = ap.parse_args()

    with open(args.experimentos, encoding="utf-8") as f:
        experimentos = json.load(f)

    dir_snap = os.path.expanduser(args.dir_snap)
    resultados = os.path.join(dir_snap, args.resultados)
    os.makedirs(resultados, exist_ok=True)
    entorno = {}
    for par in args.entorno:
        clave, _, valor = par.partition("=")
        entorno[clave] = valor

    filas = []
    for experimento in experimentos:
        texto = guion(experimento, args.base, args.dir_snap, args.resultados)
        salida = lanzar(args.arnes, args.ipa, dir_snap, args.limite, texto, entorno)
        fila = analizar(salida, experimento.get("objetivo"))
        if fila is None:
            print(f"[fallo] {experimento['nombre']}: sin estado", file=sys.stderr)
            continue
        fila["nombre"] = experimento["nombre"]
        filas.append(fila)
        print(f"[ok] {fila['nombre']} desplazamiento={fila.get('desplazamiento')} "
              f"velocidad={fila.get('velocidad')} dt_z={fila.get('dt_z')}")
        # Traza completa por experimento, para no perder evidencia.
        with open(os.path.join(resultados, experimento["nombre"] + ".log"), "w", encoding="utf-8") as f:
            f.write(salida)

    with open(args.salida, "w", encoding="utf-8") as f:
        f.write("\t".join(COLUMNAS) + "\n")
        for fila in filas:
            f.write("\t".join(str(fila.get(c, "")) for c in COLUMNAS) + "\n")
    print(f"tabla: {args.salida} ({len(filas)} experimentos)")


if __name__ == "__main__":
    main()
