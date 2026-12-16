package xunta_test

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"github.com/DeJordev/saefora/internal/routesourcing/xunta"
)

const portalRoot = "/catalogo/cultura-ocio-deporte/-/dataset/"

// mirror serves one dataset at its pinned page and download paths.
type mirror struct {
	code, slug, file string
}

var (
	caminoFrances   = mirror{"0004", "ruta-camino-frances", "/documents/17639/878742/CFR.kmz"}
	caminoPrimitivo = mirror{"0076", "ruta-camino-primitivo", "/documents/17639/881843/CPR.kmz"}
	caminoFisterra  = mirror{"0255", "ruta-camino-fisterra-muxia", "/documents/17639/992627/CFM.kmz"}
	caminoPortugues = mirror{"0256", "ruta-camino-portugues", "/documents/17639/882662/CPO.kmz"}
	caminoSueste    = mirror{"0258", "ruta-camino-sueste-via-prata", "/documents/17639/909043/CVP.kmz"}
	caminoInverno   = mirror{"0390", "ruta-camino-inverno", "/documents/17639/912240/CIV.kmz"}
)

func (m mirror) handler(page string, archive []byte) http.HandlerFunc {
	pagePath := portalRoot + m.code + "/" + m.slug
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Host == "abertos.xunta.gal" && r.URL.Path == pagePath:
			_, _ = fmt.Fprint(w, page)
		case r.Host == "abertos.xunta.gal" && r.URL.Path == pagePath+"/001/descarga-directa-ficheiro.kmz":
			http.Redirect(w, r, "https://www.caminodesantiago.gal"+m.file, http.StatusFound)
		case r.Host == "www.caminodesantiago.gal" && r.URL.Path == m.file:
			w.Header().Set("Content-Length", strconv.Itoa(len(archive)))
			_, _ = w.Write(archive)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

// withDescription replaces the 0049 description with the given paragraphs.
func withDescription(t *testing.T, paragraphs ...string) string {
	t.Helper()
	var body strings.Builder
	for _, p := range paragraphs {
		body.WriteString("<p>" + p + "</p>\n    ")
	}
	return withDescriptionHTML(t, body.String())
}

// withDescriptionHTML replaces the 0049 description with raw HTML blocks.
func withDescriptionHTML(t *testing.T, raw string) string {
	t.Helper()
	page := portalFixture(t)
	start := strings.Index(page, "<p>Ficheiro KMZ")
	end := strings.Index(page, "<p>Tam&eacute;n")
	return page[:start] + raw + "\n    " + page[end:]
}

func stageFolders(codes ...string) string {
	var folders strings.Builder
	for _, code := range codes {
		folders.WriteString(folder(code+"- Stage", placemark(code+"t01", "0,0 0.001,0")))
	}
	return folders.String()
}

const head = "Ficheiro KMZ, achegado por Turismo de Galicia, que contén información xeográfica das "

func TestFetchVerifiesTheRecognizedInventoryOfEachDataset(t *testing.T) {
	for _, tc := range []struct {
		mirror     mirror
		paragraphs []string
		codes      []string
	}{
		{caminoPortugues, []string{head + "6 etapas nas que se divide a ruta (non oficial) do camiño Portugués: " +
			"Tui - O Porriño, O Porriño - Redondela, Redondela - Pontevedra, Pontevedra - Caldas de Reis, Caldas de Reis - Padrón e Padrón - Santiago."},
			[]string{"e01", "e02", "e03", "e04", "e05", "e06"}},
		{caminoInverno, []string{head + "etapas nas que se divide a ruta (non oficial) do Camiño de Inverno.",
			"Divídese nas seguintes etapas: As Médulas-O Barco de Valdeorras, O Barco de Valdeorras-A Rúa, A Rúa-Quiroga, " +
				"Quiroga-Monforte de Lemos, Monforte de Lemos-Chantada, Chantada-Rodeiro, Rodeiro-Bendoiro, Bendoiro-Outeiro e Outeiro-Santiago de Compostela"},
			[]string{"e01", "e02", "e03", "e04", "e05", "e06", "e07", "e08", "e09"}},
	} {
		t.Run(tc.mirror.code, func(t *testing.T) {
			page, archive := withDescription(t, tc.paragraphs...), kmz(t, kml(stageFolders(tc.codes...)))
			client := xunta.NewClient(fixtureTransport(t, tc.mirror.handler(page, archive)))
			got, err := client.Fetch(t.Context(), tc.mirror.code)
			if err != nil || !got.InventoryVerified || len(got.Absent) != 0 || len(got.Stages) != len(tc.codes) {
				t.Fatalf("dataset = %+v, error = %v", got, err)
			}
			if want := "https://abertos.xunta.gal" + portalRoot + tc.mirror.code + "/" + tc.mirror.slug; got.URL != want || xunta.DatasetURL(tc.mirror.code) != want {
				t.Fatalf("URL = %q", got.URL)
			}
			_, err = xunta.NewClient(fixtureTransport(t, tc.mirror.handler(page, kmz(t, kml(stageFolders(tc.codes[1:]...)))))).Fetch(t.Context(), tc.mirror.code)
			if err == nil {
				t.Fatal("a KMZ that omits a listed stage was accepted")
			}
		})
	}
}

func TestFetchKeepsStagesButProvesNoAbsenceWithoutARecognizedInventory(t *testing.T) {
	page := portalFixture(t)
	archive := fixture(t, "xunta-0049.kmz")
	for _, tc := range []struct {
		name   string
		mirror mirror
		page   string
	}{
		{"dataset without inventory", caminoFrances, withDescription(t, head+"etapas nas que se divide a ruta (non oficial) do camiño Francés.")},
		{"geopositioned unofficial prose (0255)", caminoFisterra, withDescription(t, "Ficheiro KMZ de Turismo de Galicia que contén información xeoposicionada das 7 etapas nas que se divide a ruta (non oficial) do Camiño de Fisterra-Muxía: Santiago - Negreira.")},
		{"description list block (0258)", caminoSueste, withDescriptionHTML(t, "<p>"+head+"etapas nas que se divide a ruta (non oficial) do camiño do Sueste-Vía da Prata:</p><ul><li>Pola súa variante de Laza: A Canda-A Gudiña</li></ul>")},
		{"unknown inventory prose", mirror{}, strings.Replace(page, "Sigueiro-Santiago", "Santiago", 1)},
		{"extra stage", mirror{}, strings.Replace(page, "Sigueiro-Santiago.", "Sigueiro-Santiago e Santiago-Fisterra.", 1)},
		{"contradictory description", mirror{}, strings.Replace(page, "<p>&nbsp;</p>", "<p>A etapa de Santiago foi eliminada.</p>", 1)},
		{"contradictory list block", mirror{}, strings.Replace(page, "<p>&nbsp;</p>", "<ul><li>A etapa de Santiago foi eliminada.</li></ul>", 1)},
		{"text after the route link", mirror{}, strings.Replace(page, "camino-ingles</a></p>", "camino-ingles</a>. A etapa de Santiago foi eliminada.</p>", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, code := distribution(tc.page, archive, fileDate), "0049"
			if tc.mirror.code != "" {
				handler, code = tc.mirror.handler(tc.page, archive), tc.mirror.code
			}
			got, err := xunta.NewClient(fixtureTransport(t, handler)).Fetch(t.Context(), code)
			if err != nil || got.InventoryVerified || len(got.Absent) != 0 ||
				got.Character != syncedroute.CharacterTouristRoute || len(got.Stages) != 6 {
				t.Fatalf("dataset = %v verified=%t absent=%v char=%q, error = %v", stageIDs(got), got.InventoryVerified, got.Absent, got.Character, err)
			}
		})
	}
}

func TestFetchNamesTheKnownStagesThatAVerifiedInventoryOmits(t *testing.T) {
	handler := distribution(omitSeed(portalFixture(t)), kmz(t, kml(fiveStageFolders())), fileDate)
	got, err := xunta.NewClient(fixtureTransport(t, handler)).Fetch(t.Context(), "0049")
	want := []syncedroute.Identity{{Provider: syncedroute.ProviderXunta, Key: "0049/e05"}}
	if err != nil || !got.InventoryVerified || !slices.Equal(got.Absent, want) {
		t.Fatalf("verified = %t, absent = %v, error = %v", got.InventoryVerified, got.Absent, err)
	}
}

func TestFetchVerifiesThePinnedDistributionAgainstOfficialLengths(t *testing.T) {
	got := fetchStages(t, fixture(t, "xunta-0049.kmz"))
	if seed := got["0049/e05"]; seed.Err != nil || len(seed.Track) != 328 {
		t.Fatalf("pinned seed = %d vertices, error = %v", len(seed.Track), seed.Err)
	}
	// The boundary rule acts later, in the catalog; every assembled stage
	// within its official length band keeps its track here.
	for _, key := range []string{"0049/e01", "0049/e01v", "0049/e03", "0049/e04"} {
		if stage := got[key]; stage.Err != nil || len(stage.Track) < 2 {
			t.Fatalf("%s = %d vertices, error = %v", key, len(stage.Track), stage.Err)
		}
	}
	if broken := got["0049/e02"]; broken.Err == nil || len(broken.Track) != 0 {
		t.Fatalf("0049/e02 = %d vertices, error = %v", len(broken.Track), broken.Err)
	}
	truncated := folder("e05- SIGÜEIRO-SANTIAGO", placemark("e05t01", "-8.442228,42.969606 -8.446383,42.965614"))
	got = fetchStages(t, kmz(t, kml(fiveStageFolders()+truncated)))
	if seed := got["0049/e05"]; !errors.Is(seed.Err, xunta.ErrLengthOutOfRange) || len(seed.Track) != 0 {
		t.Fatalf("truncated seed = %d vertices, error = %v", len(seed.Track), seed.Err)
	}
}

// Assembled stages of the recorded distributions are published only within
// their official length band; truncated prefixes of 0076 are withdrawn.
func TestFetchPublishesTheStagesOfTheRecordedDistributionsWithinTheirOfficialLength(t *testing.T) {
	for _, tc := range []struct {
		mirror    mirror
		published []string
		truncated []string
	}{
		{caminoFrances, []string{"0004/e01", "0004/e02", "0004/e04", "0004/e05", "0004/e08"}, nil},
		{caminoPrimitivo, []string{"0076/e05"}, []string{"0076/e02", "0076/e08"}},
	} {
		t.Run(tc.mirror.code, func(t *testing.T) {
			page := withDescription(t, head+"etapas nas que se divide a ruta (non oficial) do camiño.")
			archive := fixture(t, "xunta-"+tc.mirror.code+".kmz")
			got, err := xunta.NewClient(fixtureTransport(t, tc.mirror.handler(page, archive))).Fetch(t.Context(), tc.mirror.code)
			if err != nil || got.InventoryVerified {
				t.Fatalf("verified = %t, error = %v", got.InventoryVerified, err)
			}
			published, truncated := publishedAndOutOfRange(got.Stages)
			if !slices.Equal(published, tc.published) || !slices.Equal(truncated, tc.truncated) {
				t.Fatalf("published = %v, want %v; out of range = %v, want %v", published, tc.published, truncated, tc.truncated)
			}
		})
	}
}

// publishedAndOutOfRange returns the sorted keys of the stages that keep a
// track and of those withdrawn for falling outside their official length.
func publishedAndOutOfRange(stages []xunta.Stage) (published, outOfRange []string) {
	for _, stage := range stages {
		switch {
		case stage.Err == nil && len(stage.Track) > 1:
			published = append(published, stage.Identity.Key)
		case errors.Is(stage.Err, xunta.ErrLengthOutOfRange) && len(stage.Track) == 0:
			outOfRange = append(outOfRange, stage.Identity.Key)
		}
	}
	slices.Sort(published)
	slices.Sort(outOfRange)
	return published, outOfRange
}

func fetchStages(t *testing.T, archive []byte) map[string]xunta.Stage {
	t.Helper()
	got, err := xunta.NewClient(fixtureTransport(t, distribution(portalFixture(t), archive, fileDate))).Fetch(t.Context(), "0049")
	if err != nil {
		t.Fatal(err)
	}
	byKey := make(map[string]xunta.Stage, len(got.Stages))
	for _, stage := range got.Stages {
		byKey[stage.Identity.Key] = stage
	}
	return byKey
}

func TestFetchRefusesUnknownDatasetsAndCrossDatasetRedirects(t *testing.T) {
	calls := 0
	client := xunta.NewClient(fixtureTransport(t, func(w http.ResponseWriter, _ *http.Request) { calls++ }))
	if _, err := client.Fetch(t.Context(), "0249"); !errors.Is(err, xunta.ErrUnknownDataset) || calls != 0 {
		t.Fatalf("unknown dataset: error = %v, calls = %d", err, calls)
	}
	page := portalRoot + caminoPortugues.code + "/" + caminoPortugues.slug
	for _, destination := range []string{
		"https://abertos.xunta.gal" + portalRoot + "0049/ruta-camino-ingles",
		"https://www.caminodesantiago.gal" + caminoInverno.file,
	} {
		client := xunta.NewClient(fixtureTransport(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case page, page + "/001/descarga-directa-ficheiro.kmz":
				http.Redirect(w, r, destination, http.StatusFound)
			default:
				t.Errorf("reached unsafe destination %s", r.URL)
			}
		}))
		if _, err := client.Fetch(t.Context(), "0256"); err == nil || !strings.Contains(err.Error(), "redirect") {
			t.Fatalf("redirect to %s: error = %v", destination, err)
		}
	}
}
