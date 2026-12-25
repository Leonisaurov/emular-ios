import { readFile } from 'node:fs/promises';

// Verificación funcional end-to-end del motor real mediante CDP directo.
// Comprueba que el WASM cargó, que la demo se ejecutó y que el debugger
// muestra registros, memoria y desensamblado procedentes del emulador.
// Uso: node scripts/engine-check.mjs [url]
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
const evaluar = async (expression) => {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails));
  return r.result.value;
};

const errores = [];
on('Runtime.exceptionThrown', ({ exceptionDetails }) => errores.push(exceptionDetails?.exception?.description ?? exceptionDetails?.text ?? 'excepción'));
on('Log.entryAdded', ({ entry }) => { if (entry.level === 'error') errores.push(entry.text); });

await send('Runtime.enable');
await send('Log.enable');
await send('Page.enable');
await send('Network.enable');
await send('Network.setCacheDisabled', { cacheDisabled: true });
await send('Page.navigate', { url });

// Esperar a que Go registre el motor y cargue la demo inicial.
let listo = false;
for (let i = 0; i < 120; i++) {
  listo = await evaluar(`(() => {
    var e = document.getElementById('control-estado');
    return !!(window.NucleoMotor && e && e.textContent && e.textContent.indexOf('pasos=') !== -1);
  })()`);
  if (listo) break;
  await new Promise((r) => setTimeout(r, 100));
}

// Ejecutar un lote completo desde el botón real de la interfaz.
await evaluar(`document.getElementById('btn-ejecutar').click()`);
await new Promise((r) => setTimeout(r, 250));

const observado = await evaluar(`(() => {
  const t = (id) => { const n = document.getElementById(id); return n ? n.textContent : null; };
  const snap = window.NucleoMotor ? JSON.parse(window.NucleoMotor.estado()) : null;
  return {
    motor: typeof window.NucleoMotor,
    version: window.NucleoMotor ? window.NucleoMotor.version() : null,
    engineState: t('engine-state'),
    controlEstado: t('control-estado'),
    regR0: t('reg-r0'),
    regR1: t('reg-r1'),
    regPC: t('reg-pc'),
    regCPSR: t('reg-cpsr'),
    desasm: t('disassembly'),
    filasMemoria: document.querySelectorAll('#memory-dump .mem-row').length,
    lineasLog: document.querySelectorAll('#boot-log li').length,
    hintRegistros: t('hint-registers'),
    snap: snap && { pasos: snap.pasos, estado: snap.estado, modo: snap.modo, terminada: snap.terminada,
                    simbolos: snap.simbolos, banderas: snap.banderas, desensamblado: snap.desensamblado }
  };
})()`);

// Segunda fase: seleccionar un icono del launcher carga su demo real.
await evaluar(`window.NucleoUI.selectApp('Señal')`);
await new Promise((r) => setTimeout(r, 300));
await evaluar(`document.getElementById('btn-ejecutar').click()`);
await new Promise((r) => setTimeout(r, 300));
const segunda = await evaluar(`(() => ({
  controlEstado: document.getElementById('control-estado').textContent,
  lsl: window.NucleoMotor.leerSimbolo('lsl'),
  rrx: window.NucleoMotor.leerSimbolo('rrx'),
  app: document.getElementById('selected-app').textContent,
  bundle: document.getElementById('selected-bundle').textContent
}))()`);

// Tercera fase: servicios HLE y superficie de frameworks en la UI.
await evaluar(`window.NucleoUI.selectApp('Ajustes')`);
await new Promise((r) => setTimeout(r, 300));
await evaluar(`document.getElementById('btn-ejecutar').click()`);
await new Promise((r) => setTimeout(r, 300));
const tercera = await evaluar(`(() => {
  const filas = Array.from(document.querySelectorAll('#framework-list .fw'));
  const webkit = filas.filter((f) => f.querySelector('.fw__name').textContent === 'WebKit');
  return {
    app: document.getElementById('selected-app').textContent,
    tick: window.NucleoMotor.leerSimbolo('tick'),
    copia: window.NucleoMotor.memoria('0x110', 1),
    webkit: webkit.length ? webkit[0].querySelector('.fw__state').textContent : null,
    filas: filas.length
  };
})()`);

// Cuarta fase: proveedores HLE activados desde una demo de frameworks.
await evaluar(`window.NucleoUI.selectApp('Galería')`);
await new Promise((r) => setTimeout(r, 300));
await evaluar(`document.getElementById('btn-ejecutar').click()`);
await new Promise((r) => setTimeout(r, 300));
const cuarta = await evaluar(`(() => {
  const estados = {};
  Array.from(document.querySelectorAll('#framework-list .fw')).forEach((f) => {
    estados[f.querySelector('.fw__name').textContent] = f.querySelector('.fw__state').textContent;
  });
  return {
    app: document.getElementById('selected-app').textContent,
    bundle: document.getElementById('selected-bundle').textContent,
    foundation: estados.Foundation, avfoundation: estados.AVFoundation, webkit: estados.WebKit
  };
})()`);

