#!/usr/bin/env python3
"""Anota con capstone las PCs ejecutadas que vuelca el arnés.

Entrada: líneas "PC <pc> <palabra> <thumb>" (cmd/ipaejecutar con
IOS_DUMP_PCS=1). Salida: las mismas líneas con el texto de capstone al final.
Uso: isa_capstone.py < pcs.txt > pcs-capstone.txt
"""
import sys

from capstone import Cs, CS_ARCH_ARM, CS_MODE_ARM, CS_MODE_THUMB

arm = Cs(CS_ARCH_ARM, CS_MODE_ARM)
thumb = Cs(CS_ARCH_ARM, CS_MODE_THUMB)

for cruda in sys.stdin.buffer:
    # La salida del emulador puede traer bytes no UTF-8 en textos de la app.
    linea = cruda.decode("utf-8", "replace")
    campos = linea.split()
    if len(campos) < 4 or campos[0] != "PC":
        continue
    pc = int(campos[1], 16)
    palabra = int(campos[2], 16)
    es_thumb = campos[3] == "1"
    md = thumb if es_thumb else arm
    datos = palabra.to_bytes(4, "little")
    ins = next(iter(md.disasm(datos, pc)), None)
    texto = (ins.mnemonic + " " + ins.op_str).strip() if ins else "?"
    print("PC 0x%X 0x%08X %d %s" % (pc, palabra, int(es_thumb), texto))
