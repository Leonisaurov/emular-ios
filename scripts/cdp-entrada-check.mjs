// Entrada HUMANA verificable sobre la UI real: carga mm3freeipad en el
// emulador web (puerto 8766), lee la posición de la bola (met-bola /
// motor.bola()) y despacha eventos de puntero CDP como un humano —
// arrastre sostenido sobre el canvas del juego y pulsación del botón de
// giro— sin tocar el estado del emulador por dentro. Al terminar vuelve a
// leer las métricas y guarda una captura PNG de la página.
// Uso: node scripts/cdp-entrada-check.mjs [url] [ruta-png] [larga]
//   url    por defecto http://127.0.0.1:8766/
//   ruta   por defecto ./captura-entrada.png
//   larga  dosis larga SIN RÁFAGA: eventos espaciados 100 ms (sin
//          coalescencia) y checkpoints de métricas por tramo, hasta
//          acumular ~140M pasos atribuibles a la entrada.
//   larga50 como larga pero con espaciado de 150 ms entre eventos y
//          dosis mayor (~165M pasos atribuibles potenciales), para
//          aproximar el tiempo de dispositivo (4 s a 50 ms/cuadro) en
//          el que el arnés nativo salió del spawn (D10).
// Salida: JSON por stdout. Código de salida 0 solo si la bola se movió.
// --selftest: ejercita la guarda de interferencia sobre secuencias
// sintéticas de métricas, sin navegar (no toca el CDP compartido).
import { writeFileSync } from 'node:fs';
import { resolve } from 'node:path';

// Guarda de interferencia (pura, testeable): el 9222 es compartido y otro
// frente puede recargar la página a mitad de secuencia. Se marca
// interferido si el objeto de la bola cambia entre muestras consecutivas
// (ántes→hito1, hito→hito o último hito→después: cubre la recarga
// transitoria que vuelve a la app original con pasos ya superados) o si
// los pasos retroceden en cualquier tramo consecutivo.
// Coincidencia de origen real (no prefijo de cadena): `startsWith`
// aceptaría `http://127.0.0.1:8766@evil.example/x` (host evil.example) y
// `…:87660/x` (otro puerto), que son orígenes distintos del nuestro.
function mismoOrigen(urlCandidata, origen) {
  try {
    return new URL(urlCandidata).origin === origen;
  } catch {
    return false;
  }
}

function detectarInterferencia(antes, hitos, despues) {
  if (!despues?.bola || despues.pasos == null) return true;
  const seq = [antes, ...(hitos || []), despues];
  // Cualquier muestra nula (antes, hito intermedio o despues) invalida la
  // secuencia: un hito perdido en medio es una recarga o una caída de la
  // página, aunque los extremos vuelvan a coincidir.
  if (seq.some((m) => !m || !m.bola)) return true;
  for (let i = 1; i < seq.length; i++) {
    const a = seq[i - 1], b = seq[i];
    if (a.bola.obj !== b.bola.obj) return true;
    if (a.pasos != null && b.pasos != null && b.pasos < a.pasos) return true;
  }
  return false;
}

if (process.argv.includes('--selftest')) {
  const mk = (obj, pasos) => ({ bola: { obj, x: 0, y: 0 }, pasos });
  const casos = [
    ['limpio', mk(1, 100), [mk(1, 200), mk(1, 300)], mk(1, 400), false],
    ['obj-a-mitad-temporal', mk(1, 100), [mk(1, 200), mk(2, 300), mk(1, 400)], mk(1, 500), true],
    ['retroceso-pasos', mk(1, 100), [mk(1, 300), mk(1, 200)], mk(1, 400), true],
    ['retroceso-antes-a-hito1', mk(1, 500), [mk(1, 100)], mk(1, 600), true],
    ['obj-cambia-y-no-vuelve', mk(1, 100), [mk(1, 200)], mk(2, 300), true],
    ['despues-nulo', mk(1, 100), [mk(1, 200)], null, true],
    ['hito-nulo-intermedio', mk(1, 100), [mk(1, 200), null, mk(1, 400)], mk(1, 500), true],
    ['sin-hitos-limpio', mk(1, 100), [], mk(1, 200), false],
  ];
  const resultados = casos.map(([nombre, a, h, d, esperado]) => {
    const obtenido = detectarInterferencia(a, h, d);
    return { nombre, esperado, obtenido, ok: obtenido === esperado };
  });
  const origenCasos = [
    ['origen-exacto', 'http://127.0.0.1:8766/', true],
    ['origen-con-path', 'http://127.0.0.1:8766/index.html', true],
    ['origen-con-query', 'http://127.0.0.1:8766/?ipa=mm3freeipad', true],
    ['host-trampa-arroba', 'http://127.0.0.1:8766@evil.example/x', false],
    ['puerto-87660', 'http://127.0.0.1:87660/x', false],
    ['url-invalida', '::sin-url::', false],
  ].map(([nombre, u, esperado]) => {
    const obtenido = mismoOrigen(u, 'http://127.0.0.1:8766');
    return { nombre, url: u, esperado, obtenido, ok: obtenido === esperado };
  });
  const ok = resultados.every((r) => r.ok) && origenCasos.every((r) => r.ok);
  console.log(JSON.stringify({ selftest: true, casos: resultados, origenCasos, ok }, null, 2));
  process.exit(ok ? 0 : 1);
}

