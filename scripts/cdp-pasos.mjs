// Barrido de tamaño de lote para localizar el hueco nativo→web: mide pasos/s
// del motor wasm en la página con distintos tamaños de lote de ejecución.
// Uso: node scripts/cdp-pasos.mjs [lotes separados por coma] [pasos por lote]
// Requiere servidor en 8766 y CDP en 9222 (scripts/lanzar-cdp.sh).
const lotes = String(process.argv[2] || '100000,500000,1000000,5000000,20000000').split(',').map(Number);
const pasosLote = Number(process.argv[3] || 200000000);
const url = 'http://127.0.0.1:8766/?ipa=mm3freeipad';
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
await new Promise((res, rej) => {
  ws.addEventListener('open', res, { once: true });
  ws.addEventListener('error', rej, { once: true });
});
const send = (method, params = {}) => new Promise((res, rej) => {
  const id = ++seq;
  pending.set(id, (m) => (m.error ? rej(new Error(JSON.stringify(m.error))) : res(m.result)));
  ws.send(JSON.stringify({ id, method, params }));
});
const evaluar = async (expression) => {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text);
  return r.result.value;
};
const esperar = (ms) => new Promise((r) => setTimeout(r, ms));
await send('Network.enable');
await send('Network.setCacheDisabled', { cacheDisabled: true });
await send('Page.navigate', { url });
await esperar(1500);
await evaluar(`document.querySelector('.app[data-app="Marble 3D"]').click()`);
await esperar(3000);
const perfilar = process.env.PERFIL === '1';
if (perfilar) { await send('Profiler.enable'); await send('Profiler.start'); }
for (const lote of lotes) {
  const r = await evaluar(`(() => {
    const m = window.NucleoMotor;
    if (!m || typeof m.ejecutarIPA !== 'function') return { error: 'sin ejecutarIPA' };
    const pasos = () => JSON.parse(m.estado()).pasos;
    const p0 = pasos(), t0 = performance.now();
    let hechos = 0;
    while (hechos < ${pasosLote}) { m.ejecutarIPA(${lote}); hechos += ${lote}; }
    const dt = (performance.now() - t0) / 1000;
    return { lote: ${lote}, pasos: pasos() - p0, segundos: dt };
  })()`);
  if (r.error) { console.log(JSON.stringify(r)); continue; }
  console.log(JSON.stringify({ ...r, pasosPorSegundo: Math.round(r.pasos / r.segundos) }));
}
if (perfilar) {
  const { profile } = await send('Profiler.stop');
  const nodos = new Map(profile.nodes.map((n) => [n.id, n]));
  const dt = profile.timeDeltas || [];
  const porFuncion = new Map();
  for (let i = 0; i < profile.samples.length; i++) {
    const n = nodos.get(profile.samples[i]);
    const cf = n && n.callFrame ? n.callFrame : {};
    const clave = (cf.functionName || '(anónima)') + ' ' + (cf.url || '');
    porFuncion.set(clave, (porFuncion.get(clave) || 0) + (dt[i] || 0));
  }
  const top = [...porFuncion.entries()].sort((a, b) => b[1] - a[1]).slice(0, 15);
  for (const [k, us] of top) console.log((us / 1000).toFixed(0) + 'ms', k);
}
ws.close();
