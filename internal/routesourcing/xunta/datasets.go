package xunta

import (
	"slices"
	"strings"
)

const (
	portalRoot = "https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/"
	fileRoot   = "https://www.caminodesantiago.gal/documents/17639/"
	kmzPath    = "/001/descarga-directa-ficheiro.kmz"
)

// Datasets lists the admitted Xunta datasets in processing order.
var Datasets = []string{"0004", "0049", "0076", "0255", "0256", "0258", "0259", "0390", "0391"}

// source pins the verified distribution of one dataset. Page is the canonical
// portal page and provenance URL; pageAlias and file are the only accepted
// redirect targets of the page and of its KMZ download. inventories maps the
// exact description paragraphs to the stage codes they enumerate; a dataset
// without one never proves an absence. reference holds every code whose
// absence a recognized inventory can accredit.
type source struct {
	page, pageAlias, download, file string
	inventories                     []inventoryText
	reference                       []string
}

type inventoryText struct {
	paragraphs []string
	codes      []string
}

func newSource(code, slug, alias, file string, inventories ...inventoryText) source {
	page := portalRoot + code + "/" + slug
	download := page + kmzPath
	if alias != "" {
		download = portalRoot + code + "/" + alias + kmzPath
	}
	s := source{page: page, download: download, file: fileRoot + file, inventories: inventories}
	if alias != "" {
		s.pageAlias = portalRoot + code + "/" + alias
	}
	for _, inventory := range inventories {
		for _, c := range inventory.codes {
			if !slices.Contains(s.reference, c) {
				s.reference = append(s.reference, c)
			}
		}
	}
	return s
}

const (
	descriptionHead    = "Ficheiro KMZ, achegado por Turismo de Galicia, que contén información xeográfica das "
	descriptionHeadAlt = "Ficheiro KMZ de Turismo de Galicia que contén información xeoposicionada das "
)

var (
	ingles = descriptionHead + "etapas nas que se divide a ruta (non oficial) do camiño Inglés. " +
		"Pola súa variante de Ferrol, as etapas son Ferrol-Neda, Neda-Miño e Miño-Bruma, mentres que pola variante de A Coruña a etapa discorre entre esta e Bruma. " +
		"A partir de aquí o Camiño unifícase "
	sources = map[string]source{
		"0004": newSource("0004", "ruta-camino-frances", "", "878742/CFR.kmz"),
		"0049": newSource("0049", "ruta-del-camino-ingles", "ruta-camino-ingles", "872309/CIN.kmz",
			inventoryText{
				paragraphs: []string{ingles + "nas etapas Bruma-Sigueiro e Sigueiro-Santiago."},
				codes:      []string{"e01", "e01v", "e02", "e03", "e04", "e05"},
			},
			inventoryText{
				paragraphs: []string{ingles + "na etapa Bruma-Sigueiro."},
				codes:      []string{"e01", "e01v", "e02", "e03", "e04"},
			}),
		"0076": newSource("0076", "ruta-camino-primitivo", "", "881843/CPR.kmz"),
		"0255": newSource("0255", "ruta-camino-fisterra-muxia", "", "992627/CFM.kmz"),
		"0256": newSource("0256", "ruta-camino-portugues", "", "882662/CPO.kmz", inventoryText{
			paragraphs: []string{descriptionHead + "6 etapas nas que se divide a ruta (non oficial) do camiño Portugués: " +
				"Tui - O Porriño, O Porriño - Redondela, Redondela - Pontevedra, Pontevedra - Caldas de Reis, Caldas de Reis - Padrón e Padrón - Santiago."},
			codes: []string{"e01", "e02", "e03", "e04", "e05", "e06"},
		}),
		"0258": newSource("0258", "ruta-camino-sueste-via-prata", "", "909043/CVP.kmz"),
		"0259": newSource("0259", "ruta-camino-norte", "", "877118/CNO.kmz"),
		"0390": newSource("0390", "ruta-camino-inverno", "", "912240/CIV.kmz", inventoryText{
			paragraphs: []string{
				descriptionHead + "etapas nas que se divide a ruta (non oficial) do Camiño de Inverno.",
				"Divídese nas seguintes etapas: As Médulas-O Barco de Valdeorras, O Barco de Valdeorras-A Rúa, A Rúa-Quiroga, " +
					"Quiroga-Monforte de Lemos, Monforte de Lemos-Chantada, Chantada-Rodeiro, Rodeiro-Bendoiro, Bendoiro-Outeiro e Outeiro-Santiago de Compostela",
			},
			codes: []string{"e01", "e02", "e03", "e04", "e05", "e06", "e07", "e08", "e09"},
		}),
		"0391": newSource("0391", "ruta-camino-portugues-costa", "", "901304/CPC.kmz"),
	}
)

// DatasetURL returns the canonical portal page of an admitted dataset, or ""
// for any other code.
func DatasetURL(code string) string {
	return sources[code].page
}

// inventory returns the stage codes that the description paragraphs
// enumerate. ok is false when the text is not a recognized enumeration, which
// leaves the dataset without an inventory to compare.
func (s source) inventory(paragraphs []string) (codes []string, ok bool) {
	for _, text := range s.inventories {
		if slices.Equal(text.paragraphs, paragraphs) {
			return text.codes, true
		}
	}
	return nil, false
}

// touristRoute reports whether the description qualifies the route as
// unofficial, the only character this synchronization can assign.
func touristRoute(paragraphs []string) bool {
	if len(paragraphs) == 0 {
		return false
	}
	first := paragraphs[0]
	hasHead := strings.HasPrefix(first, descriptionHead) || strings.HasPrefix(first, descriptionHeadAlt)
	return hasHead && strings.Contains(first, " ruta (non oficial) ")
}
