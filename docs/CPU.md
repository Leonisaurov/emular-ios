# Capa de CPU: ideas de diseño (Go compilado a WebAssembly)

**Recomendación para el primer hito (D1 CONFIRMADO, intérprete primero):** ARMv7 con A32 + Thumb, despacho por tabla de dos niveles, banco plano de dieciséis palabras de 32 bits más registro de estado, memoria plana con lista pequeña de regiones y trayecto rápido para acceso alineado, y enlace al host por interceptación de dirección. Cubrir primero el subconjunto A32 de procesamiento de datos, saltos y carga/almacenamiento sencillos, junto con el subconjunto Thumb de 16 bits más habitual; dejar para después Thumb-2 de 32 bits, CP15, excepciones, SIMD/NEON y registros bancados. AArch64 queda como meta posterior y la recompilación a WASM queda como fase posterior condicionada a un benchmark (D5 CONFIRMADA, 2026-11-27).

Este documento recoge **ideas de diseño, nunca código**. No se han leído ni copiado implementaciones: solo documentación conceptual (ARM ARM, documentación de Go/WASM) y los resúmenes conceptuales facilitados en el encargo.

---

## 1. Alcance

**Entra:** selección de arquitectura, bucle intérprete, tablas de decodificación, banco de registros, modelo de memoria y traducción ligera para HLE, puente a funciones nativas del host, y criterios para recompilación dinámica a WASM.

**No entra:** decodificación individual de cada instrucción, flagos concretos de cada operación, sistema operativo invitado, frameworks reimplementados, GPU, sonido, entrada, ni ninguna lista de pasos ejecutables.

**Estado de la cobertura previa:** se intentó la búsqueda obligatoria con `python3 /home/leonisauro/Develop/Research/search_research.py --fuzzy "CPU ARM WASM emulador intérprete"`, que falló porque la ruta no existe en este entorno; se repitió con `/home/rocky/Develop/Research/search_research.py`, con el mismo resultado. El directorio `/home/rocky/Develop/Research` está vacío (sin `INDICE.md`). No hay investigación previa que citar ni duplicar.

---

## 2. Decisión CONFIRMADA: A32/Thumb primero, AArch64 como meta posterior

Esta decisión quedó **CONFIRMADA** por el usuario (D1): ARMv7 con A32 + Thumb en primer lugar; AArch64 como meta posterior. Las cifras de la tabla son cualitativas: baja / media / alta.

| Criterio | A32 + Thumb-2 (AArch32) | AArch64 (A64) |
|---|---|---|
| Coste de implementación | Medio-alto: dos longitudes de instrucción, ejecución condicional, modo Thumb, CP15, registros bancados por modo | Medio: una longitud fija, menos modos, banco único; pero 31 registros y dominios de excepción más amplio |
| Velocidad del intérprete | Media: Thumb densifica código pero complica el despacho; la ejecución condicional abarata saltos | Media-alta: decodificación regular, menos casos especiales por opcode |
| Complejidad de decodificación | Alta: opcode de 32 bits con campo de condición, más prefijos Thumb de 16/32 bits | Media: opcode fijo de 32 bits, familias bien separadas por rangos de bits |
| Ajuste al objetivo iOS histórico | Alto: las apps de 32 bits y sus frameworks usan AArch32 | Bajo para apps antiguas; alto solo si el objetivo es iOS moderno |
| Ajuste a HLE | Alto: touchHLE demuestra que se puede ejecutar solo el binario de la app y reimplementar frameworks, sin 64 bits | Medio: HLE también posible, pero la superficie de ABI es mayor |
| Coste de memoria en WASM | Menor: banco de 16 registros de 32 bits y estado pequeño | Mayor: 31 registros de 64 bits más estado, con más presión sobre la memoria lineal |
| Riesgo principal | Explosión de casos Thumb y de registros bancados | Arrancar con la expectativa equivocada de binarios 64 bits |

**Argumento para 32 bits:** el corpus previo indica que touchHLE se salió con JIT solo para el binario de la app y unas pocas dylibs, reimplementó las frameworks y nunca necesitó 64 bits. Es el camino de menor superficie total si el objetivo es compatibilidad con apps históricas.

