import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { runInNewContext } from 'node:vm';

const source = await readFile(new URL('../web/arranque.js', import.meta.url), 'utf8');

function extraerFuncion(texto, firma) {
  const inicio = texto.indexOf(firma);
  if (inicio < 0) throw new Error(`No se encontró ${firma}`);
  const apertura = texto.indexOf('{', inicio);
  let profundidad = 0;
  let modo = 'codigo';
  let escapado = false;
  for (let i = apertura; i < texto.length; i++) {
    const actual = texto[i];
    const siguiente = texto[i + 1];
    if (modo === 'linea') {
      if (actual === '\n') modo = 'codigo';
      continue;
    }
    if (modo === 'bloque') {
      if (actual === '*' && siguiente === '/') {
        modo = 'codigo';
        i++;
      }
      continue;
    }
    if (modo !== 'codigo') {
      if (escapado) escapado = false;
      else if (actual === '\\') escapado = true;
      else if (actual === modo) modo = 'codigo';
      continue;
    }
    if (actual === '/' && siguiente === '/') {
      modo = 'linea';
      i++;
      continue;
    }
    if (actual === '/' && siguiente === '*') {
      modo = 'bloque';
      i++;
      continue;
    }
    if (actual === '"' || actual === "'" || actual === '`') {
      modo = actual;
      continue;
    }
    if (actual === '{') profundidad++;
    else if (actual === '}' && --profundidad === 0) return texto.slice(inicio, i + 1);
  }
  throw new Error(`Llaves sin cerrar en ${firma}`);
}

const funcion = extraerFuncion(source, 'function instalarHilosReales() {');

function crearMotor(modo) {
  const instancias = [];
  let terminados = 0;
  let enviados = 0;

  class WorkerSimulado {
    constructor() {
      this.terminado = false;
      instancias.push(this);
      if (modo === 'constructor' && instancias.length === 2) throw new Error('fallo constructor');
      if (modo === 'timeout') return;
      this.timerListo = setTimeout(() => {
        if (!this.terminado) this.onmessage({ data: { listo: true } });
      }, modo === 'delayed' ? 15 : 0);
      if (modo === 'error') {
        this.timerError = setTimeout(() => {
          if (!this.terminado) this.onerror({ message: 'fallo worker' });
        }, 1);
      }
      if (modo === 'messageerror') {
        this.timerMessageError = setTimeout(() => {
          if (!this.terminado) this.onmessageerror();
        }, 1);
      }
    }

    postMessage(datos) {
      enviados++;
      if (modo === 'send') throw new Error('fallo postMessage');
      Atomics.store(new Int32Array(datos.sab), datos.slot, 1);
      const entregar = this.onmessage;
      this.timerObsoleto = setTimeout(() => {
        if (this.terminado) return;
        entregar({ data: { id: datos.id + 100, estado: { pasos: -1 } } });
        entregar({ data: { id: 1 - datos.id, estado: { pasos: -1 } } });
      }, 0);
      this.timerRespuesta = setTimeout(() => {
        if (this.terminado) return;
        const respuesta = { data: { id: datos.id, estado: { pasos: 46, simbolos: { resultado: '00000104' } } } };
        const manejar = this.onmessage;
        manejar(respuesta);
        manejar(respuesta);
      }, 30);
    }

    terminate() {
      if (this.terminado) return;
      this.terminado = true;
      terminados++;
      clearTimeout(this.timerListo);
      clearTimeout(this.timerError);
      clearTimeout(this.timerMessageError);
      clearTimeout(this.timerObsoleto);
      clearTimeout(this.timerRespuesta);
    }
  }

  const entorno = {
    motor: {},
    Worker: WorkerSimulado,
    SharedArrayBuffer,
    Int32Array,
    Atomics,
    fetch: async () => ({ text: async () => '{"demo":true}' }),
    mensaje: (error) => error && error.message ? error.message : String(error),
    setInterval,
    clearInterval,
    setTimeout: (fn, ms, ...args) => setTimeout(fn, modo === 'timeout' && ms === 8000 ? 0 : ms, ...args),
    clearTimeout,
  };
  runInNewContext(`${funcion}\ninstalarHilosReales();`, entorno);
  return {
    hilosReales: entorno.motor.hilosReales,
    estado: () => ({ creados: instancias.length, terminados, enviados }),
  };
}

const normales = crearMotor('delayed');
for (let inicializacion = 0; inicializacion < 2; inicializacion++) {
  const resultado = await normales.hilosReales(2);
  assert.ok(Array.isArray(resultado), 'debe devolver estados para ambos workers');
  assert.deepEqual(Array.from(resultado, (estado) => estado.pasos), [46, 46]);
  assert.deepEqual(Array.from(resultado, (estado) => estado.simbolos.resultado), ['00000104', '00000104']);
}
assert.deepEqual(normales.estado(), { creados: 4, terminados: 4, enviados: 4 });

const constructor = crearMotor('constructor');
const resultadoConstructor = await constructor.hilosReales(2);
assert.match(resultadoConstructor, /fallo constructor/);
assert.deepEqual(constructor.estado(), { creados: 2, terminados: 1, enviados: 0 });

const envio = crearMotor('send');
const resultadoEnvio = await envio.hilosReales(1);
assert.match(resultadoEnvio, /fallo postMessage/);
assert.deepEqual(envio.estado(), { creados: 1, terminados: 1, enviados: 1 });

const error = crearMotor('error');
const resultadoError = await error.hilosReales(1);
assert.match(resultadoError, /fallo worker/);
assert.deepEqual(error.estado(), { creados: 1, terminados: 1, enviados: 1 });

const errorMensaje = crearMotor('messageerror');
const resultadoErrorMensaje = await errorMensaje.hilosReales(1);
assert.match(resultadoErrorMensaje, /mensaje no deserializable/);
assert.deepEqual(errorMensaje.estado(), { creados: 1, terminados: 1, enviados: 1 });

const timeout = crearMotor('timeout');
const resultadoTimeout = await timeout.hilosReales(2);
assert.match(resultadoTimeout, /tiempo de espera agotado/);
assert.match(resultadoTimeout, /listo=false/);
assert.deepEqual(timeout.estado(), { creados: 2, terminados: 2, enviados: 0 });

console.log(JSON.stringify({
  ok: true,
  verificaciones: ['flag antes del mensaje demorado', 'IDs ajenos', 'respuesta duplicada',
    'inicialización repetida', 'constructor', 'postMessage', 'onerror', 'messageerror', 'timeout'],
}));