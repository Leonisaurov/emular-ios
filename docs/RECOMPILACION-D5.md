# D5: recompilación A32 → WASM

> El intérprete sigue siendo el motor principal. Esta ruta de recompilación
> existe para el subconjunto verificado y se activa sólo donde aporta
> evidencia; el resto de instrucciones degradan con `no-implementado`.

## Subconjunto recompilable

`recompilador/wasm.go` traduce A32 `MOV` (inmediato o registro desplazado),
`ADD`, `SUB`, `AND`, `ORR`, `EOR`, `BIC`, `MVN`, `CMP`, `LDR` y `STR` de palabra,
más un único bucle hacia atrás (`B`, `BEQ`, `BNE` con la bandera Z) y una única
rama condicional hacia adelante (`BEQ`/`BNE` if sin else), a un módulo
WebAssembly con:

- una memoria exportada de una página (64 KiB);
- una función exportada `run` sin argumentos;
- r0..r7 como locales `i32`, la bandera Z en otro local, con `i32.add`,
  `i32.sub`, `i32.eqz`, `i32.and`, `i32.or`, `i32.xor`, `i32.not`,
  desplazamientos, `i32.load`/`i32.store`, `loop` y `br`/`br_if`.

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

Salida literal (fase JIT, con el bucle de 512 iteraciones y un if):

```json
"jit": {
  "valorCompilado": "0x107",
  "interpreterMs": 692.19,
  "compiladoMs": 0.01,
  "valorBucle": 256,
  "valorBucleInterp": 256,
  "interpreterBucleMs": 519.75,
  "compiladoBucleMs": 0.59
}
```

1000 ejecuciones por ruta, mismo hardware y mismos programas. El programa
pequeño (5 instrucciones) y el bucle (512 iteraciones sobre 512 palabras con
`LDR/CMP/BEQ/ADD/SUBS/BNE`, demo `web/demos/jit-bucle.json`) dan el mismo
resultado observable en las dos rutas (`0x107` y `256`). La comparación es de
extremo a extremo: incluye el coste de las llamadas JS↔Go y el reinicio de la
máquina en la ruta interpretada, que es precisamente el coste que la
recompilación elimina. En el bucle con rama la diferencia es ~880x.

## Límite

No son recompilables las llamadas (`BL`), la pila, las cargas con signo, VFP,
SVC, más de un bucle, más de una rama hacia adelante ni ramas anidadas. `BL`
exige un banco de registros compartido entre funciones wasm (los locales son
por función) o el inline de un único sitio de llamada. La cobertura medida del
subconjunto sobre los PCs ejecutados de un IPA real es del 5,8 % (y 4,0 %
ponderada por ejecución: `MUESTREO total=100000 recompilables=4019 pct=4.0`),
así que ejecutar el juego recompilado exige ampliar el traductor a bloques
básicos generales, no un ajuste. Mientras tanto el intérprete cubre el ISA
completo implementado.
