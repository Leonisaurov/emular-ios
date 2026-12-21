// Verifica que el HUD 2D del IPA produzca píxeles de glifo reales en la
// fila donde la app dibuja las etiquetas. No inventa texto: cuenta píxeles
// opacos y claros del framebuffer que el motor acaba de rasterizar.
// Uso: node scripts/cdp-hud-check.mjs [url]
const url = process.argv[2] || 'http://127.0.0.1:8766/';
const origen = new URL(url).origin;
const targets = await (await fetch('http://127.0.0.1:9222/json/list')).json();
// La primera pestaña puede no ser la del proyecto: se elige la del origen
// pedido y solo si no existe se cae a la primera (el script navega a url).
const page = targets.find((t) => {
  if (t.type !== 'page') return false;
  try { return new URL(t.url).origin === origen; } catch { return false; }
}) || targets.find((t) => t.type === 'page');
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
  // Medido (2026-12-11) en la v1.3: todo el contenido visible vive en la
  // franja derecha x=128..246 (texto rotado 90 grados, espacio 2D horizontal
  // en vista vertical). No hay píxeles en x<128, así que las ventanas
  // izquierda/derecha anteriores medían una disposición que la app no tiene.
  let brillantes = 0;
  let x0 = dim.ancho, y0 = dim.alto, x1 = -1, y1 = -1;
  for (let y = 0; y < dim.alto; y++) {
    for (let x = 0; x < dim.ancho; x++) {
      const i = (y * dim.ancho + x) * 4;
      if (buf[i] > 180 && buf[i+1] > 180 && buf[i+2] > 180 && buf[i+3] > 180) brillantes++;
      if (buf[i] > 120 && buf[i+1] > 120 && buf[i+2] > 120 && buf[i+3] > 120) {
        if (x < x0) x0 = x;
        if (x > x1) x1 = x;
        if (y < y0) y0 = y;
        if (y > y1) y1 = y;
      }
    }
  }
  return { ancho: dim.ancho, alto: dim.alto, brillantes,
    caja: x1 < 0 ? null : { x0, y0, x1, y1 } };
})()`);
// Barra medida: hay glifos claros rasterizados y una caja de contenido con
// extensión real en ambos ejes (no un píxel suelto).
const okHud = !!estado && estado.pixeles > 0 && !hud.error && hud.brillantes >= 40 &&
  !!hud.caja && hud.caja.x1 - hud.caja.x0 >= 50 && hud.caja.y1 - hud.caja.y0 >= 50;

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
const textoAlerta = String(alerta);
const codigoAlerta = Number((textoAlerta.match(/alerta=(-?\d+)/) || [])[1]);
const uiAlerta = /(^| )ui=1( |$)/.test(textoAlerta);
const mensajeAlerta = (textoAlerta.match(/mensaje="([^"]*)"/) || [])[1] || '';
// okMensaje exige una UIAlertView real creada por la app con mensaje, no
// píxeles arbitrarios en una banda: metaPx queda como dato informativo.
const okMensaje = uiAlerta && mensajeAlerta.length > 0;
const ok = okHud && okMensaje;
console.log(JSON.stringify({ url, framebuffer: estado?.pixeles ?? 0, hud, okHud, alerta: textoAlerta, codigoAlerta, uiAlerta, mensajeAlerta, metaPx, okMensaje, ok }, null, 2));
ws.close();
if (!ok) process.exitCode = 1;
