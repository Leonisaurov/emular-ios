# Superficie de frameworks de iOS para un primer hito en Go/WASM

> Resumen: este documento reúne **ideas, no código**, sobre qué superficie de los frameworks de iOS hay que reimplementar para un primer hito útil y cómo mapearla a capacidades del navegador desde Go compilado a WASM. La tesis central es de reparto: la **semántica** (identidad de objetos, referencias, ciclo de vida, formatos de datos, despacho de métodos) vive en Go; los **efectos** (píxeles, sonido, toques, reloj, almacenamiento) se delegan al navegador. La propuesta prioriza Foundation como esqueleto, un UIKit mínimo capaz de arrancar y recibir toques, WebGL como sustituto de OpenGL ES, WebAudio como sustituto de OpenAL y un arranque `main`/`AppDelegate` simulado. Todo lo demás se degrada mediante stubs declarados y auditables. Las decisiones estructurales están **CONFIRMADAS**: apps de demo propias primero, 32 bits (ARMv7) primero, navegador js/wasm primario con wasip1 para tests, intérprete para V1 y V3 con recompilación a WASM condicionada a benchmark (D5) y un solo hilo cooperativo sin SAB ni workers (D6); IPA reales, AArch64/meta y demás plataformas quedan como fase posterior.

Este texto no contiene fragmentos de programa: solo tablas de superficie API, prioridades, criterios de diseño y mapeo conceptual. No se ha clonado ni leído código fuente externo; las referencias son documentación conceptual de MDN y lo ya investigado por la sesión padre (touchHLE, arm64js, Go/WASM). Las decisiones D3, D1, D2, D5 y D6 fueron confirmadas por el usuario el 2026-11-27; no se han investigado de nuevo.

## 1. Límites del estudio

| Entra en V1 (demo propia, 32 bits) | Queda para fase posterior |
|---|---|
| Foundation: objetos, cadenas, colecciones, plists, bundle de recursos | Preferencias persistentes, localización completa |
| UIKit: arranque, ventana, vista, controlador, toques, ciclo de vida | Gestos, navegación, tablas, scroll, storyboards, Auto Layout |
| Render: OpenGL ES 2.0 / alternativa 2D con Canvas | OpenGL ES 1.x de función fija, CoreGraphics, Metal |
| Audio: OpenAL simple / alternativa WebAudio | OpenAL posicional completo, AudioToolbox, AVAudioEngine |
| Puntos de entrada: `main`, arranque tipo `UIApplicationMain` conceptual, `AppDelegate`, `Info.plist` | Firma, empaquetado, notarización y tabla de símbolos de IPA reales |
| Servicios periféricos como stubs declarados | Cámara, micro, GPS, redes, Bluetooth, sensores reales |

Criterio de utilidad del primer hito: una demo propia debe poder mostrar una escena 2D, reaccionar a un toque, emitir un sonido y sobrevivir a un cambio de primer plano/fondo sin falsos éxitos silenciosos. La fase posterior se activa cuando aparezca una IPA real o cuando se requieran punteros de 64 bits.

## 2. Decisiones CONFIRMadas y fase posterior

| Decisión | Estado | Decisión tomada | Fase posterior |
|---|---|---|---|
| Apps de demo propias vs IPA reales | **CONFIRMADA (D3, 2026-11-27)** | Demo propia primero: se controlan los símbolos importados y se elige el conjunto mínimo sin perseguir nombres exactos. | IPA reales después: exigirán selectors y clases exactos, más frameworks y lectura de la tabla de símbolos importados. |
| 32 vs 64 bits | **CONFIRMADA (D1, 2026-11-27)** | ARMv7 de 32 bits primero: ancho de puntero 32, sin memory64; encaja con la memoria lineal habitual de WASM. | AArch64/meta después: punteros anchos, alineación, convención de llamada y `memory64` (no universal). |
| Destino de ejecución (D2) | **CONFIRMADA (D2, 2026-11-27)** | Navegador `js/wasm` como objetivo primario; `wasip1` para pruebas | Otras plataformas y cachés de traducción, solo si se miden |
| Estrategia de ejecución (D5) | **CONFIRMADA (D5, 2026-11-27)** | Intérprete para V1 y V3; la recompilación a WASM es fase posterior condicionada a un benchmark, no decisión pendiente | Recompilación a WASM solo si un benchmark la justifica |
| Concurrencia (D6) | **CONFIRMADA (D6, 2026-11-27)** | Un solo hilo cooperativo; sin `SharedArrayBuffer` ni workers y sin COOP/COEP en V1/V3 | Hilos/workers solo en fase posterior condicionada a benchmark |

