#!/usr/bin/env python3
"""Informe ligero del cgroup, presión de memoria y procesos; no mata nada."""

import argparse
import subprocess
from pathlib import Path


MIB = 1024 * 1024
GIB = 1024 * MIB


def leer_mapa(path):
    valores = {}
    for linea in path.read_text().splitlines():
        partes = linea.split()
        if len(partes) >= 2:
            try:
                valores[partes[0]] = int(partes[1])
            except ValueError:
                pass
    return valores


def leer_entero(path):
    valor = path.read_text().strip()
    return None if valor == "max" else int(valor)


def leer_presion(path):
    presion = {}
    for linea in path.read_text().splitlines():
        partes = linea.split()
        if not partes:
            continue
        campos = dict(campo.split("=", 1) for campo in partes[1:] if "=" in campo)
        presion[partes[0]] = {k: float(v) for k, v in campos.items() if k.startswith("avg")}
    return presion


def procesos_pss(proc_root):
    filas = []
    for entrada in proc_root.iterdir():
        if not entrada.name.isdigit():
            continue
        try:
            comando = (entrada / "comm").read_text().strip() or "?"
            rollup = leer_mapa(entrada / "smaps_rollup")
            filas.append((rollup.get("Pss:", 0), int(entrada.name), comando))
        except (OSError, ValueError):
            continue
    return sorted(filas, reverse=True)


def mostrar_mib(etiqueta, valor):
    if valor is None:
        print(f"{etiqueta}: no disponible")
    else:
        print(f"{etiqueta}: {valor / MIB:.1f} MiB ({valor} bytes)")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cgroup-root", type=Path, default=Path("/sys/fs/cgroup"))
    parser.add_argument("--proc-root", type=Path, default=Path("/proc"))
    parser.add_argument("--presupuesto-operativo", type=int, default=4 * GIB, help="presupuesto máximo en bytes; por defecto 4 GiB")
    args = parser.parse_args()
    root = args.cgroup_root

    actual = leer_entero(root / "memory.current")
    maximo = leer_entero(root / "memory.max")
    estadisticas = leer_mapa(root / "memory.stat")
    eventos = leer_mapa(root / "memory.events")
    presion = leer_presion(root / "memory.pressure")
    swap = leer_entero(root / "memory.swap.current")
    swap_maximo = leer_entero(root / "memory.swap.max")

    print("=== Preflight de recursos (solo lectura; no termina procesos) ===")
    mostrar_mib("memory.current", actual)
    mostrar_mib("memory.max", maximo)
    mostrar_mib("margen nominal", maximo - actual if maximo is not None and actual is not None else None)
    presupuesto = args.presupuesto_operativo if maximo is None else min(maximo, args.presupuesto_operativo)
    mostrar_mib("presupuesto operativo efectivo", presupuesto)
    mostrar_mib("margen operativo", presupuesto - actual if actual is not None else None)
    mostrar_mib("anon", estadisticas.get("anon"))
    mostrar_mib("file cache", estadisticas.get("file"))
    mostrar_mib("file inactive (candidato a reclaim)", estadisticas.get("inactive_file"))
    mostrar_mib("file active", estadisticas.get("active_file"))
    mostrar_mib("shmem", estadisticas.get("shmem"))
    mostrar_mib("file_mapped", estadisticas.get("file_mapped"))
    mostrar_mib("slab reclaimable", estadisticas.get("slab_reclaimable"))
    mostrar_mib("swap actual", swap)
    mostrar_mib("swap.max", swap_maximo)
    print("memory.events: " + " ".join(f"{k}={v}" for k, v in sorted(eventos.items())))
    for clase in ("some", "full"):
        valores = presion.get(clase, {})
        print(f"memory.pressure {clase}: " + " ".join(f"{k}={v:.2f}" for k, v in sorted(valores.items())))

    cpu_max = root / "cpu.max"
    if cpu_max.exists():
        print(f"cpu.max: {cpu_max.read_text().strip()}")
    cpu_stat = root / "cpu.stat"
    if cpu_stat.exists():
        estadisticas_cpu = leer_mapa(cpu_stat)
        print("cpu.stat: " + " ".join(f"{k}={v}" for k, v in sorted(estadisticas_cpu.items())))

    print("=== PSS por proceso (top 10, KiB) ===")
    pss = procesos_pss(args.proc_root)
    for kb, pid, comando in pss[:10]:
        print(f"pid={pid} pss={kb} KiB comm={comando}")
    print("=== Árbol de procesos ===")
    arbol = subprocess.run(
        ["ps", "-eo", "pid,ppid,psr,rss,comm", "--forest"],
        text=True,
        capture_output=True,
        check=False,
    )
    print(arbol.stdout.strip() or f"ps falló: {arbol.stderr.strip()}")

    alguna = presion.get("some", {}).get("avg10", 0.0)
    completa = presion.get("full", {}).get("avg10", 0.0)
    margen = presupuesto - actual if actual is not None else None
    inactiva = max(0, estadisticas.get("inactive_file", 0) - estadisticas.get("shmem", 0))
    slab = estadisticas.get("slab_reclaimable", 0)
    recuperable = inactiva + slab
    efectiva = margen + recuperable if margen is not None else None
    mostrar_mib("file/slab potencialmente recuperable (estimación)", recuperable)
    mostrar_mib("margen efectivo estimado", efectiva)
    if completa >= 0.1 or alguna >= 1.0 or (efectiva is not None and efectiva < 256 * MIB):
        print("DECISIÓN: ALTO RIESGO; no iniciar otra carga pesada. Reducir concurrencia y volver a medir.")
        return 2
    if margen is not None and margen < 512 * MIB and alguna == 0 and completa == 0:
        print("DECISIÓN: CAUTELA; el margen nominal es bajo sin PSI; serializar, repetir preflight y no inferir OOM solo de la caché.")
        return 0
    print("DECISIÓN: SIN PRESIÓN ACTIVA detectada; ejecutar cargas pesadas una a una y repetir preflight entre ellas.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())