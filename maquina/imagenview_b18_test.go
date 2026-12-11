package maquina

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"nucleo/loader"
)

var (
	rojoB18   = [4]uint8{255, 0, 0, 255}
	verdeB18  = [4]uint8{0, 255, 0, 255}
	azulB18   = [4]uint8{0, 0, 255, 255}
	blancoB18 = [4]uint8{255, 255, 255, 255}
)

// png2x2B18 genera por código (sin assets) un PNG 2x2 rojo/verde/azul/blanco.
func png2x2B18(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	img.SetRGBA(1, 0, color.RGBA{0, 255, 0, 255})
	img.SetRGBA(0, 1, color.RGBA{0, 0, 255, 255})
	img.SetRGBA(1, 1, color.RGBA{255, 255, 255, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("codificar PNG de prueba: %v", err)
	}
	return buf.Bytes()
}

func imagen2x2B18() *Imagen2D {
	return &Imagen2D{Ancho: 2, Alto: 2, Pixeles: []byte{
		255, 0, 0, 255, 0, 255, 0, 255,
		0, 0, 255, 255, 255, 255, 255, 255,
	}}
}

// TestImageViewDispatchB18: despacho real — imageNamed: desde el bundle
// (recursoPara, como fopen), imageWithData: desde NSData, setImage:/
// image, y ausente/corrupto con nil + Diag (sin éxito silencioso).
func TestImageViewDispatchB18(t *testing.T) {
	m := Nueva(0x10000)
	m.Imagen = &loader.Imagen{Entrada: 0x1000}
	m.HLE.Clases[0x6000] = "UIImageView"
	m.HLE.Clases[0x6001] = "UIImage"
	m.HLE.Clases[0x6002] = "NSData"
	m.HLE.Clases[0x6003] = "NSString"
	pngBytes := png2x2B18(t)
	m.CargarRecursos(map[string][]byte{
		"Payload/App.app/foto.png": pngBytes,
		"Payload/App.app/mal.png":  []byte("basura"),
	})

	nsDe := func(texto string) uint32 {
		const dir = 0x9000
		for i := 0; i < len(texto); i++ {
			m.Memoria.Escribir8(dir+uint32(i), texto[i])
		}
		m.Memoria.Escribir8(dir+uint32(len(texto)), 0)
		enviarMensajeHLE(t, m, 0x6003, "stringWithUTF8String:", dir, 0, 0)
		return m.Registros.R[0]
	}

	enviarMensajeHLE(t, m, 0x6001, "imageNamed:", nsDe("foto.png"), 0, 0)
	imgObj := m.Registros.R[0]
	if imgObj == 0 || m.HLE.Instancias[imgObj] != "UIImage" {
		t.Fatalf("imageNamed: = 0x%X clase=%q", imgObj, m.HLE.Instancias[imgObj])
	}
	img := m.HLE.Imagenes[imgObj]
	if img == nil || img.Ancho != 2 || img.Alto != 2 {
		t.Fatalf("imagen decodificada = %+v", img)
	}
	if got := [4]uint8(img.Pixeles[0:4]); got != rojoB18 {
		t.Fatalf("píxel (0,0) decodificado = %v, esperado %v", got, rojoB18)
	}

	// Ausente y corrupto: nil + Diag visible.
	diagContiene := func(texto string) bool {
		for _, e := range m.Diag.Eventos() {
			if strings.Contains(e.Mensaje, texto) {
				return true
			}
		}
		return false
	}
	enviarMensajeHLE(t, m, 0x6001, "imageNamed:", nsDe("nope.png"), 0, 0)
	if m.Registros.R[0] != 0 || !diagContiene("no existe") {
		t.Fatalf("imageNamed: ausente = 0x%X diag-no-existe=%v", m.Registros.R[0], diagContiene("no existe"))
	}
	enviarMensajeHLE(t, m, 0x6001, "imageNamed:", nsDe("mal.png"), 0, 0)
	if m.Registros.R[0] != 0 || !diagContiene("corrupto") {
		t.Fatalf("imageNamed: corrupto = 0x%X diag-corrupto=%v", m.Registros.R[0], diagContiene("corrupto"))
	}

	// NSData desde memoria -> imageWithData:.
	const dirDatos = 0x9200
	for i, b := range pngBytes {
		m.Memoria.Escribir8(dirDatos+uint32(i), b)
	}
	enviarMensajeHLE(t, m, 0x6002, "dataWithBytes:length:", dirDatos, uint32(len(pngBytes)), 0)
	ndObj := m.Registros.R[0]
	if ndObj == 0 || len(m.HLE.DatosND[ndObj]) != len(pngBytes) {
		t.Fatalf("dataWithBytes:length: = 0x%X (%d bytes)", ndObj, len(m.HLE.DatosND[ndObj]))
	}
	enviarMensajeHLE(t, m, 0x6001, "imageWithData:", ndObj, 0, 0)
	if m.Registros.R[0] == 0 || m.HLE.Imagenes[m.Registros.R[0]] == nil {
		t.Fatalf("imageWithData: = 0x%X sin imagen registrada", m.Registros.R[0])
	}
	imgDataObj := m.Registros.R[0]

	// setImage:/image sobre la vista.
	enviarMensajeHLE(t, m, 0x6000, "alloc", 0, 0, 0)
	vistaObj := m.Registros.R[0]
	enviarMensajeHLE(t, m, vistaObj, "setImage:", imgObj, 0, 0)
	vista := m.HLE.Vistas[vistaObj]
	if vista == nil || vista.Imagen == nil || vista.Imagen.Ancho != 2 {
		t.Fatalf("setImage: no asignó la imagen: %+v", vista)
	}
	enviarMensajeHLE(t, m, vistaObj, "image", 0, 0, 0)
	if m.Registros.R[0] != imgObj {
		t.Fatalf("getter image = 0x%X, esperado 0x%X", m.Registros.R[0], imgObj)
	}
	// nil limpia; desconocido deja error registrado y sin imagen.
	enviarMensajeHLE(t, m, vistaObj, "setImage:", imgDataObj, 0, 0)
	if vista.Imagen == nil {
		t.Fatal("setImage: con la imagen de NSData no asignó")
	}
	enviarMensajeHLE(t, m, vistaObj, "setImage:", 0, 0, 0)
	if vista.Imagen != nil {
		t.Fatal("setImage:nil no limpió la imagen")
	}
	enviarMensajeHLE(t, m, vistaObj, "setImage:", 0x7777, 0, 0)
	if vista.Imagen != nil || vista.ImagenError == "" {
		t.Fatalf("setImage: desconocido: Imagen=%v error=%q", vista.Imagen, vista.ImagenError)
	}
	// Getter honesto tras desconocido: nil (0), no el puntero bogus.
	enviarMensajeHLE(t, m, vistaObj, "image", 0, 0, 0)
	if m.Registros.R[0] != 0 {
		t.Fatalf("getter image tras desconocido = 0x%X, esperado 0", m.Registros.R[0])
	}

	// initWithData: válido deja la imagen en el receptor; corrupto
	// devuelve nil con Diag (como imageWithData:).
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	imgInit := m.Registros.R[0]
	enviarMensajeHLE(t, m, imgInit, "initWithData:", ndObj, 0, 0)
	if m.Registros.R[0] != imgInit || m.HLE.Imagenes[imgInit] == nil {
		t.Fatalf("initWithData: válido = 0x%X imagen=%v", m.Registros.R[0], m.HLE.Imagenes[imgInit])
	}
	const dirBasura = 0x9300
	for i := 0; i < len("basura"); i++ {
		m.Memoria.Escribir8(dirBasura+uint32(i), "basura"[i])
	}
	enviarMensajeHLE(t, m, 0x6002, "dataWithBytes:length:", dirBasura, 6, 0)
	ndMalo := m.Registros.R[0]
	enviarMensajeHLE(t, m, 0x6001, "alloc", 0, 0, 0)
	imgMala := m.Registros.R[0]
	enviarMensajeHLE(t, m, imgMala, "initWithData:", ndMalo, 0, 0)
	if m.Registros.R[0] != 0 || m.HLE.Imagenes[imgMala] != nil || !diagContiene("initWithData: corrupto") {
		t.Fatalf("initWithData: corrupto = 0x%X imagen=%v diag=%v",
			m.Registros.R[0], m.HLE.Imagenes[imgMala], diagContiene("initWithData: corrupto"))
	}
}

// TestPintarImageViewB18: la imagen 2x2 escalada al rect por bloques
// enteros (esquinas y centro exactos); sin imagen, fondo de vista.
func TestPintarImageViewB18(t *testing.T) {
	const winObj, ivObj = 0x4014, 0x4100
	mk := func(img *Imagen2D) JerarquiaVistas {
		return JerarquiaVistas{
			Pantalla:       [4]float32{0, 0, 200, 100},
			Ventana:        winObj,
			VentanaVisible: true,
			Vistas: []VistaPlana{
				{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 200, 100}, Nivel: 0, Subvistas: []uint32{ivObj}},
				{Objeto: ivObj, Clase: "UIImageView", Rect: [4]float32{20, 20, 100, 50}, Padre: winObj, Nivel: 1, Imagen: img},
			},
		}
	}
	s := &Superficie2D{Pixeles: make([]byte, 200*100*4), Ancho: 200, Alto: 100}
	PintarJerarquiaEn(s.Pixeles, 200, 100, mk(imagen2x2B18()))
	t.Logf("imagen: (20,20)=%s (119,20)=%s (20,69)=%s (119,69)=%s centro(70,45)=%s",
		hex102(s.Pixel(20, 20)), hex102(s.Pixel(119, 20)), hex102(s.Pixel(20, 69)), hex102(s.Pixel(119, 69)), hex102(s.Pixel(70, 45)))
	for _, tc := range []struct {
		x, y int
		want [4]uint8
	}{{20, 20, rojoB18}, {119, 20, verdeB18}, {20, 69, azulB18}, {119, 69, blancoB18}, {70, 45, blancoB18}} {
		if got := s.Pixel(tc.x, tc.y); got != tc.want {
			t.Fatalf("muestreo en (%d,%d) = %v, esperado %v", tc.x, tc.y, got, tc.want)
		}
	}

	// Sin imagen: fondo de vista derivado (declarado), sin muestreo.
	s2 := &Superficie2D{Pixeles: make([]byte, 200*100*4), Ancho: 200, Alto: 100}
	PintarJerarquiaEn(s2.Pixeles, 200, 100, mk(nil))
	if got := s2.Pixel(25, 25); got != ColorVista2D("UIImageView", ivObj) {
		t.Fatalf("sin imagen = %v, esperado fondo %v", got, ColorVista2D("UIImageView", ivObj))
	}
}