Con estas decisiones cerradas, la tabla §4 se recorta al conjunto mínimo de una demo propia de 32 bits. Lo que solo existe por exigencia de una IPA o de punteros de 64 bits se etiqueta como "fase posterior" y **no** cuenta como V1.

## 3. Principios de reparto Go ↔ navegador

| Principio | Go (WASM) | Navegador |
|---|---|---|
| Identidad y ciclo de vida de objetos | Dueño de la tabla de objetos, contadores de referencia, clases y selectors | No participa; solo recibe handles opacos |
| Interpretación de bytecode / semántica de llamadas | Registros, pila, despacho de mensajes, conversiones de tipos | No participa; no hay JIT en WASM puro |
| Datos en memoria lineal | Direcciones y layouts de 32 bits de cadenas/colecciones; serialización de plists | Copia explícita o vista temporal de buffers; nunca conserva punteros |
| Píxeles | Calcula listas de comandos y parámetros de dibujo | Canvas/WebGL ejecuta el dibujo real |
| Sonido | Decide qué buffer se reproduce, ganancia y posición | WebAudio construye el grafo y agenda muestras |
| Entrada | Traduce eventos a estructuras de la app | Captura puntero/teclado/orientación del dispositivo |
| Tiempo | Mantiene reloj lógico y temporizadores de la app | `requestAnimationFrame` y reloj de audio marcan el ritmo |
| Persistencia | Define qué significa "guardar" en la demo | Almacenamiento del navegador como respaldo simulado |

Regla práctica: si una operación necesita conocer la semántica de un objeto de iOS, va en Go; si necesita un dispositivo físico (GPU, altavoz, pantalla táctil), va en el navegador. El puente debe ser estrecho y aburrido: importaciones agrupadas por dominio, sin lógica de negocio dentro del host.

## 4. Superficie API priorizada para la demo de 32 bits

P0 = imprescindible en V1; P1 = deseable en V1 si la demo lo ejercita; "fase posterior" = se activa con IPA real o 64 bits.

