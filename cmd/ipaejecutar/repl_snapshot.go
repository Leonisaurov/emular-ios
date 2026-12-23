package main

// Comandos del REPL para snapshots del emulador y reproducción de entradas.
//
//	snapshot save|load|list|delete|info [nombre]
//	replay grabar|parar|guardar|lista|borrar|reproducir [nombre]
//
// Los snapshots se guardan en memoria y, si hay directorio (IOS_SNAPSHOT_DIR o
// ~/Develop/.tmp/emular-snapshots), también en disco con formato versionado.
// Las secuencias de entradas se guardan como JSON en el mismo directorio.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nucleo/maquina"
)

// entradaReplay es una entrada del usuario registrada en un paso relativo.
type entradaReplay struct {
	Paso    uint64 `json:"paso"`
	Comando string `json:"comando"`
}

var (
	snapshotsMemoria = map[string][]byte{}
	replaySecuencias = map[string][]entradaReplay{}
	replayEntradas   []entradaReplay
	replayGrabando   bool
	replayBase       uint64
	replayProg       []entradaReplay
	replayEnCurso    bool
	replayFin        uint64
)

func dirSnapshots() string {
	if d := os.Getenv("IOS_SNAPSHOT_DIR"); d != "" {
		return d
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, "Develop", ".tmp", "emular-snapshots")
	}
	return ""
}

func rutaSnapshot(nombre, ext string) string {
	dir := dirSnapshots()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, nombre+ext)
}

// ejecutarEntrada aplica un comando de entrada del usuario (la misma vía que
// usaría el REPL) y devuelve el texto normalizado para un replay.
func ejecutarEntrada(m *maquina.Maquina, campos []string) (string, bool) {
	switch campos[0] {
	case "acel":
		if len(campos) < 3 {
			return "", false
		}
		x, errX := strconv.ParseFloat(campos[1], 64)
		y, errY := strconv.ParseFloat(campos[2], 64)
		if errX != nil || errY != nil {
			return "", false
		}
		z := -math.Sqrt(math.Max(0, 1-x*x-y*y))
		if len(campos) > 3 {
			if v, err := strconv.ParseFloat(campos[3], 64); err == nil {
				z = v
			}
		}
		m.AcelX, m.AcelY, m.AcelZ = float32(x), float32(y), float32(z)
		return fmt.Sprintf("acel %v %v %v", m.AcelX, m.AcelY, m.AcelZ), true
	case "toque":
		if len(campos) < 2 {
			return "", false
		}
		var x, y float32
		if _, err := fmt.Sscanf(campos[1], "%f,%f", &x, &y); err != nil {
			return "", false
		}
		_ = m.EnviarToque(x, y)
		return fmt.Sprintf("toque %v,%v", x, y), true
	case "inicio", "movimiento":
		if len(campos) < 2 {
			return "", false
		}
		var x, y float32
		if _, err := fmt.Sscanf(campos[1], "%f,%f", &x, &y); err != nil {
			return "", false
		}
		if campos[0] == "inicio" {
			_ = m.EnviarToqueInicio(x, y)
		} else {
			_ = m.EnviarToqueMovimiento(x, y)
		}
		return fmt.Sprintf("%s %v,%v", campos[0], x, y), true
	case "click":
		indice := uint32(0)
		if len(campos) > 1 {
			if v, err := strconv.ParseUint(campos[1], 10, 32); err == nil {
				indice = uint32(v)
			}
		}
		m.PedirClicAlerta(indice)
		return fmt.Sprintf("click %d", indice), true
	case "accion":
		if len(campos) < 2 {
			return "", false
		}
		m.PedirAccion(campos[1])
		return "accion " + campos[1], true
	case "pad":
		if len(campos) < 3 {
			return "", false
		}
		var x, y float32
		if _, err := fmt.Sscanf(campos[1]+" "+campos[2], "%f %f", &x, &y); err != nil {
			return "", false
		}
		padX, padY = x, y
		if padBegan {
			_ = m.EnviarToqueMovimiento(x, y)
		} else {
			_ = m.EnviarToqueInicio(x, y)
			padBegan = true
		}
		return fmt.Sprintf("pad %v %v", x, y), true
	case "padfin":
		if padBegan {
			_ = m.EnviarToque(padX, padY)
			padBegan = false
		}
		return "padfin", true
	}
	return "", false
}

