# IDEAS EXTERNAS PARA UN EMULADOR DE IPHONE EN GO → WASM

Resumen. Este documento amplía el catálogo de ideas con aproximaciones ya investigadas
(touchHLE, arm64js, unicorn-wasm, vphone-cli, Darling) y añade Corellium, Cider, QEMU
user-mode, Unicorn, iSH, Wine, el simulador de Xcode, Qiling y Rosetta 2. No contiene
código, no reimplementa proyectos ajenos y no propone arrancar un kernel ni restaurar
firmware. Cada idea lleva etiqueta de hito: `HITO-32` para la fase ARMv7 con apps.demo
propias, o `DIFERIDO` para AArch64 o IPA.

## 0. Encuadre y decisiones confirmadas

Pregunta en una frase. Qué ideas de diseño de otros sistemas de emulación o
compatibilidad son transferibles a un HLE de iPhone en Go compilado a WASM.

Alcance. Solo conceptos, arquitectura y lecciones. Sin clonar repositorios, sin leer
ficheros de código fuente de terceros y sin abrir páginas de código. Se usaron páginas
de descripción general, documentación oficial y artículos conceptuales.

Criterio de bien respondida. Toda fila de la tabla responde qué problema resuelve, qué
idea se toma y qué no aplica a WASM. Toda idea aprovechable dice en qué hito entra.
Toda decisión de alcance que dependa del usuario lleva la marca `ABIERTA`.

Decisiones del usuario que gobiernan este documento.

- D1. 32-bit primero, ARMv7. AArch64 después. Toda idea AArch64 queda como `DIFERIDO`.
- D2. Navegador `js/wasm` es el objetivo primario. `wasip1` existe para CI y pruebas.
- D3. Primero apps.demo propias. El soporte de IPA llega después.
- D4. Se construyen launcher y debugger. Las ideas de instrumentación encajan aquí.

Consecuencia de fondo. El diseño es HLE sin arranque de kernel. Todo lo que exige
hypervisor, firmware, boot chain, restore DFU o sistema guest se descarta, no se agenda.

## 1. Nota metodológica y herramientas

No se ejecutó `search_research.py --fuzzy` ni se consultó `INDICE.md` porque no existían
en el momento de la investigación. Comandos literales ejecutados y salidas literales,
con fecha para evitar ambigüedad.

- `find /home/rocky -maxdepth 5 -iname 'INDICE.md' -o -iname 'search_research.py' 2>/dev/null`
  Salida a 2026-11-27 01:20, antes de crear el índice del proyecto: `(no output)`.
  Repetido el 2026-11-27 tras la creación de `docs/INDICE.md`, salida literal:
  `/home/rocky/Develop/Emular/IOS/docs/INDICE.md`.
- Acotado al corpus de investigación previa, `find /home/rocky/Develop/Research -maxdepth 5 -iname 'INDICE.md' -o -iname 'search_research.py' 2>/dev/null`
  Salida verificada el 2026-11-27: `(no output)`. La búsqueda ampliada
  `find /home/rocky -iname 'INDICE*.md' -o -iname '*search_research*' 2>/dev/null` dio `(no output)` en ese mismo momento.
- `firecrawl --status` dio `/usr/bin/bash: line 1: firecrawl: command not found`, exit 127.
- `command -v npx node python3 curl` dio `/usr/bin/python3` y `/usr/bin/curl`. Sin `npx` ni `node`, no hay sustituto local de la CLI.
- `command -v pdftotext` dio `(no output)`, exit 1. No se pudieron leer los PDF de Cider.

Fallback usado. `websearch` y `webfetch`. Se evitó abrir páginas con fragmentos de
código fuente. Las citas se limitan a resúmenes, documentación de producto y textos
conceptuales. Esto reduce la confianza en los detalles internos de los proyectos
cerrados o comerciales, y así se marca.

## 2. Tabla comparativa