| Framework / área | Superficie conceptual (símbolos representativos) | Prioridad (demo 32) | Por qué | Destino | Fase / riesgo si se omite |
|---|---|---|---|---|---|
| Arranque | `main`, arranque tipo `UIApplicationMain`, `AppDelegate`, `Info.plist` | P0 | Sin arranque no hay demo que ejecutar | Go modelo + host que provee canvas | V1: nada que ejecutar |
| Ciclo de vida de app | didFinishLaunching, willResignActive, didEnterBackground, didBecomeActive, willTerminate | P0 | El navegador cambia de foco y pestaña | Go decide, host notifica | V1: pérdida de estado, audio colgado |
| Foundation · objeto raíz | identidad, igualdad, descripción, retener/soltar, auto-liberation | P0 | Todo lo demás hereda de ahí | Go | V1: use-after-free o fugas silenciosas |
| Foundation · cadenas | cadenas inmutables/mutables, UTF-16, comparación, concatenación, formato, rutas | P0 | Casi toda llamada de UI lleva texto | Go (encoding), host solo para mostrar | V1: selectors y plists ilegibles |
| Foundation · colecciones | array, diccionario, conjunto, número, datos, nulo, valor | P0 | Formato de entrada/salida entre capas | Go | V1: no se puede pasar nada |
| Foundation · plists | lectura XML y binario mínimo, fechas y datos embebidos | P0 | `Info.plist` y configuración de la demo | Go | V1: no se puede arrancar |
| Foundation · bundle/recursos | localización simple de recursos del bundle | P0 (sube desde P1) | Sprite y sonido tienen que venir de algún sitio | Go índice + host fetch | V1: assets inexistentes; localización avanzada en fase posterior |
| Foundation · temporizadores/notificaciones | temporizadores, centro de notificaciones, fecha | P1 | Animación y eventos de la demo | Go reloj lógico + host | V1 parcial: animaciones congeladas |
| Foundation · preferencias | valores por defecto del usuario | fase posterior | La demo no necesita persistencia real | Go interfaz + host almacenamiento | Solo con IPA real |
| UIKit · aplicación/ventana | aplicación, ventana, pantalla, orientación fija | P0 | Raíz del árbol visual | Go jerarquía + host canvas | V1: nada visible |
| UIKit · UIView | frame/bounds/center, jerarquía, ocultación, colores, transformada simple | P0 | Unidad de dibujo y de hit-testing | Go geometría + host dibujo | V1: pantalla vacía |
| UIKit · UIViewController | carga de vista, aparición/desaparición, aviso de memoria, rotación | P0 | Dueño del ciclo de vida de la pantalla | Go | V1: la demo no reacciona al foco |
| UIKit · eventos táctiles | eventos, toques, fases inicio/movimiento/fin/cancelación, multitouch | P0 | Única interacción garantizada en móvil | Host captura → Go despacha | V1: demo no jugable |
| UIKit · controles simples | botón, etiqueta, imagen, control genérico | P1 | Solo si la demo tiene menú o pulsaciones | Go estado + host texto/imagen | V1: solo toques crudos |
| UIKit · gestos | recognizers de toque/pellizco/long press | fase posterior | Los juegos suelen hacer sus propios gestos | Go con ayuda del host | Solo con IPA real |
| UIKit · navegación/scroll/tablas | navigation controller, tab bar, scroll view, table view | fase posterior | Muy costoso y ajeno a una demo mínima | Go + host | Solo con IPA real |
| Render · OpenGL ES 2.0 | contexto, shaders, programas, buffers, texturas, framebuffers, estado, draw | P0 | API gráfica de la demo | Adaptador Go → WebGL | V1: sin escena 2D/3D |
| Render · OpenGL ES 1.x | pipeline de función fija, matrices, texturas | fase posterior | Títulos clásicos llegan con IPA reales | Adaptador Go → WebGL con shaders compatibles | No cuenta como V1 |
| Render · alternativa 2D | Canvas 2D como vía corta para sprites/texto | P1 | Útil para demo antes que fidelity GL | Host puro | V1: se pierde compatibilidad GL |
| Render · CoreGraphics | contextos 2D, rutas, imágenes, fuentes | fase posterior | Solo si una IPA dibuja con Quartz | Adaptador a Canvas 2D | No cuenta como V1 |
| Audio · OpenAL simple | dispositivo, contexto, listener, buffer, fuente, ganancia | P0/P1 | Efectos y música en la demo | Adaptador Go → WebAudio | V1: juego mudo |
| Audio · OpenAL posicional | fuentes 3D, atenuación, streams | fase posterior | Complejidad innecesaria en la demo | WebAudio panner | No cuenta como V1 |
| Audio · alternativa simple | un buffer reproduce una vez / en bucle | P0 | Mínimo para oír algo | WebAudio `AudioBufferSourceNode` | V1: sin sonido |
| Servicios · dispositivo | batería, orientación, modelo, idioma | stub en V1 / fase posterior real | La demo usa valores plausibles | Stub Go | V1: dato inventado si no se declara |
| Servicios · cámara/micro/GPS/red | permisos y datos reales | fase posterior | Fuera de una demo propia | Stub o denegación explícita | Funciones ausentes y visibles en el registro |

Recorte explícito de V1: OpenGL ES 1.x, gestos, navegación/tablas/scroll, CoreGraphics, preferencias, OpenAL posicional y servicios reales pasan a fase posterior. Ningún elemento de V1 depende de punteros de 64 bits ni de símbolos exactos de una IPA.

Nota de evidencia: MDN describe WebGL como una API "estrechamente conforme" con OpenGL ES 2.0 y WebGL 2 con OpenGL ES 3.0; WebAudio se organiza como un grafo de nodos con modelo source-listener. Eso justifica el mapeo de las dos columnas de render y audio (ver §9).

## 5. Conjunto mínimo V1 para una demo propia de 32 bits

Lista ordenada por dependencia; cada línea es una capacidad, no una instrucción de implementación.

1. Arranque: la host crea un lienzo y notifica al módulo Go que la app comienza.
2. `Info.plist` mínimo leído como plist: nombre de la app, orientación fija y recurso inicial.
3. Tabla de objetos con identidad, retención y liberación; sin ella todo lo demás es frágil.
4. Cadena + array + diccionario + número + datos: suficiente para configuración y selectors.
5. Selectors y nombres de clase como cadenas internacionales, con registro y lookup.
6. Aplicación, ventana y pantalla con dimensiones lógicas del lienzo y orientación fija.
7. Un `UIViewController` con transiciones de aparición y desaparición.
8. Un `UIView` con jerarquía, geometría y transformada elemental.
9. Hit-testing y fase de toque: inicio, movimiento, fin y cancelación traducidos al evento de la app.
10. Un adaptador de render para un quad texturizado: compilar programa, subir textura, dibujar.
11. Una textura de ejemplo cargada desde el bundle simulado.
12. Un adaptador de audio: cargar un buffer, crear fuente, reproducir una vez y en bucle.
13. Bucle de cuadros gobernado por el navegador, con lógica de app en Go.
14. Notificaciones de primer plano/fondo: pausa de reloj y de audio al ocultarse.
15. Registro de llamadas no soportadas con nombre y categoría, visible en la demo.

