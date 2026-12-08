// Medición experimental de la ruta híbrida sobre el IPA real:
// - el intérprete Go avanza hasta un PC compilable;
// - el bloque Thumb se compila bajo demanda desde la memoria emulada y se
//   ejecuta en wasm;
// - en el SVC se devuelve el marco a Go, que ejecuta el servicio;
// - si el bloque no compila, se cae al intérprete.
// Mide pasos del intérprete y de los bloques recompilados en una ventana fija.
const url = 'http://127.0.0.1:8766/?ipa=mm3freeipad';
const limiteMs = Number(process.argv[2] || 20000);
const targets = await (await fetch('http://127.0.0.1:9222/json/list')).json();
const page = targets.find((t) => t.type === 'page');
const ws = new WebSocket(page.webSocketDebuggerUrl);
const pending = new Map();
let seq = 0;
ws.addEventListener('message', (e) => {
  const m = JSON.parse(e.data);
  if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
});
await new Promise((res, rej) => { ws.addEventListener('open', res, { once: true }); ws.addEventListener('error', rej, { once: true }); });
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

const salida = await evaluar(`(async () => {
  const m = window.NucleoMotor;
  const palabrasDeHex = (h) => {
    const b = h.match(/../g) || [];
    const w = [];
    for (let k = 0; k + 4 <= b.length; k += 4) w.push(parseInt(b[k+3]+b[k+2]+b[k+1]+b[k], 16) >>> 0);
    return w;
  };
  const hexDePalabras = (w) => w.map((v) => [v & 0xFF, (v >>> 8) & 0xFF, (v >>> 16) & 0xFF, (v >>> 24) & 0xFF]
    .map((x) => x.toString(16).padStart(2, '0')).join('')).join('');
  const pcActual = () => parseInt(JSON.parse(m.estado()).registros[15], 16);
  const pasos = () => JSON.parse(m.estado()).pasos;
  const cache = new Map();
  const moduloDe = async (pc) => {
    if (cache.has(pc)) return cache.get(pc);
    const bytes = m.memoria(String(pc), 128);
    if (!bytes || bytes.length < 16) return null;
    const b64 = m.recompilarThumb(bytes);
    let entrada = null;
    if (typeof b64 === 'string' && !b64.startsWith('error:')) {
      const bin = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
      const mod = await WebAssembly.instantiate(bin, {});
      entrada = { exp: mod.instance.exports, mem: new Uint32Array(mod.instance.exports.memory.buffer) };
    }
    cache.set(pc, entrada);
    return entrada;
  };
  const marco = 0x1000 >> 2;
  const inicio = performance.now();
  let pasosGo = 0;
  let pasosBloque = 0;
  let bloques = 0;
  let caidas = 0;
  let fronteras = 0;
  let pasosPrevios = pasos();
  let primeraRespuesta = '';
  while (performance.now() - inicio < ${limiteMs}) {
    const pc = pcActual();
    const mod = await moduloDe(pc);
    if (!mod) {
      const antesFallback = pasos();
      const resp = String(m.ejecutar(20000));
      if (caidas === 0) primeraRespuesta = resp.slice(0, 300);
      pasosGo += pasos() - antesFallback;
      caidas++;
      continue;
    }
    const antes = palabrasDeHex(m.marcoLeer());
    for (let k = 0; k < 8; k++) mod.mem[marco + k] = antes[k];
    mod.mem[marco + (0x3C >> 2)] = antes[16];
    mod.exp.entrar();
    mod.exp.run();
    mod.exp.salir();
    const svcOff = mod.mem[marco + (0x30 >> 2)]; // relativo al inicio del bloque
    const motivo = mod.mem[marco + (0x34 >> 2)];
    const despues = antes.slice();
    for (let k = 0; k < 8; k++) despues[k] = mod.mem[marco + k];
    despues[16] = mod.mem[marco + (0x3C >> 2)];
    if (motivo === 1) {
      // El bloque llegó al SVC: Go ejecuta el servicio.
      despues[15] = pc + svcOff;
      m.marcoFijar(hexDePalabras(despues));
      m.paso(1);
      fronteras++;
      pasosBloque += (svcOff >> 1) + 1;
    } else {
      // Fin de bloque no-SVC (BX LR): se reanuda en LR.
      despues[15] = antes[14];
      m.marcoFijar(hexDePalabras(despues));
      pasosBloque += ((antes[15] - pc) >> 1) + 1;
    }
    bloques++;
    const ahora = pasos();
    pasosGo += ahora - pasosPrevios;
    pasosPrevios = ahora;
  }
  const ms = performance.now() - inicio;
  return {
    ms: Number(ms.toFixed(1)),
    pasosGo, pasosBloque, bloques, caidas, fronteras,
    cacheBloques: cache.size,
    compilables: [...cache.values()].filter((v) => v !== null).length,
    pasosPorSegundo: Math.round((pasosGo + pasosBloque) / (ms / 1000)),
    pasosGoPorSegundo: Math.round(pasosGo / (ms / 1000)),
    primeraRespuesta,
  };
})()`);
console.log(JSON.stringify(salida, null, 2));
ws.close();