| Aproximación | Problema que resuelve | Idea arquitectónica transferible | Encaje con D1-D4 | Qué NO aplica a WASM ni a este diseño |
| --- | --- | --- | --- | --- |
| Corellium | Ejecutar iOS real en ARM nativo para seguridad | Separa modelo de dispositivo, periféricos y capa de observación. Snapshot y clon de estado | `HITO-32` solo la idea de observar y clonar estado lógico | Type-1 hypervisor, servidores ARM, GPU pass-through. Nada de esto cabe en el navegador |
| Cider | Ejecutar binarios iOS sin modificar sobre otro SO | Personas por hilo para simular la ABI foránea y cargador Mach-O en el núcleo | `DIFERIDO`: la noción de ABI por proceso y el cargador Mach-O llegan con IPA | El componente dentro del kernel. Aquí no hay kernel propio ni privilegios |
| QEMU user-mode | Ejecutar procesos de otra arquitectura sobre el mismo SO | Tabla explícita de traducción de llamadas, endianidad y tamaños, y hilos huésped a hilos host | `HITO-32`: tabla de servicios HLE auditables y trazables | `clone`, señales POSIX reales y syscalls del host. WASM no ofrece procesos ni señales |
| Unicorn | Emular CPU con instrumentación fina | Hooks por instrucción, bloque, memoria, excepción y syscall como interfaz de observación | `HITO-32` para el debugger D4, con bloques ARMv7 | JIT nativo y enlaces C. GPLv2. No se adopta el motor, solo el contrato de hooks |
| iSH | Shell Linux dentro de una app iOS | Dos capas separadas: kernel emulado e intérprete de CPU. Traducir necesidades a servicios del SO real | `HITO-32`: separar ABI de CPU y elegir 32-bit por simplicidad | JIT nativo, procesos continuos y ejecución de código nativo nuevo. En WASM el JIT lo hace el motor |
| Wine | Ejecutar APIs de Windows sobre POSIX | Reimplementar la interfaz de software, no la máquina. Capa de compatibilidad por API | `HITO-32`: HLE es exactamente una capa de APIs, no un SO | No hay Win32 ni POSIX que reimplementar dentro del navegador |
| Darling | Ejecutar software macOS sobre Linux | Cargador Mach-O, dyld y entorno Darwin. UIKit es el gran trabajo pendiente | `HITO-32`: definir una superficie UI mínima propia para las demo. `DIFERIDO`: UIKit real | Reimplementar Mach, launchd y Cocoa. GPLv3 y escala desproporcionada |
| vphone-cli y vphone-linux | Arrancar iOS real como VM | Automatizar un pipeline completo de firmware y arranque. GPU y entrada por protocolo | Solo la idea de protocolo de display y entrada, muy indirecta | Firmware, SHSH, DFU, PCC, QEMU TCG y arm64e. Queda fuera por D3 y por HLE |
| Simulador de Xcode | Probar apps con frameworks de iOS de forma nativa en macOS | Separar claramente "frameworks nativos" de "máquina emulada" | `HITO-32`: mensajería de producto honesta, sin prometer iOS real | No es emulación. No reemplaza al debugger de una CPU emulada |
| Qiling | Emular CPU con contexto de SO y formato de fichero | Sobre la CPU, añadir capa de OS, loader y hooks de syscall e IO | `HITO-32`: arquitectura en capas. `DIFERIDO`: soporte de Mach-O completo | GPLv2. Emula kernels y drivers. Aquí solo hay servicios HLE de userspace |
| Rosetta 2 | Correr x86_64 en ARM con buen rendimiento | Traducir una vez y cachear el artefacto, con opción JIT para lo que aparece en caliente | `HITO-32`: cachear bloques ARMv7 ya descendidos a WASM | Firma con Secure Enclave, kernel y Mach-O reales. No es portable al navegador |
| WebAssembly y WASI | Ejecutar módulos aislados en navegador o CLI | Sandbox por diseño, control de flujo estructurado, memoria lineal acotada | `HITO-32` en `js/wasm`. `wasip1` para CI D2 | No hay JIT propio, ni permisos nativos, ni syscalls POSIX completos |

## 3. Ideas aprovechables

A1. Separar CPU, ABI y servicios. `HITO-32`. iSH describe dos capas de emulación
distintas, una de kernel y otra de intérprete de CPU. Qiling y Darling repiten la idea
de CPU más OS más loader. Aquí la capa de servicios será HLE de userspace y la capa de
CPU ejecutará ARMv7 de 32-bit. El límite es que no debe aparecer una capa de kernel
arrancable.

A2. Tabla de servicios auditable. `HITO-32`. La documentación de QEMU user-mode
describe un traductor genérico que ajusta endianidad y tamaño de parámetros antes de
llamar al servicio equivalente del host. Idea: una tabla de servicios HLE con nombre,
entradas, salidas y estado, visible desde el debugger D4. El límite es que los
servicios son propios, no syscalls de Linux ni de XNU.

A3. ABI por proceso, no por máquina. `DIFERIDO a IPA`. Cider usa personas por hilo
gestionadas por el kernel para imitar la ABI de un sistema foráneo y ejecutar binarios
sin modificar. La idea transferible es etiquetar cada app.demo con un perfil de ABI
y enrutar sus llamadas a ese perfil. Sin kernel, eso es una decisión del launcher D4.

