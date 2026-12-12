package maquina

import (
	"os"
	"sort"
)

// EstadoHLE contiene el estado de los proveedores de framework. Es observable
// en la instantánea y se usa para dar semántica real a las llamadas, no sólo
// para contarlas.
type EstadoHLE struct {
	GLPunteros            map[string]uint32 // nombre del array -> dirección
	GLTamano              map[string]uint32
	VBOActual             uint32               // buffer GL_ARRAY_BUFFER enlazado (por id)
	VBOIndice             uint32               // buffer GL_ELEMENT_ARRAY_BUFFER enlazado
	SiguienteBuffer       uint32               // último id repartido por glGenBuffers
	PrimerBufferObjeto    uint32               // primer id de VBO de objeto (iPad: dos por objeto)
	SiguienteTextura      uint32               // último id repartido por glGenTextures
	FuentePixeles         uint32               // dirección del atlas TGA decodificado
	FuenteTamanoVBO       uint32               // bytes del VBO de glifos (glifos×64)
	FuenteVBO             uint32               // id del VBO de glifos
	FuenteTextura         uint32               // id de la textura subida desde el atlas
	DepthTest             bool                 // GL_DEPTH_TEST (activo por defecto en GL)
	CullActivo            bool                 // GL_CULL_FACE
	// Pasos (B53): espejo del reloj de pasos del modelo
	// (Maquina.Pasos), sincronizado en Paso() para que el pintor —
	// que trabaja solo sobre el contrato del EstadoHLE — derive la
	// fase del indicador sin camino paralelo.
	Pasos uint64
	CaraFrontal           uint32               // 0x900=CCW, 0x901=CW
	CullModo              uint32               // 0x404=FRONT, 0x405=BACK, 0x408=FRONT_AND_BACK
	BlendActivo           bool                 // GL_BLEND
	BlendSrc              uint32               // glBlendFunc: factor fuente (GL_ONE por defecto)
	BlendDst              uint32               // glBlendFunc: factor destino (GL_ZERO por defecto)
	FiltroMin             uint32               // glTexParameteri GL_TEXTURE_MIN_FILTER (GL_NEAREST_MIPMAP_LINEAR por defecto)
	FiltroMag             uint32               // glTexParameteri GL_TEXTURE_MAG_FILTER (GL_LINEAR por defecto)
	TextoBaseX            float32              // base del string actual
	TextoActual           string               // última cadena formateada para FontPrint
	HUDTextos             map[string][]float32 // texto del HUD 2D -> [base, x, u, v, r, g, b, a] (diagnóstico de la UI)
	hudVistos             map[string]bool      // textos ya volcados por IOS_DUMP_HUD
	CamaraMatriz          [16]float32          // última matriz de cámara válida
	CamaraX               float32
	CamaraY               float32
	CamaraZ               float32
	CamaraValida          bool
	VBODatos              map[uint32][]byte // id de buffer -> datos subidos con glBufferData
	Matriz                [16]float32       // model-view (column-major)
	Proyeccion            [16]float32       // matriz de proyección
	ProyeccionCuadro      [16]float32       // proyección vigente al abrir el último cuadro
	MatrizCuadro          [16]float32       // model-view vigente al abrir el último cuadro
	CuadroValido          bool
	cuadroDibujado        bool           // ya se capturó la cámara del cuadro
	PilaMatriz            [][16]float32  // glPushMatrix/glPopMatrix (model-view)
	PilaProyeccion        [][16]float32  // pila propia de GL_PROJECTION
	ModoMatriz            uint32         // 0x1700 modelview, 0x1701 projection
	Ancho                 int            // ancho del viewport y del framebuffer
	Alto                  int            // alto del viewport y del framebuffer
	AnchoDispositivo      uint32         // perfil de pantalla: ancho
	AltoDispositivo       uint32         // perfil de pantalla: alto
	ViewportX             int            // x entregado por glViewport
	ViewportY             int            // y entregado por glViewport
	Framebuffer           []byte         // RGBA, filas desde arriba
	Profundidad           []float32      // z de recorte por píxel (menor = más cerca)
	CuadroLlamadas        int            // llamadas de dibujo del cuadro en curso
	CuadroTriangulos      int            // triángulos emitidos en el cuadro en curso
	FragmentosZRechazados int            // fragmentos descartados por el test de profundidad
	ObjetoActual          uint32         // SIO2object cuyo render está en curso (0 = ninguno)
	TriangulosObjeto      map[uint32]int // triángulos acumulados por objeto
	CuadroSaltados        int
	Dibujos2D             int
	Texturas2D            map[uint32]int    // llamadas de dibujo con proyección 2D               // dibujos descartados por no tener datos
	MaximoVertices        uint32            // mayor count visto en glDrawArrays
	MaximoElementos       uint32            // mayor count visto en glDrawElements
	TriangulosFrame       []float32         // última malla completa: x0,y0,x1,y1,x2,y2,índice por triángulo
	triangulosStaging     []float32         // malla del cuadro en curso
	ColorLimpio           [4]uint8          // glClearColor
	ColorActual           [4]uint8          // glColor4f
	Texturas              map[uint32][]byte // textura -> bytes RGBA
	TexturaAncho          map[uint32]uint32
	TexturaAlto           map[uint32]uint32
	TexturaActiva         uint32 // id enlazado con glBindTexture
	UsaTextura            bool   // glEnable(GL_TEXTURE_2D) activo
	VertexPtr             uint32 // glVertexPointer: puntero u offset al array
	VertexBuffer          uint32 // VBO enlazado al declarar los vértices
	TexCoordBuffer        uint32 // VBO enlazado al declarar las UV
	VertexStride          uint32 // bytes entre vértices
	VertexSize            uint32 // componentes por vértice (2 o 3)
	TexCoordPtr           uint32 // glTexCoordPointer: puntero al array
	TexCoordSize          uint32 // componentes (2)
	TexCoordTipo          uint32 // GL_FLOAT, GL_SHORT...
	TexCoordStride        uint32 // bytes entre vértices
	Texturizados          int    // triángulos dibujados con textura
	PlanosDibujados       int    // triángulos dibujados con color plano
	TramaHash             uint64 // huella del framebuffer, observable en la UI
	Pixeles               int    // píxeles distintos del color de limpieza
	tramaSucia            bool   // el framebuffer cambió desde el último cálculo de métricas
	hashLimpioValida      bool
	hashLimpioColor       [4]uint8
	hashLimpioTamano      int
	hashLimpioValor       uint64
	UltimosPixeles        int      // último cuadro presentado con dibujo
	pixelesColor          [4]uint8 // color de limpieza con que se contaron los píxeles
	UltimoTramaHash       uint64
	UltimoFramebuffer     []byte                       // copia del último cuadro dibujado
	tramaPendiente        bool                         // hay un cuadro terminado sin métricas
	FramebufferPendiente  []byte                       // copia del cuadro pendiente de medir
	colorPendiente        [4]uint8                     // color de limpieza al copiarlo
	Objetos               []uint32                     // objetos Objective-C creados por mensajes
	Clases                map[uint32]string            // dirección de clase -> nombre
	Metodos               map[string]map[string]uint32 // clase -> selector -> IMP
	Instancias            map[uint32]string            // dirección de instancia -> clase
	SiguienteObj          uint32                       // siguiente dirección del dominio Objective-C
	Selectores            map[string]int
	Defaults              map[string]uint32 // NSUserDefaults: valores enteros por clave
	// Registros B18: objetos UIImage decodificados y NSData copiados
	// de memoria emulada (dirección de objeto -> contenido).
	Imagenes map[uint32]*Imagen2D
	DatosND  map[uint32][]byte
	// ItemsNav (B19): UINavigationItem por objeto (título y botones
	// laterales como botones UIButton del sistema existente).
	ItemsNav map[uint32]*ItemNav
	// NavPilas (B24): UINavigationController básico por objeto nav ->
	// pila de VCs (raíz primero, top el último). Cada VC se modela
	// como en B23: el objeto hace las veces de raíz de su vista en
	// VistaUI (Rect = rect de su vista, Subvistas = su contenido,
	// incluida su UINavigationBar de B19 si la cuelga de ella).
	NavPilas map[uint32][]uint32
	// TabCtrls (B85): UITabBarController mínimo por objeto
	// controller (la lista de VCs vive en el controller, no en la
	// vista); su tab bar propia se crea perezosa al fijar VCs.
	TabCtrls map[uint32]*TabCtrl
	// ItemsTab (B20): UITabBarItem por objeto.
	ItemsTab map[uint32]*ItemTab
	// ItemsBarra (B68): UIBarButtonItem por objeto.
	ItemsBarra map[uint32]*ItemBarra
	// IndexPaths (B21): NSIndexPath por objeto (sección siempre 0 en
	// las entregas de una sola sección; `row` e `item` leen la misma
	// fila, B25-condiciones).
	IndexPaths map[uint32]IndexPathMeta
	// Arrays (B20): NSArray modelado como lista de objetos (sólo lo
	// que setItems: necesita leer).
	Arrays map[uint32][]uint32
	// Sandbox virtual por app (B2): raíz que pone el HOST (nunca la app) y
	// bundle id de la app cargada. Vacío = sólo memoria (build web).
	// Layout y reglas de aislamiento en maquina/sandbox.go.
	SandboxRaiz string
	AppID       string
	// ErrorSandbox: último error de E/S del sandbox registrado y visible
	// para el host (B3: ningún fallo de persistencia se traga en silencio).
	ErrorSandbox string
	// enlazarRespaldo inyecta el enlazado del respaldo de corruptos en
	// tests (nil = os.Link). Sólo lo tocan los tests del sandbox.
	enlazarRespaldo func(origen, destino string) error
	// PantallaUIScreen: instancia singleton de UIScreen (0 = aún no creada).
	PantallaUIScreen uint32
	// OrientacionPantalla: "portrait" (defecto) o "landscape" (B3).
	OrientacionPantalla string
	// EscalaPantalla: píxeles por punto del perfil (B9); 0 = sin declarar
	// (efectiva 1). AnchoDispositivo/AltoDispositivo son PÍXELES (gl.go);
	// los bounds de UIScreen son PUNTOS (píxeles/escala).
	EscalaPantalla float32
	// defaultsSandboxCargado: el fichero de preferencias ya se fusionó.
	// defaultsEnDisco: subconjunto persistido (cargado + escrito en sesión).
	defaultsSandboxCargado bool
	defaultsEnDisco        map[string]uint32
	UIActiva              bool
	Delegate              string
	DelegadoAcel          uint32   // objeto registrado con setDelegate: del acelerómetro
	ClaseAcel             string   // clase de ese delegado
	Delegado              uint32   // instancia real creada con alloc/init
	Ciclo                 []string // selectores del ciclo de vida presentes en el delegate
	IndiceCiclo           int
	EventosBucle          int
	EventosAcel           int    // callbacks de acelerómetro entregados
	eventoAcel            bool   // el evento en curso es el acelerómetro
	TorquesGyro           int    // pares aplicados por el giroscopio emulado
	Vista                 string // clase con drawView/layoutSubviews (la vista OpenGL)
	VistaObjeto           uint32 // instancia real de la vista
	VistaInicializada     bool   // initWithCoder real ya ejecutado
	Sio2Listo             bool   // sio2Init terminó
	Sio2Pendiente         bool   // sio2Init en curso
	TemplateInitHecho     bool   // template_init real ya ejecutado (fija level0 y música)
	FrameAncho            uint32 // CGRect.size.width publicado por UIKit
	FrameAlto             uint32 // CGRect.size.height publicado por UIKit
	Cuadros               int    // cuadros entregados por el bucle de renderizado
	Temporizador          string // selector programado por scheduledTimerWithTimeInterval
	Intervalo             uint32 // bits del float de intervalo (AAPCS R2)
	Repeticion            bool   // argumento repeats
	// Temporizadores NSTimer programados por la app (menu_handler, disable_idle…).
	Temporizadores []TemporizadorApp
	// Botones UIKit modelados: instancia -> rectángulo, visibilidad, título y
	// target/action con los que se despacha un toque como hace UIControl.
	Botones map[uint32]*BotonUI
	// Vistas UIKit modeladas (UIWindow/UIView/UILabel y subclases propias):
	// instancia -> clase, rectángulo, texto si es UILabel y jerarquía. Es la
	// evidencia observable de que la app montó su interfaz con vistas reales
	// del HLE, no con un decorado del host.
	Vistas map[uint32]*VistaUI
	// Ventana clave (`makeKeyAndVisible:`) y si se hizo visible.
	Ventana        uint32
	VentanaVisible bool
	// Backend de sesión (C9, diseño C7): nil = sin selección (manda la
	// fábrica global y, en su defecto, el software). Solo lo fija
	// UsarBackendEnSesion (gl_backend.go); ver precedencia allí.
	backendSesion BackendGL
	// UIAlertView modelada: delegado y títulos de sus botones (cancelar
	// primero) para poder entregar alertView:clickedButtonAtIndex:.
	Alerta *AlertaUI
	// PanRecogs (B42): UIPanGestureRecognizer por objeto (adjunción,
	// estado, origen y snapshot de translation del último dispatch).
	PanRecogs map[uint32]*PanRecogUI
	// AlertaCtrl (B36): UNA UIAlertController declarada por setters
	// propios (sin fingir UIAlertAction ni handlers por bloque de
	// UIKit). Su VistaUI (misma identidad) aporta el tamaño de caja.
	AlertaCtrl *AlertaCtrlUI
	// ModalPila (B23): pila de presentaciones modales vivas, de la
	// primera a la última (la última pinta encima y tapa a las demás
	// en su rect). El objeto presentado hace las veces de raíz de su
	// vista en VistaUI (Rect = rect de su vista, Subvistas = su
	// contenido): no hay objeto VC separado con `view` asociado en
	// este modelo (simplificación declarada en dyld.go).
	ModalPila []ModalPres
	// Tags de los objetos UIKit modelados (UIControl/UIAlertView leen tag
	// para decidir qué acción ejecutar).
	Tags     map[uint32]uint32
	Llamadas map[string]int
	Archivos map[uint32]*archivoHLE // FILE* simulados sobre recursos del bundle

	// Deduplicación de triángulos dentro de un cuadro. La generación cambia
	// cuando cambia el color de dibujo, de modo que sólo se omite una copia
	// exacta si todas las escrituras intermedias fueron del mismo color.
	triVistas map[claveTriangulo]uint32
	triGen    uint32

	// Scratch de glDrawElements: se reutiliza entre llamadas para no asignar
	// cuatro slices por dibujo.
	vertsCuadro [][2]float32
	uvsCuadro   [][2]float32
	zsCuadro    []float32
	wsCuadro    []float32

	// Caché de spans entre cuadros: la geometría y el color fijan la cobertura,
	// así que la segunda y siguientes apariciones escriben sin recalcular
	// barycéntricas. Presupuesto acotado para no crecer sin límite en WASM.
	triSpans        map[claveTriangulo][]uint32
	spanPresupuesto int
}

