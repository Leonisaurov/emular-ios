/* ============================================================
   NÚCLEO/iOS · Web Worker del motor real (D6)
   Ejecuta el mismo sonda.wasm que la página y avisa de la
   finalización escribiendo en un SharedArrayBuffer compartido.
   Requiere COOP/COEP (scripts/servir.py).
   ============================================================ */
"use strict";

importScripts("wasm_exec.js");

var resultados = {};
var pendientes = [];

function procesar(datos) {
  var respuesta;
  try {
    self.NucleoMotor.cargar(datos.json);
    var estado = self.NucleoMotor.ejecutar(datos.pasos || 100);
    if (typeof estado === "string" && estado.charAt(0) === "{") {
      estado = JSON.parse(estado);
    }
    resultados[datos.id] = estado;
    respuesta = { id: datos.id, estado: estado };
  } catch (error) {
    respuesta = { id: datos.id, error: String(error) };
  }
  try {
    var banderas = new Int32Array(datos.sab);
    Atomics.store(banderas, datos.slot, 1);
  } catch (error) {
    respuesta = { id: datos.id, error: "SharedArrayBuffer: " + String(error) };
  }
  self.postMessage(respuesta);
}

self.onmessage = function (evento) {
  var datos = evento.data;
  if (!self.NucleoMotor) {
    pendientes.push(datos); // el motor aún se está instanciando
    return;
  }
  procesar(datos);
};

var go = new Go();
fetch("sonda.wasm")
  .then(function (resp) { return resp.arrayBuffer(); })
  .then(function (bytes) { return WebAssembly.instantiate(bytes, go.importObject); })
  .then(function (resultado) {
    go.run(resultado.instance);
    var espera = setInterval(function () {
      if (self.NucleoMotor) {
        clearInterval(espera);
        self.postMessage({ listo: true });
        while (pendientes.length) procesar(pendientes.shift());
      }
    }, 20);
  })
  .catch(function (error) {
    self.postMessage({ error: "WASM: " + String(error) });
  });
