# Carta del proyecto — Emulador de iOS en Go → WASM

> Documento marco. Fija la visión, los objetivos y no-objetivos, el orden de las
> fases, sus criterios de «hecho», los límites legales y éticos y el glosario
> mínimo. Las decisiones técnicas **no resueltas** se registran en
> [`docs/DECISIONES.md`](docs/DECISIONES.md) y **no se contestan aquí**.

Proyecto construido **desde cero** en Go compilado a WebAssembly. Se toman
**solo ideas** de trabajos previos (touchHLE, arm64js, vphone-cli, Corellium);
**no se lee ni se copia su código fuente**.

## Visión (una frase)

> Ejecutar aplicaciones iOS tempranas dentro de un entorno WebAssembly generado
> desde Go, empezando por una experiencia visible correcta, siguiendo por una
> construcción verificable y terminando por la funcionalidad de emulación.

## Objetivos

- Definir una experiencia de usuario observable antes de escribir el motor.
- Producir un artefacto WASM reproducible a partir de código Go propio.
- Emular el comportamiento observable de las aplicaciones sobre una interfaz
  de sistema operativo de alto nivel (enfoque HLE), sin arrancar un SO real.
- Mantener cada fase verificable con criterios explícitos de terminación.
- Registrar toda decisión no tomada como preguntas abiertas, sin responderlas.

## No metas (qué NO intentamos)

- **No arrancar iOS real**: no se busca boquear/iniciar el sistema operativo de
  Apple, sino emular la interfaz que las apps consumen (enfoque HLE).
- **No romper DRM**: no se eluden protecciones de cifrado (FairPlay), no se
  extraen claves ni se distribuyen binarios cifrados.
- **No atacar el 64-bit moderno (todavía)**: se emula primero 32 bits
  (ARMv7 / A32+Thumb); AArch64 queda diferido como meta posterior, no
  descartado (ver **D1**, confirmada el 2026-11-27).

## Las tres fases (en orden)

1. **Diseño visible** — qué ve y qué hace el usuario antes de que exista motor.
2. **Construcción correcta** — estructura, tipos, build Go→WASM y pruebas que
   demuestran que el artefacto se genera de forma determinista y verificable.
3. **Funcionalidad** — emulación real de un conjunto mínimo de comportamientos
   acordado, ejecutándose sobre la construcción anterior.

El orden es estricto: una fase no se da por terminada sin los criterios de su
predecesora. Los detalles están en [`docs/VISION.md`](docs/VISION.md).

### Criterios de «hecho»

| Fase | Se considera hecha cuando… |
| --- | --- |
| 1. Diseño visible | Existen las pantallas y flujos acordados en un artefacto navegable; el recorrido de carga de una app se puede recorrer y revisar; no se requiere motor para evaluarlo. |
| 2. Construcción correcta | El build Go→WASM se reproduce desde cero con un comando documentado; las pruebas del repositorio pasan; el origen de cada dependencia está declarado; no se ha copiado código externo. |
| 3. Funcionalidad | El conjunto mínimo de comportamientos acordado se ejecuta en el artefacto WASM y su resultado es verificable frente a una expectativa escrita; los fallos conocidos quedan registrados, no ocultos. |

> Los umbrales concretos (qué apps, qué comandos, qué expectativas) no se fijan
> en esta carta porque dependen de decisiones abiertas; se anotarán en
> `docs/DECISIONES.md` cuando se confirmen.

## Límites legales y éticos

- **Sin afiliación con Apple**: se respeta el aviso de no afiliación; no se
  usan marcas, nombres ni recursos gráficos de Apple para sugerir respaldo
  oficial.
- **Solo software obtenido legalmente**: se procesan únicamente binarios y
  paquetes que el usuario posee o ha obtenido conforme a ley.
- **Binarios descifrados por el titular**: el trabajo se apoya en binarios
  descifrados legítimamente por su dueño; el proyecto no participa en el
  descifrado, no distribuye copias ni facilita eludir FairPlay.
- **Sin firmware, claves ni imágenes de Apple**: no se incluyen ni se
  redistribuyen componentes propietarios del sistema.
- **Ideas, no código**: de touchHLE, arm64js, vphone-cli y Corellium se toman
  únicamente ideas y nociones de diseño; no se reutiliza código fuente.
  Corellium es producto comercial y no se replica su modelo sin licencia.

## Glosario mínimo

- **HLE** (*High-Level Emulation*): emulación de alto nivel; en lugar de
  reproducir el hardware, se implementan los servicios/API del sistema que la
  app invoca y se traducen a la plataforma anfitriona (enfoque de touchHLE).
- **LLE** (*Low-Level Emulation*): emulación de bajo nivel; se reproduce CPU y
  dispositivos y se ejecuta encima un sistema operativo real. Es el enfoque
  que **no** seguimos.
- **Mach-O**: formato de fichero ejecutable y de librería usado por macOS e
  iOS (equivalente funcional a ELF/PE).
- **dyld**: el enlazador dinámico (*dynamic linker*) de Apple; localiza y carga
  las librerías compartidas que un binario Mach-O necesita al arrancar.
- **IPA**: paquete de aplicación iOS (*iOS App Archive*), esencialmente un
  ZIP con `Payload/*.app`; los provenientes de App Store incluyen binarios
  cifrados con DRM.
- **WASM** (*WebAssembly*): formato de bytecode portátil; destino de la
  compilación desde Go, ejecutable en navegador o en tiempo de ejecución WASI.

## Decisiones: confirmadas y abiertas

El registro completo vive en [`docs/DECISIONES.md`](docs/DECISIONES.md).
Confirmadas por el usuario el 2026-11-27 (**6 CONFIRMADA / 0 ABIERTA**):

- **D1** — 32 bits primero (ARMv7 / A32+Thumb); AArch64 diferido como meta
  posterior.
- **D2** — navegador `js/wasm` como objetivo primario; `wasip1` para CI y tests.
- **D3** — apps.demo propias primero; IPA reales diferidas.
- **D4** — diseño visible con launcher + debugger.
- **D5** — intérprete para V1 y V3; recompilación a WASM solo si un benchmark
  la justifica.
- **D6** — un solo hilo cooperativo; `SharedArrayBuffer` y workers diferidos.

No queda ninguna decisión **ABIERTA** (**0 ABIERTA**). La recompilación a WASM
y los hilos son fases posteriores que deben justificarse con evidencia, no
decisiones pendientes.

Estado de ejecución: Fase 0 cerrada (Go 1.27.4 instalado vía `dnf`; ambos
targets verificados con `go tool dist list`); Fase 2 **CERRADA** sin condición
tras el `APROBAR` de [`docs/AUDITORIA-CODIGO-R2.md`](docs/AUDITORIA-CODIGO-R2.md);
y Fase 3 **CERRADA con evidencia**: el motor ARMv7 se ejecuta en `js/wasm`,
ocho demos propias corren de verdad y el debugger muestra su estado real.
`make verificar-todo` pasa con cero errores. El detalle está en
[`docs/ESTADO.md`](docs/ESTADO.md) y [`docs/FASE3-FUNCIONAL.md`](docs/FASE3-FUNCIONAL.md).

## Índice documental

Ver [`docs/INDICE.md`](docs/INDICE.md) y el estado ejecutivo en
[`docs/ESTADO.md`](docs/ESTADO.md).