type claveTriangulo struct {
	x0, y0, x1, y1, x2, y2 int
	color                  uint32
}

// TemporizadorApp es un NSTimer programado por la app: target, selector,
// intervalo en segundos y si repite. Siguiente es el paso en que vence.
type TemporizadorApp struct {
	Objeto     uint32
	Selector   string
	Intervalo  float64
	Repeticion bool
	Siguiente  uint64
}

// anchoSlotNav es el ancho del hueco lateral de una barra de
// navegación en este modelo (B19), declarado en el código.
const anchoSlotNav = 60

// ItemNav es un UINavigationItem modelado (B19): título y botones
// laterales. Los laterales son botones UIButton del sistema existente
// (mismo registro target/action que B2/B15), no un sistema paralelo.
type ItemNav struct {
	Titulo    string
	TituloPtr uint32
	Izquierda uint32 // objeto botón izquierdo (0 = ninguno)
	Derecha   uint32 // objeto botón derecho (0 = ninguno)
}

// obtenerItemNav devuelve (creándolo si falta) el item de un objeto.
func (e *EstadoHLE) obtenerItemNav(objeto uint32) *ItemNav {
	if e.ItemsNav == nil {
		e.ItemsNav = make(map[uint32]*ItemNav)
	}
	if it, ok := e.ItemsNav[objeto]; ok {
		return it
	}
	it := &ItemNav{}
	e.ItemsNav[objeto] = it
	if _, ok := e.Instancias[objeto]; !ok {
		e.Instancias[objeto] = "UINavigationItem"
	}
	return it
}