// Quinta fase: binario Mach-O propio con símbolos undefined resueltos por dyld.
await evaluar(`(() => {
  const selector = document.getElementById('demo-select');
  selector.value = 'dyld';
  selector.dispatchEvent(new Event('change'));
})()`);
await new Promise((r) => setTimeout(r, 300));
await evaluar(`document.getElementById('btn-ejecutar').click()`);
await new Promise((r) => setTimeout(r, 300));
const dyld = await evaluar(`(() => {
  const snap = JSON.parse(window.NucleoMotor.estado());
  return {
    app: document.getElementById('selected-app').textContent,
    resoluciones: snap.resoluciones.length,
    resueltas: snap.resueltas,
    stubs: snap.dyld_stubs ? Object.keys(snap.dyld_stubs).length : 0,
    ligadas: snap.ligadas ? snap.ligadas.length : 0,
    mensajes: snap.mensajes,
    scaffold: snap.marcos ? snap.marcos.UIKit : null,
    dyldEnLog: document.getElementById('boot-log').textContent.indexOf('dyld') !== -1
  };
})()`);

// Sexta fase: IPA propio ejecutado con dyld real (dependencias + enlaces).
await evaluar(`(() => {
  const selector = document.getElementById('demo-select');
  selector.value = 'dyld-ipa';
  selector.dispatchEvent(new Event('change'));
})()`);
await new Promise((r) => setTimeout(r, 300));
await evaluar(`document.getElementById('btn-ejecutar').click()`);
await new Promise((r) => setTimeout(r, 300));
const ipa = await evaluar(`(() => {
  const snap = JSON.parse(window.NucleoMotor.estado());
  return {
    app: document.getElementById('selected-app').textContent,
    dependencias: snap.dependencias ? snap.dependencias.length : 0,
    dependenciasResueltas: snap.dependencias ? snap.dependencias.filter((d) => d.resuelta).length : 0,
    enlace: snap.enlaces ? snap.enlaces._NSLog : null,
    ligadas: snap.ligadas ? snap.ligadas.length : 0,
    mensajes: snap.mensajes
  };
})()`);

// Séptima fase: demo AArch64 integrada en la máquina y el debugger.
await evaluar(`(() => {
  const selector = document.getElementById('demo-select');
  selector.value = 'aarch64';
  selector.dispatchEvent(new Event('change'));
})()`);
await new Promise((r) => setTimeout(r, 300));
await evaluar(`document.getElementById('btn-ejecutar').click()`);
await new Promise((r) => setTimeout(r, 300));
const a64 = await evaluar(`(() => {
  const snap = JSON.parse(window.NucleoMotor.estado());
  return {
    app: document.getElementById('selected-app').textContent,
    modo: snap.modo, pc64: snap.pc64, x0: snap.registros64 ? snap.registros64[0] : null,
    x1: snap.registros64 ? snap.registros64[1] : null,
    regUI: document.getElementById('reg-r0').textContent,
    terminada: snap.terminada
  };
})()`);

// Octava fase: planificador cooperativo de dos hilos en el navegador.
const hilos = await evaluar(`(async () => {
  const texto = await (await fetch('demos/hud.json', { cache: 'no-store' })).text();
  const creado = window.NucleoMotor.crearHilos(2);
  const c0 = window.NucleoMotor.cargarHilo(0, texto);
  const c1 = window.NucleoMotor.cargarHilo(1, texto);
  const estado = JSON.parse(window.NucleoMotor.ejecutarHilos(200));
  return { creado, c0, c1, numero: estado.length,
           resultados: estado.map((s) => s.simbolos.resultado),
           pasos: estado.map((s) => s.pasos),
           terminadas: estado.map((s) => s.terminada) };
})()`);

// Novena fase: operaciones AArch64 ampliadas en el navegador.
await evaluar(`(() => {
  const selector = document.getElementById('demo-select');
  selector.value = 'a64b';
  selector.dispatchEvent(new Event('change'));
})()`);
await new Promise((r) => setTimeout(r, 300));
await evaluar(`document.getElementById('btn-ejecutar').click()`);
await new Promise((r) => setTimeout(r, 300));
const a64b = await evaluar(`(() => {
  const snap = JSON.parse(window.NucleoMotor.estado());
  return {
    app: document.getElementById('selected-app').textContent,
    modo: snap.modo, x1: snap.registros64[1], x2: snap.registros64[2],
    x3: snap.registros64[3], x4: snap.registros64[4], terminada: snap.terminada
  };
})()`);