**Argumento para 64 bits:** arm64js demuestra que un intérprete AArch64 es capaz de sostener una MMU con TLB, GICv3, temporizador genérico, UART, virtio y PCIe suficientes para arrancar Linux real. Es el camino de mayor fidelidad de sistema si se quiere emular un dispositivo completo en vez de una app.

**Decisión adoptada:** empezar con ARMv7 en A32 + Thumb y tratar AArch64 como meta posterior, no como requisito del primer hito. Decisión confirmada (D5, 2026-11-27): intérprete para V1 y V3, con recompilación a WASM diferida a una fase posterior condicionada a un benchmark.

**Transición futura a AArch64 (nota corta):** al llegar ese momento no conviene reescribir la capa entera. La frontera entre semántica y despacho ya separa las rutinas de cada instrucción del mecanismo de salto; basta con añadir un juego de tablas de decodificación propio para A64 y seleccionar el juego de arquitectura al arrancar. El banco se abstrae como ancho y conjunto de registros, sin filtrar el ancho de 32 bits al resto del emulador; la memoria por regiones y el puente al host son independientes del conjunto de instrucciones y se reutilizan. Los bits de condición se guardan como estado explícito, no como efecto colateral de una rutina concreta, para que la representación pueda ensancharse sin tocar los consumidores. Así la meta posterior añade una variante de decodificación y un perfil de registros, sin contaminar el intérprete actual con supuestos de 64 bits.

Referencias conceptuales: ARM DDI 0406B describe AArch32 incluyendo la densidad de código de Thumb y el coprocesador de sistema CP15 (`https://www.cs.utexas.edu/~simon/378/resources/ARMv7-AR_TRM.pdf`); ARM DDI 0487B.a documenta la correspondencia entre registros de sistema AArch32 y AArch64 y los campos RES0/RAZ (`https://cs140e.sergio.bz/docs/ARMv8-Reference-Manual.pdf`).

---

## 3. Bucle intérprete

El bucle es el único camino caliente común a todas las instrucciones. Tres diseños conceptuales, sin entrar en sintaxis:

| Diseño | Idea | Coste | Velocidad | Complejidad | Comentario |
|---|---|---|---|---|---|
| Despacho monolítico | Un único cuerpo con una rama larga de casos por familia de opcode | Bajo | Baja al crecer el número de casos | Baja | Sirve como primer prototipo; degrada mal con Thumb |
| Tabla de funciones punteros | Cada entrada apunta a una rutina que ejecuta la instrucción y actualiza estado | Medio | Media-alta | Media | Mejor localidad de código que el caso gigante; coste de una indirección por instrucción |
| Decodificación previa en bloques | Se traduce un bloque de código invitado a una representación interna compacta y se interpreta esa representación | Alto | Alta en bucles, media en código frío | Alta | Permite cachear y, más adelante, servir de base a recompilación |

**Recomendación conceptual:** tabla de funciones para el primer hito, con la representación internamente abstracta para poder migrar a bloques decodificados sin reescribir la semántica. Mantener la semántica de cada instrucción en una unidad independiente del bucle.

**Puntos de diseño que conviene decidir pronto:**

* **Ubicación del contador de programa:** mantenerlo como un campo del estado de la CPU y actualizarlo en un solo lugar por instrucción evita olvidos al añadir casos; las rutinas que lo modifican (saltos, excepciones) deben hacerlo explícitamente.
* **Condiciones:** en A32 la ejecución condicional es parte del opcode, no una propiedad del bucle. El bucle debe consultar el registro de estado antes de ejecutar, sin convertir cada instrucción en un salto condicional del intérprete.
* **Flags:** calcular los bits de estado en una sola abstracción compartida reduce discrepancias entre instrucciones aritméticas y lógicas. Es una de las zonas con más riesgo de divergencia respecto al hardware real.
* **Límites de ejecución:** el bucle debe poder detenerse de forma cooperativa para atender eventos del host (entrada, temporizadores, petición de dibujo). En WASM conviene no asumir hilos reales: la documentación de Go describe goroutines cooperativas en el navegador salvo configuraciones con almacenamiento compartido y workers. Decisión confirmada (D6, 2026-11-27): un solo hilo cooperativo, sin `SharedArrayBuffer` ni workers y sin COOP/COEP en V1/V3.
* **Presupuesto de instrucciones:** contar instrucciones por turno de ejecución permite integrarse con un bucle de evento del navegador sin bloquear la interfaz.