const url = process.argv[2] || 'http://127.0.0.1:8766/';
const rutaPng = resolve(process.argv[3] || 'captura-entrada.png');
// El 9222 es compartido: NO vale el primer target `page` (otro frente
// puede tener su página primero y el attach/navegación cruzados producen
// nulos espurios, D16). Se adjunta solo el target de NUESTRO origen; si
// no existe ninguno, se crea uno dedicado (propio, no se roba el ajeno).
const origen = new URL(url).origin;
let targets = await (await fetch('http://127.0.0.1:9222/json/list')).json();
let page = targets.find((t) => t.type === 'page' && mismoOrigen(t.url, origen));
if (!page) {
  page = await (await fetch(`http://127.0.0.1:9222/json/new?${encodeURIComponent(url)}`, { method: 'PUT' })).json();
}
if (!page?.webSocketDebuggerUrl) throw new Error('Sin target eligible ni creable para ' + origen);

const ws = new WebSocket(page.webSocketDebuggerUrl);
const pending = new Map();
let seq = 0;
ws.addEventListener('message', (e) => {
  const m = JSON.parse(e.data);
  if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
});
await new Promise((resolvePromise, reject) => {
  ws.addEventListener('open', resolvePromise, { once: true });
  ws.addEventListener('error', reject, { once: true });
});
// Timeout por llamada (desde el cuelgue de larga50c, 2026-12-11): si el
// 9222 compartido pierde una respuesta (recarga externa que invalida la
// sesión), la promesa se rechaza declarada en vez de colgar para siempre.
const TIMEOUT_CDP_MS = 60000;
const send = (method, params = {}) => new Promise((resolvePromise, reject) => {
  const id = ++seq;
  const timer = setTimeout(() => {
    pending.delete(id);
    reject(new Error(`CDP sin respuesta a ${method} en ${TIMEOUT_CDP_MS} ms (id=${id})`));
  }, TIMEOUT_CDP_MS);
  pending.set(id, (m) => {
    clearTimeout(timer);
    if (m.error) reject(new Error(JSON.stringify(m.error)));
    else resolvePromise(m.result);
  });
  ws.send(JSON.stringify({ id, method, params }));
});
const evaluar = async (expression) => {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text);
  return r.result.value;
};
const esperar = (ms) => new Promise((r) => setTimeout(r, ms));
const metricas = async () => await evaluar(`(() => {
  const m = window.NucleoMotor;
  const bolaTxt = document.getElementById('met-bola')?.textContent || '';
  let bola = null, estado = null, entrada = null;
  try { bola = m && m.bola ? JSON.parse(m.bola()) : null; } catch (e) { bola = String(e); }
  try { estado = m ? JSON.parse(m.estado()) : null; } catch (e) { estado = String(e); }
  try { entrada = m && m.entrada ? JSON.parse(m.entrada()) : null; } catch (e) { entrada = null; }
  return { href: window.location.href, bolaTxt, bola, pixeles: estado?.pixeles ?? null, pasos: estado?.pasos ?? null, entrada };
})()`);