// Comprobar la carrera de entrega: el flag puede estar listo antes del mensaje.
const ordenMensajesWorkers = await evaluar(`(async () => {
  const WorkerReal = window.Worker;
  let listos = 0;
  let respuestas = 0;
  let enviadosAntesDeListo = 0;
  window.Worker = class {
    constructor() {
      this.terminado = false;
      this.listo = false;
      const trabajador = this;
      this.timerListo = globalThis.setTimeout(() => {
        if (trabajador.terminado) return;
        trabajador.listo = true;
        listos++;
        trabajador.onmessage({ data: { listo: true } });
      }, 25);
    }
    postMessage(datos) {
      const trabajador = this;
      if (!trabajador.listo) enviadosAntesDeListo++;
      Atomics.store(new Int32Array(datos.sab), datos.slot, 1);
      trabajador.timerObsoleto = globalThis.setTimeout(() => {
        if (trabajador.terminado) return;
        trabajador.onmessage({ data: { id: datos.id + 100, estado: { pasos: -1 } } });
        trabajador.onmessage({ data: { id: 1 - datos.id, estado: { pasos: -1 } } });
      }, 0);
      trabajador.timerRespuesta = globalThis.setTimeout(() => {
        if (trabajador.terminado) return;
        respuestas++;
        const respuesta = { data: {
          id: datos.id,
          estado: { pasos: 46, simbolos: { resultado: '00000104' } }
        } };
        const entregar = trabajador.onmessage;
        entregar(respuesta);
        entregar(respuesta);
      }, 100);
    }
    terminate() {
      this.terminado = true;
      globalThis.clearTimeout(this.timerListo);
      globalThis.clearTimeout(this.timerObsoleto);
      globalThis.clearTimeout(this.timerRespuesta);
    }
  };
  try {
    const estados = await window.NucleoMotor.hilosReales(2);
    return {
      numero: Array.isArray(estados) ? estados.length : 0,
      resultados: Array.isArray(estados) ? estados.map((s) => s && s.simbolos ? s.simbolos.resultado : null) : [],
      pasos: Array.isArray(estados) ? estados.map((s) => s ? s.pasos : null) : [],
      listos, respuestas, enviadosAntesDeListo
    };
  } finally {
    window.Worker = WorkerReal;
  }
})()`);

// Décima fase: Web Workers reales sincronizados con SharedArrayBuffer.
const workers = await evaluar(`(async () => {
  const estados = await window.NucleoMotor.hilosReales(2);
  const repetidos = await window.NucleoMotor.hilosReales(2);
  return {
    aislado: crossOriginIsolated,
    sab: typeof SharedArrayBuffer !== 'undefined',
    worker: typeof Worker !== 'undefined',
    numero: Array.isArray(estados) ? estados.length : 0,
    resultados: Array.isArray(estados) ? estados.map((s) => s && s.simbolos ? s.simbolos.resultado : null) : [],
    pasos: Array.isArray(estados) ? estados.map((s) => s ? s.pasos : null) : [],
    repetidos: Array.isArray(repetidos) ? repetidos.map((s) => s && s.simbolos ? s.simbolos.resultado : null) : []
  };
})()`);

// Timeout real conservado (8 s), acelerado aquí para comprobar limpieza sin esperar la ventana completa.
const timeoutWorkers = await evaluar(`(async () => {
  const WorkerReal = window.Worker;
  const timeoutReal = globalThis.setTimeout;
  let terminados = 0;
  window.Worker = class {
    postMessage() {}
    terminate() { terminados++; }
  };
  globalThis.setTimeout = function (fn, ms) {
    return timeoutReal(fn, ms === 8000 ? 0 : ms);
  };
  try {
    const resultado = await window.NucleoMotor.hilosReales(1);
    return { resultado, terminados };
  } finally {
    globalThis.setTimeout = timeoutReal;
    window.Worker = WorkerReal;
  }
})()`);

const errorCrearWorker = await evaluar(`(async () => {
  const WorkerReal = window.Worker;
  let creados = 0;
  let terminados = 0;
  window.Worker = class {
    constructor() {
      creados++;
      if (creados === 2) throw new Error('creación simulada');
    }
    postMessage() {}
    terminate() { terminados++; }
  };
  try {
    const resultado = await window.NucleoMotor.hilosReales(2);
    return { resultado, creados, terminados };
  } finally {
    window.Worker = WorkerReal;
  }
})()`);

const errorEnviarWorker = await evaluar(`(async () => {
  const WorkerReal = window.Worker;
  let terminados = 0;
  window.Worker = class {
    constructor() {
      const trabajador = this;
      globalThis.setTimeout(() => trabajador.onmessage({ data: { listo: true } }), 0);
    }
    postMessage() { throw new Error('envío simulado'); }
    terminate() { terminados++; }
  };
  try {
    const resultado = await window.NucleoMotor.hilosReales(1);
    return { resultado, terminados };
  } finally {
    window.Worker = WorkerReal;
  }
})()`);

