// Verifica que el HUD 2D del IPA produzca píxeles de glifo reales en la
// fila donde la app dibuja las etiquetas. No inventa texto: cuenta píxeles
// opacos y claros del framebuffer que el motor acaba de rasterizar.
// Uso: node scripts/cdp-hud-check.mjs [url]
const url = process.argv[2] || 'http://127.0.0.1:8766/';
const targets = await (await fetch('http://127.0.0.1:9222/json/list')).json();
const page = targets.find((t) => t.type === 'page');
if (!page) throw new Error('No hay target de tipo page en 9222/json/list');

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
await send('Page.navigate', { url });
await esperar(1500);
for (let i = 0; i < 30; i++) {
  const listo = await evaluar(`!!(window.NucleoMotor && window.NucleoDemos &&
    document.querySelector('.app[data-app="Marble 3D"]'))`);
  if (listo) break;
  await esperar(300);
}
await evaluar(`document.querySelector('.app[data-app="Marble 3D"]').click()`);
let estado = null;
for (let i = 0; i < 40; i++) {
  await esperar(700);
  estado = await evaluar(`(() => { const m = window.NucleoMotor;
    return m ? JSON.parse(m.estado()) : null; })()`);
  if (estado && estado.pixeles > 0) break;
}
const hud = await evaluar(`(() => {
  const m = window.NucleoMotor;
  if (!m) return { error: 'sin motor' };
  const dim = JSON.parse(m.dimensionesTrama());
  const buf = new Uint8Array(dim.ancho * dim.alto * 4);
  if (typeof m.tramaEn !== 'function') return { error: 'sin tramaEn' };
  const r = m.tramaEn(buf);
  if (typeof r !== 'string' || r.indexOf('error:') === 0) return { error: String(r) };
  let accion = 0;
  let version = 0;
  for (let y = 166; y <= 188 && y < dim.alto; y++) {
    for (let x = 0; x < dim.ancho; x++) {
      const i = (y * dim.ancho + x) * 4;
      if (buf[i] > 180 && buf[i+1] > 180 && buf[i+2] > 180 && buf[i+3] > 180) {
        if (x <= 75) accion++;
        if (x >= 140) version++;
      }
    }
  }
  return { ancho: dim.ancho, alto: dim.alto, accion, version };
})()`);
const okBasico = !!estado && estado.pixeles > 0 && !hud.error && hud.accion >= 5 && hud.version >= 20;

// Segunda parte: entrar en partida con el primer toque y provocar la alerta
// de fin de nivel. Ahí la app formatea "Your Time: %d seconds" y
// "You Missed the Goal Time - Try Again".
await evaluar(`(() => {
  const c = document.getElementById('phone-frame');
  const r = c.getBoundingClientRect();
  c.dispatchEvent(new PointerEvent('pointerdown', {
    bubbles: true, pointerId: 1, clientX: r.x + r.width / 2, clientY: r.y + r.height / 2 }));
  return true;
})()`);
await esperar(1200);
const alerta = await evaluar(`window.NucleoMotor.meta()`);
await esperar(1200);
const metaPx = await evaluar(`(() => {
  const m = window.NucleoMotor;
  const d = JSON.parse(m.dimensionesTrama());
  const b = new Uint8Array(d.ancho * d.alto * 4);
  m.tramaEn(b);
  let n = 0;
  for (let y = 118; y <= 135; y++) {
    for (let x = 0; x < d.ancho; x++) {
      const i = (y * d.ancho + x) * 4;
      if (b[i] > 120 && b[i+1] > 120 && b[i+2] > 120 && b[i+3] > 120) n++;
    }
  }
  return n;
})()`);
const codigoAlerta = Number(String(alerta).replace('alerta=', ''));
const ok = okBasico && Number.isFinite(codigoAlerta) && codigoAlerta !== 0 && metaPx >= 50;
console.log(JSON.stringify({ url, framebuffer: estado?.pixeles ?? 0, hud, alerta, metaPx, ok }, null, 2));
ws.close();
if (!ok) process.exitCode = 1;
