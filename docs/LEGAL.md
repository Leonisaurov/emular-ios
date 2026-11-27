# LÍMITES LEGALES, ÉTICOS Y DE LICENCIAS

Resumen. Este documento fija, en conceptos y sin código, la frontera entre lo que
el proyecto puede incorporar y lo que queda fuera. No es un dictamen jurídico:
señala criterios internos, datos que hay que verificar y puntos que exigirían
consulta legal. Desarrolla los límites ya enunciados en `VISION.md:64-73` y en
`README.md:60-74`, y gobierna la decisión D3 (`DECISIONES.md:12`): demos propias
primero, IPA reales diferidas, solo software obtenido legalmente. Aplica a todo
frente, subagente, dependencia y revisión, sin excepción silenciosa.

## 0. Cómo leer este documento

| Marca | Significado |
| --- | --- |
| `[CRITERIO]` | Regla interna del proyecto. Se aplica ya, sin debate jurídico. |
| `[VERIFICAR]` | Hecho factual (versión de licencia, procedencia, permiso) que debe constar por escrito antes de actuar. |
| `[CONSULTA]` | Cuestión que requeriría criterio legal externo. Este documento no la resuelve y deja la acción en suspenso. |

Nada de lo aquí escrito sustituye a asesoría legal ni constituye una conclusión
jurídica. Allí donde aparezca `[CONSULTA]`, la respuesta correcta es preguntar,
no decidir por defecto. Donde aparezca `[CRITERIO]`, la regla es de disciplina de
proyecto: puede ser más estricta que lo que una licencia permitiría, y eso es
intencionado.

## 1. Superficie permitida de información externa

El proyecto trabaja con descripciones de alto nivel: documentación pública de
formatos, artículos de arquitectura, FAQs y especificaciones. No clona
repositorios, no abre páginas con fragmentos de código y no lee ficheros de
código fuente de terceros. Esta restricción está en `AGENTS.md` y se aplica
también a proyectos con licencias permisivas: no es una duda sobre su licencia,
es una regla de procedencia `[CRITERIO]`.

Las ideas que ya constan en el corpus del proyecto (`IDEAS-EXTERNAS.md`,
`ARQUITECTURA.md`, `CPU.md`, `FRAMEWORKS.md`, `GO-WASM.md`) se han incorporado
como conceptos: HLE de frameworks en vez de kernel, separación entre CPU y
servicios, hooks de observación, MMIO mínimo, carga de app en vez de arranque de
sistema. Ese es el material utilizable. El código, los ficheros y la estructura
interna de esos proyectos no lo son.

## 2. Por qué no se copia código de terceros

La razón de fondo es la misma en todos los casos: copiar código ajeno cambia la
naturaleza de la obra que distribuimos y nos obliga a respetar licencias que el
proyecto no ha elegido. Además, este directorio no es repositorio git, así que
una incorporación accidental no quedaría rastreable por historial `[CRITERIO]`.

- **touchHLE — MPL-2.0** `[VERIFICAR]`. MPL-2.0 es copyleft débil por fichero:
  permite mezclar con código propio, pero los ficheros cubiertos y sus
  modificaciones deben permanecer bajo esa licencia y con su fuente disponible.
  Copiar un fichero, adaptarlo o trasladar su estructura al proyecto arrastraría
  esa obligación. Criterio: se toma la idea de HLE, nunca un fichero ni su diseño
  detallado. El alcance exacto de la obligación es `[CONSULTA]`.
- **arm64js — MIT** `[VERIFICAR]`. MIT es permisiva, pero exige conservar el
  aviso de copyright y el texto de licencia en copias o porciones sustanciales.
  Aun siendo legalmente más flexible, criterio del proyecto: no copiar código.
  Así se evita tanto la carga de atribución como la apariencia de derivación. La
  idea de intérprete AArch64 con MMU/TLB y MMIO se expresa con palabras propias.