// ejecutarReplayProg aplica las entradas programadas del replay en pasos de
// MÁQUINA (m.Pasos), no del bucle: el índice del bucle puede desfasarse de los
// pasos ejecutados. Devuelve true si el replay acaba de terminar, para que el
// bucle devuelva el control al REPL sin ejecutar un paso más.
func ejecutarReplayProg(m *maquina.Maquina, i int, hasta *uint64) bool {
	for len(replayProg) > 0 && m.Pasos >= replayProg[0].Paso {
		e := replayProg[0]
		replayProg = replayProg[1:]
		if e.Comando == "fin" {
			continue
		}
		campos := strings.Fields(e.Comando)
		if len(campos) == 0 {
			continue
		}
		if _, ok := ejecutarEntrada(m, campos); ok {
			fmt.Printf("REPLAY aplicada=%q paso=%d\n", e.Comando, m.Pasos)
		} else {
			fmt.Printf("REPLAY no-aplicable=%q paso=%d\n", e.Comando, m.Pasos)
		}
	}
	if replayEnCurso && len(replayProg) == 0 && m.Pasos >= replayFin {
		replayEnCurso = false
		*hasta = uint64(i)
		return true
	}
	return false
}

func listarDirectorio(dir, ext string) []string {
	if dir == "" {
		return nil
	}
	entradas, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var nombres []string
	for _, e := range entradas {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ext) {
			nombres = append(nombres, strings.TrimSuffix(e.Name(), ext))
		}
	}
	sort.Strings(nombres)
	return nombres
}

// guardarBlob guarda un snapshot en memoria y, si corresponde, en disco.
func guardarBlob(nombre string, blob []byte, soloMemoria bool) {
	snapshotsMemoria[nombre] = blob
	ruta := rutaSnapshot(nombre, ".snap")
	if ruta != "" && !soloMemoria {
		if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err == nil {
			if err := os.WriteFile(ruta, blob, 0o644); err != nil {
				fmt.Printf("REPL snapshot save disco-error=%v\n", err)
			} else {
				fmt.Printf("REPL snapshot save disco=%s\n", ruta)
			}
		}
	}
	info, _ := maquina.LeerInfoSnapshot(blob)
	fmt.Printf("REPL snapshot save=%s bytes=%d pasos=%d huella=%s\n", nombre, len(blob), info.Pasos, info.Huella)
}

