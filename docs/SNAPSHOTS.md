# Snapshots del emulador (save states)

Captura y restauración del estado completo de una máquina emulada. Diseñado
como sistema general del motor (`maquina`), no para una app concreta: sirve
para cualquier IPA o demo que el emulador ejecute.

## Inventario del estado

| Componente | ¿Se captura? | Dónde |
| --- | --- | --- |
| Registros ARM (R0–R15) y CPSR | sí | sección `registros` |
| Modo Thumb/A32, ITSTATE, pila de sombra de LR, marco HLE | sí | sección `cpu` |
| Banco VFP (s0–s63/d0–d31) y FPSCR modelado (NZCV) | sí | sección `cpu` |
| Registros y PC de la CPU AArch64 | sí | sección `cpu64` |
| Memoria emulada completa (código, pila, heap de la app, objetos ObjC) | sí | sección `memoria` |
| Heap simulado y metadatos del asignador (mapa, clases, índice, rotos) | sí | sección `maquina` |
| Estado HLE/UIKit/OpenGL software (`EstadoHLE`) | sí | sección `hle` |
| Estado Objective-C (clases, instancias, objetos, selectores, defaults) | sí | sección `hle` |
| Hilos y sincronización | no aplica | el emulador es de un solo hilo cooperativo (D6); no hay mutexes en el estado emulado |
| Timers y eventos pendientes (NSTimer, colas, marcos anidados, completions) | sí | `hle` y `maquina` |
| Reloj emulado (pasos, cuadros, ms por cuadro, desfase) | sí | sección `reloj` |
| Estado de entrada (toques en cola, gestos activos, acelerómetro, giro, coordenadas) | sí | sección `maquina` |
| Estado de gráficos (framebuffer, profundidad, texturas, VBOs, matrices, pilas) | sí | sección `hle` |
| Audio | no aplica | el emulador no tiene backend de audio todavía |
| Archivos virtuales y posiciones de lectura (`FILE*` del HLE) | sí | sección `hle` (`Archivos`) |
| Preferencias (NSUserDefaults en memoria) | sí | sección `hle` (`Defaults`) |
| Estado de ejecución y excepciones (Estado, terminada, último error) | sí | sección `maquina` |
| Enlace dyld perezoso (trampolinas, ligadas, enlaces, resoluciones) | sí | sección `maquina` |

### Lo que no se captura (y por qué)

- **Recursos del host**: ganchos nativos (funciones Go instaladas con
  `InstalarGancho`), el backend gráfico del host (`backendSesion`), la función
  de respaldo del sandbox (`enlazarRespaldo`). No son estado emulado y no son
  serializables; el host los mantiene al restaurar.
- **Cachés reconstruibles**: caché de decodificación de la CPU, cachés de
  símbolos/stubs del HLE, caché de índices de niveles, scratch de dibujo
  (triángulos, spans, vértices del cuadro), métricas de trama pendientes.
  Se reinician al restaurar; se recalculan solas.
- **Trazas de diagnóstico**: eventos del `RegistroEventos` y la lista de SVC
  recientes. Son observabilidad, no estado; las pruebas comparan estado, no
  traza.
- **Ficheros del sandbox**: las preferencias se persisten a disco por el HLE.
  El snapshot captura `Defaults` en memoria y **no reescribe el sandbox** al
  restaurar: el disco es persistencia externa del host y restaurar un snapshot
  no debe retroceder el mundo exterior. Si se quiere, el host puede copiar el
  sandbox junto al snapshot.
- **Configuración del proceso**: variables de entorno que cambian el
  comportamiento (`IOS_HEAP_*`, `IOS_TOUCH_COLA`, `IOS_GYRO`, `IOS_ACEL_NESTED`…).
  La meta guarda las efectivas (`config_host`) para avisar si se restaura en un
  proceso con otra configuración.

## Formato (`SNAP`, versión 1)

Autocontenido, little-endian:

```
cabecera  "SNAP" | version u16 | flags u16 | tamanoMemoria u32
sección   id u16 | flags u8 | reservado u8 | longitud u32 | payload
...
fin       id 0
```

