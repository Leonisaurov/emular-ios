# Fuentes públicas y fidelidad del emulador (2026-11-30)

Investigación con tres subagentes: (1) capturas y controles del juego, (2) ruta ARM32 local de aceleración/fin de nivel, (3) cómo deberían funcionar internamente UIKit/Core Motion/Bullet/GLES y contraste con el emulador. No se leyó código fuente externo ni se clonaron repositorios.

## 1. Cómo debe funcionar el juego (fuentes públicas)

- Sitio del autor, Manic Marble 3 (`https://nothinglabs.com/manicmarble3/`):
  «-Intuitive accelerometer-based control system», «-Optional touch-based control system»,
  «Choose the "calibrate" option to optimize the controls for how you prefer to hold your device»,
  «If you need to slow down quickly - pull your device straight back».
- Meta (mismo sitio): «Finish the current level in under the goal time to unlock the next one.»
- AppChatter (reseña 2009, `https://web.archive.org/web/20110910011514/http://www.appchatter.com/2009/03/app-review-manic-marble/`):
  «To beat a level you need to get to the end of the course in less time than the "Par" time limit»,
  «Simply turn your iPhone/iPod the direction you want the marble to go.»
- App Store (`https://apps.apple.com/us/app/manic-marble/id304071484`): «Powerful 3D graphics and physics engine provided by SIO2 Interactive», «Intuitive accelerometer-based control system».
- Capturas MM3 (App Store id 372907851, `itunes.apple.com/lookup?id=372907851`): HUD `Accel:`, `Time:`, `Goal:` (100/130), botón `Menu`; bola multicolor sobre rampas, sin pad visible. `Accel: Reverse` aparece en una captura.
- Conclusión: **el control real es el acelerómetro**; el toque es opcional y discutido. La meta es un umbral de tiempo para llegar al final del recorrido; excederlo no expulsa, deja el nivel siguiente bloqueado.

## 2. Cómo deberían funcionar las capas internas

- Apple, *Events (iOS)* (`https://developer.apple.com/library/archive/documentation/General/Conceptual/Devpedia-CocoaApp/EventHandlingiPhone.html`):
  «the application object gets (raw) touch events in its event queue, packages them as `UITouch` objects in `UIEvent` objects, and sends them to the window of the view in which the touch occurred»; cuatro fases (began/moved/ended/cancelled). `UIEvent` reutiliza el mismo objeto durante una secuencia.
- Apple/Core Motion (`https://developer.apple.com/documentation/coremotion/getting-raw-accelerometer-events`): «1.0 representing an acceleration of 9.8 meters per second (per second)». WWDC 2011 (`https://nonstrict.eu/wwdcindex/wwdc2011/423/`): `UIAcceleration` guarda **double**.
- Apple, `NSUserDefaults` (`https://web.archive.org/web/20140811203007/developer.apple.com/library/ios/DOCUMENTATION/Cocoa/Reference/Foundation/Classes/NSUserDefaults_Class/Reference/Reference.html`): «If the specified key does not exist, this method returns 0»; las apps registran defaults con `registerDefaults:`.
- Bullet 2.83 manual: fixed timestep 60 Hz (1/60), masas positivas = dinámicas, fuerzas acumuladas y limpiadas cada paso.
- GLES 1.x / Red Book: transformación → clip → **división por w** → viewport; `glOrtho` exige `left != right`, `bottom != top`.

## 3. Contraste con el emulador (fidelidad)

| Capa | Veredicto | Base local |
| --- | --- | --- |
| Ejecución del IPA (sio2/Bullet reales) | **Fiel**: no se falsifica el singleton ni los recursos | `maquina/`, `cpu/`, `docs/REGISTRO.md` |
| `UIAcceleration` | **Aproximado → corregido a double** (antes float32 y R1 con basura) | `maquina/dyld.go` (`x/y/z`, `DespacharEventoTemporizador`) |
| `NSUserDefaults` | **Corregido**: `registerDefaults` con `difficulty=3`, resto 0 (Apple) | `maquina/frameworks.go`, `maquina/dyld.go` |
| Touches UIKit | **Parcial**: ended/moved, sin began/cancelled ni `UIEvent` persistente; anidarlo corrompe el estado | `maquina/dyld.go` |
| Rasterizador GLES | **Aproximado**: sin texturas, sin z/w, encuadre por caja si proyección degenerada | `maquina/gl.go` |
| Física horizontal | **Abierta**: el vector llega al IMP, pero no se propaga al cuerpo | `docs/REGISTRO.md` |

## 4. Hallazgo local del subagentes sobre la ruta horizontal

