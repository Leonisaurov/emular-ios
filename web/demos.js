/* ============================================================
   NÚCLEO/iOS · manifiesto único de aplicaciones del launcher
   Cada entrada apunta a un JSON/binario real (tipo "demo") o a
   un IPA de referencia local (tipo "ipa-ref", servido desde
   /ipa-ref/ y lanzado por arranque.js vía motor.cargarIPA; NO
   pasa por NucleoDemos.cargar). El motor js/wasm recibe los
   bytes reales; no hay datos de muestra.

   Campos por entrada:
   - iconoClase/iconoSvg: sistema de iconos existente en
     index.html (span.app__icon--<clase> + SVG 32×32 inline).
   - categoria: agrupación visible en el centro de desarrollo.
   - estado/estadoDetalle: según docs/COMPATIBILIDAD.md.
   - arquitectura: ARMv7/AArch64/IPA según la entrada.
   - enLauncher/ordenLauncher/enDock/ordenDock: composición
     del home y del dock, que el launcher genera desde aquí.
     Las entradas de demo sin estos campos quedan fuera del
     home pero siguen disponibles en el selector DEMO y en la
     tabla de compatibilidad.
   - aliasLauncher: iconos históricos del home/dock que no
     tienen demo propia y ejecutan el binario real de esta
     entrada vía DEMOS_POR_APP (arranque.js). Se declaran
     aquí para que la generación no pierda ningún botón.
   API pública intacta: window.NucleoDemos {lista, porId, cargar}.
   ============================================================ */