// Undécima fase: pares, ADR y saltos de bit en AArch64.
await evaluar(`(() => {
  const selector = document.getElementById('demo-select');
  selector.value = 'a64c';
  selector.dispatchEvent(new Event('change'));
})()`);
await new Promise((r) => setTimeout(r, 300));
await evaluar(`document.getElementById('btn-ejecutar').click()`);
await new Promise((r) => setTimeout(r, 300));
const a64c = await evaluar(`(() => {
  const snap = JSON.parse(window.NucleoMotor.estado());
  return {
    app: document.getElementById('selected-app').textContent,
    modo: snap.modo,
    x3: snap.registros64[3], x4: snap.registros64[4], x5: snap.registros64[5],
    terminada: snap.terminada
  };
})()`);

// Duodécima fase: recompilación A32 -> WASM y benchmark comparativo.
const jit = await evaluar(`(async () => {
  const programa = '010ca0e30710a0e3012080e0002080e5';
  const base64 = window.NucleoMotor.recompilar(programa);
  if (typeof base64 !== 'string' || base64.startsWith('error:')) {
    return { error: String(base64) };
  }
  const bytes = Uint8Array.from(atob(base64), (c) => c.charCodeAt(0));
  const modulo = await WebAssembly.instantiate(bytes, {});
  const run = modulo.instance.exports.run;
  const memoria = new Uint32Array(modulo.instance.exports.memory.buffer);
  run();
  const valorCompilado = memoria[0x100 / 4];

  const json = await (await fetch('demos/jit.json', { cache: 'no-store' })).text();
  window.NucleoMotor.cargar(json);
  let inicio = performance.now();
  for (let i = 0; i < 1000; i++) {
    window.NucleoMotor.reiniciar();
    window.NucleoMotor.ejecutar(10);
  }
  const interpreterMs = performance.now() - inicio;
  inicio = performance.now();
  for (let i = 0; i < 1000; i++) run();
  const compiladoMs = performance.now() - inicio;

  // Bucle representativo: suma un arreglo de 64 palabras con LDR/ADD/SUBS/BNE.
  // El mismo programa se ejecuta recompilado y por el intérprete del motor.
  const programaBucle = '011ca0e3023ca0e30020a0e30a5ca0e3000091e5050000eb041081e2013053e2010053e3f9ffffaa002085e51eff2fe1002082e01eff2fe1';
  const b64Bucle = window.NucleoMotor.recompilar(programaBucle);
  if (typeof b64Bucle !== 'string' || b64Bucle.startsWith('error:')) {
    return { error: String(b64Bucle) };
  }
  const bytesBucle = Uint8Array.from(atob(b64Bucle), (c) => c.charCodeAt(0));
  const moduloBucle = await WebAssembly.instantiate(bytesBucle, {});
  const runBucle = moduloBucle.instance.exports.run;
  const memoriaBucle = new Uint32Array(moduloBucle.instance.exports.memory.buffer);
  for (let k = 0; k < 512; k++) memoriaBucle[(0x100 >> 2) + k] = 1;
  inicio = performance.now();
  for (let i = 0; i < 1000; i++) { memoriaBucle[0xA00 >> 2] = 0; runBucle(); }
  const compiladoBucleMs = performance.now() - inicio;
  const valorBucle = memoriaBucle[0xA00 >> 2];
  const jsonBucle = await (await fetch('demos/jit-bucle.json', { cache: 'no-store' })).text();
  window.NucleoMotor.cargar(jsonBucle);
  inicio = performance.now();
  for (let i = 0; i < 1000; i++) {
    window.NucleoMotor.reiniciar();
    window.NucleoMotor.ejecutar(4000);
  }
  const interpreterBucleMs = performance.now() - inicio;
  // memoria(dir,n) devuelve los bytes en orden de memoria: se invierte para
  // reconstruir el entero little-endian (0xA00 = 2560).
  const hexBucle = window.NucleoMotor.memoria('2560', 4);
  const valorBucleInterp = parseInt(hexBucle.match(/../g).reverse().join(''), 16);

  // Bloque Thumb real (el IPA es 98,6 % Thumb): bucle de suma con SUBS/BNE.
  const programaThumb = '002408bf0524402120230022c025086812180431013bfad112192a607047';
  const b64Thumb = window.NucleoMotor.recompilarThumb(programaThumb);
  if (typeof b64Thumb !== 'string' || b64Thumb.startsWith('error:')) {
    return { error: String(b64Thumb) };
  }
  const bytesThumb = Uint8Array.from(atob(b64Thumb), (c) => c.charCodeAt(0));
  const moduloThumb = await WebAssembly.instantiate(bytesThumb, {});
  const runThumb = moduloThumb.instance.exports.run;
  const memoriaThumb = new Uint32Array(moduloThumb.instance.exports.memory.buffer);
  for (let k = 0; k < 32; k++) memoriaThumb[(0x40 >> 2) + k] = 1;
  inicio = performance.now();
  for (let i = 0; i < 1000; i++) { memoriaThumb[0xC0 >> 2] = 0; runThumb(); }
  const compiladoThumbMs = performance.now() - inicio;
  const valorThumb = memoriaThumb[0xC0 >> 2];
  const jsonThumb = await (await fetch('demos/jit-thumb.json', { cache: 'no-store' })).text();
  window.NucleoMotor.cargar(jsonThumb);
  inicio = performance.now();
  for (let i = 0; i < 1000; i++) {
    window.NucleoMotor.reiniciar();
    window.NucleoMotor.ejecutar(400);
  }
  const interpreterThumbMs = performance.now() - inicio;
  const hexThumb = window.NucleoMotor.memoria('192', 4);
  const valorThumbInterp = parseInt(hexThumb.match(/../g).reverse().join(''), 16);

  // Frontera SVC/HLE: el bloque compilado devuelve el control en el SVC y se
  // reanuda en otra función exportada, con el marco de registros en memoria
  // lineal (entrar/salir). El CPSR viaja en el marco: al salir se conservan los
  // bits que no son N/Z/C/V y se actualizan las banderas.
  const programaFrontera = '012105df40187047';
  const b64Frontera = window.NucleoMotor.recompilarThumb(programaFrontera);
  if (typeof b64Frontera !== 'string' || b64Frontera.startsWith('error:')) {
    return { error: String(b64Frontera) };
  }
  const bytesFrontera = Uint8Array.from(atob(b64Frontera), (c) => c.charCodeAt(0));
  const moduloFrontera = await WebAssembly.instantiate(bytesFrontera, {});
  const expFrontera = moduloFrontera.instance.exports;
  const memoriaFrontera = new Uint32Array(expFrontera.memory.buffer);
  const marco = 0x1000 >> 2;
  let valorFrontera = 0;
  let cpsrFrontera = 0;
  inicio = performance.now();
  for (let i = 0; i < 1000; i++) {
    memoriaFrontera[marco] = 0;              // r0
    memoriaFrontera[marco + 1] = 0;          // r1
    memoriaFrontera[marco + (0x3C >> 2)] = 0x40A; // CPSR con bits IT
    expFrontera.entrar();
    expFrontera.run();                      // corre hasta el SVC
    memoriaFrontera[marco] = 0xFFFFFFFF;     // r0 para que la suma desborde
    expFrontera.entrar();
    expFrontera.bloque1();                  // adds r0, r0, r1
    expFrontera.salir();
    valorFrontera = memoriaFrontera[marco];
    cpsrFrontera = memoriaFrontera[marco + (0x3C >> 2)];
  }
  const fronteraMs = performance.now() - inicio;

  // Híbrido real: intérprete Go hasta el SVC, bloque recompilado y vuelta al
  // intérprete con el marco completo (r0..r15, CPSR, Thumb, VFP).
  const demoHibrido = {
    id: 'demo.nucleo.jit-hibrido', bundle: 'demo.nucleo.jit-hibrido', version: '1.0.0',
    entry: '0x8000', modo: 'thumb16',
    segments: [{ addr: '0x8000', data: '012105df401800df' }],
    simbolos: { entrada: '0x8000' }
  };
  const palabrasDeHex = (h) => {
    const b = h.match(/../g) || [];
    const w = [];
    for (let k = 0; k + 4 <= b.length; k += 4) {
      w.push(parseInt(b[k + 3] + b[k + 2] + b[k + 1] + b[k], 16) >>> 0);
    }
    return w;
  };
  const hexDePalabras = (w) => w.map((v) => [v & 0xFF, (v >>> 8) & 0xFF, (v >>> 16) & 0xFF, (v >>> 24) & 0xFF]
    .map((x) => x.toString(16).padStart(2, '0')).join('')).join('');
  const fijarR0 = (r0) => {
    const w = palabrasDeHex(window.NucleoMotor.marcoLeer());
    w[0] = r0;
    return window.NucleoMotor.marcoFijar(hexDePalabras(w));
  };
  // Ruta pura: el intérprete ejecuta todo, SVC incluido.
  window.NucleoMotor.cargar(JSON.stringify(demoHibrido));
  window.NucleoMotor.reiniciar();
  fijarR0(0x10);
  for (let k = 0; k < 50; k++) {
    const e = JSON.parse(window.NucleoMotor.paso(1));
    if (parseInt(e.registros[15], 16) === 0x8006) break;
  }
  const marcoPuro = palabrasDeHex(window.NucleoMotor.marcoLeer());
  // Ruta híbrida: Go hasta el SVC, bloque wasm, y de vuelta a Go.
  window.NucleoMotor.cargar(JSON.stringify(demoHibrido));
  window.NucleoMotor.reiniciar();
  fijarR0(0x10);
  for (let k = 0; k < 50; k++) {
    const e = JSON.parse(window.NucleoMotor.paso(1));
    if (parseInt(e.registros[15], 16) === 0x8002) break;
  }
  const antes = palabrasDeHex(window.NucleoMotor.marcoLeer());
  for (let k = 0; k < 8; k++) memoriaFrontera[marco + k] = antes[k];
  memoriaFrontera[marco + (0x3C >> 2)] = antes[16];
  expFrontera.entrar();
  expFrontera.bloque1();
  expFrontera.salir();
  const despues = antes.slice();
  for (let k = 0; k < 8; k++) despues[k] = memoriaFrontera[marco + k];
  despues[16] = memoriaFrontera[marco + (0x3C >> 2)];
  despues[15] = 0x8006;
  window.NucleoMotor.marcoFijar(hexDePalabras(despues));
  const marcoHibrido = palabrasDeHex(window.NucleoMotor.marcoLeer());
  const camposMarco = [0, 1, 2, 3, 4, 5, 6, 7, 16];
  let hibridoIgual = true;
  for (const k of camposMarco) {
    if (marcoPuro[k] !== marcoHibrido[k]) hibridoIgual = false;
  }
  return {
    valorCompilado: '0x' + valorCompilado.toString(16).toUpperCase(),
    interpreterMs: Number(interpreterMs.toFixed(2)),
    compiladoMs: Number(compiladoMs.toFixed(2)),
    valorBucle,
    valorBucleInterp,
    interpreterBucleMs: Number(interpreterBucleMs.toFixed(2)),
    compiladoBucleMs: Number(compiladoBucleMs.toFixed(2)),
    valorThumb,
    valorThumbInterp,
    interpreterThumbMs: Number(interpreterThumbMs.toFixed(2)),
    compiladoThumbMs: Number(compiladoThumbMs.toFixed(2)),
    valorFrontera,
    cpsrFrontera,
    fronteraMs: Number(fronteraMs.toFixed(2)),
    hibridoIgual,
    marcoPuro: marcoPuro.slice(0, 8).join(','),
    marcoHibrido: marcoHibrido.slice(0, 8).join(',')
  };
})()`);

