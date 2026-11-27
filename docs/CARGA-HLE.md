# CARGA-HLE — Ideas sobre la capa de carga y arranque en un emulador HLE de iOS

Resumen: este documento reúne **ideas conceptuales** (nunca código) para la capa que
toma un paquete de aplicación iOS, interpreta su ejecutable, prepara el entorno de
ejecución y entrega el control al código emulado. Cubre el bundle `.app`/`.ipa`,
el formato Mach-O, el papel de `dyld` y su sustitución en HLE, el registro de
clases/selectores/categorías del runtime de Objective-C, la resolución de símbolos
hacia implementaciones propias y el sandbox de datos. Es una guía de
responsabilidades y de puntos de fallo, no un diseño de implementación.

## 1. Alcance y método

- Entra: el contenedor de la app, el ejecutable y sus dependencias, la secuencia
  de arranque hasta el primer mensaje/llamada de la app, el registro de símbolos
  y del runtime Objective-C, y el aislamiento de datos.
- Queda fuera: arranque de kernel/iOS real, firma de código y notarización,
  instalación del sistema, GPU real, GUI nativa del host, red y persistencia
  detallada de cada framework.
- No se ha leído ni copiado código fuente de proyectos reales. Solo se han
  consultado descripciones públicas del formato y de los runtime, y documentación
  conceptual (ver §10).
- La búsqueda de cobertura previa obligatoria no pudo ejecutarse: el script
  indicado y `INDICE.md` no existen en este entorno (ver §10).

## 2. Qué es un bundle `.app` y un `.ipa`

Un **bundle** es una estructura de directorios con una convención: un subárbol
que contiene el ejecutable, recursos y un manifiesto. No es un formato de
ejecutable: es un **paquete de despliegue**. Un `.ipa` es, conceptualmente, un
archivo contenedor que envuelve ese bundle junto con metadatos de distribución.

Contenido conceptual relevante para la capa de carga:

| Elemento del bundle | Papel conceptual | Implicación para HLE |
|---|---|---|
| Manifiesto (`Info.plist`) | Declara identificador, versión, ejecutable principal, saltos de pantalla, capacidades | Define qué binario cargar y con qué identidad de app se crea el sandbox |
| Ejecutable principal | Mach-O con el punto de entrada de la app | Es la única imagen que HLE ejecuta directamente |
| Directorio de frameworks/dylibs | Bibliotecas embebidas | En HLE se sustituyen por registros de símbolos, no por código real |
| Recursos (imágenes, sonido, nib/storyboard, localizaciones) | Datos accedidos por nombre, no por código | Deben resolverse dentro del contenedor virtual, nunca del sistema host |
| Firma y cifrado | Verificación de integridad y protección del binario distribuido | Un binario cifrado no es analizable: HLE necesita una imagen descifrada |
| Estructura de idioma (`lproj`) | Variantes de recursos por locale | La resolución de recursos es una decisión de política, no del cargador |

Ideas de diseño derivadas:

- El bundle es la **unidad de identidad**: de él salen el nombre de la app, su
  directorio de datos y las rutas relativas que el ejecutable espera encontrar.
- Conviene distinguir tres vistas del mismo paquete: (a) vista de archivo
  (contenedor), (b) vista de sistema de archivos virtual (rutas que ve la app),
  (c) vista de carga (imágenes y símbolos). Mezclarlas es una fuente clásica de
  errores de ruta.
- El manifiesto puede declarar un ejecutable distinto del nombre del bundle; el
  cargador no debe asumir el nombre por defecto.
- Los recursos no deben "filtrarse" como archivos del host: la app debe ver
  siempre su propio contenedor.

## 3. Qué hace un archivo Mach-O

Mach-O es el formato de ejecutables, código objeto, bibliotecas dinámicas y
volcados de ambiente de trabajo. Su estructura conceptual es: **cabecera → lista
de comandos de carga → segmentos → secciones**, con datos de símbolos y de
enlazado en una zona final de enlace (`LINKEDIT`).

