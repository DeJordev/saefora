package publicapi_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/publicapi"
)

var resolvedNameSchema = func() *openapi3.Schema {
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	document, err := loader.LoadFromFile("../../../api/openapi.yaml")
	if err != nil {
		panic(err)
	}
	return document.Components.Schemas["ResolvedGeographicName"].Value
}()

func resolvedPopulation(id string, latitude, longitude float64) locationexperience.GeographicNameResolution {
	return locationexperience.GeographicNameResolution{
		Source: locationexperience.SourceCartoCiudadPopulation, ID: id, Name: "Lugar",
		Coordinate: hiking.Coordinate{Latitude: latitude, Longitude: longitude},
	}
}

func resolvedNGBE(id, code string, latitude, longitude float64) locationexperience.GeographicNameResolution {
	return locationexperience.GeographicNameResolution{
		Source: locationexperience.SourceNGBE, ID: id, Name: "Lugar", NGBECode: code,
		Coordinate: hiking.Coordinate{Latitude: latitude, Longitude: longitude},
	}
}

func selectionOf(resolution locationexperience.GeographicNameResolution) locationexperience.GeographicNameSelection {
	return locationexperience.GeographicNameSelection{Source: resolution.Source, ID: resolution.ID}
}

func TestResolutionResponseProjectsExactlyTheContractFields(t *testing.T) {
	labelled := func(r locationexperience.GeographicNameResolution) locationexperience.GeographicNameResolution {
		r.Name, r.Municipality, r.Province = "San Martiño", "Santiago de Compostela", "A Coruña"
		return r
	}
	tests := map[string]struct {
		resolution locationexperience.GeographicNameResolution
		want       string
	}{
		"population with its labels": {
			resolution: labelled(resolvedPopulation("pob:15.078", 42.88, -8.54)),
			want: `{"coordinate":{"latitude":42.88,"longitude":-8.54},"id":"pob:15.078","kind":{"code":"population"},` +
				`"municipality":"Santiago de Compostela","name":"San Martiño","province":"A Coruña","source":"cartociudad_population"}`,
		},
		"population omits missing labels": {
			resolution: resolvedPopulation("1200004099", 42.88, -8.54),
			want: `{"coordinate":{"latitude":42.88,"longitude":-8.54},"id":"1200004099","kind":{"code":"population"},` +
				`"name":"Lugar","source":"cartociudad_population"}`,
		},
		"ngbe keeps its class and leading zeros": {
			resolution: resolvedNGBE("0042", "2.1.8", 42.88, -8.54),
			want: `{"coordinate":{"latitude":42.88,"longitude":-8.54},"id":"0042","kind":{"code":"ngbe","ngbeCode":"2.1.8"},` +
				`"name":"Lugar","source":"ngbe"}`,
		},
		"ngbe keeps supplied labels": {
			resolution: labelled(resolvedNGBE("42", "2.1.8", 42.88, -8.54)),
			want: `{"coordinate":{"latitude":42.88,"longitude":-8.54},"id":"42","kind":{"code":"ngbe","ngbeCode":"2.1.8"},` +
				`"municipality":"Santiago de Compostela","name":"San Martiño","province":"A Coruña","source":"ngbe"}`,
		},
		"a point outside Galicia stays valid": {
			resolution: resolvedPopulation("pob-madrid", 40.4168, -3.7038),
			want: `{"coordinate":{"latitude":40.4168,"longitude":-3.7038},"id":"pob-madrid","kind":{"code":"population"},` +
				`"name":"Lugar","source":"cartociudad_population"}`,
		},
		"a zero latitude alone is a real point": {
			resolution: resolvedNGBE("42", "2.1.8", 0, -8.54),
			want: `{"coordinate":{"latitude":0,"longitude":-8.54},"id":"42","kind":{"code":"ngbe","ngbeCode":"2.1.8"},` +
				`"name":"Lugar","source":"ngbe"}`,
		},
		"a zero longitude alone is a real point": {
			resolution: resolvedPopulation("pob-1", 42.88, 0),
			want: `{"coordinate":{"latitude":42.88,"longitude":0},"id":"pob-1","kind":{"code":"population"},` +
				`"name":"Lugar","source":"cartociudad_population"}`,
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			response, err := publicapi.ResolutionResponse(selectionOf(test.resolution), test.resolution)
			if err != nil {
				t.Fatalf("project: %v", err)
			}
			body, err := json.Marshal(response)
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			if string(body) != test.want {
				t.Fatalf("body = %s\nwant   %s", body, test.want)
			}
			var document any
			if err := json.Unmarshal(body, &document); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if err := resolvedNameSchema.VisitJSON(document); err != nil {
				t.Fatalf("response violates the contract: %v\n%s", err, body)
			}
		})
	}
}

