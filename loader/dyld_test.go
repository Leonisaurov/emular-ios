package loader

import (
	"testing"

	"nucleo/core"
)

func TestProveedorHLE(t *testing.T) {
	servicio, ok := ProveedorHLE("_NSLog")
	if !ok || servicio.Servicio != core.SvcNSLog || servicio.Proveedor != "Foundation" {
		t.Fatalf("_NSLog -> %+v (ok=%v)", servicio, ok)
	}
	if _, ok := ProveedorHLE("_SimboloInexistente"); ok {
		t.Fatal("un símbolo desconocido no debe tener proveedor")
	}
}

func TestResolverDyld(t *testing.T) {
	resoluciones := ResolverDyld([]string{
		"_objc_msgSend", "_NSLog", "_SimboloInexistente", "_NSLog",
	})
	if len(resoluciones) != 3 {
		t.Fatalf("resoluciones = %+v", resoluciones)
	}
	// Orden determinista por nombre y sin duplicados.
	if resoluciones[0].Nombre != "_NSLog" || resoluciones[1].Nombre != "_SimboloInexistente" ||
		resoluciones[2].Nombre != "_objc_msgSend" {
		t.Fatalf("orden = %+v", resoluciones)
	}
	if !resoluciones[0].Resuelta || resoluciones[0].Proveedor != "Foundation" || resoluciones[0].Servicio != core.SvcNSLog {
		t.Fatalf("_NSLog = %+v", resoluciones[0])
	}
	if resoluciones[1].Resuelta {
		t.Fatalf("símbolo desconocido marcado como resuelto: %+v", resoluciones[1])
	}
	if !resoluciones[2].Resuelta || resoluciones[2].Servicio != core.SvcObjcMsgSend {
		t.Fatalf("_objc_msgSend = %+v", resoluciones[2])
	}
}

func TestImagenConservaIndefinidos(t *testing.T) {
	var cargador Cargador
	img, err := cargador.Cargar(machoDePrueba())
	if err != nil {
		t.Fatalf("Cargar: %v", err)
	}
	if len(img.Indefinidos) != 1 || img.Indefinidos[0] != "_NSLog" {
		t.Fatalf("indefinidos = %+v", img.Indefinidos)
	}
	resoluciones := ResolverDyld(img.Indefinidos)
	if len(resoluciones) != 1 || !resoluciones[0].Resuelta {
		t.Fatalf("resolución = %+v", resoluciones)
	}
}