| Elemento Mach-O | Qué describe | Qué debe hacer HLE con él (idea) |
|---|---|---|
| Cabecera | Arquitectura (CPU y subtipo), tipo de archivo, número y tamaño de comandos, banderas | Validar arquitectura soportada y rechazar binaries incompatibles con mensaje claro |
| Comandos de carga | Instrucciones para situar segmentos, nombrar dylibs, fijar versión mínima, ruta de instalación, rpath, entry point | Son la "receta" del cargador: recorrerlos antes de tocar memoria |
| Segmentos | Regiones de memoria con permisos y alineación (código de solo lectura/ejecución, datos legibles/escribibles) | Crear regiones virtuales respetando permisos; una sola región plana rompe supuestos de la app |
| Secciones | Subdivisiones con significado semántico (código, constantes, punteros de función, datos de runtime Objective-C, TLS) | Algunas secciones son **tablas vivas** que el runtime debe registrar, no simples bytes |
| Tabla de símbolos | Nombres, tipos y direcciones de definiciones y referencias | Base del registro de resolución y de diagnóstico de símbolos ausentes |
| Información de enlazado | Datos de enlace y de símbolos débiles/indirectos | Indica qué referencias necesitan resolución diferida o pueden quedar vacías |
| Relocaciones/binding | Ajustes de punteros para direcciones o símbolos externos | En HLE se convierten en "escribe aquí la dirección de nuestra implementación" |
| Espacio de nombres de dos niveles | El nombre de un símbolo va emparejado con el objeto que lo define | La resolución no puede ser solo por nombre global sin controlar precedencia |
| Punto de entrada | Dirección inicial del ejecutable | HLE la invoca tras preparar entorno, registros y estado de stack conceptual |
| Binario universal/fat | Varias arquitecturas en un mismo archivo | Seleccionar la rodaja (slice) correcta antes de parsear |
| Dylibs dependientes | Nombres de instalación/rutas relativas | Se mapean a "proveyentes de símbolos" propios, no a archivos reales |

Puntos de fallo típicos aquí:

- Comandos de carga desconocidos: falla silenciosa o mapado erróneo de memoria.
- Permisos de segmento ignorados: la app escribe en código o ejecuta datos.
- Secciones de Objective-C tratadas como datos opacos: no se registran clases.
- Resolución plana por nombre: dos bibliotecas definen el mismo símbolo y gana
  la incorrecta.
- Binario cifrado: la tabla de símbolos y las cadenas no son interpretables.
- Olvidar la versión mínima de sistema operativo: la app espera APIs que HLE
  aún no ofrece.

## 4. `dyld` y cómo se sustituye en HLE

`dyld` es el enlazador dinámico: localiza y carga imágenes, resuelve referencias
simbólicas entre ellas, aplica los ajustes de dirección y ejecuta inicializadores
antes de entregar el control al punto de entrada. La documentación pública
describe además búsquedas por ruta completa, prefijos `@executable_path`,
`@loader_path` y `@rpath`, pila de run paths, orden de inicializadores, caché
compartida y variables de diagnóstico para observar cargas, búsquedas, enlaces e
inicializadores (ver §10).

Tres estrategias conceptuales para HLE:

| Estrategia | Idea central | Ventaja | Coste / riesgo |
|---|---|---|---|
| Ejecutar el `dyld` real | Emular lo justo para que el enlazador de Apple corra | Máxima fidelidad de enlazado | Exige más superficie de sistema y reproduce dependencias del SO real |
| Sustituir `dyld` por un cargador propio | Interpretar comandos de carga y resolver símbolos contra registros propios | Control total; no arranca sistema operativo | Hay que imitar precedencia, orden de inicialización y semántica de rutas |
| Evitar el enlazado dinámico | Exigir una imagen con referencias ya resueltas o reescritas | Arranque más simple | Frágil con frameworks embebidos y carga diferida; no escala bien |

Responsabilidades que HLE debe absorber del enlazador:

| Responsabilidad | Entrada | Salida esperada | Fallo típico |
|---|---|---|---|
| Descubrimiento de imágenes | Nombres y rutas de dependencias | Conjunto de imágenes a "cargar" | Ruta relativa resuelta contra el directorio equivocado |
| Asignación de direcciones | Segmentos y alineaciones | Mapa de memoria virtual coherente | Solapamientos y desplazamientos incorrectos |
| Resolución de símbolos | Referencias con nombre y objeto esperado | Dirección de una implementación registrada | Símbolo ausente detectado demasiado tarde |
| Enlace diferido | Referencias perezosas | Resolución en el momento del primer uso | Fallo en el primer salto, no en el arranque |
| Símbolos débiles | Marcas de debilidad | Valor por defecto cuando no hay proveedor | Crédito de "símbolo opcional" interpretado como obligatorio |
| Inicializadores | Orden de dependencias | Estado global listo antes del `main` | Orden invertido: globals sin inicializar |
| Caché de imágenes | Imagen más su install name | Reutilización y una sola copia | Dos copias de la misma biblioteca con estado distinto |
| Diagnóstico | Consultas de símbolos/rutas | Trazas legibles de carga y enlace | Sin trazas: fallos imposibles de localizar |

La sustitución en HLE conviene pensarla como un **contrato**: para cada nombre
que el binario pide ("clase, función, constante de Objective-C"), el emulador
debe tener una respuesta registrada o una política explícita de ausencia. El
enlazador deja de ser un buscador de archivos y pasa a ser un **enrutador de
llamadas**.

## 5. Runtime de Objective-C: clases, selectores y categorías

La guía conceptual del runtime describe que Objective-C traslada decisiones del
tiempo de compilación y de enlace al tiempo de ejecución: el runtime actúa como
un "sistema operativo" del lenguaje, permitiendo descubrir clases, añadir
métodos, reenviar mensajes e introspectar tipos.

Ideas de modelo para HLE:

| Concepto | Qué ocurre en el runtime real | Traducción conceptual a HLE |
|---|---|---|
| Registro de clases | Las imágenes aportan descriptores de clase al arrancar | Cada imagen registrada publica sus clases en un registro global con orden determinista |
| Selectores | Identificadores canonizados de nombres de método | Tabla de cadenas a identificador; un mismo texto debe dar siempre el mismo selector |
| Jerarquía | Superclases y conformidad de protocolos | Grafo de herencia verificable; falta de superclase es error de arranque |
| Categorías | Añaden métodos a una clase existente, incluso desde otra imagen | Se aplican después de las clases base; el orden entre categorías define quién sobrescribe a quién |
| Envío de mensajes | Se busca la implementación asociada alSelector en la clase/ubicación adecuada | El despachador busca en el registro y salta a la implementación propia o informa del hueco |
| Resolución dinámica | Una clase puede aportar una implementación cuando se le pregunta | Es un gancho de último momento antes de declarar "no implementado" |
| Reenvío | Un objeto puede delegar un mensaje desconocido | Última red de seguridad: registrar mensajes no reconocidos con contexto útil |
| Inicialización de clase | Ciertas clases se inicializan antes del primer uso | Diferenciar "registrada" de "inicializada" para no ejecutar dos veces |
| Introspección | Consultas de métodos, propiedades y codificación de tipos | Necesaria porque el código de la app pregunta por su propio entorno |

Riesgos concretos:

- Registrar selectores por igualdad de texto sin canonizarlos produce duplicados.
- Aplicar categorías antes de que exista la clase base produce pérdida de métodos.
- Registrar una clase dos veces (imagen duplicada) duplica estado global.
- Un mensaje a un selector no registrado debe fallar con el **nombre del selector
  y la clase receptora**, no con una dirección de memoria.
- La metadata de tipos es datos del lenguaje: si se ignora, la introspección de
  la app devuelve respuestas vacías.

## 6. Resolución de símbolos hacia implementaciones propias

La idea central es una **tabla de proveedores**: cada biblioteca del sistema que
la app espera se modela como un conjunto de símbolos ofrecidos, y cada símbolo
apunta a una implementación escrita por nosotros o a una declaración de
"intencionalmente no soportado".

Secuencia conceptual de resolución:

1. Leer las referencias de la imagen y su objeto/namespace esperado.
2. Clasificar la referencia: definición local, dependiente de otra imagen,
   débil, diferida o símbolo de runtime Objective-C.
3. Buscar primero en el proveedor exigido por el enlazado de dos niveles.
4. Solo como política explícita, ampliar la búsqueda a un espacio plano controlado.
5. Comprobar la compatibilidad de ABI/firma esperada con la implementación propia.
6. Fijar la dirección resuelta en la ubicación de memoria prevista por el binding.
7. Registrar la resolución para trazas, reprocesamiento y detección de duplicados.
8. Si no hay proveedor: decidir entre error de arranque, valor neutro para símbolo
   débil o hueco diferido con aviso.

Buenas prácticas conceptuales:

- Un único punto de resolución evita que dos subsistemas discrepen sobre qué
  implementación gana.
- La precedencia debe ser **determinista y documentada**; el orden de descubrimiento
  de archivos no debe decidir por accidente.
- Las implementaciones propias deberían poder declarar su cobertura ("qué
  símbolos ofrezco") para diagnosticar huecos antes de ejecutar la app.
- Los símbolos de datos (constantes, globals) necesitan tanta atención como las
  funciones: son fuente frecuente de fallos silenciosos.
- La resolución diferida traslada el fallo al primer uso: conviene trazar la
  primera resolución de cada símbolo.

## 7. Sandbox de datos

El sandbox es una **promesa de aislamiento**: la app ve un árbol de archivos
propio, con directorios para contenedor, documentos, cachés y preferencias, y
no puede designar arbitrariamente rutas del host ni de otras apps.

| Responsabilidad | Idea de diseño | Punto de fallo típico |
|---|---|---|
| Identidad del contenedor | Derivarla del identificador declarado en el manifiesto | Dos apps con el mismo identificador comparten datos |
| Traducción de rutas | Resolver rutas relativas y prefijos de directorio dentro del contenedor | La app escribe en el directorio de trabajo del host |
| Creación de directorios | Crear el árbol esperado en el primer arranque | Fallo por directorio inexistente en el primer uso |
| Preferencias | Persistir valores clave-valor dentro del contenedor | Estado que se pierde entre ejecuciones |
| Recursos de solo lectura | Exponer el bundle como árbol independiente del contenedor writable | La app modifica su propio bundle |
| Acceso a dispositivo | Política explícita para cámara, micrófono, contactos | Permiso implícito por estar en el host |
| Límites de errores | Negar con un error comprensible en vez de dejarse caer al host | Fuga de rutas reales del sistema anfitrión |

La interacción con la capa de carga es estrecha: las rutas de dylibs embebidas
y de recursos se resuelven **dentro** del bundle, mientras que los archivos que
la app crea van **dentro** del contenedor. Confundir ambos árboles es uno de los
errores más costosos de diagnosticar.

## 8. Secuencia de arranque conceptual (sin código)

1. **Selección del paquete**: elegir el bundle o contenedor de entrada y decidir
   qué política de origen se aplica (ver decisión CONFIRMADA en §9).
2. **Validación del contenedor**: comprobar que existe manifiesto y ejecutable,
   y que el ejecutable no está cifrado.
3. **Lectura del manifiesto**: extraer identificador, ejecutable principal y
   requisitos declarados.
4. **Creación del mundo virtual**: establecer contenedor de datos, árbol de
   recursos y directorio de trabajo que verá la app.
5. **Selección de arquitectura**: elegir la rodaja del binario universal acorde
   con la arquitectura emulada.
6. **Interpretación de la cabecera y comandos de carga**: validar tipo de archivo,
   banderas, versión mínima y lista de dependencias.
7. **Mapado de segmentos y secciones**: crear regiones con permisos y marcar las
   tablas de runtime presentes en los datos.
8. **Descubrimiento de imágenes**: resolver nombres y rutas relativas de
   dependencias a proveedores registrados (reales embebidos o propios).
9. **Registro de clases y selectores**: publicar metadata de Objective-C,
   construir jerarquía y aplicar categorías en orden determinista.
10. **Resolución de símbolos**: enlazar referencias, clasificar débiles y
    diferidas, y fijar direcciones de implementaciones propias.
11. **Inicializadores**: ejecutar los puntos de inicialización en orden de
    dependencias, antes del punto de entrada.
12. **Preparación del estado de ejecución**: stack, argumentos y entorno
    conceptuales esperados por el binario.
13. **Salto al punto de entrada**: entregar el control al ejecutable emulado.
14. **Bucle de ejecución y observación**: capturar mensajes no reconocidos,
    símbolos huecos y errores de ruta con contexto suficiente para diagnosticarlos.

El orden importa: registrar clases después del primer mensaje, o resolver
símbolos después del primer inicializador, produce fallos que parecen aleatorios.

## 9. Decisiones abiertas

- **CONFIRMADA (D3) — apps.demo propias primero, IPA reales después.** El usuario
  confirmó que la capa de carga se valida primero con aplicaciones demo
  construidas por nosotros (§9-bis) y que los IPA de terceros son el objetivo
  posterior. La interfaz de la capa de carga se mantiene independiente del
  origen del paquete para no cerrar la puerta a esa segunda fase.
- ABIERTA — política de símbolos ausentes: error estricto, hueco tolerado o
  diferido con aviso.
- ABIERTA — grado de fidelidad del enlazado de dos niveles frente a un espacio
  plano simplificado.
- ABIERTA — qué inicializadores del runtime se ejecutan de forma obligatoria y
  cuáles se diferirán hasta el primer uso.
- ABIERTA — qué partes del contenedor de datos se persisten entre ejecuciones.

## 9-bis. Formato de app demo propia

Decidido D3: la primera app que cargue el HLE será una demo propia. Su formato
debe ser el mínimo que ejerza todos los contratos de §2 a §8 sin depender de
cifrado, firma, dependencias externas ni metadata opaca. No es una spec de
implementación: es una lista de campos y de responsabilidades observables.

| Campo mínimo de la demo | Valor conceptual esperado | Contrato al que se asigna |
|---|---|---|
| Identificador de app | Texto único y estable | Identidad del contenedor (§7): deriva el directorio de datos |
| Nombre del ejecutable principal | Coincidente con el declarado en el manifiesto | §8 paso 3: selección del binario dentro del bundle virtual |
| Manifiesto legible | Sin cifrado y con campos interpretables | §8 pasos 1-3: validación del paquete |
| Arquitectura declarada | Una sola, acorde con la CPU emulada | §8 paso 5: selección de rodaja y cabecera |
| Tipo de imagen | Ejecutable principal, sin dylibs externas obligatorias | §4: reduce el descubrimiento de imágenes a la imagen raíz |
| Comandos de carga | Conjunto pequeño y conocido: segmentos, entry point, dependencias simuladas | §3 y §8 pasos 6-7: mapado y localización del punto de entrada |
| Segmentos | Al menos uno de código ejecutable y uno de datos escribibles | §3: verificación de permisos de memoria |
| Punto de entrada | Declarado y alcanzable desde la cabecera | §8 paso 13: primer salto controlado |
| Tabla de símbolos | Nombres acotados a las APIs que la demo realmente usa | §6: cada referencia resuelta contra un proveedor registrado |
| Proveedores de símbolos | Lista explícita de qué ofrece cada framework simulado | §6: precedencia determinista y detección de huecos antes del arranque |
| Símbolos débiles/diferidos | Presentes solo si se quiere probar su política | §6 pasos 3-8: cobertura de casos límite |
| Clases y selectores | Pocas, con nombres estables y una jerarquía simple | §5: registro global y canonización de selectores |
| Categoría de prueba | Una categoría que añada un método a una clase base | §5: orden determinista de aplicación de categorías |
| Mensaje desconocido de prueba | Un selector no implementado de forma intencionada | §5 y §8 paso 14: traza de diagnóstico con clase y selector |
| Árbol de recursos | Uno o dos archivos de solo lectura dentro del bundle | §7: recurso leído desde el bundle, nunca desde el host |
| Semilla del sandbox | Archivo de preferencias y directorio de documentos creados en el primer arranque | §7: contenedor de datos separado del bundle |
| Archivo de marcadores | Nombre de símbolo o selector que la demo consulta y que debe resolverse | Verificación de extremo a extremo de §8 pasos 9-14 |

Secuencia de carga de la demo, en términos de contratos:

1. El manifiesto aporta identidad y nombre de ejecutable: se crea el bundle
   virtual y el contenedor de datos antes de tocar la imagen.
2. La cabecera y los comandos de carga aportan segmentos, permisos y punto de
   entrada: se prepara la memoria sin aún ejecutar nada.
3. La tabla de símbolos y la lista de proveedores se cotejan: toda referencia
   debe quedar clasificada como resuelta, débil o hueco intencionado.
4. Las clases, selectores y la categoría de prueba se registran en ese orden:
   la jerarquía existe antes de que la demo envíe su primer mensaje.
5. Los inicializadores se ejecutan y se salta al punto de entrada; la demo
   consulta sus marcadores y lee/escribe sus archivos semilla.
6. El resultado observable (mensajes, símbolos resueltos, archivos creados)
   sirve para validar la capa de carga completa sin IPA de terceros.

Criterio de aceptación conceptual: una demo bien formada debe fallar de forma
explicable si se rompe cualquiera de los contratos — símbolo sin proveedor,
categoría aplicada antes que su clase, ruta de recurso fuera del bundle o
contenedor de datos compartido con otra app. Los IPA reales llegarán después
por el mismo punto de entrada, añadiendo cifrado, firma y dependencias.

## 10. Fuentes y evidencia

Fuentes públicas consultadas (solo documentación/descripción conceptual; sin
código fuente de proyectos):

- Mach-O, descripción de cabecera, comandos de carga, segmentos, secciones,
  símbolos, espacio de nombres de dos niveles, punto de entrada y banderas:
  `https://en.wikipedia.org/wiki/Mach-O`
- Objective-C Runtime Programming Guide, introducción y papel del runtime en
  tiempo de ejecución: `https://developer.apple.com/library/archive/documentation/Cocoa/Conceptual/ObjCRuntimeGuide/Introduction/Introduction.html`
- Manual de `dyld(1)`, búsqueda de bibliotecas, prefijos `@executable_path`,
  `@loader_path`, `@rpath`, inicializadores, caché compartida y variables de
  diagnóstico: `https://keith.github.io/xcode-man-pages/dyld.1.html`
- Comparación estructural con un IPA real sin DRM (FAT, `LC_ENCRYPTION_INFO`,
  `LC_UNIXTHREAD`, dependencias y símbolos): [`IPA-REFERENCIA.md`](IPA-REFERENCIA.md).

Comandos ejecutados y salida literal:

- `python3 /home/leonisauro/Develop/Research/search_research.py --fuzzy "carga arranque HLE iOS Mach-O dyld Objective-C bundle sandbox"`
  → `python3: can't open file '/home/leonisauro/Develop/Research/search_research.py': [Errno 2] No such file or directory`
- `ls -la /home/rocky/Develop/Research` → directorio vacío (`total 0`, sin entradas).
- `ls -la /home/leonisauro/Develop/Research` → `ls: cannot access '/home/leonisauro/Develop/Research': No such file or directory`

Dos URLs intentadas devolvieron 404 y no se usaron como fuente: el índice de
Mach-O Runtime de Apple y el artículo de Wikipedia sobre el formato IPA.

## 11. Incertidumbre

- No se pudo comprobar la investigación previa: el script de búsqueda y el
  `INDICE.md` no existen en este entorno, por lo que es posible que parte de
  estas ideas ya estuviera registrada en otro lado.
- No se han leído implementaciones reales (por restricción del encargo), así
  que los detalles de versiones concretas del runtime Objective-C, formatos de
  metadata y comportamientos de `dyld` en iOS no se han confirmado aquí.
- La descripción del sandbox es una idealización conceptual: no se ha verificado
  contra documentación oficial de iOS en esta sesión.
- Las tablas son guías de responsabilidad, no especificaciones: los nombres
  exactos de comandos de carga, secciones y campos no se han transcrito.