// topDeNav (B24) devuelve el VC del top de la pila de un
// UINavigationController (0 si no hay pila o está vacía).
func (e *EstadoHLE) topDeNav(nav uint32) uint32 {
	pila := e.NavPilas[nav]
	if len(pila) == 0 {
		return 0
	}
	return pila[len(pila)-1]
}

// IndexPathMeta es un NSIndexPath modelado (B21): sección y fila.
type IndexPathMeta struct {
	Seccion int
	Fila    int
}

// obtenerIndexPath devuelve (creándolo si falta) el NSIndexPath
// (seccion, fila); el mismo par devuelve siempre el mismo objeto.
func (e *EstadoHLE) obtenerIndexPath(seccion, fila int) uint32 {
	if e.IndexPaths == nil {
		e.IndexPaths = make(map[uint32]IndexPathMeta)
	}
	for obj, meta := range e.IndexPaths {
		if meta.Seccion == seccion && meta.Fila == fila {
			return obj
		}
	}
	objeto := e.SiguienteObj
	e.SiguienteObj += 0x10
	e.IndexPaths[objeto] = IndexPathMeta{Seccion: seccion, Fila: fila}
	e.Instancias[objeto] = "NSIndexPath"
	return objeto
}

// altoFilaTabla es la altura de fila en puntos de esta entrega de una
// sola sección (constante declarada, B21): el alto por defecto de UIKit.
const altoFilaTabla = 44

// altoCabeceraTabla es la altura de la cabecera de sección en puntos
// (constante declarada, B22), sólo en modo multi-sección.
const altoCabeceraTabla = 28

// Celda de UICollectionView mínima (B25): 80×80 pt con interlineado 0
// (sin huecos entre celdas, declarado); las columnas se derivan del
// ancho del rect (ancho/80, entero): con ancho <80 no hay columnas y
// ninguna celda es visible ni seleccionable.
const anchoCeldaColeccion = 80
const altoCeldaColeccion = 80

// columnasColeccion deriva el nº de columnas de la rejilla desde el
// ancho en puntos del rect de la colección (B25).
func columnasColeccion(ancho float32) int {
	if ancho < anchoCeldaColeccion {
		return 0
	}
	return int(ancho / anchoCeldaColeccion)
}

// anchoSegmento (B33): ancho en puntos de cada segmento — entero
// (anchoDelRect/n truncado); la franja derecha restante
// (ancho − n·entero) no pertenece a ningún segmento, ni al pintar
// ni al tocar (declarado, espejo del hit-test).
func anchoSegmento(v *VistaUI) float32 {
	n := len(v.SegmentoTitulos)
	if n == 0 || v.Rect[2] <= 0 {
		return 0
	}
	return float32(int(v.Rect[2]) / n)
}

// altoFilaPicker es la altura de fila del picker en puntos
// (constante declarada, B35).
const altoFilaPicker = 36

// umbralPullRefresh es el desplazamiento vertical hacia abajo
// (del dedo, dy>umbral) desde el tope (offsetY inicial 0) que
// dispara el pull-to-refresh (B115; constante declarada).
const umbralPullRefresh = 60

// anchoComponentePicker (B35): ancho en puntos de cada componente —
// entero (anchoDelRect/n truncado); la franja derecha restante no es
// de ningún componente, ni al pintar ni al tocar (espejo B33).
func anchoComponentePicker(rectAncho float32, n int) float32 {
	if n <= 0 || rectAncho <= 0 {
		return 0
	}
	return float32(int(rectAncho) / n)
}

// filasSeccionColeccion es el nº de filas de rejilla que ocupa una
// sección de n celdas (B26): la siguiente sección empieza en la fila
// siguiente a esas, aunque la última fila quede a medias.
func filasSeccionColeccion(n, cols int) int {
	if cols <= 0 || n <= 0 {
		return 0
	}
	return (n + cols - 1) / cols
}

// SeccionTabla es una sección de la tabla mínima (B22): título de
// cabecera ya resuelto ("" si no se declaró) y filas ya resueltas.
type SeccionTabla struct {
	Titulo string
	Filas  []string
}

// ItemTab es un UITabBarItem modelado (B20): título, badge e imagen
// (sólo registrada; el pintado de la barra no dibuja imagen de item).
type ItemTab struct {
	Titulo       string
	TituloPtr    uint32
	Badge        string
	BadgePtr     uint32
	ImagenObj    uint32
	Tag          int32
	Seleccionado bool
}

// ItemBarra es un UIBarButtonItem modelado (B68): título y acción.
// Superficie mínima DECLARADA: el target es el propio item (la
// acción se despacha al item con su IMP en metodos como en los
// recognizers); setTarget:/target no se modelan.
type ItemBarra struct {
	Titulo    string
	TituloPtr uint32
	Accion    string
	// Enabled (B89): true por defecto al nacer en obtenerItemBarra;
	// deshabilitado no captura began ni despacha en toolbar (B68)
	// ni en nav bar (B83). Sin distinción visual declarada.
	Habilitado bool
}

// TabCtrl es un UITabBarController mínimo (B85): NSArray de VCs
// por identidad, índice seleccionado (defecto 0; con 0 VCs se lee
// 0) y la UITabBar propia (creada perezosa al fijar VCs).
type TabCtrl struct {
	ArrayObj     uint32
	VCs          []uint32
	Seleccionado int
	TabBarObj    uint32
}

// obtenerTabCtrl devuelve (creándolo si falta) el estado del
// controller de un objeto (espejo de obtenerItemBarra).
func (e *EstadoHLE) obtenerTabCtrl(objeto uint32) *TabCtrl {
	if e.TabCtrls == nil {
		e.TabCtrls = make(map[uint32]*TabCtrl)
	}
	if ctrl, ok := e.TabCtrls[objeto]; ok {
		return ctrl
	}
	ctrl := &TabCtrl{}
	e.TabCtrls[objeto] = ctrl
	if _, ok := e.Instancias[objeto]; !ok {
		e.Instancias[objeto] = "UITabBarController"
	}
	return ctrl
}

// obtenerItemBarra devuelve (creándolo si falta) el item de barra
// de un objeto (espejo de obtenerItemTab).
func (e *EstadoHLE) obtenerItemBarra(objeto uint32) *ItemBarra {
	if e.ItemsBarra == nil {
		e.ItemsBarra = make(map[uint32]*ItemBarra)
	}
	if it, ok := e.ItemsBarra[objeto]; ok {
		return it
	}
	it := &ItemBarra{Habilitado: true}
	e.ItemsBarra[objeto] = it
	if _, ok := e.Instancias[objeto]; !ok {
		e.Instancias[objeto] = "UIBarButtonItem"
	}
	return it
}

