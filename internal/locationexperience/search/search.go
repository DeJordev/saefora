package search

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience"
)

const (
	// searchBudget bounds one whole search; an earlier caller deadline wins.
	searchBudget = 5 * time.Second
	// maxConsidered is the most source candidates admitted from the merged
	// province batches: four provinces of two populations and three names.
	maxConsidered = 20
	// maxLookups is the most NGBE items one search reads.
	maxLookups = 12
	// lookupConcurrency is the most NGBE items read at once.
	lookupConcurrency = 4
)

// errBudgetExpired is the private cause of an unavailable search whose own
// budget ran out. It is deliberately not a context error, so it is never
// mistaken for the caller's cancellation or deadline.
var errBudgetExpired = errors.New("search budget expired")

// Searcher runs one bounded geographic-name search across the Galician
// provinces. It is safe for concurrent use; it bounds the work of each
// search, not how many searches run at once.
type Searcher struct {
	candidates locationexperience.CandidateSource
	items      locationexperience.NGBEItemSource
	// withBudget derives the search's own budget; tests expire it on demand.
	withBudget func(context.Context) (context.Context, context.CancelFunc)
}

// New returns a Searcher reading candidates and NGBE items from the given
// sources.
func New(candidates locationexperience.CandidateSource, items locationexperience.NGBEItemSource) *Searcher {
	return &Searcher{
		candidates: candidates,
		items:      items,
		withBudget: func(ctx context.Context) (context.Context, context.CancelFunc) {
			return context.WithTimeout(ctx, searchBudget)
		},
	}
}

// Search returns up to MaxGeographicNameResults admitted candidates for text
// in stable province and source order, whatever order requests complete in.
//
// It requests the four provinces in parallel, then reads at most maxLookups
// NGBE items, lookupConcurrency at a time, and joins every request before
// returning. Invalid text and an already ended caller context fail before
// any request. The caller's cancellation or deadline always returns the
// context's own error and discards any result. When the search's own budget
// expires, no new request starts and in-flight ones are cancelled; already
// admitted results are returned as possibly incomplete. With no admitted
// result, any failed request or expiry returns ErrSearchUnavailable, never
// an empty list. Search logs nothing.
func (s *Searcher) Search(ctx context.Context, text locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
	if _, err := locationexperience.ParseSearchText(text.Value()); err != nil {
		return locationexperience.GeographicNameSearchResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return locationexperience.GeographicNameSearchResult{}, err
	}
	budget, cancel := s.withBudget(ctx)
	defer cancel()

	run := newTally()
	considered := run.consider(s.readBatches(budget, text))
	run.admit(considered, s.lookUp(budget, ngbeIDs(considered)))
	if err := ctx.Err(); err != nil {
		return locationexperience.GeographicNameSearchResult{}, err
	}
	if budget.Err() != nil {
		run.expire()
	}
	return run.result()
}

// batchRead is the outcome of one province request.
type batchRead struct {
	batch locationexperience.CandidateBatch
	err   error
}

// readBatches requests every province in parallel and returns their
// outcomes in the fixed province order once all requests have returned.
func (s *Searcher) readBatches(ctx context.Context, text locationexperience.SearchText) []batchRead {
	provinces := locationexperience.SearchProvinces()
	reads := make([]batchRead, len(provinces))
	var workers sync.WaitGroup
	for i, province := range provinces {
		workers.Go(func() {
			reads[i].batch, reads[i].err = s.candidates.Candidates(ctx, text, province)
		})
	}
	workers.Wait()
	return reads
}

// lookup is the outcome of one NGBE item read; started is false when the
// budget ended before it began.
type lookup struct {
	item    locationexperience.NGBEItem
	err     error
	started bool
}

// lookUp reads the items of ids, lookupConcurrency at a time, and returns
// their outcomes in ids order once every read has returned. No read starts
// after ctx ends.
func (s *Searcher) lookUp(ctx context.Context, ids []string) []lookup {
	lookups := make([]lookup, len(ids))
	pending := make(chan int, len(ids))
	for i := range ids {
		pending <- i
	}
	close(pending)
	var workers sync.WaitGroup
	for range min(lookupConcurrency, len(ids)) {
		workers.Go(func() {
			for i := range pending {
				if ctx.Err() != nil {
					return
				}
				item, err := s.items.Item(ctx, ids[i])
				lookups[i] = lookup{item: item, err: err, started: true}
			}
		})
	}
	workers.Wait()
	return lookups
}