A4. Instrumentación como producto. `HITO-32`. Unicorn y Qiling exponen hooks por
instrucción, bloque básico, acceso a memoria, excepción, syscall e IO. El debugger D4
puede ofrecer puntos de parada, trazas y lectura de registros con ese mismo vocabulario.
No se toma el motor de Unicorn ni su licencia, solo la interfaz conceptual.

A5. Estado observable y clonable. `HITO-32`. Corellium ofrece pausa, snapshot y clon
como herramienta de análisis. Translúcido a HLE: guardar y restaurar el estado lógico
de la app.demo, su memoria y sus registros. Se descarta cualquier snapshot de VM o de
hypervisor.

A6. Cachear la traducción en lugar de confiar en JIT nativo. `HITO-32`. Rosetta 2
describe una ruta AOT que escribe un artefacto traducido y otra JIT que traduce páginas
durante la ejecución. En el navegador el JIT lo hace el motor de WASM, así que la lección
aplicable es descender ARMv7 a bloques de WASM una vez y reutilizarlos. La firma y el
Secure Enclave de Rosetta no tienen equivalente ni sentido aquí.

A7. Elegir 32-bit por simplicidad. `HITO-32`. iSH eligió x86 de 32-bit para equilibrar
facilidad de implementación y compatibilidad. La decisión D1 va en el mismo sentido con
ARMv7. AArch64 queda `DIFERIDO` y no debe condicionar las estructuras de datos del
primer hito.

A8. Cargador y arranque de app, no de sistema. `DIFERIDO a IPA`. Cider y Darling
coinciden en un cargador Mach-O y en resolver bibliotecas dinámicas. Cuando D3 permita
IPA, esa es la pieza conceptual a estudiar. Entretanto las demo se registran como
manifiestos propios. No se adoptan dyld real ni launchd.

A9. La UI es el trabajo caro. `HITO-32`. Darling afirma que implementar UIKit es un
desafío importante para ejecutar apps de iOS en ARM. Consecuencia para D3: las apps.demo
deben usar una superficie de UI propia y mínima, definida por el proyecto. UIKit real
queda `DIFERIDO`.

A10. No confundir simulación con emulación. `HITO-32`. InfoQ describe el simulador de
Xcode como frameworks de iOS ejecutados de forma nativa en macOS, con SDK distinto y
limitaciones de cámara, Bluetooth, Metal, App Store e iCloud. El launcher y la
documentación deben decir que aquí se emula una CPU y se emulan servicios, no que se
ejecuta iOS real.

A11. Display y entrada como protocolo. `HITO-32`. Corellium comprime el display y usa
una implementación WebRTC propia. vphone ofrece VNC y SSH sobre la VM. La idea es
definir un protocolo simple de framebuffer y eventos entre la app.demo y el launcher,
implementado con canvas y eventos del navegador, sin vídeo ni streaming.

A12. Trazabilidad para CI. `HITO-32`. QEMU ofrece `QEMU_STRACE` como forma de ver
llamadas y argumentos. Traducido a D2: modo de traza determinista en `wasip1` que
registre servicios HLE, bloques ejecutados y errores, con semillas fijas y pasos
limitados. No se exporta strace ni ptrace.

A13. Sandbox como restricción de diseño. `HITO-32`. La documentación de WebAssembly
describe aislamiento, CFI implícito, pila de llamadas protegida y memoria lineal
acotada. Eso convierte las ideas de iSH sobre permisos de JIT en un no-problema: el
navegador ya provee el aislamiento. La consecuencia es diseñar la API del emulador como
un contrato estrecho de imports.

A14. Observación sin privilegios. `HITO-32`. OWASP recoge que Corellium afirma que sus
dispositivos virtuales son ARM nativos y ejecutan código de producción sin
modificaciones. Eso depende de un hypervisor. La versión HLE es más humilde: observar
solo lo que la app.demo pide a través de la capa de servicios. No se promete
introspección de kernel.

## 4. Ideas descartadas y por qué

D-1. Arrancar un kernel de iOS. Contradice el HLE sin arranque de kernel. Es lo que
hacen vphone-cli, vphone-linux y Corellium, con Virtualization.framework, PCC o QEMU.

D-2. Restaurar firmware, parchear boot chain o gestionar SHSH. Es el pipeline de
vphone y no aporta nada a apps.demo propias bajo D3.

D-3. Hypervisor de tipo 1, servidores ARM y pass-through de GPU. Es el núcleo de
Corellium. No existe hypervisor dentro de WASM.

