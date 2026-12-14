// Verifica que la página sirve el último motor js/wasm y que las vistas
// nuevas (malla real y métricas) muestran datos leídos del emulador.
// Uso: node scripts/cdp-web-check.mjs [url] [captura.png]
import { writeFileSync } from 'node:fs';
const url = process.argv[2] || 'http://127.0.0.1:8766/';
const captura = process.argv[3] || '';

const targets = await (await fetch('http://127.0.0.1:9222/json/list')).json();
const page = targets.find((t) => t.type === 'page');
if (!page) throw new Error('No hay target de tipo page en 9222/json/list');

const ws = new WebSocket(page.webSocketDebuggerUrl);
const pending = new Map();
let seq = 0;
ws.addEventListener('message', (e) => {
  const m = JSON.parse(e.data);
  if (m.id && pending.has(m.id)) {
    pending.get(m.id)(m);
    pending.delete(m.id);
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
const evaluar = async (expression) => {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) {
    throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text || 'excepción');
  }
  return r.result.value;
};
const esperar = (ms) => new Promise((r) => setTimeout(r, ms));

await send('Network.enable');
await send('Network.setCacheDisabled', { cacheDisabled: true });
await send('Page.navigate', { url });
// El teléfono arranca en la rejilla: se pulsa el icono "Marble 3D".
// Espera condicional: la rejilla de apps se pinta al cargar; bajo carga
// 1500 ms fijos no bastan y el clic sobre .app lanzaba una excepción.
for (let i = 0; i < 40; i++) {
  const listo = await evaluar(`!!document.querySelector('.app[data-app="Marble 3D"]')`);
  if (listo) break;
  await esperar(500);
}
const inicioVisible = await evaluar(`(() => { const h = document.getElementById('home-screen');
  return !!h && !h.hidden && !!document.querySelector('.app[data-app="Marble 3D"]'); })()`);
if (captura) {
  const shot = await send('Page.captureScreenshot', { format: 'png' });
  writeFileSync(captura.replace(/\.png$/, '-inicio.png'), Buffer.from(shot.data, 'base64'));
}
// El clic necesita el módulo wasm cargado (si no, no hay listener y el
// arranque no ocurre nunca): se espera a NucleoMotor antes de pulsar.
for (let i = 0; i < 60; i++) {
  const motor = await evaluar(`typeof window.NucleoMotor`);
  if (motor === 'object') break;
  await esperar(500);
}
await evaluar(`document.querySelector('.app[data-app="Marble 3D"]').click()`);
await esperar(1200);

let estado = null;
let ultimosPasos = -1;
for (let i = 0; i < 60; i++) {
  await esperar(500);
  estado = await evaluar(`(() => { const s = window.NucleoMotor ? JSON.parse(window.NucleoMotor.estado()) : null;
    return s ? { pixeles: s.pixeles, trama: s.trama_hash_hex, pasos: s.pasos } : null; })()`);
  // La partida se inicia sola poco después de cargar: esperar a que el
  // avance termione y el cuadro esté estable antes de medir.
  if (estado && estado.pixeles > 0 && estado.pasos >= 14000000 && estado.pasos === ultimosPasos) break;
  if (i === 10 || i === 20) {
    // Reintento: el primer clic puede caer antes de que el listener esté listo.
    await evaluar(`(()=>{const a=document.querySelector('.app[data-app="Marble 3D"]'); if(a) a.click();})()`);
  }
  ultimosPasos = estado ? estado.pasos : -1;
}
// En modo partida (?partida=1) la malla aparece más tarde que el primer
// cuadro: se espera a que exista geometría real antes de medirla.
for (let i = 0; i < 30; i++) {
  const n = await evaluar(`(() => { try { const g = JSON.parse(window.NucleoMotor.geometria());
    return (g.n || 0) > 0 && (g.datos || '').length > 0 ? g.n : 0; }
    catch (e) { return 0; } })()`);
  if (n > 0) break;
  await evaluar(`(() => { const b = document.getElementById('btn-seguir-ipa');
    if (b) b.click(); })()`);
  await esperar(300);
}

await evaluar(`document.getElementById('tab-malla').click()`);
await esperar(400);
const malla = await evaluar(`(() => {
  const c = document.getElementById('malla-frame');
  const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
  let dibujados = 0;
  for (let i = 0; i < d.length; i += 4) {
    if (d[i] > 40 || d[i + 1] > 40 || d[i + 2] > 40) dibujados++;
  }
  const geo = JSON.parse(window.NucleoMotor.geometria());
  const bola = JSON.parse(window.NucleoMotor.bola());
  return { etiqueta: document.getElementById('malla-estado').textContent,
           dibujados, triangulos: geo.n, bola };
})()`);

if (captura) {
  const shot = await send('Page.captureScreenshot', { format: 'png' });
  writeFileSync(captura, Buffer.from(shot.data, 'base64'));
}

// Varios clics rápidos: el indicador de toque debe apagarse solo.
const centro = await evaluar(`(() => { const c = document.getElementById('phone-frame');
  const r = c.getBoundingClientRect();
  return { x: Math.round(r.x + r.width / 2), y: Math.round(r.y + r.height / 2) }; })()`);
for (let i = 0; i < 6; i++) {
  await send('Input.dispatchMouseEvent', { type: 'mousePressed', x: centro.x, y: centro.y, button: 'left', clickCount: 1 });
  await send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: centro.x, y: centro.y, button: 'left', clickCount: 1 });
}
await esperar(900);
const marcadorTrasClics = await evaluar(`(() => { const m = document.getElementById('touch-marker');
  return !!m && m.hidden; })()`);

await evaluar(`document.getElementById('tab-metricas').click()`);
await esperar(200);
const metricas = await evaluar(`(() => {
  const ids = ['met-render', 'met-trama', 'met-bola', 'met-interaccion', 'met-render'];
  const salida = {};
  for (const id of ids) salida[id] = document.getElementById(id).textContent;
  return salida;
})()`);

const version = await evaluar(`document.getElementById('ipa-estado').textContent`);
const ok = !!estado && estado.pixeles > 0 && malla.triangulos > 0 && malla.dibujados > 500 &&
  metricas['met-render'].indexOf('px') >= 0;
console.log(JSON.stringify({ url, inicioVisible, version, estado, malla, metricas, marcadorTrasClics, ok }, null, 2));
ws.close();
if (!ok) process.exitCode = 1;
