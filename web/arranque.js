/* ============================================================
   NÚCLEO/iOS · arranque real del módulo Go/WASM y enlace con la UI
   El motor expone window.NucleoMotor; la página envía órdenes y
   pinta las instantáneas reales de registros, memoria y eventos.
   ============================================================ */
(function () {
  "use strict";

  var ID_ENGINE_STATE = "engine-state";
  var ID_ENGINE_LED = "engine-led";
  var ID_BOOT_LOG = "boot-log";
  var ID_DEMO_SELECT = "demo-select";
  var MODULE_URL = "sonda.wasm";
  var T0 = (typeof performance !== "undefined" && performance.now) ? performance.now() : Date.now();
  var decoder = new TextDecoder("utf-8");
  var pendiente = "";
  var logLimpio = false;
  var falloActivo = false;
  var motor = null;
  var ipaRenderActiva = false;
  var modoPartida = false;
  var motorOcupado = false;
  var ultimaTramaTelefono = "";
  var backendActivoGL2 = false;
  var ETIQUETA_GL2 = "prototipo WebGL2 (readback) — sin ventaja medida; defecto software";
  var estado = null;
  var arranqueAutomatico = null;
  var eventosVistos = 0;
  var REGISTROS = [
    ["reg-r0", 0], ["reg-r1", 1], ["reg-r2", 2], ["reg-r3", 3],
    ["reg-r4", 4], ["reg-r5", 5], ["reg-r6", 6], ["reg-r7", 7],
    ["reg-r8", 8], ["reg-r9", 9], ["reg-sp", 13], ["reg-lr", 14],
    ["reg-pc", 15]
  ];

  function el(id) { return document.getElementById(id); }

  /* ---------- Launcher generado desde el manifiesto ----------
     Los botones .app del home y del dock ya no se escriben en
     index.html: se crean aquí desde window.NucleoDemos.lista
     (web/demos.js) con los mismos data-app/data-bundle/
     aria-label y clases (app, app--dock) de antes, para que
     el cableado de app.js (initApps/selectApp) no cambie.
     Este script va tras demos.js y el DOM ya existe, así que
     la generación corre antes de DOMContentLoaded. */
  var demosEnLauncher = 0;

  function crearBotonApp(item, enDock) {
    var boton = document.createElement("button");
    boton.className = enDock ? "app app--dock" : "app";
    boton.type = "button";
    boton.setAttribute("data-app", item.dataApp);
    boton.setAttribute("data-bundle", item.bundle);
    boton.setAttribute("aria-label", enDock ? item.aria + " desde el dock" : item.aria);
    var icono = document.createElement("span");
    icono.className = "app__icon app__icon--" + item.iconoClase;
    icono.setAttribute("aria-hidden", "true");
    icono.innerHTML = item.iconoSvg;
    boton.appendChild(icono);
    if (!enDock) {
      var etiqueta = document.createElement("span");
      etiqueta.className = "app__label";
      etiqueta.textContent = item.dataApp;
      boton.appendChild(etiqueta);
    }
    return boton;
  }

  function generarLauncher() {
    var catalogo = window.NucleoDemos;
    var rejilla = el("app-grid");
    var dock = el("dock");
    if (!catalogo || !rejilla || !dock) return;
    var items = [];
    catalogo.lista.forEach(function (entrada) {
      if (entrada.enLauncher) {
        items.push({
          orden: entrada.ordenLauncher || 99, dataApp: entrada.nombre,
          bundle: entrada.bundleLauncher || entrada.bundle,
          aria: entrada.ariaLauncher || ("Abrir demo " + entrada.nombre),
          iconoClase: entrada.iconoClase, iconoSvg: entrada.iconoSvg,
          enDock: !!entrada.enDock, ordenDock: entrada.ordenDock || 99,
          esDemo: entrada.tipo !== "ipa-ref"
        });
      }
      (entrada.aliasLauncher || []).forEach(function (alias) {
        items.push({
          orden: alias.ordenLauncher || 99, dataApp: alias.dataApp,
          bundle: alias.bundleLauncher, aria: "Abrir demo " + alias.dataApp,
          iconoClase: alias.iconoClase, iconoSvg: alias.iconoSvg,
          enDock: !!alias.enDock, ordenDock: alias.ordenDock || 99, esDemo: true
        });
      });
    });
    items.sort(function (a, b) { return a.orden - b.orden; });
    while (rejilla.firstChild) rejilla.removeChild(rejilla.firstChild);
    while (dock.firstChild) dock.removeChild(dock.firstChild);
    items.forEach(function (item) { rejilla.appendChild(crearBotonApp(item, false)); });
    items.filter(function (item) { return item.enDock; })
      .sort(function (a, b) { return a.ordenDock - b.ordenDock; })
      .forEach(function (item) { dock.appendChild(crearBotonApp(item, true)); });
    demosEnLauncher = items.filter(function (item) { return item.esDemo; }).length;
    var meta = el("device-meta");
    if (meta) meta.textContent = "320×568 · @2x · " + demosEnLauncher + " DEMOS";
  }
  generarLauncher();

  /* ---------- Centro de desarrollo (pestaña DESARROLLO) ----------
     Solo se pinta lo que NucleoMotor expone de verdad:
     - estado(): pasos, pixeles, trama_hash_hex, modo.
     - version(): cadena declarativa del motor (declara el
       intérprete; cmd/engine/main.go:47-49).
     Lo que estado() no trae (nombre/bundle de la app, backend
     gráfico por nombre, tamaño de memoria, FPS, recompilador
     activo) se muestra como «no expuesto todavía»: ningún
     número inventado. La velocidad se mide en página como
     Δpasos entre dos lecturas de estado() separadas ≥0,9 s
     (muestreo cada 1000 ms), mostrada con su ventana. */
  var velBase = null;

  function resetearVelocidad() {
    velBase = null;
    setText("des-velocidad", "sin medir todavía");
  }
  var medicionDesarrolloIniciada = false;

  function textoONoExpuesto(valor) {
    return (valor === undefined || valor === null || valor === "") ? "no expuesto todavía" : String(valor);
  }

  function pintarDesarrollo(snap) {
    if (!snap) return;
    var appEl = el("selected-app"), bundleEl = el("selected-bundle");
    var nombre = appEl ? appEl.textContent : "";
    var bundle = bundleEl ? bundleEl.textContent : "";
    setText("des-app", nombre && nombre !== "—"
      ? nombre + (bundle ? " · " + bundle : "")
      : "— (ninguna abierta por el launcher todavía)");
    var versionMotor = "no expuesto todavía";
    try { if (motor && typeof motor.version === "function") versionMotor = motor.version(); } catch (e) { versionMotor = "no expuesto todavía"; }
    setText("des-version", versionMotor);
    setText("des-backend", backendActivoGL2 ? ETIQUETA_GL2 :
      textoONoExpuesto(snap.backend_grafico || snap.grafico || snap.backend));
    if (typeof versionMotor === "string" && versionMotor.indexOf("intérprete") !== -1) {
      setText("des-ejecucion", "intérprete (según motor.version()); recompilador activo: no expuesto");
    } else {
      setText("des-ejecucion", "no expuesto todavía");
    }
    setText("des-modo", textoONoExpuesto(snap.modo));
    setText("des-pasos", textoONoExpuesto(snap.pasos));
    setText("des-pixeles", typeof snap.pixeles === "number" ? snap.pixeles + " px" : textoONoExpuesto(snap.pixeles));
    setText("des-trama", textoONoExpuesto(snap.trama_hash_hex || snap.trama_hash));
    setText("des-memoria", textoONoExpuesto(snap.memoria_total || snap.memoria));
    if (typeof snap.pasos === "number") {
      var ahoraMs = ahora();
      if (velBase && snap.pasos < velBase.pasos) {
        /* La app se reinició o se cargó otra entre lecturas: Δpasos
           negativo daría una tasa falsa. Nueva base y hasta la
           siguiente ventana válida, «sin medir». */
        velBase = { pasos: snap.pasos, t: ahoraMs };
        setText("des-velocidad", "sin medir (pasos no monótonos: app reiniciada o cambiada)");
      } else if (velBase && ahoraMs - velBase.t >= 900) {
        var dt = (ahoraMs - velBase.t) / 1000;
        var tasa = (snap.pasos - velBase.pasos) / dt;
        setText("des-velocidad", Math.round(tasa) + " pasos/s (ventana " + dt.toFixed(1) + " s)");
        velBase = { pasos: snap.pasos, t: ahoraMs };
      } else if (!velBase) {
        velBase = { pasos: snap.pasos, t: ahoraMs };
      }
    }
  }

  function iniciarMedicionDesarrollo() {
    if (medicionDesarrolloIniciada) return;
    medicionDesarrolloIniciada = true;
    window.setInterval(function () {
      if (!motor || typeof motor.estado !== "function") return;
      try {
        var texto = motor.estado();
        if (typeof texto === "string" && texto.indexOf("error:") !== 0) pintarDesarrollo(JSON.parse(texto));
      } catch (e) { /* sin respuesta del motor, el centro no pinta nada */ }
    }, 1000);
  }

  function construirTablasDesarrollo() {
    var catalogo = window.NucleoDemos;
    var tabla = el("desarrollo-compat");
    if (tabla && catalogo) {
      var cuerpo = tabla.tBodies[0] || tabla.createTBody();
      while (cuerpo.firstChild) cuerpo.removeChild(cuerpo.firstChild);
      function fila(app, estadoTxt, arq) {
        var tr = document.createElement("tr");
        [app, estadoTxt, arq].forEach(function (valor) {
          var td = document.createElement("td");
          td.textContent = valor;
          tr.appendChild(td);
        });
        cuerpo.appendChild(tr);
      }
      var nDemos = catalogo.lista.filter(function (e) { return e.tipo === "demo"; }).length;
      fila("Demos propias (" + nDemos + " entradas del manifiesto)", "Funcional bajo escenarios probados", "ARMv7/Thumb (+ demos AArch64)");
      catalogo.lista.filter(function (e) { return e.tipo === "ipa-ref"; }).forEach(function (e) {
        fila(e.nombre, e.estado + ": " + e.estadoDetalle, e.arquitectura);
      });
      fila("manic2free-204.ipa (local, fuera de git)", "Inventariado; sin ejecución intentada", "thin armv6");
      fila("Backend WebGL2 (prototipo C2/C9)", "Prototipo opt-in en página de arnés enlazada desde este centro; la vista principal sigue en software por defecto; costes C12 pendientes (sin afirmar ventaja)", "js&&wasm (arnés cmd/c2escena)");
    }
    var listaMejoras = el("desarrollo-mejoras");
    if (listaMejoras && catalogo) {
      while (listaMejoras.firstChild) listaMejoras.removeChild(listaMejoras.firstChild);
      catalogo.lista.filter(function (e) { return e.mejora; }).forEach(function (e) {
        var li = document.createElement("li");
        li.className = "fw";
        var nombre = document.createElement("span");
        nombre.className = "fw__name";
        nombre.textContent = e.nombre;
        var desc = document.createElement("span");
        desc.className = "fw__state";
        desc.textContent = e.descripcion || "";
        li.appendChild(nombre);
        li.appendChild(desc);
        listaMejoras.appendChild(li);
      });
    }
  }
  construirTablasDesarrollo();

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
    while (log.childElementCount > 160) log.removeChild(log.firstChild);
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

  function fallar(texto) {
    falloActivo = true;
    logLine("ERROR", texto, true);
    setText(ID_ENGINE_STATE, "js/wasm · ERROR");
    ledError();
  }

  function enError(evento) {
    var detalle = evento && evento.message ? evento.message : "error global desconocido";
    if (evento && evento.filename) detalle += " (" + evento.filename + ":" + evento.lineno + ")";
    fallar(detalle);
  }

  function enRechazo(evento) {
    fallar("promesa sin manejar: " + mensaje(evento ? evento.reason : null));
    if (evento && typeof evento.preventDefault === "function") evento.preventDefault();
  }

  if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
    window.addEventListener("error", enError);
    window.addEventListener("unhandledrejection", enRechazo);
  }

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

  function vaciarPendiente() {
    if (!pendiente) return;
    logLine("GO", pendiente);
    pendiente = "";
  }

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

  /* ---------- Pintado de estado real ---------- */

  function finHex(texto) { return "0x" + String(texto || "00000000").toUpperCase(); }

  function pintarRegistros(snap) {
    var valores = snap.modo === "aarch64" ? snap.registros64 : snap.registros;
    REGISTROS.forEach(function (par) {
      setText(par[0], "0x" + String(valores[par[1]] || "00000000").toUpperCase());
    });
    setText("reg-cpsr", snap.modo === "aarch64"
      ? "AArch64 · " + snap.pc64
      : finHex(snap.cpsr) + " " + snap.banderas);
  }

  function pintarDesensamblado(snap) {
    var nodo = el("disassembly");
    if (!nodo) return;
    while (nodo.firstChild) nodo.removeChild(nodo.firstChild);
    var pc = parseInt(snap.pc, 16);
    var bytes = "";
    try { bytes = motor.memoria("0x" + pc.toString(16), snap.modo === "thumb16" ? 2 : 4); } catch (e) { bytes = ""; }
    var partes = [
      ["disasm__addr", snap.pc],
      ["disasm__bytes", bytes.match(/.{1,2}/g) ? bytes.match(/.{1,2}/g).join(" ") : bytes],
      ["disasm__op", snap.desensamblado.split(" ")[0]],
      ["disasm__args", snap.desensamblado.split(" ").slice(1).join(" ")]
    ];
    partes.forEach(function (par) {
      var span = document.createElement("span");
      span.className = par[0];
      span.textContent = par[1];
      nodo.appendChild(span);
    });
    var caret = document.createElement("span");
    caret.className = "disasm__caret";
    caret.setAttribute("aria-hidden", "true");
    caret.textContent = "\u25C6";
    nodo.appendChild(caret);
  }

  function pintarMemoria(snap) {
    var nodo = el("memory-dump");
    if (!nodo || !motor) return;
    while (nodo.firstChild) nodo.removeChild(nodo.firstChild);
    var pc = parseInt(snap.pc, 16);
    var base = Math.max(0, (pc & ~0x1F));
    var hexBytes;
    try { hexBytes = motor.memoria("0x" + base.toString(16), 128); } catch (e) { return; }
    var bytes = [];
    for (var i = 0; i < hexBytes.length; i += 2) bytes.push(parseInt(hexBytes.slice(i, i + 2), 16));
    for (var fila = 0; fila < bytes.length; fila += 16) {
      var trozo = bytes.slice(fila, fila + 16);
      var filaNodo = document.createElement("div");
      filaNodo.className = "mem-row";
      var dir = document.createElement("span");
      dir.className = "mem-row__addr";
      dir.textContent = (base + fila).toString(16).toUpperCase().padStart(8, "0");
      var hexa = document.createElement("span");
      hexa.className = "mem-row__hex";
      hexa.textContent = trozo.map(function (b) { return b.toString(16).toUpperCase().padStart(2, "0"); }).join(" ");
      var ascii = document.createElement("span");
      ascii.className = "mem-row__ascii";
      ascii.textContent = trozo.map(function (b) {
        return (b >= 32 && b < 127) ? String.fromCharCode(b) : ".";
      }).join(" ");
      filaNodo.appendChild(dir);
      filaNodo.appendChild(hexa);
      filaNodo.appendChild(ascii);
      nodo.appendChild(filaNodo);
    }
  }

  function pintarEventos(snap) {
    var eventos = snap.eventos || [];
    for (var i = eventosVistos; i < eventos.length; i++) {
      logLine(eventos[i].categoria, eventos[i].mensaje);
    }
    eventosVistos = eventos.length;
  }

  function pintarContadores(snap) {
    setText("counter-cycles", String(snap.pasos));
    setText("counter-ipc", "1.00");
    setText("counter-threads", "1 · mono-hilo");
    setText("tick-value", "0x" + (snap.pasos & 0xFFFF).toString(16).toUpperCase().padStart(4, "0"));
    var simbolos = snap.simbolos || {};
    var claves = Object.keys(simbolos).filter(function (k) { return k !== "entrada" && k !== "bucle" && k !== "fin"; });
    var resumen = claves.slice(0, 3).map(function (k) {
      try { return k + "=" + motor.leerSimbolo(k); } catch (e) { return k + "=—"; }
    }).join("  ");
    setText("control-estado", "pasos=" + snap.pasos + (resumen ? " · " + resumen : ""));
  }

  function pintarMarcos(snap) {
    var lista = el("framework-list");
    if (!lista || !snap.marcos) return;
    while (lista.firstChild) lista.removeChild(lista.firstChild);
    var clases = { activo: "fw__dot--ok", diferido: "fw__dot--lazy", pendiente: "fw__dot--pending" };
    Object.keys(snap.marcos).forEach(function (nombre) {
      var estado = snap.marcos[nombre];
      var li = document.createElement("li");
      li.className = "fw";
      var punto = document.createElement("span");
      punto.className = "fw__dot " + (clases[estado] || "fw__dot--pending");
      punto.setAttribute("aria-hidden", "true");
      var etiqueta = document.createElement("span");
      etiqueta.className = "fw__name";
      etiqueta.textContent = nombre;
      var valor = document.createElement("span");
      valor.className = "fw__state" + (estado === "activo" ? "" : " fw__state--" + estado);
      valor.textContent = estado.toUpperCase();
      li.appendChild(punto);
      li.appendChild(etiqueta);
      li.appendChild(valor);
      lista.appendChild(li);
    });
  }

  // Pinta el framebuffer completo del IPA sobre la pantalla del teléfono
  // del launcher, reutilizando el dispositivo modelado en lugar de añadir
  // otra vista. El canvas del debugger sigue mostrando la miniatura 32x48.
  var bufferTrama = null;
  function pintarTramaTelefono() {
    var lienzo = el("phone-frame");
    if (!lienzo || !motor) { return; }
    var ancho = 0, alto = 0, pixeles = null;
    if (typeof motor.tramaEn === "function" && typeof motor.dimensionesTrama === "function") {
      // Copia directa del framebuffer a un Uint8Array (sin base64 ni JSON
      // de 471 KB por fotograma).
      var dim = JSON.parse(motor.dimensionesTrama());
      ancho = dim.ancho; alto = dim.alto;
      var n = ancho * alto * 4;
      if (!bufferTrama || bufferTrama.length !== n) bufferTrama = new Uint8Array(n);
      var r = motor.tramaEn(bufferTrama);
      if (typeof r !== "string" || r.indexOf("error:") === 0) return;
      pixeles = new Uint8ClampedArray(bufferTrama.buffer, 0, n);
    } else {
      if (typeof motor.trama !== "function") return;
      var crudo = motor.trama();
      if (typeof crudo !== "string" || crudo.indexOf("error:") === 0) return;
      var trama = JSON.parse(crudo);
      if (!trama.datos || !trama.ancho || !trama.alto) return;
      ancho = trama.ancho; alto = trama.alto;
      var binario = atob(trama.datos);
      pixeles = new Uint8ClampedArray(binario.length);
      for (var i = 0; i < binario.length; i++) pixeles[i] = binario.charCodeAt(i);
    }
    if (!pixeles || pixeles.length !== ancho * alto * 4) { return; }
    if (lienzo.width !== ancho || lienzo.height !== alto) {
      lienzo.width = ancho;
      lienzo.height = alto;
    }
    lienzo.getContext("2d").putImageData(
      new ImageData(pixeles, ancho, alto), 0, 0);
    lienzo.hidden = false;
    var inicio = el("home-screen");
    if (inicio) inicio.hidden = true;
  }

  function pintarTrama(estado) {
    var lienzo = el("gl-frame");
    var etiqueta = el("gl-trama");
    if (!lienzo || !estado) return;
    var ctx = lienzo.getContext("2d");
    if (!ctx) return;
    /* Demos sin GL (p. ej. uikit): componen su VistaUI en el
       framebuffer del motor (motor.presentarDemo, mismo camino de
       presentación que la ruta GL) y se pintan en el teléfono como
       el IPA. Sin jerarquía el motor devuelve pixeles=0 (no-op) y
       el teléfono vuelve a la pantalla home del launcher. */
    if (!ipaRenderActiva && motor && typeof motor.presentarDemo === "function") {
      try {
        var pd = JSON.parse(motor.presentarDemo());
        if (pd && pd.pixeles > 0) {
          estado.pixeles = pd.pixeles;
          /* La instantánea llegó antes de componer: su hash es el
             previo (ceros en la primera presentación de demo). Se
             refresca desde el motor, que ya midió el cuadro compuesto. */
          try {
            var fresco = JSON.parse(motor.estado());
            if (fresco.trama_hash_hex) estado.trama_hash_hex = fresco.trama_hash_hex;
            if (typeof fresco.trama_hash === "number") estado.trama_hash = fresco.trama_hash;
          } catch (e2) { /* la etiqueta conserva el hash de la instantánea */ }
          pintarTramaTelefono();
        } else if (pd) {
          var marcoDemo = el("phone-frame");
          if (marcoDemo && !marcoDemo.hidden) {
            marcoDemo.hidden = true;
            var inicioDemo = el("home-screen");
            if (inicioDemo) inicioDemo.hidden = false;
            ultimaTramaTelefono = "";
          }
        }
      } catch (e) { /* sin VistaUI que componer en esta instantánea */ }
    }
    var pixeles = null;
    if (estado.icono) {
      try {
        var binario = atob(estado.icono);
        pixeles = new Uint8ClampedArray(binario.length);
        for (var i = 0; i < binario.length; i++) pixeles[i] = binario.charCodeAt(i);
      } catch (e) { pixeles = null; }
    }
    if (!pixeles || pixeles.length !== lienzo.width * lienzo.height * 4) {
      ctx.clearRect(0, 0, lienzo.width, lienzo.height);
      if (etiqueta) etiqueta.textContent = "sin trama";
      return;
    }
    ctx.putImageData(new ImageData(pixeles, lienzo.width, lienzo.height), 0, 0);
    if (etiqueta) {
      etiqueta.textContent = (estado.pixeles || 0) + " px · " +
        (estado.trama_hash_hex || ((estado.trama_hash || 0) >>> 0).toString(16).toUpperCase());
    }
    if (ipaRenderActiva && estado.pixeles > 0) {
      var clave = (estado.trama_hash_hex || "") + ":" + estado.pixeles;
      if (clave !== ultimaTramaTelefono) {
        ultimaTramaTelefono = clave;
        pintarTramaTelefono();
      }
    }
  }

  // Dibuja la malla alámbrica con los triángulos reales que la app envió a
  // OpenGL. No sustituye al framebuffer: es otra vista del mismo estado.
  var ultimaMalla = "";
  function pintarMalla(estado) {
    var lienzo = el("malla-frame");
    var etiqueta = el("malla-estado");
    if (!lienzo || !motor || typeof motor.geometria !== "function") return;
    setText("met-render", (estado.pixeles || 0) + " px");
    setText("met-trama", estado.trama_hash_hex || ((estado.trama_hash || 0) >>> 0).toString(16).toUpperCase());
    if (typeof motor.bola === "function") {
      var pos = JSON.parse(motor.bola());
      setText("met-bola", pos.x.toFixed(2) + ", " + pos.y.toFixed(2) + ", " + pos.z.toFixed(2));
    }
    if (typeof motor.fisica === "function") {
      var fis = JSON.parse(motor.fisica());
      setText("met-fisica", "|v|=" + fis.v.toFixed(2) + " · " +
        (fis.apoyada ? "apoyada" : "en vuelo") + " · z=" + fis.z.toFixed(2));
    }
    if (typeof motor.contactos === "function") {
      try {
        var con = JSON.parse(motor.contactos());
        setText("met-contactos", con.n + " puntos · profundidad " + con.d0.toFixed(2));
      } catch (e) { /* sin manifold todavía */ }
    }
    var clave = (estado.trama_hash_hex || "") + ":" + (estado.pixeles || 0);
    if (clave === ultimaMalla) return;
    ultimaMalla = clave;
    var crudo = motor.geometria();
    if (typeof crudo !== "string" || crudo.indexOf("error:") === 0) return;
    var geo = JSON.parse(crudo);
    if (!geo.datos || !geo.n) {
      if (etiqueta) etiqueta.textContent = "sin geometría todavía";
      return;
    }
    var binario = atob(geo.datos);
    var bytes = new Uint8Array(binario.length);
    for (var k = 0; k < binario.length; k++) bytes[k] = binario.charCodeAt(k);
    var triangulos = new Float32Array(bytes.buffer);
    var ctx = lienzo.getContext("2d");
    if (!ctx) return;
    var W = lienzo.width, H = lienzo.height, sx = W / 358, sy = H / 247;
    ctx.fillStyle = "#060b0f";
    ctx.fillRect(0, 0, W, H);
    ctx.strokeStyle = "rgba(120,160,190,.10)";
    ctx.lineWidth = 1;
    for (var gx = 0; gx <= W; gx += 40) {
      ctx.beginPath(); ctx.moveTo(gx, 0); ctx.lineTo(gx, H); ctx.stroke();
    }
    for (var gy = 0; gy <= H; gy += 40) {
      ctx.beginPath(); ctx.moveTo(0, gy); ctx.lineTo(W, gy); ctx.stroke();
    }
    for (var t = 0; t < geo.n; t++) {
      var o = t * 7;
      var indice = triangulos[o + 6];
      var hsl = "hsl(" + Math.round((indice * 37) % 360) + ",70%,62%)";
      ctx.strokeStyle = hsl;
      ctx.lineWidth = 0.9;
      ctx.beginPath();
      ctx.moveTo(triangulos[o] * sx, triangulos[o + 1] * sy);
      ctx.lineTo(triangulos[o + 2] * sx, triangulos[o + 3] * sy);
      ctx.lineTo(triangulos[o + 4] * sx, triangulos[o + 5] * sy);
      ctx.closePath();
      ctx.stroke();
    }
    if (typeof motor.bola === "function") {
      var bola = JSON.parse(motor.bola());
      if (bola && bola.px !== undefined) {
        ctx.fillStyle = "#ff6b6b";
        ctx.beginPath();
        ctx.arc(bola.px * sx, bola.py * sy, 5, 0, Math.PI * 2);
        ctx.fill();
        ctx.strokeStyle = "#ffd0d0";
        ctx.stroke();
      }
    }
    if (etiqueta) etiqueta.textContent = geo.n + " triángulos reales · " + (estado.pixeles || 0) + " px dibujados";
  }

  function aplicarEstado(texto) {
    if (!texto) return;
    if (texto.indexOf("error:") === 0) { fallar(texto); return; }
    try {
      estado = JSON.parse(texto);
    } catch (e) {
      fallar("instantánea no válida: " + mensaje(e));
      return;
    }
    if (estado.error) { fallar(estado.error); return; }
    pintarRegistros(estado);
    pintarDesensamblado(estado);
    pintarMemoria(estado);
    pintarEventos(estado);
    pintarContadores(estado);
    pintarMarcos(estado);
    pintarTrama(estado);
    pintarMalla(estado);
    pintarDesarrollo(estado);
    setText(ID_ENGINE_STATE, "js/wasm · " + estado.modo + " · " + estado.estado);
    var led = el(ID_ENGINE_LED);
    if (led) {
      led.classList.remove("led--amber", "led--error");
      led.classList.add("led--green");
      led.style.background = "";
      led.style.boxShadow = "";
    }
  }

  /* ---------- Controles ---------- */

  function aBase64(buffer) {
    var bytes = new Uint8Array(buffer);
    var texto = "";
    for (var i = 0; i < bytes.length; i++) texto += String.fromCharCode(bytes[i]);
    return btoa(texto);
  }

  var cargandoDemo = false;
  function cargarDemo(id) {
    if (!motor || !window.NucleoDemos || cargandoDemo) return;
    cargandoDemo = true;
    var catalogo = window.NucleoDemos;
    catalogo.cargar(id).then(function (resultado) {
      if (new URLSearchParams(location.search).get("partida") === "1" &&
          typeof motor.prepararPartida === "function") {
        motor.prepararPartida();
        modoPartida = true;
      }
      var respuesta = resultado.binario
        ? motor.cargarBinario(aBase64(resultado.bytes))
        : motor.cargar(resultado.json);
      resetearVelocidad();
      aplicarEstado(respuesta);
      if (modoPartida) logLine("IPA", "modo partida activo desde el arranque");
      logLine("DEMO", resultado.demo.nombre + " (" + resultado.demo.bundle + ") cargada");
      setText("selected-app", resultado.demo.nombre);
      setText("selected-bundle", resultado.demo.bundle);
      setText("device-meta", "320×568 · @2x · " + (demosEnLauncher || catalogo.lista.length) + " DEMOS");
      setText("hint-registers", "BANCO DE REGISTROS · valores reales del motor ARMv7");
      setText("hint-memory", "VOLCADO DE MEMORIA · 16 BYTES / LÍNEA · memoria real");
      setText("hint-pipeline", "CONTADORES REALES · intérprete, un solo hilo (D5/D6)");
      setText("footer-note", "memoria y registros leídos del motor js/wasm");
      setText("disclaimer", "Emulación real activa: el código ARMv7 se ejecuta en Go/WASM y el debugger refleja su estado. Un solo hilo cooperativo.");
      if (window.NucleoUI && typeof window.NucleoUI.selectApp === "function") {
        window.NucleoUI.selectApp(resultado.demo.nombre);
      }
      cargandoDemo = false;
    }).catch(function (err) {
      cargandoDemo = false;
      fallar("cargar demo: " + mensaje(err));
    });
  }

  var DEMOS_POR_APP = {
    "HUD": "hud", "Bloc": "bloc", "Crono": "bucles-thumb", "Calcula": "calcula",
    "Terminal": "terminal", "Galería": "frameworks", "Tono": "terminal", "Brújula": "bucles-thumb",
    "Señal": "senal", "Mapa": "mapa", "Ajustes": "servicios", "Archivo": "archivo", "UIKit": "uikit", "UIKit 2": "uikit2", "UIKit 3": "uikit3", "UIKit 4": "uikit4", "UIKit 5": "uikit5", "UIKit 6": "uikit6", "UIKit 7": "uikit7", "UIKit 8": "uikit8", "UIKit 9": "uikit9", "UIKit 10": "uikit10", "UIKit 11": "uikit11", "UIKit 12": "uikit12", "UIKit 13": "uikit13", "UIKit 14": "uikit14", "UIKit 15": "uikit15", "UIKit 16": "uikit16", "UIKit 17": "uikit17", "UIKit 18": "uikit18", "UIKit 19": "uikit19", "UIKit 20": "uikit20", "UIKit 21": "uikit21", "UIKit 22": "uikit22", "UIKit 23": "uikit23", "UIKit 24": "uikit24", "UIKit 25": "uikit25", "UIKit 26": "uikit26", "UIKit 27": "uikit27", "UIKit 28": "uikit28", "UIKit 29": "uikit29", "UIKit 30": "uikit30", "UIKit 31": "uikit31", "UIKit 32": "uikit32", "UIKit 33": "uikit33", "UIKit 34": "uikit34", "UIKit 35": "uikit35", "UIKit 36": "uikit36", "UIKit 37": "uikit37", "UIKit 38": "uikit38", "UIKit 39": "uikit39", "UIKit 40": "uikit40", "UIKit 41": "uikit41", "UIKit 42": "uikit42", "UIKit 43": "uikit43", "UIKit 44": "uikit44", "UIKit 45": "uikit45"
  };

  function initControles() {
    var selector = el(ID_DEMO_SELECT);
    window.NucleoDemoSeleccionado = function (nombre) {
      if (nombre === "Marble 3D") {
        if (arranqueAutomatico) arranqueAutomatico();
        return;
      }
      if (nombre === "Marble iPad") {
        if (typeof window.NucleoLanzarIPA === "function") {
          window.NucleoLanzarIPA("mm3freeipad.ipa");
        }
        return;
      }
      var id = DEMOS_POR_APP[nombre];
      if (!id) return;
      if (selector) selector.value = id;
      cargarDemo(id);
    };
    if (selector) {
      selector.addEventListener("change", function () { cargarDemo(selector.value); });
    }
    [["btn-cargar", function () { cargarDemo(selector ? selector.value : "hud"); }],
     ["btn-ejecutar", function () {
        if (!motor) return;
        aplicarEstado(motor.ejecutar(2000));
        logLine("CPU", "lote de ejecución completado");
     }],
     ["btn-paso", function () {
        if (!motor) return;
        aplicarEstado(motor.paso(1));
     }],
     ["btn-reiniciar", function () {
        if (!motor) return;
        eventosVistos = 0;
        ipaRenderActiva = false;
         ipaCargada = false;
         var marco = el("phone-frame");
         if (marco) marco.hidden = true;
         var inicio = el("home-screen");
         if (inicio) inicio.hidden = false;
         resetearVelocidad();
         aplicarEstado(motor.reiniciar());
        logLine("SYS", "máquina reiniciada");
     }]
    ].forEach(function (par) {
      var boton = el(par[0]);
      if (boton) boton.addEventListener("click", par[1]);
    });

    /* Backend opt-in del centro de desarrollo (C14 fase 4). Sólo se
       ofrece si el motor expone la orden: sin motor no se inventa
       estado. El botón no cambia el defecto ni la fábrica global. */
    var botonGL2 = el("btn-backend-webgl2");
    if (botonGL2 && motor && typeof motor.usarBackendWebGL2 === "function") {
      botonGL2.addEventListener("click", function () {
        try {
          var r = JSON.parse(motor.usarBackendWebGL2());
          if (r.activo) {
            backendActivoGL2 = true;
            setText("des-backend", r.etiqueta || ETIQUETA_GL2);
            setText("backend-webgl2-estado",
              "prototipo WebGL2 activo (readback) · sin ventaja medida" +
              (r.renderer ? " · " + r.renderer : "") +
              " (el defecto sigue siendo software)");
            logLine("GL", "prototipo WebGL2 activado por sesión (readback; sin ventaja medida)");
          } else {
            setText("backend-webgl2-estado",
              "sin WebGL2: " + (r.error || "no disponible") + " — se conserva el defecto software");
            logLine("GL", "WebGL2 no disponible: se conserva el defecto software");
          }
        } catch (e) {
          setText("backend-webgl2-estado", "error al activar: " + mensaje(e));
        }
      });
    }

    var entradaIPA = el("ipa-archivo");
    var botonIPA = el("btn-cargar-ipa");
    var botonDibujar = el("btn-dibujar-ipa");
    var botonRef = el("btn-cargar-ipa-ref");
    var botonIr = el("btn-ir-ipa");
    var ipaCargada = false;
    // La build iPad se conduce con el bucle de eventos del arnés nativo; la
    // build anterior conserva su ruta Ejecutar canónica y sus gates.
    var ipaModo = new URLSearchParams(location.search).get("ipa") === "mm3freeipad";
    var cargandoIPA = false;
    function avanzarIPA(n) {
      if (ipaModo && motor && typeof motor.ejecutarIPA === "function") {
        return motor.ejecutarIPA(n);
      }
      return motor.ejecutar(n);
    }

    function instalarIPA(buffer, nombre) {
      if (!motor) { setText("ipa-estado", "motor no listo"); return; }
      // Segunda carga en la misma sesión: la partida de la app anterior
      // no cuenta como iniciada para la recién instalada (si no,
      // entrarEnPartida y el hold-through del pointermove —que exigen
      // !jugando— no volverían a disparar nunca). Las mismas banderas
      // que fija entrarEnPartida al entrar.
      jugando = false;
      modoPartida = false;
      // Las banderas de partida (reloj HLE, bienvenida vista, VFP doble) se
      // fijan ANTES de cargar el binario: si se aplican después, la app ya
      // arrancó en modo bienvenida y el cuadro se queda en el fondo del menú.
      if (typeof motor.prepararPartida === "function") {
        motor.prepararPartida();
        modoPartida = true;
      }
      var crudo = motor.cargarIPA(aBase64(buffer));
      var respuesta;
      try {
        respuesta = typeof crudo === "string" ? JSON.parse(crudo) : crudo;
      } catch (e) {
        var crudoTexto = String(crudo).slice(0, 160);
        setText("ipa-estado", "cargarIPA: " + crudoTexto);
        logLine("IPA", "cargarIPA devolvió: " + crudoTexto);
        cargandoIPA = false;
        return;
      }
      resetearVelocidad();
      aplicarEstado(typeof crudo === "string" ? crudo : JSON.stringify(crudo));
      if (modoPartida) logLine("IPA", "modo partida activo desde el arranque");
      ipaCargada = true;
      ipaRenderActiva = true;
      setText("ipa-estado", nombre + " · " + (respuesta.recursos || 0) + " recursos");
      setText("selected-app", nombre.replace(/\.ipa$/i, ""));
      setText("selected-bundle", "IPA local");
      logLine("IPA", nombre + " cargado en el motor js/wasm");
    }

    function cargarIPA() {
      if (!entradaIPA || !entradaIPA.files || !entradaIPA.files.length) {
        setText("ipa-estado", "selecciona un IPA");
        return;
      }
      var archivo = entradaIPA.files[0];
      setText("ipa-estado", "leyendo " + archivo.name);
      archivo.arrayBuffer().then(function (buffer) {
        instalarIPA(buffer, archivo.name);
      }).catch(function (err) {
        setText("ipa-estado", "error: " + mensaje(err));
      });
    }
    if (botonIPA) botonIPA.addEventListener("click", cargarIPA);

    // Atajo de desarrollo: el IPA de referencia se sirve desde el propio
    // servidor local, no se distribuye dentro del repositorio.
    if (botonRef) botonRef.addEventListener("click", function () {
      setText("ipa-estado", "leyendo IPA de referencia local...");
      fetch("/ipa-ref/manic2free.ipa").then(function (respuesta) {
        if (!respuesta.ok) throw new Error("HTTP " + respuesta.status);
        return respuesta.arrayBuffer();
      }).then(function (buffer) {
        instalarIPA(buffer, "manic2free.ipa");
      }).catch(function (err) {
        setText("ipa-estado", "IPA de referencia no disponible: " + mensaje(err));
      });
    });

    if (botonIr) botonIr.addEventListener("click", function () {
      var tab = el("tab-boot");
      if (tab) tab.click();
      var panel = el("panel-boot");
      if (panel && typeof panel.scrollIntoView === "function") {
        panel.scrollIntoView({ block: "nearest" });
      }
    });

    // El IPA real tarda ~10,5 M pasos en publicar su primer cuadro 3D. El
    // motor limita cada lote a 1 M, así que se encadenan lotes cediendo al
    // navegador entre ellos y se actualiza <progress> de forma nativa.
    async function dibujarIPA() {
      if (!motor) { setText("ipa-estado", "motor no listo"); return; }
      if (!ipaCargada) { setText("ipa-estado", "carga un IPA primero"); return; }
      var progreso = el("progreso-ipa");
      if (progreso) progreso.value = 0;
      motorOcupado = true;
      try {
      // Se avanza más allá del primer cuadro: la app dibuja primero el fondo
      // del menú y sólo después la escena del nivel. Parar en el primer
      // cuadro dejaba la pantalla con el fondo y sin mundo 3D.
      var lotes = ipaModo ? 20 : 14;
      for (var lote = 1; lote <= lotes; lote++) {
        var texto = avanzarIPA(1000000);
        if (typeof texto !== "string" || texto.indexOf("error:") === 0) {
          fallar(texto || "ejecución sin respuesta");
          return;
        }
        aplicarEstado(texto);
        if (progreso) progreso.value = lote;
        setText("ipa-estado", "lote " + lote + "/" + lotes + " · " + (estado.pasos || 0) + " pasos");
        logLine("IPA", "lote " + lote + " ejecutado");

        await new Promise(function (resolver) { requestAnimationFrame(resolver); });
      }
      // La ruta nativa de meta (level_end_check invocada desde el HLE) NO se
      // ejercita aquí: inyectar esa llamada en mitad de la partida deja la
      // transformación de la bola congelada en un valor basura y el reloj del
      // nivel parado. Queda disponible como botón/experimento, no en la carga.
      setText("ipa-estado", (estado.pixeles || 0) + " px · trama " +
        (estado.trama_hash_hex || ((estado.trama_hash || 0) >>> 0).toString(16).toUpperCase()));
      } finally { motorOcupado = false; }
    }
    if (botonDibujar) botonDibujar.addEventListener("click", dibujarIPA);

    var botonSeguir = el("btn-seguir-ipa");
    if (botonSeguir) botonSeguir.addEventListener("click", function () {
      if (!motor || !ipaCargada || motorOcupado) return;
      motorOcupado = true;
      try {
        aplicarEstado(avanzarIPA(1000000));
        logLine("IPA", "avance 1M · " + (estado.pasos || 0) + " pasos");
      } finally { motorOcupado = false; }
    });

    // Bucle continuo de la partida (opt-in): la máquina avanza sola con un
    // presupuesto de emulación por cuadro, de modo que la entrada tenga
    // consecuencia y la partida sea jugable sin arrastrar miles de veces.
    // Los gates no lo activan; se pausa al ocultar la pestaña o al pulsar
    // otra vez el botón.
    var bucleIPA = null;
    var bucleIPAActivo = false;
    var bucleIPAPintado = 0;
    var bucleIPAMedida = { pasos: 0, desde: 0 };
    var botonBucle = el("btn-bucle-ipa");
    function pintarBotonBucle() {
      if (!botonBucle) return;
      botonBucle.textContent = bucleIPAActivo ? "Continuo: encendido" : "Continuo: apagado";
      botonBucle.setAttribute("aria-pressed", bucleIPAActivo ? "true" : "false");
      botonBucle.classList.toggle("controles__btn--primary", bucleIPAActivo);
    }
    function pararBucleIPA() {
      bucleIPAActivo = false;
      if (bucleIPA !== null) { cancelAnimationFrame(bucleIPA); bucleIPA = null; }
      pintarBotonBucle();
    }
    function cuadroBucleIPA() {
      if (!bucleIPAActivo) return;
      if (document.hidden) { bucleIPA = requestAnimationFrame(cuadroBucleIPA); return; }
      var t0 = performance.now();
      var pasos = 0;
      var ultimo = null;
      while (!motorOcupado && performance.now() - t0 < 12 && pasos < 400000) {
        ultimo = avanzarIPA(20000);
        if (typeof ultimo !== "string" || ultimo.indexOf("error:") === 0) {
          fallar(ultimo || "ejecución sin respuesta");
          pararBucleIPA();
          return;
        }
        pasos += 20000;
      }
      var ahoraMs = performance.now();
      if (ultimo && ahoraMs - bucleIPAPintado >= 80) {
        bucleIPAPintado = ahoraMs;
        aplicarEstado(ultimo);
      }
      bucleIPAMedida.pasos += pasos;
      if (!bucleIPAMedida.desde) bucleIPAMedida.desde = ahoraMs;
      if (pasos > 0 && ahoraMs - bucleIPAMedida.desde >= 1000) {
        var ritmo = bucleIPAMedida.pasos / ((ahoraMs - bucleIPAMedida.desde) / 1000);
        setText("ipa-estado", "continuo · " + Math.round(ritmo / 1000) + "k pasos/s · " +
          ((estado && estado.pasos) || 0) + " pasos");
        bucleIPAMedida = { pasos: 0, desde: ahoraMs };
      }
      bucleIPA = requestAnimationFrame(cuadroBucleIPA);
    }
    function arrancarBucleIPA() {
      if (bucleIPAActivo || !motor) return;
      if (!ipaCargada) { setText("ipa-estado", "carga un IPA primero"); return; }
      bucleIPAActivo = true;
      bucleIPAPintado = 0;
      bucleIPAMedida = { pasos: 0, desde: 0 };
      pintarBotonBucle();
      bucleIPA = requestAnimationFrame(cuadroBucleIPA);
    }
    if (botonBucle) botonBucle.addEventListener("click", function () {
      if (bucleIPAActivo) { pararBucleIPA(); logLine("IPA", "bucle continuo detenido"); }
      else { arrancarBucleIPA(); logLine("IPA", "bucle continuo iniciado"); }
    });
    document.addEventListener("visibilitychange", function () {
      if (document.hidden && bucleIPAActivo) pararBucleIPA();
    });

    // Toque sobre la pantalla del teléfono: se traduce a coordenadas del
    // framebuffer y se entrega a la app por el mismo camino UIKit.
    var marco = el("phone-frame");
    var marcador = el("touch-marker");
    var marcadorTemporizador = null;
    var tocando = false;
    var jugando = false;
    if (marco) {
      // Coordenadas del puntero. La inclinación usa la fracción del canvas
      // visible (0..1), pero el toque que se entrega a la app debe ir en el
      // espacio de la vista emulada (dimensiones de la trama HLE: 768×1024 en
      // el iPad), no en el tamaño CSS del canvas (320×568): enviar 320×568 a
      // una vista de 768×1024 desplaza el toque al cuadrante inferior
      // izquierdo y ningún botón de la app recibe el clic.
      function coordsPuntero(evento) {
        var rect = marco.getBoundingClientRect();
        if (!rect.width || !rect.height) return null;
        var fx = Math.max(0, Math.min(1, (evento.clientX - rect.left) / rect.width));
        var fy = Math.max(0, Math.min(1, (evento.clientY - rect.top) / rect.height));
        var anchoApp = marco.width;
        var altoApp = marco.height;
        try {
          var dim = motor && typeof motor.dimensionesTrama === "function"
            ? JSON.parse(motor.dimensionesTrama()) : null;
          if (dim && dim.ancho > 0 && dim.alto > 0) { anchoApp = dim.ancho; altoApp = dim.alto; }
        } catch (e) { /* se conserva el tamaño del canvas */ }
        return {
          x: Math.max(0, Math.min(anchoApp - 1, fx * anchoApp)),
          y: Math.max(0, Math.min(altoApp - 1, fy * altoApp)),
          fraccionX: fx,
          fraccionY: fy,
          porcentajeX: fx * 100,
          porcentajeY: fy * 100
        };
      }
      function inclinar(evento, p) {
        if (!motor) return;
        // El puntero representa una pose estática: los bordes inclinan hasta
        // 60° por eje y la gravedad resultante conserva exactamente 1 g.
        var roll = (0.5 - p.fraccionY) * 120;
        var pitch = (p.fraccionX - 0.5) * 120;
        var respuesta;
        if (typeof motor.inclinacionFisica === "function") {
          respuesta = motor.inclinacionFisica(roll, pitch, 0);
        } else if (typeof motor.inclinar === "function") {
          // Compatibilidad con motores WASM antiguos que aún no exponen el
          // generador físico.
          respuesta = motor.inclinar((p.fraccionX * 2 - 1) * 9.8,
            (p.fraccionY * 2 - 1) * 9.8);
        } else {
          return;
        }
        if (typeof respuesta === "string" && respuesta.indexOf("error:") === 0) fallar(respuesta);
      }
      function senalar(evento) {
        if (!marcador) return;
        var sr = marco.parentNode.getBoundingClientRect();
        var x = Math.max(0, Math.min(sr.width, evento.clientX - sr.left));
        var y = Math.max(0, Math.min(sr.height, evento.clientY - sr.top));
        marcador.style.left = x + "px";
        marcador.style.top = y + "px";
        marcador.hidden = false;
        if (marcadorTemporizador) clearTimeout(marcadorTemporizador);
        // Con clics rápidos puede perderse el pointerup: el indicador se
        // apaga solo para no quedarse pegado en la pantalla.
        marcadorTemporizador = setTimeout(function () {
          marcador.hidden = true;
          marcadorTemporizador = null;
        }, 3000);
      }
      function stateCheck(fis) {
        if (!fis || !fis.apoyada || !estado || estado.pixeles <= 0 ||
            !motor || typeof motor.bola !== "function") return false;
        try {
          var bola = JSON.parse(motor.bola());
          return !!bola && bola.obj !== 0;
        } catch (e) {
          return false;
        }
      }
      function entrarEnPartida() {
        if (jugando || !motor || typeof motor.jugar !== "function") return;
        jugando = true;
        aplicarEstado(motor.jugar());
        modoPartida = true;
        // Avanzar hasta que la escena del juego esté dibujada y la bola
        // apoyada: antes de ahí la app sigue en el fondo del menú.
        for (var lote = 0; lote < 16; lote++) {
          aplicarEstado(avanzarIPA(1000000));
          var fis = null;
          try { fis = motor.fisica ? JSON.parse(motor.fisica()) : null; } catch (e) { fis = null; }
          if (estado && estado.pasos >= 14000000 && stateCheck(fis)) break;
        }
        logLine("IPA", "partida iniciada · " + (estado ? estado.pasos : 0) + " pasos");
      }
      if (ipaCargada) {
        setTimeout(function () { entrarEnPartida(); pintarTramaTelefono(); }, 600);
      }
      var botonJugar = el("btn-jugar");
      if (botonJugar) {
        botonJugar.addEventListener("click", function () {
          entrarEnPartida();
          pintarTramaTelefono();
        });
      }
      marco.addEventListener("pointerdown", function (evento) {
        if (!motor || typeof motor.tocar !== "function") return;
        var p = coordsPuntero(evento);
        if (!p) return;
        if (!ipaRenderActiva) {
          // Demo con jerarquía pintada (p. ej. UIKit): el toque se entrega
          // a la vista como tap (touchesEnded vía motor.tocar), sin
          // inclinación ni entrada en partida —eso es solo de la ruta IPA—.
          // Sin canvas visible (demo sin vistas) no hay qué tocar.
          if (marco.hidden) return;
          tocando = true;
          senalar(evento);
          var enviadoDemo = motor.tocar(p.x, p.y);
          if (typeof enviadoDemo === "string" && enviadoDemo.indexOf("error:") === 0) {
            fallar(enviadoDemo);
            return;
          }
          aplicarEstado(enviadoDemo);
          logLine("UI", "toque demo " + Math.round(p.x) + "," + Math.round(p.y) + " -> vista");
          return;
        }
        // El gesto se registra y la inclinación se entrega siempre, incluso
        // si el motor está ocupado (p. ej. durante los lotes de dibujarIPA
        // al cargar): descartar el pointerdown dejaba tocando=false y
        // todos los moves siguientes se perdían hasta el próximo toque.
        tocando = true;
        senalar(evento);
        inclinar(evento, p);
        if (motorOcupado) return;
        // El primer toque entra en la partida: se reinicia la máquina con el
        // reloj y la bienvenida descartada, y se avanza hasta el primer cuadro.
        // El estado canónico previo se conserva intacto para la verificación.
        entrarEnPartida();
        senalar(evento);
        var enviado = motor.tocar(p.x, p.y);
        if (typeof enviado === "string" && enviado.indexOf("error:") === 0) {
          fallar(enviado);
          return;
        }
        var antesPx = estado && estado.pixeles;
        var respuesta = avanzarIPA(200000);
        aplicarEstado(respuesta);
        try {
          var despuesEstado = JSON.parse(respuesta);
          if (antesPx && despuesEstado.pixeles !== antesPx) {
            setText("met-interaccion", antesPx + " → " + despuesEstado.pixeles + " px");
          }
        } catch (e) { /* el estado ya se validó en aplicarEstado */ }
        logLine("UI", "toque " + Math.round(p.x) + "," + Math.round(p.y) + " -> app");
      });
      marco.addEventListener("pointermove", function (evento) {
        if (!tocando || !ipaRenderActiva ||
            typeof motor.ejecutar !== "function") return;
        var p = coordsPuntero(evento);
        if (!p) return;
        senalar(evento);
        // La inclinación llega aunque el motor esté ocupado; solo se
        // difiere el lote de ejecución hasta que quede libre.
        inclinar(evento, p);
        if (motorOcupado) return;
        // Hold-through: si el pointerdown cayó durante la carga, la
        // entrada en partida y el toque inicial quedaron diferidos; se
        // entregan en el primer move con el motor libre, sin exigir un
        // nuevo pointerdown a un gesto que sigue pulsado. Si el usuario
        // soltó antes de liberarse, tocando ya es false y no llega aquí.
        if (!jugando && typeof motor.tocar === "function") {
          entrarEnPartida();
          senalar(evento);
          var enviado = motor.tocar(p.x, p.y);
          if (typeof enviado === "string" && enviado.indexOf("error:") === 0) {
            fallar(enviado);
            return;
          }
        }
        // La inclinación llega al acelerómetro, pero sin avanzar la máquina
        // la bola no responde: cada gesto ejecuta un lote corto para que el
        // toque tenga consecuencia visible en la malla y en el framebuffer.
        aplicarEstado(avanzarIPA(50000));
      });
      function soltar() {
        if (marcadorTemporizador) {
          clearTimeout(marcadorTemporizador);
          marcadorTemporizador = null;
        }
        if (marcador) marcador.hidden = true;
        if (!tocando) return;
        tocando = false;
        if (motor && typeof motor.inclinacionFisica === "function") motor.inclinacionFisica(0, 0, 0);
        else if (motor && typeof motor.inclinar === "function") motor.inclinar(0, 0);
      }
      window.addEventListener("pointerup", soltar);
      window.addEventListener("pointercancel", soltar);
      window.addEventListener("blur", soltar);
    }

    // La página es una aplicación: arranca sola con el IPA de referencia.
    // `?ipa=mm3freeipad` selecciona la build iPad; el icono "Marble iPad"
    // permite lanzarla también sin tocar la URL. El arranque por defecto
    // sigue siendo manic2free.ipa y sus gates canónicos no cambian.
    function lanzarIPA(nombreIPA) {
      if (cargandoIPA) return;
      cargandoIPA = true;
      ipaModo = nombreIPA === "mm3freeipad.ipa";
      setText("ipa-estado", "iniciando " + nombreIPA + "…");
      logLine("APP", "arranque automático del IPA " + nombreIPA);
      fetch("/ipa-ref/" + nombreIPA, { cache: "no-store" }).then(function (respuesta) {
        if (!respuesta.ok) throw new Error("HTTP " + respuesta.status);
        return respuesta.arrayBuffer();
      }).then(function (buffer) {
        instalarIPA(buffer, nombreIPA);
        return dibujarIPA();
      }).then(function () {
        cargandoIPA = false;
        var tab = el("tab-malla");
        if (tab) tab.click();
      }).catch(function (err) {
        cargandoIPA = false;
        logLine("APP", "lanzarIPA fallo: " + mensaje(err));
        setText("ipa-estado", nombreIPA + " no disponible: " + mensaje(err));
      });
    }
    window.NucleoLanzarIPA = lanzarIPA;
    arranqueAutomatico = function () {
      var deseado = new URLSearchParams(location.search).get("ipa");
      lanzarIPA(deseado === "mm3freeipad" ? "mm3freeipad.ipa" : "manic2free.ipa");
    };
  }

  /* ---------- Hilos reales con Web Workers + SharedArrayBuffer ---------- */

  function instalarHilosReales() {
    motor.hilosReales = function (numero) {
      return new Promise(function (resolve) {
        var cancelar = null;
        if (typeof SharedArrayBuffer === "undefined" || typeof Worker === "undefined") {
          resolve("error: se requieren SharedArrayBuffer y Worker (COOP/COEP)");
          return;
        }
        fetch("demos/hud.json", { cache: "no-store" }).then(function (resp) {
          return resp.text();
        }).then(function (json) {
          var comun = new SharedArrayBuffer(numero * 4);
          var banderas = new Int32Array(comun);
          var estados = new Array(numero);
          var listos = new Array(numero).fill(false);
          var recibidos = new Array(numero).fill(false);
          var trabajadores = [];
          var espera = null;
          var limite = null;
          var finalizada = false;
          function finalizar(resultado) {
            if (finalizada) return;
            finalizada = true;
            cancelar = null;
            if (espera !== null) clearInterval(espera);
            if (limite !== null) globalThis.clearTimeout(limite);
            trabajadores.forEach(function (w) {
              w.terminate();
              w.onmessage = null;
              w.onerror = null;
              w.onmessageerror = null;
            });
            trabajadores.length = 0;
            resolve(resultado);
          }
          cancelar = finalizar;
          function comprobar() {
            for (var j = 0; j < numero; j++) {
              if (!listos[j] || !recibidos[j] || Atomics.load(banderas, j) !== 1) return;
            }
            finalizar(estados);
          }
          espera = setInterval(comprobar, 20);
          limite = globalThis.setTimeout(function () {
            var pendientes = [];
            for (var j = 0; j < numero; j++) {
              pendientes.push(j + "(listo=" + listos[j] + ",mensaje=" + recibidos[j] +
                ",flag=" + Atomics.load(banderas, j) + ")");
            }
            finalizar("error: tiempo de espera agotado en los workers: " + pendientes.join(","));
          }, 8000);
          for (var i = 0; i < numero; i++) {
            var trabajador = new Worker("worker.js");
            trabajadores.push(trabajador);
            (function (id, worker) {
              worker.onerror = function (evento) {
                finalizar("error: worker " + id + ": " + (evento.message || "fallo de ejecución"));
              };
              worker.onmessageerror = function () {
                finalizar("error: worker " + id + " envió un mensaje no deserializable");
              };
              worker.onmessage = function (evento) {
                var respuesta = evento.data;
                if (!respuesta || typeof respuesta !== "object") {
                  finalizar("error: worker " + id + " envió una respuesta inválida");
                  return;
                }
                if (respuesta.error) {
                  finalizar("error: worker " + id + ": " + respuesta.error);
                  return;
                }
                if (respuesta.listo === true) {
                  if (listos[id]) return;
                  listos[id] = true;
                  try {
                    worker.postMessage({ id: id, json: json, pasos: 100, sab: comun, slot: id });
                  } catch (error) {
                    finalizar("error: no se pudo enviar al worker " + id + ": " + mensaje(error));
                    return;
                  }
                  comprobar();
                  return;
                }
                if (typeof respuesta.id !== "number") {
                  finalizar("error: worker " + id + " respondió sin id ni señal de listo");
                  return;
                }
                var idRespuesta = respuesta.id;
                if (!Number.isInteger(idRespuesta) || idRespuesta < 0 || idRespuesta >= numero ||
                    idRespuesta !== id || recibidos[id]) return;
                if (!Object.prototype.hasOwnProperty.call(respuesta, "estado")) {
                  finalizar("error: worker " + id + " respondió sin estado");
                  return;
                }
                recibidos[id] = true;
                estados[id] = respuesta.estado;
                comprobar();
              };
            })(i, trabajador);
          }
        }).catch(function (error) {
          var fallo = "error: " + mensaje(error);
          if (cancelar !== null) cancelar(fallo);
          else resolve(fallo);
        });
      });
    };
  }

  /* ---------- Arranque del módulo ---------- */

  function esperarMotor(intentos) {
    if (globalThis.NucleoMotor) {
      motor = globalThis.NucleoMotor;
      logLine("WASM", "motor real disponible");
      instalarHilosReales();
      iniciarMedicionDesarrollo();
      initControles();
      // El teléfono arranca en su rejilla de iconos; el icono "Marble 3D"
      // es el que lanza el IPA de referencia.
      cargarDemo("hud");
      return;
    }
    if (intentos <= 0) { fallar("window.NucleoMotor no apareció tras el arranque"); return; }
    globalThis.setTimeout(function () { esperarMotor(intentos - 1); }, 50);
  }

  function arrancar() {
    if (typeof globalThis.Go !== "function") {
      fallar("Go() no disponible: falta wasm_exec.js");
      return;
    }
    setText(ID_ENGINE_STATE, "js/wasm · cargando motor…");
    capturarSalidaGo();

    Promise.resolve()
      .then(function () { return fetch(MODULE_URL, { cache: "no-store" }); })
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
          if (falloActivo) return;
          logLine("WASM", "módulo instanciado");
          var ejecucion = go.run(resultado.instance);
          esperarMotor(100);
          if (ejecucion && typeof ejecucion.then === "function") {
            ejecucion.then(function () { vaciarPendiente(); }).catch(function (err) {
              fallar("ejecución Go: " + mensaje(err));
            });
          }
        });
      })
      .catch(function (err) { fallar("carga WASM: " + mensaje(err)); });
  }

  // Giroscopio discreto: cuatro flechas. Al mantener una pulsada se aplica
  // la inclinación una y otra vez y se avanza el motor, para que el efecto
  // se vea en la bola mientras el dedo sigue sobre el botón.
  var giroVectores = {
    up: [0, -4.9], down: [0, 4.9],
    left: [-4.9, 0], right: [4.9, 0]
  };
  var giroTimer = null;
  var giroBoton = null;
  function pararGiro() {
    if (giroTimer !== null) {
      clearInterval(giroTimer);
      giroTimer = null;
    }
    if (giroBoton) giroBoton.classList.remove("is-activo");
    giroBoton = null;
    if (motor && typeof motor.inclinar === "function") motor.inclinar(0, 0);
  }
  Array.prototype.forEach.call(document.querySelectorAll(".giro__btn"), function (boton) {
    var vec = giroVectores[boton.dataset.giro];
    if (!vec) return;
    boton.addEventListener("pointerdown", function (ev) {
      ev.preventDefault();
      pararGiro();
      giroBoton = boton;
      boton.classList.add("is-activo");
      if (motor && typeof motor.inclinar === "function") motor.inclinar(vec[0], vec[1]);
      giroTimer = setInterval(function () {
        if (!motor || typeof motor.inclinar !== "function") return;
        motor.inclinar(vec[0], vec[1]);
        if (typeof motor.ejecutar === "function") avanzarIPA(50000);
      }, 100);
      try { boton.setPointerCapture(ev.pointerId); } catch (e) { /* no crítico */ }
    });
    boton.addEventListener("pointerup", pararGiro);
    boton.addEventListener("pointercancel", pararGiro);
    boton.addEventListener("lostpointercapture", pararGiro);
  });

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", arrancar);
  } else {
    arrancar();
  }
})();