await send('Page.enable');
await send('Network.enable');
await send('Network.setCacheDisabled', { cacheDisabled: true });
await send('Emulation.setDeviceMetricsOverride', { width: 1400, height: 1000, deviceScaleFactor: 1, mobile: false });
await send('Page.navigate', { url });
await esperar(1500);
for (let i = 0; i < 30; i++) {
  const listo = await evaluar(`!!(window.NucleoMotor && window.NucleoDemos &&
    document.querySelector('.app[data-app="Marble iPad"]'))`);
  if (listo) break;
  await esperar(300);
}
await evaluar(`document.querySelector('.app[data-app="Marble iPad"]').click()`);
let antes = null;
for (let i = 0; i < 40; i++) {
  await esperar(700);
  antes = await metricas();
  if (antes && antes.pixeles > 0) break;
}

const rectCanvas = await evaluar(`(() => {
  const c = document.getElementById('phone-frame');
  if (!c) return null;
  const r = c.getBoundingClientRect();
  return { x: r.x, y: r.y, w: r.width, h: r.height };
})()`);
if (!rectCanvas) throw new Error('sin canvas #phone-frame');
const rectGiro = await evaluar(`(() => {
  const b = document.querySelector('.giro__btn[data-giro="right"]');
  if (!b) return null;
  const r = b.getBoundingClientRect();
  return { x: r.x + r.width / 2, y: r.y + r.height / 2 };
})()`);

const raton = (type, x, y, extra = {}) => send('Input.dispatchMouseEvent',
  { type, x, y, button: 'left', clickCount: 1, ...extra });
