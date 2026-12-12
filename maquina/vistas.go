package maquina

import "sort"

// Contrato de vistas para rasterizar (B3, para C2/B4).
//
// InstantaneaVistas() expone, ya resuelto a datos planos, todo lo que un
// presentador necesita consumir desde EstadoHLE.presentarCuadro (gl.go,
// reserva de C): jerarquía con niveles, rect por vista, ocultos, texto
// de UILabel, título/acción de UIButton y bounds del perfil. B no toca
// gl*.go: este fichero es la interfaz; C decide el punto de pintado
// (presentarCuadro/Icono) y los glifos (atlas del HUD, también en gl.go).
//
// Semántica para el presentador:
//   - Coordenadas en puntos del perfil (BoundsPantalla), escala 1:
//     el rect de cada vista es directamente píxel del lienzo modelado.
//   - La lista va ordenada por (Nivel, Objeto) para lectura estable,
//     pero el orden de PINTADO de un presentador debe ser el pre-order
//     del árbol: raíz, luego cada hijo en el orden de `Subvistas`
//     (el de las llamadas a `addSubview:`), como hace UIKit de
//     fondo a frente. Así lo hace PintarJerarquiaEn (vistas2d.go).
//     Nivel 0 = raíz (sin padre modelado).
//   - Oculto es sólo el flag propio de cada vista: el presentador debe
//     saltar subárboles completos si un ancestro está oculto (se puede
//     calcular con Padre/Nivel; el hit-test ya lo hace en dyld.go).
//   - Texto/Titulo vienen ya resueltos a string (sin punteros NSString);
//     un botón sin setTitle:forState: tiene Titulo "".
//   - Sin píxeles todavía: este contrato no rasteriza nada (B4/C2).

// VistaPlana es una vista (o botón) en forma plana para presentadores.
type VistaPlana struct {
	Objeto uint32
	Clase  string
	Rect   [4]float32 // x, y, ancho, alto (puntos del perfil)
	Oculto bool
	// Texto es el contenido de una UILabel (`setText:` ya resuelto).
	Texto string
	// NumeroLineas (B11): >0 máximo, <0 ilimitado, 0 = sin declarar
	// (el pintor lo trata como 1, defecto UIKit).
	NumeroLineas int
	// Placeholder/Secure de UITextField (B12): placeholder ya resuelto
	// (se pinta cuando Texto está vacío) y modo seguro (con Texto, se
	// pintan puntos en su lugar; el valor del modelo no cambia).
	Placeholder string
	Secure      bool
	// UIScrollView (B13): contenido y desplazamiento en puntos (ya con
	// clamp) y scrollEnabled. Sólo tienen sentido si Clase es
	// UIScrollView; el pintor desplaza a los hijos por -ContentOffset
	// recortados al Rect (viewport) del scroll.
	ContentAncho     float32
	ContentAlto      float32
	ContentOffsetX   float32
	ContentOffsetY   float32
	ScrollHabilitado bool
	// SwitchOn de UISwitch (B14): el pintor coloca el thumb a la
	// izquierda (off) o a la derecha (on) del Rect.
	SwitchOn bool
	// UISlider (B30): mínimo/máximo/valor ya resueltos; el pintor
	// coloca el thumb en la fracción proporcional del Rect.
	// UIStepper (B32) comparte estos tres campos (mismo contrato).
	SliderMinimo float32
	SliderMaximo float32
	SliderValor  float32
	// UIProgressView (B51): progreso ya clampeado a [0,1]; el
	// pintor rellena la fracción entera progreso×ancho desde la
	// izquierda sobre la pista (fondo derivado).
	Progreso float32
	// UIPageControl (B66): páginas y actual (ya clampeados); el
	// pintor centra los puntos en el rect (paso/diámetro declarados
	// allí) con la actual distinguible.
	Paginas      int
	PaginaActual int
	// UIRefreshControl (B74): tituloAtr ya resuelto (NSString en el
	// slot, declarado) y refreshing vigente; el pintor centra el
	// título si está fijado y distingue el fondo solo refrescando.
	TituloAtr   string
	Refrescando bool
	// UIToolbar (B68): títulos de los items en orden (el pintor
	// reparte el Rect por igual entre ellos; el último absorbe el
	// resto, declarado espejo del hit-test).
	ToolbarTitulos []string
	// UIActivityIndicatorView (B53): animando, hidesWhenStopped y
	// la fase YA derivada de EstadoHLE.Pasos en la instantánea
	// (faseIndicador); parado con !hides se pinta estático en
	// fase 0 (declarado), parado con hides no se pintan radios.
	IndicadorAnimando bool
	IndicadorOculta   bool
	IndicadorFase     int
	// UISegmentedControl (B33): títulos ya resueltos y selección
	// vigente (-1 = ninguna); el pintor reparte el Rect en segmentos
	// iguales (entero) con la franja resto a la derecha sin segmento.
	SegTitulos      []string
	SegSeleccionado int
	// UIAlertController (B36): título/mensaje/botones ya resueltos
	// del modelo declarado; solo con sentido si Clase es esa.
	AlertaTitulo  string
	AlertaMensaje string
	AlertaBotones []string
	// TituloItem de UINavigationBar (B19): título del navigationItem
	// asociado, centrado por el pintor; "" = barra sin título.
	TituloItem string
	// Imagen de UIImageView (B18): nil = sin imagen (fondo de vista).
	Imagen *Imagen2D
	// TabItems de UITabBar (B20): huecos ya calculados desde el Rect
	// de la barra (reparto igualitario), en el orden de items.
	TabItems []TabItemPlana
	// Filas de UITableView (B21): rects absolutos ya calculados
	// (altoFilaTabla por fila desde el origen de la tabla).
	// En UICollectionView (B25) son las celdas de la rejilla
	// (80×80 declarados, columnas derivadas del ancho), también con
	// rects absolutos y Seleccionada en la elegida.
	Filas []FilaPlana
	// Titulo es el título de un UIButton (`setTitle:forState:` ya
	// resuelto; "" si nunca se fijó). Sólo presente si EsBoton.
	Titulo string
	// EsBoton/Accion: el botón es despachable y su selector de acción.
	EsBoton bool
	Accion  string
	// Padre es la instancia contenedora modelada (0 = raíz).
	Padre uint32
	// Subvistas son los hijos en el orden en que la app los añadió
	// (`addSubview:`; `removeSubview:`/reparentado las mantienen sin
	// entradas obsoletas, B7): el orden de pintado entre hermanos. El
	// pintor además guarda hijo.Padre==padre ante snapshots a mano.
	Subvistas []uint32
	// Nivel es la profundidad en la jerarquía modelada (0 = raíz).
	Nivel int
}

