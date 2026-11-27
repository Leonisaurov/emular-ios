/* ============================================================
   NÚCLEO/iOS · catálogo de demos propias ejecutables
   Cada entrada apunta a un JSON con código ARMv7 real. El motor
   js/wasm recibe los bytes del JSON; no hay datos de muestra.
   ============================================================ */
(function () {
  "use strict";

  var DEMOS = Object.freeze([
    { id: "hud", nombre: "HUD", bundle: "demo.nucleo.hud", archivo: "demos/hud.json" },
    { id: "bloc", nombre: "Bloc", bundle: "demo.nucleo.bloc", archivo: "demos/bloc.json" },
    { id: "calcula", nombre: "Calcula", bundle: "demo.nucleo.calcula", archivo: "demos/calcula.json" },
    { id: "terminal", nombre: "Terminal", bundle: "demo.nucleo.terminal", archivo: "demos/terminal.json" },
    { id: "bucles-thumb", nombre: "Crono", bundle: "demo.nucleo.bucles", archivo: "demos/bucles-thumb.json" },
    { id: "senal", nombre: "Señal", bundle: "demo.nucleo.senal", archivo: "demos/senal.json" },
    { id: "mapa", nombre: "Mapa", bundle: "demo.nucleo.mapa", archivo: "demos/mapa.json" },
    { id: "archivo", nombre: "Archivo", bundle: "demo.nucleo.archivo", archivo: "demos/archivo.json" },
    { id: "servicios", nombre: "Ajustes", bundle: "demo.nucleo.servicios", archivo: "demos/servicios.json" },
    { id: "frameworks", nombre: "Galería", bundle: "demo.nucleo.frameworks", archivo: "demos/frameworks.json" },
    { id: "dyld", nombre: "Dyld", bundle: "demo.nucleo.dyld", archivo: "bin/demo_dyld.bin", binario: true },
    { id: "dyld-ipa", nombre: "Launcher", bundle: "demo.nucleo.dyld.ipa", archivo: "bin/demo_dyld.ipa", binario: true },
    { id: "aarch64", nombre: "AArch64", bundle: "demo.nucleo.aarch64", archivo: "demos/a64.json" },
    { id: "a64b", nombre: "A64-Ops", bundle: "demo.nucleo.aarch64.ops", archivo: "demos/a64b.json" },
    { id: "a64c", nombre: "A64-Pares", bundle: "demo.nucleo.aarch64.pares", archivo: "demos/a64c.json" },
    { id: "jit", nombre: "JIT", bundle: "demo.nucleo.jit", archivo: "demos/jit.json" },
    { id: "thumb-pila", nombre: "Pila", bundle: "demo.nucleo.thumb.pila", archivo: "demos/thumb-pila.json" },
    { id: "a64d", nombre: "A64-Bytes", bundle: "demo.nucleo.aarch64.bytes", archivo: "demos/a64d.json" }
  ]);

  function porId(id) {
    for (var i = 0; i < DEMOS.length; i++) {
      if (DEMOS[i].id === id) return DEMOS[i];
    }
    return DEMOS[0];
  }

  function cargar(id) {
    var demo = porId(id);
    return fetch(demo.archivo, { cache: "no-store" }).then(function (resp) {
      if (!resp.ok) throw new Error("HTTP " + resp.status + " al cargar " + demo.archivo);
      return demo.binario ? resp.arrayBuffer() : resp.text();
    }).then(function (contenido) {
      return demo.binario
        ? { demo: demo, binario: true, bytes: contenido }
        : { demo: demo, json: contenido };
    });
  }

  window.NucleoDemos = Object.freeze({
    lista: DEMOS,
    porId: porId,
    cargar: cargar
  });
})();
