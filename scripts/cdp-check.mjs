// Chequeo de geometría y errores de la UI mediante CDP directo (sin Playwright).
// Uso: node scripts/cdp-check.mjs [url] [ruta-captura]
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname } from 'node:path';
import { homedir } from 'node:os';

const url = process.argv[2] || 'http://127.0.0.1:8766/';
const shotPath = process.argv[3] || `${homedir()}/Develop/.tmp/ui-tools/cdp-check.png`;

// 1. Tomar el target page y abrir su WebSocket con el WebSocket global de Node.
const targets = await (await fetch('http://127.0.0.1:9222/json/list')).json();
const page = targets.find((t) => t.type === 'page');
if (!page) throw new Error('No hay target de tipo page en 9222/json/list');

const ws = new WebSocket(page.webSocketDebuggerUrl);
const pending = new Map();
const listeners = new Map();
let seq = 0;

ws.addEventListener('message', (e) => {
  const m = JSON.parse(e.data);
  if (m.id && pending.has(m.id)) {
    pending.get(m.id)(m);
    pending.delete(m.id);
    return;
  }
  if (m.method && listeners.has(m.method)) {
    for (const fn of listeners.get(m.method)) fn(m.params);
  }
});

await new Promise((resolve, reject) => {
  ws.addEventListener('open', resolve, { once: true });
  ws.addEventListener('error', reject, { once: true });
});

// Timeout por llamada (mismo arreglo que cdp-entrada-check.mjs tras el
// cuelgue de larga50c): una respuesta CDP perdida se declara, no cuelga.
const TIMEOUT_CDP_MS = 60000;
const send = (method, params = {}) => new Promise((resolve, reject) => {
  const id = ++seq;
  const timer = setTimeout(() => {
    pending.delete(id);
    reject(new Error(`CDP sin respuesta a ${method} en ${TIMEOUT_CDP_MS} ms (id=${id})`));
  }, TIMEOUT_CDP_MS);
  pending.set(id, (m) => {
    clearTimeout(timer);
    if (m.error) reject(new Error(JSON.stringify(m.error)));
    else resolve(m.result);
  });
  ws.send(JSON.stringify({ id, method, params }));
});

const on = (method, fn) => {
  if (!listeners.has(method)) listeners.set(method, new Set());
  listeners.get(method).add(fn);
};

// 4. Recoger excepciones y errores de consola mientras se navega y carga.
const errores = [];
on('Runtime.exceptionThrown', ({ exceptionDetails }) => {
  errores.push({
    tipo: 'exceptionThrown',
    texto: exceptionDetails?.text ?? 'Excepción',
    descripcion: exceptionDetails?.exception?.description
      ?? exceptionDetails?.exception?.value
      ?? null,
    url: exceptionDetails?.url ?? null,
    linea: exceptionDetails?.lineNumber ?? null,
  });
});
on('Log.entryAdded', ({ entry }) => {
  if (entry.level === 'error') {
    errores.push({
      tipo: 'log',
      nivel: entry.level,
      fuente: entry.source ?? null,
      texto: entry.text ?? '',
      url: entry.url ?? null,
      linea: entry.lineNumber ?? null,
    });
  }
});

// 2. Activar dominios y navegar, esperando el evento de carga.
await send('Runtime.enable');
await send('Log.enable');
await send('Page.enable');
await send('Network.enable');
await send('Network.setCacheDisabled', { cacheDisabled: true });

let loadTimer;
const cargado = new Promise((resolve) => {
  const listo = () => {
    clearTimeout(loadTimer);
    resolve();
  };
  on('Page.loadEventFired', listo);
  loadTimer = setTimeout(listo, 8000);
});
await send('Page.navigate', { url });
await cargado;
// La vista puede quedar persistida en localStorage; el gate siempre mide `split`.
await send('Runtime.evaluate', {
  expression: `(() => { document.body.dataset.layout = 'split'; const b = document.getElementById('layout-split'); if (b) b.click(); })()`,
});
await new Promise((r) => setTimeout(r, 900));

// 3. Evaluar rects, desbordamiento del body e intersección device-shell / instrument.
const expression = `(() => {
  const rect = (el) => {
    if (!el) return null;
    const b = el.getBoundingClientRect();
    return {
      x: Math.round(b.x), y: Math.round(b.y),
      w: Math.round(b.width), h: Math.round(b.height),
      left: Math.round(b.left), right: Math.round(b.right),
      top: Math.round(b.top), bottom: Math.round(b.bottom),
    };
  };
  const q = (sel) => rect(document.querySelector(sel));
  const rects = {
    '#device-shell': q('#device-shell'),
    '.instrument': q('.instrument'),
    '#panel-registers': q('#panel-registers'),
    '#panel-tabs': q('#panel-tabs'),
    viewport: {
      innerWidth, innerHeight,
      scrollWidth: document.body.scrollWidth,
      scrollHeight: document.body.scrollHeight,
    },
  };
  const a = rects['#device-shell'];
  const b = rects['.instrument'];
  let solape = false;
  let areaSolape = 0;
  if (a && b) {
    const ox = Math.max(0, Math.min(a.right, b.right) - Math.max(a.left, b.left));
    const oy = Math.max(0, Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top));
    areaSolape = ox * oy;
    solape = ox > 0 && oy > 0;
  }
  const medidasValidas = !!(a && b && a.w > 0 && a.h > 0 && b.w > 0 && b.h > 0);
  return { solape, areaSolape, medidasValidas, rects };
})()`;

const evaluado = await send('Runtime.evaluate', { expression, returnByValue: true });
if (evaluado.exceptionDetails) {
  throw new Error(`Runtime.evaluate falló: ${JSON.stringify(evaluado.exceptionDetails)}`);
}
const { solape, areaSolape, medidasValidas, rects } = evaluado.result.value;

// 5. Captura de pantalla.
mkdirSync(dirname(shotPath), { recursive: true });
const shot = await send('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false });
writeFileSync(shotPath, Buffer.from(shot.data, 'base64'));

// 6. JSON de salida y código de exit.
const resultado = {
  solape,
  areaSolape,
  medidasValidas,
  rects,
  errores,
  ok: medidasValidas && !solape && errores.length === 0,
  url,
  captura: shotPath,
};
console.log(JSON.stringify(resultado, null, 2));

ws.close();
process.exitCode = resultado.ok ? 0 : 1;
