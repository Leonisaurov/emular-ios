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
ARM (`BEQ/BNE/BCS/BCC/BMI/BPL/BVS/BVC/BHI/BLS/BGE/BLT/BGT/BLE`), a un módulo
WebAssembly con:

- una memoria exportada de una página (64 KiB);
- una función exportada `run` sin argumentos (la rutina principal);
- r0..r7 y las banderas N/Z/C/V más un temporal como **globales** i32 mutables
  compartidos entre funciones (los locales de wasm son por función), con
  `i32.add`, `i32.sub`, `i32.eqz`, `i32.eq`, `i32.ne`, `i32.lt_u`, `i32.ge_u`,
  `i32.and`, `i32.or`, `i32.xor`, `i32.not`, desplazamientos,
  `i32.load`/`i32.store`, `loop`, `if`, `br`/`br_if`, `call` y `return`.

El codificador LEB128 y las secciones (tipo, función, memoria, exportación y
código) se generan en el proyecto; no se usa una librería externa.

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

Salida literal (fase JIT; el bucle de 512 iteraciones llama por BL a una
subrutina y sale con BGE sobre N/V):

```json
"jit": {
  "valorCompilado": "0x107",
  "interpreterMs": 799,
  "compiladoMs": 0.02,
  "valorBucle": 512,
  "valorBucleInterp": 512,
  "interpreterBucleMs": 2414.75,
  "compiladoBucleMs": 1.42
}
```

1000 ejecuciones por ruta, mismo hardware y mismos programas. El programa
pequeño (5 instrucciones) y el bucle (512 iteraciones sobre 512 palabras con
`LDR/BL/ADD/SUBS/CMP/BGE`, subrutina con `BX LR`, demo
`web/demos/jit-bucle.json`) dan el mismo resultado observable en las dos rutas
(`0x107` y `512`). La comparación es de extremo a extremo: incluye el coste de
las llamadas JS↔Go y el reinicio de la máquina en la ruta interpretada, que es
precisamente el coste que la recompilación elimina. En el bucle con llamada la
diferencia es ~1700x.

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