const eventos = [];
const larga50 = process.argv[4] === 'larga50';
// sonda17 (D17): muestreo DURANTE los moves del arrastre (entrada
// acel/giro, contadores HLE de motor.acel(), loc fresca sin caché vía
// memoria(), símbolos de estado de la app y contadores del handler JS
// envueltos sobre motor.inclinar/ejecutar/ejecutarIPA/tocar). Dosis
// reducida pero misma cadencia (150 ms) y misma geometría que larga50.
const sonda = process.argv[4] === 'sonda17';
const larga = larga50 || sonda || process.argv[4] === 'larga';
const hitos = [];
const checkpoint = async (tramo) => {
  const m = await metricas();
  hitos.push({ tramo, href: m?.href ?? null, pasos: m?.pasos ?? null, bola: m?.bola ?? null, pixeles: m?.pixeles ?? null, entrada: m?.entrada ?? null });
};
// --- Sonda D17 (solo lectura: envuelve métodos y cuenta eventos; no
// altera argumentos ni resultados; la loc "fresca" se re-lee desde el
// objeto vía memoria() sin usar la caché de CuerpoBola) ---
const muestras17 = [];
const instalarSonda = async () => await evaluar(`(() => {
  const m = window.NucleoMotor;
  if (!m) return 'sin-motor';
  if (window.__sonda) return 'ya-instalada';
  const pasosDe = (txt) => { const ms = [...String(txt).matchAll(/"pasos"\\s*:\\s*(\\d+)/g)]; return ms.length ? Number(ms[ms.length - 1][1]) : null; };
  const S = window.__sonda = { inclinar: 0, ejecutar: 0, ejecutarPasos: 0, ejecutarUltDelta: 0,
    ultEjecutarN: null, ultPasos: pasosDe(m.estado()), ejecutarIPA: 0, tocar: 0, ultInclinar: '',
    pmVentana: 0, pmMarco: 0, pdMarco: 0, puVentana: 0, pcVentana: 0, blur: 0, ultTarget: '', inst: Date.now() };
  const origInclinar = m.inclinar.bind(m);
  m.inclinar = (x, y) => { S.inclinar++; S.ultInclinar = x + ',' + y; return origInclinar(x, y); };
  const origEjecutar = m.ejecutar.bind(m);
  m.ejecutar = (n) => { const r = origEjecutar(n); const p = pasosDe(r); S.ejecutar++; S.ultEjecutarN = n;
    if (S.ultPasos != null && p != null) { S.ejecutarUltDelta = p - S.ultPasos; S.ejecutarPasos += p - S.ultPasos; }
    S.ultPasos = p; return r; };
  const origEjecutarIPA = m.ejecutarIPA.bind(m);
  m.ejecutarIPA = (n) => { S.ejecutarIPA++; return origEjecutarIPA(n); };
  const origTocar = m.tocar.bind(m);
  m.tocar = (x, y) => { S.tocar++; return origTocar(x, y); };
  const marco = document.getElementById('phone-frame');
  if (marco) {
    marco.addEventListener('pointermove', (e) => { S.pmMarco++; S.ultTarget = (e.target && (e.target.id || e.target.tagName)) || ''; });
    marco.addEventListener('pointerdown', () => { S.pdMarco++; });
  }
  window.addEventListener('pointermove', () => { S.pmVentana++; });
  window.addEventListener('pointerup', () => { S.puVentana++; });
  window.addEventListener('pointercancel', () => { S.pcVentana++; });
  window.addEventListener('blur', () => { S.blur++; });
  return 'ok';
})()`);
const muestra17 = async (tramo, move) => {
  try {
    const m = await evaluar(`(() => {
  const m = window.NucleoMotor;
  const S = window.__sonda || {};
  const out = { href: location.href, contadores: { ...S },
    ipaEstado: document.getElementById('ipa-estado')?.textContent || '',
    progresoIpa: document.getElementById('progreso-ipa')?.value ?? null };
  try { out.bola = JSON.parse(m.bola()); } catch (e) { out.bola = String(e); }
  try { out.entrada = JSON.parse(m.entrada()); } catch (e) { out.entrada = null; }
  try { out.fisica = JSON.parse(m.fisica()); } catch (e) { out.fisica = null; }
  try { out.acel = m.acel(); } catch (e) { out.acel = String(e); }
  try { const e2 = JSON.parse(m.estado()); out.pasos = e2.pasos ?? null; out.pixeles = e2.pixeles ?? null; out.trama = e2.trama_hash_hex || null; out.pc = e2.pc ?? null; out.terminada = e2.terminada ?? null; out.thumb = e2.modo ?? null; } catch (e) { /* sin estado */ }
  try {
    const le32 = (hex) => { let v = 0; for (let i = hex.length - 2; i >= 0; i -= 2) v = v * 256 + parseInt(hex.slice(i, i + 2), 16); return v >>> 0; };
    const f32 = (u) => { const b = new Uint8Array(4); const dv = new DataView(b.buffer); dv.setUint32(0, u, true); return dv.getFloat32(0, true); };
    const mem = (dir, n) => m.memoria('0x' + dir.toString(16), n);
    const obj = (out.bola && out.bola.obj) || 0;
    if (obj) {
      // CuerpoBola: tr = Leer32(obj+0x10C); loc = Leer32(tr). La fresca
      // re-deriva ambos punteros ahora mismo, sin la caché bolaLoc.
      const tr = le32(mem(obj + 0x10C, 4));
      const locF = tr ? le32(mem(tr, 4)) : 0;
      const rawLoc = locF ? mem(locF, 12) : '';
      const xyz = locF ? [0, 1, 2].map((k) => f32(le32(rawLoc.slice(k * 8, k * 8 + 8)))) : null;
      const fisObj = le32(mem(obj + 0x110, 4));
      const cuerpo = fisObj ? le32(mem(fisObj + 0x28, 4)) : 0;
      let vel = null;
      if (cuerpo) { const rawVel = mem(cuerpo + 0x130, 12); vel = [0, 1, 2].map((k) => f32(le32(rawVel.slice(k * 8, k * 8 + 8)))); }
      out.fresca = { tr, locF, xyz, cuerpo, vel };
    }
  } catch (e) { out.fresca = String(e); }
  try {
    // leerSimbolo devuelve el VALOR almacenado en el global (escalares
    // tal cual; _ballx/_bally llegan como bits float32; punteros como
    // dirección). No hay que desreferenciar de nuevo.
    out.simbolos = {};
    for (const n of ['_paused', '_level_loaded', '_use_thumb_pad', '_ballx', '_bally', '_currentlevel', '_the_ball', '_sio2', '_level_time']) {
      const a = m.leerSimbolo(n);
      out.simbolos[n] = a ? parseInt(a, 16) >>> 0 : null;
    }
  } catch (e) { out.simbolos = String(e); }
  return out;
})()`);
    muestras17.push({ tramo, move, ...m });
  } catch (e) {
    muestras17.push({ tramo, move, error: String(e) });
  }
};