---

## 4. Tablas de decodificación

La tabla de decodificación es el cambio de coste entre bytes del invitado y una rutina semántica. El objetivo es que la mayoría de los opcodes se resuelvan con un número pequeño y predecible de indirecciones.

| Estrategia | Idea | Coste de memoria | Velocidad | Complejidad | Adecuación |
|---|---|---|---|---|---|
| Tabla plana | Un vector indexado directamente por el valor del opcode | Medio; crece con el ancho de la instrucción | Muy alta | Baja | Ideal para opcode de 16 bits; costosa para 32 bits |
| Tabla de dos niveles | Un primer índice por familia y un segundo dentro de la familia | Bajo-medio | Alta | Media | Buen equilibrio para A32 y Thumb |
| Árbol de prefijos / rangos | Se decide por rangos de bits progresivamente | Bajo | Media | Media-alta | Útil cuando el espacio de opcode es disperso |
| Decodificación bajo demanda con caché | Se decodifica la primera vez y se guarda el resultado junto a la dirección | Medio, dependiente del tamaño de caché | Alta en bucles | Alta | Conviene más como segundo hito |

**Ejemplo conceptual de reparto para A32:** el campo de condición se trata por separado del cuerpo de la instrucción; el cuerpo se reparte en familias según los bits altos. El resultado es una tabla pequeña de familias y tablas más pequeñas dentro de cada familia, en lugar de una tabla gigante.

**Ejemplo conceptual para Thumb:** los opcodes de 16 bits son densos y caben en una tabla plana; los de 32 bits forman un conjunto aparte con prefijo. Dos tablas separadas son más baratas que una única tabla unificada.

**Ejemplo conceptual para A64:** el opcode de 32 bits es regular; conviene identificar familias por rangos altos y dejar los casos restantes a una ruta de fallback poco frecuente.

**Diagrama conceptual (no código):**

```
 opcode invitado
        |
        v
 [ campo de condición ]  -->  ¿se ejecuta? --no--> siguiente instrucción
        | sí
        v
 [ índice de familia ] --> tabla de familia --> rutina semántica
        |                                            |
        +--> fallback para opcodes no cubiertos <----+
```

**Consideraciones para WASM:** cada entrada de tabla vive en la memoria lineal del módulo o en una estructura Go; las tablas grandes aumentan el tamaño del módulo y empeoran la localidad. Es preferible una tabla pequeña y caliente a una tabla completa y fría. Una tabla de fallback bien instrumentada permite descubrir qué familias faltan sin tener que implementarlas todas de antemano.

---

## 5. Banco de registros

| Diseño | Idea | Coste | Velocidad | Complejidad | Comentario |
|---|---|---|---|---|---|
| Vector simple de palabras | Un único conjunto de registros de ancho de máquina más estado | Bajo | Alta | Baja | Recomendado para el primer hito |
| Banco con alias explícitos | Se modelan los nombres alternativos de algunos registros como puntos de acceso al mismo almacenamiento | Bajo | Alta | Media | Evita duplicar estados sin añadir memoria |
| Bancos por modo de excepción | Se conserva un juego de registros por modo y se cambia al entrar/salir de excepción | Medio | Media | Alta | Solo necesario si se emulan modos privilegiados de verdad |
| Registros como campos separados | Cada registro es un campo con nombre propio | Medio | Media | Baja para lectura, alta para indexación | Útil para depuración, malo para acceso indexado por opcode |

**Recomendación conceptual:** un vector de palabras de ancho de máquina, un registro de estado separado y alias resueltos en la capa de decodificación. Añadir bancos por modo solo cuando exista una prueba concreta de que el código invitado los necesita.

**Estado a mantener aparte del banco:** banderas de condición, modo de ejecución, dinero de instrucciones pendiente y cualquier estado de excepción. Separar el estado del banco simplifica el cambio de modo y hace más barata la copia del estado para depuración o instantáneas.

**Impacto de la decisión 32/64:** en 32 bits el banco es de dieciséis palabras de 32 bits; en 64 bits crece a treinta y una palabras de 64 bits. El diseño conceptual del intérprete no cambia, pero el coste de memoria y el ancho de las rutinas aritméticas sí. Conviene que la abstracción del banco no filtre el ancho al resto del emulador.

