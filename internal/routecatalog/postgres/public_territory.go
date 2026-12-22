package postgres

import (
	"context"
	"fmt"

	"github.com/DeJordev/saefora/internal/galiciaboundary"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// readMunicipalities names the concellos of a revision under the current
// boundary edition, the main one first; a revision still unassigned has none.
func readMunicipalities(ctx context.Context, q *generated.Queries, revisionID int64) ([]publicroute.Municipality, error) {
	codes, err := q.ListRevisionMunicipalityCodes(ctx, generated.ListRevisionMunicipalityCodesParams{
		RouteRevisionID: revisionID,
		BoundaryEdition: galiciaboundary.Edition,
	})
	if err != nil {
		return nil, fmt.Errorf("list revision municipalities: %w", err)
	}
	var municipalities []publicroute.Municipality
	for _, code := range codes {
		concello, found, err := galiciaboundary.Concello(code)
		if err != nil {
			return nil, fmt.Errorf("name revision municipalities: %w", err)
		}
		if !found {
			return nil, fmt.Errorf("%w: unknown municipality %s", publicroute.ErrCorruptData, code)
		}
		municipalities = append(municipalities, publicroute.Municipality{Code: code, Name: concello.Name, Province: concello.Province})
	}
	return municipalities, nil
}