// replSnapshot atiende los comandos snapshot …; devuelve false si el verbo no
// es suyo. paso es el índice del bucle, que se reajusta al del snapshot
// restaurado para que los guiones por paso sigan alineados.
func replSnapshot(m *maquina.Maquina, campos []string, paso *int, hasta *uint64) bool {
	if campos[0] != "snapshot" {
		return false
	}
	if len(campos) < 2 {
		fmt.Println("REPL snapshot: falta el verbo (save|load|list|delete|info)")
		return true
	}
	nombre := ""
	if len(campos) > 2 {
		nombre = campos[2]
	}
	switch campos[1] {
	case "save":
		if nombre == "" {
			fmt.Println("REPL snapshot save: falta el nombre")
			return true
		}
		blob, err := m.CapturarSnapshot()
		if err != nil {
			fmt.Printf("REPL snapshot save error=%v\n", err)
			return true
		}
		// `snapshot save N mem` no toca el disco: para experimentos que se
		// comparan y descartan dentro del mismo proceso.
		guardarBlob(nombre, blob, len(campos) > 3 && campos[3] == "mem")
	case "savecond":
		// `snapshot savecond N nivel level1 [mem]` o
		// `snapshot savecond N 0xDIR 0xVALOR [mem]`: guarda el PRIMER estado
		// que cumple la condición (condicionales en `run` no hay y el
		// checkpoint debe salir de una ejecución legítima, sin pasarse).
		if len(campos) < 4 {
			fmt.Println("REPL snapshot savecond: falta nombre, campo o valor")
			return true
		}
		if _, existe := snapshotsMemoria[nombre]; existe {
			return true
		}
		if ruta := rutaSnapshot(nombre, ".snap"); ruta != "" {
			if _, err := os.Stat(ruta); err == nil {
				return true
			}
		}
		cumple := false
		if campos[3] == "nivel" {
			if dir, ok := m.Simbolo("_currentlevel"); ok {
				texto := leerTextoPRUEBA(func(d uint32) byte { return m.Memoria.Leer8(d) }, m.Memoria.Leer32(dir))
				cumple = texto == campos[4]
			}
		} else if dir, err := strconv.ParseUint(strings.TrimPrefix(campos[3], "0x"), 16, 32); err == nil {
			if v, err := strconv.ParseUint(strings.TrimPrefix(campos[4], "0x"), 0, 32); err == nil {
				cumple = m.Memoria.Leer32(uint32(dir)) == uint32(v)
			}
		}
		if !cumple {
			return true
		}
		blob, err := m.CapturarSnapshot()
		if err != nil {
			fmt.Printf("REPL snapshot savecond error=%v\n", err)
			return true
		}
		guardarBlob(nombre, blob, len(campos) > 5 && campos[5] == "mem")
	case "load":
		blob, ok := snapshotsMemoria[nombre]
		if !ok {
			if ruta := rutaSnapshot(nombre, ".snap"); ruta != "" {
				if datos, err := os.ReadFile(ruta); err == nil {
					blob, ok = datos, true
				}
			}
		}
		if !ok {
			fmt.Printf("REPL snapshot load: no existe %q\n", nombre)
			return true
		}
		info, err := m.RestaurarSnapshot(blob)
		if err != nil {
			fmt.Printf("REPL snapshot load error=%v\n", err)
			return true
		}
		*paso = int(m.Pasos)
		*hasta = uint64(*paso)
		fmt.Printf("REPL snapshot load=%s pasos=%d tiempo=%d huella=%s\n", nombre, info.Pasos, info.TiempoEmulado, info.Huella)
	case "list":
		vistos := map[string]bool{}
		var nombres []string
		for n := range snapshotsMemoria {
			nombres = append(nombres, n)
			vistos[n] = true
		}
		for _, n := range listarDirectorio(dirSnapshots(), ".snap") {
			if !vistos[n] {
				nombres = append(nombres, n)
			}
		}
		sort.Strings(nombres)
		if len(nombres) == 0 {
			fmt.Println("REPL snapshot list: vacío")
		}
		for _, n := range nombres {
			origen := "disco"
			var info maquina.InfoSnapshot
			if blob, ok := snapshotsMemoria[n]; ok {
				origen = "memoria"
				info, _ = maquina.LeerInfoSnapshot(blob)
			} else if datos, err := os.ReadFile(rutaSnapshot(n, ".snap")); err == nil {
				info, _ = maquina.LeerInfoSnapshot(datos)
			}
			fmt.Printf("REPL snapshot %s origen=%s pasos=%d tiempo=%d bytes=%d huella=%s\n",
				n, origen, info.Pasos, info.TiempoEmulado, info.Bytes, info.Huella)
		}
	case "delete":
		delete(snapshotsMemoria, nombre)
		borrado := false
		if ruta := rutaSnapshot(nombre, ".snap"); ruta != "" {
			if err := os.Remove(ruta); err == nil {
				borrado = true
			}
		}
		fmt.Printf("REPL snapshot delete=%s disco=%v\n", nombre, borrado)
	case "info":
		blob, ok := snapshotsMemoria[nombre]
		origen := "memoria"
		if !ok {
			if ruta := rutaSnapshot(nombre, ".snap"); ruta != "" {
				if datos, err := os.ReadFile(ruta); err == nil {
					blob, ok = datos, true
					origen = "disco"
				}
			}
		}
		if !ok {
			fmt.Printf("REPL snapshot info: no existe %q\n", nombre)
			return true
		}
		info, err := maquina.LeerInfoSnapshot(blob)
		if err != nil {
			fmt.Printf("REPL snapshot info error=%v\n", err)
			return true
		}
		fmt.Printf("REPL snapshot info=%s origen=%s version=%d app=%q modo=%s pasos=%d cuadros=%d tiempo=%d memoria=%d bytes=%d huella=%s\n",
			nombre, origen, info.Version, info.AppID, info.Modo, info.Pasos, info.Cuadros,
			info.TiempoEmulado, info.TamanoMemoria, info.Bytes, info.Huella)
		for k, v := range info.Config {
			fmt.Printf("REPL snapshot info config %s=%s\n", k, v)
		}
	case "diff":
		if len(campos) < 4 {
			fmt.Println("REPL snapshot diff: faltan los dos nombres")
			return true
		}
		cargar := func(n string) ([]byte, bool) {
			if blob, ok := snapshotsMemoria[n]; ok {
				return blob, true
			}
			if ruta := rutaSnapshot(n, ".snap"); ruta != "" {
				if datos, err := os.ReadFile(ruta); err == nil {
					return datos, true
				}
			}
			return nil, false
		}
		a, okA := cargar(campos[2])
		b, okB := cargar(campos[3])
		if !okA || !okB {
			fmt.Printf("REPL snapshot diff: no existe %q o %q\n", campos[2], campos[3])
			return true
		}
		diferencias, err := maquina.CompararSnapshots(a, b)
		if err != nil {
			fmt.Printf("REPL snapshot diff error=%v\n", err)
			return true
		}
		for _, d := range diferencias {
			fmt.Printf("REPL snapshot diff seccion=%s igual=%v bytesA=%d bytesB=%d primerOffset=%d\n",
				d.Nombre, d.Igual, d.BytesA, d.BytesB, d.PrimerOffset)
		}
	default:
		fmt.Printf("REPL snapshot: verbo desconocido %q\n", campos[1])
	}
	return true
}