// obtenerItemTab devuelve (creándolo si falta) el item de un objeto.
func (e *EstadoHLE) obtenerItemTab(objeto uint32) *ItemTab {
	if e.ItemsTab == nil {
		e.ItemsTab = make(map[uint32]*ItemTab)
	}
	if it, ok := e.ItemsTab[objeto]; ok {
		return it
	}
	it := &ItemTab{}
	e.ItemsTab[objeto] = it
	if _, ok := e.Instancias[objeto]; !ok {
		e.Instancias[objeto] = "UITabBarItem"
	}
	return it
}

// BotonUI es una instancia sintética de UIButton: el HLE le da identidad
// propia, rectángulo, visibilidad, etiqueta de título y target/action para
// poder despachar el toque como UIControl (antes los 7 botones del menú eran
// el mismo objeto de clase y su rect era basura).
type BotonUI struct {
	X, Y, Ancho, Alto float32
	Oculto            bool
	// Enabled de UIButton (B91): invertido por dentro a propósito
	// —cero (defecto de todo literal/creación) = habilitado—;
	// setEnabled:0 lo fija y despacharBotonUIKit lo salta. Sin
	// distinción visual declarada en el pintado.
	Deshabilitado bool
	Target            uint32
	Accion            string
	Titulo            uint32 // NSString del título (`setTitle:forState:`)
	TituloTexto       string // título ya resuelto (el puntero solo no basta para la vista)
}

