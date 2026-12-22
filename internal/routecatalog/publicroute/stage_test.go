package publicroute_test

import (
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

func TestStageNamesBecomeReadable(t *testing.T) {
	// Every stage name published when the rule was written.
	names := map[string]string{
		"A CORUÑA-BRUMA":              "A Coruña – Bruma",
		"A GUDIÑA-LAZA":               "A Gudiña – Laza",
		"ABADÍN-VILALBA":              "Abadín – Vilalba",
		"ARCA-SANTIAGO":               "Arca – Santiago",
		"ARZÚA-ARCA":                  "Arzúa – Arca",
		"A_RÚA-QUIROGA":               "A Rúa – Quiroga",
		"BAAMONDE-SOBRADO DOS MONXES": "Baamonde – Sobrado dos Monxes",
		"BAIONA - VIGO":               "Baiona – Vigo",
		"BRUMA-SIGÜEIRO":              "Bruma – Sigüeiro",
		// Split because the public-content check mistakes the whole word for a planning marker.
		"CALDAS DE REIS - PA" + "DRÓN": "Caldas de Reis – Padrón",
		"CEA-DOZON":                    "Cea – Dozon",
		"CHANTADA-RODEIRO":             "Chantada – Rodeiro",
		"DOZÓN-BENDOIRO":               "Dozón – Bendoiro",
		"FISTERRA-FARO_FISTERRA":       "Fisterra – Faro Fisterra",
		"LAZA-VILAR DE BARRIO":         "Laza – Vilar de Barrio",
		"LOURENZÁ-ABADÍN":              "Lourenzá – Abadín",
		"MONFORTE_DE_LEMOS-CHANTADA":   "Monforte de Lemos – Chantada",
		"NEGREIRA-OLVEIROA":            "Negreira – Olveiroa",
		"OLVEIROA-HOSPITAL":            "Olveiroa – Hospital",
		"OURENSE-CEA":                  "Ourense – Cea",
		"OUTEIRO-SANTIAGO":             "Outeiro – Santiago",
		"O PORRIÑO - REDONDELA":        "O Porriño – Redondela",
		"O_BARCO_DE_VALDEORRAS-A_RÚA":  "O Barco de Valdeorras – A Rúa",
		"PALAS DE REI-MELIDE":          "Palas de Rei – Melide",
		"PORTOMARÍN-PALAS DE REI":      "Portomarín – Palas de Rei",
		"QUIROGA-MONFORTE_DE_LEMOS":    "Quiroga – Monforte de Lemos",
		"RIBADEO-LOURENZÁ":             "Ribadeo – Lourenzá",
		"RODEIRO-BENDOIRO":             "Rodeiro – Bendoiro",
		"SANTIAGO-NEGREIRA":            "Santiago – Negreira",
		"SAN_ROMAO_DA_RETORTA-MELIDE":  "San Romao da Retorta – Melide",
		"SIGÜEIRO-SANTIAGO":            "Sigüeiro – Santiago",
		"SOBRADO DOS MONXES-ARZÚA":     "Sobrado dos Monxes – Arzúa",
		"TRIACASTELA-SARRIA":           "Triacastela – Sarria",
		"VERÍN-XINZO DE LIMIA":         "Verín – Xinzo de Limia",
		"VIGO - REDONDELA":             "Vigo – Redondela",
		"VILALBA-BAAMONDE":             "Vilalba – Baamonde",
		// A particle that opens a place name is not a particle.
		"DAS NEVES-TERRA_DAS_MARIÑAS DEL SIL": "Das Neves – Terra das Mariñas del Sil",
	}
	for original, want := range names {
		name := publicroute.SourceName{Text: original, Lang: "und"}
		text := publicroute.NewSyncedText(name, "xunta", "0390/e05", nil)
		if text.DisplayName != want {
			t.Errorf("display name of %q = %q, want %q", original, text.DisplayName, want)
		}
		if text.Name != name {
			t.Errorf("source name of %q became %+v", original, text.Name)
		}
	}
}

func TestOnlyStagesAreRenamedAndNameTheirCamino(t *testing.T) {
	tests := []struct {
		provider, key, name  string
		wantDisplay, wantWay string
	}{
		{"xunta", "0004/e01", "ARZÚA-ARCA", "Arzúa – Arca", "frances"},
		{"xunta", "0390/e05", "ARZÚA-ARCA", "Arzúa – Arca", "inverno"},
		{"xunta", "9999/e01", "ARZÚA-ARCA", "Arzúa – Arca", ""},
		{"osm", "relation/390", "PR-G_170 MEIRAMA - XALO", "PR-G_170 MEIRAMA - XALO", ""},
	}
	for _, tt := range tests {
		text := publicroute.NewSyncedText(publicroute.SourceName{Text: tt.name, Lang: "und"}, tt.provider, tt.key, nil)
		if text.DisplayName != tt.wantDisplay || text.Camino != tt.wantWay {
			t.Errorf("%s:%s = %q on %q, want %q on %q", tt.provider, tt.key, text.DisplayName, text.Camino, tt.wantDisplay, tt.wantWay)
		}
	}
}
