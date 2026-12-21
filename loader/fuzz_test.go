package loader

import (
	"testing"

	"nucleo/core"
)

// Frente E1: targets de fuzzing sobre las fronteras de parseo del loader.
// Todos los datos de entrada son bytes en memoria: ningún target escribe en
// disco, ejecuta código de la imagen ni necesita IPA de terceros (D3).

func FuzzLeerMachO(f *testing.F) {
	f.Add(machoDePrueba())
	f.Add(machoDePrueba()[:28]) // cabecera justa, sin órdenes
	f.Add(machoDePrueba()[:12]) // cabecera truncada
	f.Add(machoDePrueba()[:len(machoDePrueba())/2])
	f.Add([]byte("no es mach-o"))
	f.Add([]byte(nil))
	f.Fuzz(func(t *testing.T, datos []byte) {
		info, err := LeerMachO(datos)
		if err != nil {
			return
		}
		if info == nil {
			t.Fatal("LeerMachO devolvió nil sin error")
		}
		// Invariante: todo segmento aceptado debe caber en el fichero.
		for _, seg := range info.Segmentos {
			if uint64(seg.Archivo)+uint64(seg.Tamano) > uint64(len(datos)) {
				t.Fatalf("segmento %q fuera del fichero: %+v", seg.Nombre, seg)
			}
		}
		if img := info.AImagen(); img == nil {
			t.Fatal("AImagen devolvió nil")
		}
		if _, err := CargarMachO(datos); err != nil {
			t.Fatalf("CargarMachO rechazó un Mach-O que LeerMachO aceptó: %v", err)
		}
	})
}

func FuzzFAT(f *testing.F) {
	f.Add(fatMixtoDePrueba())
	f.Add(fatMixtoDePrueba()[:8])                                 // cabecera sin arquitecturas
	f.Add([]byte{0xCA, 0xFE, 0xBA, 0xBE, 0, 0, 0, 1})             // una arquitectura, sin entradas
	f.Add([]byte{0xCA, 0xFE, 0xBA, 0xBE, 0xFF, 0xFF, 0xFF, 0xFF}) // número disparatado
	f.Add(machoDePrueba())                                        // thin, no fat
	f.Add([]byte(nil))
	f.Fuzz(func(t *testing.T, datos []byte) {
		_, _, _ = SeleccionarSliceMachO(datos)
		if arq, err := ArquitecturasMachO(datos); err == nil {
			_ = SliceElegido(arq)
		}
		slice, etiqueta, err := MachOThin(datos)
		if err == nil && !EsMachO(slice) {
			t.Fatalf("MachOThin aceptó un slice que no es Mach-O (%q)", etiqueta)
		}
	})
}

func FuzzLeerIPA(f *testing.F) {
	f.Add(zipConEntradas(
		entradaZIP{"Payload/Demo.app/Demo", machoDePrueba()},
		entradaZIP{"Payload/Demo.app/Info.plist", []byte("<plist><dict><key>CFBundleIdentifier</key><string>com.demo</string></dict></plist>")},
	))
	f.Add(zipConEntradas(entradaZIP{"Payload/Demo.app/Demo", fatMixtoDePrueba()}))
	f.Add(zipConEntradas(
		entradaZIP{"Payload/Demo.app/Demo", machoDePrueba()},
		entradaZIP{"../escapado.txt", []byte("malo")},
		entradaZIP{"/etc/escapado.txt", []byte("malo")},
		entradaZIP{"Payload/Demo.app/../../fuera.txt", []byte("malo")},
	))
	f.Add(zipConEntradas(
		entradaZIP{"Payload/Demo.app/Demo", machoDePrueba()},
		entradaZIP{"Payload/Demo.app/Info.plist", bplistCiclo()},
	))
	f.Add(zipConEntradas(
		entradaZIP{"Payload/Demo.app/Demo", machoDePrueba()},
		entradaZIP{"Payload/Demo.app/Info.plist", bplistNumObjetosDesproporcionado()},
	))
	f.Add(zipConEntradas(
		entradaZIP{"Payload/Demo.app/" + string(make([]byte, 4096)) + ".app/Demo", machoDePrueba()},
	))
	f.Add([]byte("no es un zip"))
	f.Add([]byte(nil))
	f.Fuzz(func(t *testing.T, datos []byte) {
		info, err := LeerIPA(datos)
		if err == nil {
			if info == nil {
				t.Fatal("LeerIPA devolvió nil sin error")
			}
			_, _ = info.AImagen()
		}
		_, _, _ = ArquitecturasIPA(datos)
		_, _, _ = InventarioIPA(datos)
	})
}