// VistaUI es una UIView modelada por el HLE: UIWindow, UILabel o una vista
// propia de la app. Guarda clase, rectángulo, texto (UILabel), visibilidad y
// jerarquía (`addSubview:`) para que el arranque y los eventos sean
// observables sin inventar valores: lo que no se modela no aparece aquí.
type VistaUI struct {
	Objeto   uint32     `json:"objeto"`
	Clase    string     `json:"clase"`
	Rect     [4]float32 `json:"rect"` // x, y, ancho, alto
	Oculto   bool       `json:"oculto"`
	Visible  bool       `json:"visible,omitempty"`
	Texto    string     `json:"texto,omitempty"` // UILabel: texto de `setText:`
	TextoPtr uint32     `json:"-"`               // NSString pasado a `setText:` (getter `text`)
	// NumeroLineas de UILabel (B11): >0 = máximo, <0 = ilimitado
	// (setNumberOfLines:0 de UIKit), 0 = sin declarar (efectivo 1).
	// obtenerVista lo crea en 1 (defecto UIKit), salvo UITextView
	// (B28) que nace en -1 por ser multilínea por definición.
	NumeroLineas int `json:"numero_lineas,omitempty"` // UITextView (B28) nace en -1: multilínea por definición
	// UITextField (B12): placeholder ya resuelto + su NSString, y
	// secure (el valor guardado no cambia; sólo cambia la pintura).
	Placeholder    string `json:"placeholder,omitempty"`
	PlaceholderPtr uint32 `json:"-"`
	Secure         bool   `json:"secure,omitempty"`
	// Enabled de UITextField (B107, solo-textfield declarado):
	// invertido por dentro —cero (defecto) = habilitado en todo
	// sitio de creación; la vista NO nace en alloc (ese caso solo
	// crea estado para recognizers/botón/stepper; la del campo
	// es perezosa vía obtenerVista en init/setText:/edición),
	// así que el defecto vale por valor cero y el getter sin
	// vista devuelve true sin crearla. Deshabilitado:
	// insertText:/deleteBackward: no editan (sin delegate de
	// edición modelado en esta superficie, declarado).
	CampoDeshabilitado bool `json:"-"`
	// Enabled de UITextView (B109, solo-textview declarado):
	// invertido por dentro —cero (defecto) = habilitado en todo
	// sitio de creación; la vista NO nace en alloc (ese caso solo
	// crea estado para recognizers/botón/stepper; la de la vista
	// de texto es perezosa vía obtenerVista —que le fija
	// NumeroLineas=-1 al crearla—, en init/setText:/edición),
	// así que el defecto vale por valor cero y el getter sin
	// vista devuelve true sin crearla. Deshabilitado:
	// insertText:/deleteBackward: no editan (sin delegate de
	// edición modelado en esta superficie, declarado). Guarda
	// por clase: no toca las de search bar (B103) ni campo (B107).
	TextoViewDeshabilitado bool `json:"-"`
	// UIScrollView (B13): tamaño de contenido y desplazamiento en
	// puntos, ya con el clamp de UIKit aplicado al fijar el offset.
	// ScrollHabilitado nace en true (defecto UIKit) vía obtenerVista.
	ContentAncho     float32 `json:"content_ancho,omitempty"`
	ContentAlto      float32 `json:"content_alto,omitempty"`
	ContentOffsetX   float32 `json:"content_offset_x,omitempty"`
	ContentOffsetY   float32 `json:"content_offset_y,omitempty"`
	ScrollHabilitado bool    `json:"scroll_habilitado,omitempty"`
	// UISwitch (B14): estado on/off (defecto NO). La animación de
	// setOn:animated: se ignora declarada: cambia al instante.
	SwitchOn bool `json:"switch_on,omitempty"`
	// Target/action del switch (B15): se despacha al alternar por
	// toque, como UIControl en un botón.
	SwitchTarget uint32 `json:"-"`
	SwitchAccion string `json:"switch_accion,omitempty"`
	// Enabled de UISwitch (B93): invertido por dentro a propósito
	// —cero (defecto) = habilitado en todo sitio de creación; la
	// vista del switch NO nace en alloc (perezosa vía obtenerVista
	// en init/setOn), así que el defecto vale por valor cero y el
	// getter sin entrada devuelve true sin crear nada.
	SwitchDeshabilitado bool `json:"-"`
	// UINavigationBar (B19): objeto UINavigationItem asociado (0 = aún
	// no creado; se crea perezoso en el getter navigationItem).
	NavItemObj uint32 `json:"-"`
	// Items laterales de la barra (B83): UIBarButtonItem (B68) fijados
	// con setLeft/RightBarButtonItem: SOBRE la barra (distinto de los
	// UIButton laterales B19 del navigationItem). 0 = sin fijar.
	NavBarItemIzq uint32 `json:"-"`
	NavBarItemDer uint32 `json:"-"`
	// UITableView (B21): filas por setRowTitles: (simplificación
	// declarada, sin dataSource), selección (-1 = ninguna) y delegate.
	TablaFilas    []string `json:"tabla_filas,omitempty"`
	TablaSelFila  int      `json:"tabla_sel_fila"`
	TablaDelegado uint32   `json:"-"`
	// Multi-sección (B22): TablaMulti activa las secciones declaradas
	// con setSections: (cabecera por sección); sin multi, manda
	// TablaFilas (sección única sin cabecera, como B21).
	TablaSecciones []SeccionTabla `json:"tabla_secciones,omitempty"`
	// Cabeceras declaradas antes que las secciones (B22-condiciones):
	// se aplican en setSections: en vez de perderse en silencio.
	TablaCabecerasPend []string `json:"-"`
	TablaMulti         bool     `json:"tabla_multi,omitempty"`
	TablaSelSec        int      `json:"tabla_sel_sec"`
	// UICollectionView mínima (B25): títulos por setCellTitles:
	// (simplificación declarada, sin dataSource), selección
	// exclusiva (-1 = ninguna) y delegate opcional.
	ColeccionTitulos   []string `json:"coleccion_titulos,omitempty"`
	ColeccionSelItem   int      `json:"coleccion_sel_item"`
	ColeccionDelegado  uint32   `json:"-"`
	// Multi-sección (B26): ColeccionMulti activa las secciones
	// declaradas con setCellSections: (una lista de títulos por
	// sección, sin cabeceras); sin multi, manda ColeccionTitulos
	// (sección única, como B25). Cada sección empieza en una fila
	// nueva de la rejilla; una sección vacía no ocupa filas.
	ColeccionSecciones [][]string `json:"coleccion_secciones,omitempty"`
	ColeccionMulti     bool       `json:"coleccion_multi,omitempty"`
	ColeccionSelSec    int        `json:"coleccion_sel_sec"`
	// UISlider mínimo (B30): rango y valor (defecto UIKit 0/1/0 al
	// nacer vía obtenerVista) y registro target/action para
	// valueChanged (solo por gesto de usuario, nunca programático).
	SliderMinimo float32 `json:"slider_min,omitempty"`
	SliderMaximo float32 `json:"slider_max,omitempty"`
	SliderValor  float32 `json:"slider_valor,omitempty"`
	SliderTarget uint32  `json:"-"`
	SliderAccion string  `json:"slider_accion,omitempty"`
	SliderEvento uint32  `json:"slider_evento,omitempty"`
	// Enabled de UISlider (B95, solo-slider declarado): invertido
	// por dentro —cero (defecto) = habilitado en todo sitio de
	// creación; la vista del slider NO nace en alloc (perezosa
	// vía obtenerVista en init/setValue), así que el defecto
	// vale por valor cero y el getter sin vista devuelve true
	// sin crearla.
	SliderDeshabilitado bool `json:"-"`
	// UIProgressView mínimo (B51): progreso en [0,1] (clamp en el
	// setter setProgress:animated:; el flag animated se ignora
	// declarado, sin animación modelada). Sin target/action ni
	// eventos. Sin frame: rect a cero (declarado, como B28/B31).
	Progreso float32 `json:"progreso,omitempty"`
	// Enabled de UIProgressView (B119, solo-progress
	// declarado): invertido por dentro —cero (defecto) =
	// habilitado en todo sitio de creación; la vista NO nace
	// en alloc (ese caso solo crea estado para
	// recognizers/botón/stepper) y obtenerVista no le fija
	// defectos propios al crearla (Progreso 0 por valor cero),
	// así que el defecto TRUE vale por valor cero y el getter
	// sin vista devuelve true sin crearla. Deshabilitado:
	// setProgress:animated: no muta (único camino modelado;
	// sin gestos ni eventos, declarado B51/B119).
	ProgresoDeshabilitado bool `json:"-"`
	// UIActivityIndicatorView mínimo (B53): estado animando y
	// hidesWhenStopped (defecto true de UIKit al nacer vía
	// obtenerVista). Sin target/action ni eventos. Sin frame: rect
	// a cero (declarado, como B28/B31). La fase NO se almacena: se
	// deriva de Pasos en el contrato (ver faseIndicador).
	Animando       bool `json:"animando,omitempty"`
	OcultaAlParar  bool `json:"oculta_al_parar"`
	// Enabled de UIActivityIndicatorView (B120, solo-indicator
	// declarado): invertido por dentro —cero (defecto) =
	// habilitado en todo sitio de creación; la vista NO nace
	// en alloc (ese caso solo crea estado para
	// recognizers/botón/stepper) y es perezosa vía
	// obtenerVista —que SÍ le fija defecto propio al crearla:
	// OcultaAlParar=true (hidesWhenStopped, B53)—, así que el
	// defecto TRUE de enabled vale por valor cero y el getter
	// sin vista devuelve true sin crearla. Deshabilitado:
	// startAnimating/setAnimating:1 no inician (únicos inicios
	// modelados; sin gestos ni eventos); stopAnimating,
	// setAnimating:0 y la configuración siguen (declarado).
	IndicadorDeshabilitado bool `json:"-"`
	// UIStepper (B32): comparte el rango/valor/target de arriba con
	// UISlider (mismos helpers de clamp y de disparo); añade paso
	// (defecto UIKit 1) y wraps (defecto false: en los extremos el
	// toque no envuelve ni dispara). Sin autorepeat modelado.
	StepperPaso  float32 `json:"stepper_paso,omitempty"`
	StepperWraps bool    `json:"stepper_wraps,omitempty"`
	// Enabled de UIStepper (B97, solo-stepper declarado): invertido
	// por dentro —cero (defecto) = habilitado en todo sitio de
	// creación; la vista del stepper SÍ nace en alloc vía
	// obtenerVista (solo esta clase, B32-condiciones) y el getter
	// sin vista devuelve true sin crearla.
	StepperDeshabilitado bool `json:"-"`
	// UISegmentedControl mínimo (B33): títulos por setSegmentTitles:
	// (setter propio declarado, sin API de inserción de UIKit) y
	// selección exclusiva (-1 = ninguna, defecto UIKit). El
	// target/action de valueChanged reutiliza SliderTarget & cía.
	SegmentoTitulos      []string `json:"segmento_titulos,omitempty"`
	SegmentoSeleccionado int      `json:"segmento_seleccionado"`
	// Enabled de UISegmentedControl (B99, solo-segmentado
	// declarado): invertido por dentro —cero (defecto) =
	// habilitado en todo sitio de creación; la vista del
	// segmentado NO nace en alloc (perezosa vía obtenerVista
	// en init/setSegmentTitles:), así que el defecto vale por
	// valor cero y el getter sin vista devuelve true sin crearla.
	SegmentoDeshabilitado bool `json:"-"`
	// UIPageControl mínimo (B66): páginas y actual con clamp
	// declarado a [0, páginas-1] en setters y al reducir páginas;
	// gesto por mitades sin envolver. El target/action de
	// valueChanged reutiliza SliderTarget & cía.
	Paginas      int `json:"paginas,omitempty"`
	PaginaActual int `json:"pagina_actual,omitempty"`
	// Enabled de UIPageControl (B101, solo-pagecontrol declarado):
	// invertido por dentro —cero (defecto) = habilitado en todo
	// sitio de creación; la vista NO nace en alloc (perezosa vía
	// obtenerVista en init/setNumberOfPages:), así que el defecto
	// vale por valor cero y el getter sin vista devuelve true sin
	// crearla.
	PaginaDeshabilitado bool `json:"-"`
	// UIRefreshControl mínimo (B74): título atribuido como NSString
	// en el mismo slot (sin clase NSAttributedString nueva en el
	// catálogo, declarado) y estado refreshing por objeto. Fuera de
	// alcance declarado: el gesto de scroll que lo dispararía en
	// iOS real y su adjunción a un UIScrollView concreto (el estado
	// se fija por begin/endRefreshing).
	TituloAtrPtr uint32 `json:"-"`
	TituloAtr    string `json:"titulo_atr,omitempty"`
	Refrescando  bool   `json:"refrescando,omitempty"`
	// Enabled de UIRefreshControl (B113, solo-refresh
	// declarado): invertido por dentro —cero (defecto) =
	// habilitado en todo sitio de creación; la vista NO nace
	// en alloc (ese caso solo crea estado para
	// recognizers/botón/stepper) y obtenerVista no le fija
	// defectos propios al crearla (Refrescando false por valor
	// cero), así que el defecto TRUE vale por valor cero y el
	// getter sin vista devuelve true sin crearla. Deshabilitado:
	// beginRefreshing no inicia (único inicio modelado; sin
	// gesto de scroll, declarado B74); endRefreshing y el
	// título programático siguen (declarado B113).
	RefrescoDeshabilitado bool `json:"-"`
	// UIDatePicker mínimo modo cuenta atrás (B76): modo y duración
	// (segundos) enteros por objeto, patrón B30/B33/B66. Defectos
	// implementados tras alloc/init: modo 0 (Date), duración 0.
	// Clamp: duración negativa se lee como 0; modo fuera de rango
	// se guarda tal cual (declarado; sin validación de enum).
	// Fuera de alcance: ruedas y cualquier NSDate/fecha real
	// (date/minimumDate/maximumDate/setDate: no modelados).
	DatePickerModo     int `json:"date_picker_modo,omitempty"`
	DatePickerDuracion int `json:"date_picker_duracion,omitempty"`
	// Enabled de UIDatePicker (B111, solo-datepicker declarado):
	// invertido por dentro —cero (defecto) = habilitado en todo
	// sitio de creación; la vista NO nace en alloc (ese caso solo
	// crea estado para recognizers/botón/stepper) y obtenerVista
	// no le fija defectos propios al crearla (modo/duración 0 por
	// valor cero, como los getters sin vista de B76), así que el
	// defecto TRUE vale por valor cero y el getter sin vista
	// devuelve true sin crearla. Deshabilitado: los setters de
	// modo/duración no mutan (único camino de cambio modelado;
	// sin ruedas ni delegate, declarado B76/B111).
	FechaDeshabilitado bool `json:"-"`
	// UIStackView mínimo (B81): eje entero (0 vertical por defecto,
	// 1 horizontal; se guarda tal cual, layout horizontal solo si
	// vale 1), spacing entero en puntos (defecto 0; negativa
	// clampea a 0 al fijar) y arranged subviews en orden (segunda
	// adjunción de la misma vista al mismo stack ignorada). El
	// layout por franjas se recalcula al añadir y en los setters
	// axis/spacing/frame; resto entero al último; sin espacio,
	// tamaños a 0. Fuera de alcance: distribution/alignment finos,
	// constraints y auto-layout real.
	EjeStack       int      `json:"eje_stack,omitempty"`
	EspaciadoStack int      `json:"espaciado_stack,omitempty"`
	StackArranged  []uint32 `json:"-"`
	// UIPickerView mínimo (B35): componentes con filas por
	// setComponentTitles: (setter propio declarado, sin dataSource)
	// y selección por componente (-1 = ninguna en ese componente).
	PickerComponentes [][]string `json:"picker_componentes,omitempty"`
	PickerSeleccion   []int      `json:"picker_seleccion,omitempty"`
	PickerDelegado    uint32     `json:"-"`
	// Enabled de UIPickerView (B105, solo-picker declarado):
	// invertido por dentro —cero (defecto) = habilitado en todo
	// sitio de creación; la vista NO nace en alloc (perezosa vía
	// obtenerVista en init/setComponentTitles:/setDelegate:),
	// así que el defecto vale por valor cero y el getter sin
	// vista devuelve true sin crearla. Deshabilitado: el gesto
	// no captura ni selecciona ni dispara didSelectRow:; lo
	// programático (selectRow:) sigue como en UIKit.
	PickerDeshabilitado bool `json:"-"`
	// UISearchBar mínimo (B56): reutiliza Texto/Placeholder de
	// B28/B31 (caso genérico setText:/text y setPlaceholder: ya
	// despachado) y su delegate searchBar:textDidChange: (solo por
	// edición insert/delete, nunca por setText: programático).
	BuscadorDelegado uint32 `json:"-"`
	// Enabled de UISearchBar (B103, solo-searchbar declarado):
	// invertido por dentro —cero (defecto) = habilitado en todo
	// sitio de creación; la vista NO nace en alloc (perezosa vía
	// obtenerVista en init/setDelegate:), así que el defecto
	// vale por valor cero y el getter sin vista devuelve true
	// sin crearla. Deshabilitada: insertText:/deleteBackward:
	// no editan ni disparan el delegate.
	BuscadorDeshabilitado bool `json:"-"`
	// UITabBar (B20): objetos item en orden, seleccionado y delegate.
	TabItems        []uint32 `json:"tab_items,omitempty"`
	TabSeleccionado uint32   `json:"-"`
	TabArrayObj     uint32   `json:"-"`
	TabDelegado     uint32   `json:"-"`
	// UIToolbar mínimo (B68): items fijados con setItems: (array
	// creado por la app, misma identidad) y su gesto por segmentos.
	ToolbarItems    []uint32 `json:"-"`
	ToolbarArrayObj uint32   `json:"-"`
	// UIImageView (B18): imagen decodificada asignada con setImage:
	// (nil = sin imagen: fondo de vista como hasta ahora) y puntero al
	// objeto UIImage pasado.
	Imagen      *Imagen2D `json:"-"`
	ImagenPtr   uint32    `json:"-"`
	ImagenError string    `json:"imagen_error,omitempty"`
	Padre       uint32    `json:"padre,omitempty"`
	Subvistas   []uint32  `json:"subvistas,omitempty"`
	// Gestos adjuntos (B42): recognizers registrados con
	// addGestureRecognizer: sobre esta vista (sin duplicados).
	Gestos []uint32 `json:"gestos,omitempty"`
}