Todo el conjunto V1 asume direcciones y tamaños de 32 bits; no se modela `memory64`. Criterio de salida: la demo muestra una imagen en movimiento, responde al toque cambiando de estado, emite sonido tras interacción del usuario y no inventa valores para API que no existen; todo lo no implementado aparece en el registro.

## 6. Estrategia de "stub" para el resto

| Nivel | Comportamiento | Cuándo usarlo en V1 | Peligro |
|---|---|---|---|
| N0 · ausente | Se registra y se informa de "no soportado"; la llamada no inventa éxito | Símbolos críticos de lógica | Puede detener la demo; es honesto |
| N1 · no-op | Acepta la llamada y devuelve éxito | Configuración, estilos, setter sin efecto visible | Falsas sensaciones de compatibilidad |
| N2 · valor por defecto | Devuelve un valor plausible y estable | Consultas de dispositivo, versiones, idioma | La demo puede tomar una rama distinta |
| N3 · simulación | Reloj, toques o audio sintéticos controlados por el host | Entrada y tiempo | Deriva temporal frente a la app real |
| N4 · parcial | Implementa el subconjunto que una app concreta necesita | Solo en fase posterior, con IPA real | Coste de mantenimiento |

Reglas de gobierno de stubs: (a) todo stub queda catalogado con símbolo, nivel y motivo; (b) el modo estricto convierte N0/N1 en error visible durante el desarrollo; (c) un stub que afecte a decisiones de juego debe ser N0 o N4, nunca N2; (d) el registro se muestra en la propia demo para que la compatibilidad sea medible; (e) subir de nivel solo con una app que lo ejerza, no por completismo.

En V1 son N0/N1 los servicios de dispositivo, cámara, micro, GPS, red, GameKit, StoreKit, Core Data, UserNotifications y los inicializadores de frameworks enteros. En la fase posterior (IPA reales) esos mismos stubs suben a N4 siempre que la app los ejerza.

## 7. Reparto detallado por subsistema

| Subsistema | Trabaja en Go | Trabaja en el navegador | Interfaz entre ambos |
|---|---|---|---|
| Objetos y selectors | Tabla de clases, herencia, contadores, naming con punteros de 32 bits | Nada | Handles opacos + mensajes "retain/release/describe" |
| Cadenas y plists | Codificación, parsing, comparación, generación | Solo recibe texto ya resuelto | Buffers con longitud y codificación declaradas |
| Colecciones | Orden, claves, mutación, copia | Nada | Paso de elementos por valor o handle |
| Vista y controlador | Árbol, frame, flags de ciclo de vida, hit-test | Dibujo, fuentes, escala de píxeles, foco | Comandos de dibujo y eventos de puntero |
| Toques | Normalización a eventos/touches, multi-toque | `pointer`/`touch`, cancelación, pérdida de foco | Estructura de eventos con identificador de toque y fase |
| OpenGL ES 2.0 | Estado, texturas lógicas, traducción de constantes | Contexto WebGL, shaders, texturas reales, `webglcontextlost` | Llamadas a función con parámetros ya validados |
| OpenAL simple | Lista de fuentes, ganancia, colas | `AudioContext`, nodos fuente/ganancia, agenda | Creación/destrucción de nodos y envío de muestras PCM |
| Reloj y temporizadores | Reloj lógico de la app, disparo de callbacks | `requestAnimationFrame`, reloj de audio, visibilidad | "tick" entrante y "due" saliente |
| Archivos y recursos | Rutas lógicas, decisión de qué existe | Fetch y almacenamiento real | Bytes copiados explícitamente, nunca punteros vivos |

Justificación: WASM puro no hace JIT y la memoria es lineal, así que interpretar y gestionar referencias en Go reduce el riesgo de corrupción de memoria; el navegador ya tiene aceleración gráfica, audio de baja latencia y eventos de dispositivo, y replicarlos dentro de WASM sería duplicar trabajo sin ganancia.

## 8. Consideraciones de arquitectura conceptual

