# Vectores dorados AArch64 (D1)

> Catálogo de la base AArch64 integrada en `maquina/` y servida en `js/wasm`.
> Las codificaciones se han obtenido de las reglas públicas del ISA A64; no se
> ha leído código de implementaciones ajenas. Los valores esperados se
> comprueban en `aarch64/interprete_test.go` y `maquina/maquina_test.go`.

| ID | Palabra | Instrucción | Estado inicial | Estado final |
| --- | --- | --- | --- | --- |
| `a64-movz-001` | `0xD2800540` | `MOVZ x0, #42` | x0=0 | x0=42 |
| `a64-movz-002` | `0xD2802002` | `MOVZ x2, #0x100` | x2=0 | x2=0x100 |
| `a64-movk-003` | `0xE2AACF00` | `MOVK x0, #0x5678, LSL #16` | x0=0x1234 | x0=0x56781234 |
| `a64-add-004` | `0x91002001` | `ADD x1, x0, #8` | x0=0x56781234 | x1=0x5678123C |
| `a64-str-005` | `0xF9000040` | `STR x0, [x2]` | x2=0x100 | M[0x100]=x0 (8 bytes) |
| `a64-ldr-006` | `0xF9400041` | `LDR x1, [x2]` | M[0x100]=x0 | x1=x0 |
| `a64-b-007` | `0x14000002` | `B +8` | PC=0x18 | PC=0x20 |
| `a64-ret-008` | `0xD65F03C0` | `RET x30` | x30=0x40 | PC=0x40 |
| `a64-svc-009` | `0xD4000001` | `SVC #0` | — | terminación limpia |
| `a64-adds-010` | `0x31001401` | `ADDS x1, x0, #5` | x0=5 | x1=10 |
| `a64-subs-011` | `0x7100141F` | `SUBS xzr, x1, #5` | x1=10 | Z=1, C=1 |
| `a64-lsl-012` | `0xD3800C02` | `LSL x2, x0, #3` | x0=5 | x2=40 |
| `a64-asr-013` | `0xD3C00803` | `ASR x3, x0, #2` | x0=5 | x3=1 |
| `a64-mov-014` | `0xAA0103E4` | `MOV x4, x1` | x1=10 | x4=10 |
| `a64-cbz-015` | `0x34000041` | `CBZ x0, +8` | x0=5 | no tomado |
| `a64-bl-016` | `0x94000002` | `BL +8` | PC=0x1C | PC=0x24, x30=0x20 |
| `a64-stp-017` | `0xA9000440` | `STP x0, x1, [x2]` | x2=0x200 | M[0x200]=x0, M[0x208]=x1 |
| `a64-ldp-018` | `0xA9401043` | `LDP x3, x4, [x2]` | M[0x200/0x208] | x3=x0, x4=x1 |
| `a64-adr-019` | `0x10000085` | `ADR x5, +0x10` | PC=0x8014 | x5=0x8024 |
| `a64-tbz-020` | `0x34000040` | `TBZ x0, #0, +8` | x0=0x11 | no tomado |
| `a64-tbnz-021` | `0x37000041` | `TBNZ x1, #0, +8` | x1=0x23 | tomado |
| `a64-strb-022` | `0x39000040` | `STRB w0, [x2]` | x0=0x34 | M[0x200]=0x34 |
| `a64-ldrb-023` | `0x39400041` | `LDRB w1, [x2]` | M[0x200]=0x34 | x1=0x34 |
| `a64-strh-024` | `0x79000840` | `STRH w0, [x2,#2]` | x0=0x34 | M[0x202]=0x34 |
| `a64-ldrh-025` | `0x79400843` | `LDRH w3, [x2,#2]` | M[0x202]=0x34 | x3=0x34 |
| `a64-blr-026` | `0xD63F0080` | `BLR x4` | x4=0x8024 | PC=0x8024, x30=0x8020 |

## Programa integrado

`web/demos/a64.json` encadena `MOVZ`, `MOVZ`, `STR`, `LDR` y `SVC #0`. La
instantánea observable es:

```json
"modo": "aarch64",
"pc64": "0000000000008014",
"registros64[0]": "000000000000002A",
"registros64[1]": "000000000000002A",
"terminada": true
```

El debugger de la página refleja `x0` y el PC de 64 bits. La demo «A64-Ops»
(`web/demos/a64b.json`) encadena `ADDS`, `SUBS`, `LSL`, `ASR`, `MOV`, `CBZ` y
`BL`; La demo «A64-Pares» (`web/demos/a64c.json`) añade `STP`/`LDP`, `ADR` y
`TBZ`/`TBNZ`; la demo «A64-Bytes» añade `STRB`/`LDRB`/`STRH`/`LDRH` y `BLR`.
`engine-check.mjs` verifica las cuatro demos en el navegador.

## Límite actual

Sólo estas veintiséis codificaciones están soportadas. El resto devuelve
`ErrNoImplementado` con el evento `no-implementado`, nunca se ejecuta por
error. Ampliar AArch64 requiere añadir código, test y vector a este catálogo.
