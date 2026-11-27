/* ============================================================
   NÚCLEO/iOS · interacción visual mínima de la maqueta
   Sin emulación real. Los identificadores de abajo son la
   superficie estable que el motor Go/WASM enlazará más adelante.
   ============================================================ */
(function () {
  "use strict";

  /* --- ID estables: punto de enlace futuro con Go/WASM --- */
  var IDS = Object.freeze({
    engineStateWrap: "engine-state-wrap",
    engineLed: "engine-led",
    engineState: "engine-state",
    targetSelect: "target-select",
    sessionClock: "session-clock",
    deviceShell: "device-shell",
    deviceClock: "device-clock",
    deviceMeta: "device-meta",
    phoneScreen: "phone-screen",
    homeGreeting: "home-greeting",
    appGrid: "app-grid",
    dock: "dock",
    pageDots: "page-dots",
    appReadout: "app-readout",
    selectedApp: "selected-app",
    selectedBundle: "selected-bundle",
    panelTabs: "panel-tabs",
    panelRegisters: "panel-registers",
    panelMemory: "panel-memory",
    panelPipeline: "panel-pipeline",
    panelFrameworks: "panel-frameworks",
    panelBoot: "panel-boot",
    tickValue: "tick-value",
    registerGrid: "register-grid",
    memoryDump: "memory-dump",
    pipelineView: "pipeline-view",
    frameworkList: "framework-list",
    bootLog: "boot-log",
    disassembly: "disassembly"
  });

  function el(id) { return document.getElementById(id); }

  /* ---------- Relojes y fecha ---------- */
  var MESES = ["ENERO", "FEBRERO", "MARZO", "ABRIL", "MAYO", "JUNIO",
    "JULIO", "AGOSTO", "SEPTIEMBRE", "OCTUBRE", "NOVIEMBRE", "DICIEMBRE"];
  var DIAS = ["DOMINGO", "LUNES", "MARTES", "MIÉRCOLES", "JUEVES", "VIERNES", "SÁBADO"];

  function pad(n) { return String(n).padStart(2, "0"); }

  function updateClocks() {
    var now = new Date();
    var hhmmss = pad(now.getHours()) + ":" + pad(now.getMinutes()) + ":" + pad(now.getSeconds());
    var hhmm = now.getHours() + ":" + pad(now.getMinutes());

    var session = el(IDS.sessionClock);
    if (session) {
      session.textContent = hhmmss;
      session.setAttribute("datetime", now.toISOString());
    }

    var device = el(IDS.deviceClock);
    if (device) {
      device.textContent = hhmm;
      device.setAttribute("datetime", now.toISOString());
    }
  }

  function updateGreeting() {
    var now = new Date();
    var node = el(IDS.homeGreeting);
    if (node) {
      node.textContent = DIAS[now.getDay()] + " " + now.getDate() + " DE " + MESES[now.getMonth()];
    }
  }

  /* ---------- Pestañas del panel de instrumentación ---------- */
  function initTabs() {
    var tabs = Array.prototype.slice.call(
      document.querySelectorAll('[role="tab"][aria-controls]')
    );
    if (!tabs.length) return;

    function activate(tab, focus) {
      tabs.forEach(function (other) {
        var active = other === tab;
        other.classList.toggle("is-active", active);
        other.setAttribute("aria-selected", active ? "true" : "false");
        other.tabIndex = active ? 0 : -1;

        var panel = el(other.getAttribute("aria-controls"));
        if (panel) {
          panel.hidden = !active;
          panel.classList.toggle("is-active", active);
        }
      });
      if (focus) tab.focus();
    }

    tabs.forEach(function (tab, index) {
      tab.addEventListener("click", function () { activate(tab, false); });
      tab.addEventListener("keydown", function (event) {
        var target = null;
        switch (event.key) {
          case "ArrowRight": target = tabs[(index + 1) % tabs.length]; break;
          case "ArrowLeft":  target = tabs[(index - 1 + tabs.length) % tabs.length]; break;
          case "Home":       target = tabs[0]; break;
          case "End":        target = tabs[tabs.length - 1]; break;
          default: return;
        }
        event.preventDefault();
        activate(target, true);
      });
    });
  }

  /* ---------- Selección de iconos ---------- */
  function selectApp(button) {
    if (!button) return;
    var apps = Array.prototype.slice.call(document.querySelectorAll(".app"));
    apps.forEach(function (app) { app.classList.remove("is-selected"); });
    button.classList.add("is-selected");

    var name = button.getAttribute("data-app") || "—";
    var bundle = button.getAttribute("data-bundle") || "sin bundle";
    var selected = el(IDS.selectedApp);
    var bundleNode = el(IDS.selectedBundle);
    if (selected) selected.textContent = name;
    if (bundleNode) bundleNode.textContent = bundle;
  }

  function initApps() {
    document.querySelectorAll(".app[data-app]").forEach(function (button) {
      button.addEventListener("click", function () { selectApp(button); });
    });
  }

  /* ---------- Latido visual de telemetría (solo ilustrativo) ---------- */
  var tick = 0;
  function initTelemetry() {
    window.setInterval(function () {
      tick = (tick + 1) & 0xffff;
      var node = el(IDS.tickValue);
      if (node) node.textContent = "0x" + pad(tick >> 8) + pad(tick & 0xff);
    }, 900);
  }

  /* ---------- Superficie pública para el futuro motor Go/WASM ---------- */
  window.NucleoUI = Object.freeze({
    ids: IDS,
    selectApp: function (appName) {
      var match = Array.prototype.slice
        .call(document.querySelectorAll(".app[data-app]"))
        .find(function (button) { return button.getAttribute("data-app") === appName; });
      selectApp(match);
    },
    setEngineState: function (text, level) {
      var node = el(IDS.engineState);
      var led = el(IDS.engineLed);
      if (node) node.textContent = text;
      if (led && level) {
        led.classList.remove("led--amber", "led--green");
        led.classList.add(level === "ok" ? "led--green" : "led--amber");
      }
    },
    setTarget: function (value) {
      var select = el(IDS.targetSelect);
      if (!select) return;
      Array.prototype.forEach.call(select.options, function (option) {
        if (option.value === value && !option.disabled) select.value = value;
      });
    },
    setText: function (id, text) {
      var node = el(id);
      if (node) node.textContent = text;
    }
  });

  /* ---------- Arranque ---------- */
  document.addEventListener("DOMContentLoaded", function () {
    updateClocks();
    updateGreeting();
    initTabs();
    initApps();
    initTelemetry();
    window.setInterval(updateClocks, 1000);
  });
})();
