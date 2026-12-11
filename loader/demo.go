// Package loader carga apps demo propias descritas en un JSON controlado por
// el proyecto. No interpreta Mach-O: es el formato mínimo acordado para
// ejercitar la capa de carga antes de admitir IPA de terceros.
package loader

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Errores del cargador. Se distinguen con errors.Is y llevan contexto en el
// mensaje (campo, dirección o nombre implicado).
var (
	ErrJSONInvalido          = errors.New("JSON inválido")
	ErrCampoFaltante         = errors.New("campo faltante")
	ErrHexMalFormado         = errors.New("hexadecimal mal formado")
	ErrSegmentoFueraMemoria  = errors.New("segmento que excede la memoria")
	ErrSolapamientoSegmentos = errors.New("solapamiento de segmentos")
	ErrSimboloDuplicado      = errors.New("símbolo duplicado")
)

// demoJSON refleja el formato de la demo. Los campos de texto son punteros
// para distinguir "ausente" de "cadena vacía"; simbolosJSON detecta claves
// repetidas, algo que encoding/json descartaría en un mapa ordinario.
type demoJSON struct {
	ID       *string        `json:"id"`
	Bundle   *string        `json:"bundle"`
	Version  *string        `json:"version"`
	Entry    *string        `json:"entry"`
	Modo     *string        `json:"modo"`
	Segments []segmentoJSON `json:"segments"`
	Simbolos *simbolosJSON  `json:"simbolos"`
	// Clases (B34, opcional): dirección hex -> nombre de clase ObjC
	// que el Resolver registra en el HLE (HLE.Clases) para que el
	// código de la demo pueda alocar clases UIKit por _objc_msgSend
	// (svc #7) sin trampolinas dyld. Ausente en las demos previas.
	Clases map[string]string `json:"clases"`
	// Metodos (B37, opcional): clase -> selector -> dirección hex del
	// IMP que el Resolver copia a HLE.Metodos (mismo destino que los
	// ObjCMetodos de un Mach-O), para demos con delegates reales.
	Metodos map[string]map[string]string `json:"metodos"`
}

type segmentoJSON struct {
	Addr *string `json:"addr"`
	Data *string `json:"data"`
}

type simbolosJSON map[string]string

// UnmarshalJSON decodifica el objeto de símbolos rechazando nombres repetidos.
func (s *simbolosJSON) UnmarshalJSON(datos []byte) error {
	dec := json.NewDecoder(bytes.NewReader(datos))
	apertura, err := dec.Token()
	if err != nil {
		return fmt.Errorf("%w: simbolos: %v", ErrJSONInvalido, err)
	}
	if delim, ok := apertura.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("%w: simbolos debe ser un objeto", ErrJSONInvalido)
	}

	resultado := make(simbolosJSON)
	for dec.More() {
		clave, err := dec.Token()
		if err != nil {
			return fmt.Errorf("%w: simbolos: %v", ErrJSONInvalido, err)
		}
		nombre, ok := clave.(string)
		if !ok {
			return fmt.Errorf("%w: simbolos: clave no textual", ErrJSONInvalido)
		}
		if _, existe := resultado[nombre]; existe {
			return fmt.Errorf("%w: %q", ErrSimboloDuplicado, nombre)
		}
		var valor string
		if err := dec.Decode(&valor); err != nil {
			return fmt.Errorf("%w: simbolos[%q]: %v", ErrJSONInvalido, nombre, err)
		}
		resultado[nombre] = valor
	}
	if cierre, err := dec.Token(); err != nil || cierre != json.Delim('}') {
		return fmt.Errorf("%w: simbolos sin cierre", ErrJSONInvalido)
	}

	*s = resultado
	return nil
}

// textoRequerido valida que un campo de texto esté presente y no vacío.
func textoRequerido(campo *string, nombre string) (string, error) {
	if campo == nil {
		return "", fmt.Errorf("%w: %s", ErrCampoFaltante, nombre)
	}
	if *campo == "" {
		return "", fmt.Errorf("%w: %s vacío", ErrCampoFaltante, nombre)
	}
	return *campo, nil
}

// quitarPrefijoHex acepta direcciones y datos con o sin el prefijo 0x.
func quitarPrefijoHex(texto string) string {
	if strings.HasPrefix(texto, "0x") || strings.HasPrefix(texto, "0X") {
		return texto[2:]
	}
	return texto
}

// parsearDireccion convierte una cadena hexadecimal en una dirección de 32 bits.
func parsearDireccion(texto string, campo string) (uint32, error) {
	valor := quitarPrefijoHex(texto)
	dir, err := strconv.ParseUint(valor, 16, 32)
	if err != nil {
		return 0, fmt.Errorf("%w: %s = %q: %v", ErrHexMalFormado, campo, texto, err)
	}
	return uint32(dir), nil
}

// parsearBytesHex convierte una cadena hexadecimal en bytes. Cada byte ocupa
// dos caracteres; las longitudes impares o los caracteres ajenos al alfabeto
// hexadecimal son errores.
func parsearBytesHex(texto string, campo string) ([]byte, error) {
	datos, err := hex.DecodeString(quitarPrefijoHex(texto))
	if err != nil {
		return nil, fmt.Errorf("%w: %s = %q: %v", ErrHexMalFormado, campo, texto, err)
	}
	return datos, nil
}