// Decimotercera fase: PUSH/POP Thumb16 en el navegador.
await evaluar(`(() => {
  const selector = document.getElementById('demo-select');
  selector.value = 'thumb-pila';
  selector.dispatchEvent(new Event('change'));
})()`);
await new Promise((r) => setTimeout(r, 300));
await evaluar(`document.getElementById('btn-ejecutar').click()`);
await new Promise((r) => setTimeout(r, 300));
const pila = await evaluar(`(() => {
  const snap = JSON.parse(window.NucleoMotor.estado());
  return {
    app: document.getElementById('selected-app').textContent,
    modo: snap.modo, r0: snap.registros[0], r1: snap.registros[1],
    sp: snap.registros[13], terminada: snap.terminada
  };
})()`);

// Decimocuarta fase: byte/halfword y BLR en AArch64.
await evaluar(`(() => {
  const selector = document.getElementById('demo-select');
  selector.value = 'a64d';
  selector.dispatchEvent(new Event('change'));
})()`);
await new Promise((r) => setTimeout(r, 300));
await evaluar(`document.getElementById('btn-ejecutar').click()`);
await new Promise((r) => setTimeout(r, 300));
const a64d = await evaluar(`(() => {
  const snap = JSON.parse(window.NucleoMotor.estado());
  return {
    app: document.getElementById('selected-app').textContent,
    modo: snap.modo, x1: snap.registros64[1], x3: snap.registros64[3],
    lr: snap.registros64[30], terminada: snap.terminada
  };
})()`);