func TestResolutionResponseRefusesAnIncoherentResolution(t *testing.T) {
	pop := func(change func(*locationexperience.GeographicNameResolution)) locationexperience.GeographicNameResolution {
		r := resolvedPopulation("Sentinela.987654321", 42.88, -8.54)
		change(&r)
		return r
	}
	ngbe := func(change func(*locationexperience.GeographicNameResolution)) locationexperience.GeographicNameResolution {
		r := resolvedNGBE(sentinelSearchID, "2.1.8", 42.88, -8.54)
		change(&r)
		return r
	}
	at := func(latitude, longitude float64) func(*locationexperience.GeographicNameResolution) {
		return func(r *locationexperience.GeographicNameResolution) {
			r.Coordinate = hiking.Coordinate{Latitude: latitude, Longitude: longitude}
		}
	}
	tests := map[string]locationexperience.GeographicNameResolution{
		"empty name":                 pop(func(r *locationexperience.GeographicNameResolution) { r.Name = "" }),
		"invalid utf-8 name":         ngbe(func(r *locationexperience.GeographicNameResolution) { r.Name = sentinelSearchName + "\xff" }),
		"invalid utf-8 municipality": pop(func(r *locationexperience.GeographicNameResolution) { r.Municipality = "Sentinela\xc3" }),
		"invalid utf-8 province":     ngbe(func(r *locationexperience.GeographicNameResolution) { r.Province = "\xedSentinela" }),
		"population with ngbe code":  pop(func(r *locationexperience.GeographicNameResolution) { r.NGBECode = "2.1.8" }),
		"ngbe without code":          ngbe(func(r *locationexperience.GeographicNameResolution) { r.NGBECode = "" }),
		"excluded ngbe class":        ngbe(func(r *locationexperience.GeographicNameResolution) { r.NGBECode = "3.1" }),
		"unknown ngbe class":         ngbe(func(r *locationexperience.GeographicNameResolution) { r.NGBECode = "9.1" }),
		"malformed ngbe code":        ngbe(func(r *locationexperience.GeographicNameResolution) { r.NGBECode = "2.1.08" }),
		"population without point":   pop(at(0, 0)),
		"ngbe 0,0 placeholder":       ngbe(at(0, 0)),
		"NaN latitude":               ngbe(at(math.NaN(), -8.54)),
		"infinite longitude":         pop(at(42.88, math.Inf(-1))),
		"latitude out of range":      ngbe(at(90.5, -8.54)),
		"longitude past 180":         pop(at(42.88, 180.1)),
	}
	for name, invalid := range tests {
		t.Run(name, func(t *testing.T) {
			assertResolutionRefused(t, selectionOf(invalid), invalid)
		})
	}
}

func TestResolutionResponseRefusesAResultThatIsNotTheSelection(t *testing.T) {
	valid := resolvedNGBE(sentinelSearchID, "2.1.8", 42.88, -8.54)
	tests := map[string]struct {
		selection  locationexperience.GeographicNameSelection
		resolution locationexperience.GeographicNameResolution
	}{
		"zero selection": {selection: locationexperience.GeographicNameSelection{}, resolution: valid},
		"unknown selected source": {
			selection:  locationexperience.GeographicNameSelection{Source: "Sentinela", ID: sentinelSearchID},
			resolution: valid,
		},
		"selected population id grammar": {
			selection: locationexperience.GeographicNameSelection{
				Source: locationexperience.SourceCartoCiudadPopulation, ID: "Sentinela 987654321",
			},
			resolution: resolvedPopulation("Sentinela 987654321", 42.88, -8.54),
		},
		"selected ngbe id grammar": {
			selection:  locationexperience.GeographicNameSelection{Source: locationexperience.SourceNGBE, ID: "pob-" + sentinelSearchID},
			resolution: resolvedNGBE("pob-"+sentinelSearchID, "2.1.8", 42.88, -8.54),
		},
		"different source, same id": {
			selection: locationexperience.GeographicNameSelection{
				Source: locationexperience.SourceCartoCiudadPopulation, ID: sentinelSearchID,
			},
			resolution: valid,
		},
		"different id": {
			selection:  locationexperience.GeographicNameSelection{Source: locationexperience.SourceNGBE, ID: "4242424243"},
			resolution: valid,
		},
		"leading zeros are identity": {
			selection:  locationexperience.GeographicNameSelection{Source: locationexperience.SourceNGBE, ID: "0" + sentinelSearchID},
			resolution: valid,
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			assertResolutionRefused(t, test.selection, test.resolution)
		})
	}
}

func assertResolutionRefused(t *testing.T, selection locationexperience.GeographicNameSelection, resolution locationexperience.GeographicNameResolution) {
	t.Helper()
	response, err := publicapi.ResolutionResponse(selection, resolution)
	if !errors.Is(err, publicapi.ErrResolutionProjection) {
		t.Fatalf("error = %v, want ErrResolutionProjection", err)
	}
	if !reflect.DeepEqual(response, api.ResolvedGeographicName{}) {
		t.Fatalf("refused projection returned a partial payload: %+v", response)
	}
	disclosed := fmt.Sprintf("%v %+v %#v", err, err, err)
	for _, sentinel := range []string{sentinelSearchID, "Sentinela", "987654321", "42.88", "-8.54", "Lugar"} {
		if strings.Contains(disclosed, sentinel) {
			t.Fatalf("error %q discloses %q", disclosed, sentinel)
		}
	}
}
