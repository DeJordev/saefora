package app

import (
	"context"
	"errors"

	api "github.com/DeJordev/saefora/internal/generated"
)

// errGeographicNameSearchUnwired fails closed the name search operation,
// which no composition answers yet.
var errGeographicNameSearchUnwired = errors.New("geographic name search is not composed")

// SearchGeographicNames always fails closed with the transport's generic 500:
// the operation is registered in the contract, but no composition serves it.
func (apiHandler) SearchGeographicNames(context.Context, api.SearchGeographicNamesRequestObject) (api.SearchGeographicNamesResponseObject, error) {
	return nil, errGeographicNameSearchUnwired
}