---

## 6. Modelo de memoria y traducción ligera para HLE

| Modelo | Idea | Coste | Velocidad | Complejidad | Adecuación |
|---|---|---|---|---|---|
| Bloque lineal único | Toda la memoria invitada es un único espacio contiguo | Muy bajo | Muy alta | Muy baja | Primer hito, siempre que el mapa de memorias sea fijo y conocido |
| Bloque lineal + lista de regiones | Espacio contiguo con una lista pequeña de regiones con nombre y permisos | Bajo | Alta | Baja | Recomendado: permite HLE sin emular una MMU completa |
| Tabla de páginas + caché de traducciones | Traducción por páginas con una caché de las últimas traducciones | Alto | Media-alta si la caché acierta | Alta | Solo si el invitado gestiona su propia memoria virtual de verdad |
| MMU completa | Modelo fiel de tablas, atributos, fallos y TLB | Muy alto | Media | Muy alta | Fuera de alcance para un primer hito con HLE |

**Traducción "ligera":** no intentar reproducir una MMU. Consiste en verificar que la dirección cae dentro de una región conocida y aplicar un desplazamiento o una traducción simple, con una caché pequeña de las últimas regiones consultadas. La diferencia frente a una MMU real es que no hay tablas de página invitadas, ni atributos por página, ni fallos de página que resolver.

**Trayecto rápido:** la mayoría de los accesos son a memoria del proceso y alineados. Un camino común que comprueba límites y accede directamente al espacio plano mantiene el coste bajo; los accesos a regiones especiales van por una ruta más lenta y explícita.

**Memoria mapeada a dispositivos:** conviene tratarla como regiones con identidad, no como memoria ordinary. Cada región puede tener una política de lectura y escritura distinta. Esto facilita conectar después temporizadores, interrupciones y entrada sin tocar el intérprete.

**Orden y alineación:** el ARM ARM insiste en distinguir accesos alineados y desalineados y en el comportamiento de las instrucciones de carga y almacenamiento. El modelo de memoria debe decidir desde el principio si los accesos desalineados se admiten, se rechazan o se emulan byte a byte.

**Endianness:** fijar el orden de bytes del espacio invitado en una sola capa de conversión. Mezclar la conversión con la semántica de cada instrucción multiplica los errores.

**Relación con HLE:** cuando las frameworks se reimplementan, el código invitado rara vez necesita una MMU completa: basta con un mapa de regiones estable y una traducción ligera para los puntos donde el código cruza hacia el host. Esto es exactamente el escenario en el que la opción de lista de regiones gana a la de MMU completa.

---

## 7. Llamadas a funciones nativas del host desde la CPU

El puente entre la CPU emulada y el código del host es un punto de riesgo: cruza dos mundos con modelos de memoria distintos y suele estar en el camino caliente de las llamadas al sistema.

| Mecanismo | Idea | Coste | Velocidad | Complejidad | Comentario |
|---|---|---|---|---|---|
| Interceptación por dirección | Se marca un rango de direcciones y se desvía su ejecución al host | Bajo | Alta | Baja | Recomendado para HLE: no altera el código invitado |
| Instrucción de captura | Se reserva una instrucción inválida o una llamada de sistema como señal hacia el host | Medio | Media | Media | Más fiel al hardware, pero exige decodificar y gestionar excepciones |
| Importación directa de WASM | El módulo importa funciones del entorno anfitrión y las invoca como llamadas nativas | Medio | Media-alta | Media | Coste de cruce de frontera por llamada; útil para operaciones gruesas |
| Retorno a bucle externo | La CPU devuelve el control al bucle del navegador, que decide la acción | Bajo | Baja si es frecuente | Baja | Adecuado para eventos, no para llamadas por instrucción |

**Recomendación conceptual:** interceptación por dirección para las funciones HLE, con un registro central de puntos de entrada. Las operaciones del host se agrupan en lotes gruesos para pagar una sola vez el cruce de frontera.

**Marshalling:** los argumentos se leen de los registros o de la memoria invitada y se convierten en un único momento. Conviene definir una representación de "llamada pendiente" que viaje del intérprete al host, en vez de tener una conversión distinta por cada función.

