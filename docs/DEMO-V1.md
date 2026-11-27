# Demo V1: «Suma verificada con rama y registro de resultado»

> **Resumen.** Este documento especifica, en términos conceptuales y sin código,
> el primer programa propio que debe ejecutar el emulador en el hito V1. La demo
> cargará una imagen mínima, inicializará registros, realizará una suma, comparará
> el resultado contra un umbral, tomará una rama condicional, escribirá dos
> palabras en un área de memoria, dejará un valor observable en un símbolo e
> invocará una función del host por interceptación de dirección. Todo el estado
> que produce debe ser visible en el debugger (registros, volcado y registro de
> eventos). Respeta D1–D6 (CONFIRMADA): D5 fija el intérprete para V1/V3 y D6 un
> solo hilo cooperativo. No contiene nímonemónicas concretas, codificaciones de
> opcode ni documentos en formato JSON.

---

## 1. Delimitación

**Entra:** qué hace la demo, la secuencia conceptual de operaciones, el estado
final esperado de registros y memoria, los símbolos que expone, la traducción de
ese estado a la pantalla del debugger, los criterios de aceptación y la tabla
operación → efecto observable.

**No entra:** la codificación binaria de las instrucciones, los valores de los
opcodes, la sintaxis del formato de bundle, la implementación de los paquetes
`core`, `cpu` y `loader`, la recompilación a WASM (D5, diferida a benchmark) ni
los hilos/workers (D6, diferidos), la carga de IPA reales y cualquier código de
proyectos externos.

**Cobertura previa:** se intentó la búsqueda obligatoria con
`python3 /home/leonisauro/Develop/Research/search_research.py --fuzzy "demo V1 emulador iOS A32 Thumb debugger"`,
que falló con `No such file or directory`. El directorio alternativo
`/home/rocky/Develop/Research` está vacío (sin `INDICE.md`). No hay investigación
previa que citar ni duplicar. Para alinear vocabulario se leyeron solo documentos
propios: `CPU.md`, `ESTADO.md`, `PLAN-TESTS.md` e `INDICE.md`.

---

## 2. Decisión conceptual: una demo pequeña pero exhaustiva

La demo no persigue realismo de aplicación: persigue **ejercitar el subconjunto
A32/Thumb del primer hito y dejar una huella inequívoca en el debugger**. Por eso
cada operación elegida tiene un efecto observable distinto. Se omite cualquier
instrucción cuyo efecto no pueda verse en registros, memoria, banderas o log;
eso descarta instrucciones de sistema, coprocesador, excepciones y SIMD, todas
fuera del primer hito según `CPU.md` y `PLAN-TESTS.md`.

El programa cabecera es A32, con una porción en forma Thumb de 16 bits para que
el bucle de decodificación demuestre que selecciona la tabla correcta. El cambio
de modo se logra por un salto hacia una dirección marcada como destino Thumb; no
se inventa una instrucción de cambio de estado de sistema. La ejecución termina
de forma cooperativa en un punto de parada declarado, sin recurrir a hilos ni a
esperas bloqueantes, como exige D6 (un solo hilo cooperativo).

**Valor semilla:** dos operandos pequeños y positivos, uno mayor que el umbral
para que la rama tomada sea predecible. Se eligen 7 y 5 como entradas, 10 como
umbral y 170 como literal de relleno. Ninguno de estos números depende del reloj
ni del azar, de modo que el mismo estado final se obtiene en nativo, `wasip1` y
navegador.

---

## 3. Qué hace la demo, paso a paso (vocabulario conceptual)

1. **Arranque.** El cargador mapa los segmentos de la imagen propia, coloca el
   contador de programa en el punto de entrada declarado y el motor pasa al
   estado de ejecución. El diagnóstico debe registrar el evento de entrada
   alcanzada.
2. **Inicialización de registros.** Se asignan valores inmediatos a tres
   registros de propósito general: dos operandos (7 y 5) y un acumulador puesto
   a cero. El resto de registros quedan a cero para que la instantánea sea
   determinista.