// Fase opcional: IPA real proporcionado por el usuario (IPA_PATH). El archivo
// se lee fuera del repositorio y se envía como base64 al motor js/wasm.
let ipaReal = null;
if (process.env.IPA_PATH) {
  const datos = await readFile(process.env.IPA_PATH);
  const base64 = datos.toString('base64');
  const cargado = await evaluar(`window.NucleoMotor.cargarIPA(${JSON.stringify(base64)})`);
  const antes = typeof cargado === 'string' ? JSON.parse(cargado) : cargado;
  const despues = await evaluar(`(() => {
    const s = window.NucleoMotor.ejecutar(2000);
    const snap = JSON.parse(s);
    return { pasos: snap.pasos, modo: snap.modo, recursos: snap.recursos,
             bytes: snap.bytes_recursos, resueltas: snap.resueltas,
             icono: typeof snap.icono === 'string' && snap.icono.length > 0,
             trama: snap.trama_hash, pixeles: snap.pixeles,
             etiqueta: document.getElementById('gl-trama') ? document.getElementById('gl-trama').textContent : null,
             mensajes: snap.mensajes, error: snap.error };
  })()`);
  ipaReal = { bundle: antes.mensajes && antes.mensajes[antes.mensajes.length - 1],
              recursos: antes.recursos, bytes: antes.bytes_recursos,
              paso: despues };
}

const constMotor = observado.motor === 'object';
const estadoOk = observado.snap && observado.snap.pasos === 46 && observado.snap.terminada === true;
const realOk = observado.regR0 === '0x00000000' && observado.regR1 === '0x00000037' &&
  observado.controlEstado && observado.controlEstado.indexOf('resultado=00000037') !== -1;
