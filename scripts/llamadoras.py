#!/usr/bin/env python3
"""Busca instrucciones BL/BLX que apuntan a una dirección. Uso: llamadoras.py <ipa> <0xdir>"""
import plistlib
import struct
import sys
import zipfile

ruta, destino = sys.argv[1], int(sys.argv[2], 16)
hasta = int(sys.argv[3], 16) if len(sys.argv) > 3 else destino
with zipfile.ZipFile(ruta) as z:
    # Igual que simbusca: puede haber varios Info.plist y el primero ser un
    # placeholder; se busca el que nombra un ejecutable presente.
    datos = None
    for entrada in z.namelist():
        if not entrada.endswith('Info.plist'):
            continue
        info = plistlib.loads(z.read(entrada))
        nombre = info.get('CFBundleExecutable', '')
        candidatos = [n for n in z.namelist() if n.endswith('/' + nombre)]
        if candidatos:
            datos = z.read(candidatos[0])
            break
    if datos is None:
        raise SystemExit('sin ejecutable en el IPA')
fat = struct.unpack_from('<I', datos, 0)[0]
if fat == 0xBEBAFECA:
    n = struct.unpack_from('>I', datos, 4)[0]
    for k in range(n):
        cpu, sub, off, size, align = struct.unpack_from('>IIIII', datos, 8 + k * 20)
        if cpu == 12 and sub == 9:
            datos = datos[off:off + size]
            break
magic, cpu, sub, tipo, ncmds, sizeofcmds, flags = struct.unpack_from('<IIIIIII', datos, 0)
pos = 28
segmentos = []
for _ in range(ncmds):
    cmd, size = struct.unpack_from('<II', datos, pos)
    if cmd == 1:  # LC_SEGMENT
        nombre = datos[pos + 8:pos + 24].split(b'\0')[0].decode()
        vmaddr, vmsize, fileoff, filesize = struct.unpack_from('<IIII', datos, pos + 24)
        segmentos.append((nombre, vmaddr, vmsize, fileoff, filesize))
    pos += size

for nombre, vmaddr, vmsize, fileoff, filesize in segmentos:
    for k in range(0, filesize - 4, 4):
        w = struct.unpack_from('<I', datos, fileoff + k)[0]
        if (w & 0x0E000000) != 0x0A000000:  # BL/BLX A32: 101 l
            continue
        off = (w & 0xFFFFFF) << 2
        if off & 0x02000000:
            off -= 0x04000000
        dest = vmaddr + k + 8 + off
        if destino <= dest <= hasta:
            print('%s 0x%08X: 0x%08X -> 0x%08X cond=%X' % (nombre, vmaddr + k, w, dest, w >> 28))
    # Thumb-2 BL/BLX: 11110 S imm10 / 11111 J1 J2 (1=BL, 0=BLX). El binario
    # de la app es Thumb, así que sin este barrido no se ve ningún llamador.
    for k in range(0, filesize - 4, 2):
        h1, h2 = struct.unpack_from('<HH', datos, fileoff + k)
        if (h1 & 0xF800) != 0xF000 or (h2 & 0xD000) not in (0xD000, 0xC000):
            continue
        s = (h1 >> 10) & 1
        j1 = (h2 >> 13) & 1
        j2 = (h2 >> 11) & 1
        i1 = (~(j1 ^ s)) & 1
        i2 = (~(j2 ^ s)) & 1
        imm = (s << 24) | (i1 << 23) | (i2 << 22) | ((h1 & 0x3FF) << 12) | ((h2 & 0x7FF) << 1)
        if s:
            imm -= 0x2000000
        dest = vmaddr + k + 4 + imm
        if destino <= dest <= hasta:
            print('%s 0x%08X: %04X %04X -> 0x%08X %s' % (
                nombre, vmaddr + k, h1, h2, dest, 'bl' if h2 & 0x1000 else 'blx'))