D-4. JIT nativo con entitlement. iSH explica que Apple denegó el acceso a su API de JIT
para apps no navegador. En el navegador el problema es distinto: el motor ya compila
WASM, así que no se persigue una ruta de código nativo propio.

D-5. Reimplementar un SO completo. Wine, Darling y Qiling reimplementan interfaces de
sistema extensas. El alcance HLE y D3 no lo justifican. Darling además es GPLv3 y
Qiling GPLv2, licencias incompatibles con copiar diseño detallado.

D-6. Traducir y ejecutar IPA desde el primer día. D3 dice demo primero. Mach-O, dyld y
UIKit real son `DIFERIDO`.

D-7. Empezar por AArch64. D1 dice ARMv7 primero. Rosetta 2 y arm64js son útiles como
lectura, pero no como primer hito.

D-8. Prometer paridad con hardware real. La comparación de Corellium y el artículo de
InfoQ muestran que incluso un simulador oficial y una VM real difieren. HLE debe
declarar explícitamente su superficie soportada.

## 5. Decisiones ABIERTA

- `ABIERTA`. Formato del manifiesto de app.demo. No especificado por D1-D4.
- `ABIERTA`. Alcance exacto de la superficie UI propia de A9, incluido qué widgets se soportan en el primer hito.
- `ABIERTA`. Profundidad del debugger D4 en la primera entrega, por ejemplo registros y memoria frente a traza de servicios.
- `ABIERTA`. Estrategia de caché de bloques de A6 y cuándo invalidarla.
- `ABIERTA`. Momento exacto de activación de `wasip1` en CI dentro del flujo D2.
- `ABIERTA`. Política de licencias para cualquier idea que se quiera tomar prestada de proyectos GPL. Solo se toman ideas generales, nunca código.

## 6. Contradicciones detectadas

C-1. El encargo describe Cider como emulación de macOS en ARM Windows. Las fuentes
encontradas no respaldan esa descripción. El paper ASPLOS 2014 es Cider ejecutando apps
de iOS sobre Android. Existen además un cliente de Apple Music llamado Cider y un
proveedor de VMs macOS llamado CiderStack sobre Macs Apple Silicon. Pesa más el paper
académico citado por ACM y por la Universidad de Columbia. La descripción del encargo
se trata como error de etiqueta y no se usa como fuente.

C-2. Wine se autodenomina "no es un emulador". Un invitado de SE Radio describió a
Wine como un emulador que reimplementa toda la API Win32. Pesa más la documentación
oficial de WineHQ y el handbook de FreeBSD. Para este documento Wine es una capa de
compatibilidad de API, no una emulación de máquina.

C-3. iSH reporta mejoras de 2 a 5 veces con generación de código simple y también dice
que en algunos casos la mejora es de un orden de magnitud. No son cifras contradictorias
si se refieren a cargas distintas, pero el propio artículo advierte que no puede dar
números exactos. Se cita la cifra conservadora y se marca la otra como afirmación del
proyecto.

C-4. Corellium afirma que sus dispositivos son ARM nativos y ejecutan código de
producción sin modificar. Es un reclamo de marketing recogido por OWASP, no una
verificación independiente. No se usa para estimar rendimiento del emulador propuesto.

C-5. Darling se anuncia como rápido y sin emulación de hardware, pero su propia web
admite soporte GUI básico y experimental. Para A9 eso refuerza la decisión de empezar
con UI propia en lugar de UIKit completo.

## 7. Fuentes verificadas

F1. iSH, página principal, `https://ish.app/`. Dice que es un proyecto para ejecutar un
shell Linux localmente en iOS usando un emulador x86 en modo usuario.

F2. iSH, blog `iSH, JIT, and EU`, `https://ish.app/blog/ish-jit-and-eu`. Describe las dos
capas, la traducción de procesos Linux a grupos de hilos iOS, el intérprete Asbestos,
la penalización de 5 a 100 veces y las ganancias de 2 a 5 veces con generación simple.
Afirma que Apple denegó la solicitud de interoperabilidad para JIT.

F3. QEMU, documentación de user mode, `https://www.qemu.org/docs/master/user/main.html`.
Documenta traducción de syscalls con ajuste de endianidad y tamaño, manejo de señales
POSIX, hilos reales por hilo emulado y la variable de traza `QEMU_STRACE`. Documentación
oficial, versión 11.1.92.

F4. Unicorn, `https://www.unicorn-engine.org/`. Declara API multiarquitectura, JIT,
instrumentación fina y licencia GPLv2. Página oficial del proyecto.

