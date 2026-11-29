#!/usr/bin/env python3
"""Desensamblado de verificación con capstone sobre la rodaja ARMv7 del IPA.
Uso: <venv>/bin/python scripts/descap.py <ipa> <inicio> <fin>"""
import plistlib
import struct
import sys
import zipfile

from capstone import Cs, CS_ARCH_ARM, CS_MODE_ARM, CS_MODE_THUMB

ruta, ini, fin = sys.argv[1], int(sys.argv[2], 16), int(sys.argv[3], 16)
with zipfile.ZipFile(ruta) as z:
    info = plistlib.loads(z.read([n for n in z.namelist() if n.endswith('Info.plist')][0]))
    datos = z.read([n for n in z.namelist() if n.endswith('/' + info['CFBundleExecutable'])][0])
if struct.unpack_from('<I', datos, 0)[0] == 0xBEBAFECA:
    n = struct.unpack_from('>I', datos, 4)[0]
    for k in range(n):
        cpu, sub, off, size, align = struct.unpack_from('>IIIII', datos, 8 + k * 20)
        if cpu == 12 and sub == 9:
            base, datos = off, datos[off:off + size]
            break
pos, segmentos = 28, []
for _ in range(struct.unpack_from('<I', datos, 16)[0]):
    cmd, size = struct.unpack_from('<II', datos, pos)
    if cmd == 1:
        vmaddr, vmsize, fileoff, filesize = struct.unpack_from('<IIII', datos, pos + 24)
        segmentos.append((vmaddr, vmsize, fileoff, filesize))
    pos += size

md = Cs(CS_ARCH_ARM, CS_MODE_ARM)
md.detail = False
for vmaddr, vmsize, fileoff, filesize in segmentos:
    if not (vmaddr <= ini < vmaddr + filesize):
        continue
    off = fileoff + (ini - vmaddr)
    code = datos[off:off + (fin - ini)]
    for ins in md.disasm(code, ini):
        print('0x%08X  0x%08X  %-8s %s' % (ins.address, int.from_bytes(ins.bytes, 'little'), ins.mnemonic, ins.op_str))
    break