// Cargar interpreta los bytes de una demo y produce su imagen en memoria.
// No copia nada en memoria de la máquina: eso lo hace Aplicar.
func (c *Cargador) Cargar(datos []byte) (*Imagen, error) {
	if len(datos) == 0 {
		return nil, fmt.Errorf("%w: documento vacío", ErrJSONInvalido)
	}
	// Un IPA (ZIP) o un Mach-O de 32 bits se traducen a imagen antes de
	// aplicarse a memoria. El JSON sigue siendo la vía principal para las
	// demos propias; los binarios de terceros no se ejecutan automáticamente.
	if EsIPA(datos) {
		info, err := LeerIPA(datos)
		if err != nil {
			return nil, err
		}
		return info.AImagen()
	}
	if EsMachO(datos) {
		return CargarMachO(datos)
	}

	var doc demoJSON
	if err := json.Unmarshal(datos, &doc); err != nil {
		// UnmarshalJSON de simbolosJSON ya produce un error específico; no
		// debe quedar oculto tras el envoltorio genérico de JSON inválido.
		if errors.Is(err, ErrSimboloDuplicado) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", ErrJSONInvalido, err)
	}

	for _, campo := range []struct {
		valor  *string
		nombre string
	}{
		{doc.ID, "id"},
		{doc.Bundle, "bundle"},
		{doc.Version, "version"},
		{doc.Entry, "entry"},
	} {
		if _, err := textoRequerido(campo.valor, campo.nombre); err != nil {
			return nil, err
		}
	}
	if doc.Segments == nil {
		return nil, fmt.Errorf("%w: segments", ErrCampoFaltante)
	}
	if doc.Simbolos == nil {
		return nil, fmt.Errorf("%w: simbolos", ErrCampoFaltante)
	}

	entrada, err := parsearDireccion(*doc.Entry, "entry")
	if err != nil {
		return nil, err
	}

	// El modo es opcional para conservar el formato original de las demos.
	modo := "a32"
	if doc.Modo != nil {
		modo = strings.ToLower(strings.TrimSpace(*doc.Modo))
		if modo != "a32" && modo != "thumb16" && modo != "aarch64" {
			return nil, fmt.Errorf("%w: modo = %q (se espera a32, thumb16 o aarch64)", ErrJSONInvalido, *doc.Modo)
		}
	}

	segmentos := make(map[uint32][]byte, len(doc.Segments))
	for i, segmento := range doc.Segments {
		nombreAddr := fmt.Sprintf("segments[%d].addr", i)
		nombreData := fmt.Sprintf("segments[%d].data", i)
		textoAddr, err := textoRequerido(segmento.Addr, nombreAddr)
		if err != nil {
			return nil, err
		}
		textoData, err := textoRequerido(segmento.Data, nombreData)
		if err != nil {
			return nil, err
		}
		dir, err := parsearDireccion(textoAddr, nombreAddr)
		if err != nil {
			return nil, err
		}
		contenido, err := parsearBytesHex(textoData, nombreData)
		if err != nil {
			return nil, err
		}
		if anterior, existe := segmentos[dir]; existe {
			// Solo dos segmentos con bytes pueden solaparse. Un vacío en la
			// misma dirección no ocupa memoria y no debe borrar los datos.
			if len(anterior) > 0 && len(contenido) > 0 {
				return nil, fmt.Errorf("%w: dos segmentos con datos en 0x%X", ErrSolapamientoSegmentos, dir)
			}
			if len(contenido) == 0 {
				continue
			}
		}
		segmentos[dir] = contenido
	}

	nombres := make([]string, 0, len(*doc.Simbolos))
	for nombre := range *doc.Simbolos {
		nombres = append(nombres, nombre)
	}
	sort.Strings(nombres)
	simbolos := make(map[string]uint32, len(nombres))
	for _, nombre := range nombres {
		dir, err := parsearDireccion((*doc.Simbolos)[nombre], fmt.Sprintf("simbolos[%q]", nombre))
		if err != nil {
			return nil, err
		}
		simbolos[nombre] = dir
	}

	var clasesObjC map[uint32]string
	if len(doc.Clases) > 0 {
		clasesObjC = make(map[uint32]string, len(doc.Clases))
		for textoDir, nombreClase := range doc.Clases {
			dir, err := parsearDireccion(textoDir, "clases")
			if err != nil {
				return nil, err
			}
			if nombreClase == "" {
				return nil, fmt.Errorf("%w: clases[%q]: nombre vacío", ErrJSONInvalido, textoDir)
			}
			clasesObjC[dir] = nombreClase
		}
	}

	var metodosObjC map[string]map[string]uint32
	if len(doc.Metodos) > 0 {
		metodosObjC = make(map[string]map[string]uint32, len(doc.Metodos))
		for clase, sels := range doc.Metodos {
			if clase == "" {
				return nil, fmt.Errorf("%w: metodos: clase vacía", ErrJSONInvalido)
			}
			tabla := make(map[string]uint32, len(sels))
			for selector, textoDir := range sels {
				if selector == "" {
					return nil, fmt.Errorf("%w: metodos[%q]: selector vacío", ErrJSONInvalido, clase)
				}
				dir, err := parsearDireccion(textoDir, fmt.Sprintf("metodos[%q][%q]", clase, selector))
				if err != nil {
					return nil, err
				}
				tabla[selector] = dir
			}
			metodosObjC[clase] = tabla
		}
	}

	return &Imagen{
		Entrada:     entrada,
		Modo:        modo,
		Segmentos:   segmentos,
		Simbolos:    simbolos,
		ObjCClases:  clasesObjC,
		ObjCMetodos: metodosObjC,
	}, nil
}
