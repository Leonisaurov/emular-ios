#!/usr/bin/env python3
"""Busca símbolos en el Mach-O de un IPA (ARM32). Uso: simbusca.py <ipa> <regex>"""
import re
import struct
import sys
import zipfile

ruta, patron = sys.argv[1], sys.argv[2]
with zipfile.ZipFile(ruta) as z:
    import plistlib
    # Un IPA puede traer varios Info.plist y el primero ser un placeholder
    # (${EXECUTABLE_NAME}): se elige el que nombra un ejecutable presente.
    exe = None
    for entrada in z.namelist():
        if not entrada.endswith('Info.plist'):
            continue
        info = plistlib.loads(z.read(entrada))
        nombre = info.get('CFBundleExecutable', '')
        candidatos = [n for n in z.namelist() if n.endswith('/' + nombre)]
        if candidatos:
            exe = candidatos[0]
            break
    if exe is None:
        raise SystemExit('sin ejecutable en el IPA')
    datos = z.read(exe)

magic = struct.unpack_from('<I', datos, 0)[0]
if magic == 0xBEBAFECA:  # Mach-O universal (bytes CA FE BA BE leídos little-endian)
    nfat = struct.unpack_from('>I', datos, 4)[0]
    base = None
    for k in range(nfat):
        cpu, sub, off, size, align = struct.unpack_from('>IIIII', datos, 8 + k * 20)
        if cpu == 12 and sub == 9:  # ARMv7 (la imagen que carga el motor)
            base = off
            break
    if base is None:
        raise SystemExit('sin arquitectura ARM')
    datos = datos[base:]
    magic = struct.unpack_from('<I', datos, 0)[0]
assert magic == 0xFEEDFACE, hex(magic)
ncmds, sizeofcmds = struct.unpack_from('<II', datos, 16)
pos = 28
simbolos = []
for _ in range(ncmds):
    cmd, size = struct.unpack_from('<II', datos, pos)
    if cmd == 0x2:
        symoff, nsyms, stroff, strsize = struct.unpack_from('<IIII', datos, pos + 8)
        break
    pos += size
else:
    raise SystemExit('sin LC_SYMTAB')
rx = re.compile(patron)
for k in range(nsyms):
    strx, tipo, sect, desc, valor = struct.unpack_from('<IBBH I'.replace(' ', ''), datos, symoff + k * 12)
    fin = datos.find(b'\0', stroff + strx)
    nombre = datos[stroff + strx:fin].decode('utf-8', 'replace')
    if patron == 'all' or rx.search(nombre):
        print('0x%08X %s' % (valor, nombre))
