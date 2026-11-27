/* ============================================================
   NÚCLEO/iOS · arranque real del módulo Go/WASM (Fase 3)
   Sin emulación: solo instanciación y telemetría del módulo.
   ============================================================ */
(function () {
  "use strict";

  var ID_ENGINE_STATE = "engine-state";
  var ID_ENGINE_LED = "engine-led";
  var ID_BOOT_LOG = "boot-log";
  var MODULE_URL = "sonda.wasm";
  var T0 = (typeof performance !== "undefined" && performance.now) ? performance.now() : Date.now();
  var decoder = new TextDecoder("utf-8");
  var pendiente = "";
  var logLimpio = false;
  var falloActivo = false;

  function el(id) { return document.getElementById(id); }

  /* Retira solo las líneas ilustrativas del log; no toca otros IDs del DOM. */
  function limpiarLog() {
    if (logLimpio) return;
    var log = el(ID_BOOT_LOG);
    if (!log) return;
    while (log.firstChild) log.removeChild(log.firstChild);
    logLimpio = true;
  }

  function ahora() {
    return (typeof performance !== "undefined" && performance.now) ? performance.now() : Date.now();
  }

  function setText(id, text) {
    var ui = window.NucleoUI;
    if (ui && typeof ui.setText === "function") {
      ui.setText(id, text);
      return;
    }
    var node = el(id);
    if (node) node.textContent = text;
  }

  function stamp() {
    var seg = Math.max(0, ahora() - T0) / 1000;
    return seg.toFixed(3).padStart(6, "0");
  }

  function logLine(tag, message, esError) {
    limpiarLog();
    var log = el(ID_BOOT_LOG);
    if (!log) return;

    var li = document.createElement("li");
    if (esError) li.style.color = "#ff6b7a";

    var time = document.createElement("span");
    time.className = "boot-log__t";
    time.textContent = stamp();

    var etiqueta = document.createElement("span");
    etiqueta.className = "boot-log__tag";
    etiqueta.textContent = "[" + tag + "]";

    li.appendChild(time);
    li.appendChild(etiqueta);
    li.appendChild(document.createTextNode(" " + message));
    log.appendChild(li);
  }

  function mensaje(err) {
    return (err && err.message) ? err.message : String(err);
  }

  function ledError() {
    var led = el(ID_ENGINE_LED);
    if (!led) return;
    led.classList.remove("led--amber", "led--green");
    led.classList.add("led--error");
    led.style.background = "#ff4d5e";
    led.style.boxShadow = "0 0 9px #ff4d5e";
  }

  function fallar(mensajeError) {
    falloActivo = true;
    logLine("ERROR", mensajeError, true);
    setText(ID_ENGINE_STATE, "js/wasm · ERROR");
    ledError();
  }

  /* Se registran antes del arranque para no perder errores de carga de scripts.
     Todo error reportado se refleja como [ERROR] y LED rojo; nunca se finge éxito. */
  function enError(evento) {
    var detalle = evento && evento.message ? evento.message : "error global desconocido";
    if (evento && evento.filename) {
      detalle += " (" + evento.filename + ":" + evento.lineno + ")";
    }
    fallar(detalle);
  }

  function enRechazo(evento) {
    var motivo = evento ? evento.reason : null;
    fallar("promesa sin manejar: " + mensaje(motivo));
    if (evento && typeof evento.preventDefault === "function") evento.preventDefault();
  }

  if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
    window.addEventListener("error", enError);
    window.addEventListener("unhandledrejection", enRechazo);
  }

  /* Captura la salida real de stdout/stderr del programa Go. */
  function capturarSalidaGo() {
    var fs = globalThis.fs;
    if (!fs || typeof fs.writeSync !== "function") return;
    var original = fs.writeSync;
    fs.writeSync = function (fd, buf) {
      if ((fd === 1 || fd === 2) && buf && buf.length) {
        pendiente += decoder.decode(buf);
        var salto;
        while ((salto = pendiente.indexOf("\n")) !== -1) {
          var linea = pendiente.slice(0, salto);
          pendiente = pendiente.slice(salto + 1);
          logLine("GO", linea);
        }
      }
      return original.call(fs, fd, buf);
    };
  }

  /* Emite la última línea de stdout si no terminaba en salto de línea. */
  function vaciarPendiente() {
    if (!pendiente) return;
    logLine("GO", pendiente);
    pendiente = "";
  }

  /* Versión de Go leída de la propia build info del binario WASM. */
  function versionGo(bytes) {
    var lon = Math.min(bytes.byteLength, 4 * 1024 * 1024);
    var trozo = 32 * 1024;
    var texto = "";
    for (var i = 0; i < lon; i += trozo) {
      var n = Math.min(trozo, lon - i);
      texto += String.fromCharCode.apply(null, new Uint8Array(bytes, i, n));
    }
    var m = texto.match(/go1\.\d+(?:\.\d+)?[a-z0-9.+-]*/);
    return m ? m[0] : null;
  }

  function arrancar() {
    if (typeof globalThis.Go !== "function") {
      fallar("Go() no disponible: falta wasm_exec.js");
      return;
    }

    setText(ID_ENGINE_STATE, "js/wasm · cargando sonda…");
    capturarSalidaGo();

    Promise.resolve()
      .then(function () { return fetch(MODULE_URL); })
      .then(function (resp) {
        if (!resp.ok) throw new Error("HTTP " + resp.status + " al descargar " + MODULE_URL);
        return resp.arrayBuffer();
      })
      .then(function (bytes) {
        logLine("WASM", "módulo descargado (" + bytes.byteLength + " bytes)");
        var version = versionGo(bytes);
        logLine("GO", version ? "versión " + version : "versión no detectable en el módulo");

        var go = new globalThis.Go();
        return WebAssembly.instantiate(bytes, go.importObject).then(function (resultado) {
          logLine("WASM", "sonda cargada");
          if (falloActivo) return; // un error global previo no se disfraza de éxito

          var ui = window.NucleoUI;
          if (ui && typeof ui.setEngineState === "function") {
            ui.setEngineState("js/wasm · sonda activa", "ok");
          } else {
            setText(ID_ENGINE_STATE, "js/wasm · sonda activa");
          }
          var led = el(ID_ENGINE_LED);
          if (led) {
            led.classList.remove("led--amber", "led--error");
            led.classList.add("led--green");
            led.style.background = "";
            led.style.boxShadow = "";
          }

          var ejecucion;
          try {
            ejecucion = go.run(resultado.instance);
          } catch (err) {
            fallar("ejecución Go: " + mensaje(err));
            return;
          }
          if (ejecucion && typeof ejecucion.then === "function") {
            ejecucion
              .then(function () { vaciarPendiente(); logLine("GO", "programa terminado"); })
              .catch(function (err) { fallar("ejecución Go: " + mensaje(err)); });
          }
        });
      })
      .catch(function (err) { fallar("carga WASM: " + mensaje(err)); });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", arrancar);
  } else {
    arrancar();
  }
})();