// ngbeIDs returns the identifiers of the first maxLookups NGBE candidates.
func ngbeIDs(considered []locationexperience.SourceCandidate) []string {
	var ids []string
	for _, candidate := range considered {
		if candidate.Source == locationexperience.SourceNGBE && len(ids) < maxLookups {
			ids = append(ids, candidate.ID)
		}
	}
	return ids
}

// tally accumulates one search's admitted results, whether the list may be
// incomplete, its first private failure cause and its safe diagnostics.
type tally struct {
	admitted    []locationexperience.GeographicNameCandidate
	incomplete  bool
	cause       error
	diagnostics locationexperience.SearchDiagnostics
}

func newTally() *tally {
	return &tally{admitted: []locationexperience.GeographicNameCandidate{}}
}

// fail records a failed request or expiry: the list may be incomplete, and
// without admitted results the search is unavailable.
func (t *tally) fail(cause error) {
	t.incomplete = true
	if t.cause == nil {
		t.cause = cause
	}
}

// expire records that the search's own budget ended. It replaces any cause,
// because requests interrupted by the budget report a context error that
// must not read as the caller's.
func (t *tally) expire() {
	t.incomplete = true
	t.cause = errBudgetExpired
}

// consider merges successful batches in province order and keeps at most
// maxConsidered candidates.
func (t *tally) consider(reads []batchRead) []locationexperience.SourceCandidate {
	var considered []locationexperience.SourceCandidate
	for _, read := range reads {
		if read.err != nil {
			t.fail(read.err)
			continue
		}
		t.incomplete = t.incomplete || read.batch.MayBeIncomplete
		considered = append(considered, read.batch.Candidates...)
	}
	if len(considered) > maxConsidered {
		t.incomplete = true
		considered = considered[:maxConsidered]
	}
	return considered
}

// admit admits considered candidates in order. lookups holds, in order, the
// item reads of the first NGBE candidates; later NGBE candidates were not
// read and only mark the list incomplete.
func (t *tally) admit(considered []locationexperience.SourceCandidate, lookups []lookup) {
	next := 0
	for _, candidate := range considered {
		if candidate.Source != locationexperience.SourceNGBE {
			t.record(admitPopulation(candidate))
			continue
		}
		if next == len(lookups) {
			t.incomplete = true
			continue
		}
		t.admitLookedUp(candidate, lookups[next])
		next++
	}
}

func (t *tally) admitLookedUp(candidate locationexperience.SourceCandidate, read lookup) {
	switch {
	case !read.started:
		t.incomplete = true
	case read.err != nil:
		t.diagnostics.Lookups++
		t.diagnostics.LookupFailures++
		t.fail(read.err)
	default:
		t.diagnostics.Lookups++
		t.record(admitNGBE(candidate, read.item))
	}
}

func (t *tally) record(candidate locationexperience.GeographicNameCandidate, outcome admission) {
	if outcome == joinMismatch {
		t.diagnostics.JoinMismatches++
	}
	if outcome.marksIncomplete() {
		t.incomplete = true
	}
	if outcome == admitted {
		t.admitted = append(t.admitted, candidate)
	}
}

// result applies the outcome table: unavailable without admitted results
// after a failure, otherwise the first MaxGeographicNameResults results.
func (t *tally) result() (locationexperience.GeographicNameSearchResult, error) {
	if len(t.admitted) == 0 && t.cause != nil {
		return locationexperience.GeographicNameSearchResult{Diagnostics: t.diagnostics},
			fmt.Errorf("%w: %w", locationexperience.ErrSearchUnavailable, t.cause)
	}
	candidates := t.admitted
	if len(candidates) > locationexperience.MaxGeographicNameResults {
		candidates = candidates[:locationexperience.MaxGeographicNameResults]
		t.incomplete = true
	}
	return locationexperience.GeographicNameSearchResult{
		Candidates:      candidates,
		MayBeIncomplete: t.incomplete,
		Diagnostics:     t.diagnostics,
	}, nil
}
