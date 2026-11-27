// ipaejecutar carga un IPA obtenido legalmente desde una ruta externa y
// intenta ejecutarlo con el motor del proyecto. Nunca copia el binario al
// repositorio ni elude protecciones: si el ejecutable está cifrado, el
// cargador lo rechaza o la ejecución se detiene con error explícito.
//
// Uso: go run ./cmd/ipaejecutar <ruta.ipa> [pasos]
package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"

	"nucleo/cpu"
	"nucleo/loader"
	"nucleo/maquina"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "uso: ipaejecutar <ruta.ipa> [pasos]")
		os.Exit(2)
	}
	pasos := 10000
	if len(os.Args) > 2 {
		if n, err := strconv.Atoi(os.Args[2]); err == nil && n > 0 {
			pasos = n
		}
	}
	datos, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "leer IPA: %v\n", err)
		os.Exit(1)
	}
	info, err := loader.LeerIPA(datos)
	if err != nil {
		fmt.Fprintf(os.Stderr, "LeerIPA: %v\n", err)
		os.Exit(1)
	}
	img, err := loader.CargarMachO(info.Binario)
	if err != nil {
		fmt.Fprintf(os.Stderr, "CargarMachO: %v\n", err)
		os.Exit(1)
	}
	var fin uint64
	for dir, segmento := range img.Segmentos {
		if uint64(dir)+uint64(len(segmento)) > fin {
			fin = uint64(dir) + uint64(len(segmento))
		}
	}
	tamano := uint32(fin + 0x10000)
	if tamano < 0x10000 {
		tamano = 0x10000
	}

	m := maquina.Nueva(tamano)
	if err := m.Cargar(datos); err != nil {
		fmt.Fprintf(os.Stderr, "cargar en máquina: %v\n", err)
		os.Exit(1)
	}
	antes := m.Instantanea()
	fmt.Printf("bundle=%s arquitectura=%s entrada=0x%X memoria=%d simbolos=%d resueltas=%d/%d dependencias=%d punteros=%d\n",
		info.Bundle, info.Arquitectura, img.Entrada, tamano, len(img.Simbolos),
		antes.Resueltas, len(antes.Resoluciones), len(antes.Dependencias), len(img.Punteros))

	err = nil
	for i := 0; i < 24; i++ {
		pc := m.Registros.R[15]
		op := m.Memoria.Leer32(pc)
		fmt.Printf("inicio[%02d]=0x%08X op=0x%08X %s\n", i, pc, op, cpu.Desensamblar(op, false))
		if err = m.Paso(); err != nil || m.Instantanea().Terminada {
			break
		}
	}
	// Reiniciamos para ejecutar la cuenta completa con la traza de saltos.
	if err := m.Reiniciar(); err != nil {
		fmt.Fprintln(os.Stderr, "reiniciar:", err)
		os.Exit(1)
	}
	type pasoInfo struct {
		pc, op, r12, lr, sp uint32
	}
	var ultimos []pasoInfo
	traza := make([]uint32, 0, 24)
	var saltos []uint32
	anterior := m.Registros.R[15]
	for i := 0; i < pasos; i++ {
		pc := m.Registros.R[15]
		if pc == 0x47F8 {
			fmt.Printf("pila LDM sp=0x%X valores=", m.Registros.R[13])
			for k := uint32(0); k < 20; k += 4 {
				fmt.Printf("0x%08X ", m.Memoria.Leer32(m.Registros.R[13]+k))
			}
			fmt.Printf(" lr=0x%X\n", m.Registros.R[14])
		}
		ultimos = append(ultimos, pasoInfo{pc, m.Memoria.Leer32(pc), m.Registros.R[12], m.Registros.R[14], m.Registros.R[13]})
		if len(ultimos) > 400 {
			ultimos = ultimos[1:]
		}
		if pc != anterior+4 {
			saltos = append(saltos, anterior)
		}
		anterior = pc
		traza = append(traza, pc)
		if len(traza) > 24 {
			traza = traza[1:]
		}
		if err = m.Paso(); err != nil {
			break
		}
		if m.Instantanea().Terminada {
			break
		}
	}
	{
		if len(ultimos) > 30 {
			ultimos = ultimos[len(ultimos)-30:]
		}
		for i, p := range ultimos {
			fmt.Printf("ultimo[%02d] pc=0x%08X op=0x%08X r0=0x%08X r12=0x%08X lr=0x%08X\n",
				i, p.pc, p.op, 0, p.r12, p.lr)
		}
	}
	for i, pc := range saltos {
		if i < len(saltos)-5 {
			continue
		}
		op := m.Memoria.Leer32(pc)
		fmt.Printf("salto[%d]=0x%08X op=0x%08X %s\n", i, pc, op, cpu.Desensamblar(op, false))
	}
	snap := m.Instantanea()
	for i, pc := range traza {
		op := m.Memoria.Leer32(pc)
		fmt.Printf("traza[-%d]=0x%08X op=0x%08X %s\n", len(traza)-i, pc, op, cpu.Desensamblar(op, false))
	}
	simbolo := simboloCercano(img.Simbolos, uint32(m.Registros.R[15]))
	pc := m.Registros.R[15]
	opcode := uint32(0)
	if pc+4 <= m.Memoria.Tamano() {
		opcode = m.Memoria.Leer32(pc)
	}
	dec := (&cpu.Decodificador{}).Decodificar(opcode)
	opAnterior := uint32(0)
	if pc >= 4 {
		opAnterior = m.Memoria.Leer32(pc - 4)
	}
	causa := "otra"
	if opAnterior == 0xFEEDFACE || opAnterior == 0xCEFAEDFE || opcode == 0xFEEDFACE || opcode == 0xCEFAEDFE {
		causa = "salto-indirecto-a-cabecera-macho"
	} else if err != nil && err.Error() == "instrucción no implementada" {
		causa = "opcode-no-soportado"
	}
	fmt.Printf("opAnterior=0x%08X desc=%s causa=%s\n", opAnterior, cpu.Desensamblar(opAnterior, false), causa)
	fmt.Printf("HLE llamadas=%v GL=%v selectores=%v objetos=%d UI=%v\n",
		m.HLE.Llamadas, m.HLE.GLPunteros, m.HLE.Selectores, len(m.HLE.Objetos), m.HLE.UIActiva)
	fmt.Printf("pasos=%d pc=0x%08X opcode=0x%08X desc=%s valida=%v motivo=%s modo64=%v simbolo=%s estado=%s error=%v terminada=%v svcs=%d enlazadas=%d\n",
		snap.Pasos, pc, opcode, cpu.Desensamblar(opcode, false), dec.Valida, dec.Motivo, snap.Modo, simbolo, snap.Estado, snap.Error, snap.Terminada,
		len(m.SVCs), len(snap.Ligadas))
	eventos := snap.Eventos
	desde := len(eventos) - 8
	if desde < 0 {
		desde = 0
	}
	for i := desde; i < len(eventos); i++ {
		fmt.Printf("evento [%s] %s\n", eventos[i].Categoria, eventos[i].Mensaje)
	}
	if err != nil {
		fmt.Println("resultado=detenido")
		return
	}
	fmt.Println("resultado=en-ejecucion")
}

func simboloCercano(simbolos map[string]uint32, pc uint32) string {
	type par struct {
		nombre string
		dir    uint32
	}
	lista := make([]par, 0, len(simbolos))
	for nombre, dir := range simbolos {
		lista = append(lista, par{nombre, dir})
	}
	sort.Slice(lista, func(i, j int) bool { return lista[i].dir < lista[j].dir })
	mejor := "?"
	for _, candidato := range lista {
		if candidato.dir > pc {
			break
		}
		mejor = candidato.nombre
	}
	return mejor
}