**Restricción de WASM:** la documentación oficial de Go indica que el port a WebAssembly se compila como paquete principal y que el archivo de soporte del entorno debe corresponder a la misma versión de Go; también documenta un puerto WASI además del de navegador (`https://go.dev/wiki/WebAssembly`). La documentación de `syscall/js` describe el puente con JavaScript y las precauciones sobre llamadas bloqueantes desde funciones invocadas por JavaScript; la consecuencia de diseño es que el puente debe ser asíncrono o cooperativo, no una espera bloqueante dentro del camino caliente.

**Coste de cruce:** cada llamada del invitado al host a través de la frontera WASM/JavaScript tiene un coste. La mitigación conceptual es reducir el número de llamadas, no intentar eliminar la frontera: funciones HLE de grano grueso, colas de eventos y transferencias de bloques de memoria en lugar de palabras sueltas.

---

## 8. ¿Cuándo recompilar dinámicamente a WASM?

Un módulo WASM no puede generar y ejecutar código nativo nuevo por sí mismo. La recompilación dinámica, si se hace, debe ocurrir en el host: el host observa el código invitado, genera un módulo WASM equivalente y lo carga. Esta es la diferencia conceptual frente a un JIT clásico y frente al enfoque de touchHLE, donde el JIT se usa solo para el binario de la app y las frameworks se reimplementan.

| Estrategia | Coste de desarrollo | Velocidad en código caliente | Complejidad | Cuándo tiene sentido |
|---|---|---|---|---|
| Solo intérprete | Bajo | Media | Baja | Primer hito, depuración, compatibilidad ante todo |
| Intérprete con caché de bloques decodificados | Medio | Media-alta | Media | Cuando ya existen bucles estables y se quiere evitar redecodificar |
| Traducción a WASM en el host | Alto | Alta en bucles largos | Alta | Cuando el perfil muestre que la decodificación domina el tiempo |
| Traducción solo del binario de la app, con HLE | Medio-alto | Alta donde más importa | Media-alta | Cuando se persiga el equilibrio de touchHLE: código de usuario rápido, frameworks reimplementadas |
| Generación anticipada por herramienta externa | Alto | Alta | Alta | Cuando el conjunto de código sea cerrado y conocido antes de arrancar |

**Condiciones que justificarían la recompilación:**

* Perfil que muestre que el coste está en decodificar las mismas instrucciones una y otra vez, no en memoria ni en llamadas al host.
* Bloques calientes estables, con pocas auto-modificaciones y pocos saltos indirectos imposibles de resolver.
* Un umbral claro de "caliente" y una política de abandono cuando el bloque deje de ser útil.
* Una representación intermedia ya existente reusable como entrada del traductor.

**Condiciones en las que NO tendría sentido:**

* Código de arranque o frameworks reimplementadas: se ejecuta poco y su coste está en el puente al host, no en la decodificación.
* Código que se modifica a sí mismo con frecuencia: invalida la caché traducida constantemente.
* Memoria con traducción ligera y regiones cambiantes: la traducción generada quedaría ligada a una configuración de memoria concreta.
* Antes de tener un intérprete correcto y un perfil: optimizar sin medir es el camino más caro.

**Coste oculto:** generar y compilar un módulo WASM en el navegador tiene latencia y tamaño. Ese coste solo se amortiza si el bloque traducido se ejecuta muchas más veces que el coste de producción de la traducción. La precisión de los flags de condición y de los accesos desalineados es otro coste: son las zonas donde una traducción suele divergir del intérprete.

**Decisión (D5 CONFIRMADA, 2026-11-27):** el intérprete es la estrategia de V1 y V3; la recompilación a WASM queda como fase posterior condicionada a un benchmark y no como decisión pendiente. Diseñar el intérprete para que la semántica esté separada del despacho, de modo que un traductor posterior pueda reutilizar la misma representación sin reescribir la arquitectura. No hay que construir el traductor para descubrir si hace falta.

---

## 9. Tabla maestra y primer hito