// FilaPlana es una fila de UITableView ya calculada (B21).
type FilaPlana struct {
	Rect         [4]float32 // absoluto en puntos de la tabla
	Titulo       string
	Seleccionada bool
	// Cabecera (B22): fila de cabecera de sección (sin selección
	// posible) y su índice de sección.
	EsCabecera bool
	Seccion    int
}

// TabItemPlana es un hueco de UITabBar ya calculado (B20).
type TabItemPlana struct {
	Objeto       uint32
	Rect         [4]float32 // hueco en puntos de la barra (origen absoluto)
	Titulo       string
	Badge        string
	Seleccionado bool
}

// JerarquiaVistas es la instantánea completa para el presentador.
type JerarquiaVistas struct {
	// Pantalla son los bounds del perfil de dispositivo (UIScreen).
	Pantalla [4]float32
	// Ventana es la ventana clave (`makeKeyAndVisible`), 0 si ninguna.
	Ventana uint32
	// VentanaVisible indica si la ventana clave se hizo visible.
	VentanaVisible bool
	// Vistas ordenadas por (Nivel, Objeto). Incluye toda VistaUI
	// modelada y todo botón aunque no se le haya modelado vista.
	Vistas []VistaPlana
	// Modales (B23): raíces de las vistas presentadas, de la primera
	// a la última (orden de apilado). El presentador debe pintarlas
	// DESPUÉS de la base, en este orden, recortadas cada una a su
	// Rect; sus subárboles no pertenecen a la base aunque cuelguen
	// de ella en Padre/Subvistas.
	Modales []uint32
	// NavRoots/NavTops (B24): raíces de las vistas de TODOS los VCs
	// en pilas de navegación (NavRoots, para excluirlas de la base)
	// y el top de cada pila (NavTops, en orden de id de
	// UINavigationController para lectura estable). El presentador
	// pinta sólo los tops, encima de la base y debajo de las
	// modales, recortados a su Rect; el resto de cada pila queda
	// tapado (no se pinta) aunque cuelgue de la ventana.
	NavRoots []uint32
	NavTops  []uint32
}