// Estados de gesto (nomenclatura de UIGestureRecognizerState).
const (
	gestoPosible    = 0
	gestoBegan      = 1
	gestoChanged    = 2
	gestoEnded      = 3
	gestoCancelled  = 4
	gestoRecognized = 3 // == gestoEnded, como en UIKit (discreto)
)

// umbralTapPuntos (B45, DECLARADO): desplazamiento euclídeo máximo
// en puntos desde el began para que un UITapGestureRecognizer
// reconozca al llegar el ended. Superarlo en un moved o en el
// propio ended cancela el reconocimiento sin dispatch.
const umbralTapPuntos float32 = 10

// Reconocimiento del long-press (B47, DECLARADO): la pulsación
// debe mantenerse dentro de toleranciaLongPressPuntos (radio
// euclídeo en puntos desde el began, el mismo valor que el umbral
// de tap) durante al menos duracionMinimaLongPressPasos PASOS de
// ejecución del modelo (Maquina.Pasos, el reloj de instrucciones
// del intérprete entre eventos). La condición se evalúa en los
// eventos moved/ended.
const (
	toleranciaLongPressPuntos     float32 = 10
	duracionMinimaLongPressPasos  uint64  = 100
)

// Reconocimiento del swipe (B49, DECLARADO): la dirección se
// descompone por eje dominante del desplazamiento desde el began
// (empate |dx|=|dy|: eje horizontal) y se reconoce cuando el
// desplazamiento longitudinal alcanza umbralSwipePuntos en una
// dirección CONFIGURADA por setDirection: (máscara UIKit:
// Right=1, Left=2, Up=4, Down=8; en coordenadas de pantalla
// dy<0 es Up y dy>0 es Down), sin que el transversal supere
// toleranciaTransversalSwipePuntos. Sin configurar, la máscara es
// 0 (ninguna dirección: defecto DECLARADO).
const (
	swipeDirRight                     uint32  = 1
	swipeDirLeft                      uint32  = 2
	swipeDirUp                        uint32  = 4
	swipeDirDown                      uint32  = 8
	umbralSwipePuntos                 float32 = 30
	toleranciaTransversalSwipePuntos  float32 = 15
)

// Bordes del screen-edge pan (B62, DECLARADO): máscara estilo
// UIRectEdge (Left=1, Right=2, Top=4, Bottom=8) vía setEdges:; sin
// configurar, 0 = ningún borde. La banda de captura mide
// anchoBandaEdgePanPuntos (20 pt, inclusiva en ambos extremos)
// desde cada borde configurado del rect EFECTIVO de la vista
// adjunta (scroll ancestro descontado como en el candidato).
const (
	bordeIzq                 uint32  = 1
	bordeDer                 uint32  = 2
	bordeArr                 uint32  = 4
	bordeAbj                 uint32  = 8
	anchoBandaEdgePanPuntos  float32 = 20
)

// Tolerancia del press (B64, DECLARADO): desplazamiento euclídeo
// máximo desde el began (10 pt, el mismo valor que el umbral de
// tap). Superarlo antes del ended cancela la presión sin ended.
const toleranciaPressPuntos float32 = 10

// Fase del indicador (B53, DECLARADO): no hay reloj real en el
// modelo; la fase se deriva de los pasos de ejecución
// (Maquina.Pasos, espejados en EstadoHLE.Pasos):
// fase = (Pasos / pasosPorFaseIndicador) mod fasesIndicador, con
// pasosPorFaseIndicador = 10 y fasesIndicador = 12 radios. El
// brillo de cada radio decrece con su edad tras la cabeza:
// 255 - edad*pasoBrilloIndicador (declarado en el pintor).
const (
	pasosPorFaseIndicador uint64 = 10
	fasesIndicador               = 12
	pasoBrilloIndicador          = 16
)

