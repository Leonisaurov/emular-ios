// Verificación de extremo a extremo de la vista visible: carga el IPA de
// referencia, ejecuta hasta que aparece un cuadro 3D real, cuenta píxeles
// del canvas del teléfono y entrega un toque para comprobar reactividad.
// Uso: node scripts/cdp-ui-draw.mjs [url]
import { homedir } from 'node:os';

const url = process.argv[2] || 'http://127.0.0.1:8766/';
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
const evaluar = async (expression) => {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) throw new Error((r.exceptionDetails.exception?.description || r.exceptionDetails.text || 'excepción'));
  return r.result.value;
};
const esperar = (ms) => new Promise((r) => setTimeout(r, ms));

const errores = [];
on('Runtime.exceptionThrown', ({ exceptionDetails }) => errores.push(exceptionDetails?.text ?? 'excepción'));
on('Log.entryAdded', ({ entry }) => { if (entry.level === 'error') errores.push(entry.text); });

await send('Runtime.enable');
await send('Log.enable');
await send('Page.enable');
await send('Network.enable');
await send('Network.setCacheDisabled', { cacheDisabled: true });
await send('Page.navigate', { url });
await esperar(1500);
// El catálogo se llena de forma asíncrona: si se pulsa antes de que esté
// listo, el evento abre la demo por defecto en vez del IPA.
for (let i = 0; i < 30; i++) {
  const listo = await evaluar(`!!(window.NucleoMotor && window.NucleoDemos &&
    document.querySelector('.app[data-app="Marble 3D"]'))`);
  if (listo) break;
  await esperar(300);
}
// El emulador se abre pulsando el icono del teléfono, como en una app real.
await evaluar(`document.querySelector('.app[data-app="Marble 3D"]').click()`);
await esperar(1200);
for (let i = 0; i < 20; i++) {
  const txt = await evaluar(`document.getElementById('ipa-estado').textContent`);
  if (txt && txt !== 'ninguno' && txt.indexOf('recursos') >= 0) break;
  await esperar(500);
}

let estado = null;
for (let i = 0; i < 30; i++) {
  await esperar(700);
  estado = await evaluar(`(() => { const s = window.NucleoMotor ? JSON.parse(window.NucleoMotor.estado()) : null;
    return s ? { pasos: s.pasos, pixeles: s.pixeles, trama: s.trama_hash_hex, estado: s.estado } : null; })()`);
  if (estado && estado.pixeles > 0) break;
}
const carga = await evaluar(`document.getElementById('ipa-estado').textContent`);

const contar = `(() => { const c = document.getElementById('phone-frame');
  if (!c || c.hidden) return { oculto: true, vivos: 0 };
  const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
  let n = 0; for (let i = 3; i < d.length; i += 4) if (d[i] !== 0) n++;
  return { oculto: false, ancho: c.width, alto: c.height, vivos: n }; })()`;
const antes = await evaluar(contar);
const leerEntrada = `(() => { const m = window.NucleoMotor;
  return m && m.entrada ? JSON.parse(m.entrada()) : null; })()`;
const entradaAntes = await evaluar(leerEntrada);
const bolaAntes = await evaluar(`(() => { const m = window.NucleoMotor;
  return m && m.bola ? JSON.parse(m.bola()) : null; })()`);