// InstantaneaVistas construye el contrato plano desde el estado HLE.
func (e *EstadoHLE) InstantaneaVistas() JerarquiaVistas {
	objetos := make(map[uint32]bool)
	for obj := range e.Vistas {
		objetos[obj] = true
	}
	for obj := range e.Botones {
		objetos[obj] = true
	}
	planas := make([]VistaPlana, 0, len(objetos))
	for obj := range objetos {
		vp := VistaPlana{Objeto: obj}
		if v, ok := e.Vistas[obj]; ok {
			vp.Clase = v.Clase
			vp.Rect = v.Rect
			vp.Oculto = v.Oculto
			vp.Texto = v.Texto
			vp.NumeroLineas = v.NumeroLineas
			vp.Placeholder = v.Placeholder
			vp.Secure = v.Secure
			vp.ContentAncho = v.ContentAncho
			vp.ContentAlto = v.ContentAlto
			vp.ContentOffsetX = v.ContentOffsetX
			vp.ContentOffsetY = v.ContentOffsetY
			vp.ScrollHabilitado = v.ScrollHabilitado
			vp.SwitchOn = v.SwitchOn
			vp.SliderMinimo = v.SliderMinimo
			vp.SliderMaximo = v.SliderMaximo
			vp.SliderValor = v.SliderValor
			vp.Progreso = v.Progreso
			vp.Paginas = v.Paginas
			vp.PaginaActual = v.PaginaActual
			vp.TituloAtr = v.TituloAtr
			vp.Refrescando = v.Refrescando
			for _, itemObj := range v.ToolbarItems {
				if it, ok := e.ItemsBarra[itemObj]; ok && it != nil {
					vp.ToolbarTitulos = append(vp.ToolbarTitulos, it.Titulo)
				} else {
					vp.ToolbarTitulos = append(vp.ToolbarTitulos, "")
				}
			}
			vp.IndicadorAnimando = v.Animando
			vp.IndicadorOculta = v.OcultaAlParar
			if v.Clase == "UIActivityIndicatorView" {
				vp.IndicadorFase = faseIndicador(e.Pasos)
			}
			vp.SegTitulos = append(vp.SegTitulos, v.SegmentoTitulos...)
			vp.SegSeleccionado = v.SegmentoSeleccionado
			if ctrl := e.AlertaCtrl; ctrl != nil && ctrl.Objeto == obj {
				vp.AlertaTitulo = ctrl.Titulo
				vp.AlertaMensaje = ctrl.Mensaje
				for _, b := range ctrl.Botones {
					vp.AlertaBotones = append(vp.AlertaBotones, b.Titulo)
				}
			}
			if v.Clase == "UIPickerView" {
				if anchoComp := anchoComponentePicker(v.Rect[2], len(v.PickerComponentes)); anchoComp > 0 {
					for ci, comp := range v.PickerComponentes {
						for ri, titulo := range comp {
							vp.Filas = append(vp.Filas, FilaPlana{
								Rect:         [4]float32{v.Rect[0] + float32(ci)*anchoComp, v.Rect[1] + float32(ri*altoFilaPicker), anchoComp, altoFilaPicker},
								Titulo:       titulo,
								Seleccionada: ci < len(v.PickerSeleccion) && v.PickerSeleccion[ci] == ri,
								Seccion:      ci,
							})
						}
					}
				}
			}
			vp.Imagen = v.Imagen
			if v.Clase == "UINavigationBar" && v.NavItemObj != 0 {
				if it, ok := e.ItemsNav[v.NavItemObj]; ok {
					vp.TituloItem = it.Titulo
				}
			}
			if v.Clase == "UITableView" && v.TablaMulti {
				y := v.Rect[1]
				for si, sec := range v.TablaSecciones {
					vp.Filas = append(vp.Filas, FilaPlana{
						Rect:       [4]float32{v.Rect[0], y, v.Rect[2], altoCabeceraTabla},
						Titulo:     sec.Titulo,
						EsCabecera: true,
						Seccion:    si,
					})
					y += altoCabeceraTabla
					for fi, titulo := range sec.Filas {
						vp.Filas = append(vp.Filas, FilaPlana{
							Rect:         [4]float32{v.Rect[0], y, v.Rect[2], altoFilaTabla},
							Titulo:       titulo,
							Seleccionada: si == v.TablaSelSec && fi == v.TablaSelFila,
							Seccion:      si,
						})
						y += altoFilaTabla
					}
				}
			} else if v.Clase == "UITableView" {
				for i, titulo := range v.TablaFilas {
					vp.Filas = append(vp.Filas, FilaPlana{
						Rect:         [4]float32{v.Rect[0], v.Rect[1] + float32(i*altoFilaTabla), v.Rect[2], altoFilaTabla},
						Titulo:       titulo,
						Seleccionada: i == v.TablaSelFila,
					})
				}
			}
			if v.Clase == "UICollectionView" {
				if cols := columnasColeccion(v.Rect[2]); cols > 0 {
					if v.ColeccionMulti {
						filaBase := 0
						for si, sec := range v.ColeccionSecciones {
							for i, titulo := range sec {
								col, fila := i%cols, i/cols
								vp.Filas = append(vp.Filas, FilaPlana{
									Rect:         [4]float32{v.Rect[0] + float32(col*anchoCeldaColeccion), v.Rect[1] + float32((filaBase+fila)*altoCeldaColeccion), anchoCeldaColeccion, altoCeldaColeccion},
									Titulo:       titulo,
									Seleccionada: si == v.ColeccionSelSec && i == v.ColeccionSelItem,
									Seccion:      si,
								})
							}
							filaBase += filasSeccionColeccion(len(sec), cols)
						}
					} else {
						for i, titulo := range v.ColeccionTitulos {
							col, fila := i%cols, i/cols
							vp.Filas = append(vp.Filas, FilaPlana{
								Rect:         [4]float32{v.Rect[0] + float32(col*anchoCeldaColeccion), v.Rect[1] + float32(fila*altoCeldaColeccion), anchoCeldaColeccion, altoCeldaColeccion},
								Titulo:       titulo,
								Seleccionada: i == v.ColeccionSelItem,
							})
						}
					}
				}
			}
			if v.Clase == "UITabBar" && len(v.TabItems) > 0 {
				anchoHueco := v.Rect[2] / float32(len(v.TabItems))
				for i, itemObj := range v.TabItems {
					tp := TabItemPlana{Objeto: itemObj,
						Rect: [4]float32{v.Rect[0] + anchoHueco*float32(i), v.Rect[1], anchoHueco, v.Rect[3]}}
					if it, ok := e.ItemsTab[itemObj]; ok {
						tp.Titulo, tp.Badge, tp.Seleccionado = it.Titulo, it.Badge, it.Seleccionado
					}
					vp.TabItems = append(vp.TabItems, tp)
				}
			}
			vp.Padre = v.Padre
			vp.Subvistas = append(vp.Subvistas, v.Subvistas...)
		}
		if b, ok := e.Botones[obj]; ok {
			vp.EsBoton = true
			vp.Accion = b.Accion
			vp.Titulo = b.TituloTexto
			if vp.Clase == "" {
				vp.Clase = "UIButton"
			}
			if _, tieneVista := e.Vistas[obj]; !tieneVista {
				vp.Rect = [4]float32{b.X, b.Y, b.Ancho, b.Alto}
				vp.Oculto = b.Oculto
			}
		}
		vp.Nivel = e.nivelVista(obj)
		planas = append(planas, vp)
	}
	sort.Slice(planas, func(i, j int) bool {
		if planas[i].Nivel != planas[j].Nivel {
			return planas[i].Nivel < planas[j].Nivel
		}
		return planas[i].Objeto < planas[j].Objeto
	})
	modales := make([]uint32, 0, len(e.ModalPila))
	for _, mp := range e.ModalPila {
		modales = append(modales, mp.Presentado)
	}
	navRoots := []uint32{}
	navTops := []uint32{}
	navIDs := make([]uint32, 0, len(e.NavPilas))
	for navObj := range e.NavPilas {
		navIDs = append(navIDs, navObj)
	}
	sort.Slice(navIDs, func(i, j int) bool { return navIDs[i] < navIDs[j] })
	for _, navObj := range navIDs {
		pila := e.NavPilas[navObj]
		navRoots = append(navRoots, pila...)
		if len(pila) > 0 {
			navTops = append(navTops, pila[len(pila)-1])
		}
	}
	return JerarquiaVistas{
		Pantalla:       e.BoundsPantalla(),
		Ventana:        e.Ventana,
		VentanaVisible: e.VentanaVisible,
		Vistas:         planas,
		Modales:        modales,
		NavRoots:       navRoots,
		NavTops:        navTops,
	}
}

// nivelVista calcula la profundidad de una vista en la jerarquía
// modelada (0 = raíz o sin entrada). Un ciclo cuenta como raíz llamante
// para no colgar al presentador.
func (e *EstadoHLE) nivelVista(objeto uint32) int {
	nivel := 0
	visitados := map[uint32]bool{objeto: true}
	for {
		v, ok := e.Vistas[objeto]
		if !ok || v.Padre == 0 {
			return nivel
		}
		if visitados[v.Padre] {
			return nivel
		}
		visitados[v.Padre] = true
		objeto = v.Padre
		nivel++
	}
}
