package review

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
)

// contentDigest returns a stable SHA-256 of a revision's complete private
// content, including its original GPX and evaluation points, so a decision
// can prove which content it judged. Times are normalized to UTC so the
// digest does not depend on the reading session's time zone.
func contentDigest(snap readiness.RevisionSnapshot) (string, error) {
	snap.RightsReviewedAt = utc(snap.RightsReviewedAt)
	snap.AccessReviewedAt = utc(snap.AccessReviewedAt)
	snap.PermissionExpiresAt = utc(snap.PermissionExpiresAt)
	data, err := json.Marshal(snap)
	if err != nil {
		return "", Failure(ErrCorruptData, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	value := t.UTC()
	return &value
}
