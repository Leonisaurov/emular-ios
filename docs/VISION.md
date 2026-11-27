# Visión y principios — Emulador de iOS en Go → WASM

Complemento de la carta (`../README.md`). Desarrolla la visión, las fases, sus
criterios de terminación, los límites y el glosario. Las decisiones vinculantes
están en [`DECISIONES.md`](DECISIONES.md): D1–D6 están `CONFIRMADA`.

## Visión

Ejecutar aplicaciones iOS tempranas dentro de un entorno WebAssembly generado
desde Go: primero una experiencia visible correcta, después una construcción
verificable y por último la funcionalidad de emulación.

El proyecto se construye **desde cero**. De los trabajos de referencia
(touchHLE, arm64js, vphone-cli, Corellium) se toman **solo ideas**, sin leer ni
copiar su código fuente.

## Principios rectores

1. **Lo visible antes que lo invisible**: se puede juzgar la experiencia sin
   que exista el motor.
2. **La corrección antes que la amplitud**: una construcción reproducible y
   probada precede a cualquier ampliación de capacidades.
3. **La función antes que la optimización**: se emula primero un conjunto
   mínimo verificable; la velocidad no es criterio de la fase 3.
4. **Lo diferido no se da por rechazado**: las opciones no elegidas quedan como
   fases posteriores y solo se proponen con evidencia.
5. **Legalidad por diseño**: solo software obtenido legalmente; sin DRM, sin
   componentes propietarios redistribuidos, sin sugerir respaldo de Apple.

## Las tres fases, en orden

### Fase 1 — Diseño visible

Definir y hacer navegable la interfaz observable: cómo se presenta el proyecto,
cómo se elige una app, qué se muestra durante la carga y qué se muestra cuando
la emulación aún no existe. Es una fase de producto, no de motor. D4 fija su
alcance: launcher + debugger.

### Fase 2 — Construcción correcta

Establecer la estructura del proyecto en Go, la cadena de compilación a WASM y
las pruebas. Con D1–D6 confirmadas, lo que se verifica es que el artefacto se
produce, se reproduce y se prueba, y que cada dependencia está declarada.

### Fase 3 — Funcionalidad

Hacer que el artefacto emule el conjunto mínimo de comportamientos acordado,
apoyándose en una demo propia (D3) sobre `js/wasm` (D2) y CPU de 32 bits (D1).
D5 y D6 también están confirmadas: la ejecución usa un **intérprete** en V1 y
V3, con un **solo hilo cooperativo**. La recompilación a WASM, los hilos y los
workers son fases posteriores diferidas, no decisiones pendientes.

## Criterios de «hecho»

| Fase | Criterio de terminación (verificable) |
| --- | --- |
| 1. Diseño visible | Las pantallas y flujos acordados existen como artefacto navegable; el recorrido completo se puede revisar sin motor; los estados de carga y error están representados. |
| 2. Construcción correcta | Un comando documentado regenera el WASM desde cero; las pruebas pasan; el origen de cada dependencia consta por escrito; no hay código externo copiado. |
| 3. Funcionalidad | El conjunto mínimo acordado se ejecuta y su salida coincide con una expectativa escrita; los fallos conocidos se registran en `DECISIONES.md` o en el registro que corresponda, sin ocultarlos. |

Regla de paso: para avanzar de la fase N a la N+1 deben cumplirse **todos** los
criterios de la fase N. No se admiten excepciones silenciosas.

## Límites legales y éticos

- Sin afiliación ni respaldo oficial de Apple; no se usan sus marcas ni
  recursos para inducir a pensar lo contrario.
- Solo software obtenido legalmente por quien lo usa.
- Sin ruptura de DRM: no se elude FairPlay, no se extraen claves, no se
  distribuyen binarios cifrados ni se facilita su descifrado.
- Sin firmware, imágenes de sistema ni claves de Apple en el proyecto.
- De las referencias externas se toman ideas, nunca código; Corellium es
  comercial y su modelo no se replica sin licencia.

## Glosario mínimo

| Término | Definición operativa en este proyecto |
| --- | --- |
| HLE | *High-Level Emulation*: se implementan los servicios de alto nivel del SO que la app invoca y se traducen al entorno anfitrión. Es el enfoque elegido como marco. |
| LLE | *Low-Level Emulation*: emulación de CPU y dispositivos con un SO real encima. Enfoque alternativo que **no** seguimos. |
| Mach-O | Formato de ejecutables y librerías de macOS/iOS. |
| dyld | Enlazador dinámico de Apple: carga las librerías que necesita un Mach-O. |
| IPA | Paquete de app iOS (`Payload/*.app` dentro de un ZIP); los de App Store llegan cifrados con DRM. |
| WASM | *WebAssembly*: bytecode portátil, destino de la compilación desde Go; objetivo primario en navegador `js/wasm`, con `wasip1` para CI/tests (ver **D2**, confirmada). La recompilación a WASM del código de la app está diferida por D5. |

## Decisiones confirmadas y fase posterior

Confirmadas por el usuario el 2026-11-27 (ver [`DECISIONES.md`](DECISIONES.md)):

- **D1** — 32 bits primero (ARMv7 / A32+Thumb); AArch64 como meta posterior.
- **D2** — navegador `js/wasm` como objetivo primario; `wasip1` para CI/tests.
- **D3** — apps.demo propias primero; IPA reales como objetivo posterior.
- **D4** — diseño visible con launcher + debugger.
- **D5** — intérprete para V1 y V3; recompilación a WASM solo si un benchmark
  la justifica.
- **D6** — un solo hilo cooperativo; `SharedArrayBuffer` y workers diferidos.

No quedan decisiones pendientes: D1–D6 están `CONFIRMADA` y no se reabren. La
recompilación a WASM (JIT) y los hilos con `SharedArrayBuffer` son **fase
posterior diferida**, no rechazada: solo se proponen si una evidencia concreta
(un benchmark para JIT, una necesidad demostrada para hilos) lo justifica.

Esto acota la fase 1 a launcher + debugger, el destino primario al navegador y
la ejecución de V1/V3 a intérprete de un solo hilo. El alcance funcional de la
fase 3 queda definido por las demos propias y sus expectativas escritas.