- **Unicorn / QEMU — GPLv2** `[VERIFICAR]`, según consta en
  `IDEAS-EXTERNAS.md:56,225` y `CPU.md:229`. GPLv2 es copyleft fuerte: al
  distribuir una obra combinada que incorpora código GPL, la combinación queda
  bajo GPL y debe ofrecerse su fuente. El proyecto no puede aceptar esa
  condición para su núcleo. Se toma solo el vocabulario conceptual de hooks; no
  se enlaza, no se compila y no se empaqueta el motor. Los umbrales exactos de
  qué cuenta como obra combinada son `[CONSULTA]`.
- **Qiling — GPLv2** y **Darling — GPLv3** `[VERIFICAR]`, citados en
  `IDEAS-EXTERNAS.md:59,62,160-161`. Misma regla: arquitectura en capas y
  cargador conceptual sí; código, licencia y dependencias no.
- **Corellium y cualquier otro producto comercial** `[VERIFICAR]`. Modelo privado y
  sin licencia de reimplementación concedida: no se replica su oferta ni se
  usan sus nombres como si fuera parte del proyecto. La política de dependencias
  GPL sigue como pregunta abierta en `GO-WASM.md:102,152`.

La versión exacta de cada licencia y su aplicación a un fichero concreto son
datos a verificar en el momento; este documento no los certifica `[CONSULTA]`.

## 3. Tomar ideas frente a derivar una obra

Una **idea** es el principio, el enfoque o la interfaz conceptual: «separar la
CPU de los servicios que la app invoca», «exponer puntos de parada por
instrucción», «guardar y restaurar el estado lógico». Se escribe con palabras
propias a partir de una descripción pública o de la especificación, y se
decide de forma independiente `[CRITERIO]`.

Una **obra derivada** aparece cuando se traslada la expresión ajena: estructura
de ficheros y módulos, orden y denominación de funciones, comentarios,
constantes, tablas internas o decisiones de detalle que solo se conocen leyendo
el fuente. Reescribir línea a línea no cambia necesariamente esa naturaleza
`[CONSULTA]`; por eso no se intenta.

Regla práctica del proyecto `[CRITERIO]`: si para escribirlo hace falta mirar el
fichero de terceros, está demasiado cerca y no se escribe; si se puede escribir
desde la especificación pública y el razonamiento propio, es trabajo nuestro.
En caso de duda se pregunta y se documenta la duda en este fichero.

Otras figuras (patentes, secretos empresariales, términos contractuales de una
tienda) son distintas del copyright y no se evalúan aquí `[CONSULTA]`. El
proyecto se limita a especificaciones publicadas y a diseño propio; no hace
limpieza de patentes.

## 4. Assets, fuentes, iconos y firmas de Apple

No se incluyen recursos gráficos ni tipográficos de Apple: logotipo, iconos de
iOS, arte de pantalla de inicio, capturas del sistema, badges de App Store,
tipografías SF Pro/San Francisco, sonidos del sistema ni ilustraciones extraídas
de un dispositivo `[CRITERIO]`. Son material protegido y, además, su presencia
sugeriría respaldo oficial. Se usan fuentes del sistema del navegador o fuentes
web con licencia verificada (por ejemplo bajo licencia libre de fuentes), iconos
propios en SVG y sonidos generados por el proyecto `[VERIFICAR]`.

Tampoco se incluyen firmas de código, certificados de firma, perfiles de
aprovisionamiento, entitlements, claves, SHSH, firmware, imágenes de sistema ni
binarios del SDK de Apple `[CRITERIO]`. No se emula la cadena de arranque y no se
intenta arrancar iOS real; el HLE se limita a servicios de userspace propios.

Mencionar «iPhone» o «iOS» como materia del proyecto es uso descriptivo según el
criterio actual `[CRITERIO]`, siempre sin logos ni frases que indiquen
afiliación, patrocinio o aprobación. El límite exacto del uso de marcas ajenas
requiere consulta legal `[CONSULTA]`.