3. **Aritmética con banderas.** Se suma el contenido de los dos operandos y el
   resultado (12) se deposita en el acumulador. La operación actualiza los cuatro
   bits de condición: con 12 no hay desbordamiento, no hay acarreo, no es cero y
   no es negativo.
4. **Comparación.** Se compara el acumulador contra el umbral 10 mediante una
   resta que no guarda el resultado, solo actualiza banderas. El valor 12 es
   mayor que 10: se marca «sin préstamo» y «no cero», con signo positivo.
5. **Salto condicional.** Se evalúa la condición «mayor que» combinando los bits
   de comparación. Al cumplirse, el contador de programa se redirige a la rama
   alta; al no cumplirse, continuaría en secuencia. La rama alta es la que debe
   ejecutarse en esta demo.
6. **Cambio a la porción Thumb.** El destino de la rama alta está marcado como
   código Thumb de 16 bits. A partir de ahí el intérprete consulta la tabla plana
   de 16 bits, no la tabla de dos niveles de A32.
7. **Escritura en memoria.** En la rama alta se almacenan dos palabras alineadas
   en el área de resultados: el valor del acumulador (12) en la primera posición
   y el literal 170 en la segunda. Los accesos son dentro de una región
   escribible declarada, sin trap de límites.
8. **Publicación del resultado.** Se escribe el valor 12 en la dirección asociada
   al símbolo de resultado, distinta del área de resultados, para que el
   debugger pueda mostrar dos zonas con valores complementarios.
9. **Llamada al host por interceptación.** Se transfiere el control a una
   dirección marcada como punto de entrada HLE. El núcleo no ejecuta los bytes de
   esa dirección: emite un evento hacia el adaptador con el argumento leído del
   acumulador y una sola transición de vuelta. El host registra el evento en el
   log.
10. **Parada.** Un salto incondicional sitúa el contador de programa en el punto
    de finalización declarado; el motor pasa a estado de pausa cooperativa. El
    debugger congela ahí la instantánea final.

La secuencia anterior está diseñada para que cada familia del primer hito quede
representada al menos una vez: transferencia inmediata, aritmética, comparación,
salto condicional, salto incondicional, carga/almacenamiento de palabra, forma
Thumb de 16 bits e interceptación por dirección.

---

## 4. Estado final esperado

Los valores se expresan en decimal salvo que se indique lo contrario. Todas las
palabras son de 32 bits (D1). La instantánea es la misma en los tres destinos
(D2): no hay campos dependientes de temporización.

| Elemento | Valor esperado al llegar a la pausa |
| --- | --- |
| Operando uno | 7, sin modificaciones posteriores |
| Operando dos | 5, sin modificaciones posteriores |
| Acumulador | 12, resultado de la suma |
| Registro temporal de la rama | 170, literal usado en la segunda escritura |
| Resto de registros de propósito general | 0 |
| Contador de programa | Dirección del punto de finalización declarado |
| Bit de signo (N) | 0 |
| Bit de cero (Z) | 0 |
| Bit de acarreo/préstamo (C) | 1, «sin préstamo» tras la comparación |
| Bit de desbordamiento (V) | 0 |
| Área de resultados, primera palabra | 12 |
| Área de resultados, segunda palabra | 170 |
| Palabra asociada al símbolo de resultado | 12 |
| Contador de eventos HLE | 1, exactamente una interceptación |
| Estado del motor | PAUSA, con entrada alcanzada ya registrada |

**Nota sobre los bits:** la condición de salto se evalúa con los bits tal como
quedaron después de la comparación; la suma anterior no debe «filtrar» sus Propios
bits al salto. Si el debugger muestra C=0 en la pausa, hay una divergencia entre
la semántica de comparación y la de salto y el caso falla aunque el valor 12 sea
correcto.

---

## 5. Símbolos que debe exponer

Los símbolos se clasifican en tres categorías, coherentes con
`PLAN-TESTS.md`: resueltos por la imagen, provistos por el host y huecos
intencionados. El debugger debe poder enumerarlos con su categoría, no solo con
su dirección.