func FuzzCargadorCargar(f *testing.F) {
	f.Add([]byte(demoValida))
	f.Add(machoDePrueba())
	f.Add(zipConEntradas(entradaZIP{"Payload/Demo.app/Demo", machoDePrueba()}))
	f.Add([]byte(`{"id":"com.nucleo.demo","bundle":"Demo.app","version":"1.0","entry":"0x8000","segments":[{"addr":"0x8000","data":"0102"},{"addr":"0x8000","data":"0304"}],"simbolos":{"s":"0x8000"}}`))
	f.Add([]byte("no es nada"))
	f.Add([]byte(nil))
	f.Fuzz(func(t *testing.T, datos []byte) {
		var cargador Cargador
		img, err := cargador.Cargar(datos)
		if err != nil {
			return
		}
		if img == nil {
			t.Fatal("Cargar devolvió nil sin error")
		}
		mem := core.NuevaMemoriaPlana(0x20000, nil)
		_ = cargador.Aplicar(img, mem, nil)
	})
}

func FuzzParsearInfoPlist(f *testing.F) {
	f.Add([]byte(`<plist><dict><key>CFBundleIdentifier</key><string>com.demo</string></dict></plist>`))
	f.Add([]byte("<key>a</key><key>b</key><key>c</key><key>d</key>"))
	f.Add(bplistValida())
	f.Add(bplistArrayLongitudExtendida())
	f.Add(bplistNumObjetosDesproporcionado())
	f.Add(bplistOffsetNegativo())
	f.Add(bplistCiclo())
	f.Add(bplistAbanicoCiclico())
	f.Add([]byte("bplist00"))
	f.Add([]byte(nil))
	f.Fuzz(func(t *testing.T, datos []byte) {
		_ = parsearInfoPlist(datos)
	})
}

func FuzzLeerRebases(f *testing.F) {
	f.Add([]byte{0x20, 0x00, 0x52, 0x00}, uint32(0), uint32(4))
	f.Add([]byte{0x60, 0xFF, 0xFF, 0xFF, 0xFF, 0x0F}, uint32(0), uint32(6))
	f.Add([]byte{0x80, 0x01, 0x01, 0x00}, uint32(0), uint32(4))
	f.Add([]byte(nil), uint32(0), uint32(0))
	f.Add([]byte{0x00}, uint32(0xFFFFFFFF), uint32(0xFFFFFFFF))
	f.Fuzz(func(t *testing.T, datos []byte, off, tamaño uint32) {
		info := &MachOInfo{Segmentos: []SegmentoMachO{{Dir: 0x1000, Tamano: uint32(len(datos))}}}
		_, _ = leerRebases(datos, off, tamaño, info)
	})
}

func FuzzLeerEnlaces(f *testing.F) {
	f.Add([]byte{0x70, 0x10, 0x40, '_', 'a', 0, 0x90, 0x00}, uint32(0), uint32(8))
	f.Add([]byte{0xC0, 0x02, 0x00}, uint32(0), uint32(3))
	f.Add([]byte(nil), uint32(0), uint32(0))
	f.Add([]byte{0x90}, uint32(0xFFFFFFFF), uint32(0xFFFFFFFF))
	f.Fuzz(func(t *testing.T, datos []byte, off, tamaño uint32) {
		info := &MachOInfo{Segmentos: []SegmentoMachO{{Dir: 0x1000, Tamano: uint32(len(datos))}}}
		_, _ = leerEnlaces(datos, off, tamaño, info, false)
		_, _ = leerEnlaces(datos, off, tamaño, info, true)
	})
}