## 5. Qué se puede distribuir de nuestro código

Se puede distribuir el código Go escrito aquí, el módulo WASM generado a partir
de él, esta documentación, los manifiestos de demo propios (formato
`id`, `bundle`, `version`, `entry`, `segments`, `simbolos`), los vectores y tests
escritos por el proyecto y los recursos visuales originales `[CRITERIO]`.

La licencia bajo la que se publicará el código propio **no está decidida**: no
se inventa una licencia por defecto (ni MIT, ni MPL, ni GPL) y su elección
requiere acuerdo explícito `[CONSULTA]`. Mientras tanto, el código se mantiene
como obra propia sin incorporar ficheros de terceros, de modo que publicarlo no
obliga a publicar código ajeno.

Cualquier dependencia externa que se añada se registra por escrito con nombre,
versión, URL, licencia y fecha de consulta; las de copyleft fuerte se escalan
antes de aceptarlas `[CRITERIO]`. La procedencia no se da por supuesta por no
haber historial git.

## 6. IPA cifrados y por qué quedan diferidos

Un IPA de App Store llega cifrado con FairPlay. Para analizarlo haría falta
descifrarlo, lo que normalmente implica eludir una protección técnica y/u
obtener claves de un dispositivo; sortear esa protección puede estar prohibido
incluso cuando se posee legalmente la app `[CONSULTA]`. Los términos que rigen
la app descargada tampoco garantizan derecho a redistribuirla `[VERIFICAR]`.

Por ello D3 mantiene los IPA reales como objetivo diferido `[CRITERIO]`: el
proyecto no incluye herramientas de descifrado, claves, instrucciones para
eludir FairPlay ni binarios cifrados; no sube IPA de usuarios a ningún servidor;
y sus demos son manifiestos legibles, no imágenes protegidas. La eventual
posibilidad de que un usuario aporte localmente un IPA obtenido legalmente y ya
descifrado no habilita nada por sí sola: antes de soportarlo hace falta revisión
legal explícita `[CONSULTA]`.

## 7. Tabla material / permitido / condición

| Material | Permitido | Condición |
| --- | --- | --- |
| Ideas y conceptos de alto nivel documentados en `docs/` | Sí | Sin código, sin estructura interna copiada; atribuir como idea, no como fuente de texto. |
| Código de touchHLE (MPL-2.0) | No | Copyleft por fichero; solo la idea HLE. Detalle de obligaciones: `[CONSULTA]`. |
| Código de arm64js (MIT) | No | Permisiva, pero exige aviso; criterio de procedencia del proyecto. |
| Código de Unicorn / QEMU / Qiling (GPLv2) | No | Copyleft fuerte; se toma el vocabulario de hooks, nunca el motor. |
| Código de Darling (GPLv3) | No | Copyleft fuerte y escala ajena al HLE. |
| Modelo o nombre de Corellium u otros productos comerciales | No | Sin licencia de reimplementación; no presentarlo como parte del proyecto. |
| Documentación pública de formatos (Mach-O, ARM, WASM) | Sí | Citar URL y fecha; no copiar párrafos sustanciales; sin abrir código. |
| Código Go y WASM propios | Sí | Licencia de salida pendiente de decisión `[CONSULTA]`; sin ficheros ajenos dentro. |
| Demos propias y manifiestos JSON | Sí | Generados por el proyecto; sin datos extraídos de apps de terceros. |
| SVG, CSS y audio originales del proyecto | Sí | Creados aquí; sin trazas de recursos de Apple. |
| Fuentes del sistema o fuentes web con licencia libre | Sí | Verificar licencia de la fuente y conservar lo que exija `[VERIFICAR]`. |
| Fuentes, iconos, logos y capturas de Apple | No | Material protegido y señal de respaldo oficial. |
| Menciones descriptivas de «iOS» / «iPhone» | Sí, con cautela | Sin marcas gráficas ni lenguaje de afiliación; alcance exacto `[CONSULTA]`. |
| Certificados, firmas, entitlements, perfiles | No | No se emula firma ni arranque de iOS. |
| Firmware, imágenes de sistema, SHSH, claves | No | Fuera del diseño HLE y del alcance permitido. |
| IPA cifrado de App Store (FairPlay) | No | D3 diferido; sin descifrado, claves ni distribución. |
| IPA descifrado aportado por un usuario | No, por ahora | Solo uso local hipotético; requiere revisión legal previa `[CONSULTA]`. |
| Cabeceras o bibliotecas del SDK de Apple | No | Reimplementar la interfaz desde especificación pública. |
| Dependencias Go / módulos de terceros | Condicionado | Licencia y procedencia registradas; copyleft fuerte escalado antes de aceptar. |
| Vectores de test propios | Sí | Generados por el proyecto; sin binarios cifrados ni dependencias externas. |
| Vectores de test de terceros | Condicionado | Licencia clara, atribución si procede; preferir siempre vectores propios. |
| IPA de archivo de `nothinglabs/ios_legacy` (`from_developer/`) | No se incorpora | Analizado en local el 2026-11-27 (`docs/IPA-REFERENCIA.md`); sin licencia explícita y con restricción «personal/archival, not for commercial distribution». No se copia al repo, no se distribuye ni se usa como fixture; se cita solo la URL. |