// faseIndicador (B53) deriva la fase vigente de unos pasos dados.
func faseIndicador(pasos uint64) int {
	return int((pasos / pasosPorFaseIndicador) % uint64(fasesIndicador))
}

// PanRecogUI es un UIPanGestureRecognizer mínimo (B42) y, con EsTap,
// EsLongPress, EsSwipe o EsPinch, un UITapGestureRecognizer (B45),
// un UILongPressGestureRecognizer (B47), un UISwipeGestureRecognizer
// (B49) o un UIPinchGestureRecognizer (B58) mínimo sobre el MISMO registro
// y la MISMA maquinaria (adjunción, target/acción, estados, slot
// único de tracking — ver enviarToqueSelector): el tipo lo fija la
// clase del receptor en alloc/initWithTarget:/addTarget:.
// Objetivo adjunto (0 = ninguno), target/acción registrados y
// tracking del gesto en curso (origen en coordenadas de pantalla y
// snapshot de translation del último dispatch, que es lo que leen
// los getters).
type PanRecogUI struct {
	Objeto  uint32
	Vista   uint32
	Target  uint32
	Accion  string
	EsTap       bool
	EsLongPress bool
	EsSwipe     bool
	EsPinch     bool
	EsRotation  bool
	// Swipe (B49): máscara de direcciones configurada con
	// setDirection: (0 por defecto = ninguna, declarado).
	Direcciones uint32
	// Pinch (B58): snapshot de scale vigente (distancia actual /
	// inicial entre dedos; 1 por defecto al capturar el primer
	// dedo), legible vía el getter scale durante el callback.
	Escala float32
	// Rotation (B60): snapshot de rotation vigente en radianes
	// (ángulo actual entre dedos menos el inicial, normalizado a
	// (-π,π]; positivo horario en pantalla con y hacia abajo),
	// legible vía el getter rotation durante el callback.
	Rotacion float32
	// Screen-edge pan (B62): tipo y máscara de bordes configurada
	// con setEdges: (0 por defecto = ningún borde, declarado). La
	// banda de captura (anchoBandaEdgePanPuntos) se mide sobre el
	// rect efectivo de la vista adjunta (declarado).
	EsEdgePan bool
	Bordes    uint32
	// Press (B64): begin inmediato sin esperar duración ni soltar
	// (a diferencia de tap B45 y long-press B47); toleranciaPressPuntos
	// euclídea desde el began.
	EsPress bool
	// Enabled común (B70): true por defecto al nacer en panRecogDe
	// (todos los tipos); deshabilitado no captura began (el
	// candidato lo salta sin bloquear a otros) y deshabilitar a
	// mitad de gesto cancela el tracking en silencio (declarado).
	Habilitado bool
	// CancelsTouches común (B78): true por defecto al nacer en
	// panRecogDe (todos los tipos, como enabled B70/view B72). Con
	// true la entrega a la vista adjunta es la línea base
	// caracterizada (el recognizer captura y la vista no recibe
	// touches durante la captura). Con false, el pan puro (B79) y
	// el tap puro dentro de tolerancia (B87) entregan además a la
	// vista adjunta moved/ended (cola existente extendida con
	// destino/bypass, drenada sin concurrencia; ver B.md).
	CancelaTouches bool
	Estado         int
	OrigenX     float32
	OrigenY     float32
	TransX      float32
	TransY      float32
	// Long-press (B47): pasos del modelo en el began y si el
	// reconocimiento (dispatch began) ya ocurrió en este gesto.
	PasosBegan uint64
	Reconocido bool
}

// BotonAlertaCtrl es un botón de la alerta mínima (B36): título i y
// acción i (selector despachado al delegate al tocarlo).
type BotonAlertaCtrl struct {
	Titulo string
	Accion string
}

// AlertaCtrlUI es la UIAlertController mínima declarada (B36):
// título/mensaje resueltos (+ sus NSString) y botones por índice.
type AlertaCtrlUI struct {
	Objeto      uint32
	Titulo      string
	TituloPtr   uint32
	Mensaje     string
	MensajePtr  uint32
	Botones     []BotonAlertaCtrl
	Delegado    uint32
}

// Layout de la caja de alerta (B36, constantes declaradas).
const (
	alertaMargen       = 12
	alertaTituloY      = 8
	alertaTituloAlto   = 32
	alertaMensajeY     = 44
	alertaMensajeAlto  = 56
	alertaBotonesAlto  = 36
	alertaBotonesMargI = 8
)

// cajaAlerta (B36) deriva la caja centrada en pantalla desde el
// tamaño del Rect del controlador (su origen se ignora: al presentar
// se centra — ver el caso presentViewController:). Rect cero ⇒ caja
// cero (sin frame no se pinta nada, declarado).
func cajaAlerta(v *VistaUI, pantalla [4]float32) [4]float32 {
	if v == nil || v.Rect[2] <= 0 || v.Rect[3] <= 0 {
		return [4]float32{}
	}
	ancho, alto := v.Rect[2], v.Rect[3]
	return [4]float32{
		pantalla[0] + (pantalla[2]-ancho)/2,
		pantalla[1] + (pantalla[3]-alto)/2,
		ancho, alto,
	}
}

// ModalPres es una presentación modal viva (B23): el presentador y el
// VC presentado (su objeto hace las veces de raíz de su vista).
type ModalPres struct {
	Presentador uint32
	Presentado  uint32
}

// AlertaUI es una UIAlertView sintética: su delegado recibe el clic de botón
// con alertView:clickedButtonAtIndex: como en UIKit.
type AlertaUI struct {
	Objeto   uint32
	Delegado uint32
	Titulo   uint32   // puntero al título de la alerta
	Mensaje  uint32   // puntero al mensaje ("Your Time…", "Try Again"…)
	Titulos  []uint32 // punteros a las cadenas; el 0 es cancelButtonTitle
	Visible  bool
}

// obtenerVista devuelve la VistaUI de una instancia, creándola con su clase
// si el HLE aún no la conoce. La clase puede llegar vacía si el receptor era
// un objeto sin clase registrada; se completa en la primera mención.
func (e *EstadoHLE) obtenerVista(objeto uint32, clase string) *VistaUI {
	if e.Vistas == nil {
		e.Vistas = make(map[uint32]*VistaUI)
	}
	if v, ok := e.Vistas[objeto]; ok {
		if v.Clase == "" {
			v.Clase = clase
			if clase == "UITextView" {
				v.NumeroLineas = -1 // B29: clase tardía — multilínea desde que se fija la clase
			}
			if clase == "UISlider" && v.SliderMaximo == 0 {
				v.SliderMaximo = 1 // B30: defecto UIKit también con clase tardía
			}
			if clase == "UIStepper" {
				if v.SliderMaximo == 0 {
					v.SliderMaximo = 100 // B32: defecto UIKit del stepper
				}
				if v.StepperPaso == 0 {
					v.StepperPaso = 1
				}
			}
			if clase == "UISegmentedControl" {
				v.SegmentoSeleccionado = -1 // B33: sin selección al fijarse la clase tarde
			}
			if clase == "UIActivityIndicatorView" {
				v.OcultaAlParar = true // B53: defecto UIKit también con clase tardía
			}
		}
		return v
	}
	lineas := 1
	if clase == "UITextView" {
		lineas = -1 // B28: multilínea por definición (editable/selección fuera de alcance, sin editor fingido)
	}
	maxSlider := float32(0)
	pasoStepper := float32(0)
	ocultaAlParar := false
	if clase == "UIActivityIndicatorView" {
		ocultaAlParar = true // B53: hidesWhenStopped por defecto true (UIKit)
	}
	if clase == "UISlider" {
		maxSlider = 1 // B30: defecto UIKit min=0, max=1, value=0
	}
	if clase == "UIStepper" {
		maxSlider = 100 // B32: defecto UIKit min=0, max=100, step=1, wraps=false
		pasoStepper = 1
	}
	v := &VistaUI{Objeto: objeto, Clase: clase, NumeroLineas: lineas, ScrollHabilitado: true, TablaSelFila: -1, TablaSelSec: -1, ColeccionSelItem: -1, ColeccionSelSec: -1, SliderMaximo: maxSlider, StepperPaso: pasoStepper, SegmentoSeleccionado: -1, OcultaAlParar: ocultaAlParar}
	e.Vistas[objeto] = v
	return v
}

