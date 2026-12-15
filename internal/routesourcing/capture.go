package routesourcing

import (
	"cmp"
	"errors"
	"regexp"
	"strings"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

// Scope is the Galicia inventory for OSM or a single four-digit Xunta dataset.
type Scope struct {
	Provider syncedroute.Provider
	Dataset  string
}

var datasetCode = regexp.MustCompile(`^[0-9]{4}$`)

func (s Scope) valid() bool {
	return s.Provider == syncedroute.ProviderOSM && s.Dataset == "" ||
		s.Provider == syncedroute.ProviderXunta && datasetCode.MatchString(s.Dataset)
}

func (s Scope) includes(id syncedroute.Identity) bool {
	return id.Provider == s.Provider && id.Valid() &&
		(s.Provider == syncedroute.ProviderOSM || strings.HasPrefix(id.Key, s.Dataset+"/"))
}

func compareScope(a, b Scope) int {
	// Descending provider puts Xunta before OSM in the admitted set.
	if order := cmp.Compare(b.Provider, a.Provider); order != 0 {
		return order
	}
	return cmp.Compare(a.Dataset, b.Dataset)
}

func compareIdentity(a, b syncedroute.Identity) int {
	if a.Provider == syncedroute.ProviderOSM && b.Provider == syncedroute.ProviderOSM {
		aID, aOK := relationID(a)
		bID, bOK := relationID(b)
		if aOK && bOK {
			return cmp.Compare(aID, bID)
		}
	}
	return cmp.Compare(a.Key, b.Key)
}

// Capture is the normalized inventory of a scope. Complete requires verified
// provider-specific completeness; Incomplete gives the reason a readable
// inventory failed it. Err reports a capture failure. Independently valid
// records can still be applied, but no withdrawal uses a failed capture.
type Capture struct {
	Scope       Scope
	Complete    bool
	Incomplete  error
	Err         error
	Records     []CapturedRecord
	Withdrawals []WithdrawalEvidence
}

// inventory counts the identities present in the scope. It is unambiguous only
// when every record has its own identity inside the scope; otherwise it cannot
// prove that another identity is absent.
func (c Capture) inventory() (present map[syncedroute.Identity]int, unambiguous bool) {
	present = make(map[syncedroute.Identity]int, len(c.Records))
	unambiguous = true
	for _, entry := range c.Records {
		id := entry.Record.Identity
		if !c.Scope.includes(id) {
			unambiguous = false
			continue
		}
		present[id]++
		unambiguous = unambiguous && present[id] == 1
	}
	return present, unambiguous
}

// CapturedRecord keeps a stable identity even when fetching or normalizing its
// content fails. Err is operational and takes precedence over Omission, an
// expected exclusion established by the source adapter. Notes are adjustments
// the adapter made to the source data, for the operator's report.
type CapturedRecord struct {
	Record   syncedroute.Record
	Err      error
	Omission error
	Notes    []string
}

// WithdrawalCause is the loss of eligibility individually verified at source.
type WithdrawalCause string

const (
	// ConfirmedAbsent additionally requires a complete inventory of the scope.
	ConfirmedAbsent WithdrawalCause = "confirmed_absent"
	// ConfirmedIneligible is an accredited loss of reference or publication rights.
	ConfirmedIneligible WithdrawalCause = "confirmed_ineligible"
)

// WithdrawalEvidence names exactly one revision observed when collecting
// evidence: the public revision to withdraw, or the pending revision of a
// route that was never public, to discard. It cannot authorize acting on a
// revision published or admitted afterwards.
type WithdrawalEvidence struct {
	Identity        syncedroute.Identity
	PublicRevision  int
	PendingRevision int
	Cause           WithdrawalCause
}

// absenceTarget names the one revision that a confirmed absence of id
// withdraws or discards, or returns nil when none remains: an unknown route,
// a manual withdrawal, which belongs to the operator, or no revision at all.
// A route already withdrawn by its source is named again so the catalog can
// finish retiring references or closing a replacement after a failure.
func absenceTarget(id syncedroute.Identity, known *syncedroute.KnownRoute) *WithdrawalEvidence {
	proof := WithdrawalEvidence{Identity: id, Cause: ConfirmedAbsent}
	switch {
	case known == nil || known.Withdrawn && known.SourceWithdrawnThrough == 0:
		return nil
	case known.Public.Number > 0:
		proof.PublicRevision = known.Public.Number
	case known.Latest.Number > 0:
		proof.PendingRevision = known.Latest.Number
	default:
		return nil
	}
	return &proof
}

func (e WithdrawalEvidence) namesOneRevision() bool {
	return e.PublicRevision >= 0 && e.PendingRevision >= 0 && (e.PublicRevision > 0) != (e.PendingRevision > 0)
}

var (
	errInvalidScope      = errors.New("invalid or repeated route capture scope")
	errInvalidRecord     = errors.New("invalid or repeated identity in route capture")
	errInvalidEvidence   = errors.New("invalid or repeated source withdrawal evidence")
	errUnverifiedAbsence = errors.New("absence is not verified for this route capture")
	errFailedCapture     = errors.New("withdrawal evidence belongs to a failed capture")
)
