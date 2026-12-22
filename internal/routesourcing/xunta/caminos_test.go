package xunta_test

import (
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

func TestEveryAdmittedDatasetNamesItsOwnCamino(t *testing.T) {
	datasets := make(map[string]string)
	for _, dataset := range xunta.Datasets {
		camino := publicroute.NewSyncedText(publicroute.SourceName{Text: "A-B", Lang: "und"}, "xunta", dataset+"/e01", nil).Camino
		if camino == "" || datasets[camino] != "" {
			t.Errorf("dataset %s names Camiño %q, already of dataset %q", dataset, camino, datasets[camino])
		}
		datasets[camino] = dataset
	}
}