| Opción | Coste | Velocidad | Complejidad | Decisión para el hito |
|---|---|---|---|---|
| A32/Thumb frente a AArch64 | Medio | Media | Alta | **CONFIRMADA (D1)**: A32 + Thumb primero; AArch64 después |
| Despacho con tabla de funciones | Medio | Media-alta | Media | Adoptar |
| Decodificación previa en bloques | Alto | Alta | Alta | Diferir |
| Tabla de dos niveles | Medio | Alta | Media | Adoptar |
| Banco vectorial simple | Bajo | Alta | Baja | Adoptar |
| Bancos por modo | Medio | Media | Alta | Diferir |
| Memoria plana + regiones | Bajo | Alta | Baja | Adoptar |
| MMU con tablas y caché | Alto | Media-alta | Alta | Diferir |
| Interceptación por dirección | Bajo | Alta | Baja | Adoptar |
| Puente a host por lotes gruesos | Medio | Media-alta | Media | Adoptar |
| Recompilación dinámica a WASM | Alto | Alta solo en bucles | Alta | D5 CONFIRMADA: fase posterior condicionada a benchmark (no en V1/V3) |

**Primer hito recomendado (ARMv7, A32 + Thumb, intérprete):** un intérprete funcional capaz de ejecutar un pequeño programa de prueba y de invocar al menos una función del host por interceptación de dirección. Cubrir primero las familias que desbloquean ese programa: movimiento y aritmética lógica y aritmética sencillas con sus banderas, saltos incondicionales y condicionales, comparaciones, carga y almacenamiento de palabras y bytes con direccionamiento inmediato y por registro, y las formas Thumb de 16 bits correspondientes. Dejar para una segunda pasada los prefijos y operandos Thumb-2 de 32 bits, el coprocesador CP15, el manejo de excepciones y modos, los registros bancados, NEON y las instrucciones de sistema. Sin MMU completa, sin modos privilegiados reales, sin recompilación a WASM (D5) y con un solo hilo cooperativo (D6). El criterio de éxito es la corrección del subconjunto cubierto y la claridad de la separación entre semántica, despacho y puente al host, no la velocidad.

**Decisiones pendientes (ABIERTA):**

1. **A32/Thumb frente a AArch64** —_CONFIRMADA (D1)_: ARMv7 con A32 + Thumb primero, AArch64 como meta posterior; ya no es una decisión abierta.
2. **Representación intermedia definitiva** —_ABIERTA_: tabla de funciones ahora, posible representación de bloques después.
3. **Política de traducción de memoria** —_ABIERTA_: lista de regiones ahora, MMU completa solo si aparece un caso de uso real.
4. **Umbral de recompilación** —_CONFIRMADA (D5, 2026-11-27)_: intérprete para V1 y V3; la recompilación a WASM es fase posterior condicionada a un benchmark, no una decisión pendiente.

---

## 10. Fuentes e incertidumbre

Fuentes consultadas (documentación conceptual, sin código):

* ARMv7-A/R Architecture Reference Manual, ARM DDI 0406B — densidad de código Thumb, accesos alineados y coprocesador CP15: `https://www.cs.utexas.edu/~simon/378/resources/ARMv7-AR_TRM.pdf`
* ARM Architecture Reference Manual ARMv8-A, ARM DDI 0487B.a — relación entre registros AArch32 y AArch64, campos RES0/RAZ: `https://cs140e.sergio.bz/docs/ARMv8-Reference-Manual.pdf`
* Go Wiki: WebAssembly — paquete principal, archivo de soporte del mismo versión, puerto WASI: `https://go.dev/wiki/WebAssembly`
* Resúmenes conceptuales facilitados en el encargo: touchHLE (JIT para la app, frameworks reimplementadas, nunca 64 bits), arm64js (intérprete AArch64 con MMU, TLB, GICv3, temporizador, UART, virtio y PCIe), arm64-jit-vm-wasm (traducción hecha por el host porque un módulo WASM no puede JIT), unicorn-wasm (QEMU, GPLv2).

**Incertidumbre:**

* No se pudo ejecutar la búsqueda previa obligatoria: el script indicado y el alternativo no existen y el directorio de investigación está vacío.
* La arquitectura objetivo ya está confirmada (D1: 32 bits primero, 64 bits después); siguen sin fijarse la fecha y el alcance exacto de la meta AArch64.
* No se han medido costes reales en el navegador: todas las comparaciones de velocidad son cualitativas y derivadas de la estructura conceptual de cada opción.
* No se ha verificado el comportamiento concreto de las llamadas bloqueantes desde `syscall/js` más allá de lo documentado; la recomendación de usar un puente cooperativo es preventiva.