| Símbolo | Categoría | Papel en la demo |
| --- | --- | --- |
| `entrada` | Resuelto por la imagen | Dirección del punto de entrada A32 |
| `area_resultados` | Resuelto por la imagen | Base de la región donde se escriben las dos palabras |
| `umbral` | Resuelto por la imagen | Ubicación del valor 10 usado en la comparación |
| `resultado` | Resuelto por la imagen | Palabra final con el valor 12 |
| `fin` | Resuelto por la imagen | Dirección del punto de parada |
| `registrar` | Provisto por el host | Punto de interceptación HLE; recibe el acumulador |
| `notificar` | Hueco intencionado | Se declara pero no se invoca; debe aparecer como laguna, no como fallo |

El símbolo `notificar` existe para verificar el criterio de «sin fallos
silenciosos»: el panel de diagnóstico debe listarlo como llamada no
implementada, demostrando que el cargador distingue un hueco declarado de un
símbolo ausente por error. La demo no lo llama; si lo llamara, el evento de error
sería distinto del evento normal de interceptación.

---

## 6. Traducción a pantalla

La demo solo se considera «visible» si el launcher y el debugger muestran el
mismo estado que la instantánea del núcleo (D4 y criterio 6 de V1 en
`PLAN-TESTS.md`). La representación es la misma en el navegador y en el arnés
`wasip1`; en el navegador se convierte a píxeles y en `wasip1` se compara por
volcado y huella.

**Panel de registros.** Debe mostrar los registros de propósito general con sus
valores finales, el contador de programa apuntando a `fin` y los cuatro bits de
condición. Los valores que cambiaron (acumulador, temporal, contador de programa
y C) deben distinguirse visualmente de los que quedaron a cero, para que la
lectura de la traza sea inmediata.

**Volcado de memoria.** Debe mostrar una ventana que incluya `area_resultados` y
`resultado`, con las palabras 12, 170 y 12 en sus direcciones, y una indicación
de que la región es escribible. La dirección debe presentarse de forma
comprensible, sin exigir al lector que reconozca un formato de bundle.

**Registro de eventos / log.** Debe contener, en orden: entrada alcanzada, salto
a la rama alta, selección de tabla Thumb de 16 bits, dos escrituras de palabra,
publicación del símbolo, interceptación HLE con su argumento y parada
cooperativa. Además debe listar `notificar` como laguna declarada. El log es la
prueba de que la rama condicional tomó el camino esperado; sin él, un valor 12 en
memoria podría haberse obtenido por otra vía.

**Panel de símbolos.** Debe enumerar los siete símbolos de la sección 5 con su
categoría y su dirección o marca de hueco.

**Coherencia.** El estado mostrado en pantalla debe ser el mismo que produce la
instantánea determinista del contrato de CPU para esta demo. Si el frame es
correcto pero el debugger muestra registros distintos, V1 no está terminado.

---

## 7. Operación → efecto observable

| Operación conceptual | Efecto observable inmediato | Dónde se verifica |
| --- | --- | --- |
| Carga y salto al punto de entrada | Evento «entrada alcanzada»; contador de programa fuera de cero | Log y panel de registros |
| Transferencia inmediata a dos operandos y acumulador | Registros toman 7, 5 y 0 | Panel de registros |
| Suma de los operandos | Acumulador pasa a 12; N=Z=C=V=0 tras la suma | Panel de registros |
| Comparación contra el umbral | C pasa a 1, Z=0, sin cambiar registros de datos | Panel de registros |
| Salto condicional «mayor que» | Contador de programa apunta a la rama alta | Log y panel de registros |
| Selección de tabla Thumb de 16 bits | Evento de cambio de decodificación; ejecuta la rama sin error | Log |
| Almacenamiento de la primera palabra | Valor 12 en la primera posición de `area_resultados` | Volcado de memoria |
| Almacenamiento del literal | Valor 170 en la segunda posición de `area_resultados` | Volcado de memoria |
| Escritura en el símbolo de resultado | Valor 12 en `resultado` | Volcado y panel de símbolos |
| Interceptación por dirección | Evento HLE con argumento 12; contador de eventos HLE=1 | Log |
| Declaración del símbolo hueco | `notificar` aparece como llamada no implementada | Panel de símbolos y diagnóstico |
| Salto al punto de finalización | Contador de programa en `fin`; motor en PAUSA | Panel de registros y log |

