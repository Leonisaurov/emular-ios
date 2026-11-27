# D5: recompilación A32 → WASM

> El intérprete sigue siendo el motor principal. Esta ruta de recompilación
> existe para el subconjunto verificado y se activa sólo donde aporta
> evidencia; el resto de instrucciones degradan con `no-implementado`.

## Subconjunto recompilable

`recompilador/wasm.go` traduce A32 `MOV` (inmediato o registro desplazado),
`ADD`, `SUB` y `STR` de palabra a un módulo WebAssembly con:

- una memoria exportada de una página (64 KiB);
- una función exportada `run` sin argumentos;
- r0..r3 como locales `i32`, con `i32.add`, `i32.sub`, `i32.and`, `i32.or`,
  `i32.xor`, `i32.not`, desplazamientos e `i32.store` para la memoria.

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

Salida literal (fase JIT):

```json
"jit": {
  "valorCompilado": "0x107",
  "interpreterMs": 2590.02,
  "compiladoMs": 0.04
}
```

1000 ejecuciones por ruta, mismo hardware y mismo programa. La comparación es
de extremo a extremo: incluye el coste de las llamadas JS↔Go del intérprete,
que es precisamente el coste que la recompilación elimina. El módulo compilado
produjo el mismo valor observable (`0x107`) que la demo interpretada.

## Límite

No son recompilables los saltos, la pila, las cargas con signo ni los
accesos a registros fuera de r0..r3. Ampliar el
recompilador exige añadir traducción, test en `recompilador/wasm_test.go`,
vector y verificación CDP; mientras tanto el intérprete cubre el ISA completo
implementado.