// replReplay atiende los comandos replay …. Devuelve manejado=true si el
// verbo era suyo y lanzar=true si hay que ceder el control al bucle de
// ejecución (reproducir), igual que hace "run".
func replReplay(m *maquina.Maquina, campos []string, paso *int, hasta *uint64) (manejado, lanzar bool) {
	if campos[0] != "replay" {
		return false, false
	}
	if len(campos) < 2 {
		fmt.Println("REPL replay: falta el verbo (grabar|parar|guardar|lista|borrar|reproducir)")
		return true, false
	}
	nombre := ""
	if len(campos) > 2 {
		nombre = campos[2]
	}
	switch campos[1] {
	case "grabar":
		replayGrabando = true
		replayBase = m.Pasos
		replayEntradas = nil
		fmt.Printf("REPL replay grabando desde paso=%d\n", replayBase)
	case "parar":
		replayGrabando = false
		// Marcador final: el replay sabe hasta qué paso de máquina reproducir.
		replayEntradas = append(replayEntradas, entradaReplay{Paso: m.Pasos - replayBase, Comando: "fin"})
		fmt.Printf("REPL replay parado entradas=%d\n", len(replayEntradas)-1)
	case "guardar":
		if nombre == "" {
			fmt.Println("REPL replay guardar: falta el nombre")
			return true, false
		}
		replaySecuencias[nombre] = append([]entradaReplay(nil), replayEntradas...)
		if ruta := rutaSnapshot(nombre, ".replay"); ruta != "" {
			if datos, err := json.MarshalIndent(replayEntradas, "", " "); err == nil {
				if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err == nil {
					if err := os.WriteFile(ruta, datos, 0o644); err != nil {
						fmt.Printf("REPL replay guardar disco-error=%v\n", err)
					}
				}
			}
		}
		fmt.Printf("REPL replay guardar=%s entradas=%d\n", nombre, len(replayEntradas))
	case "lista":
		vistos := map[string]bool{}
		var nombres []string
		for n := range replaySecuencias {
			nombres = append(nombres, n)
			vistos[n] = true
		}
		for _, n := range listarDirectorio(dirSnapshots(), ".replay") {
			if !vistos[n] {
				nombres = append(nombres, n)
			}
		}
		sort.Strings(nombres)
		if len(nombres) == 0 {
			fmt.Println("REPL replay lista: vacío")
		}
		for _, n := range nombres {
			sec := replaySecuencias[n]
			if sec == nil {
				if ruta := rutaSnapshot(n, ".replay"); ruta != "" {
					if datos, err := os.ReadFile(ruta); err == nil {
						_ = json.Unmarshal(datos, &sec)
					}
				}
			}
			fmt.Printf("REPL replay %s entradas=%d\n", n, len(sec))
		}
	case "borrar":
		delete(replaySecuencias, nombre)
		borrado := false
		if ruta := rutaSnapshot(nombre, ".replay"); ruta != "" {
			if err := os.Remove(ruta); err == nil {
				borrado = true
			}
		}
		fmt.Printf("REPL replay borrar=%s disco=%v\n", nombre, borrado)
	case "reproducir":
		sec, ok := replaySecuencias[nombre]
		if !ok {
			if ruta := rutaSnapshot(nombre, ".replay"); ruta != "" {
				if datos, err := os.ReadFile(ruta); err == nil {
					if err := json.Unmarshal(datos, &sec); err == nil {
						ok = true
					}
				}
			}
		}
		if !ok {
			fmt.Printf("REPL replay reproducir: no existe %q\n", nombre)
			return true, false
		}
		base := m.Pasos
		replayProg = nil
		for _, e := range sec {
			replayProg = append(replayProg, entradaReplay{Paso: base + e.Paso, Comando: e.Comando})
		}
		replayFin = base
		if len(replayProg) > 0 {
			replayFin = replayProg[len(replayProg)-1].Paso
		}
		replayEnCurso = true
		*hasta = ^uint64(0)
		fmt.Printf("REPL replay reproducir=%s entradas=%d base=%d fin=%d\n", nombre, len(sec), base, replayFin)
		// Aplica ya las entradas que vencen en el paso actual: la primera
		// entrada de la grabación se aplicó antes de ejecutar este mismo paso.
		if ejecutarReplayProg(m, *paso, hasta) {
			return true, false
		}
		return true, true
	default:
		fmt.Printf("REPL replay: verbo desconocido %q\n", campos[1])
	}
	return true, false
}
