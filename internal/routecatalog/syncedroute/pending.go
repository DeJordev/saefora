package syncedroute

import (
	"context"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// holding finds equivalent content that can still be published.
func (k KnownRoute) holding(digest string) (int, bool) {
	if !k.Withdrawn && k.Public.Number > 0 && k.Public.ContentSHA256 == digest {
		return k.Public.Number, true
	}
	if !k.LatestClosed && k.Latest.Number > max(k.Public.Number, k.RestoreAfter) && k.Latest.ContentSHA256 == digest {
		return k.Latest.Number, true
	}
	return 0, false
}

func (uc *UseCase) readmitHeld(ctx context.Context, adm Admission, known KnownRoute) (Admission, error) {
	if adm.RevisionNumber == known.Public.Number && known.Latest.Number > adm.RevisionNumber {
		result, err := uc.stager.CloseSynced(ctx, staging.CancelInput{
			RouteID: adm.RouteID, RevisionNumber: known.Latest.Number,
			Actor: adm.Provider.actor(), Reason: "source reverted to public content",
		})
		if err != nil {
			if result.Closure.Kind == "" {
				return Admission{}, categorized(err)
			}
			return adm, err
		}
	}
	return adm, uc.retirePredecessor(ctx, adm.RouteID, known.Latest.Number)
}
