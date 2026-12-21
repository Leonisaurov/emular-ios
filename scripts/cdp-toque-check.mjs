// Verifica que el toque que la UI entrega a la app va en el espacio de la
// vista emulada (dimensiones de la trama HLE), no en el tamaño CSS del canvas.
// Envuelve motor.tocar (solo lectura) y despacha clics reales en fracciones
// conocidas del canvas; compara los argumentos entregados con fracción×trama.
// Uso: node scripts/cdp-toque-check.mjs [url]
const url = process.argv[2] || 'http://127.0.0.1:8766/';
const origen = new URL(url).origin;
const targets = await (await fetch('http://127.0.0.1:9222/json/list')).json();
let page = targets.find((t) => t.type === 'page' && (() => {
  try { return new URL(t.url).origin === origen; } catch { return false; }
})());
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
await new Promise((resolve, reject) => {
  ws.addEventListener('open', resolve, { once: true });
  ws.addEventListener('error', reject, { once: true });
});
const send = (method, params = {}) => new Promise((resolve, reject) => {
  const id = ++seq;
  pending.set(id, (m) => (m.error ? reject(new Error(JSON.stringify(m.error))) : resolve(m.result)));
  ws.send(JSON.stringify({ id, method, params }));
});
const evaluar = async (expression) => {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text);
  return r.result.value;
};
const esperar = (ms) => new Promise((r) => setTimeout(r, ms));

await send('Page.enable');
await send('Network.enable');
await send('Network.setCacheDisabled', { cacheDisabled: true });
await send('Emulation.setDeviceMetricsOverride', { width: 1400, height: 1000, deviceScaleFactor: 1, mobile: false });
await send('Page.navigate', { url });
for (let i = 0; i < 40; i++) {
  const listo = await evaluar(`!!(window.NucleoMotor && document.querySelector('.app[data-app="Marble 3D"]'))`);
  if (listo) break;
  await esperar(500);
}
await evaluar(`document.querySelector('.app[data-app="Marble 3D"]').click()`);
for (let i = 0; i < 40; i++) {
  const px = await evaluar(`(() => { try { return JSON.parse(window.NucleoMotor.estado()).pixeles; } catch (e) { return 0; } })()`);
  if (px > 0) break;
  await esperar(700);
}
const rect = await evaluar(`(() => { const c = document.getElementById('phone-frame'); const r = c.getBoundingClientRect(); return { x: r.x, y: r.y, w: r.width, h: r.height }; })()`);
const dim = JSON.parse(await evaluar(`window.NucleoMotor.dimensionesTrama()`));
if (!(dim.ancho > 0 && dim.alto > 0)) throw new Error('trama sin dimensiones: ' + JSON.stringify(dim));
await evaluar(`(() => {
  const m = window.NucleoMotor;
  window.__toques = [];
  if (!window.__tocarOriginal) window.__tocarOriginal = m.tocar.bind(m);
  m.tocar = (x, y) => { window.__toques.push([x, y]); return window.__tocarOriginal(x, y); };
  return 'ok';
})()`);
const casos = [[0.5, 0.5], [0.25, 0.75], [0.9, 0.1]];
// Un clic por caso en el mismo turno: se lee el último toque de cada caso.
const medidos = [];
for (const [fx, fy] of casos) {
  const x = rect.x + rect.w * fx, y = rect.y + rect.h * fy;
  await send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', clickCount: 1 });
  await send('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', clickCount: 1 });
  const toques = await evaluar(`window.__toques.splice(0)`);
  medidos.push({ fraccion: [fx, fy], entregado: toques[0] || null, esperado: [fx * dim.ancho, fy * dim.alto] });
}
const cerca = (a, b) => a != null && Math.abs(a - b) <= 1.5;
const ok = medidos.every((m) => m.entregado && cerca(m.entregado[0], m.esperado[0]) && cerca(m.entregado[1], m.esperado[1]));
console.log(JSON.stringify({ url, trama: dim, rect, medidos, ok }, null, 2));
ws.close();
if (!ok) process.exitCode = 1;