// TestPintarImagenRecorteB18 (condición 2): la imagen parcial fuera del
// viewport de un scroll ancestro y fuera del buffer no escribe fuera de
// rect∩clip∩buffer (barrido completo de píxeles de la imagen).
func TestPintarImagenRecorteB18(t *testing.T) {
	const winObj, scrObj, ivObj = 0x4014, 0x4300, 0x4100
	coloresImg := map[[4]uint8]bool{rojoB18: true, verdeB18: true, azulB18: true, blancoB18: true}
	assertSinFuera := func(s *Superficie2D, dentro func(x, y int) bool, que string) {
		t.Helper()
		for y := 0; y < s.Alto; y++ {
			for x := 0; x < s.Ancho; x++ {
				if coloresImg[s.Pixel(x, y)] && !dentro(x, y) {
					t.Fatalf("%s: píxel de imagen en (%d,%d) fuera de lo permitido", que, x, y)
				}
			}
		}
	}

	// Scroll (20,20,100,100) con offset (80,40): la imagen en contenido
	// (90,50,80,40) queda efectiva en (10,10,80,40) — recortada por el
	// viewport (20..120, 20..120) a la izquierda y arriba.
	jScroll := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 200, 200},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 200, 200}, Nivel: 0, Subvistas: []uint32{scrObj}},
			{Objeto: scrObj, Clase: "UIScrollView", Rect: [4]float32{20, 20, 100, 100}, Padre: winObj, Nivel: 1,
				ContentAncho: 400, ContentAlto: 400, ContentOffsetX: 80, ContentOffsetY: 40, ScrollHabilitado: true,
				Subvistas: []uint32{ivObj}},
			{Objeto: ivObj, Clase: "UIImageView", Rect: [4]float32{90, 50, 80, 40}, Padre: scrObj, Nivel: 2, Imagen: imagen2x2B18()},
		},
	}
	s := &Superficie2D{Pixeles: make([]byte, 200*200*4), Ancho: 200, Alto: 200}
	PintarJerarquiaEn(s.Pixeles, 200, 200, jScroll)
	// Dentro de la intersección: (25,25) muestrea src (0,0) = rojo.
	if got := s.Pixel(25, 25); got != rojoB18 {
		t.Fatalf("dentro del viewport (25,25) = %v, esperado rojo %v", got, rojoB18)
	}
	assertSinFuera(s, func(x, y int) bool {
		return x >= 20 && x < 120 && y >= 20 && y < 120
	}, "scroll")
	t.Logf("recorte-scroll: rojo(25,25)=%s", hex102(s.Pixel(25, 25)))

	// Fuera del buffer: rect que desborda por la derecha/abajo pintado en
	// un buffer de 100x100: muestra hasta el borde sin escribir fuera.
	jBorde := JerarquiaVistas{
		Pantalla:       [4]float32{0, 0, 100, 100},
		Ventana:        winObj,
		VentanaVisible: true,
		Vistas: []VistaPlana{
			{Objeto: winObj, Clase: "UIWindow", Rect: [4]float32{0, 0, 100, 100}, Nivel: 0, Subvistas: []uint32{ivObj}},
			{Objeto: ivObj, Clase: "UIImageView", Rect: [4]float32{80, 80, 100, 100}, Padre: winObj, Nivel: 1, Imagen: imagen2x2B18()},
		},
	}
	sb := &Superficie2D{Pixeles: make([]byte, 100*100*4), Ancho: 100, Alto: 100}
	PintarJerarquiaEn(sb.Pixeles, 100, 100, jBorde)
	if got := sb.Pixel(85, 85); got != rojoB18 {
		t.Fatalf("borde del buffer (85,85) = %v, esperado rojo %v", got, rojoB18)
	}
	if got := sb.Pixel(99, 99); got != rojoB18 {
		t.Fatalf("esquina del buffer (99,99) = %v, esperado rojo %v (src 0,0)", got, rojoB18)
	}
	t.Logf("recorte-buffer: (85,85)=%s (99,99)=%s", hex102(sb.Pixel(85, 85)), hex102(sb.Pixel(99, 99)))
}