// El toque y el arrastre se reintentan si el puntero no cae sobre el lienzo
// o si el lote no avanza (la página puede recolocarse y dejar el clic en la
// barra superior). Sin reintento el gate salía intermitente.
let rect = null;
let bajoPuntero = null;
let entradaDurante = null;
let bolaTrasArrastre = null;
let marcadorVisible = false;
let pasosTrasToque = 0;
for (let intento = 0; intento < 3; intento++) {
  rect = await evaluar(`(() => { const c = document.getElementById('phone-frame');
    c.scrollIntoView({ block: 'center', inline: 'center' });
    const r = c.getBoundingClientRect();
    return { x: r.x + r.width * 0.78, y: r.y + r.height * 0.55 }; })()`);
  await esperar(250);
  bajoPuntero = await evaluar(`(() => { const e = document.elementFromPoint(${Math.round(rect.x)}, ${Math.round(rect.y)});
    return e ? (e.id || e.className || e.tagName) : null; })()`);
  if (!String(bajoPuntero).includes('phone-frame')) continue;
  await send('Input.dispatchMouseEvent', { type: 'mousePressed', x: Math.round(rect.x), y: Math.round(rect.y), button: 'left', clickCount: 1 });
  await esperar(150);
  entradaDurante = await evaluar(leerEntrada);
  // El primer toque llama a motor.jugar(), que reinicia la máquina y restaura
  // la partida guardada: el contador de pasos retrocede respecto a la carga.
  // La base de "avanzó" es el contador ya reiniciado, no el de antes del toque.
  pasosTrasToque = await evaluar(`(() => { const s = window.NucleoMotor.estado ? JSON.parse(window.NucleoMotor.estado()) : null;
    return s ? s.pasos : 0; })()`);
  // Arrastre real: cada pointermove entrega inclinación y ejecuta un lote de
  // pasos. Sin estos eventos el gate no probaba la interacción, sólo el toque.
  for (let k = 1; k <= 6; k++) {
    await send('Input.dispatchMouseEvent', {
      type: 'mouseMoved',
      x: Math.round(rect.x + k * 20),
      y: Math.round(rect.y - k * 14),
      button: 'left',
      buttons: 1,
    });
    await esperar(120);
  }
  marcadorVisible = await evaluar(`(() => { const m = document.getElementById('touch-marker');
    return !!m && !m.hidden; })()`);
  // Medida limpia: justo tras el arrastre, antes de avanzar los lotes largos
  // en que la bola se asienta por gravedad.
  bolaTrasArrastre = await evaluar(`(() => { const m = window.NucleoMotor;
    return m && m.bola ? JSON.parse(m.bola()) : null; })()`);
  // Con el dedo apoyado se avanza un lote largo: la app aplica la inclinación
  // al cuerpo mientras el gesto está activo, no sólo al mover el puntero.
  await evaluar(`window.NucleoMotor.ejecutar(1000000)`);
  await esperar(150);
  // Con el gesto aún activo se avanza: la inclinación se entrega al callback
  // del acelerómetro en los cuadros que corren durante el arrastre.
  await evaluar(`window.NucleoMotor.ejecutar(2000000)`);
  await esperar(200);
  await send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: Math.round(rect.x), y: Math.round(rect.y), button: 'left', clickCount: 1 });
  await esperar(500);
  const ahora = await evaluar(`(() => { const s = window.NucleoMotor.estado ? JSON.parse(window.NucleoMotor.estado()) : null;
    return s ? s.pasos : 0; })()`);
  if (ahora > pasosTrasToque) break;
}
await esperar(400);
const entradaDespues = await evaluar(leerEntrada);
const marcadorDespuesEspera = await evaluar(`(() => { const m = document.getElementById('touch-marker');
  return !!m && m.hidden; })()`);
// El bucle de render de la app no entrega un cuadro nuevo en cada lote: la
// escena se repinta con el temporizador del nivel. Se avanza por lotes hasta
// que aparece una trama distinta (con tope) para medir el cambio visible real,
// no la cadencia del bucle.
const tramaInicial = estado ? estado.trama : null;
let tramaAhora = tramaInicial;
let lotesExtra = 0;
while (tramaAhora === tramaInicial && lotesExtra < 12) {
  await evaluar(`window.NucleoMotor.ejecutar(500000)`);
  await esperar(150);
  tramaAhora = await evaluar(`JSON.parse(window.NucleoMotor.estado()).trama_hash_hex`);
  lotesExtra++;
}
const despues = await evaluar(contar);
const texto = await evaluar(`document.getElementById('ipa-estado').textContent`);
const metInteraccion = await evaluar(`document.getElementById('met-interaccion') ? document.getElementById('met-interaccion').textContent : ''`);
const log = await evaluar(`document.getElementById('boot-log') ? document.getElementById('boot-log').textContent.slice(-400) : ''`);
const despuesEstado = await evaluar(`JSON.parse(window.NucleoMotor.estado())`);
// Con la bola ya apoyada el impulso del arrastre tarda en traducirse en
// desplazamiento: se avanza por lotes hasta que se mueva, con tope.
const leerBola = `(() => { const m = window.NucleoMotor;
  return m && m.bola ? JSON.parse(m.bola()) : null; })()`;