// Secuencia documentada, como un humano sobre la vista del juego:
// 1) Arrastre en el canvas hacia la derecha (inclinación sostenida):
//    pulsación al 60% del ancho y movimientos hasta el 97% (cada move del
//    handler inclina y ejecuta un lote corto de 50000 pasos). En modo
//    larga/larga50 los eventos van espaciados 100/150 ms (sin ráfaga:
//    sin coalescencia, cada move cuenta) y hay checkpoint cada 300 moves.
const ax = rectCanvas.x + rectCanvas.w * 0.60;
const ay = rectCanvas.y + rectCanvas.h * 0.50;
const nDrag1 = sonda ? 600 : larga50 ? 1800 : larga ? 1500 : 1200;
if (sonda) { await instalarSonda(); await muestra17('pre-arrastre1', 0); }
await raton('mousePressed', ax, ay);
eventos.push(`mousePressed canvas (${Math.round(ax)},${Math.round(ay)})`);
for (let i = 1; i <= nDrag1; i++) {
  const x = ax + (rectCanvas.w * 0.97 - ax) * (i / nDrag1);
  await raton('mouseMoved', x, ay, { buttons: 1 });
  if (larga) {
    await esperar(larga50 || sonda ? 150 : 100);
    if (i % 300 === 0) await checkpoint(`arrastre1@${i}`);
    if (sonda && i % 10 === 0) await muestra17('arrastre1', i);
  } else if (i % 200 === 0) await esperar(120);
}
eventos.push(`mouseMoved x${nDrag1} hacia el borde derecho (botón pulsado)${larga50 ? ' espaciados 150ms' : larga ? ' espaciados 100ms' : ''}`);
await raton('mouseReleased', rectCanvas.x + rectCanvas.w * 0.97, ay);
eventos.push('mouseReleased canvas');
if (larga) await checkpoint('tras-arrastre1');
// 2) Botón de giro a la derecha mantenido (intervalo de la UI:
//    inclinar + ejecutar cada 100 ms mientras dura la pulsación).
const msGiro = sonda ? 8000 : larga ? 30000 : 20000;
if (rectGiro) {
  await raton('mousePressed', rectGiro.x, rectGiro.y);
  eventos.push(`mousePressed giro[data-giro=right] (${Math.round(rectGiro.x)},${Math.round(rectGiro.y)})`);
  if (sonda) { for (let w = 0; w < msGiro; w += 2000) { await esperar(2000); await muestra17('giro', w + 2000); } }
  else await esperar(msGiro);
  await raton('mouseReleased', rectGiro.x, rectGiro.y);
  eventos.push(`mouseReleased giro tras ${msGiro / 1000} s`);
}
if (larga) await checkpoint('tras-giro');
// 3) Segundo arrastre a la derecha para asentar el empuje.
const nDrag2 = sonda ? 250 : larga50 ? 1200 : larga ? 1000 : 600;
await raton('mousePressed', ax, ay);
for (let i = 1; i <= nDrag2; i++) {
  const x = ax + (rectCanvas.w * 0.97 - ax) * (i / nDrag2);
  await raton('mouseMoved', x, ay, { buttons: 1 });
  if (larga) {
    await esperar(larga50 || sonda ? 150 : 100);
    if (i % 250 === 0) await checkpoint(`arrastre2@${i}`);
    if (sonda && i % 25 === 0) await muestra17('arrastre2', i);
  }
}
await raton('mouseReleased', rectCanvas.x + rectCanvas.w * 0.97, ay);
eventos.push(`arrastre2: mousePressed + mouseMoved x${nDrag2} + mouseReleased`);
await esperar(800);

const despues = await metricas();
// El 9222 es compartido: si otro frente recarga la página a mitad de
// secuencia (aunque vuelva luego a la misma app), la guarda por tramos
// consecutivos lo marca como interferencia, no como movimiento.
const interferido = detectarInterferencia(antes, hitos, despues);
const movio = !interferido && !!(antes?.bola && despues?.bola &&
  (Math.abs(despues.bola.x - antes.bola.x) > 0.5 || Math.abs(despues.bola.y - antes.bola.y) > 0.5));
const cap = await send('Page.captureScreenshot', { format: 'png' });
writeFileSync(rutaPng, Buffer.from(cap.data, 'base64'));
console.log(JSON.stringify({ url, modo: sonda ? 'sonda17' : larga50 ? 'larga50' : larga ? 'larga' : 'corta', eventos, antes, hitos, despues, movio, interferido, muestras17: sonda ? muestras17 : undefined, captura: rutaPng }, null, 2));
ws.close();
if (!movio) process.exitCode = 1;