// sliderMaxEfectivo (B30): máximo del rango efectivo de clamp. Si
// max<min el rango degenera a [min,min] (declarado): el valor queda
// clavado en min. Los getters minimumValue/maximumValue devuelven en
// cambio los valores CRUDOS fijados por la app.
func (v *VistaUI) sliderMaxEfectivo() float32 {
	if v.SliderMaximo < v.SliderMinimo {
		return v.SliderMinimo
	}
	return v.SliderMaximo
}

// sliderClamado (B30) acota x al rango efectivo [min, maxEfectivo].
// NaN (x≠x) se declara como min (sin rango definido).
func (v *VistaUI) sliderClamado(x float32) float32 {
	if x != x {
		return v.SliderMinimo
	}
	return minF32(maxF32(x, v.SliderMinimo), v.sliderMaxEfectivo())
}

// NumeroLineasEfectivo normaliza el campo: <0 ilimitado (-1), 0 sin
// declarar → 1 (defecto UIKit), >0 tal cual.
func (v *VistaUI) NumeroLineasEfectivo() int {
	if v.NumeroLineas < 0 {
		return -1
	}
	if v.NumeroLineas == 0 {
		return 1
	}
	return v.NumeroLineas
}

func containsUint32(lista []uint32, valor uint32) bool {
	for _, v := range lista {
		if v == valor {
			return true
		}
	}
	return false
}

// quitarDeSubvistas devuelve la lista sin las apariciones de objeto
// (modelo de removeSubview:/reparentado, B7).
func quitarDeSubvistas(lista []uint32, objeto uint32) []uint32 {
	salida := lista[:0]
	for _, v := range lista {
		if v != objeto {
			salida = append(salida, v)
		}
	}
	return salida
}

// selectorValido indica si la cadena parece un selector de ObjC (texto
// imprimible corto), para distinguir r1=_cmd de r1=self en métodos sret.
func selectorValido(s string) bool {
	if len(s) == 0 || len(s) > 80 {
		return false
	}
	for k := 0; k < len(s); k++ {
		if s[k] < 32 || s[k] > 126 {
			return false
		}
	}
	return true
}

func nuevoEstadoHLE() EstadoHLE {
	return EstadoHLE{
		GLPunteros:  make(map[string]uint32),
		GLTamano:    make(map[string]uint32),
		VBODatos:    make(map[uint32][]byte),
		Matriz:      matrizIdentidad(),
		DepthTest:   true,
		CaraFrontal: 0x900,
		CullModo:    0x405,
		BlendSrc:    1, // GL_ONE
		BlendDst:    0, // GL_ZERO
		// Valores por defecto de OpenGL ES 1.1 para los filtros de textura.
		FiltroMin:         0x2703, // GL_NEAREST_MIPMAP_LINEAR
		FiltroMag:         0x2601, // GL_LINEAR
		Proyeccion:        matrizIdentidad(),
		Ancho:             320,
		Alto:              480,
		Framebuffer:       make([]byte, 320*480*4),
		TriangulosFrame:   make([]float32, 0, 2048*7),
		triangulosStaging: make([]float32, 0, 2048*7),
		Texturas:          make(map[uint32][]byte),
		TexturaAncho:      make(map[uint32]uint32),
		TexturaAlto:       make(map[uint32]uint32),
		Clases:            make(map[uint32]string),
		Metodos:           make(map[string]map[string]uint32),
		Instancias:        make(map[uint32]string),
		SiguienteObj:      0x4000,
		Selectores:        make(map[string]int),
		// registerDefaults: la app registra la dificultad; Apple devuelve 0
		// para cualquier clave no registrada.
		Defaults: map[string]uint32{
			"difficulty":     dificultadPorDefecto,
			"calibmode":      calibracionGuardada,
			"showed_welcome": bienvenidaVista,
			"use_thumb_pad":  useThumbPad,
		},
		Llamadas:        make(map[string]int),
		Imagenes:        make(map[uint32]*Imagen2D),
		DatosND:         make(map[uint32][]byte),
		ItemsNav:        make(map[uint32]*ItemNav),
		ItemsTab:        make(map[uint32]*ItemTab),
		ItemsBarra:      make(map[uint32]*ItemBarra),
		IndexPaths:      make(map[uint32]IndexPathMeta),
		Arrays:          make(map[uint32][]uint32),
		Botones:         make(map[uint32]*BotonUI),
		Vistas:          make(map[uint32]*VistaUI),
		Tags:            make(map[uint32]uint32),
		triVistas:       make(map[claveTriangulo]uint32, 1024),
		triSpans:        make(map[claveTriangulo][]uint32, 512),
		spanPresupuesto: 1 << 20,
	}
}

var cicloLanzamiento = os.Getenv("IOS_CICLO_LANZAMIENTO") == "1"

// cicloUIKit es el orden canónico de los mensajes de ciclo de vida que UIKit
// envía al delegate. Sólo se despachan los que el binario implementa.
var cicloUIKit = []string{
	"applicationDidFinishLaunching:",
	"applicationDidBecomeActive:",
	"applicationWillResignActive:",
	"applicationWillTerminate:",
}

// IniciarUIKit elige la clase con más métodos de delegate y prepara su ciclo.
// Devuelve el nombre de la clase, o "" si el binario no tiene delegate.
func (e *EstadoHLE) IniciarUIKit() string {
	mejorClase := ""
	mejorCantidad := 0
	for clase, metodos := range e.Metodos {
		cantidad := 0
		for _, selector := range cicloUIKit {
			if _, ok := metodos[selector]; ok {
				cantidad++
			}
		}
		if cantidad > mejorCantidad {
			mejorCantidad = cantidad
			mejorClase = clase
		}
	}
	if mejorClase == "" {
		return ""
	}
	// La vista OpenGL se identifica por sus métodos de dibujo, no por su
	// nombre. EAGLView en el IPA iPad declara drawView: con argumento, mientras
	// que la build anterior expone drawView sin argumentos.
	clases := make([]string, 0, len(e.Metodos))
	for clase := range e.Metodos {
		clases = append(clases, clase)
	}
	sort.Strings(clases)
	for _, clase := range clases {
		metodos := e.Metodos[clase]
		_, sinArgumento := metodos["drawView"]
		_, conArgumento := metodos["drawView:"]
		if sinArgumento || conArgumento {
			e.Vista = clase
			break
		}
	}
	e.UIActiva = true
	e.Delegate = mejorClase
	e.Ciclo = nil
	e.IndiceCiclo = 0
	for _, selector := range cicloUIKit {
		// En un lanzamiento real resign/terminate no se envían: sólo
		// didFinishLaunching y didBecomeActive. Envía el juego al estado
		// pausado y sio2PhysicRender deja de calcular dt (stepSimulation=0).
		if cicloLanzamiento && (selector == "applicationWillResignActive:" ||
			selector == "applicationWillTerminate:") {
			continue
		}
		if _, ok := e.Metodos[mejorClase][selector]; ok {
			e.Ciclo = append(e.Ciclo, selector)
		}
	}
	return mejorClase
}

// RegistrarLlamada contabiliza cada símbolo HLE despachado.
func (e *EstadoHLE) RegistrarLlamada(simbolo string) {
	e.Llamadas[simbolo]++
}
