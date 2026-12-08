# D5: recompilación A32 → WASM

> El intérprete sigue siendo el motor principal. Esta ruta de recompilación
> existe para el subconjunto verificado y se activa sólo donde aporta
> evidencia; el resto de instrucciones degradan con `no-implementado`.

## Subconjunto recompilable

`recompilador/wasm.go` traduce A32 `MOV` (inmediato o registro desplazado),
`ADD`, `SUB`, `AND`, `ORR`, `EOR`, `BIC`, `MVN`, `CMP`, `LDR` y `STR` de palabra,
`BL`/`BX LR` (cada rutina destino es una función wasm), más un único bucle
hacia atrás, una única rama condicional hacia adelante (`if` sin else) por
rutina, con las banderas N/Z/C/V modeladas y todos los códigos de condición
ARM (`BEQ/BNE/BCS/BCC/BMI/BPL/BVS/BVC/BHI/BLS/BGE/BLT/BGT/BLE`).

`CompilarThumb` añade un front-end Thumb-2 (el IPA ejecuta 98,6 % Thumb) para
las mismas operaciones en su forma Thumb (`MOVS/ADDS/SUBS/CMP/LDR/STR/B<cond>/
BL/BX LR`), con las direcciones reales por instrucción de 16 o 32 bits. Los
bloques `IT` se compilan con su condición estática (el patrón del IT se conoce
al compilar): cada instrucción afectada se envuelve en `if` y sólo la última
del bloque actualiza banderas, igual que el intérprete. Las ramas bajo `IT` se
rechazan.

El módulo WebAssembly generado tiene:

- una memoria exportada de una página (64 KiB);
- una función exportada `run` sin argumentos (la rutina principal);
- r0..r7 y las banderas N/Z/C/V más un temporal como **globales** i32 mutables
  compartidos entre funciones (los locales de wasm son por función), con
  `i32.add`, `i32.sub`, `i32.eqz`, `i32.eq`, `i32.ne`, `i32.lt_u`, `i32.ge_u`,
  `i32.and`, `i32.or`, `i32.xor`, `i32.not`, desplazamientos,
  `i32.load`/`i32.store`, `loop`, `if`, `br`/`br_if`, `call` y `return`.

El codificador LEB128 y las secciones (tipo, función, memoria, exportación y
código) se generan en el proyecto; no se usa una librería externa.

## Frontera SVC/HLE

El banco de registros vive en globales de wasm dentro de cada bloque, y en la
frontera SVC se sincroniza con un **marco en memoria lineal** compartida con el
intérprete Go (base 0x1000): r0..r7 en +0x00, banderas N/Z/C/V en +0x20, PC del
SVC en +0x30, motivo en +0x34 y número de servicio en +0x38. El módulo exporta
`entrar` y `salir` para el intercambio, y cada bloque posterior a un SVC es una
función exportada (`bloque1`, `bloque2`…) que se reanuda donde quedó.

Al llegar a un SVC el bloque publica el marco, llama a `salir` y retorna a Go,
que atiende el servicio y vuelve a entrar al bloque siguiente. Medido en el
navegador con un programa Thumb con SVC: `valorFrontera=6` (el «HLE» suma el
número de SVC a r0 y el bloque siguiente suma r1) y `fronteraMs=0.2` para 1000
idas y vueltas completas.

## API en el motor

```js
window.NucleoMotor.recompilar(programaHex) // -> módulo WASM en base64
```

El programa de prueba es `web/demos/jit.json`: `MOV r0,#0x100`, `MOV r1,#7`,
`ADD r2,r0,r1`, `STR r2,[r0]`, `SVC #0`. La versión recompilada omite el `SVC`
y escribe `0x107` en `M[0x100]`.

## Evidencia ejecutada (navegador, CDP)

Comando literal:

```
node scripts/engine-check.mjs
```

Salida literal (fase JIT; bucle A32 con BL y bucle Thumb real):

```json
"jit": {
  "valorCompilado": "0x107",
  "interpreterMs": 352.14,
  "compiladoMs": 0.01,
  "valorBucle": 512,
  "valorBucleInterp": 512,
  "interpreterBucleMs": 2020.63,
  "compiladoBucleMs": 1.71,
  "valorThumb": 37,
  "valorThumbInterp": 37,
  "interpreterThumbMs": 502.34,
  "compiladoThumbMs": 0.31
}
```

1000 ejecuciones por ruta, mismo hardware y mismos programas. El programa
pequeño A32 (5 instrucciones), el bucle A32 (512 iteraciones con
`LDR/BL/ADD/SUBS/CMP/BGE`) y el bucle Thumb (32 iteraciones con
`MOVS/LDR/ADDS/SUBS/BNE` y un bloque `IT EQ; MOVEQ`, demo
`web/demos/jit-thumb.json`) dan el mismo resultado observable en las dos rutas
(`0x107`, `512` y `37`). La comparación es de extremo a extremo: incluye el
coste de las llamadas JS↔Go y el reinicio de la máquina en la ruta
interpretada, que es precisamente el coste que la recompilación elimina. En los
bucles la diferencia es de ~1200x (A32) y ~1600x (Thumb).

## Límite

No son recompilables la pila, las cargas con signo, VFP, SVC, más de un bucle,
más de una rama hacia adelante por rutina, ramas anidadas ni `BX` distinto de
`LR`. La cobertura medida del subconjunto sobre el IPA real: 5,8 % de los PCs
distintos y **4,0 % ponderada por ejecución**
(`MUESTREO total=100000 recompilables=4019 pct=4.0 rachaMedia=0.04 rachaMax=16
rachas8=6`). La racha recompilable media es de 0,04 instrucciones: no hay
fragmentos calientes contiguos que recompilar, así que ejecutar el juego
recompilado exige ampliar el traductor a bloques básicos generales, no un
ajuste. Mientras tanto el intérprete cubre el ISA completo implementado.
