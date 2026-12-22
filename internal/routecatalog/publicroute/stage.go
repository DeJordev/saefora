package publicroute

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// stageProvider is the only source whose records are stages of a Camiño, each
// keyed {dataset}/{stage}.
const stageProvider = "xunta"

// caminos names the Camiño each stage dataset describes, by dataset code.
var caminos = map[string]string{
	"0004": "frances",
	"0049": "ingles",
	"0076": "primitivo",
	"0255": "fisterra_muxia",
	"0256": "portugues",
	"0258": "sueste_via_da_prata",
	"0259": "norte",
	"0390": "inverno",
	"0391": "portugues_da_costa",
}

// particles stay in lowercase inside a place name.
var particles = []string{"de", "do", "da", "dos", "das", "del"}

// NewSyncedText returns the public text of the source record that provider
// identifies by key. A stage of a Camiño gets a readable DisplayName and the
// Camiño of its dataset; any other name is displayed as its source gives it.
func NewSyncedText(name SourceName, provider, key string, descriptionGL *string) SyncedText {
	text := SyncedText{Name: name, DisplayName: name.Text, DescriptionGL: descriptionGL}
	if provider == stageProvider {
		dataset, _, _ := strings.Cut(key, "/")
		text.DisplayName = stageName(name.Text)
		text.Camino = caminos[dataset]
	}
	return text
}

// stageName turns a file-like stage name such as A_RÚA-QUIROGA into its
// places, A Rúa – Quiroga. It only changes case, separators and spaces.
func stageName(name string) string {
	places := strings.Split(strings.ReplaceAll(name, "_", " "), "-")
	for i, place := range places {
		places[i] = placeName(place)
	}
	return strings.Join(places, " – ")
}

func placeName(place string) string {
	words := strings.Fields(strings.ToLower(place))
	for i, word := range words {
		if i > 0 && slices.Contains(particles, word) {
			continue
		}
		first, size := utf8.DecodeRuneInString(word)
		words[i] = string(unicode.ToUpper(first)) + word[size:]
	}
	return strings.Join(words, " ")
}