const uiOk = observado.filasMemoria === 8 && observado.desasm && observado.desasm.length > 0 &&
  observado.hintRegistros && observado.hintRegistros.indexOf('reales') !== -1;
const launcherOk = segunda.lsl === '0000000C' && segunda.rrx === '00000001' &&
  segunda.app === 'Señal' && segunda.bundle === 'demo.nucleo.senal';
const hleOk = tercera.app === 'Ajustes' && tercera.tick === '00000003' &&
  tercera.copia === '5A' && tercera.webkit === 'ACTIVO' && tercera.filas === 7;
const frameworksOk = cuarta.app === 'Galería' && cuarta.bundle === 'demo.nucleo.frameworks' &&
  cuarta.foundation === 'ACTIVO' && cuarta.avfoundation === 'ACTIVO' && cuarta.webkit === 'PENDIENTE';
const dyldOk = dyld.app === 'Dyld' && dyld.resoluciones === 6 && dyld.resueltas === 5 &&
  dyld.stubs === 6 && dyld.ligadas === 5 && dyld.mensajes.includes('Hi') &&
  dyld.scaffold === 'activo' && dyld.dyldEnLog;
const ipaOk = ipa.app === 'Launcher' && ipa.dependencias === 2 && ipa.dependenciasResueltas === 2 &&
  ipa.enlace === '0x3000/Foundation' && ipa.ligadas === 5 &&
  ipa.mensajes.includes('Hi') && ipa.mensajes.includes('UI listo');
const a64Ok = a64.app === 'AArch64' && a64.modo === 'aarch64' &&
  a64.pc64 === '0000000000008014' && a64.x0 === '000000000000002A' &&
  a64.x1 === '000000000000002A' && a64.regUI === '0x000000000000002A' && a64.terminada;
const hilosOk = hilos.numero === 2 && hilos.resultados.join(',') === '00000104,00000104' &&
  hilos.pasos.join(',') === '46,46' && hilos.terminadas.join(',') === 'true,true';
const a64bOk = a64b.app === 'A64-Ops' && a64b.modo === 'aarch64' &&
  a64b.x1 === '000000000000000A' && a64b.x2 === '0000000000000028' &&
  a64b.x3 === '0000000000000001' && a64b.x4 === '000000000000000A' && a64b.terminada;
const workersOk = workers.aislado === true && workers.sab === true && workers.worker === true &&
  workers.numero === 2 && workers.resultados.join(',') === '00000104,00000104' &&
  workers.pasos.join(',') === '46,46' && workers.repetidos.join(',') === '00000104,00000104';
const ordenMensajesOk = ordenMensajesWorkers.numero === 2 &&
  ordenMensajesWorkers.resultados.join(',') === '00000104,00000104' &&
  ordenMensajesWorkers.pasos.join(',') === '46,46' && ordenMensajesWorkers.listos === 2 &&
  ordenMensajesWorkers.respuestas === 2 && ordenMensajesWorkers.enviadosAntesDeListo === 0;
const timeoutWorkersOk = typeof timeoutWorkers.resultado === 'string' &&
  timeoutWorkers.resultado.indexOf('tiempo de espera agotado') !== -1 &&
  timeoutWorkers.resultado.indexOf('listo=false') !== -1 && timeoutWorkers.terminados === 1;
const errorCrearWorkerOk = typeof errorCrearWorker.resultado === 'string' &&
  errorCrearWorker.resultado.indexOf('creación simulada') !== -1 &&
  errorCrearWorker.creados === 2 && errorCrearWorker.terminados === 1;
const errorEnviarWorkerOk = typeof errorEnviarWorker.resultado === 'string' &&
  errorEnviarWorker.resultado.indexOf('envío simulado') !== -1 && errorEnviarWorker.terminados === 1;
const a64cOk = a64c.app === 'A64-Pares' && a64c.modo === 'aarch64' &&
  a64c.x3 === '0000000000000011' && a64c.x4 === '0000000000000023' &&
  a64c.x5 === '0000000000008024' && a64c.terminada;
const jitOk = jit.valorCompilado === '0x107' && jit.compiladoMs < jit.interpreterMs &&
  jit.valorBucle > 0 && jit.valorBucle === jit.valorBucleInterp &&
  jit.compiladoBucleMs < jit.interpreterBucleMs &&
  jit.valorThumb > 0 && jit.valorThumb === jit.valorThumbInterp &&
  jit.compiladoThumbMs < jit.interpreterThumbMs &&
  jit.valorFrontera === 0 && (jit.cpsrFrontera >>> 28) === 0x6 &&
  (jit.cpsrFrontera & 0x0FFFFFFF) === 0x40A && jit.hibridoIgual === true;
const pilaOk = pila.app === 'Pila' && pila.modo === 'thumb16' &&
  pila.r0 === '00000011' && pila.r1 === '00000022' &&
  pila.sp === '00000200' && pila.terminada;
