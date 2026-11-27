package platform

import "testing"

func TestVocabularioDeCategorias(t *testing.T) {
	esperadas := []string{
		"SB", "CPU", "MMU", "DYLD", "WASI", "DEMO", "GPU", "SYS",
		"ESTADO", "TICK", "CICLOS", "APP", "BUNDLE", "READOUT",
	}
	for _, c := range esperadas {
		if !CategoriaConocida(c) {
			t.Errorf("CategoriaConocida(%q) = false, quiere true", c)
		}
	}
	for _, c := range []string{"", "sb", "DESCONOCIDA", "APP "} {
		if CategoriaConocida(c) {
			t.Errorf("CategoriaConocida(%q) = true, quiere false", c)
		}
	}
}

func TestConstantesDelContrato(t *testing.T) {
	pares := []struct{ obtenido, esperado string }{
		{CategoriaArranque, "SB"},
		{CategoriaCPU, "CPU"},
		{CategoriaMMU, "MMU"},
		{CategoriaDyld, "DYLD"},
		{CategoriaWASI, "WASI"},
		{CategoriaDemo, "DEMO"},
		{CategoriaGPU, "GPU"},
		{CategoriaSistema, "SYS"},
		{CategoriaEstado, "ESTADO"},
		{CategoriaTick, "TICK"},
		{CategoriaCiclos, "CICLOS"},
		{CategoriaApp, "APP"},
		{CategoriaBundle, "BUNDLE"},
		{CategoriaAppLectura, "READOUT"},
	}
	for _, par := range pares {
		if par.obtenido != par.esperado {
			t.Errorf("constante %q no coincide con el vocabulario %q", par.obtenido, par.esperado)
		}
	}
}