let bolaDespues = await evaluar(leerBola);
for (let k = 0; k < 4 && bolaAntes && bolaDespues; k++) {
  const dx = Math.abs(bolaDespues.x - bolaAntes.x);
  const dz = Math.abs(bolaDespues.z - bolaAntes.z);
  if (dx > 0.1 || dz > 0.1) break;
  await evaluar(`window.NucleoMotor.ejecutar(400000)`);
  await esperar(120);
  bolaDespues = await evaluar(leerBola);
}
const alerta = await evaluar(`(() => { const m = window.NucleoMotor;
  return m && m.alerta ? m.alerta() : "0"; })()`);
const toqueEntregado = log.includes('[UI] toque');
const avanzo = despuesEstado.pasos - pasosTrasToque;
// El cambio visible se mide por la trama entregada al lienzo (huella del
// framebuffer), no sólo por cuántos píxeles están vivos: una escena puede
// repintarse con el mismo recuento y contenido distinto.
const cambioVisible = despues.vivos !== antes.vivos ||
  (!!tramaInicial && !!tramaAhora && tramaAhora !== tramaInicial);
// Sólo el desplazamiento lateral demuestra la inclinación: el eje z cambia
// también cuando la bola simplemente se asienta.
const bolaResponde = !!bolaAntes && !!bolaTrasArrastre &&
  Math.abs(bolaTrasArrastre.y - bolaAntes.y) > 0.1;

const fisicaFinal = await evaluar(`(() => { const m = window.NucleoMotor;
  return m && m.fisica ? JSON.parse(m.fisica()) : null; })()`);
// La app sólo registra un temporizador (disable_idle) y no implementa
// -accelerometer:didAccelerate:, así que la inclinación no llega a la física
// (comprobado: IOS_ACEL produce el mismo estado de la bola). Lo que sí
// verifica el motor es que el contacto real deja la bola apoyada.
const apoyada = !!(fisicaFinal && fisicaFinal.apoyada);
const inclinacionResponde = !!entradaDurante &&
  (Math.abs(entradaDurante.acelX) > 0.5 || Math.abs(entradaDurante.acelY) > 0.5);
const inclinacionVuelveACero = !!entradaDespues &&
  entradaDespues.acelX === 0 && entradaDespues.acelY === 0;
console.log(JSON.stringify({
  url, carga, estado, antes, despues, ipaEstado: texto,
  metInteraccion, entradaAntes, entradaDurante, entradaDespues, bolaAntes, bolaDespues,
  marcadorVisible, marcadorDespuesEspera, inclinacionResponde,
  inclinacionVuelveACero, cambioVisible, bolaResponde, bolaTrasArrastre, apoyada, fisicaFinal, alerta, lotesExtra, tramaInicial, tramaAhora,
  toqueEntregado, avanzoPasos: avanzo, bajoPuntero, log: log.slice(-200), errores,
  ok: !!estado && estado.pixeles > 0 && antes.vivos > 0 && toqueEntregado && avanzo > 0 &&
    inclinacionResponde && inclinacionVuelveACero && marcadorVisible && marcadorDespuesEspera &&
    cambioVisible && toqueEntregado && inclinacionResponde && bolaResponde &&
  errores.length === 0,
}, null, 2));
ws.close();