## 8. Checklist antes de añadir cualquier archivo externo

1. ¿Es necesario? Se prefiere reimplementar desde la especificación antes que
   incorporar el fichero ajeno `[CRITERIO]`.
2. ¿De dónde sale? Anotar URL, autor, fecha de consulta y licencia exacta en
   este documento o en el registro de procedencia `[VERIFICAR]`.
3. ¿Es código, dato, imagen, fuente, binario o test? Clasificarlo por escrito.
4. ¿Pertenece a la lista prohibida del apartado 2? Si es touchHLE, arm64js,
   Unicorn, QEMU, Qiling, Darling o un producto comercial, se detiene aquí.
5. ¿Se ha abierto su código fuente para escribirlo? Si sí, se descarta la
   aportación y se documenta el incidente `[CRITERIO]`.
6. ¿La licencia exige atribución, conservar avisos o publicar fuente? Si la
   condición afecta a la distribución de nuestro código, se escala `[CONSULTA]`.
7. ¿Contiene material de Apple (marcas, fuentes, iconos, firmas, claves,
   firmware, capturas)? Si sí, se detiene aquí.
8. ¿Contiene cifrado, DRM, claves o ayuda para eludirlos? Se detiene aquí.
9. ¿Puede el fichero reinterpretarse como derivación de un fuente ajeno aplicando
   la regla del apartado 3? Si hay duda, se detiene y se pregunta.
10. ¿Encaja con D1–D4 y con la fase actual? Un fichero AArch64 o de IPA real no
    entra en el hito 32-bit con demos propias.
11. ¿Se ha registrado la decisión con comando y salida verificables y la ha
    revisado otro frente? Sin evidencia, no se considera incorporado.
12. ¿Sigue pareciendo correcto tras la revisión? Si alguien duda, gana la duda:
    no se añade «por si acaso».

## 9. Cuestiones abiertas

- Licencia de publicación del código propio: sin decidir `[CONSULTA]`.
- Política de dependencias GPL: abierta en `GO-WASM.md:152` `[CONSULTA]`.
- Alcance exacto del uso descriptivo de marcas de Apple `[CONSULTA]`.
- Soporte futuro de IPA aportados por el usuario, con D3 todavía diferido
  `[CONSULTA]`.
- Versiones exactas de las licencias citadas, verificadas en el momento de
  cualquier decisión `[VERIFICAR]`.

Este documento se actualiza cuando cambia una de esas respuestas o cuando
aparece un tipo de material nuevo; nunca se actualiza para relajar una regla
sin dejar constancia de quién la relajó y con qué fundamento.
