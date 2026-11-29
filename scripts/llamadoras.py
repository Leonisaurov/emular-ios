#!/usr/bin/env python3
"""Busca instrucciones BL/BLX que apuntan a una dirección. Uso: llamadoras.py <ipa> <0xdir>"""
import plistlib
import struct
import sys
import zipfile

ruta, destino = sys.argv[1], int(sys.argv[2], 16)
hasta = int(sys.argv[3], 16) if len(sys.argv) > 3 else destino
with zipfile.ZipFile(ruta) as z:
    info = plistlib.loads(z.read([n for n in z.namelist() if n.endswith('Info.plist')][0]))
    datos = z.read([n for n in z.namelist() if n.endswith('/' + info['CFBundleExecutable'])][0])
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