- **Puente:** un conjunto pequeño de importaciones por dominio (render, audio, entrada, reloj, recursos, registro), con handles en lugar de punteros compartidos.
- **Propiedad:** el navegador nunca guarda una dirección de memoria lineal más allá de la llamada; si necesita retener bytes, copia. Go conserva la autoridad sobre la vida de los objetos.
- **Anchura:** 32 bits en toda la V1; direcciones, cabeceras de objeto y longitudes de cadena se modelan con 32 bits. El salto a AArch64/meta es fase posterior y no se diseña ahora.
- **Hilos:** un único hilo cooperativo de app, decisión confirmada (D6, 2026-11-27): sin `SharedArrayBuffer` ni workers y sin COOP/COEP en V1/V3. El trabajo del navegador (audio, GPU) corre en sus propios hilos pero no comparte objetos de iOS; mover audio a worker queda como fase posterior condicionada a benchmark.
- **Sin JIT:** intérprete para V1 y V3 (D5 CONFIRMADA, 2026-11-27); la recompilación a WASM queda como fase posterior condicionada a un benchmark, no como decisión pendiente.
- **Fidelidad:** priorizar "la demo crea que la llamada ocurrió" sobre "emular perfectamente el framework"; con IPA reales (fase posterior) la fidelity se medirá con apps concretas, no con completitud teórica.
- **Observabilidad:** el registro de símbolos no soportados es parte del producto mínimo, no un extra de depuración.

## 9. Fuentes y evidencia

Comandos ejecutados literalmente y salida observada:

- `python3 /home/rocky/Develop/Research/search_research.py --fuzzy "iOS frameworks UIKit Foundation WASM"` → `python3: can't open file '/home/rocky/Develop/Research/search_research.py': [Errno 2] No such file or directory`, exit 2.
- `ls /home/rocky/Develop/Research` → sin salida, exit 0 (directorio vacío; no hay `INDICE.md` que consultar).
- `python3 /home/leonisauro/Develop/Research/search_research.py --fuzzy "iOS frameworks UIKit Foundation WASM"` → `python3: can't open file '/home/leonisauro/Develop/Research/search_research.py': [Errno 2] No such file or directory`, exit 2.

Por tanto no hubo cobertura previa consultable en disco; se reutilizan sin reinvestigar los hallazgos entregados por la sesión padre: touchHLE (Foundation/UIKit/OpenGL ES/OpenAL; UIKit el más incompleto; compatibilidad guiada por juegos), arm64js (render hacia el navegador; capa de sistema mínima suficiente), Go/WASM (DOM/Canvas/WebGL/WebAudio accesibles; sin JIT; memoria lineal). Las decisiones D3 (demo propia primero), D1 (ARMv7 de 32 bits primero), D2 (js/wasm primario, wasip1 para tests), D5 (intérprete para V1/V3; recompilación condicionada a benchmark) y D6 (un solo hilo cooperativo, sin SAB/workers) fueron confirmadas por el usuario el 2026-11-27, no deducidas de estas fuentes.

Referencias conceptuales (prosa, sin extractos de código):

- https://developer.mozilla.org/en-US/docs/Web/API/WebGL_API — WebGL se ajusta estrechamente a OpenGL ES 2.0; WebGL 2 a OpenGL ES 3.0; el contexto vive en un `canvas` y soporta aceleración por hardware.
- https://developer.mozilla.org/en-US/docs/Web/API/Web_Audio_API — grafo modular de `AudioNode`s dentro de un `AudioContext`, modelo source-listener para espacialización y agenda de muestras de baja latencia.

## 10. Incertidumbre

- No se pudo ejecutar `search_research.py` ni leer `INDICE.md`: no hay registro de investigación previa en las dos rutas intentadas.
- Las decisiones de alcance ya están cerradas (demo propia, ARMv7 de 32 bits, js/wasm primario con wasip1 para tests, intérprete con recompilación condicionada a benchmark y un solo hilo cooperativo); queda pendiente la fase posterior con IPA reales y AArch64/meta, que no se diseña en este documento.
- No se han verificado firmas concretas de selectors, tamaños de estructuras ni offsets para 32 bits; eso requiere la primera app de prueba.
- No se ha comprobado con una IPA real qué frameworks aparecen en la tabla de símbolos importados; esa comprobación pertenece a la fase posterior.
- El mapeo OpenAL→WebAudio es conceptual: la equivalencia exacta de propiedades espaciales y de streams requiere una app de prueba.
- Las políticas de autoplay y la pérdida de contexto WebGL dependen del navegador y del gesto del usuario; hay que medirlas en la demo.