- `flags` de sección: bit 0 = payload comprimido con zlib.
- La sección `meta` (id 1) va primero: JSON con versión, app, modo, pasos,
  cuadros, tiempo emulado, tamaño de memoria, **huella** del estado y
  configuración del host.
- La huella es `sha256` de las secciones sin comprimir, con su longitud por
  delante: identifica el estado con independencia de la compresión.
- Ids: 2 memoria, 3 registros, 4 cpu, 5 cpu64, 6 máquina, 7 hle, 8 reloj.
  Una build futura puede añadir secciones: las desconocidas se ignoran al
  leer, y la versión no soportada se rechaza con error explícito.
- Los valores se codifican con un codec por esquema (el tipo destino se
  conoce): varint para enteros, longitud+bytes para cadenas y slices,
  pares clave/valor para mapas en orden determinista, y structs campo a
  campo. Funciones, canales e interfaces se rechazan con error.
- Los campos no exportados de structs internos del modelo se restauran con
  `unsafe` (el formato es código de confianza del mismo proceso); nunca se
  serializan punteros del host.

### Medidas (IPA de referencia, memoria emulada de 68 MB)

- Snapshot del estado lleno (1,18G pasos): 28,3 MB con zlib nivel 9
  (IOS_SNAPSHOT_NIVEL). Antes de acotar la pila de sombra de LR eran 148 MB:
  esa pila acumulaba ~27,5M entradas (110 MB) y era el 80 % del blob.
- Estado temprano (100M pasos): 26,7 MB.
- Hub (50M pasos): 21 MB.
- La memoria emulada es poco compresible porque el heap de la app ya está
  lleno de datos vivos; el nivel de zlib apenas cambia el tamaño. El
  almacenamiento incremental por páginas queda justificado solo si el
  laboratorio necesita muchos checkpoints simultáneos: no es el caso (los
  resultados de los experimentos se miden en memoria y no se persisten).

### Compatibilidad

- Un snapshot vale para la **misma build** del emulador (mismo esquema de
  campos del codec). El formato está versionado y una versión desconocida se
  rechaza con error explícito, pero un cambio de esquema entre builds no se
  traduce: se regenera el checkpoint. La meta identifica la app (entrada,
  segmentos, modo), el tamaño de memoria y la configuración del host.

## Uso

En el arnés (`cmd/ipaejecutar`, con `IOS_REPL=1`):

```
snapshot save nombre      # captura (memoria + disco si hay directorio)
snapshot load nombre
snapshot list
snapshot delete nombre
snapshot info nombre
replay grabar|parar|guardar N|lista|borrar N|reproducir N
```

Directorio de persistencia: `IOS_SNAPSHOT_DIR` o
`~/Develop/.tmp/emular-snapshots`. Las secuencias de entradas se guardan como
`.replay` (JSON). El replay se programa por pasos de máquina y termina en el
marcador final grabado, de modo que repetirlo desde el mismo snapshot
reproduce exactamente la misma ejecución.

## Pruebas

`maquina/snapshot_test.go`:

- codec: ida y vuelta, determinismo, orden de mapas, rechazo de recursos del
  host;
- HLE: el estado restaurado recodifica byte a byte igual;
- determinismo con demos propias (`calcula`, `frameworks`, `hud`, `uikit3`):
  S → E+N → referencia → restaurar S → E+N → comparar memoria, registros, VFP,
  reloj, framebuffer y huella; tres restauraciones por demo;
- restaurar sobre una ejecución divergente no conserva estado posterior;
- dos instancias que llegan al mismo estado producen el mismo blob;
- persistencia en disco, versión desconocida y cabecera inválida.

## Límites conocidos

- El snapshot restaura el estado del modelo, no el de un backend gráfico
  externo (p. ej. el contexto WebGL de la build web): ese backend es recurso
  del host.
- No se preserva el aliasing entre punteros del modelo (cada puntero
  restaurado es una copia); el modelo no depende de compartir identidad.
- Restaurar exige el mismo tamaño de memoria (mismo IPA o demo).