F5. Qiling, `https://docs.qiling.io`. Declara carga de PE, MachO y ELF, hooks de
instrucción, bloque, memoria, excepción, syscall e IO, y licencia GPLv2. Documentación
oficial.

F6. Darling, `https://www.darlinghq.org/`. Declara capa de traducción sin emulador de
hardware, entorno Darwin con Mach, dyld y launchd, soporte GUI experimental y que
UIKit es un desafío para ejecutar apps iOS en ARM. Página oficial.

F7. WineHQ, `https://winehq.org/about`. Define Wine como capa de compatibilidad, no como
emulador. El intento de lectura devolvió 403, pero el resumen de búsqueda coincide con
el handbook de FreeBSD en `https://docs.freebsd.org/en/books/handbook/wine/`.

F8. Corellium, `https://www.corellium.com/compare/ios-simulator`, líneas 1525, 1573,
1621 y 1645 del volcado local. Afirma hypervisor ARM tipo 1, control de firmware y
syscalls, snapshot y clon, compresión H.264 y H.265, y ejecución de código de
producción sin modificaciones. Es material comercial.

F9. OWASP MASTG, `https://mas.owasp.org/MASTG/knowledge/ios/MASVS-RESILIENCE/MASTG-KNOW-0135`.
Recoge la afirmación de Corellium sobre dispositivos ARM nativos y código sin modificar.

F10. InfoQ, `https://infoq.com/news/2026/09/ios-27-virtualization`, líneas 1220 a 1242 del
volcado local. Describe vphone-cli sobre Virtualization.framework y PCC, el pipeline de
firmware y DFU, SSH y VNC, las limitaciones del simulador de Xcode y la advertencia de
que Apple no soporta oficialmente ese uso de su firmware.

F11. ASPLOS 2014 Cider, entrada ACM `https://dl.acm.org/doi/10.1145/2541940.2541972` y
resumen en `https://cs.columbia.edu/~nieh/pubs/asplos2014_cider.pdf`. Habla de personas
por hilo gestionadas por el kernel para imitar una ABI foránea, cargador Mach-O en el
núcleo y bibliotecas dinámicas. ACM devolvió 403 y el PDF no se pudo convertir, por lo
que la confianza en los detalles internos es media.

F12. Apple, `https://support.apple.com/guide/security/rosetta-2-on-a-mac-with-apple-silicon-secebb113be1/web`,
línea 2435 del volcado local. Documenta las rutas JIT y AOT y la firma suplementaria del
artefacto traducido. Fuente oficial.

F13. WebAssembly, `https://webassembly.org/docs/security/`. Documenta sandbox, CFI
implícito, pila protegida, memoria lineal acotada y imports declarados en carga. Fuente
oficial.

## 8. Opiniones e inferencias

O1. La idea más valiosa no es un motor de CPU sino la separación en capas de iSH y
Qiling. Base: F1, F3 y F5. Permite crecer de ARMv7 a AArch64 sin rehacer los servicios.

O2. Un debugger D4 con vocabulario de hooks es más alcanzable que un debugger de sistema.
Base: F4 y F5, contrastadas con la advertencia de F10 sobre kernel debugging en VMs.

O3. Empezar con UI propia reducirá el riesgo del hito más incierto. Base: F6 admite que
UIKit es el gran trabajo pendiente y F10 enumera lagunas del simulador oficial.

O4. La ausencia de JIT propio no es una desventaja tan grande como parece. Base: F2
cuantifica la penalización de un intérprete sin JIT, mientras F13 muestra que el motor
de WASM ya ejecuta código compilado. Inferencia, no dato medido en este proyecto.

O5. El catálogo de ideas externas no justifica cambiar D1 ni D3. Ninguna fuente aporta
un atajo para HLE de UIKit en 32-bit sin kernel. Solo A6 y A12 parecen de bajo coste y
alto retorno para el primer hito.

## 9. Incertidumbre y siguiente paso

Incertidumbre principal. No se pudo leer el texto completo del paper de Cider ni verificar
los detalles internos de Corellium por ser producto comercial. Las ideas A3 y A8 se
apoyan en resúmenes y tienen confianza media. Tampoco hay evidencia local de rendimiento
de ARMv7 dentro de WASM, así que A6 es una hipótesis de diseño, no una medición.

Siguiente paso concreto. Convertir A2 y A4 en una especificación de servicios y eventos
del debugger para las apps.demo ARMv7, con traza `wasip1` para CI. Antes de escribir
código, resolver las marcas `ABIERTA` de la sección 5 con el usuario.