- Callback `0x5C20`: filtro `nuevo = 0.6*viejo + 0.4*lectura`; escribe `window+0x1B8+0x14` (+0,+4,+8).
- `update_physics` `0x8DC4`: lee esa aceleración en `0x900C`, escribe `regulated_turn_accel` (0xBDEB4) y `regulated_vel_accel` (0xBDEB8).
- `0x9648..0x9698`: escala `body+0x140/+0x144/+0x148` por el doble devuelto en `R0/R1` por `bl 0x9F8EC`; **por eso importa la ABI double**.
- `integrateVelocities` `0x69B3C` es el único sitio que alimenta la velocidad `+0x100` desde `+0x1A4`.
- `level_end_check` `0x9CC8`: compara coordenadas con rango ±69 (`cmp #0x8A`) y escribe `_ballx/_bally`; dispara el alert vía `objc_msgSend` en `0x9E10..0x9FD8`.

## 5. Estado

La corrección de la ABI double y de `registerDefaults` está aplicada con tests; los tres estados y el PNG canónico (`42038`) se mantienen por defecto. Con todos los flags de fidelidad, la nueva ABI lleva a un error más adelante (`sio2StringCmp` en 0x3A5DC, ~18 M pasos): queda documentado como siguiente frente.

## 6. Regulador de velocidad: reconstrucción parcial (2026-12-23)

Desensamblado Thumb-2 de `0x6C180–0x6C560` con
`go run ./cmd/des web/ipa-ref/mm3freeipad.ipa 0x6C180 0x6C560 4 thumb`
(los literales se anotan por símbolo). Lo establecido con evidencia:

- **Calibración → ganancia**: `_calibmode` selecciona `_vel_offset` (0xAFF80):
  8→0,75 · 9→0,77 · 10→0,78 · 11→0,67 · 12→0,61 (`0x6C180–0x6C1CC`).
  En `start`, `_calibmode=8` y `_vel_offset=0,75`, como imprime el REPL.
- **Entrada**: el vector filtrado del acelerómetro llega por
  `_pvars+0x6C → … → window+0x1B8+0x14` (`0x6C224–0x6C236`). `_use_thumb_pad`
  (0x8FF10) conmuta a la ruta del pad táctil (`0x6C496+`).
- **Sensibilidad**: el vector se normaliza por el mayor de |x|,|y|
  (`vabs`/`vcmpe`/`vdiv`, `0x6C19E–0x6C210`) y una curva por tramos usa las
  constantes del pool `0x6C3A4–0x6C426` (0,14; 0,24; 0,37; 0,48; 0,58; 0,68;
  0,77; 0,78; 0,67; 0,61).
- **Salida**: la rama por `_calibmode` escribe `regulated_turn_accel`
  (0x911AC) y `regulated_vel_accel` (0x911B0) con combinaciones afines de la
  componente filtrada y `_vel_offset` (casos 8–12, `0x6C282–0x6C3A2`).
- **Saturación**: `regulated_vel_accel` se acota a una banda estrecha
  (`0x6C466–0x6C494`): por encima de C1 queda 0,55 (`0x3F0CCCCD`) y por debajo
  de C2 queda −0,65 (`0xBF266666`). `regulated_turn_accel` se acota con 0,35
  (`0x3EB33333`, `0x6C540–0x6C55A`).
- **Consumo**: `_throttle` (0x90170) se llena con `regulated_vel_accel`
  truncado (y doblado si es positivo) en `0x6C51E–0x6C53C`; `_speed` sigue a
  |v| truncado. La escritura final de velocidad al cuerpo rígido pasa por
  `0x9648..0x9698` con `bl 0x9F8EC` (§4).

Huecos declarados: mapeo completo de cada constante de la curva y punto
exacto en que la velocidad regulada se escribe en el `btRigidBody`.

Medidas posteriores (2026-12-23, mismo binario iPad):

- Saturación de `regulated_vel_accel`: **C1 = +0,55** (`0x3FE199999999999A`)
  y **C2 = −0,65** (`0xBFE4CCCCCCCCCCCD`); los valores fijados al saturar son
  las float 0,55 (`0x3F0CCCCD`) y −0,65 (`0xBF266666`).
- Pool de constantes del bloque: floats 0,8 · 0,2 · 100 · 1,9 · 0,73 · −0,55 ·
  0,35 · −0,35; dobles 1,8 · 0,38 · −0,55 · 0,35 · −0,35 · 0,7 · 0,55 · −0,65.
- Direcciones de símbolos en `mm3freeipad` (simbusca): `_vel_offset` 0x8FEB0 ·
  `_calibmode` 0x8FEB4 · `_in_calibrate` 0x8FEE8 · `_speed` 0x9016C ·
  `_throttle` 0x90170 · `_thumb_pad_vel_accel` 0x9018C ·
  `_thumb_pad_turn_accel` 0x90190 · `regulated_turn_accel` 0x911AC ·
  `regulated_vel_accel` 0x911B0. (Las cifras 0xAFF80/0xBDEB* de §4 son de otra
  build: en la iPad mandan estas.)