(function () {
  "use strict";

  var ESTADO_DEMOS = "verificada";
  var DETALLE_DEMOS = "Funcional bajo escenarios probados (docs/COMPATIBILIDAD.md: demos propias testdata/; engine-check con fases dyld/ipa/aarch64/workers/jit en verde)";

  var DEMOS = Object.freeze([
    { id: "hud", nombre: "HUD", bundle: "demo.nucleo.hud", archivo: "demos/hud.json",
      tipo: "demo", iconoClase: "hud",
      iconoSvg: '<svg viewBox="0 0 32 32"><circle cx="16" cy="16" r="10" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="16" cy="16" r="3"/><path d="M16 2v5M16 25v5M2 16h5M25 16h5" fill="none" stroke="currentColor" stroke-width="2"/></svg>',
      categoria: "Diagnóstico", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "ARMv7", descripcion: "suma 1..10", enLauncher: true, ordenLauncher: 1, enDock: true, ordenDock: 1 },
    { id: "bloc", nombre: "Bloc", bundle: "demo.nucleo.bloc", archivo: "demos/bloc.json",
      tipo: "demo", iconoClase: "bloc",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="6" y="5" width="20" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M11 12h10M11 17h10M11 22h6" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
      categoria: "Utilidades", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "ARMv7", descripcion: "lógicas", enLauncher: true, ordenLauncher: 2, enDock: true, ordenDock: 2 },
    { id: "calcula", nombre: "Calcula", bundle: "demo.nucleo.calcula", archivo: "demos/calcula.json",
      tipo: "demo", iconoClase: "calcula",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="5" y="5" width="22" height="22" rx="4" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="11" cy="12" r="1.6"/><circle cx="16" cy="12" r="1.6"/><circle cx="21" cy="12" r="1.6"/><circle cx="11" cy="17" r="1.6"/><circle cx="16" cy="17" r="1.6"/><circle cx="21" cy="17" r="1.6"/><path d="M10 23h12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>',
      categoria: "Utilidades", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "ARMv7", descripcion: "MUL/MLA", enLauncher: true, ordenLauncher: 7 },
    { id: "terminal", nombre: "Terminal", bundle: "demo.nucleo.terminal", archivo: "demos/terminal.json",
      tipo: "demo", iconoClase: "terminal",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="6" width="24" height="20" rx="4" fill="none" stroke="currentColor" stroke-width="2"/><path d="M10 13l4 3-4 3M17 20h6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "Diagnóstico", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "ARMv7", descripcion: "HLE write", enLauncher: true, ordenLauncher: 10, enDock: true, ordenDock: 4,
      aliasLauncher: [{ dataApp: "Tono", bundleLauncher: "demo.nucleo.tono", iconoClase: "tono",
        iconoSvg: '<svg viewBox="0 0 32 32"><rect x="5" y="13" width="3" height="6" rx="1.5"/><rect x="11" y="8" width="3" height="16" rx="1.5"/><rect x="17" y="11" width="3" height="10" rx="1.5"/><rect x="23" y="6" width="3" height="20" rx="1.5"/></svg>',
        ordenLauncher: 5, enDock: true, ordenDock: 3 }] },
    { id: "bucles-thumb", nombre: "Crono", bundle: "demo.nucleo.bucles", archivo: "demos/bucles-thumb.json",
      tipo: "demo", iconoClase: "crono", bundleLauncher: "demo.nucleo.crono",
      iconoSvg: '<svg viewBox="0 0 32 32"><circle cx="16" cy="16" r="11" fill="none" stroke="currentColor" stroke-width="2"/><path d="M16 8v9l6 3" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>',
      categoria: "Diagnóstico", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "ARMv7 · Thumb", descripcion: "Thumb16", enLauncher: true, ordenLauncher: 3,
      aliasLauncher: [{ dataApp: "Brújula", bundleLauncher: "demo.nucleo.brujula", iconoClase: "brujula",
        iconoSvg: '<svg viewBox="0 0 32 32"><circle cx="16" cy="16" r="11" fill="none" stroke="currentColor" stroke-width="2"/><path d="M20 12l-3 7-7 3 3-7Z"/></svg>',
        ordenLauncher: 6 }] },
    { id: "senal", nombre: "Señal", bundle: "demo.nucleo.senal", archivo: "demos/senal.json",
      tipo: "demo", iconoClase: "senal",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="19" width="4" height="8" rx="1"/><rect x="11" y="14" width="4" height="13" rx="1"/><rect x="18" y="9" width="4" height="18" rx="1"/><rect x="25" y="4" width="4" height="23" rx="1"/></svg>',
      categoria: "Diagnóstico", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "ARMv7", descripcion: "desplazamientos", enLauncher: true, ordenLauncher: 8 },
    { id: "mapa", nombre: "Mapa", bundle: "demo.nucleo.mapa", archivo: "demos/mapa.json",
      tipo: "demo", iconoClase: "mapa",
      iconoSvg: '<svg viewBox="0 0 32 32"><path d="M4 9l8-3 8 3 8-3v19l-8 3-8-3-8 3Z" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/><path d="M12 6v19M20 9v19" fill="none" stroke="currentColor" stroke-width="1.4"/></svg>',
      categoria: "Diagnóstico", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "ARMv7", descripcion: "saltos condicionales", enLauncher: true, ordenLauncher: 9 },
    { id: "archivo", nombre: "Archivo", bundle: "demo.nucleo.archivo", archivo: "demos/archivo.json",
      tipo: "demo", iconoClase: "archivo",
      iconoSvg: '<svg viewBox="0 0 32 32"><path d="M4 9a3 3 0 0 1 3-3h6l3 3h9a3 3 0 0 1 3 3v11a3 3 0 0 1-3 3H7a3 3 0 0 1-3-3Z" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/><path d="M4 13h24" fill="none" stroke="currentColor" stroke-width="1.4"/></svg>',
      categoria: "Utilidades", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "ARMv7", descripcion: "LDM/STM", enLauncher: true, ordenLauncher: 12 },
    { id: "servicios", nombre: "Ajustes", bundle: "demo.nucleo.servicios", archivo: "demos/servicios.json",
      tipo: "demo", iconoClase: "ajustes", bundleLauncher: "demo.nucleo.ajustes",
      iconoSvg: '<svg viewBox="0 0 32 32"><path d="M13.3 5h5.4l.9 3.2 2.6 1.5 3.2-.9 2.7 4.7-2.4 2.2v3l2.4 2.2-2.7 4.7-3.2-.9-2.6 1.5-.9 3.2h-5.4l-.9-3.2-2.6-1.5-3.2.9-2.7-4.7 2.4-2.2v-3L4 13.5l2.7-4.7 3.2.9 2.6-1.5Z"/><circle cx="16" cy="16" r="3.6" fill="#1a2630"/></svg>',
      categoria: "Sistema", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "ARMv7", descripcion: "servicios HLE", enLauncher: true, ordenLauncher: 11, mejora: true },
    { id: "frameworks", nombre: "Galería", bundle: "demo.nucleo.frameworks", archivo: "demos/frameworks.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="6" width="24" height="20" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="11" cy="13" r="2.4"/><path d="M5 24l8-8 5 5 4-3 5 6" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: ESTADO_DEMOS,
      estadoDetalle: "Funcional bajo escenarios probados (docs/COMPATIBILIDAD.md). Lo que ejercita en la web: 3× SvcMarco + SvcEscribir («UI») + SvcSalir (web/demos/frameworks.json, verificado por TestDemoFrameworksHLE en maquina/maquina_test.go:126-144); NO ejercita controles UIKit (sin vistas ni mensajes a clases de control)",
      arquitectura: "ARMv7", descripcion: "frameworks HLE", enLauncher: true, ordenLauncher: 4, mejora: true },
    { id: "uikit", nombre: "UIKit", bundle: "demo.nucleo.uikit", archivo: "demos/uikit.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M8 12h16" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/><rect x="8" y="16" width="9" height="4" rx="2"/><path d="M8 23h10" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit.json y Ejecutar crea UIWindow, UILabel «Hola UIKit», UIButton «Pulsa» y UISlider al 25% (TestDemoUIKitB34, volcado en docs/agents/B.md:2604-2617); ruta servida HTTP 200 (1931 B en el 8772 de este worktree). El click-through en el navegador está verificado por sonda CDP sobre este worktree (8772): click en el icono + Ejecutar compone la ventana en #phone-frame (pixeles=153600, captura ~/Develop/.tmp/v4-uikit.png); el gate conjunto cdp-check del orquestador en 8766 sigue pendiente tras D17. El toque sobre el canvas en modo demo despacha al HLE (sonda CDP en 8772: tap en el centro del botón «Pulsa» → toques=1 y evento «toque UIKit touchesEnded:withEvent: en 100,101 (sin handler en la vista)»; el botón de la demo no define target/action, así que no dispara UIControl; el arrastre/inclinación sigue siendo solo de la ruta IPA). Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "ventana, etiqueta, botón y slider UIKit", enLauncher: true, ordenLauncher: 15, mejora: true },
    { id: "uikit2", nombre: "UIKit 2", bundle: "demo.nucleo.uikit2", archivo: "demos/uikit2.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M8 11h16M8 16h16M8 21h10" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/><path d="M20 19l3 3 5-6" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit2.json y Ejecutar crea UIPickerView 2×3 con selección [-1 2] y presenta UIAlertController «Aviso» con IMPs 0x7600/0x7610 (TestDemoUIKit2B37, docs/agents/B.md:2766-2771); ruta servida HTTP 200 (3050 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 2» + Ejecutar pinta picker y alerta en #phone-frame (pixeles=153600 a los 217 pasos, captura ~/Develop/.tmp/v6-uikit2.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "picker y alerta UIKit", enLauncher: true, ordenLauncher: 16, mejora: true },
    { id: "uikit3", nombre: "UIKit 3", bundle: "demo.nucleo.uikit3", archivo: "demos/uikit3.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M8 11h16M8 17h16M8 23h16" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/><path d="M20 9l3 3 5-6" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit3.json y Ejecutar crea pila de navegación [raíz, «Segundo»] con título-top «Segundo» en barra, tabla de 2 secciones con selección (1,1) y offsetY=66 en scroll ancestro (TestDemoUIKit3B38, docs/agents/B.md:2842-2847); ruta servida HTTP 200 (3944 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 3» + Ejecutar pinta navegación y tabla en #phone-frame (pixeles=153600 a los 328 pasos, captura ~/Develop/.tmp/v7-uikit3.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "navegación, tabla y scroll UIKit", enLauncher: true, ordenLauncher: 17, mejora: true },
    { id: "uikit4", nombre: "UIKit 4", bundle: "demo.nucleo.uikit4", archivo: "demos/uikit4.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><rect x="8" y="9" width="7" height="7" rx="1.5"/><rect x="17" y="9" width="7" height="7" rx="1.5"/><path d="M9 21h4M11 19v4M19 21h6" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit4.json y Ejecutar crea colección multi-sección con selección (1,1) fijada por mensaje, stepper en 42 y segmented en 2 (TestDemoUIKit4B39 + TestColeccionSelectItemPorMensajeB39, docs/agents/B.md:2890-2897); ruta servida HTTP 200 (2727 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 4» + Ejecutar pinta colección, stepper y segmented en #phone-frame (pixeles=153600 a los 211 pasos, captura ~/Develop/.tmp/v8-uikit4.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "colección, stepper y segmento UIKit", enLauncher: true, ordenLauncher: 18, mejora: true },
    { id: "uikit5", nombre: "UIKit 5", bundle: "demo.nucleo.uikit5", archivo: "demos/uikit5.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><rect x="8" y="9" width="16" height="5" rx="2.5" fill="none" stroke="currentColor" stroke-width="1.6"/><path d="M8 18h10M8 22h13" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit5.json y Ejecutar crea UITextField «Secreto» con secure=true y modelo intacto tras pintar (enmascara sin mutar), UITextView «Primera linea\\nSegunda linea» y UISwitch encendido (TestDemoUIKit5B40, docs/agents/B.md:2929-2935); ruta servida HTTP 200 (1891 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 5» + Ejecutar pinta el campo enmascarado, el texto y el switch en #phone-frame (pixeles=153600 a los 137 pasos, captura ~/Develop/.tmp/v9-uikit5.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "campo seguro, texto y switch UIKit", enLauncher: true, ordenLauncher: 19, mejora: true },
    { id: "uikit6", nombre: "UIKit 6", bundle: "demo.nucleo.uikit6", archivo: "demos/uikit6.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M4 21h24" stroke="currentColor" stroke-width="1.6"/><path d="M12 21v6M20 21v6" stroke="currentColor" stroke-width="1.6"/><circle cx="20" cy="11" r="2.5"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit6.json y Ejecutar crea UITabBar con items [Inicio Medio Fin], badge «5» en Medio y selección fijada por mensaje en Fin (TestDemoUIKit6B41, docs/agents/B.md:2966-2970); ruta servida HTTP 200 (1887 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 6» + Ejecutar pinta la tab bar con badge en #phone-frame (pixeles=153600 a los 139 pasos, captura ~/Develop/.tmp/v10-uikit6.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "barra de pestañas UIKit", enLauncher: true, ordenLauncher: 20, mejora: true },
    { id: "uikit7", nombre: "UIKit 7", bundle: "demo.nucleo.uikit7", archivo: "demos/uikit7.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M16 10v12M10 16h12M16 10l-3 3M16 10l3 3M16 22l-3-3M16 22l3-3M10 16l3-3M10 16l3 3M22 16l-3-3M22 16l-3 3" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit7.json y Ejecutar adjunta un UIPanGestureRecognizer despachando began/changed/ended con translations (0,0)/(30,20)/(20,40)/(−10,−40) leídas en el callback, y un ended suelto sin dispatch (TestDemoUIKit7B44, docs/agents/B.md:3229-3237); ruta servida HTTP 200 (1447 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 7» + Ejecutar pinta la vista objetivo del pan en #phone-frame (pixeles=153600 a los 77 pasos, captura ~/Develop/.tmp/v12-uikit7.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "gesto pan UIKit", enLauncher: true, ordenLauncher: 21, mejora: true },
    { id: "uikit8", nombre: "UIKit 8", bundle: "demo.nucleo.uikit8", archivo: "demos/uikit8.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="16" cy="14" r="3"/><path d="M16 18v5M13 21l3 3 3-3" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit8.json y Ejecutar adjunta un UITapGestureRecognizer con tap limpio reconocido (estado 3 leído en el callback) y arrastre a +35 sin dispatch (TestDemoUIKit8B46, docs/agents/B.md:3399-3404); ruta servida HTTP 200 (1421 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 8» + Ejecutar pinta la vista objetivo del tap en #phone-frame (pixeles=153600 a los 77 pasos, captura ~/Develop/.tmp/v13-uikit8.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "gesto tap UIKit", enLauncher: true, ordenLauncher: 22, mejora: true },
    { id: "uikit9", nombre: "UIKit 9", bundle: "demo.nucleo.uikit9", archivo: "demos/uikit9.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="16" cy="16" r="6" fill="none" stroke="currentColor" stroke-width="1.6"/><path d="M16 16V12M16 16l3 2" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit9.json y Ejecutar adjunta un UILongPressGestureRecognizer con began/changed/ended y estados leídos en el callback tras 120≥100 pasos, y soltado a 40 pasos sin dispatch (TestDemoUIKit9B48, docs/agents/B.md:3531-3537); ruta servida HTTP 200 (1437 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 9» + Ejecutar pinta la vista objetivo de la pulsación larga en #phone-frame (pixeles=153600 a los 77 pasos, captura ~/Develop/.tmp/v14-uikit9.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "pulsación larga UIKit", enLauncher: true, ordenLauncher: 23, mejora: true },
    { id: "uikit10", nombre: "UIKit 10", bundle: "demo.nucleo.uikit10", archivo: "demos/uikit10.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M8 16h13M17 11l5 5-5 5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit10.json y Ejecutar adjunta un UISwipeGestureRecognizer con dirección Right, swipe +35/+2 reconocido con estado 3 leído en el callback, y +18 bajo umbral sin dispatch ni marca (TestDemoUIKit10B50, docs/agents/B.md:3711-3716); ruta servida HTTP 200 (1506 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 10» + Ejecutar pinta la vista objetivo del swipe en #phone-frame (pixeles=153600 a los 82 pasos, captura ~/Develop/.tmp/v15-uikit10.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "deslizar UIKit", enLauncher: true, ordenLauncher: 24, mejora: true },
    { id: "uikit11", nombre: "UIKit 11", bundle: "demo.nucleo.uikit11", archivo: "demos/uikit11.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><rect x="8" y="14" width="16" height="5" rx="2.5" fill="none" stroke="currentColor" stroke-width="1.6"/><path d="M8 16.5h6" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit11.json y Ejecutar crea UIProgressView con progreso 0,37 fijado por la propia demo (bits 0x3EBD70A4 leídos por getter) y borde exacto del relleno en x=123 (TestDemoUIKit11B52, docs/agents/B.md:3828-3833); ruta servida HTTP 200 (1068 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 11» + Ejecutar pinta la barra de progreso en #phone-frame (pixeles=153600 a los 65 pasos, captura ~/Develop/.tmp/v16-uikit11.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "barra de progreso UIKit", enLauncher: true, ordenLauncher: 25, mejora: true },
    { id: "uikit12", nombre: "UIKit 12", bundle: "demo.nucleo.uikit12", archivo: "demos/uikit12.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="16" cy="16" r="5" fill="none" stroke="currentColor" stroke-width="2" stroke-dasharray="3 3"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit12.json y Ejecutar arranca un UIActivityIndicatorView (isAnimating=true por getter), con fase estable sin avanzar pasos y cambiante tras +10 pasos (radio superior 159→143) (TestDemoUIKit12B54, docs/agents/B.md:3928-3934); ruta servida HTTP 200 (1039 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 12» + Ejecutar pinta el indicador en #phone-frame (pixeles=153600 a los 62 pasos, captura ~/Develop/.tmp/v17-uikit12.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "indicador de actividad UIKit", enLauncher: true, ordenLauncher: 26, mejora: true },
    { id: "uikit13", nombre: "UIKit 13", bundle: "demo.nucleo.uikit13", archivo: "demos/uikit13.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M16 5v22M4 16h24" stroke="currentColor" stroke-width="1.6"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit13.json y Ejecutar adjunta cuatro recognizers (pan/tap/long-press/swipe) en vistas disjuntas despachando solo al suyo con la secuencia de marcas exacta [PAN PAN PAN TAP LP LP SWIPE] y control negativo cruzado (TestDemoUIKit13B55, docs/agents/B.md:3967-3994); ruta servida HTTP 200 (3154 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 13» + Ejecutar pinta las cuatro vistas en #phone-frame (pixeles=153600 a los 219 pasos, captura ~/Develop/.tmp/v18-uikit13.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "cuatro gestos UIKit", enLauncher: true, ordenLauncher: 27, mejora: true },
    { id: "uikit14", nombre: "UIKit 14", bundle: "demo.nucleo.uikit14", archivo: "demos/uikit14.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><rect x="8" y="13" width="16" height="6" rx="3" fill="none" stroke="currentColor" stroke-width="1.6"/><circle cx="20" cy="16" r="1.4"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit14.json y Ejecutar crea UISearchBar con placeholder «Buscar» y texto «Hola» fijados por la demo, delegate vivo sin disparar al cargar, edición que despacha una vez con «Hola!» leído dentro del IMP y setText: programático sin dispatch (TestDemoUIKit14B57, docs/agents/B.md:4139-4145); ruta servida HTTP 200 (1552 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 14» + Ejecutar pinta la search bar en #phone-frame (pixeles=153600 a los 81 pasos, captura ~/Develop/.tmp/v19-uikit14.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "barra de búsqueda UIKit", enLauncher: true, ordenLauncher: 28, mejora: true },
    { id: "uikit15", nombre: "UIKit 15", bundle: "demo.nucleo.uikit15", archivo: "demos/uikit15.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="12" cy="16" r="2"/><circle cx="20" cy="16" r="2"/><path d="M14 16h4" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit15.json y Ejecutar adjunta un UIPinchGestureRecognizer con began (scale=1 leído en callback), changed (scale exacto 1,5) y ended liberando ambos dedos, y un solo dedo sin dispatch (TestDemoUIKit15B59, docs/agents/B.md:4267-4273); ruta servida HTTP 200 (1441 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 15» + Ejecutar pinta la vista objetivo del pinch en #phone-frame (pixeles=153600 a los 77 pasos, captura ~/Develop/.tmp/v20-uikit15.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "pellizco UIKit", enLauncher: true, ordenLauncher: 29, mejora: true },
    { id: "uikit16", nombre: "UIKit 16", bundle: "demo.nucleo.uikit16", archivo: "demos/uikit16.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M21 11a5 5 0 1 0 1 5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/><path d="M22.5 7.5L22 11.5L18.5 10" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit16.json y Ejecutar adjunta un UIRotationGestureRecognizer con began rotation=0 y changed +π/2 leídos en callback, ended liberando ambos dedos, y un solo dedo sin dispatch (TestDemoUIKit16B61, docs/agents/B.md:4421-4427); ruta servida HTTP 200 (1444 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 16» + Ejecutar pinta la vista objetivo de la rotación en #phone-frame (pixeles=153600 a los 77 pasos, captura ~/Develop/.tmp/v21-uikit16.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "rotación UIKit", enLauncher: true, ordenLauncher: 30, mejora: true },
    { id: "uikit17", nombre: "UIKit 17", bundle: "demo.nucleo.uikit17", archivo: "demos/uikit17.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M7 5v22" stroke="currentColor" stroke-width="3"/><path d="M13 16h8M18 12l4 4-4 4" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit17.json y Ejecutar adjunta un UIScreenEdgePanGestureRecognizer (edges=Left) con began dentro de banda y translation (40,20) leída en callback, y began fuera de banda sin captura ni dispatch (TestDemoUIKit17B63, docs/agents/B.md:4578-4584); ruta servida HTTP 200 (1521 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 17» + Ejecutar pinta la vista objetivo del borde en #phone-frame (pixeles=153600 a los 82 pasos, captura ~/Develop/.tmp/v22-uikit17.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "deslizar desde el borde UIKit", enLauncher: true, ordenLauncher: 31, mejora: true },
    { id: "uikit18", nombre: "UIKit 18", bundle: "demo.nucleo.uikit18", archivo: "demos/uikit18.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="16" cy="14" r="3" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M16 17v4M13 19l3 3 3-3" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit18.json y Ejecutar adjunta un UIPressGestureRecognizer con began/changed/ended (estados 1/2/3 leídos dentro del IMP), y moved +20 que cancela sin ended ni marca nueva (TestDemoUIKit18B65, docs/agents/B.md:4734-4740); ruta servida HTTP 200 (1441 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 18» + Ejecutar pinta la vista objetivo de la presión en #phone-frame (pixeles=153600 a los 77 pasos, captura ~/Develop/.tmp/v23-uikit18.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "presión UIKit", enLauncher: true, ordenLauncher: 32, mejora: true },
    { id: "uikit19", nombre: "UIKit 19", bundle: "demo.nucleo.uikit19", archivo: "demos/uikit19.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="11" cy="16" r="1.8"/><circle cx="16" cy="16" r="2.4"/><circle cx="21" cy="16" r="1.8"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit19.json y Ejecutar crea UIPageControl suscrito a valueChanged antes de fijar 5 páginas/página 2 sin disparar al cargar, taps por mitades con currentPage 3/2 leída dentro del IMP, extremo sin envolver y ended fuera en X sin mutación ni dispatch (TestDemoUIKit19B67, docs/agents/B.md:4889-4896); ruta servida HTTP 200 (1587 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 19» + Ejecutar pinta el page control en #phone-frame (pixeles=153600 a los 86 pasos, captura ~/Develop/.tmp/v24-uikit19.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "control de páginas UIKit", enLauncher: true, ordenLauncher: 33, mejora: true },
    { id: "uikit20", nombre: "UIKit 20", bundle: "demo.nucleo.uikit20", archivo: "demos/uikit20.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M4 16h24M12 16v11M20 16v11" stroke="currentColor" stroke-width="1.6"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit20.json y Ejecutar crea UIToolbar con cuatro UIBarButtonItem fijados por setItems: desde la demo, taps en segmentos 0 y 2 con títulos «Uno»/«Tres» leídos dentro del IMP, segmento sin acción y fuera del rect sin dispatch (TestDemoUIKit20B69, docs/agents/B.md:5057-5064); ruta servida HTTP 200 (2290 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 20» + Ejecutar pinta la toolbar en #phone-frame (pixeles=153600 a los 132 pasos, captura ~/Develop/.tmp/v25-uikit20.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "barra de herramientas UIKit", enLauncher: true, ordenLauncher: 34, mejora: true },
    { id: "uikit21", nombre: "UIKit 21", bundle: "demo.nucleo.uikit21", archivo: "demos/uikit21.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M11 21l10-10M21 11L11 21" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/><circle cx="16" cy="16" r="6" fill="none" stroke="currentColor" stroke-width="1.6" stroke-dasharray="3 3"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit21.json y Ejecutar crea un UIPanGestureRecognizer deshabilitado con setEnabled:0 desde la demo sin captura ni dispatch, rehabilitado por dispatch con translation (0,0)→(40,20) leída dentro del IMP (TestDemoUIKit21B71, docs/agents/B.md:5216-5221); ruta servida HTTP 200 (1513 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 21» + Ejecutar pinta la vista objetivo del pan en #phone-frame (pixeles=153600 a los 82 pasos, captura ~/Develop/.tmp/v26-uikit21.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "pan deshabilitado UIKit", enLauncher: true, ordenLauncher: 35, mejora: true },
    { id: "uikit22", nombre: "UIKit 22", bundle: "demo.nucleo.uikit22", archivo: "demos/uikit22.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="14" cy="16" r="5" fill="none" stroke="currentColor" stroke-width="1.6"/><path d="M12 16l2 2 4-4" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit22.json y Ejecutar adjunta un UIPanGestureRecognizer cuyo IMP lee [recognizer view] durante el callback y marca solo si coincide con la vista guardada por la demo, el recognizer sin adjuntar devuelve view=0 sin dispatch, y el mismatch dentro del IMP (view ajeno) no marca (TestDemoUIKit22B73 + TestDemoUIKit22MismatchB73, docs/agents/B.md:5317-5322 y 5353-5357); ruta servida HTTP 200 (1609 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 22» + Ejecutar pinta la vista objetivo en #phone-frame (pixeles=153600 a los 93 pasos, captura ~/Develop/.tmp/v27-uikit22.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "vista del recognizer UIKit", enLauncher: true, ordenLauncher: 36, mejora: true },
    { id: "uikit23", nombre: "UIKit 23", bundle: "demo.nucleo.uikit23", archivo: "demos/uikit23.json",
      tipo: "demo", iconoClase: "galeria",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="4" y="5" width="24" height="22" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M21 11a5 5 0 1 0 1 5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/><path d="M22.5 7.5L22 11.5L18.5 10" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: "verificada",
      estadoDetalle: "Verificada en el motor Go: el loader carga demos/uikit23.json y Ejecutar crea un UIRefreshControl con título «Actualizando» creado por la demo con stringWithUTF8String: y fijado con setAttributedTitle:, beginRefreshing desde la demo con isRefreshing=true por getter y ciclo end→false/begin→true por dispatch con el título invariante (TestDemoUIKit23B75, docs/agents/B.md:5455-5459); ruta servida HTTP 200 (1282 B). El click-through está verificado por sonda CDP sobre este worktree (8772): click en el icono «UIKit 23» + Ejecutar pinta el refresh control en #phone-frame (pixeles=153600 a los 75 pasos, captura ~/Develop/.tmp/v28-uikit23.png); el gate conjunto en 8766 lo ejecuta el orquestador al integrar. Sin dock: el dock conserva sus 4 demos verificadas (HUD/Bloc/Tono/Terminal).",
      arquitectura: "ARMv7", descripcion: "actualización UIKit", enLauncher: true, ordenLauncher: 37, mejora: true },
    { id: "dyld", nombre: "Dyld", bundle: "demo.nucleo.dyld", archivo: "bin/demo_dyld.bin", binario: true,
      tipo: "demo", iconoClase: "terminal",
      iconoSvg: '<svg viewBox="0 0 32 32"><path d="M13 19l6-6M11 15l-3 3a4 4 0 0 0 6 6l3-3M21 17l3-3a4 4 0 0 0-6-6l-3 3" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>',
      categoria: "Sistema", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "ARMv7 · Mach-O", descripcion: "binario Mach-O propio", mejora: true },
    { id: "dyld-ipa", nombre: "Launcher", bundle: "demo.nucleo.dyld.ipa", archivo: "bin/demo_dyld.ipa", binario: true,
      tipo: "demo", iconoClase: "marble",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="6" y="6" width="20" height="20" rx="4" fill="none" stroke="currentColor" stroke-width="2"/><path d="M6 13l10-4 10 4M16 9v17" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg>',
      categoria: "Sistema", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "IPA propio · ARMv7", descripcion: "IPA propio con dyld", mejora: true },
    { id: "aarch64", nombre: "AArch64", bundle: "demo.nucleo.aarch64", archivo: "demos/a64.json",
      tipo: "demo", iconoClase: "ajustes",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="10" y="10" width="12" height="12" rx="2" fill="none" stroke="currentColor" stroke-width="2"/><path d="M13 10V5M19 10V5M13 27v-5M19 27v-5M10 13H5M10 19H5M27 13h-5M27 19h-5" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
      categoria: "CPU", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "AArch64", descripcion: "MOVZ/STR/SVC", mejora: true },
    { id: "a64b", nombre: "A64-Ops", bundle: "demo.nucleo.aarch64.ops", archivo: "demos/a64b.json",
      tipo: "demo", iconoClase: "ajustes",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="9" y="9" width="14" height="14" rx="2" fill="none" stroke="currentColor" stroke-width="2"/><path d="M12 16h8M16 12v8" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
      categoria: "CPU", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "AArch64", descripcion: "ADDS/LSL/ASR" },
    { id: "a64c", nombre: "A64-Pares", bundle: "demo.nucleo.aarch64.pares", archivo: "demos/a64c.json",
      tipo: "demo", iconoClase: "ajustes",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="7" y="9" width="8" height="14" rx="2" fill="none" stroke="currentColor" stroke-width="2"/><rect x="17" y="9" width="8" height="14" rx="2" fill="none" stroke="currentColor" stroke-width="2"/><path d="M15 16h2" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>',
      categoria: "CPU", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "AArch64", descripcion: "STP/LDP/ADR" },
    { id: "jit", nombre: "JIT", bundle: "demo.nucleo.jit", archivo: "demos/jit.json",
      tipo: "demo", iconoClase: "senal",
      iconoSvg: '<svg viewBox="0 0 32 32"><path d="M18 4L7 18h6l-1 10L23 14h-6Z" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/></svg>',
      categoria: "CPU", estado: ESTADO_DEMOS,
      estadoDetalle: "Funcional bajo escenarios probados (docs/COMPATIBILIDAD.md). En la web esta demo se ejecuta por el intérprete vía NucleoDemos.cargar; el recompilador NO está enchufado a la ejecución normal: existe solo como instrumento (motor.recompilar ejercitado por engine-check; docs/agents/A.md: «sin enchufar»)",
      arquitectura: "ARMv7 (demo del recompilador)", descripcion: "recompilación WASM", mejora: true },
    { id: "thumb-pila", nombre: "Pila", bundle: "demo.nucleo.thumb.pila", archivo: "demos/thumb-pila.json",
      tipo: "demo", iconoClase: "bloc",
      iconoSvg: '<svg viewBox="0 0 32 32"><path d="M6 5h20M6 11h20M6 17h14M6 23h10" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/><path d="M22 20v8M19 25l3 3 3-3" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      categoria: "CPU", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "ARMv7 · Thumb", descripcion: "PUSH/POP Thumb16" },
    { id: "a64d", nombre: "A64-Bytes", bundle: "demo.nucleo.aarch64.bytes", archivo: "demos/a64d.json",
      tipo: "demo", iconoClase: "ajustes",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="6" y="6" width="9" height="9" rx="2" fill="none" stroke="currentColor" stroke-width="2"/><rect x="17" y="17" width="9" height="9" rx="2" fill="none" stroke="currentColor" stroke-width="2"/><path d="M15 10h7v7" fill="none" stroke="currentColor" stroke-width="1.6"/></svg>',
      categoria: "CPU", estado: ESTADO_DEMOS, estadoDetalle: DETALLE_DEMOS,
      arquitectura: "AArch64", descripcion: "LDRB/STRH/BLR" },
    { id: "marble-3d", nombre: "Marble 3D", bundle: "ipa.marble3", archivo: "ipa-ref/manic2free.ipa",
      tipo: "ipa-ref", iconoClase: "marble",
      iconoSvg: '<svg viewBox="0 0 32 32"><circle cx="16" cy="16" r="10" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="12" cy="12" r="3" fill="currentColor" opacity=".8"/><path d="M8 22c4 3 12 3 16 0" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>',
      categoria: "Referencia IPA", estado: "parcial",
      estadoDetalle: "Cargable · Inicializa · Renderiza · Interactiva (manic2free.ipa, docs/COMPATIBILIDAD.md); la meta del nivel no se alcanzó por control cerrado (D7/COMPATIBILIDAD.md)",
      arquitectura: "IPA · ARMv7 (fat armv6+armv7; slice armv7)",
      descripcion: "IPA de referencia local, fuera de git", enLauncher: true, ordenLauncher: 13,
      ariaLauncher: "Abrir el IPA de referencia en el emulador",
      lanzador: "arranqueAutomatico → window.NucleoLanzarIPA (motor.cargarIPA)" },
    { id: "marble-ipad", nombre: "Marble iPad", bundle: "ipa.marble3.ipad", archivo: "ipa-ref/mm3freeipad.ipa",
      tipo: "ipa-ref", iconoClase: "marble-ipad",
      iconoSvg: '<svg viewBox="0 0 32 32"><rect x="5" y="3" width="22" height="26" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M9 9h14M9 24h14" fill="none" stroke="currentColor" stroke-width="1.4"/><circle cx="16" cy="17" r="5" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="14" cy="15" r="1.6" fill="currentColor"/></svg>',
      categoria: "Referencia IPA", estado: "parcial",
      estadoDetalle: "Parcialmente funcional: renderiza, interactiva por diagnóstico; transición natural hub→level1 sin demostrar (docs/COMPATIBILIDAD.md)",
      arquitectura: "IPA iPad · ARMv7",
      descripcion: "IPA iPad de referencia local, fuera de git", enLauncher: true, ordenLauncher: 14,
      ariaLauncher: "Abrir el IPA iPad en el emulador",
      lanzador: "window.NucleoLanzarIPA('mm3freeipad.ipa') (motor.cargarIPA)" }
  ]);

  function porId(id) {
    for (var i = 0; i < DEMOS.length; i++) {
      if (DEMOS[i].id === id) return DEMOS[i];
    }
    return DEMOS[0];
  }

  function cargar(id) {
    var demo = porId(id);
    if (demo.tipo === "ipa-ref") {
      /* Los IPA de referencia no son JSON/binario de demo: los
         lanza arranque.js con motor.cargarIPA. Se dice claro
         en vez de fingir una carga por esta vía. */
      return Promise.reject(new Error(demo.nombre + " es un IPA de referencia (tipo ipa-ref): se lanza desde el icono del launcher vía " + (demo.lanzador || "NucleoLanzarIPA") + ", no vía NucleoDemos.cargar"));
    }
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
