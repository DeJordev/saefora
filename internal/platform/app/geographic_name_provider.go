package app

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/DeJordev/saefora/internal/locationexperience/cartociudad"
	"github.com/DeJordev/saefora/internal/locationexperience/ngbe"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/locationexperience/resolve"
	"github.com/DeJordev/saefora/internal/locationexperience/search"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// errGeographicNameProviderConfiguration is the fixed construction failure; it
// never names the endpoint that caused it.
var errGeographicNameProviderConfiguration = errors.New("geographic name provider configuration failed")

// geographicNameTransport carries name-provider requests and lets its owner
// release their idle connections.
type geographicNameTransport interface {
	http.RoundTripper
	CloseIdleConnections()
}

// geographicNameProvider locates the operations geographic-name search and
// resolution read through transport. Production uses only the official
// endpoints; other values exist for fixture-backed tests, and no flag or
// environment variable reaches them.
type geographicNameProvider struct {
	candidatesURL string
	findURL       string
	itemsURL      string
	transport     geographicNameTransport
}

// officialGeographicNameProvider targets the official operations with a
// transport of its own, so closing it never touches the process default.
func officialGeographicNameProvider() geographicNameProvider {
	return geographicNameProvider{
		candidatesURL: cartociudad.OfficialCandidatesEndpoint,
		findURL:       cartociudad.OfficialFindEndpoint,
		itemsURL:      ngbe.OfficialItemsEndpoint,
		transport:     http.DefaultTransport.(*http.Transport).Clone(),
	}
}

// geographicNames holds the search and resolution collaborators built from one
// provider, and owns its transport until Close. Each source's client keeps its
// own request limit, response cap, fixed identity and refusal of redirects.
type geographicNames struct {
	searcher  *search.Searcher
	resolver  *resolve.Resolver
	transport geographicNameTransport
}

// newGeographicNames builds the collaborators without any network work. Every
// failure is errGeographicNameProviderConfiguration, after releasing the
// provider's transport.
func newGeographicNames(provider geographicNameProvider) (geographicNames, error) {
	if provider.transport == nil {
		return geographicNames{}, errGeographicNameProviderConfiguration
	}
	candidates, candidatesErr := cartociudad.NewClient(provider.candidatesURL, provider.transport)
	populations, populationsErr := cartociudad.NewFindClient(provider.findURL, provider.transport)
	items, itemsErr := ngbe.NewClient(provider.itemsURL, provider.transport)
	if candidatesErr != nil || populationsErr != nil || itemsErr != nil {
		provider.transport.CloseIdleConnections()
		return geographicNames{}, errGeographicNameProviderConfiguration
	}
	return geographicNames{
		searcher:  search.New(candidates, items),
		resolver:  resolve.New(populations, items),
		transport: provider.transport,
	}, nil
}

// options composes both public operations behind one new admission limit, so
// a process calls it once.
func (n geographicNames) options(logger *slog.Logger) []Option {
	limit := searchlimit.New()
	return []Option{
		WithGeographicNameSearch(locationapi.NewSearchHandler(n.searcher, limit, logger)),
		WithGeographicNameResolution(locationapi.NewResolutionHandler(n.resolver, limit)),
	}
}

// Close releases the transport's idle connections, once serving has stopped.
func (n geographicNames) Close() {
	n.transport.CloseIdleConnections()
}
