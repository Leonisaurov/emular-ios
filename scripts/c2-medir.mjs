// Medición C2 (WebGL 2 vs software) por CDP, sin Playwright.
// Uso: node scripts/c2-medir.mjs [url]
// Requiere: servidor en el puerto propio (p. ej. build/c2 en 8769) y el
// navegador CDP compartido en 9222 ya lanzado (scripts/lanzar-cdp.sh).
// Espera a window.__C2RESULTS (lo publica cmd/c2escena) e imprime el
// JSON literal, más errores de consola/excepciones si los hay.
const url = process.argv[2] || 'http://127.0.0.1:8769/c2-webgl.html';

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

const send = (method, params = {}) => new Promise((resolve, reject) => {
  const id = ++seq;
  pending.set(id, (m) => (m.error ? reject(new Error(JSON.stringify(m.error))) : resolve(m.result)));
  ws.send(JSON.stringify({ id, method, params }));
});
const on = (method, fn) => {
  if (!listeners.has(method)) listeners.set(method, new Set());
  listeners.get(method).add(fn);
};

const errores = [];
on('Runtime.exceptionThrown', ({ exceptionDetails }) => {
  errores.push('exceptionThrown: ' + (exceptionDetails?.exception?.description ?? exceptionDetails?.text ?? '?'));
});
on('Runtime.consoleAPICalled', ({ type, args }) => {
  if (type === 'error' || type === 'warning') {
    errores.push(`console.${type}: ` + (args ?? []).map((a) => a.value ?? a.description ?? '').join(' '));
  }
});

await send('Runtime.enable');
await send('Page.enable');
await send('Page.navigate', { url });

const limite = Date.now() + 900000;
let resultados = null;
while (Date.now() < limite) {
  const r = await send('Runtime.evaluate', {
    expression: 'window.__C2RESULTS || null',
    returnByValue: true,
  });
  if (r.result?.value) {
    resultados = r.result.value;
    break;
  }
  await new Promise((res) => setTimeout(res, 500));
}
if (!resultados) {
  console.log(JSON.stringify({ ok: false, error: 'sin __C2RESULTS tras 900s', errores }, null, 2));
  process.exit(1);
}
console.log(resultados);
console.log(JSON.stringify({ errores }));
ws.close();
process.exit(0);