---

## 8. Criterios de aceptación verificables

1. La imagen de la demo se carga y el diagnóstico reporta el evento de entrada
   alcanzada en los tres destinos (nativo, `wasip1`, navegador).
2. La secuencia llega a la pausa cooperativa sin traps de memoria, sin opcodes no
   cubiertos y sin bucles infinitos, dentro del presupuesto de pasos previsto.
3. Los registros finales coinciden con la sección 4, incluidos los cuatro bits de
   condición; en particular C=1 y V=0.
4. El volcado de memoria coincide con la sección 4: 12, 170 y 12 en sus
   direcciones, sin escrituras fuera de las regiones declaradas.
5. El contador de eventos HLE es exactamente 1 y el argumento registrado es 12.
6. El panel de registros, el volcado y el log muestran los mismos valores que la
   instantánea determinista del núcleo para esta demo.
7. El log contiene la secuencia completa de hitos de la sección 6, en orden.
8. Los siete símbolos aparecen con su categoría y `notificar` se reporta como
   hueco intencionado, sin provocar un fallo silencioso.
9. El mismo volcado/huella se obtiene en nativo y en `wasip1`, y la huella de
   frame del navegador coincide con el volcado de `wasip1`.
10. El puerto 8765 sirve la página y la verificación HTTP devuelve `200` con
    tamaño mayor que cero antes de dar por visible la demo.
11. Ningún comando de verificación pesada se ejecuta sin el prefijo
    `tcr -r 16M -c 2 -H 256M -m 512M -s 2G`.
12. El informe de cierre refleja D5 y D6 como confirmadas (intérprete y hilo
    cooperativo) y no incluye código externo ni IPA de terceros.

---

## 9. Riesgos y límites conocidos

- La correctitud de los bits de condición es el punto más frágil: una
  comparación que reutilice los bits de la suma daría C=0 y el salto tomaría la
  rama equivocada, con un valor final distinto. Es el primer caso a aislar si la
  demo falla.
- La transición A32 → Thumb es el segundo punto frágil: si el intérprete sigue
  consultando la tabla de dos niveles, las medias palabras se decodificarán como
  instrucciones A32 y el estado divergirá. El evento de selección de tabla en el
  log sirve para diagnosticarlo.
- No se ha ejecutado ningún comando de compilación o test de esta demo: los
  paquetes `cpu`, `loader` y `platform` están previstos y la especificación es
  documental. Este documento fija expectativas, no afirma que ya se cumplen.
- D5 está CONFIRMADA: la demo se especifica contra el contrato de CPU y se
  ejecuta con el intérprete en V1/V3; la recompilación a WASM queda como fase
  posterior condicionada a un benchmark, sin reescribir estas expectativas.
  D6 está CONFIRMADA: la parada es cooperativa, en un solo hilo, sin paralelismo.

---

## 10. Evidencia documental de este entregable

Fuentes leídas, todas del propio proyecto: `CPU.md` (subconjunto del primer
hito, tablas de decodificación y banco de registros), `ESTADO.md` (fases y
paquetes previstos), `PLAN-TESTS.md` (vectores dorados, paridad y criterios de
aceptación V1) e `INDICE.md` (convenciones y estado de decisiones). No se leyó
código de `core`, `cpu` ni `loader`, ni código externo, ni se clonó repositorio.
La verificación de este entregable es documental: `wc -l docs/DEMO-V1.md` debe
ser al menos 90 y `head -n 12 docs/DEMO-V1.md` debe mostrar el título y el
resumen. Sus salidas literales se reportan en el mensaje de cierre.
