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

El debugger de la página refleja `x0` y el PC de 64 bits. `engine-check.mjs`
verifica este vector en el navegador con el selector «AArch64».

## Límite actual

Sólo estas nueve codificaciones están soportadas. El resto devuelve
`ErrNoImplementado` con el evento `no-implementado`, nunca se ejecuta por
error. Ampliar AArch64 requiere añadir código, test y vector a este catálogo.