const a64dOk = a64d.app === 'A64-Bytes' && a64d.modo === 'aarch64' &&
  a64d.x1 === '0000000000000034' && a64d.x3 === '0000000000000034' &&
  a64d.lr === '0000000000008020' && a64d.terminada;
const ipaRealOk = !ipaReal || (ipaReal.recursos > 0 && ipaReal.bytes > 0 &&
  ipaReal.paso.pasos > 0 && ipaReal.paso.modo === 'a32' && !ipaReal.paso.error &&
  ipaReal.paso.icono && ipaReal.paso.etiqueta && ipaReal.paso.etiqueta !== 'sin trama');
const acelerometro = await evaluar(`(() => {
  const m = window.NucleoMotor;
  if (!m || typeof m.acelerometro !== 'function' ||
      typeof m.inclinacionFisica !== 'function' || typeof m.entrada !== 'function') {
    return { disponible: false };
  }
  const rawRespuesta = m.acelerometro(2, -3, 4);
  const raw = JSON.parse(m.entrada());
  const poseRespuesta = m.inclinacionFisica(0, 30, 90);
  const pose = JSON.parse(m.entrada());
  const magnitud = Math.hypot(pose.acelX, pose.acelY, pose.acelZ);
  m.inclinacionFisica(0, 0, 0);
  return { disponible: true, rawRespuesta, raw,
    poseRespuesta, pose, magnitud };
})()`);
const acelerometroOk = acelerometro.disponible &&
  !String(acelerometro.rawRespuesta).startsWith('error:') &&
  !String(acelerometro.poseRespuesta).startsWith('error:') &&
  acelerometro.raw.acelX === 2 && acelerometro.raw.acelY === -3 && acelerometro.raw.acelZ === 4 &&
  Math.abs(acelerometro.pose.acelX) < 1e-6 &&
  Math.abs(acelerometro.pose.acelY + 0.5) < 1e-6 &&
  Math.abs(acelerometro.pose.acelZ + Math.sqrt(3) / 2) < 1e-6 &&
  Math.abs(acelerometro.magnitud - 1) < 1e-6;
const ok = listo && constMotor && estadoOk && realOk && uiOk && launcherOk && hleOk && frameworksOk && dyldOk && ipaOk && a64Ok && hilosOk && a64bOk && ordenMensajesOk && workersOk && timeoutWorkersOk && errorCrearWorkerOk && errorEnviarWorkerOk && a64cOk && jitOk && pilaOk && a64dOk && ipaRealOk && acelerometroOk && errores.length === 0;

console.log(JSON.stringify({
  comprobacionesWorkers: {
    orden: { ok: !!ordenMensajesOk, datos: ordenMensajesWorkers },
    reales: { ok: !!workersOk, datos: workers },
    timeout: { ok: !!timeoutWorkersOk, datos: timeoutWorkers },
    errorCrear: { ok: !!errorCrearWorkerOk, datos: errorCrearWorker },
    errorEnviar: { ok: !!errorEnviarWorkerOk, datos: errorEnviarWorker }
  },
  listo, motor: observado.motor, version: observado.version,
  engineState: observado.engineState, controlEstado: observado.controlEstado,
  registros: { r0: observado.regR0, r1: observado.regR1, pc: observado.regPC, cpsr: observado.regCPSR },
  desasm: observado.desasm, filasMemoria: observado.filasMemoria,
  lineasLog: observado.lineasLog, snap: observado.snap,
  launcher: segunda,
  hle: tercera,
  frameworks: cuarta,
  dyld: dyld,
  ipa: ipa,
  aarch64: a64,
  hilos: hilos,
  aarch64Ops: a64b,
  ordenMensajesWorkers: ordenMensajesWorkers,
  workers: workers,
  timeoutWorkers: timeoutWorkers,
  errorCrearWorker: errorCrearWorker,
  errorEnviarWorker: errorEnviarWorker,
  aarch64Pares: a64c,
  jit: jit,
  pila: pila,
  aarch64Bytes: a64d,
  ipaReal,
  acelerometro,
  comprobaciones: { listo, motor: constMotor, estado: !!estadoOk, real: !!realOk, ui: !!uiOk, launcher: !!launcherOk, hle: !!hleOk, frameworks: !!frameworksOk, dyld: !!dyldOk, ipa: !!ipaOk, aarch64: !!a64Ok, hilos: !!hilosOk, aarch64Ops: !!a64bOk, ordenMensajesWorkers: !!ordenMensajesOk, workers: !!workersOk, timeoutWorkers: !!timeoutWorkersOk, errorCrearWorker: !!errorCrearWorkerOk, errorEnviarWorker: !!errorEnviarWorkerOk, aarch64Pares: !!a64cOk, jit: !!jitOk, pila: !!pilaOk, aarch64Bytes: !!a64dOk, ipaReal: !!ipaRealOk, sinErrores: errores.length === 0 },
  errores, ok, url,
}, null, 2));

ws.close();
process.exitCode = ok ? 0 : 1;
